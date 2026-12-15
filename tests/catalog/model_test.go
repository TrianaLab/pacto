package catalog

import (
	"reflect"
	"strings"
	"testing"
)

// observedReady is the observed object of kind named name, composed as
// resource, whose status reads ready the way its API says so: a Ready
// condition, Accepted for an AIGatewayRoute (Envoy AI Gateway writes no
// Ready), or, for an Envoy Gateway policy, Accepted by its ancestor.
func observedReady(apiVersion, kind, name, resource string, policy bool) string {
	status := "status: {conditions: [{type: Ready, status: 'True', reason: Ready}]}"
	if kind == "Gateway" {
		status = "status: {conditions: [{type: Programmed, status: 'True', reason: Programmed}]}"
	}
	if kind == "AIGatewayRoute" {
		status = "status: {conditions: [{type: Accepted, status: 'True', reason: Accepted}]}"
	}
	if policy {
		status = "status: {ancestors: [{ancestorRef: {name: pacto-internal}, controllerName: gateway.envoyproxy.io/gatewayclass-controller, conditions: [{type: Accepted, status: 'True', reason: Accepted}]}]}"
	}
	return "apiVersion: " + apiVersion + "\nkind: " + kind + "\nmetadata: {name: " + name + ", namespace: team-a, annotations: {crossplane.io/composition-resource-name: " + resource + "}}\n" + status
}

// TestModelQuotaKeyedByIdentity: every model class keys its quota on the
// calling workload's ServiceAccount token subject, which the gateway writes
// into x-pacto-caller over any value the caller sent, with the token
// required; and the model reads Ready only once the gateway accepted both
// the caller-identity policy and the quota, so a gateway that cannot
// enforce the quota never reads as a ready model (sec-c S-21). Both the
// interface package's Compositions and the adapters' (the ones a provision
// picks) are held to it: the adapters once dropped the policy gate and read
// Ready on a gateway that enforced nothing.
func TestModelQuotaKeyedByIdentity(t *testing.T) {
	t.Parallel()
	const name = "agent-model-staging"
	for _, c := range []struct{ class, pkg, composition string }{
		{"claude-sonnet-4-5", "model", "claude-sonnet-4-5"},
		{"gpt-oss-20b", "model", "gpt-oss-20b"},
		{"granite-3-1-8b", "model", "granite-3-1-8b"},
		{"claude-sonnet-4-5", "adapters/model/envoy-ai-gateway/crossplane", "model-envoy-ai-gateway-claude-sonnet-4-5"},
		{"gpt-oss-20b", "adapters/model/kserve/crossplane", "model-kserve-gpt-oss-20b"},
		{"granite-3-1-8b", "adapters/model/kserve/crossplane", "model-kserve-granite-3-1-8b"},
	} {
		class := c.class
		t.Run(c.composition, func(t *testing.T) {
			t.Parallel()
			required := []string{listsWithModels(nil, nil, nil, []string{class}), modelProxy("team-a", name)}
			r := render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: modelXR(class), required: required})
			jwt := r.composed["SecurityPolicy"]["spec"].(map[string]any)["jwt"].(map[string]any)
			p := jwt["providers"].([]any)[0].(map[string]any)
			want := []any{map[string]any{"claim": "sub", "header": "x-pacto-caller"}}
			if !reflect.DeepEqual(p["claimToHeaders"], want) || jwt["optional"] == true || p["issuer"] != "https://kubernetes.default.svc.cluster.local" {
				t.Errorf("caller identity %v", jwt)
			}
			rule := r.composed["BackendTrafficPolicy"]["spec"].(map[string]any)["rateLimit"].(map[string]any)["global"].(map[string]any)["rules"].([]any)[0].(map[string]any)
			sel := rule["clientSelectors"].([]any)[0].(map[string]any)
			if wantSel := []any{map[string]any{"name": "x-pacto-caller", "type": "Distinct"}}; !reflect.DeepEqual(sel["headers"], wantSel) || len(sel) != 1 {
				t.Errorf("quota keyed by %v", sel)
			}

			serving := []string{observedReady("aigateway.envoyproxy.io/v1alpha1", "AIGatewayRoute", name, "route", false),
				observedReady("gateway.networking.k8s.io/v1", "Gateway", name, "gateway", false)}
			if class != "claude-sonnet-4-5" {
				serving = append(serving, observedReady("serving.kserve.io/v1beta1", "InferenceService", name, "inference", false))
			}
			r = render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: modelXR(class), required: required, observed: strings.Join(serving, "\n---\n")})
			if c := r.condition("Ready"); c == nil || c["status"] == "True" {
				t.Errorf("a model whose quota and caller identity the gateway has not accepted reads Ready: %v", c)
			}
			// Each policy gates readiness on its own: one accepted with the other
			// observed but not yet accepted still reads not Ready.
			policy := func(kind, suffix, resource string, accepted bool) string {
				o := observedReady("gateway.envoyproxy.io/v1alpha1", kind, name+suffix, resource, true)
				if !accepted {
					o = strings.Replace(o, "status: 'True', reason: Accepted", "status: 'False', reason: Pending", 1)
				}
				return o
			}
			for _, half := range []struct{ caller, quota bool }{{true, false}, {false, true}} {
				observed := append(append([]string{}, serving...),
					policy("SecurityPolicy", "-caller", "caller-identity", half.caller),
					policy("BackendTrafficPolicy", "-quota", "quota", half.quota))
				r = render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: modelXR(class), required: required, observed: strings.Join(observed, "\n---\n")})
				if c := r.condition("Ready"); c == nil || c["status"] == "True" {
					t.Errorf("caller identity accepted=%v, quota accepted=%v reads Ready: %v", half.caller, half.quota, c)
				}
			}
			accepted := append(append([]string{}, serving...),
				observedReady("gateway.envoyproxy.io/v1alpha1", "SecurityPolicy", name+"-caller", "caller-identity", true),
				observedReady("gateway.envoyproxy.io/v1alpha1", "BackendTrafficPolicy", name+"-quota", "quota", true))
			r = render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: modelXR(class), required: required, observed: strings.Join(accepted, "\n---\n")})
			if c := r.condition("Ready"); c == nil || c["status"] != "True" {
				t.Errorf("a model the gateway serves and enforces does not read Ready: %v", c)
			}
		})
	}
}

// modelProxy is the proxy Service Envoy Gateway runs for the Gateway
// namespace/name of GatewayClass pacto-models, which merges no Gateways:
// Envoy Gateway names it itself and labels it with the Gateway it serves.
func modelProxy(namespace, name string) string {
	return "apiVersion: v1\nkind: Service\nmetadata: {name: envoy-" + namespace + "-" + name + "-1a2b3c4d, namespace: envoy-gateway-system, " +
		"labels: {gateway.envoyproxy.io/owning-gateway-name: " + name + ", gateway.envoyproxy.io/owning-gateway-namespace: " + namespace + "}}"
}

// otherModelProxy is the proxy Service of another model's Gateway.
var otherModelProxy = modelProxy("team-b", "other-model-staging")

// TestModelServedOnItsOwnUnmergedGateway: the model composes a Gateway of
// its own on GatewayClass pacto-models, which merges no Gateways (Envoy AI
// Gateway injects its extproc sidecar only into a proxy that belongs to one
// Gateway), listening for its endpoint's host; the AIGatewayRoute attaches
// to it, the caller-identity and quota policies target the HTTPRoute Envoy
// AI Gateway writes under the route's name, and the endpoint names the
// Service of that Gateway's own proxy, found by the owning-gateway labels.
// Envoy Gateway runs the proxy only once it accepts the Gateway: until then,
// another model's proxy present, the model still composes its Gateway, leaves
// the endpoint out and reads unready, never refused.
func TestModelServedOnItsOwnUnmergedGateway(t *testing.T) {
	t.Parallel()
	const name, host = "agent-model-staging", "agent-model-staging-model.team-a.svc.cluster.local"
	for _, c := range []struct{ class, pkg, composition string }{
		{"claude-sonnet-4-5", "adapters/model/envoy-ai-gateway/crossplane", "model-envoy-ai-gateway-claude-sonnet-4-5"},
		{"granite-3-1-8b", "adapters/model/kserve/crossplane", "model-kserve-granite-3-1-8b"},
	} {
		t.Run(c.composition, func(t *testing.T) {
			t.Parallel()
			lists := listsWithModels(nil, nil, nil, []string{c.class})
			first := render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: modelXR(c.class), required: []string{lists, otherModelProxy}})
			if first.composed["Gateway"] == nil || first.composed["Service"] != nil {
				t.Errorf("with no proxy of its own yet: gateway %v, endpoint %v", first.composed["Gateway"], first.composed["Service"])
			}
			if c := first.condition("Composed"); c == nil || c["status"] != "True" {
				t.Errorf("with no proxy of its own yet the model is refused: %v", c)
			}
			if c := first.condition("Ready"); c != nil && c["status"] == "True" {
				t.Errorf("with no proxy of its own yet the model reads Ready: %v", c)
			}
			r := render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: modelXR(c.class), required: []string{lists, otherModelProxy, modelProxy("team-a", name)}})
			gw := r.composed["Gateway"]["spec"].(map[string]any)
			l := gw["listeners"].([]any)[0].(map[string]any)
			if gw["gatewayClassName"] != "pacto-models" || l["hostname"] != host || l["port"] != 80 {
				t.Errorf("gateway %v", gw)
			}
			if p := r.composed["AIGatewayRoute"]["spec"].(map[string]any)["parentRefs"].([]any)[0].(map[string]any); p["name"] != name {
				t.Errorf("route parent %v", p)
			}
			want := map[string]any{"group": "gateway.networking.k8s.io", "kind": "HTTPRoute", "name": name}
			for _, k := range []string{"SecurityPolicy", "BackendTrafficPolicy"} {
				if got := r.composed[k]["spec"].(map[string]any)["targetRefs"].([]any)[0]; !reflect.DeepEqual(got, want) {
					t.Errorf("%s targets %v", k, got)
				}
			}
			svc := r.composed["Service"]["spec"].(map[string]any)
			if svc["type"] != "ExternalName" || svc["externalName"] != "envoy-team-a-agent-model-staging-1a2b3c4d.envoy-gateway-system.svc.cluster.local" {
				t.Errorf("endpoint service %v", svc)
			}
			if ep := r.xr["status"].(map[string]any)["endpoint"]; ep != "http://"+host+"/v1" {
				t.Errorf("endpoint %v", ep)
			}
		})
	}
}
