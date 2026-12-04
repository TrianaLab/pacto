package dashboard

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// fakeDrafts holds pending drafts newest first; err fails every call.
type fakeDrafts struct {
	pending []blockdraft.Draft
	closed  map[string]blockdraft.Closed
	err     error
}

func (f *fakeDrafts) List(context.Context) ([]blockdraft.Draft, error) { return f.pending, f.err }

func (f *fakeDrafts) Get(_ context.Context, id string) (blockdraft.Draft, error) {
	if f.err != nil {
		return blockdraft.Draft{}, f.err
	}
	for _, d := range f.pending {
		if d.ID == id {
			return d, nil
		}
	}
	return blockdraft.Draft{}, blockdraft.NotPending(id)
}

func (f *fakeDrafts) Close(_ context.Context, id, state, by, ref string) error {
	f.closed[id] = blockdraft.Closed{ID: id, State: state, By: by, Ref: ref}
	f.pending = slices.DeleteFunc(f.pending, func(d blockdraft.Draft) bool { return d.ID == id })
	return nil
}

func draftOn(id, name string) blockdraft.Draft {
	return blockdraft.Draft{ID: id, Kind: block.KindService, Name: name, IntentDigest: "sha256:i", Author: "agent", ActorClass: "agent",
		Change: block.Change{Kind: block.KindService, Name: name, Registry: "reg.io/acme"}}
}

// TestBlockDraftRoutes: a shared dashboard lists the pending drafts its
// viewer's view holds, page by page, and counts the rest; a person
// withdraws one and publishes another through the writer, bound to its
// intent digest, which closes it; a hidden draft reads as missing.
func TestBlockDraftRoutes(t *testing.T) {
	expectStatus(t, mapServer(t, Options{Blocks: block.NewKernel(block.Options{})})+"/api/block/drafts", http.StatusNotFound)
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"seen@x": {ResolvedRef: "oci://reg.io/acme/seen@sha256:d"}}})
	st := &fakeDrafts{pending: []blockdraft.Draft{draftOn("3", "seen"), draftOn("2", "hidden"), draftOn("1", "seen")}, closed: map[string]blockdraft.Closed{}}
	w := &fakeBlockWriter{}
	o := Options{Fleet: fleetOf(q), Auth: viewerAuth(false, AuthState{SignedIn: true, User: "ana"}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w, Drafts: st,
		View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil }}
	base := serveOptions(t, o)
	var page BlockDraftList
	getJSON(t, base+"/api/block/drafts?pageSize=1", http.StatusOK, &page)
	if len(page.Drafts) != 1 || page.Drafts[0].ID != "3" || page.Hidden != 1 || page.NextCursor == "" || page.AsOf.IsZero() {
		t.Fatalf("first page = %+v", page)
	}
	var second BlockDraftList
	getJSON(t, base+"/api/block/drafts?pageSize=1&cursor="+page.NextCursor, http.StatusOK, &second)
	if len(second.Drafts) != 1 || second.Drafts[0].ID != "1" || second.NextCursor != "" {
		t.Fatalf("second page = %+v", second)
	}
	getJSON(t, base+"/api/block/drafts?cursor=bad", http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "2"}, http.StatusNotFound, nil)
	var closed BlockDraftClosed
	postJSON(t, base+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "1"}, http.StatusOK, &closed)
	if closed.State != blockdraft.StateWithdrawn || st.closed["1"].By != "ana" {
		t.Fatalf("withdraw = %+v %+v", closed, st.closed)
	}
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "3", ServiceKey: "missing"}, http.StatusNotFound, nil)
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "3"}, http.StatusOK, &closed)
	if closed.State != blockdraft.StatePublished || closed.Ref != "oci://reg.io/acme/seen:draft-1" || !closed.Draft || w.got[0].IntentDigest != "sha256:i" ||
		st.closed["3"].Ref != closed.Ref {
		t.Fatalf("publish = %+v %+v %+v", closed, w.got, st.closed)
	}
	st.pending = append(st.pending, draftOn("4", "seen"))
	w.err = errors.New("registry down")
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "4"}, http.StatusServiceUnavailable, nil)
	if _, ok := st.closed["4"]; ok {
		t.Fatal("a failed publish closed the draft")
	}
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "9"}, http.StatusNotFound, nil)
	st.err = errors.New("drafts unreadable")
	getJSON(t, base+"/api/block/drafts", http.StatusServiceUnavailable, nil)
	anon := serveOptions(t, Options{Fleet: fleetOf(q), Auth: viewerAuth(false, AuthState{}), Blocks: block.NewKernel(block.Options{}), Drafts: st})
	expectStatus(t, anon+"/api/block/drafts", http.StatusForbidden)
	postJSON(t, anon+"/api/block/drafts/publish", BlockDraftInput{ID: "4"}, http.StatusNotFound, nil)
	broken := o
	broken.View = func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, errors.New("view") }
	bb := serveOptions(t, broken)
	expectStatus(t, bb+"/api/block/drafts", http.StatusServiceUnavailable)
	postJSON(t, bb+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "4"}, http.StatusServiceUnavailable, nil)
}

// TestBlockDraftPublishFromSubject: serviceKey reaches the writer as the
// subject the viewer's view shows.
func TestBlockDraftPublishFromSubject(t *testing.T) {
	q := fleet.NewQuery(inferredSnap(t))
	st := &fakeDrafts{pending: []blockdraft.Draft{draftOn("1", "cart")}, closed: map[string]blockdraft.Closed{}}
	w := &fakeBlockWriter{}
	base := serveOptions(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Auth: viewerAuth(true, AuthState{}),
		Blocks: block.NewKernel(block.Options{}), BlockWrites: w, Drafts: st})
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "1", ServiceKey: cartKey}, http.StatusOK, nil)
	if len(w.subjects) != 1 || w.subjects[0] == nil || w.subjects[0].Name != "cart" {
		t.Fatalf("%+v", w.subjects)
	}
}

// TestBlockDraftLocalPerson: a local dashboard names its person local and
// sees every draft.
func TestBlockDraftLocalPerson(t *testing.T) {
	st := &fakeDrafts{pending: []blockdraft.Draft{draftOn("1", "anything")}, closed: map[string]blockdraft.Closed{}}
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), Drafts: st})
	postJSON(t, base+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "1"}, http.StatusOK, nil)
	if st.closed["1"].By != "local" {
		t.Fatalf("%+v", st.closed)
	}
}
