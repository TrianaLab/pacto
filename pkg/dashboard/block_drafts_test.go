package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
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
	o := Options{Fleet: fleetOf(q), Auth: viewerAuth(false, AuthState{SignedIn: true, User: "ana", Groups: []string{"payments"}}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w, Drafts: st,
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

// askDrafts is a drafts store that keeps a person's ask.
type askDrafts struct {
	fakeDrafts
	put []blockdraft.Draft
}

func (a *askDrafts) Put(_ context.Context, d blockdraft.Draft) (blockdraft.Draft, error) {
	if a.err != nil {
		return blockdraft.Draft{}, a.err
	}
	d.ID = "ask-1"
	a.put = append(a.put, d)
	return d, nil
}

// askPlanner plans every change with one intent digest.
type askPlanner struct{}

func (askPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	return block.Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: "sha256:ask"}, nil
}

func (askPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, errors.New("an ask publishes nothing")
}

// TestBlockDraftAsk: a store that keeps asks serves POST
// /api/block/drafts/ask; a change outside the viewer's view is refused and
// stores nothing, and one in view is stored named by the person who asked.
func TestBlockDraftAsk(t *testing.T) {
	expectStatus(t, mapServer(t, Options{Blocks: block.NewKernel(block.Options{}), Drafts: &fakeDrafts{}})+"/api/block/drafts/ask", http.StatusNotFound)
	_, _, _, o := draftHost(t)
	st := &askDrafts{fakeDrafts: fakeDrafts{closed: map[string]blockdraft.Closed{}}}
	o.Drafts, o.Blocks = st, block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: askPlanner{}}})
	base := serveOptions(t, o)
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "hidden", Action: "delete", Registry: "reg.io/acme"}, http.StatusForbidden, nil)
	expect(t, len(st.put) == 0, "a hidden change was stored: %+v", st.put)
	var v BlockDraftView
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Registry: "reg.io/acme", Edit: map[string]any{"service.lifecycle.deprecated": "2026-12-11"}}, http.StatusOK, &v)
	expect(t, v.ID == "ask-1" && v.Author == "ana" && v.ActorClass == "person" && v.IntentDigest == "sha256:ask" && len(st.put) == 1, "ask = %+v", v)
}

// TestBlockDraftAskEdges: an ask nobody signed in for, a view that cannot be
// read, a delete the kernel refuses and a store that fails store nothing; a
// local dashboard asks as local and a service account asks as an agent.
func TestBlockDraftAskEdges(t *testing.T) {
	_, _, _, o := draftHost(t)
	o.Blocks = block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: askPlanner{}}})
	seen := BlockChangeInput{Kind: "service", Name: "seen", Registry: "reg.io/acme", Edit: map[string]any{"service.lifecycle.deprecated": "2026-12-11"}}
	ask := func(o Options, in BlockChangeInput, want int) BlockDraftView {
		t.Helper()
		var v BlockDraftView
		postJSON(t, serveOptions(t, o)+"/api/block/drafts/ask", in, want, map[bool]any{true: &v, false: nil}[want == http.StatusOK])
		return v
	}
	o.Drafts = &askDrafts{fakeDrafts: fakeDrafts{closed: map[string]blockdraft.Closed{}}}
	anonymous := o
	anonymous.Auth = viewerAuth(false, AuthState{})
	ask(anonymous, seen, http.StatusForbidden)
	refused := BlockChangeInput{Kind: "service", Name: "seen", Action: "delete", Registry: "reg.io/acme"}
	ask(o, refused, http.StatusUnprocessableEntity)
	agent := o
	agent.Auth = viewerAuth(false, AuthState{SignedIn: true, User: "system:serviceaccount:pacto:pay-agent"})
	expect(t, ask(agent, seen, http.StatusOK).ActorClass == "agent", "a service account asks as an agent")
	// SEC-C2-AGENT-03: an OIDC agent in the installation's configured agentGroups asks as an agent, not a person
	oidc := o
	oidc.Auth = viewerAuth(false, AuthState{SignedIn: true, User: "bot@acme.io", Groups: []string{"ai-agents"}})
	f := &fakeDelivery{policy: &delivery.ClassPolicy{AgentGroups: []string{"ai-agents"}}}
	oidc.Delivery = func(*http.Request) (DeliveryAPI, error) { return f, nil }
	expect(t, ask(oidc, seen, http.StatusOK).ActorClass == "agent", "a configured agent group asks as an agent")
	broken := o
	broken.View = func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, errors.New("view down") }
	ask(broken, seen, http.StatusServiceUnavailable)
	failing := o
	failing.Drafts = &askDrafts{fakeDrafts: fakeDrafts{closed: map[string]blockdraft.Closed{}, err: errors.New("store down")}}
	ask(failing, seen, http.StatusServiceUnavailable)
	local := o
	local.Auth, local.View = viewerAuth(true, AuthState{}), nil
	expect(t, ask(local, seen, http.StatusOK).Author == "local", "a local dashboard asks as local")
}

// joinDrafts keeps asks under increasing ids, listing them newest first.
type joinDrafts struct {
	fakeDrafts
	putErr error
}

func (j *joinDrafts) Put(_ context.Context, d blockdraft.Draft) (blockdraft.Draft, error) {
	if j.putErr != nil {
		return d, j.putErr
	}
	d.ID = "ask-" + strconv.Itoa(len(j.closed)+len(j.pending)+1)
	j.pending = append([]blockdraft.Draft{d}, j.pending...)
	return d, nil
}

// TestBlockDraftAskJoinsOpenDraft: the one draft rule (cold test 12 B4). An
// adapter change then an accounts change of one offering end in one draft
// holding both, recording the revision it was planned on, and the first is
// closed into it; a change that cannot join it, and a draft whose block was
// published again since, are refused with the draft's id.
func TestBlockDraftAskJoinsOpenDraft(t *testing.T) {
	_, _, _, o := draftHost(t)
	reg := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/seen", Digest: "sha256:1"}, Kind: block.KindService, Name: "seen"}}}
	st := &joinDrafts{fakeDrafts: fakeDrafts{closed: map[string]blockdraft.Closed{}}}
	o.Drafts, o.BlockRegistry = st, "reg.io/acme"
	o.Blocks = block.NewKernel(block.Options{Registry: reg, Planners: map[block.Kind]block.Planner{block.KindService: askPlanner{}}})
	base := serveOptions(t, o)
	var first, second BlockDraftView
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.summary": "on aws"}}, http.StatusOK, &first)
	expect(t, first.ID == "ask-1" && first.BaseDigest == "sha256:1" && first.Joined == "" && slices.Equal(first.Fields, []string{"service.summary"}), "first = %+v", first)
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.owner.dri": "ana"}}, http.StatusOK, &second)
	expect(t, second.Joined == "ask-1" && slices.Equal(second.Fields, []string{"service.owner.dri", "service.summary"}), "second = %+v", second)
	expect(t, len(st.pending) == 1 && st.pending[0].ID == second.ID && st.closed["ask-1"].State == blockdraft.StateWithdrawn && st.closed["ask-1"].Ref == "joined into "+second.ID,
		"pending = %+v closed = %+v", st.pending, st.closed)
	set := st.pending[0].Change.Edit.Set
	expect(t, set["service.summary"] == "on aws" && set["service.owner.dri"] == "ana", "the joined draft holds %+v", set)
	var bad map[string]any
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Action: "delete"}, http.StatusUnprocessableEntity, &bad)
	expect(t, strings.Contains(fmt.Sprint(bad), "Conflicts with your open draft on it: this change cannot join it. Add to it or withdraw it"), "%v", bad)
	reg.blocks = append(reg.blocks, block.Block{Ref: block.Ref{Repo: "reg.io/acme/seen", Digest: "sha256:2"}})
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.lifecycle.sunset": "2027-01-01"}}, http.StatusUnprocessableEntity, &bad)
	expect(t, strings.Contains(fmt.Sprint(bad), "was published again since it was planned"), "%v", bad)
	st.err = errors.New("store down")
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.lifecycle.sunset": "2027-01-01"}}, http.StatusServiceUnavailable, nil)
	st.err, st.putErr = nil, errors.New("put refused")
	st.pending[0].BaseDigest = "sha256:2"
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.lifecycle.sunset": "2027-01-01"}}, http.StatusServiceUnavailable, nil)
	st.putErr, st.closeErr = nil, errors.New("close refused")
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.lifecycle.sunset": "2027-01-01"}}, http.StatusServiceUnavailable, nil)
}

// TestBlockDraftPlanBase: a draft's review diffs against the revision it was
// planned on (cold test 12 B5): the plan answers that revision's
// declarations, a one-field draft differs from it in that field alone, a
// draft whose block moved since is refused as stale and an edit whose base
// cannot be read is refused rather than compared with nothing.
func TestBlockDraftPlanBase(t *testing.T) {
	reg := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/seen", Digest: "sha256:1"}, Kind: block.KindService, Name: "seen",
		Files: map[string][]byte{"pacto.yaml": []byte("service:\n  name: seen\n"), "a.json": []byte(`{"was":1}`)}}}}
	_, st, _, o := draftHost(t)
	o.Blocks = block.NewKernel(block.Options{Registry: reg})
	o.BlockWrites = baseWriter{o.BlockWrites.(*fakeBlockWriter)}
	base := serveOptions(t, o)
	st.pending[0].BaseDigest = "sha256:1"
	var plan BlockPlan
	postJSON(t, base+"/api/block/drafts/plan", BlockDraftWithdrawInput{ID: "3"}, http.StatusOK, &plan)
	expect(t, plan.Base == "service:\n  name: seen\n" && plan.BaseFiles["a.json"] == `{"was":1}` && len(plan.BaseFiles) == 1, "base = %q %v", plan.Base, plan.BaseFiles)
	// cold test 15 B2: the declarations and each file diff against that revision, field by field
	expect(t, slices.Equal(plan.Changes, []block.FieldChange{{Key: "service.name", From: "seen"}, {Key: "was", From: "1"}}), "changes = %+v", plan.Changes)
	st.pending[0].BaseDigest = "sha256:0"
	var bad map[string]any
	postJSON(t, base+"/api/block/drafts/plan", BlockDraftWithdrawInput{ID: "3"}, http.StatusUnprocessableEntity, &bad)
	expect(t, strings.Contains(fmt.Sprint(bad), "was published again since this draft was planned"), "%v", bad)
	reg.blocks = nil
	st.pending[0].BaseDigest = "sha256:1"
	// a draft whose head is gone since is still refused rather than compared with an empty document
	postJSON(t, base+"/api/block/drafts/plan", BlockDraftWithdrawInput{ID: "3"}, http.StatusUnprocessableEntity, &bad)
	expect(t, strings.Contains(fmt.Sprint(bad), "Pacto cannot read the published revision this change edits"), "%v", bad)
}

// baseWriter plans every change at the head sha256:1.
type baseWriter struct{ *fakeBlockWriter }

func (b baseWriter) PlanPending(r *http.Request, c block.Change) (block.Plan, string, error) {
	p, t, err := b.fakeBlockWriter.PlanPending(r, c)
	p.BaseDigest, p.Change = "sha256:1", c
	return p, t, err
}

// permWriter refuses every publish but a service's.
type permWriter struct{ *fakeBlockWriter }

func (permWriter) MayPublish(_ *http.Request, c block.Change) error {
	if c.Kind == block.KindService {
		return nil
	}
	return refusal.New(refusal.NotAllowed, "kind", "only team platform publishes a "+string(c.Kind))
}

// TestBlockDraftPublishPermission: one check decides who publishes a draft
// (cold test 12 B8): its author may not approve their own, the writer's
// permission refuses a person who may not publish its block, and the
// listing says why for each draft, as the publish refuses it.
func TestBlockDraftPublishPermission(t *testing.T) {
	_, st, w, o := draftHost(t)
	o.BlockWrites = permWriter{w}
	st.pending = append(st.pending, blockdraft.Draft{ID: "0", Kind: block.KindService, Name: "seen", Author: "ana", ActorClass: "person", Change: block.Change{Kind: block.KindService, Name: "seen", Registry: "reg.io/acme"}},
		blockdraft.Draft{ID: "00", Kind: block.KindOffering, Name: "seen", Author: "bob", ActorClass: "person", Change: block.Change{Kind: block.KindOffering, Name: "seen", Registry: "reg.io/acme"}})
	base := serveOptions(t, o)
	var l BlockDraftList
	getJSON(t, base+"/api/block/drafts", http.StatusOK, &l)
	why := map[string]string{}
	for _, d := range l.Drafts {
		why[d.ID] = d.NotPublishable
	}
	expect(t, why["3"] == "" && strings.HasPrefix(why["0"], "You planned this draft yourself") && why["00"] == "Only team platform publishes a offering.", "why = %v", why)
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "0"}, http.StatusForbidden, nil)
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "00"}, http.StatusForbidden, nil)
	expect(t, len(w.pending) == 0, "a refused draft was published: %+v", w.pending)
	postJSON(t, base+"/api/block/drafts/publish", BlockDraftInput{ID: "3"}, http.StatusOK, nil)
	o.BlockWrites = errPermWriter{w}
	getJSON(t, serveOptions(t, o)+"/api/block/drafts", http.StatusOK, &l)
	expect(t, l.Drafts[0].NotPublishable == "cannot tell", "%+v", l.Drafts[0])
}

// errPermWriter cannot tell who may publish.
type errPermWriter struct{ *fakeBlockWriter }

func (errPermWriter) MayPublish(*http.Request, block.Change) error { return errors.New("cannot tell") }

// TestChangedFields: a draft's fields are every path it sets or resets, the
// values and per-environment values it fills and the ranges it accepts,
// sorted once each; a change with no edit names none.
func TestChangedFields(t *testing.T) {
	c := block.Change{Edit: &block.Edit{Set: map[string]any{"b": 1}, Reset: []string{"a", "b"}, Values: map[string]any{"v": 1},
		Environments: map[string]map[string]any{"prod": {"w": 2}}, Accept: []block.AcceptRange{{Field: "dependencies.x"}}}}
	got := changedFields(c)
	expect(t, slices.Equal(got, []string{"a", "b", "dependencies.x", "environments.prod.w", "values.v"}), "fields = %v", got)
	expect(t, changedFields(block.Change{}) == nil, "a change with no edit names fields")
}

// TestPlanViewSaysEachMeaningOnce: two codes of one meaning, or one code
// twice, say it once (cold test 12 C22: a wall of repeated words).
func TestPlanViewSaysEachMeaningOnce(t *testing.T) {
	e, _ := refusal.Lookup(refusal.NotAllowed)
	v := planView(block.Plan{NeedsPerson: []refusal.Code{refusal.NotAllowed, refusal.NotAllowed}}, "")
	expect(t, v.NeedsPersonWhy == e.Meaning && len(v.NeedsPerson) == 2, "why = %q", v.NeedsPersonWhy)
}

// TestPlainPublishPermission: the plain publish and a set ask the same
// permission check a draft's publish asks (cold test 12 B8): a person who
// may not publish an offering is refused on the server, a service passes.
func TestPlainPublishPermission(t *testing.T) {
	_, _, w, o := draftHost(t)
	o.BlockWrites = permWriter{w}
	base := serveOptions(t, o)
	off := BlockChangeInput{Kind: "offering", Name: "pg", Edit: map[string]any{"summary": "x"}}
	// the plan reads the same check, so the page disables what the server refuses
	var pl BlockPlan
	postJSON(t, base+"/api/block/plan", off, http.StatusOK, &pl)
	expect(t, pl.NotPublishable == "Only team platform publishes a offering.", "plan = %+v", pl)
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: off, IntentDigest: "sha256:i"}, http.StatusForbidden, nil)
	var set BlockPublishedSet
	postJSON(t, base+"/api/block/publish/set", BlockPublishSetInput{Changes: []BlockPublishInput{{BlockChangeInput: off, IntentDigest: "sha256:i"}}}, http.StatusOK, &set)
	expect(t, len(set.Steps) == 1 && set.Steps[0].Code == "NotAllowed", "set = %+v", set)
	expect(t, len(w.got) == 0, "a refused offering was published: %+v", w.got)
	svc := BlockChangeInput{Kind: "service", Name: "pay", Start: map[string]any{"workload": "pay"}}
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: svc, IntentDigest: "sha256:i"}, http.StatusOK, nil)
	expect(t, len(w.got) == 1, "the service was not published: %+v", w.got)
	_, _, err := publishChecked(nil, w, nil, block.Plan{Change: block.Change{Kind: block.KindOffering}}, "")
	expect(t, err == nil, "a writer that checks nothing refused: %v", err)
}

// TestPlanChecksOncePerCheck: a plan's checks list each note once by code
// and path, then each code only a person clears that no note explains, in
// the catalog's words (cold test 12 C22: one line per check).
func TestPlanChecksOncePerCheck(t *testing.T) {
	e, _ := refusal.Lookup(refusal.NotAllowed)
	got := planChecks(block.Plan{
		Notes:       []block.Note{{Code: refusal.AdapterNotConformant, Path: "adapter", Message: "m"}, {Code: refusal.AdapterNotConformant, Path: "adapter", Message: "m"}, {Code: refusal.AdapterNotConformant, Path: "adapters.prod.ref", Message: "m2"}},
		NeedsPerson: []refusal.Code{refusal.AdapterNotConformant, refusal.NotAllowed, refusal.NotAllowed, "NoSuchCode"},
	})
	expect(t, len(got) == 4 && got[1].Path == "adapters.prod.ref" && got[2].Message == e.Meaning && !strings.Contains(got[2].Next, "<") && got[3].Message == "NoSuchCode", "checks = %+v", got)
	// a catalog next step names the change it is about; one with another placeholder left is dropped
	var all []refusal.Code
	for _, f := range []refusal.Family{refusal.FamilyWrite, refusal.FamilyPublish, refusal.FamilyApply, refusal.FamilyProvision, refusal.FamilyParameters, refusal.FamilyDelivery, refusal.FamilyMember, refusal.FamilySignIn, refusal.FamilyCall, refusal.FamilyInfo} {
		all = append(all, refusal.CodesOf(f)...)
	}
	for _, code := range all {
		c := planChecks(block.Plan{Kind: block.KindOffering, Name: "pg", NeedsPerson: []refusal.Code{code}})
		expect(t, !placeholder.MatchString(c[0].Next), "%s next = %q", code, c[0].Next)
	}
}

// replaceDrafts is a store that replaces a draft in place (cold test 14 B2).
type replaceDrafts struct {
	joinDrafts
	replaceErr error
}

func (r *replaceDrafts) Replace(_ context.Context, id string, d blockdraft.Draft) (blockdraft.Draft, error) {
	if r.replaceErr != nil {
		return d, r.replaceErr
	}
	for i := range r.pending {
		if r.pending[i].ID == id {
			d.ID = id
			r.pending[i] = d
		}
	}
	return d, nil
}

// TestBlockDraftOneStoredObject (cold test 14 B1 and B2): a draft is one
// stored object. The preview of a second change on an open draft plans both
// changes on top of the published revision (the first change is in it, joins
// names the draft and base is that revision), and the ask that follows keeps
// the draft's id on a store that replaces in place, closing nothing.
func TestBlockDraftOneStoredObject(t *testing.T) {
	_, _, _, o := draftHost(t)
	reg := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/seen", Digest: "sha256:1"}, Kind: block.KindService, Name: "seen",
		Files: map[string][]byte{"pacto.yaml": []byte("service:\n  name: seen\n")}}}}
	st := &replaceDrafts{joinDrafts: joinDrafts{fakeDrafts: fakeDrafts{closed: map[string]blockdraft.Closed{}}}}
	o.Drafts, o.BlockRegistry = st, "reg.io/acme"
	o.Blocks = block.NewKernel(block.Options{Registry: reg, Planners: map[block.Kind]block.Planner{block.KindService: echoPlanner{}}})
	base := serveOptions(t, o)
	var preview BlockPlan
	postJSON(t, base+"/api/block/drafts/ask/plan", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.summary": "on aws"}}, http.StatusOK, &preview)
	expect(t, preview.Joins == nil && preview.Base == "service:\n  name: seen\n" && len(st.pending) == 0, "a first preview = %+v, stored %+v", preview, st.pending)
	var first, second BlockDraftView
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.summary": "on aws"}}, http.StatusOK, &first)
	postJSON(t, base+"/api/block/drafts/ask/plan", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.owner.dri": "ana"}}, http.StatusOK, &preview)
	expect(t, preview.Joins != nil && preview.Joins.ID == first.ID && slices.Equal(preview.Joins.Fields, []string{"service.summary"}), "the preview joins %+v", preview.Joins)
	// cold test 15 C16: the draft says the values it sets, so a dialog reopening the change starts from them
	expect(t, first.Set["service.summary"] == "on aws", "set = %v", first.Set)
	expect(t, strings.Contains(preview.Declarations, "on aws") && strings.Contains(preview.Declarations, "ana"), "the preview plans the first change too: %q", preview.Declarations)
	// cold test 15 B2: two changes planned on one draft are both said field by field, against the published revision
	keys := func(cs []block.FieldChange) (out []string) {
		for _, c := range cs {
			out = append(out, c.Key+"="+c.From+">"+c.To)
		}
		return out
	}
	expect(t, slices.Contains(keys(preview.Changes), "edit.service.summary=>on aws") && slices.Contains(keys(preview.Changes), "edit.service.owner.dri=>ana"), "changes = %v", keys(preview.Changes))
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.owner.dri": "ana"}}, http.StatusOK, &second)
	expect(t, second.ID == first.ID && second.Joined == first.ID && len(st.pending) == 1 && len(st.closed) == 0 && slices.Equal(second.Fields, []string{"service.owner.dri", "service.summary"}),
		"second = %+v pending = %+v closed = %+v", second, st.pending, st.closed)
	var bad map[string]any
	postJSON(t, base+"/api/block/drafts/ask/plan", BlockChangeInput{Kind: "service", Name: "seen", Action: "delete"}, http.StatusUnprocessableEntity, &bad)
	expect(t, strings.Contains(fmt.Sprint(bad), "Conflicts with your open draft on it"), "%v", bad)
	st.replaceErr = errors.New("replace refused")
	postJSON(t, base+"/api/block/drafts/ask", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.lifecycle.sunset": "2027-01-01"}}, http.StatusServiceUnavailable, nil)
	reg.blocks[0].Files = nil
	reg.blocks = []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/other", Digest: "sha256:9"}, Kind: block.KindService, Name: "other"}}
	st.pending = nil
	// audit r2 V05 (RC47): a plan with no published base is a create, every field new, never refused as an edit
	var created BlockPlan
	postJSON(t, base+"/api/block/drafts/ask/plan", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.summary": "x"}}, http.StatusOK, &created)
	expect(t, created.Base == "" && len(created.Changes) > 0 && !slices.ContainsFunc(created.Changes, func(c block.FieldChange) bool { return c.From != "" }), "created = %+v", created)
}

// echoPlanner plans a change whose declarations name the fields it sets.
type echoPlanner struct{ askPlanner }

func (echoPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	var set map[string]any
	if c.Edit != nil {
		set = c.Edit.Set
	}
	doc := map[string]any{"edit": set} // a mapping, so a review diffs it field by field
	out, _ := yaml.Marshal(doc)
	return block.Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: "sha256:ask", Declarations: out}, nil
}

// unreadBase is a registry whose heads read and whose revisions do not.
type unreadBase struct{ *testBlocks }

func (unreadBase) Resolve(context.Context, block.Ref) (block.Block, error) {
	return block.Block{}, errors.New("registry down")
}

// TestBlockDraftAskPlanUnreadBase: an ask's preview whose published
// revision does not read is refused NotPublished, never shown as a create.
func TestBlockDraftAskPlanUnreadBase(t *testing.T) {
	_, _, _, o := draftHost(t)
	reg := unreadBase{&testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/seen", Digest: "sha256:1"}, Kind: block.KindService, Name: "seen"}}}}
	o.Drafts, o.BlockRegistry = &replaceDrafts{joinDrafts: joinDrafts{fakeDrafts: fakeDrafts{closed: map[string]blockdraft.Closed{}}}}, "reg.io/acme"
	o.Blocks = block.NewKernel(block.Options{Registry: reg, Planners: map[block.Kind]block.Planner{block.KindService: echoPlanner{}}})
	var bad map[string]any
	postJSON(t, serveOptions(t, o)+"/api/block/drafts/ask/plan", BlockChangeInput{Kind: "service", Name: "seen", Edit: map[string]any{"service.summary": "x"}}, http.StatusUnprocessableEntity, &bad)
	expect(t, strings.Contains(fmt.Sprint(bad), "cannot read the published revision this change edits"), "%v", bad)
}

// TestWholeDocumentDraftDiffsItsBase: audit r3 W02 (RC46). A draft of a
// whole document (the platform map) diffs against the published document,
// so a draft that adds an environment says so rather than "changes nothing";
// a document never published diffs as new, field by field.
func TestWholeDocumentDraftDiffsItsBase(t *testing.T) {
	reg := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/platform-map", Digest: "sha256:1"}, Kind: block.KindLadder, Name: "platform-map",
		Files: map[string][]byte{"ladder.yaml": []byte("environments:\n- name: test\n")}}}}
	s := &Server{opts: Options{Blocks: block.NewKernel(block.Options{Registry: reg})}}
	c := block.Change{Kind: block.KindLadder, Name: "platform-map"}
	out := BlockPlan{Declarations: "environments:\n- name: test\n- name: staging2\n"}
	expect(t, s.planBase(t.Context(), c, block.Plan{Kind: block.KindLadder, Name: "platform-map"}, &out) == nil, "planBase refused")
	expect(t, out.Base == "environments:\n- name: test\n" && len(out.Changes) > 0, "base %q changes %+v", out.Base, out.Changes)
	none := BlockPlan{Declarations: "a: 1\n"}
	expect(t, s.planBase(t.Context(), block.Change{Kind: block.KindPolicy, Name: "gone"}, block.Plan{Kind: block.KindPolicy}, &none) == nil && none.Base == "" &&
		slices.Equal(none.Changes, []block.FieldChange{{Key: "a", To: "1"}}), "new doc %+v", none)
	// a delete says what it removes on its own, so it reads no base
	del := BlockPlan{Declarations: "environments:\n- name: test\n"}
	expect(t, s.planBase(t.Context(), block.Change{Kind: block.KindLadder, Name: "platform-map", Action: block.ActionDelete}, block.Plan{Kind: block.KindLadder, Name: "platform-map"}, &del) == nil &&
		del.Base == "" && del.Changes == nil, "a delete read a base: %+v", del)
	empty := &Server{}
	expect(t, empty.wholeBase(t.Context(), block.KindLadder, "x") == "", "no kernel reads a base")
	reg.err = errors.New("down")
	expect(t, s.wholeBase(t.Context(), block.KindLadder, "platform-map") == "", "a failed listing reads a base")
}

// TestBlockDraftOwner: every pending draft names the team that owns what it
// changes, the one owner each Review and publish and Withdraw asks the
// permission check of: platform for every kind but service (a Stage, an
// adoption, an environment offering and a cluster member included, whatever
// owner the change names), else the owner a service's change names, else a
// service's team as the published fleet reads it (serviceOwners), else nobody.
func TestBlockDraftOwner(t *testing.T) {
	for _, k := range []block.Kind{block.KindOffering, block.KindGoldenPath, block.KindEnvironmentOffering, block.KindSettings, block.KindPolicy,
		block.KindAgentAccess, block.KindAdoption, block.KindLadder, block.KindSource, block.KindProducer, block.KindClusterMember, block.KindCatalog,
		block.KindPlacement, block.KindInterface, block.KindAdapter, block.KindStage} {
		expect(t, draftOwner(block.Change{Kind: k}, k) == "platform", "%s owner = %q", k, draftOwner(block.Change{Kind: k}, k))
	}
	expect(t, draftOwner(block.Change{Kind: block.KindService}, block.KindService) == "", "a service's owner is read from the fleet")
	expect(t, draftOwner(block.Change{Kind: block.KindService, Owner: "team-web"}, block.KindService) == "web", "a service's named owner wins")
	// Combine's Offer to teams: a service offered as a golden path is the platform's to publish, whoever owns it
	offered := block.Change{Kind: block.KindService, Name: "pay", Owner: "team-payments", Edit: &block.Edit{Set: map[string]any{"template": map[string]any{}}}}
	expect(t, draftOwner(offered, block.KindService) == "platform", "an offered service owner = %q", draftOwner(offered, block.KindService))
	expect(t, draftOwnerOf(offered, map[string]string{"pay": "team-payments"}) == "platform", "a published service offered to teams is still the platform's to publish")
	expect(t, draftOwner(block.Change{Kind: block.KindOffering, Owner: "team-storage"}, block.KindOffering) == "platform", "a platform object's named owner runs it, the platform publishes it")
	_, st, _, o := draftHost(t)
	o.Fleet, o.View = ownedFleet(t), nil
	st.pending = []blockdraft.Draft{draftOn("1", "payments"), draftOn("2", "unknown-svc"),
		{ID: "3", Kind: block.KindStage, Name: "payments-prod", IntentDigest: "sha256:i", Author: "agent", ActorClass: "agent", Change: block.Change{Kind: block.KindStage, Name: "payments-prod"}}}
	var l BlockDraftList
	getJSON(t, serveOptions(t, o)+"/api/block/drafts", http.StatusOK, &l)
	owners := map[string]string{}
	for _, d := range l.Drafts {
		owners[d.ID] = d.Owner
	}
	expect(t, owners["1"] == "payments" && owners["2"] == "" && owners["3"] == "platform", "owners = %v", owners)
}

// TestBlockDraftTeamRule (SEC-C2-MEMBER-01, SEC-C2-MEMBER-02): the server
// applies the one rule to drafts on a team-payments service. A view-only
// person and another team's member cannot withdraw its pending draft,
// which stays pending; its author and a payments member can. A view-only
// person cannot ask, and another team's ask that names owner team-x is
// listed under the real owner.
func TestBlockDraftTeamRule(t *testing.T) {
	st := &askDrafts{fakeDrafts: fakeDrafts{pending: []blockdraft.Draft{draftOn("1", "payments")}, closed: map[string]blockdraft.Closed{}}}
	as := func(user string, groups ...string) string {
		return serveOptions(t, Options{Fleet: ownedFleet(t), Auth: viewerAuth(false, AuthState{SignedIn: true, User: user, Groups: groups}), Drafts: st,
			Blocks: block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: askPlanner{}}})})
	}
	viewer, other, member, author := as("vic"), as("olga", "orders"), as("pat", "payments"), as("agent")
	for _, base := range []string{viewer, other} {
		postJSON(t, base+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "1"}, http.StatusForbidden, nil)
	}
	expect(t, len(st.pending) == 1 && len(st.closed) == 0, "a draft was withdrawn by a caller outside team-payments: %+v", st.closed)
	postJSON(t, author+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "1"}, http.StatusOK, nil)
	st.pending = []blockdraft.Draft{draftOn("2", "payments")}
	postJSON(t, member+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: "2"}, http.StatusOK, nil)
	edit := BlockChangeInput{Kind: "service", Name: "payments", Registry: "reg.io/acme", Edit: map[string]any{"service.lifecycle.deprecated": "2026-12-11"}}
	postJSON(t, viewer+"/api/block/drafts/ask", edit, http.StatusForbidden, nil)
	expect(t, len(st.put) == 0, "a view-only person stored an ask: %+v", st.put)
	edit.Owner = "team-x"
	postJSON(t, other+"/api/block/drafts/ask", edit, http.StatusOK, nil)
	st.pending = st.put
	var page BlockDraftList
	getJSON(t, other+"/api/block/drafts", http.StatusOK, &page)
	expect(t, len(page.Drafts) == 1 && page.Drafts[0].Owner == "payments", "an ask naming team-x is listed under %+v", page.Drafts)
}

// TestDraftMovedNote (R15-fields): a plan of a draft made on a version that
// is no longer the newest published one notes DraftMoved, served with the
// plan; a draft on the newest, one naming no base, a plan that read no
// published revision and an unreadable base note nothing.
func TestDraftMovedNote(t *testing.T) {
	reg := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/seen", Digest: "sha256:1"}, Kind: block.KindService, Name: "seen", Version: "1.3.0"}}}
	s := NewServer(Options{UI: testUI(), Blocks: block.NewKernel(block.Options{Registry: reg})})
	p := block.Plan{Kind: block.KindService, Name: "seen", BaseDigest: "sha256:1", Change: block.Change{Kind: block.KindService, Name: "seen", Registry: "reg.io/acme"}}
	n := s.draftMoved(t.Context(), "1.2.0", p)
	if len(n) != 1 || n[0].Code != refusal.DraftMoved || n[0].Path != "base" || !strings.Contains(n[0].Message, "made on 1.2.0 and 1.3.0 was published since") {
		t.Fatalf("%+v", n)
	}
	gone := p
	gone.BaseDigest = "sha256:9"
	for _, c := range []struct {
		base string
		p    block.Plan
	}{{"1.3.0", p}, {"", p}, {"1.2.0", block.Plan{Kind: block.KindService}}, {"1.2.0", gone}} {
		if n := s.draftMoved(t.Context(), c.base, c.p); n != nil {
			t.Errorf("%q %+v: %+v", c.base, c.p, n)
		}
	}
}

// TestContractNamedPersonIsNoTeamMember (sec-c SEC-C3-AGENT-03,
// SEC-C3-MEMBER-01): a contract naming a person DRI or email contact of a
// team is metadata its author writes, so mallory, on team orders, who
// publishes her own service evil naming team-payments with herself as DRI
// (and is a payments contact elsewhere), gets no payments right: withdrawing
// a payments draft answers 403 and person.may answers not allowed, while
// /api/me still lists team payments with that why.
func TestContractNamedPersonIsNoTeamMember(t *testing.T) {
	b := func(name string, o contract.Owner) *contract.Bundle {
		return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0", Owner: o}}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: b("payments", contract.Owner{Team: "team-payments"})},
			{Bundle: b("evil", contract.Owner{Team: "team-payments", DRI: "mallory"})},
			{Bundle: b("billing", contract.Owner{Team: "team-billing", Contacts: []contract.OwnerContact{{Type: "email", Value: "mallory@example.com"}}})}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	st := &askDrafts{fakeDrafts: fakeDrafts{pending: []blockdraft.Draft{draftOn("1", "payments"), draftOn("2", "billing")}, closed: map[string]blockdraft.Closed{}}}
	base := serveOptions(t, Options{Fleet: fleetOf(q), Auth: viewerAuth(false, AuthState{SignedIn: true, User: "mallory", Email: "mallory@example.com", Groups: []string{"orders"}}), Drafts: st,
		Blocks: block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: askPlanner{}}})})
	var me MeAnswer
	getJSON(t, base+"/api/me", http.StatusOK, &me)
	var why []string
	for _, tm := range me.Teams {
		why = append(why, tm.Label+":"+strings.Join(tm.Why, "+"))
	}
	expect(t, slices.Contains(why, "payments:"+fleet.WhyContractDRI) && slices.Contains(why, "billing:"+fleet.WhyContractContact), "/api/me teams %v", why)
	for _, id := range []string{"1", "2"} {
		postJSON(t, base+"/api/block/drafts/withdraw", BlockDraftWithdrawInput{ID: id}, http.StatusForbidden, nil)
	}
	expect(t, len(st.closed) == 0, "a contract-named person withdrew a team's draft: %+v", st.closed)
	for _, team := range []string{"payments", "billing"} {
		var a facts.Answer
		getJSON(t, base+"/api/facts?keys=person.may&object="+team+"|remove", http.StatusOK, &a)
		expect(t, len(a.Facts) == 1 && len(a.Facts[0].Rows) == 1 && strings.Contains(a.Facts[0].Rows[0], "allowed=false"), "person.may %s = %+v", team, a.Facts)
	}
}
