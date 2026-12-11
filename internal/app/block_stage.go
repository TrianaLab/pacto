package app

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// stagePlanner plans a Stage as a block: its whole document, or one gate
// or gate field set over its newest declaration (block.StageEditPaths),
// diffed against that declaration. The promoter applies the newest
// declaration of each Stage from <registry>/pacto-stages; a Stage a person
// wrote by hand is never overwritten by one.
type stagePlanner struct {
	documentPlanner
	s *Service
}

// Plan is the document plan of c over the Stage's newest declaration. A
// delete or retire plans the empty declaration that removes it.
func (p stagePlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	st := stageStore(c.Registry, c.Name)
	var was map[string]any
	var base string
	if st.repo != "" && c.Name != "" {
		var err error
		if was, base, err = p.s.readDeclaration(ctx, st, ""); err != nil {
			return block.Plan{}, refusal.New(refusal.RegistryUnreadable, st.repo, "reading the Stage "+c.Name+" in "+st.repo+": "+refusal.Cause(ctx, err))
		}
	}
	if c.Action == block.ActionDelete || c.Action == block.ActionRetire {
		return block.Plan{IntentDigest: filesDigest(map[string][]byte{"removed": []byte(c.Name), "base": []byte(base)}),
			Detail: DocumentPlan{Changed: []string{}, Base: base}}, nil
	}
	if e := c.Edit; e != nil && e.Values == nil && len(e.Set) > 0 {
		if was == nil {
			return block.Plan{}, refusal.New(refusal.NotFound, "name", "no Stage "+c.Name+" is published under the registry to set a gate on: pass the whole Stage as values")
		}
		edit := *e
		edit.Values, edit.Set = withSet(was, e.Set), nil
		c.Edit = &edit
	}
	out, err := p.plan(ctx, c, was)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	d := out.Detail.(DocumentPlan)
	d.Base = base
	out.Detail = d
	out.IntentDigest = filesDigest(map[string][]byte{"stage.yaml": out.Declarations, "base": []byte(base)})
	if was == nil {
		out.Notes = handWrittenStage(ctx, BlockCallerOf(ctx).Objects, c)
	}
	return out, nil
}

var (
	stageGVR     = schema.GroupVersionResource{Group: DeliveryGroup, Version: "v1", Resource: "stages"}
	operationGVR = schema.GroupVersionResource{Group: DeliveryGroup, Version: "v1", Resource: "operations"}
)

// stageUses is what uses the Stage block r names: each open operation on
// the Stage its newest declaration applies, which the promoter would
// conclude against a missing Stage. A block never published, or one whose
// newest declaration removed it, has none; a cluster not read is an error,
// never "not in use".
func (s *Service) stageUses(ctx context.Context, r block.Ref) ([]block.Use, error) {
	name := path.Base(r.Repo)
	values, _, err := s.readDeclaration(ctx, stageStore(path.Dir(r.Repo), name), "")
	if err != nil || len(values) == 0 {
		return nil, err
	}
	ns, _ := values["namespace"].(string)
	dyn := BlockCallerOf(ctx).Objects
	if dyn == nil {
		return nil, errors.New("the open operations on the Stage " + ns + "/" + name + " were not read: no cluster is reached")
	}
	list, err := dyn.Resource(operationGVR).Namespace(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	var uses []block.Use
	for _, o := range list.Items {
		stage, _, _ := unstructured.NestedString(o.Object, "spec", "stage")
		env, _, _ := unstructured.NestedString(o.Object, "spec", "environment")
		phase, _, _ := unstructured.NestedString(o.Object, "status", "phase")
		if stage == name && env == "" && phase != string(delivery.PhaseConcluded) {
			uses = append(uses, block.Use{Place: "the open operation " + ns + "/" + o.GetName()})
		}
	}
	return uses, nil
}

// handWrittenStage says whether a Stage of c's name written by hand runs
// where c places it, as dyn reads it, and what publishing c does to it:
// the promoter leaves it as it is unless c adopts it by its uid. A Stage
// not read is said too: adopting one is never silent.
func handWrittenStage(ctx context.Context, dyn dynamic.Interface, c block.Change) []block.Note {
	ns, _ := c.Edit.Values["namespace"].(string)
	adopts, _ := c.Edit.Values["adopts"].(string)
	at := ns + "/" + c.Name
	if dyn == nil {
		return []block.Note{{Code: refusal.StageUnread, Path: "adopts", Message: "whether a Stage " + at + " written by hand runs was not read: the promoter applies this block over one only when adopts names its uid",
			Next: "plan the Stage again from a context that reaches the cluster"}}
	}
	live, err := dyn.Resource(stageGVR).Namespace(ns).Get(ctx, c.Name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case err != nil:
		return []block.Note{{Code: refusal.StageUnread, Path: "adopts", Message: "reading the Stage " + at + ": " + refusal.Cause(ctx, err)}}
	case adopts == string(live.GetUID()):
		return []block.Note{{Code: refusal.StageHandWritten, Path: "adopts", Message: "publishing adopts the Stage " + at + " written by hand: the promoter applies this block over it"}}
	}
	return []block.Note{{Code: refusal.StageHandWritten, Path: "adopts", Message: "a Stage " + at + " written by hand runs (uid " + string(live.GetUID()) + "): the promoter leaves it as it is",
		Next: "set adopts: " + string(live.GetUID()) + " to apply this block over it"}}
}

// Publish signs the Stage as the caller (a person: a Stage's gates and
// autonomy are keys only a person changes) and pushes it as the next
// <name>-<n> of <registry>/pacto-stages, over the declaration the plan read.
func (p stagePlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	if pl.Change.Name == "" {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "name", "a Stage is published by its name, the name of the Stage object: pass one")
	}
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	// The planned document, a set applied: a removal plans none and
	// publishes the empty declaration.
	var values map[string]any
	_ = yaml.Unmarshal(fresh.Declarations, &values) // the plan marshalled it
	return p.s.publishDeclaration(ctx, stageStore(pl.Change.Registry, pl.Change.Name), values, fresh.Detail.(DocumentPlan), a)
}

// withSet is a copy of doc with each dotted key of set applied, in key
// order: a null value removes the key, any other sets it, adding the
// objects on its path.
func withSet(doc, set map[string]any) map[string]any {
	out := roundTrip(doc).(map[string]any) // a copy: a set never writes into the declaration it read
	for _, key := range slices.Sorted(maps.Keys(set)) {
		parts := strings.Split(key, ".")
		m := out
		for _, part := range parts[:len(parts)-1] {
			next, ok := m[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				m[part] = next
			}
			m = next
		}
		if leaf := parts[len(parts)-1]; set[key] == nil {
			delete(m, leaf)
		} else {
			m[leaf] = set[key]
		}
	}
	return out
}
