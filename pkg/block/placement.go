package block

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Placement is a placement document: one target of one environment. An
// environment runs on one Placement per target, the only store of where it
// runs.
type Placement struct {
	Environment string          `json:"environment"`
	Target      PlacementTarget `json:"target"`
}

// PlacementTarget is a cluster member, a namespace on one, or an
// environment offering pinned by digest (a vcluster).
type PlacementTarget struct {
	Cluster   string `json:"cluster,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Offering  string `json:"offering,omitempty"`
}

// EnvLimits is what an environment's namespace carries on a cluster
// target, each field bound to an object the target cluster's OpenAPI
// judges; Offering is, on an environment offering target, the values that
// offering's schema judges.
type EnvLimits struct {
	ResourceQuota *struct {
		Hard map[string]string `json:"hard,omitempty"`
	} `json:"resourceQuota,omitempty"`
	LimitRange      []map[string]any  `json:"limitRange,omitempty"`
	DefaultDeny     bool              `json:"defaultDeny,omitempty"`
	NodeSelector    map[string]string `json:"nodeSelector,omitempty"`
	NamespaceLabels map[string]string `json:"namespaceLabels,omitempty"`
	// IngressClassName is the IngressClass the environment's services use,
	// which the target cluster must serve (the placement plan reads it).
	IngressClassName string         `json:"ingressClassName,omitempty"`
	Offering         map[string]any `json:"offering,omitempty"`
}

// kubernetes reports whether l sets a field a Kubernetes object carries,
// which an environment offering target never takes.
func (l *EnvLimits) kubernetes() bool {
	return l != nil && (l.ResourceQuota != nil || l.LimitRange != nil || l.DefaultDeny || l.NodeSelector != nil || l.NamespaceLabels != nil || l.IngressClassName != "")
}

// ParsePlacement reads a placement document's values.
func ParsePlacement(values map[string]any) (Placement, error) {
	var p Placement
	data, err := json.Marshal(values)
	if err == nil {
		err = json.Unmarshal(data, &p)
	}
	return p, err
}

// systemNamespace reports whether ns is one a placement never takes: the
// cluster's own namespaces.
func systemNamespace(ns string) bool {
	return strings.HasPrefix(ns, "kube-") || ns == "default"
}

// CheckPlacement is what a placement's shape cannot say against m: a
// target that is neither or both a cluster and an offering, a namespace
// without its cluster (ParameterRequired, ParameterNotDeclared), an
// environment m does not hold (NotFound), a system namespace
// (NamespaceNotOwned), and limits of the wrong target: Kubernetes objects
// on an environment offering, whose limits bind to the offering's schema,
// or offering values on a cluster (ParameterNotDeclared).
func (m PlatformMap) CheckPlacement(p Placement) []refusal.Refusal {
	t := p.Target
	var out []refusal.Refusal
	add := func(code refusal.Code, path, msg string) { out = append(out, *refusal.New(code, path, msg)) }
	e := m.environment(p.Environment)
	switch {
	case t.Namespace != "" && t.Cluster == "":
		add(refusal.ParameterRequired, "target.cluster", "namespace "+t.Namespace+" needs the cluster member it is on")
	case t.Cluster == "" && t.Offering == "":
		add(refusal.ParameterRequired, "target", "a target is a cluster member, with an optional namespace, or an environment offering")
	case t.Cluster != "" && t.Offering != "":
		add(refusal.ParameterNotDeclared, "target.offering", "a target is a cluster member or an environment offering, never both: give each its own placement")
	case systemNamespace(t.Namespace):
		add(refusal.NamespaceNotOwned, "target.namespace", "The namespace "+t.Namespace+" is a system namespace: an environment never runs there")
	case e == nil:
		add(refusal.NotFound, "environment", "the platform map holds no environment "+p.Environment+": add it first with pacto block plan ladder")
	}
	if out != nil {
		return out
	}
	at := "environments." + e.Name + ".limits"
	switch {
	case t.Offering != "" && e.Limits.kubernetes():
		add(refusal.ParameterNotDeclared, at, "an environment offering target takes its limits from that offering's schema, never a ResourceQuota, LimitRange or NetworkPolicy: set limits.offering")
	case t.Cluster != "" && e.Limits != nil && e.Limits.Offering != nil:
		add(refusal.ParameterNotDeclared, at+".offering", "a cluster target takes Kubernetes limits; limits.offering is for an environment offering target")
	}
	return out
}

// EnvironmentObjects are the objects the namespace target of environment e
// carries from its limits, labelled with the labelling contract (block
// placement/<name>, environment e): the namespace with its labels and
// node selector, a ResourceQuota, a LimitRange and a default-deny
// NetworkPolicy over ingress and egress with the kube-dns egress every pod
// keeps, each only when the limits set it, and each annotated
// AnnotationFrom placement/<name>. A target with no namespace carries none.
func EnvironmentObjects(name string, m PlatformMap, p Placement) []Object {
	ns := p.Target.Namespace
	e := m.environment(p.Environment)
	if ns == "" || p.Target.Offering != "" || e == nil {
		return nil
	}
	l := e.Limits
	if l == nil {
		l = &EnvLimits{}
	}
	labels := map[string]string{LabelManagedBy: ManagedBy, LabelBlock: name, LabelEnvironment: e.Name}
	obj := func(apiVersion, kind, namespace string, extra map[string]string, spec map[string]any) Object {
		meta := map[string]any{"name": "pacto-" + e.Name, "labels": strLabels(labels, extra)}
		if namespace != "" {
			meta["namespace"] = namespace
		}
		o := Object{"apiVersion": apiVersion, "kind": kind, "metadata": meta}
		if spec != nil {
			o["spec"] = spec
		}
		return o
	}
	nsObj := obj("v1", "Namespace", "", l.NamespaceLabels, nil)
	nsObj["metadata"].(map[string]any)["name"] = ns
	if l.NodeSelector != nil { // read by the PodNodeSelector admission plugin
		var sel []string
		for _, k := range slices.Sorted(maps.Keys(l.NodeSelector)) {
			sel = append(sel, k+"="+l.NodeSelector[k])
		}
		nsObj["metadata"].(map[string]any)["annotations"] = map[string]any{"scheduler.alpha.kubernetes.io/node-selector": strings.Join(sel, ",")}
	}
	out := []Object{nsObj}
	if l.ResourceQuota != nil {
		out = append(out, obj("v1", "ResourceQuota", ns, nil, map[string]any{"hard": anyMap(l.ResourceQuota.Hard)}))
	}
	if l.LimitRange != nil {
		limits := make([]any, len(l.LimitRange))
		for i, r := range l.LimitRange {
			limits[i] = r
		}
		out = append(out, obj("v1", "LimitRange", ns, nil, map[string]any{"limits": limits}))
	}
	if l.DefaultDeny {
		dns := obj("networking.k8s.io/v1", "NetworkPolicy", ns, nil,
			map[string]any{"podSelector": map[string]any{}, "policyTypes": []any{"Egress"}, "egress": []any{dnsEgress()}})
		dns["metadata"].(map[string]any)["name"] = "pacto-" + e.Name + "-dns"
		out = append(out, obj("networking.k8s.io/v1", "NetworkPolicy", ns, nil,
			map[string]any{"podSelector": map[string]any{}, "policyTypes": []any{"Ingress", "Egress"}}), dns)
	}
	annotateFrom(out, NodeID(KindPlacement, name))
	return out
}

// strLabels is base with extra added, base winning, as an object's labels.
func strLabels(base, extra map[string]string) map[string]any {
	out := anyMap(extra)
	for k, v := range base {
		out[k] = v
	}
	return out
}

func anyMap(m map[string]string) map[string]any {
	out := map[string]any{}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out[k] = m[k]
	}
	return out
}

// OpenAPIReader reads the target cluster's OpenAPI v3 document of one
// group version, by its discovery path (api/v1, apis/networking.k8s.io/v1).
type OpenAPIReader func(ctx context.Context, path string) ([]byte, error)

// limitsNext is the next step of limits left unchecked.
const limitsNext = "plan the placement again from a context that reaches the target cluster"

// CheckLimits judges each object of objs against the schema of its kind in
// the target cluster's OpenAPI, read at the version the cluster runs: a
// kind the cluster does not serve, or an object its schema does not
// accept, is ParameterOutOfRange at the environment's limits. With no
// reader, or a document that cannot be read, the limits are unchecked: a
// note, never a pass.
func CheckLimits(ctx context.Context, env string, objs []Object, read OpenAPIReader) ([]refusal.Refusal, []Note) {
	at := "environments." + env + ".limits"
	unchecked := func(why string) []Note {
		return []Note{{Code: refusal.LimitsUnchecked, Path: at, Message: "the limits of " + env + " are unchecked: " + why, Next: limitsNext}}
	}
	if read == nil {
		return nil, unchecked("the target cluster is not reachable from here")
	}
	docs := map[string]any{}
	var out []refusal.Refusal
	for _, o := range objs {
		apiVersion, _ := o["apiVersion"].(string)
		kind, _ := o["kind"].(string)
		path := "api/" + apiVersion
		if strings.Contains(apiVersion, "/") {
			path = "apis/" + apiVersion
		}
		if docs[path] == nil {
			data, err := read(ctx, path)
			var doc any
			if err == nil {
				err = json.Unmarshal(data, &doc)
			}
			if err != nil {
				return nil, unchecked("the target cluster's OpenAPI for " + path + " was not read: " + err.Error())
			}
			docs[path] = doc
		}
		if why := validateKind(docs[path], apiVersion, kind, o); why != "" {
			out = append(out, *refusal.New(refusal.ParameterOutOfRange, at, "The "+kind+" "+why))
		}
	}
	return out, nil
}

// validateKind is why the OpenAPI document doc does not accept o, the
// object of apiVersion and kind: it serves no such kind, or the kind's
// schema refuses o; "" when it accepts it.
func validateKind(doc any, apiVersion, kind string, o Object) string {
	group, version, found := strings.Cut(apiVersion, "/")
	if !found {
		group, version = "", apiVersion
	}
	schemas, _ := doc.(map[string]any)["components"].(map[string]any)["schemas"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(schemas)) {
		def, _ := schemas[name].(map[string]any)
		gvks, _ := def["x-kubernetes-group-version-kind"].([]any)
		if !slices.ContainsFunc(gvks, func(g any) bool {
			m, _ := g.(map[string]any)
			return m["group"] == group && m["version"] == version && m["kind"] == kind
		}) {
			continue
		}
		c := jsonschema.NewCompiler()
		_ = c.AddResource("openapi.json", doc) // a decoded JSON document
		sch, err := c.Compile("openapi.json#/components/schemas/" + name)
		if err == nil {
			var v any
			data, _ := json.Marshal(o) // plain data
			_ = json.Unmarshal(data, &v)
			err = sch.Validate(v)
		}
		if err != nil {
			return "does not fit the target cluster's schema: " + err.Error()
		}
		return ""
	}
	return "is not served by the target cluster at " + apiVersion
}
