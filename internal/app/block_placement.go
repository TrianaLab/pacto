package app

import (
	"context"
	"encoding/json"
	"path"
	"reflect"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v4/pkg/block"
)

// placementPlanner plans where an environment runs: the document plan,
// checked against the platform map the caller read (block
// PlatformMap.CheckPlacement), and the objects a namespace target carries
// from the environment's limits as code, judged against the target
// cluster's OpenAPI when the caller reads it. An environment offering
// target's limits are judged against that offering's schema. Under
// profile platform the promoter creates those objects in the namespaces it
// creates; under govern the plan's objects are the code a person applies.
type placementPlanner struct {
	documentPlanner
	s *Service
}

// Plan is the document plan of c, checked against the platform map, with
// the objects its target carries.
func (p placementPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	out, err := p.plan(ctx, c, nil)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	bc := BlockCallerOf(ctx)
	if bc.Map == nil { // none read: every environment is unknown (NotFound), never assumed
		bc.Map = &block.PlatformMap{}
	}
	pl, _ := block.ParsePlacement(c.Edit.Values) // CheckDocument accepted its shape
	if out.Refusals = bc.Map.CheckPlacement(pl); len(out.Refusals) > 0 {
		return out, nil
	}
	if pl.Target.Offering != "" {
		if l := bc.Map.Environments[slices.IndexFunc(bc.Map.Environments, func(e block.MapEnvironment) bool { return e.Name == pl.Environment })].Limits; l != nil && l.Offering != nil {
			out.Refusals, out.Notes = p.s.BlockKernel().CheckValues(ctx, block.ParseRef(pl.Target.Offering), l.Offering, nil)
		}
		return out, nil
	}
	if out.Render = block.EnvironmentObjects(c.Name, *bc.Map, pl); out.Render != nil {
		out.Refusals, out.Notes = block.CheckLimits(ctx, pl.Environment, out.Render, bc.OpenAPI)
		d := out.Detail.(DocumentPlan)
		d.Objects = objectsDrift(ctx, bc.Objects, out.Render)
		out.Detail = d
	}
	return out, nil
}

// ObjectDrift is one object a placement carries against the target
// cluster: missing, differs (its labels or spec are not what the plan
// renders) or same.
type ObjectDrift struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	State     string `json:"state" enum:"missing,differs,same"`
}

// ObjectsDrift is what the target cluster runs against the objects a
// placement carries, the drift a profile observe reports and govern checks
// live. Unknown says why it was not read: Objects is then nil, never "no
// drift".
type ObjectsDrift struct {
	Objects []ObjectDrift `json:"objects,omitempty"`
	Unknown string        `json:"unknown,omitempty"`
}

// placementGVR is the resource of each kind a placement renders.
var placementGVR = map[string]schema.GroupVersionResource{
	"Namespace":     {Version: "v1", Resource: "namespaces"},
	"ResourceQuota": {Version: "v1", Resource: "resourcequotas"},
	"LimitRange":    {Version: "v1", Resource: "limitranges"},
	"NetworkPolicy": {Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies"},
}

// objectsDrift compares each of objs with the object of its kind, namespace
// and name dyn reads; nil dyn, or a read that fails, leaves it unknown.
func objectsDrift(ctx context.Context, dyn dynamic.Interface, objs []block.Object) *ObjectsDrift {
	if dyn == nil {
		return &ObjectsDrift{Unknown: "the target cluster was not read, so its drift is unknown"}
	}
	out := &ObjectsDrift{}
	for _, o := range objs {
		meta, _ := o["metadata"].(map[string]any)
		kind, _ := o["kind"].(string)
		name, _ := meta["name"].(string)
		ns, _ := meta["namespace"].(string)
		live, err := dyn.Resource(placementGVR[kind]).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
		state := "same"
		switch {
		case apierrors.IsNotFound(err):
			state = "missing"
		case err != nil:
			return &ObjectsDrift{Unknown: "reading " + kind + " " + path.Join(ns, name) + ": " + err.Error()}
		case !carries(live.Object, o):
			state = "differs"
		}
		out.Objects = append(out.Objects, ObjectDrift{Kind: kind, Namespace: ns, Name: name, State: state})
	}
	return out
}

// carries says whether live holds every label and the spec want sets.
func carries(live, want map[string]any) bool {
	wl, _ := want["metadata"].(map[string]any)["labels"].(map[string]any)
	ll, _, _ := unstructured.NestedStringMap(live, "metadata", "labels")
	for k, v := range wl {
		if ll[k] != v {
			return false
		}
	}
	spec, ok := want["spec"]
	if !ok {
		return true
	}
	got, _, _ := unstructured.NestedFieldNoCopy(live, "spec")
	return reflect.DeepEqual(roundTrip(spec), roundTrip(got))
}

// roundTrip is v as JSON decodes it, so typed and decoded values compare.
func roundTrip(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}
