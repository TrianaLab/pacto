/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// StageDeclaration is the newest signed declaration of one Stage block in
// <registry>/pacto-stages: its bundle and repo@digest.
type StageDeclaration struct {
	Bundle []byte
	Ref    string
}

// stageBlock is a Stage block the promoter applied: its block name and the
// Stage it wrote.
type stageBlock struct {
	Block     string    `json:"block"`
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	UID       types.UID `json:"uid"`
}

// ownsBlock reports whether a Stage block created or adopted the Stage uid.
func (s managedState) ownsBlock(uid types.UID) bool {
	return uid != "" && slices.ContainsFunc(s.StageBlocks, func(b stageBlock) bool { return b.UID == uid })
}

// created reports whether a placement or a Stage block created (or
// adopted) the Stage uid, so the Flux objects named after it are Pacto's to
// unsuspend and wire.
func (s managedState) created(uid types.UID) bool { return s.owns(uid) || s.ownsBlock(uid) }

// stageBlockPass applies the Stage blocks before the placements are read,
// whether or not the organization index is: it reads the private state and
// the Stages, applies each block (applyStageBlocks) and writes the state
// back when the Stages the blocks own changed. It returns what it could not
// read or apply.
func (r *EnvironmentReconciler) stageBlockPass(ctx context.Context, gateOnly []string) []string {
	if r.Stages == nil {
		return nil
	}
	st := &placementState{gateOnly: gateOnly, byName: map[string]*dv1.Stage{}}
	var err error
	if st.state, err = r.store().readState(ctx); err != nil {
		return []string{"the Stage blocks are not applied: the private state could not be read: " + err.Error()}
	}
	list := &dv1.StageList{}
	if err := r.APIReader.List(ctx, list); err != nil {
		return []string{"the Stage blocks are not applied: the Stages could not be listed: " + err.Error()}
	}
	for i := range list.Items {
		st.byName[list.Items[i].Namespace+"/"+list.Items[i].Name] = &list.Items[i]
	}
	was := slices.Clone(st.state.StageBlocks)
	r.applyStageBlocks(ctx, st)
	if !slices.Equal(was, st.state.StageBlocks) {
		err := r.store().writeState(ctx, st.state)
		if apierrors.IsNotFound(err) { // the first pass: no placements written yet
			b, _ := json.Marshal(st.state) // plain strings: Marshal cannot fail
			err = r.writeConfigMap(ctx, delivery.PlacementsConfigMap, map[string]string{stateKey: string(b)})
		}
		if err != nil {
			st.unread = append(st.unread, "the Stages the blocks own could not be recorded: "+err.Error())
		}
	}
	return append(st.unread, st.missed...)
}

// applyStageBlocks applies the newest declaration of each Stage block a
// person published (Stages), as the platform map and the placements are
// read: verified under the approver signers and never older than one read
// before. The block owns the Stage it created, which the private state
// records by UID; a hand-written Stage of that name stays as it is unless
// the declaration adopts it by its UID, and a Stage Pacto created from a
// placement is never written over. The empty declaration deletes the
// Stage the block created. What it could not apply is said in the pass.
func (r *EnvironmentReconciler) applyStageBlocks(ctx context.Context, st *placementState) {
	if r.Stages == nil {
		return
	}
	decls, err := r.Stages(ctx)
	switch {
	case err != nil:
		st.unread = append(st.unread, "the published Stages could not be read: "+err.Error())
		return
	case len(decls) > 0 && len(r.Policy.Signers) == 0:
		st.unread = append(st.unread, "the published Stages are not applied: no approver signer is configured to verify them")
		return
	case len(decls) > 0 && len(st.gateOnly) > 0:
		st.unread = append(st.unread, "the published Stages are not applied: promotion is owned by another tool here")
		return
	}
	for _, name := range slices.Sorted(maps.Keys(decls)) {
		if why := r.applyStageBlock(ctx, st, name, decls[name]); why != "" {
			st.missed = append(st.missed, "the Stage block "+name+" is not applied: "+why)
		}
	}
	// A block no longer published at all (its repository or every tag of
	// it deleted) retires the Stage it created, as its empty declaration
	// would.
	for i, b := range slices.Backward(st.state.StageBlocks) {
		if decls[b.Block].Bundle == nil {
			if why := r.deleteStageBlock(ctx, st, i); why != "" {
				st.missed = append(st.missed, "the Stage block "+b.Block+" is no longer published: "+why)
			}
		}
	}
}

// applyStageBlock applies the Stage block name declares in d, or says why
// it did not.
func (r *EnvironmentReconciler) applyStageBlock(ctx context.Context, st *placementState, name string, d StageDeclaration) string {
	values, tag, err := r.verifiedStage(ctx, name, d.Bundle)
	if err != nil {
		return err.Error()
	}
	owned := slices.IndexFunc(st.state.StageBlocks, func(b stageBlock) bool { return b.Block == name })
	ns, _ := values["namespace"].(string)
	if owned >= 0 && (len(values) == 0 || st.state.StageBlocks[owned].Namespace != ns) {
		if why := r.deleteStageBlock(ctx, st, owned); why != "" || len(values) == 0 {
			return why
		}
		owned = -1
	}
	if len(values) == 0 {
		return ""
	}
	spec, err := stageSpecOf(values["spec"])
	if err != nil {
		return "its spec cannot be read: " + err.Error()
	}
	want := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name,
		// The delivery managed label: promoter-managed admits a promoter
		// write of a Stage that carries it, as a placement's Stage does.
		Labels: merged(merged(delivery.ManagedLabels(spec.Service, spec.Environment), pactoLabels(spec.Service, spec.Environment)),
			map[string]string{block.LabelBlock: name, block.LabelBlockVersion: tag}),
		Annotations: map[string]string{block.AnnotationSource: d.Ref}}, Spec: spec}
	cur := st.byName[ns+"/"+name]
	if cur == nil {
		return r.createStageBlock(ctx, st, name, owned, want)
	}
	adopts, _ := values["adopts"].(string)
	if why := st.state.stageBlockOver(cur, owned, adopts); why != "" {
		return why
	}
	if why := r.updateStageBlock(ctx, st, name, cur, want); why != "" {
		return why
	}
	if owned < 0 { // adopted, by the UID a person's declaration names
		st.state.StageBlocks = append(st.state.StageBlocks, stageBlock{Block: name, Namespace: ns, Name: name, UID: cur.UID})
	}
	return ""
}

// updateStageBlock writes want's labels, annotations and spec over cur, the
// Stage the block applies to. startLevel is fixed at creation: the Stage
// keeps the one it started on, so the rest of the block applies, and only an
// autonomy operation a person approves moves its level, which the pass says.
func (r *EnvironmentReconciler) updateStageBlock(ctx context.Context, st *placementState, name string, cur, want *dv1.Stage) string {
	spec, at := want.Spec, cur.Namespace+"/"+cur.Name
	if declared := spec.StartLevel; declared != "" && declared != cur.Spec.StartLevel {
		st.missed = append(st.missed, "the Stage block "+name+" declares startLevel "+string(declared)+" and the Stage "+at+" started on "+
			string(cur.Spec.StartLevel)+": a start level applies when the block creates the Stage; propose "+delivery.TypeAutonomy+" to move its level")
	}
	spec.StartLevel = cur.Spec.StartLevel
	next := cur.DeepCopy()
	next.Labels, next.Annotations, next.Spec = merged(next.Labels, want.Labels), merged(next.Annotations, want.Annotations), spec
	if !equality.Semantic.DeepEqual(next, cur) {
		if err := r.Client.Patch(ctx, next, client.MergeFrom(cur)); err != nil {
			return "the Stage " + at + " could not be updated: " + err.Error()
		}
	}
	return ""
}

// stageBlockOver is why the block whose entry is owned (-1 for none) does
// not write over cur, "" when it does: cur is the Stage it created, or a
// Stage written by hand whose uid adopts names. A Stage Pacto created from
// a placement is never written over.
func (s managedState) stageBlockOver(cur *dv1.Stage, owned int, adopts string) string {
	at := cur.Namespace + "/" + cur.Name
	switch {
	case s.owns(cur.UID):
		return "the Stage " + at + " is one Pacto created from a placement; the block writes no Stage over it"
	case owned >= 0 && s.StageBlocks[owned].UID != cur.UID:
		return "the Stage " + at + " is no longer the one the block created; it stays as it is"
	case owned < 0 && types.UID(adopts) != cur.UID:
		return "a Stage " + at + " written by hand exists (uid " + string(cur.UID) + "); it stays as it is: plan the stage again with adopts: " +
			string(cur.UID) + " to apply the block over it"
	}
	return ""
}

// verifiedStage is the Stage name's bundle declares and the tag it was
// signed for: signed by a person the approver signers name, no older than
// one read before. An agent never publishes a Stage.
func (r *EnvironmentReconciler) verifiedStage(ctx context.Context, name string, bundle []byte) (map[string]any, string, error) {
	d, err := settings.Verified(bundle, string(block.KindStage), r.Policy)
	switch {
	case err != nil:
		return nil, "", err
	case d.Agent:
		return nil, "", errors.New("an agent published it, and only a person changes a Stage")
	}
	if why := r.kept.older(ctx, r.loadTags, "stage/"+name, d.Tag); why != "" {
		return nil, "", errors.New(why)
	}
	var values map[string]any
	if err := yaml.Unmarshal([]byte(d.Values), &values); err != nil {
		return nil, "", err
	}
	return values, d.Tag, nil
}

// stageSpecOf decodes v, the declaration's spec, strictly: a field the
// Stage does not have is refused, never dropped.
func stageSpecOf(v any) (delivery.StageSpec, error) {
	var spec delivery.StageSpec
	b, err := json.Marshal(v)
	if err != nil {
		return spec, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return spec, dec.Decode(&spec)
}

// createStageBlock creates want for the block name and records its UID,
// replacing the entry at owned (a Stage the block created that is gone).
func (r *EnvironmentReconciler) createStageBlock(ctx context.Context, st *placementState, name string, owned int, want *dv1.Stage) string {
	if err := r.Client.Create(ctx, want); err != nil {
		return "the Stage " + want.Namespace + "/" + want.Name + " could not be created: " + err.Error()
	}
	b := stageBlock{Block: name, Namespace: want.Namespace, Name: want.Name, UID: want.UID}
	if owned >= 0 {
		st.state.StageBlocks[owned] = b
	} else {
		st.state.StageBlocks = append(st.state.StageBlocks, b)
	}
	st.byName[want.Namespace+"/"+want.Name] = want
	st.stages = append(st.stages, delivery.StageObject{Metadata: delivery.ObjectMeta{Name: want.Name, Namespace: want.Namespace, Labels: want.Labels}, Spec: want.Spec})
	return ""
}

// deleteStageBlock deletes the Stage the block at i created, when it is
// still that one, with the Flux objects Pacto created for it
// (ensureBlockApplier), and forgets it. Flux's deletionPolicy Orphan keeps
// what they applied.
// ponytail: the service's deployer identity stays (uninstall removes it);
// drop it here once two Stage blocks of one service sharing a namespace are
// told apart.
func (r *EnvironmentReconciler) deleteStageBlock(ctx context.Context, st *placementState, i int) string {
	b := st.state.StageBlocks[i]
	if err := r.store().deleteOwned(ctx, managedObject{Kind: kindStage, Namespace: b.Namespace, Name: b.Name, UID: b.UID}); err != nil {
		return "the Stage " + b.Namespace + "/" + b.Name + " could not be deleted: " + err.Error()
	}
	for _, o := range st.state.fluxObjects(b.Namespace, b.Name) {
		if err := r.store().deleteOwned(ctx, o); err != nil {
			return "the " + o.Kind + " " + o.Namespace + "/" + o.Name + " could not be deleted: " + err.Error()
		}
		st.state.drop(o)
	}
	st.state.StageBlocks = slices.Delete(st.state.StageBlocks, i, i+1)
	return ""
}
