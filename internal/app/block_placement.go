package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/glossary"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
// the objects its target carries, and what publishing it does to a
// placement policy pushed by hand.
func (p placementPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Action == block.ActionDelete || c.Action == block.ActionRetire {
		return p.removal(ctx, c), nil
	}
	out, err := p.plan(ctx, c, nil)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	out, err = p.planTarget(ctx, c, out)
	if err == nil {
		adopts, _ := c.Edit.Values["adopts"].(string)
		out.Notes = append(out.Notes, handWrittenPolicy(ctx, BlockCallerOf(ctx).Delivery, adopts)...)
	}
	return out, err
}

// handWrittenPolicy says whether a placement policy pushed by hand sits at
// the tag placement beside the hub's delivery policy, as d reads it, and
// what publishing does to it: the block adopts it when adopts names its
// digest. A policy not read is said too: adopting one is never silent. No
// delivery client reads no hub, so there is nothing to say.
func handWrittenPolicy(ctx context.Context, d *Delivery, adopts string) []block.Note {
	if d == nil {
		return nil
	}
	pol, digest, err := d.placementPolicy(ctx)
	switch {
	case err != nil:
		return []block.Note{{Code: refusal.PlacementHandWritten, Path: "adopts", Message: "whether a placement policy pushed by hand sits at the tag " +
			delivery.PlacementPolicyTag + " was not read (" + refusal.Cause(ctx, err) + "): this block adopts one only when adopts names its digest"}}
	case pol == nil:
		return nil
	case adopts == digest:
		return []block.Note{{Code: refusal.PlacementHandWritten, Path: "adopts", Message: "publishing adopts the placement policy " + digest +
			" pushed by hand at the tag " + delivery.PlacementPolicyTag + ": it becomes this signed block's declaration"}}
	}
	return []block.Note{{Code: refusal.PlacementHandWritten, Path: "adopts", Message: "a placement policy pushed by hand sits at the tag " +
		delivery.PlacementPolicyTag + " (" + digest + "): no block owns it", Next: "set adopts: " + digest + " to adopt it into this block"}}
}

// planTarget checks the document plan out of c against the platform map,
// with the objects its target carries.
func (p placementPlanner) planTarget(ctx context.Context, c block.Change, out block.Plan) (block.Plan, error) {
	bc := BlockCallerOf(ctx)
	if bc.Map == nil { // none read: every environment is unknown (NotFound), never assumed
		bc.Map = &block.PlatformMap{}
	}
	pl, _ := block.ParsePlacement(c.Edit.Values) // CheckDocument accepted its shape
	if out.Refusals = bc.Map.CheckPlacement(pl); len(out.Refusals) > 0 {
		return out, nil
	}
	l := bc.Map.Environments[slices.IndexFunc(bc.Map.Environments, func(e block.MapEnvironment) bool { return e.Name == pl.Environment })].Limits
	if pl.Target.Offering != "" {
		if l != nil && l.Offering != nil {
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
	if l != nil && l.IngressClassName != "" {
		r, n := ingressClass(ctx, bc.Objects, pl.Environment, l.IngressClassName)
		out.Refusals, out.Notes = append(out.Refusals, r...), append(out.Notes, n...)
	}
	return out, nil
}

// removal is the plan of a placement's delete: the kernel lets it through
// only once the map no longer lists its environment, and a name no placement
// was published under has nothing to remove (NotFound).
func (p placementPlanner) removal(ctx context.Context, c block.Change) block.Plan {
	if c.Registry != "" && c.Name != "" {
		if doc, _, err := p.s.readDeclaration(ctx, placementStore(c.Registry, c.Name), ""); err == nil && doc == nil {
			return block.Plan{Refusals: []refusal.Refusal{*refusal.New(refusal.NotFound, "name", "no placement "+c.Name+" is published under "+c.Registry+": there is nothing to remove")}}
		}
	}
	return removalPlan(c)
}

// Publish signs the placement as the caller (a person: where an
// environment runs is a key only a person changes) and pushes it as the
// next <name>-<n> of <registry>/pacto-placements, which the promoter reads.
func (p placementPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	st := placementStore(pl.Change.Registry, pl.Change.Name)
	switch {
	case pl.Change.Name == "":
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "name", "a placement is published by its name: pass one")
	case st.repo != "":
		d := fresh.Detail.(DocumentPlan)
		if _, d.Base, err = p.s.readDeclaration(ctx, st, ""); err != nil {
			return block.Ref{}, refusal.New(refusal.RegistryUnreadable, st.repo, "reading the placement "+pl.Change.Name+" in "+st.repo+": "+err.Error())
		}
		fresh.Detail = d
	}
	var values map[string]any // a removal publishes the empty declaration
	if pl.Change.Edit != nil {
		values = pl.Change.Edit.Values
	}
	return p.s.publishDeclaration(ctx, st, values, fresh.Detail.(DocumentPlan), a)
}

// listPlacements is one page of the placements published under the
// caller's registry, each its newest declaration.
func (s *Service) listPlacements(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	return s.listNamed(ctx, q, block.KindPlacement, oci.PlacementsRepository, placementStore)
}

// listNamed is one page of the declarations of kind published under the
// caller's registry in repository, one <name>-<n> tag each: every name's
// newest declaration, but the empty one that removed it.
func (s *Service) listNamed(ctx context.Context, q block.ListQuery, kind block.Kind, repository string, store func(registry, name string) declStore) (block.ListPage, error) {
	registry := contract.TrimOCIScheme(cmp.Or(q.Registry, BlockCallerOf(ctx).Declare.Registry))
	repo := installationRepo(registry, repository)
	word := glossary.Noun(string(kind), 0) // the gates, the Stages: never "policys"
	if repo == "" {
		return block.ListPage{}, refusal.New(refusal.NoRegistry, "--registry", "the "+word+" are read from <registry>/"+repository+": "+refusal.NameRegistry)
	}
	r, err := s.writeRepo(nil, repo)
	var tags []string
	if err == nil {
		tags, err = declarationTags(ctx, r, "")
	}
	if err != nil {
		return block.ListPage{}, refusal.New(refusal.RegistryUnreadable, repo, "listing the "+word+" in "+repo+": "+err.Error())
	}
	names, newest := newestDeclarations(tags)
	start, err := strconv.Atoi(cmp.Or(q.Cursor, "0"))
	if err != nil || start < 0 || start > len(names) {
		return block.ListPage{}, refusal.New(refusal.ArgumentInvalid, "cursor", fmt.Sprintf("The argument cursor %q is no position in these %d %s: pass the next a page answered", q.Cursor, len(names), word))
	}
	var page block.ListPage
	for i := start; i < len(names); i++ {
		if len(page.Blocks) == q.Limit {
			page.Next = strconv.Itoa(i)
			break
		}
		values, dgst, err := s.readDeclaration(ctx, store(registry, names[i]), newest[names[i]])
		if err != nil {
			page.Partial = "reading the " + string(kind) + " " + names[i] + " in " + repo + ": " + err.Error()
			continue
		}
		if len(values) == 0 { // the empty declaration removed it
			continue
		}
		doc, _ := yaml.Marshal(values) // decoded values always marshal
		page.Blocks = append(page.Blocks, block.Block{Ref: block.Ref{Repo: repo, Version: newest[names[i]], Digest: dgst}, Kind: kind,
			Name: names[i], Version: newest[names[i]], Files: map[string][]byte{string(kind) + ".yaml": doc}})
	}
	return page, nil
}

// newestDeclarations is the name of each <name>-<n> declaration tags hold,
// sorted, and the newest tag of each.
func newestDeclarations(tags []string) ([]string, map[string]string) {
	newest := map[string]string{}
	for _, t := range tags {
		name := t[:max(strings.LastIndex(t, "-"), 0)]
		if _, seen := newest[name]; seen || name == "" {
			continue
		}
		newest[name], _ = delivery.NewestTag(tags, name+"-") // "" for a tag no declaration carries
	}
	var names []string
	for n, t := range newest {
		if t != "" {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names, newest
}

var ingressClassGVR = schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "ingressclasses"}

// ingressClass is NotFound when the target cluster dyn reads serves no
// IngressClass name, and a LimitsUnchecked note when it was not read.
func ingressClass(ctx context.Context, dyn dynamic.Interface, env, name string) ([]refusal.Refusal, []block.Note) {
	at := "environments." + env + ".limits.ingressClassName"
	why := "the target cluster is not reachable from here"
	if dyn != nil {
		_, err := dyn.Resource(ingressClassGVR).Get(ctx, name, metav1.GetOptions{})
		switch {
		case err == nil:
			return nil, nil
		case apierrors.IsNotFound(err):
			return []refusal.Refusal{*refusal.New(refusal.NotFound, at, "the target cluster serves no IngressClass "+name)}, nil
		}
		why = "reading IngressClass " + name + ": " + refusal.Cause(ctx, err)
	}
	return nil, []block.Note{{Code: refusal.LimitsUnchecked, Path: at, Message: "the ingress class of " + env + " is unchecked: " + why,
		Next: "plan the placement again from a context that reaches the target cluster"}}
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
			return &ObjectsDrift{Unknown: "reading " + kind + " " + path.Join(ns, name) + ": " + refusal.Cause(ctx, err)}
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
