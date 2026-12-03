package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// testBlocks is a registry of blocks listed in order, read by repo@digest.
type testBlocks struct {
	blocks []block.Block
	err    error
}

func (f *testBlocks) Resolve(_ context.Context, r block.Ref) (block.Block, error) {
	for _, b := range f.blocks {
		if b.Ref.Repo == r.Repo && b.Ref.Digest == r.Digest {
			return b, nil
		}
	}
	return block.Block{}, refusal.New(refusal.NotFound, r.String(), "no such block")
}

func (f *testBlocks) Head(context.Context, string) (string, error) { return "", nil }

func (f *testBlocks) Previous(_ context.Context, r block.Ref) (block.Ref, error) { return r, nil }

func (f *testBlocks) List(_ context.Context, q block.ListQuery) (block.ListPage, error) {
	if f.err != nil {
		return block.ListPage{}, f.err
	}
	start, _ := strconv.Atoi(q.Cursor)
	var page block.ListPage
	for i := start; i < len(f.blocks); i++ {
		if len(page.Blocks) == q.Limit {
			page.Next = strconv.Itoa(i)
			break
		}
		page.Blocks = append(page.Blocks, f.blocks[i])
	}
	return page, nil
}

// testBlock is a pinned offering under repo with one bounded parameter, a
// setup provider and a declaration.
func testBlock(t *testing.T, repo string) block.Block {
	t.Helper()
	var doc schemax.Doc
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"properties":{
  "storageGi":{"type":"integer","minimum":10,"maximum":500,"x-pacto-tier":"tunable"},
  "password":{"type":"string","writeOnly":true}}}`), &doc); err != nil {
		t.Fatal(err)
	}
	return block.Block{Ref: block.Ref{Repo: repo, Version: "1.0.0", Digest: "sha256:d"}, Kind: block.KindOffering, Name: "pg", Params: doc,
		Produces: []block.Output{{Kind: "interface", Name: "sql"}}, Requires: []block.Requirement{{Kind: "external", Name: "dns"}},
		Suite: []contract.Check{{Name: "smoke"}}, Files: map[string][]byte{"pacto.yaml": []byte("service: pg\n"), "docs/setup/aws.md": []byte("steps")}}
}

const seenRef = "oci://reg.io/acme/seen:1.0.0@sha256:d"

// blockHost is a dashboard over the two blocks seen and hidden; view, when
// set, is a shared dashboard whose viewer's fleet holds a revision of seen
// only.
func blockHost(t *testing.T, view bool) string {
	t.Helper()
	reg := &testBlocks{blocks: []block.Block{testBlock(t, "reg.io/acme/seen"), testBlock(t, "reg.io/acme/hidden")}}
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"seen@x": {ResolvedRef: "oci://reg.io/acme/seen@sha256:d"}, "loose@x": {RequestedRef: ""}}})
	o := Options{Fleet: fleetOf(q), Blocks: block.NewKernel(block.Options{Registry: reg})}
	if view {
		o.View = func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil }
	}
	return mapServer(t, o)
}

// TestBlockRoutesRegisterOnlyWithKernel: no kernel serves no block route.
func TestBlockRoutesRegisterOnlyWithKernel(t *testing.T) {
	expectStatus(t, mapServer(t, Options{})+"/api/block/list", http.StatusNotFound)
}

// TestBlockListRoute: a local dashboard lists every block, page by page;
// a shared one lists those its viewer's fleet holds and counts the rest.
func TestBlockListRoute(t *testing.T) {
	base := blockHost(t, false)
	var first, second BlockList
	getJSON(t, base+"/api/block/list?pageSize=1", http.StatusOK, &first)
	if len(first.Blocks) != 1 || first.NextCursor == "" || first.Pinned || first.Blocks[0].Produces[0].Name != "sql" || first.Blocks[0].Requires[0].Name != "dns" {
		t.Fatalf("first page = %+v", first)
	}
	getJSON(t, base+"/api/block/list?pageSize=1&cursor="+first.NextCursor, http.StatusOK, &second)
	if len(second.Blocks) != 1 || second.Blocks[0].Ref != "reg.io/acme/hidden:1.0.0@sha256:d" || second.NextCursor != "" {
		t.Fatalf("second page = %+v", second)
	}
	expectStatus(t, base+"/api/block/list?kind=offering&cursor="+first.NextCursor, http.StatusUnprocessableEntity)
	var shared BlockList
	getJSON(t, blockHost(t, true)+"/api/block/list", http.StatusOK, &shared)
	if len(shared.Blocks) != 1 || shared.Blocks[0].Ref != "reg.io/acme/seen:1.0.0@sha256:d" || shared.Hidden != 1 {
		t.Fatalf("shared = %+v", shared)
	}
	down := mapServer(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Blocks: block.NewKernel(block.Options{Registry: &testBlocks{err: errors.New("down")}})})
	expectStatus(t, down+"/api/block/list", http.StatusServiceUnavailable)
	none := mapServer(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Blocks: block.NewKernel(block.Options{})})
	expectStatus(t, none+"/api/block/list", http.StatusServiceUnavailable)
	noFleet := mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, context.Canceled },
		View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil }, Blocks: block.NewKernel(block.Options{})})
	expectStatus(t, noFleet+"/api/block/list", http.StatusServiceUnavailable)
	expectStatus(t, noFleet+"/api/block/get?ref=x", http.StatusServiceUnavailable)
}

// TestBlockGetRoute: each detail answers its one view, and the input
// schema is block.InputSchema; a hidden or missing block is not found.
func TestBlockGetRoute(t *testing.T) {
	base := blockHost(t, true)
	get := func(q string) BlockDetail {
		var d BlockDetail
		getJSON(t, base+"/api/block/get?ref="+url.QueryEscape(seenRef)+q, http.StatusOK, &d)
		return d
	}
	if d := get(""); d.Name != "pg" || len(d.Setup) != 1 || d.Schema != nil {
		t.Errorf("summary = %+v", d)
	}
	if d := get("&detail=schema"); d.Schema["type"] != "object" {
		t.Errorf("schema = %+v", d.Schema)
	}
	want := map[string]any{}
	_ = json.Unmarshal(block.InputSchema(testBlock(t, "x")), &want)
	if d := get("&detail=input_schema"); !jsonEqual(d.InputSchema, want) {
		t.Errorf("input schema = %v, want %v", d.InputSchema, want)
	}
	if d := get("&detail=setup&provider=aws"); d.Steps != "steps" || d.Provider != "aws" {
		t.Errorf("setup = %+v", d)
	}
	if d := get("&detail=code"); d.Declarations != "service: pg\n" {
		t.Errorf("code = %+v", d)
	}
	if d := get("&detail=suite"); len(d.Suite) != 1 {
		t.Errorf("suite = %+v", d)
	}
	if d := get("&detail=graph"); len(d.Produces) != 1 {
		t.Errorf("graph = %+v", d)
	}
	expectStatus(t, base+"/api/block/get?detail=setup&provider=gcp&ref="+url.QueryEscape(seenRef), http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/block/get?ref="+url.QueryEscape("oci://reg.io/acme/hidden:1.0.0@sha256:d"), http.StatusNotFound)
	expectStatus(t, blockHost(t, false)+"/api/block/get?ref="+url.QueryEscape("oci://reg.io/acme/gone:1.0.0@sha256:d"), http.StatusNotFound)
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestBlockCheckRoute: a wrong value answers its parameter code at its
// field, never a bare 422; good values answer no refusal.
func TestBlockCheckRoute(t *testing.T) {
	base := blockHost(t, true)
	var bad, good BlockCheck
	postJSON(t, base+"/api/block/check", BlockCheckInput{Ref: seenRef, Values: map[string]any{"storageGi": "x"}}, http.StatusOK, &bad)
	if len(bad.Refusals) != 1 || bad.Refusals[0].Code != refusal.ParameterOutOfRange || bad.Refusals[0].Path != "values.storageGi" {
		t.Fatalf("bad = %+v", bad)
	}
	postJSON(t, base+"/api/block/check", BlockCheckInput{Ref: seenRef, Values: map[string]any{"storageGi": 20}}, http.StatusOK, &good)
	if good.Refusals == nil || len(good.Refusals) != 0 {
		t.Fatalf("good = %+v", good)
	}
	postJSON(t, base+"/api/block/check", BlockCheckInput{Ref: "oci://reg.io/acme/hidden:1.0.0@sha256:d"}, http.StatusNotFound, nil)
}

// TestBlockTestRoute: the suite's report, by check; a hidden block is not
// found.
func TestBlockTestRoute(t *testing.T) {
	base := blockHost(t, true)
	var rep BlockReport
	postJSON(t, base+"/api/block/test", BlockTestInput{Ref: seenRef}, http.StatusOK, &rep)
	if rep.Ref != "reg.io/acme/seen:1.0.0@sha256:d" || rep.Verdict == "" || len(rep.Checks) == 0 {
		t.Fatalf("report = %+v", rep)
	}
	postJSON(t, base+"/api/block/test", BlockTestInput{Ref: "oci://reg.io/acme/hidden:1.0.0@sha256:d"}, http.StatusNotFound, nil)
}

// TestBlockErrorStatus: a kernel refusal keeps its code; the registry
// unreadable is 503, a missing block 404, any other refusal 422 and a bare
// error 503.
func TestBlockErrorStatus(t *testing.T) {
	for err, want := range map[error]int{
		refusal.New(refusal.RegistryUnreadable, "r", "down"): http.StatusServiceUnavailable,
		refusal.New(refusal.NotFound, "r", "gone"):           http.StatusNotFound,
		refusal.New(refusal.ArgumentInvalid, "cursor", "x"):  http.StatusUnprocessableEntity,
		errors.New("down"): http.StatusServiceUnavailable,
	} {
		var se interface{ GetStatus() int }
		if !errors.As(blockError(err), &se) || se.GetStatus() != want {
			t.Errorf("%v: %v", err, blockError(err))
		}
	}
}

// fakeBlockWriter plans with the change's start name and publishes the
// plan it was handed; err fails both.
type fakeBlockWriter struct {
	got      []block.Plan
	subjects []*DeclareWorkload
	err      error
}

func (f *fakeBlockWriter) Plan(_ *http.Request, w *DeclareWorkload, c block.Change) (block.Plan, string, error) {
	f.subjects = append(f.subjects, w)
	p := block.Plan{Kind: c.Kind, Name: c.Name, Declarations: []byte("start: " + c.Start.Name() + "\n"), Files: map[string][]byte{"a.json": []byte("{}")},
		NeedsPerson: []refusal.Code{refusal.NotAllowed}, IntentDigest: "sha256:i"}
	if c.Kind == block.KindSettings {
		p.Detail = struct {
			Changed     []string          `json:"changed"`
			NeedsPerson []string          `json:"needsPerson"`
			OwnedBy     string            `json:"ownedBy"`
			Level       *BlockLevelChange `json:"level"`
		}{[]string{"profile", "logLevel"}, []string{"profile"}, "Argo CD Application argocd/pacto", &BlockLevelChange{From: "govern", To: "platform", Adds: []string{"applies"}}}
	}
	return p, "ticket", f.err
}

func (f *fakeBlockWriter) Publish(_ *http.Request, w *DeclareWorkload, p block.Plan) (block.Ref, bool, error) {
	f.got, f.subjects = append(f.got, p), append(f.subjects, w)
	return block.Ref{Repo: "reg.io/acme/" + p.Change.Name, Version: "draft-1"}, w == nil, f.err
}

// TestBlockWriteRoutes: plan and publish register only with a writer,
// answer an identified caller only, decode the change as pacto_block_plan
// does (a bad start is ArgumentInvalid at start) and publish the reviewed
// intent as a draft.
func TestBlockWriteRoutes(t *testing.T) {
	expectStatus(t, mapServer(t, Options{Blocks: block.NewKernel(block.Options{})})+"/api/block/plan", http.StatusNotFound)
	w := &fakeBlockWriter{}
	k := block.NewKernel(block.Options{})
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: k, BlockWrites: w})
	in := BlockChangeInput{Kind: "service", Name: "pay", Start: map[string]any{"workload": "pay"}, Block: "oci://r/pg:1@sha256:d",
		Values: map[string]any{"a": 1}, Accept: []BlockAccept{{Field: "f"}}}
	var p BlockPlan
	postJSON(t, base+"/api/block/plan", in, http.StatusOK, &p)
	if p.Declarations != "start: workload\n" || p.IntentDigest != "sha256:i" || p.SignTicket != "ticket" || p.Files["a.json"] != "{}" || p.NeedsPerson[0] != string(refusal.NotAllowed) {
		t.Fatalf("plan = %+v", p)
	}
	var pub BlockPublished
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: in, IntentDigest: "sha256:i"}, http.StatusOK, &pub)
	if pub.Ref != "oci://reg.io/acme/pay:draft-1" || !pub.Draft || w.got[0].IntentDigest != "sha256:i" || w.got[0].Change.Edit.Accept[0].Field != "f" {
		t.Fatalf("published = %+v, %+v", pub, w.got)
	}
	postJSON(t, base+"/api/block/plan", BlockChangeInput{Kind: "service", Start: map[string]any{"nope": 1}}, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: BlockChangeInput{Kind: "service", Start: map[string]any{"nope": 1}}, IntentDigest: "x"}, http.StatusUnprocessableEntity, nil)
	w.err = refusal.StalePlan("intentDigest", "sha256:i", "sha256:j")
	postJSON(t, base+"/api/block/plan", in, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: in, IntentDigest: "sha256:i"}, http.StatusUnprocessableEntity, nil)
	anon := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(false, AuthState{}), Blocks: k, BlockWrites: w})
	postJSON(t, anon+"/api/block/plan", in, http.StatusForbidden, nil)
	var s schemaBlocks
	if _, _, err := s.Plan(nil, nil, block.Change{}); err == nil {
		t.Error("the schema writer plans nothing")
	}
	if _, _, err := s.Publish(nil, nil, block.Plan{}); err == nil {
		t.Error("the schema writer publishes nothing")
	}
}

// TestBlockWriteSubject: a serviceKey reaches the writer as the subject
// the viewer's view shows; a hidden or missing one answers 404 and plans
// nothing; a writer's own HTTP refusal keeps its status, and NotAllowed
// answers 403.
func TestBlockWriteSubject(t *testing.T) {
	w := &fakeBlockWriter{}
	q := fleet.NewQuery(inferredSnap(t))
	hideAll := func(_ context.Context, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, _ string) bool { return false }, nil), nil
	}
	opts := Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w}
	base := serveOptions(t, opts)
	in := BlockChangeInput{Kind: "service", Start: map[string]any{"workload": "cart"}, ServiceKey: cartKey}
	postJSON(t, base+"/api/block/plan", in, http.StatusOK, nil)
	var pub BlockPublished
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: in, IntentDigest: "sha256:i"}, http.StatusOK, &pub)
	if len(w.subjects) != 2 || w.subjects[0] == nil || w.subjects[0].Name != "cart" || w.subjects[0].Namespace != "shop" || pub.Draft {
		t.Fatalf("subjects %+v, published %+v", w.subjects, pub)
	}
	opts.View = hideAll
	hidden := serveOptions(t, opts)
	postJSON(t, hidden+"/api/block/plan", in, http.StatusNotFound, nil)
	if len(w.subjects) != 2 {
		t.Errorf("a hidden subject was planned: %+v", w.subjects)
	}
	w.err = Refuse(http.StatusForbidden, refusal.ReviewFailed, "no")
	postJSON(t, base+"/api/block/plan", in, http.StatusForbidden, nil)
	w.err = refusal.New(refusal.NotAllowed, "registry", "no")
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: in, IntentDigest: "sha256:i"}, http.StatusForbidden, nil)
}

// TestBlockSettingsReads: the settings kind's own input schema is read
// with no registry, even on a shared dashboard; the settings history
// carries each declaration's values; a settings plan says the keys it
// changes, those a person changes and who owns the release; the
// capabilities let only a local dashboard with block writes edit settings.
func TestBlockSettingsReads(t *testing.T) {
	var d BlockDetail
	getJSON(t, blockHost(t, true)+"/api/block/get?ref=settings&detail=input_schema", http.StatusOK, &d)
	if d.Kind != "settings" || d.InputSchema["properties"] == nil {
		t.Fatalf("settings input schema = %+v", d.BlockView)
	}
	history := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/pacto-settings", Version: "settings-2", Digest: "sha256:s"}, Kind: block.KindSettings,
		Files: map[string][]byte{"settings.yaml": []byte("logLevel: debug\n")}}}}
	var l BlockList
	getJSON(t, mapServer(t, Options{Blocks: block.NewKernel(block.Options{Registry: history})})+"/api/block/list?kind=settings", http.StatusOK, &l)
	if len(l.Blocks) != 1 || l.Blocks[0].Values["logLevel"] != "debug" {
		t.Fatalf("history = %+v", l)
	}
	w := &fakeBlockWriter{}
	o := Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w}
	var p BlockPlan
	postJSON(t, serveOptions(t, o)+"/api/block/plan", BlockChangeInput{Kind: "settings", Values: map[string]any{"profile": "govern"}}, http.StatusOK, &p)
	if strings.Join(p.Changed, ",") != "profile,logLevel" || strings.Join(p.PersonKeys, ",") != "profile" || p.OwnedBy != "Argo CD Application argocd/pacto" ||
		p.Level == nil || p.Level.To != "platform" || p.Level.Adds[0] != "applies" {
		t.Fatalf("settings plan = %+v", p)
	}
	if c := capabilitiesOf(t, o).Body; !c.Blocks || !c.SettingsWrite {
		t.Fatalf("a local dashboard with block writes: %+v", c)
	}
	o.Auth = viewerAuth(false, AuthState{SignedIn: true})
	if c := capabilitiesOf(t, o).Body; !c.Blocks || c.SettingsWrite {
		t.Fatalf("a shared dashboard edits settings: %+v", c)
	}
}

// refusingWriter plans every change as two refusals.
type refusingWriter struct{ fakeBlockWriter }

func (refusingWriter) Plan(*http.Request, *DeclareWorkload, block.Change) (block.Plan, string, error) {
	rs := []refusal.Refusal{*refusal.New(refusal.ParameterOutOfRange, "replicaCount", "too many"), *refusal.New(refusal.ParameterNotDeclared, "replicaCuont", "no such key")}
	return block.Plan{Refusals: rs}, "", &rs[0]
}

// TestBlockPlanAnswersEveryRefusal: a refused plan answers its first code
// with every refusal the plan holds, as the CLI and MCP do.
func TestBlockPlanAnswersEveryRefusal(t *testing.T) {
	o := Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: &refusingWriter{}}
	var body struct {
		Refusals []refusal.Refusal `json:"refusals"`
	}
	postJSON(t, serveOptions(t, o)+"/api/block/plan", BlockChangeInput{Kind: "settings", Values: map[string]any{"replicaCount": 9}}, http.StatusUnprocessableEntity, &body)
	if len(body.Refusals) != 2 || body.Refusals[1].Code != refusal.ParameterNotDeclared {
		t.Fatalf("%+v", body)
	}
}
