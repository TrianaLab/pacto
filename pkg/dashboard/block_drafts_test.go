package dashboard

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// fakeDrafts holds pending drafts newest first; err fails every call.
type fakeDrafts struct {
	pending []blockdraft.Draft
	closed  map[string]blockdraft.Closed
	err     error
	// closeErr fails every close.
	closeErr error
}

func (f *fakeDrafts) List(context.Context) ([]blockdraft.Draft, error) { return f.pending, f.err }

// Put stores d first, as the newest, under the id "p<n>".
func (f *fakeDrafts) Put(_ context.Context, d blockdraft.Draft) (blockdraft.Draft, error) {
	if f.err != nil {
		return d, f.err
	}
	d.ID = "p" + strconv.Itoa(len(f.pending))
	f.pending = append([]blockdraft.Draft{d}, f.pending...)
	return d, nil
}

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
	if f.closeErr != nil {
		return f.closeErr
	}
	f.closed[id] = blockdraft.Closed{ID: id, State: state, By: by, Ref: ref}
	f.pending = slices.DeleteFunc(f.pending, func(d blockdraft.Draft) bool { return d.ID == id })
	return nil
}

func draftOn(id, name string) blockdraft.Draft {
	return blockdraft.Draft{ID: id, Kind: block.KindService, Name: name, IntentDigest: "sha256:i", Author: "agent", ActorClass: "agent",
		Change: block.Change{Kind: block.KindService, Name: name, Registry: "reg.io/acme"}}
}

// draftHost is a shared dashboard signed in as ana whose viewer's view
// holds seen, over drafts 3 and 1 (seen) and 2 (hidden).
func draftHost(t *testing.T) (string, *fakeDrafts, *fakeBlockWriter, Options) {
	t.Helper()
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"seen@x": {ResolvedRef: "oci://reg.io/acme/seen@sha256:d"}}})
	st := &fakeDrafts{pending: []blockdraft.Draft{draftOn("3", "seen"), draftOn("2", "hidden"), draftOn("1", "seen")}, closed: map[string]blockdraft.Closed{}}
	w := &fakeBlockWriter{}
	o := Options{Fleet: fleetOf(q), Auth: viewerAuth(false, AuthState{SignedIn: true, User: "ana"}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w, Drafts: st,
		View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil }}
	return serveOptions(t, o), st, w, o
}

// TestBlockDraftRoutes: a shared dashboard lists the pending drafts its
// viewer's view holds, page by page, and counts the rest; a person
// withdraws one; a hidden draft reads as missing; a sign-in that names no
// one and a view that cannot be read list nothing.
func TestBlockDraftRoutes(t *testing.T) {
	expectStatus(t, mapServer(t, Options{Blocks: block.NewKernel(block.Options{})})+"/api/block/drafts", http.StatusNotFound)
	base, st, _, o := draftHost(t)
	var page BlockDraftList
	getJSON(t, base+"/api/block/drafts?pageSize=1", http.StatusOK, &page)
	expect(t, len(page.Drafts) == 1 && page.Drafts[0].ID == "3" && page.Hidden == 1 && page.NextCursor != "", "first page = %+v", page)
	var second BlockDraftList
	getJSON(t, base+"/api/block/drafts?pageSize=1&cursor="+page.NextCursor, http.StatusOK, &second)
	expect(t, len(second.Drafts) == 1 && second.Drafts[0].ID == "1" && second.NextCursor == "", "second page = %+v", second)
	getJSON(t, base+"/api/block/drafts?cursor=bad", http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "2"}, http.StatusNotFound, nil)
	var closed BlockDraftClosed
	postJSON(t, base+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "1"}, http.StatusOK, &closed)
	expect(t, closed.State == blockdraft.StateWithdrawn && st.closed["1"].By == "ana", "withdraw = %+v %+v", closed, st.closed)
	st.err = errors.New("drafts unreadable")
	getJSON(t, base+"/api/block/drafts", http.StatusServiceUnavailable, nil)
	anon := serveOptions(t, Options{Fleet: o.Fleet, Auth: viewerAuth(false, AuthState{}), Blocks: block.NewKernel(block.Options{}), Drafts: st})
	expectStatus(t, anon+"/api/block/drafts", http.StatusForbidden)
	postJSON(t, anon+"/api/block/drafts/publish", BlockDraftInput{ID: "4"}, http.StatusNotFound, nil)
	broken := o
	broken.View = func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, errors.New("view") }
	bb := serveOptions(t, broken)
	expectStatus(t, bb+"/api/block/drafts", http.StatusServiceUnavailable)
	postJSON(t, bb+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "4"}, http.StatusServiceUnavailable, nil)
}

// TestBlockDraftPublishRoute: a person publishes a draft in their view as
// pacto block publish --pending does (PublishPending, whatever its kind),
// bound to its intent digest, which closes it; a failed publish closes
// nothing and answers no reference; a missing draft or subject is 404.
func TestBlockDraftPublishRoute(t *testing.T) {
	base, st, w, _ := draftHost(t)
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "3", ServiceKey: "missing"}, http.StatusNotFound, nil)
	var closed BlockDraftClosed
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "3"}, http.StatusOK, &closed)
	expect(t, closed.State == blockdraft.StatePublished && closed.Ref == "oci://reg.io/acme/seen:draft-1" && closed.Draft, "publish = %+v", closed)
	expect(t, len(w.pending) == 1 && w.pending[0].IntentDigest == "sha256:i" && st.closed["3"].Ref == closed.Ref, "%+v %+v", w.pending, st.closed)
	w.err = errors.New("registry down")
	var failed map[string]any
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "1"}, http.StatusServiceUnavailable, &failed)
	_, ok := st.closed["1"]
	expect(t, !ok && failed["ref"] == nil, "a failed publish closed the draft or named a reference: %v", failed)
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "9"}, http.StatusNotFound, nil)
	w.err, st.closeErr = nil, errors.New("close refused")
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "1"}, http.StatusServiceUnavailable, nil)
}

// TestBlockDraftPlanRoute: a person plans a draft in their view again,
// whatever its kind, and gets the plan with the ticket of their signing
// login; a hidden draft is 404 and a refused plan answers its refusal.
func TestBlockDraftPlanRoute(t *testing.T) {
	base, st, w, _ := draftHost(t)
	st.pending = append(st.pending, blockdraft.Draft{ID: "5", Kind: block.KindLadder, IntentDigest: "sha256:i", Author: "agent",
		Change: block.Change{Kind: block.KindLadder, Registry: "reg.io/acme", Edit: &block.Edit{Values: map[string]any{"environments": []any{}}}}})
	var plan BlockPlan
	postJSON(t, base+"/api/block/drafts/plan", BlockDraftWithdrawInput{ID: "5"}, http.StatusOK, &plan)
	expect(t, plan.Kind == string(block.KindLadder) && plan.SignTicket == "ticket" && plan.IntentDigest == "sha256:i", "plan = %+v", plan)
	postJSON(t, base+"/api/block/drafts/plan", BlockDraftWithdrawInput{ID: "2"}, http.StatusNotFound, nil)
	w.err = refusal.New(refusal.NotAllowed, "start", "no")
	postJSON(t, base+"/api/block/drafts/plan", BlockDraftWithdrawInput{ID: "5"}, http.StatusForbidden, nil)
	var closed BlockDraftClosed
	w.err = nil
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "5"}, http.StatusOK, &closed)
	expect(t, w.pending[0].Change.Kind == block.KindLadder && closed.State == blockdraft.StatePublished, "%+v %+v", w.pending, closed)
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

// accessChange is Ask for access: payments/checkout added to the allow
// list of service name.
func accessChange(name string) BlockChangeInput {
	return BlockChangeInput{Kind: string(block.KindService), Name: name, Registry: "reg.io/acme",
		Values: map[string]any{"lgtm": map[string]any{"ingest": map[string]any{"allow": []any{"payments/checkout"}}}}}
}

// TestPersonDraftOnAnyServiceIsStored: a signed-in person stores a draft
// on a service outside their view, planned for them, as actor class
// person; a refused plan and a store that fails store nothing.
func TestPersonDraftOnAnyServiceIsStored(t *testing.T) {
	base, st, w, _ := draftHost(t)
	var d BlockDraftView
	postJSON(t, base+"/api/block/drafts", accessChange("hidden"), http.StatusOK, &d)
	stored := st.pending[0]
	expect(t, d.ActorClass == blockdraft.ActorPerson && d.Author == "ana" && d.AuthorSource == "reviewed" && d.IntentDigest == "sha256:i" && d.Name == "hidden",
		"draft = %+v", d)
	expect(t, stored.ID == d.ID && stored.Change.Edit != nil && stored.Change.Edit.Values["lgtm"] != nil && len(w.got) == 0, "stored = %+v", stored)
	w.err = refusal.New(refusal.NotAllowed, "values", "no")
	postJSON(t, base+"/api/block/drafts", accessChange("seen"), http.StatusForbidden, nil)
	w.err, st.err = nil, errors.New("drafts unreadable")
	postJSON(t, base+"/api/block/drafts", accessChange("seen"), http.StatusServiceUnavailable, nil)
	st.err = nil
	expect(t, len(st.pending) == 4, "a refused or failed draft was stored: %+v", st.pending)
}

// TestOwnerSeesAccessDraftsOnTheirService: the owner of a service, whose
// view holds it, lists the draft another person stored there.
func TestOwnerSeesAccessDraftsOnTheirService(t *testing.T) {
	base, st, _, o := draftHost(t)
	postJSON(t, base+"/api/block/drafts", accessChange("seen"), http.StatusOK, nil)
	o.Auth = viewerAuth(false, AuthState{SignedIn: true, User: "olga", Method: "token"})
	var page BlockDraftList
	getJSON(t, serveOptions(t, o)+"/api/block/drafts", http.StatusOK, &page)
	expect(t, len(page.Drafts) == 3 && page.Drafts[0].ActorClass == blockdraft.ActorPerson && page.Drafts[0].Author == "ana", "page = %+v", page)
	var d BlockDraftView
	postJSON(t, serveOptions(t, o)+"/api/block/drafts", accessChange("seen"), http.StatusOK, &d)
	expect(t, d.AuthorSource == "token" && st.pending[0].Author == "olga", "token draft = %+v", d)
	local := o
	local.Auth = viewerAuth(true, AuthState{})
	postJSON(t, serveOptions(t, local)+"/api/block/drafts", accessChange("seen"), http.StatusOK, &d)
	expect(t, d.AuthorSource == "local" && d.Author == "local", "local draft = %+v", d)
}

// TestAnonymousDraftIsRefused: a caller nobody identified stores nothing.
func TestAnonymousDraftIsRefused(t *testing.T) {
	_, st, _, o := draftHost(t)
	o.Auth = viewerAuth(false, AuthState{})
	postJSON(t, serveOptions(t, o)+"/api/block/drafts", accessChange("seen"), http.StatusForbidden, nil)
	expect(t, len(st.pending) == 3, "an anonymous draft was stored: %+v", st.pending)
}

// TestPublishingAnAccessDraftAsksAFreshSignIn: the owner plans a person's
// draft again and gets the ticket of a signing login, then publishes it
// through the pending path bound to its intent digest.
func TestPublishingAnAccessDraftAsksAFreshSignIn(t *testing.T) {
	base, _, w, _ := draftHost(t)
	var d BlockDraftView
	postJSON(t, base+"/api/block/drafts", accessChange("seen"), http.StatusOK, &d)
	var plan BlockPlan
	postJSON(t, base+"/api/block/drafts/plan", BlockDraftWithdrawInput{ID: d.ID}, http.StatusOK, &plan)
	expect(t, plan.SignTicket == "ticket", "plan = %+v", plan)
	var closed BlockDraftClosed
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: d.ID}, http.StatusOK, &closed)
	expect(t, closed.State == blockdraft.StatePublished && len(w.pending) == 1 && w.pending[0].IntentDigest == "sha256:i", "%+v %+v", closed, w.pending)
}
