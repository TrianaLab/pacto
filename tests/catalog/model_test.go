package catalog

import (
	"reflect"
	"strings"
	"testing"
)

// observedReady is the observed object of kind named name, composed as
// resource, whose status reads ready the way its API says so: a Ready
// condition, or, for an Envoy Gateway policy, Accepted by its ancestor.
func observedReady(apiVersion, kind, name, resource string, policy bool) string {
	status := "status: {conditions: [{type: Ready, status: 'True', reason: Ready}]}"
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
// enforce the quota never reads as a ready model (sec-c S-21).
func TestModelQuotaKeyedByIdentity(t *testing.T) {
	t.Parallel()
	const name = "agent-model-staging"
	for _, class := range []string{"claude-sonnet-4-5", "gpt-oss-20b", "granite-3-1-8b"} {
		t.Run(class, func(t *testing.T) {
			t.Parallel()
			required := []string{listsWithModels(nil, nil, nil, []string{class})}
			r := render(t, renderCase{pkg: "model", composition: class, xr: modelXR(class), required: required})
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

			serving := []string{observedReady("aigateway.envoyproxy.io/v1alpha1", "AIGatewayRoute", name, "route", false)}
			if class != "claude-sonnet-4-5" {
				serving = append(serving, observedReady("serving.kserve.io/v1beta1", "InferenceService", name, "inference", false))
			}
			r = render(t, renderCase{pkg: "model", composition: class, xr: modelXR(class), required: required, observed: strings.Join(serving, "\n---\n")})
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
				r = render(t, renderCase{pkg: "model", composition: class, xr: modelXR(class), required: required, observed: strings.Join(observed, "\n---\n")})
				if c := r.condition("Ready"); c == nil || c["status"] == "True" {
					t.Errorf("caller identity accepted=%v, quota accepted=%v reads Ready: %v", half.caller, half.quota, c)
				}
			}
			accepted := append(append([]string{}, serving...),
				observedReady("gateway.envoyproxy.io/v1alpha1", "SecurityPolicy", name+"-caller", "caller-identity", true),
				observedReady("gateway.envoyproxy.io/v1alpha1", "BackendTrafficPolicy", name+"-quota", "quota", true))
			r = render(t, renderCase{pkg: "model", composition: class, xr: modelXR(class), required: required, observed: strings.Join(accepted, "\n---\n")})
			if c := r.condition("Ready"); c == nil || c["status"] != "True" {
				t.Errorf("a model the gateway serves and enforces does not read Ready: %v", c)
			}
		})
	}
}
