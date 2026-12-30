package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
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

// Head is the newest digest of repo; the dashboard tests publish nothing.
func (f *testBlocks) Head(_ context.Context, repo string) (string, error) {
	for i := len(f.blocks) - 1; i >= 0; i-- {
		if f.blocks[i].Ref.Repo == repo {
			return f.blocks[i].Ref.Digest, nil
		}
	}
	return "", nil
}

// Previous is no earlier version: the dashboard tests compare none.
func (f *testBlocks) Previous(context.Context, block.Ref) (block.Ref, error) {
	return block.Ref{}, nil
}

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
		Produces: []block.Output{{Kind: "interface", Name: "sql"}}, Requires: []block.Requirement{{Kind: "external", Name: "dns", Readiness: "dns-ready"}},
		Suite: []contract.Check{{Name: "smoke"}}, Files: map[string][]byte{"pacto.yaml": []byte("service: pg\n"), "docs/setup/aws.md": []byte("steps"), "docs/setup/agent-prompt.md": []byte("Set up DNS.\n")}}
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
	// A viewer never makes a shared dashboard read an index outside its
	// view (sec-c SEC-C-071).
	expectStatus(t, blockHost(t, true)+"/api/block/list?registry=169.254.169.254/x", http.StatusNotFound)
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
	if d := get(""); d.Name != "pg" || len(d.Setup) != 1 || d.SchemaFields != nil {
		t.Errorf("summary = %+v", d)
	}
	if d := get("&detail=schema"); d.Schema["type"] != "object" || d.SchemaFields == nil || d.SchemaFields.Completeness != "complete" {
		t.Errorf("schema = %+v %+v", d.Schema, d.SchemaFields)
	}
	want := map[string]any{}
	_ = json.Unmarshal(block.InputSchema(testBlock(t, "x")), &want)
	if d := get("&detail=input_schema"); !jsonEqual(d.InputSchema, want) || !reflect.DeepEqual(d.InputSlots, schemax.Slots(want)) {
		t.Errorf("input schema = %v, slots %v, want %v", d.InputSchema, d.InputSlots, want)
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

// TestSetupSameTextAsCli (setupSameTextAsCli, C0 F18): the setup steps the
// dashboard serves are the kernel's one loader's, the same steps, agent
// prompt and post-setup readiness pacto block get --setup prints.
func TestSetupSameTextAsCli(t *testing.T) {
	want, err := block.Setup(testBlock(t, "reg.io/acme/seen"), "aws")
	if err != nil {
		t.Fatal(err)
	}
	var got BlockDetail
	getJSON(t, blockHost(t, true)+"/api/block/get?detail=setup&provider=aws&ref="+url.QueryEscape(seenRef), http.StatusOK, &got)
	if got.Provider != want.Provider || got.Steps != want.Steps || got.AgentPrompt != want.AgentPrompt || !slices.Equal(got.Readiness, want.Readiness) || want.AgentPrompt == "" || len(want.Readiness) != 1 {
		t.Fatalf("dashboard setup = %+v, CLI setup = %+v", got, want)
	}
}

// TestBlockGetNarrowsItsDetail: detail schema answers one page of fields,
// paged by a cursor tied to the same ref and path and narrowed by path;
// install reads a producer only; cluster narrows install, and path, cursor
// and limit page schema. A cursor of another path and a path that names no
// field are refused (C45).
func TestBlockGetNarrowsItsDetail(t *testing.T) {
	base := blockHost(t, true)
	get := func(q string) *block.SchemaDetail {
		var d BlockDetail
		getJSON(t, base+"/api/block/get?ref="+url.QueryEscape(seenRef)+q, http.StatusOK, &d)
		if d.SchemaFields == nil {
			t.Fatalf("%s: no schemaFields", q)
		}
		return d.SchemaFields
	}
	first := get("&detail=schema&limit=1")
	if len(first.Fields) != 1 || first.Next == "" {
		t.Errorf("schema = %+v", first)
	}
	if d := get("&detail=schema&limit=1&cursor=" + url.QueryEscape(first.Next)); len(d.Fields) != 1 || d.Fields[0].Path == first.Fields[0].Path || d.Next != "" {
		t.Errorf("schema page 2 = %+v", d)
	}
	if d := get("&detail=schema&path=storageGi&limit=5"); len(d.Fields) != 1 || d.Fields[0].Path != "storageGi" {
		t.Errorf("schema storageGi = %+v", d)
	}
	for _, q := range []string{"&detail=install", "&detail=schema&cluster=hub", "&path=storageGi", "&detail=code&path=storageGi",
		"&detail=schema&path=region&cursor=" + url.QueryEscape(first.Next), "&detail=schema&path=nope"} {
		expectStatus(t, base+"/api/block/get?ref="+url.QueryEscape(seenRef)+q, http.StatusUnprocessableEntity)
	}
}

// TestBlockGetConsumersInTheViewersView (A39): on a shared dashboard a
// consumer outside the viewer's view, and a place, is counted, never named;
// the consumers and the history page by cursor, and path pages neither.
func TestBlockGetConsumersInTheViewersView(t *testing.T) {
	reg := &testBlocks{blocks: []block.Block{testBlock(t, "reg.io/acme/seen")}}
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"seen@x": {ResolvedRef: "oci://reg.io/acme/seen@sha256:d"}, "orders@x": {ResolvedRef: "oci://reg.io/acme/orders@sha256:o"}}})
	uses := func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
		return []block.Use{{Service: "orders"}, {Service: "seen"}, {Service: "payroll"}, {Place: "ladder main"}}, nil
	}
	base := mapServer(t, Options{Fleet: fleetOf(q), View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil },
		Blocks: block.NewKernel(block.Options{Registry: reg, Uses: uses})})
	get := func(q string) BlockDetail {
		var d BlockDetail
		getJSON(t, base+"/api/block/get?ref="+url.QueryEscape(seenRef)+q, http.StatusOK, &d)
		return d
	}
	first := get("&detail=consumers&limit=1").Consumers
	if first == nil || len(first.Consumers) != 1 || first.Consumers[0].Service != "orders" || first.Hidden != 2 || first.Next == "" {
		t.Fatalf("consumers = %+v", first)
	}
	if d := get("&detail=consumers&cursor=" + url.QueryEscape(first.Next)).Consumers; len(d.Consumers) != 1 || d.Consumers[0].Service != "seen" || d.Next != "" {
		t.Fatalf("consumers page 2 = %+v", d)
	}
	if d := get("&detail=history").History; d == nil || len(d.Versions) != 1 || d.Head != "sha256:d" || d.Completeness != "complete" {
		t.Fatalf("history = %+v", d)
	}
	for _, q := range []string{"&detail=consumers&path=x", "&detail=history&cursor=" + url.QueryEscape(first.Next), "&detail=code&limit=1"} {
		expectStatus(t, base+"/api/block/get?ref="+url.QueryEscape(seenRef)+q, http.StatusUnprocessableEntity)
	}
}

// TestBlockGetHistoryPagesAndViewLost: history pages by a cursor too; a
// view read for the block and lost before its consumers answers
// unavailable.
func TestBlockGetHistoryPagesAndViewLost(t *testing.T) {
	reg := &testBlocks{blocks: []block.Block{testBlock(t, "reg.io/acme/seen")}}
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"seen@x": {ResolvedRef: "oci://reg.io/acme/seen@sha256:d"}}})
	uses := func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
		return []block.Use{{Service: "seen"}}, nil
	}
	older := mapServer(t, Options{Blocks: block.NewKernel(block.Options{Registry: olderBlocks{reg}, Uses: uses})})
	var h BlockDetail
	getJSON(t, older+"/api/block/get?ref="+url.QueryEscape(seenRef)+"&detail=history&limit=1", http.StatusOK, &h)
	if h.History == nil || h.History.Next == "" {
		t.Fatalf("history page 1 = %+v", h.History)
	}
	reads := 0
	lost := mapServer(t, Options{Fleet: fleetOf(q), View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) {
		if reads++; reads > 1 {
			return nil, errors.New("review failed")
		}
		return q, nil
	}, Blocks: block.NewKernel(block.Options{Registry: reg, Uses: uses})})
	expectStatus(t, lost+"/api/block/get?ref="+url.QueryEscape(seenRef)+"&detail=consumers", http.StatusServiceUnavailable)
}

// TestBlockReadsWhatTheListShows: on a shared dashboard a golden path the
// listing shows under the installation's registry, which no revision in the
// viewer's view comes from, is read and checked too; a block outside the
// view is still a missing one, and in a view that hides a cluster the
// refusal says the view is partial and why.
func TestBlockReadsWhatTheListShows(t *testing.T) {
	const joined = "cluster pr-482 joined through the registry and has no live channel yet, so its services are hidden from signed-in readers"
	gp := testBlock(t, "reg.io/acme/agent-service")
	gp.Kind = block.KindGoldenPath
	svc := testBlock(t, "reg.io/acme/secret")
	svc.Kind = block.KindService
	q := fleet.NewQuery(&fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{
		{Code: fleet.LimitationClusterHidden, Source: "pr-482", Message: joined}}})
	base := mapServer(t, Options{Fleet: fleetOf(q), View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil },
		Blocks: block.NewKernel(block.Options{Registry: &testBlocks{blocks: []block.Block{gp, svc}}}), BlockRegistry: "reg.io/acme"})
	var d BlockDetail
	getJSON(t, base+"/api/block/get?ref="+url.QueryEscape("oci://reg.io/acme/agent-service:1.0.0@sha256:d"), http.StatusOK, &d)
	for _, ref := range []string{"oci://reg.io/acme/secret:1.0.0@sha256:d", "oci://reg.io/hidden/pg:1.0.0@sha256:d"} {
		var body struct {
			Detail string `json:"detail"`
		}
		getJSON(t, base+"/api/block/get?ref="+url.QueryEscape(ref), http.StatusNotFound, &body)
		if !strings.HasPrefix(body.Detail, "no block with this reference in your view") || !strings.Contains(body.Detail, "your view is partial ("+joined+")") {
			t.Errorf("%s: %q", ref, body.Detail)
		}
	}
}

// olderBlocks publishes 0.9.0 below every version but itself.
type olderBlocks struct{ *testBlocks }

func (olderBlocks) Previous(_ context.Context, r block.Ref) (block.Ref, error) {
	if r.Version == "0.9.0" {
		return block.Ref{}, nil
	}
	return block.Ref{Repo: r.Repo, Version: "0.9.0", Digest: "sha256:old"}, nil
}

// TestBlockViewNamesProducersPerEnvironment: an offering's producer
// requirements carry the environments they make it in, or the detection
// that observed them, and the view says where its claims render.
func TestBlockViewNamesProducersPerEnvironment(t *testing.T) {
	b := testBlock(t, "reg.io/acme/pg")
	b.Requires = []block.Requirement{{Kind: block.RequirementProducer, Name: "production", Ref: "reg.io/p@sha256:a", Environments: []string{"production"}},
		{Kind: block.RequirementProducer, Name: "cnpg", Observed: "k8s:db/cnpg"}}
	b.Files[block.ProducersFile] = []byte("producers: {production: \"reg.io/p@sha256:a\"}\nrendersOn: control-plane\n")
	v := blockViewOf(b)
	if v.RendersOn != "control-plane" || v.Requires[0].Environments[0] != "production" || v.Requires[1].Observed != "k8s:db/cnpg" {
		t.Fatalf("%+v", v)
	}
	if blockViewOf(testBlock(t, "reg.io/acme/pg")).RendersOn != "" {
		t.Fatal("a block with no producers file renders somewhere")
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestBlockListTouchedRoute: with touched a local dashboard lists the
// objects Pacto touches, narrowed as the kernel narrows them; a shared one
// lists none, and relation without touched is refused (A38).
func TestBlockListTouchedRoute(t *testing.T) {
	var page BlockList
	getJSON(t, blockHost(t, false)+"/api/block/list?touched=true&relation=managed&q=db", http.StatusOK, &page)
	if len(page.Objects) != 0 || page.Partial == "" {
		t.Errorf("touched = %+v", page)
	}
	getJSON(t, blockHost(t, false)+"/api/block/list?touched=true&installation=eu-child", http.StatusOK, &page)
	if page.Partial == "" {
		t.Errorf("installation = %+v", page)
	}
	reg := &testBlocks{}
	inv := touchedObjects{{Name: "orders-db", Relation: block.RelationManaged, Environment: "prod"}, {Name: "orders-cache", Relation: block.RelationManaged, Environment: "dev"}}
	local := mapServer(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Blocks: block.NewKernel(block.Options{Registry: reg, Inventory: inv})})
	getJSON(t, local+"/api/block/list?touched=true&environment=prod", http.StatusOK, &page)
	if len(page.Objects) != 1 || page.Objects[0].Name != "orders-db" {
		t.Errorf("environment = %+v", page)
	}
	getJSON(t, local+"/api/block/list?touched=true&pageSize=1", http.StatusOK, &page)
	if len(page.Objects) != 1 || page.NextCursor == "" {
		t.Errorf("paged = %+v", page)
	}
	down := mapServer(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Blocks: block.NewKernel(block.Options{Registry: reg, Inventory: touchedDown{}})})
	expectStatus(t, down+"/api/block/list?touched=true", http.StatusServiceUnavailable)
	expectStatus(t, blockHost(t, true)+"/api/block/list?touched=true", http.StatusForbidden)
	expectStatus(t, blockHost(t, false)+"/api/block/list?relation=managed", http.StatusUnprocessableEntity)
	expectStatus(t, blockHost(t, false)+"/api/block/list?environment=prod", http.StatusUnprocessableEntity)
	expectStatus(t, blockHost(t, false)+"/api/block/list?touched=true&relation=managed", http.StatusOK)
}

// touchedObjects answers its objects as one page.
type touchedObjects []block.TouchedObject

func (o touchedObjects) Touched(_ context.Context, q block.ListQuery) (block.TouchedPage, error) {
	page := block.TouchedPage{Objects: append([]block.TouchedObject{}, o...)}
	if len(o) > q.Limit {
		page.Objects, page.Next = page.Objects[:q.Limit], "1"
	}
	return page, nil
}

// touchedDown is an inventory that cannot be read.
type touchedDown struct{}

func (touchedDown) Touched(context.Context, block.ListQuery) (block.TouchedPage, error) {
	return block.TouchedPage{}, errors.New("apiserver down")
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
// found, and a live leg is never run here (LiveTestNeedsLocalCredentials).
func TestBlockTestRoute(t *testing.T) {
	base := blockHost(t, true)
	var rep BlockReport
	postJSON(t, base+"/api/block/test", BlockTestInput{Ref: seenRef}, http.StatusOK, &rep)
	if rep.Ref != "reg.io/acme/seen:1.0.0@sha256:d" || rep.Verdict == "" || len(rep.Checks) == 0 {
		t.Fatalf("report = %+v", rep)
	}
	postJSON(t, base+"/api/block/test", BlockTestInput{Ref: "oci://reg.io/acme/hidden:1.0.0@sha256:d"}, http.StatusNotFound, nil)
	var refused struct{ Code string }
	postJSON(t, base+"/api/block/test", BlockTestInput{Ref: seenRef, Live: true}, http.StatusUnprocessableEntity, &refused)
	if refused.Code != string(refusal.LiveTestNeedsLocalCredentials) {
		t.Errorf("live over HTTP = %+v", refused)
	}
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
	// pending is the plans PublishPending took.
	pending []block.Plan
	err     error
	// sets are the change set ids Publish took; failOn names a block whose
	// publish fails.
	sets   []string
	failOn string
}

func (f *fakeBlockWriter) Plan(_ *http.Request, w *DeclareWorkload, c block.Change) (block.Plan, string, error) {
	f.subjects = append(f.subjects, w)
	p := block.Plan{Kind: c.Kind, Name: c.Name, Declarations: []byte("start: " + c.Start.Name() + "\n"), Files: map[string][]byte{"a.json": []byte("{}")},
		NeedsPerson: []refusal.Code{refusal.NotAllowed}, IntentDigest: "sha256:i"}
	if r, ok := refusal.As(f.err); ok {
		p.Refusals = []refusal.Refusal{*r} // a refused plan holds its refusals
	}
	if c.Kind == block.KindSettings {
		p.Detail = struct {
			Changed     []string          `json:"changed"`
			NeedsPerson []string          `json:"needsPerson"`
			OwnedBy     string            `json:"ownedBy"`
			Level       *BlockLevelChange `json:"level"`
		}{[]string{"profile", "logLevel"}, []string{"profile"}, "Argo CD Application pacto in namespace argocd", &BlockLevelChange{From: "govern", To: "platform", Adds: []string{"applies"}}}
	}
	return p, "ticket", f.err
}

func (f *fakeBlockWriter) Publish(_ *http.Request, w *DeclareWorkload, p block.Plan, changeSet string) (block.Ref, bool, error) {
	f.got, f.subjects, f.sets = append(f.got, p), append(f.subjects, w), append(f.sets, changeSet)
	if f.failOn != "" && p.Change.Name == f.failOn {
		return block.Ref{}, false, refusal.New(refusal.PlanStale, "intentDigest", "moved")
	}
	return block.Ref{Repo: "reg.io/acme/" + p.Change.Name, Version: "draft-1"}, w == nil, f.err
}

func (f *fakeBlockWriter) PlanPending(r *http.Request, c block.Change) (block.Plan, string, error) {
	return f.Plan(r, nil, c)
}

func (f *fakeBlockWriter) PublishPending(r *http.Request, p block.Plan) (block.Ref, bool, error) {
	f.pending = append(f.pending, p)
	return f.Publish(r, nil, p, "")
}

func (f *fakeBlockWriter) Test(_ *http.Request, w *DeclareWorkload, p block.Plan) (block.Report, error) {
	f.got, f.subjects = append(f.got, p), append(f.subjects, w)
	return block.Report{Ref: block.Ref{Repo: "reg.io/acme/" + p.Name}, Verdict: block.VerdictIncomplete}, f.err
}

// TestBlockTestDraftRoute: with change and intentDigest the suite runs on
// the draft of the change the viewer planned, through the writer; exactly
// one of ref and intentDigest, a draft needs its change and a dashboard
// that plans nothing tests no draft (A37).
func TestBlockTestDraftRoute(t *testing.T) {
	w := &fakeBlockWriter{}
	k := block.NewKernel(block.Options{})
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: k, BlockWrites: w})
	in := BlockChangeInput{Kind: "service", Name: "pay", Start: map[string]any{"workload": "pay"}}
	var rep BlockReport
	postJSON(t, base+"/api/block/test", BlockTestInput{Change: &in, IntentDigest: "sha256:i"}, http.StatusOK, &rep)
	if rep.Ref != "reg.io/acme/pay" || rep.Verdict != block.VerdictIncomplete || w.got[0].IntentDigest != "sha256:i" || w.got[0].Change.Name != "pay" {
		t.Fatalf("draft = %+v, %+v", rep, w.got)
	}
	for _, body := range []BlockTestInput{{}, {Ref: seenRef, IntentDigest: "sha256:i"}, {IntentDigest: "sha256:i"}, {Change: &BlockChangeInput{Kind: "service", Start: map[string]any{"nope": 1}}, IntentDigest: "x"}} {
		postJSON(t, base+"/api/block/test", body, http.StatusUnprocessableEntity, nil)
	}
	w.err = refusal.StalePlan("intentDigest", "sha256:i", "sha256:j")
	postJSON(t, base+"/api/block/test", BlockTestInput{Change: &in, IntentDigest: "sha256:i"}, http.StatusUnprocessableEntity, nil)
	postJSON(t, blockHost(t, false)+"/api/block/test", BlockTestInput{Change: &in, IntentDigest: "sha256:i"}, http.StatusForbidden, nil)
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
		Values: map[string]any{"a": 1}, Accept: []BlockAccept{{Field: "f"}},
		AcceptVulnerability: &BlockAcceptVulnerability{ID: "CVE-2026-0001", Until: "2026-12-31", Reason: "r"}}
	var p BlockPlan
	postJSON(t, base+"/api/block/plan", in, http.StatusOK, &p)
	if p.Declarations != "start: workload\n" || p.IntentDigest != "sha256:i" || p.SignTicket != "ticket" || p.Files["a.json"] != "{}" || p.NeedsPerson[0] != string(refusal.NotAllowed) {
		t.Fatalf("plan = %+v", p)
	}
	checkPlainPlan(t, p)
	var pub BlockPublished
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: in, IntentDigest: "sha256:i"}, http.StatusOK, &pub)
	if pub.Ref != "oci://reg.io/acme/pay:draft-1" || !pub.Draft || w.got[0].IntentDigest != "sha256:i" || w.got[0].Change.Edit.Accept[0].Field != "f" ||
		w.got[0].Change.Edit.Vulnerability.Until != "2026-12-31" {
		t.Fatalf("published = %+v, %+v", pub, w.got)
	}
	// edit reaches the change as paths set and keys reset (A36, DM-28).
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: BlockChangeInput{Kind: "ladder", Name: "default",
		Edit: map[string]any{"environments.dev.offerings": []any{"pg"}, "reset": []any{"x"}}}, IntentDigest: "sha256:i"}, http.StatusOK, nil)
	if e := w.got[len(w.got)-1].Change.Edit; e == nil || e.Set["environments.dev.offerings"] == nil || len(e.Reset) != 1 {
		t.Fatalf("edit = %+v", e)
	}
	postJSON(t, base+"/api/block/plan", BlockChangeInput{Kind: "service", Start: map[string]any{"nope": 1}}, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: BlockChangeInput{Kind: "service", Start: map[string]any{"nope": 1}}, IntentDigest: "x"}, http.StatusUnprocessableEntity, nil)
	w.err = refusal.StalePlan("intentDigest", "sha256:i", "sha256:j")
	postJSON(t, base+"/api/block/plan", in, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: in, IntentDigest: "sha256:i"}, http.StatusUnprocessableEntity, nil)
	anon := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(false, AuthState{}), Blocks: k, BlockWrites: w})
	postJSON(t, anon+"/api/block/plan", in, http.StatusForbidden, nil)
}

// checkPlainPlan: a plain plan says its field changes too, and a new block
// has every field new (cold test 15 B2); each code only a person clears
// comes with the catalog's words for it, so no page shows a bare code.
func checkPlainPlan(t *testing.T, p BlockPlan) {
	t.Helper()
	if len(p.Changes) != 1 || p.Changes[0] != (block.FieldChange{Key: "start", To: "workload"}) {
		t.Fatalf("changes = %+v", p.Changes)
	}
	if e, _ := refusal.Lookup(refusal.NotAllowed); p.NeedsPersonWhy != e.Meaning {
		t.Fatalf("needsPersonWhy = %q", p.NeedsPersonWhy)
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

// TestPlanErrorCarriesRefusals: a refused plan answers every refusal it holds
// on the API's refusal.
func TestPlanErrorCarriesRefusals(t *testing.T) {
	held := []refusal.Refusal{{Code: refusal.ParameterOutOfRange, Path: "values.storageGi"}}
	var de *DeliveryError
	if err := planError(refusal.StalePlan("intentDigest", "a", "b"), &BlockPlan{Refusals: held}); !errors.As(err, &de) || len(de.Refusals) != 1 {
		t.Fatalf("planError = %v", err)
	}
}

// testCatalogs lists one offering per catalog, from another registry.
type testCatalogs struct{}

func (testCatalogs) Entries(_ context.Context, c block.Catalog) ([]block.Block, error) {
	return []block.Block{{Kind: block.KindOffering, Name: c.Name + "-pg", Ref: block.Ref{Repo: "vendor.io/" + c.Name + "/pg", Version: "1.0.0", Digest: "sha256:d"},
		Provenance: block.Provenance{Origin: block.OriginCatalog, Catalog: c.Name}}}, nil
}

func (testCatalogs) Judge(_ context.Context, b *block.Block) {
	b.Provenance.Trust, b.Provenance.Publisher, b.Provenance.Verdict = string(refusal.BlockPublisherNotTrusted), "mallory", "passed"
}

// TestBlockListCatalogs: source catalogs lists the entries of the catalogs
// the viewer's fleet holds, each with its catalog, publisher, trust and
// verdict, names the rest as limitations and says when it read them.
func TestBlockListCatalogs(t *testing.T) {
	trust := &block.Trust{Catalogs: []block.Catalog{{Name: "seen", Ref: "reg.io/acme/seen:1.0.0"}, {Name: "other", Ref: "reg.io/acme/other:1.0.0"}}}
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{"seen@x": {ResolvedRef: "oci://reg.io/acme/seen@sha256:d"}}})
	base := mapServer(t, Options{Fleet: fleetOf(q), View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil },
		Blocks: block.NewKernel(block.Options{Catalogs: testCatalogs{}, Facts: func(context.Context) block.Facts { return block.Facts{Read: true, Trust: trust} }})})
	var page BlockList
	getJSON(t, base+"/api/block/list?source=catalogs", http.StatusOK, &page)
	if len(page.Blocks) != 1 || page.Hidden != 0 || page.AsOf == "" || len(page.Limitations) != 1 {
		t.Fatalf("%+v", page)
	}
	if b := page.Blocks[0]; b.Catalog != "seen" || b.Trust != string(refusal.BlockPublisherNotTrusted) || b.Publisher != "mallory" || b.Verdict != "passed" || b.Origin != "catalog" {
		t.Fatalf("%+v", b)
	}
	expectStatus(t, base+"/api/block/list?source=helm", http.StatusUnprocessableEntity)
}

// TestPlanErrorCarriesEveryRefusal: a refused plan answers its first
// refusal with every refusal the plan holds beside it.
func TestPlanErrorCarriesEveryRefusal(t *testing.T) {
	held := []refusal.Refusal{*refusal.New(refusal.ParameterOutOfRange, "values.a", "a"), *refusal.New(refusal.ParameterOutOfRange, "values.b", "b")}
	var de *DeliveryError
	plan := &BlockPlan{Kind: "offering", Declarations: "service: {name: pg}\n", IntentDigest: "sha256:i", Refusals: held}
	if !errors.As(planError(refusal.New(refusal.ParameterOutOfRange, "values.a", "a"), plan), &de) || len(de.Refusals) != 2 {
		t.Fatalf("refusals: %+v", de)
	}
	var body map[string]any
	data, _ := json.Marshal(de)
	if err := json.Unmarshal(data, &body); err != nil || body["declarations"] != plan.Declarations || body["intentDigest"] != "sha256:i" ||
		body["code"] != string(refusal.ParameterOutOfRange) || len(body["refusals"].([]any)) != 2 {
		t.Fatalf("the draft and intent digest sit beside the refusals: %s", data)
	}
}

// TestBlockSettingsReads: the settings kind's own input schema is read
// with no registry, even on a shared dashboard; the settings history
// carries each declaration's values.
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
	access := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/pacto-agent-access", Version: "ro-1", Digest: "sha256:a"}, Kind: block.KindAgentAccess,
		Files: map[string][]byte{"agent-access.yaml": []byte("identities: [agent:claude]\n")}}}}
	getJSON(t, mapServer(t, Options{Blocks: block.NewKernel(block.Options{Registry: access})})+"/api/block/list?kind=agent-access", http.StatusOK, &l)
	if len(l.Blocks) != 1 || !reflect.DeepEqual(l.Blocks[0].Values["identities"], []any{"agent:claude"}) {
		t.Fatalf("agent access = %+v", l)
	}
	pmap := &testBlocks{blocks: []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/pacto-ladders", Version: "platform-map-1", Digest: "sha256:l"}, Kind: block.KindLadder,
		Files: map[string][]byte{"ladder.yaml": []byte("environments: [{name: prod, offerings: [postgresql]}]\nladders: []\n")}}}}
	getJSON(t, mapServer(t, Options{Blocks: block.NewKernel(block.Options{Registry: pmap})})+"/api/block/list?kind=ladder", http.StatusOK, &l)
	if len(l.Blocks) != 1 || !reflect.DeepEqual(l.Blocks[0].Values["environments"], []any{map[string]any{"name": "prod", "offerings": []any{"postgresql"}}}) {
		t.Fatalf("platform map = %+v", l)
	}
}

// TestBlockSettingsPlan: a settings plan says the keys it changes, those a
// person changes and who owns the release; the capabilities let only a local
// dashboard with block writes edit settings.
func TestBlockSettingsPlan(t *testing.T) {
	w := &fakeBlockWriter{}
	o := Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w}
	var p BlockPlan
	postJSON(t, serveOptions(t, o)+"/api/block/plan", BlockChangeInput{Kind: "settings", Values: map[string]any{"profile": "govern"}}, http.StatusOK, &p)
	if strings.Join(p.Changed, ",") != "profile,logLevel" || strings.Join(p.PersonKeys, ",") != "profile" || p.OwnedBy != "Argo CD Application pacto in namespace argocd" ||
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
	o.BlockWrites = settingsFake{w}
	if c := capabilitiesOf(t, o).Body; !c.SettingsWrite {
		t.Fatalf("a writer that writes settings for this caller: %+v", c)
	}
}

// settingsFake writes settings for every caller (SettingsWriter).
type settingsFake struct{ *fakeBlockWriter }

func (settingsFake) WritesSettings(*http.Request) bool { return true }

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

// TestOpenAPIBlockPlanRefusal: a refused plan's 422 body is DeliveryError
// in the contract, with the refusals and the plan beside them (draft and
// intent digest), so the generated SDK types it.
func TestOpenAPIBlockPlanRefusal(t *testing.T) {
	raw, err := ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Ref string `json:"$ref"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if ref := doc.Paths["/api/block/plan"]["post"].Responses["422"].Content["application/json"].Schema.Ref; ref != "#/components/schemas/DeliveryError" {
		t.Fatalf("block-plan 422 = %q", ref)
	}
	props := doc.Components.Schemas["DeliveryError"].Properties
	for _, f := range []string{"code", "message", "refusals", "declarations", "files", "intentDigest", "grade"} {
		if props[f] == nil {
			t.Errorf("DeliveryError has no %s", f)
		}
	}
}

// TestReadSetupNamesProvidersFirst: asked for no provider the detail names
// the providers alone; a provider the index lists whose steps cannot be
// read is the kernel's refusal.
func TestReadSetupNamesProvidersFirst(t *testing.T) {
	var out BlockDetail
	if err := readSetup(block.Block{}, []string{"aws"}, "", &out); err != nil || len(out.Setup) != 1 || out.Steps != "" {
		t.Fatalf("%+v %v", out, err)
	}
	if err := readSetup(block.Block{Name: "pg"}, []string{"aws"}, "aws", &out); err == nil || !strings.Contains(err.Error(), "ships no setup steps for aws") {
		t.Fatal(err)
	}
}

// TestBlockPublishSetRoute: an ordered publish decodes every change first,
// publishes them through the writer in dependency order under one change
// set id (the caller's, else a fresh one), stops at the first failure and
// resumes from the step a retry names; a change that does not decode, or
// names another change set, publishes nothing.
func TestBlockPublishSetRoute(t *testing.T) {
	w := &fakeBlockWriter{failOn: "checkout"}
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w})
	change := func(kind, name string) BlockPublishInput {
		return BlockPublishInput{BlockChangeInput: BlockChangeInput{Kind: kind, Name: name}, IntentDigest: "sha256:" + name}
	}
	in := BlockPublishSetInput{ChangeSet: "canvas-1", Changes: []BlockPublishInput{change("stage", "web-prod"), change("service", "checkout"), change("offering", "postgresql"), change("ladder", "web")}}
	var out BlockPublishedSet
	postJSON(t, base+"/api/block/publish/set", in, http.StatusOK, &out)
	status := func() (got []string) {
		for _, s := range out.Steps {
			got = append(got, s.Name+"="+s.Status)
		}
		return got
	}
	if out.ChangeSet != "canvas-1" || !slices.Equal(status(), []string{"web=published", "postgresql=published", "checkout=failed", "web-prod=skipped"}) ||
		out.Steps[0].Ref != "oci://reg.io/acme/web:draft-1" || out.Steps[2].Code != refusal.PlanStale || !slices.Equal(w.sets, []string{"canvas-1", "canvas-1", "canvas-1"}) {
		t.Fatalf("%+v %v", out, w.sets)
	}
	w.failOn, w.got = "", nil
	in.ResumeFrom = 2
	postJSON(t, base+"/api/block/publish/set", in, http.StatusOK, &out)
	if !slices.Equal(status(), []string{"web=skipped", "postgresql=skipped", "checkout=published", "web-prod=published"}) || len(w.got) != 2 || w.got[0].IntentDigest != "sha256:checkout" {
		t.Fatalf("%+v %+v", out, w.got)
	}
	postJSON(t, base+"/api/block/publish/set", BlockPublishSetInput{Changes: []BlockPublishInput{change("ladder", "web")}}, http.StatusOK, &out)
	if !strings.HasPrefix(out.ChangeSet, "cs-") || w.sets[len(w.sets)-1] != out.ChangeSet {
		t.Fatalf("%+v %v", out, w.sets)
	}
	w.got = nil
	bad := change("service", "x")
	bad.Start = map[string]any{"nope": 1}
	other := change("ladder", "web")
	other.ChangeSet = "other"
	for _, body := range []BlockPublishSetInput{
		{Changes: []BlockPublishInput{change("ladder", "web"), bad}},
		{ChangeSet: "canvas-1", Changes: []BlockPublishInput{other}},
		{Changes: []BlockPublishInput{change("ladder", "web")}, ResumeFrom: 1},
		{Changes: []BlockPublishInput{change("ladder", "web")}, ChangeSet: "a b"},
	} {
		postJSON(t, base+"/api/block/publish/set", body, http.StatusUnprocessableEntity, nil)
	}
	if len(w.got) != 0 {
		t.Fatalf("a refused set published %+v", w.got)
	}
	postJSON(t, base+"/api/block/publish", BlockPublishInput{BlockChangeInput: BlockChangeInput{Kind: "ladder", Name: "web"}, IntentDigest: "sha256:i", ChangeSet: "canvas-2"}, http.StatusOK, nil)
	if w.sets[len(w.sets)-1] != "canvas-2" {
		t.Fatalf("%v", w.sets)
	}
	anon := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(false, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w})
	postJSON(t, anon+"/api/block/publish/set", in, http.StatusForbidden, nil)
}

// TestBlockAttachmentsRoute: the route answers the view's attachments, the
// fleet's own read, never null; with no attachable offering in view, none.
func TestBlockAttachmentsRoute(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	base := mapServer(t, Options{Fleet: fleetOf(q), Blocks: block.NewKernel(block.Options{})})
	var got map[string][]fleet.AttachPair
	getJSON(t, base+"/api/block/attachments", http.StatusOK, &got)
	if pairs, ok := got["pairs"]; !ok || pairs == nil || len(pairs) != len(q.Attachments()) {
		t.Fatalf("%+v", got)
	}
}

// TestBlockConnectionRoute: the route answers the fleet's own read of what
// an offering in view gives the workload in the environment asked, keys
// never null, and refuses a request with no offering.
func TestBlockConnectionRoute(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	base := mapServer(t, Options{Fleet: fleetOf(q), Blocks: block.NewKernel(block.Options{})})
	var got fleet.OfferingConnection
	getJSON(t, base+"/api/block/connection?offering=postgresql&environment=staging", http.StatusOK, &got)
	if want := q.OfferingConnection("postgresql", "staging"); !reflect.DeepEqual(got, want) || got.Keys == nil {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	getJSON(t, base+"/api/block/connection", http.StatusUnprocessableEntity, nil)
	// R15-fields: each certificate on the claim answers the one TLS record (pkg/prereq TLSOf); a malformed one is left out
	got = fleet.OfferingConnection{}
	getJSON(t, base+"/api/block/connection?offering=postgresql&configuration=orders-db&certificates=pg-cert:pg.acme.io,bad,:x", http.StatusOK, &got)
	if !reflect.DeepEqual(got.TLS, []prereq.TLS{prereq.TLSOf("pg-cert", "pg.acme.io", "orders-db", "postgresql")}) || got.TLS[0].Variables[0].Name != "ORDERS_DB_SSLROOTCERT" {
		t.Fatalf("tls: %+v", got.TLS)
	}
}

// TestBlockConnectionRouteNamesTheSecret (B2/C2): with the service and its
// configuration, the Secret answers the name the promoter gives the claim,
// known before anything is created, never the {name} placeholder; a service
// the fleet does not hold yet (a new one) is named with no domain. Each key
// answers the variable the promoter names it (delivery.EnvName).
func TestBlockConnectionRouteNamesTheSecret(t *testing.T) {
	col := testutil.CanonicalCollection(t)
	aws := col.Revisions[testutil.CanonicalAwsRdsRev].Bundle
	aws.FS = testutil.Overlay(aws.FS, map[string]string{"producers.yaml": "target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\n" +
		"outputs: {keys: [host], secret: '{name}-conn'}\n"})
	q := fleet.NewQuery(testutil.BuildCanonical(t, col))
	base := mapServer(t, Options{Fleet: fleetOf(q), Blocks: block.NewKernel(block.Options{})})
	svc := q.Snapshot().Services[slices.Sorted(maps.Keys(q.Snapshot().Services))[0]]
	want := q.OfferingConnection("postgresql", "")
	if !strings.Contains(want.Secret, "{name}") {
		t.Fatalf("the fixture's Secret names no claim: %q", want.Secret)
	}
	for i := range want.Keys {
		want.Keys[i].Env = delivery.EnvName("database", want.Keys[i].Key)
		want.Keys[i].Example = prereq.Example(want.Keys[i].Key, "postgresql", "database")
	}
	for name, domain := range map[string]string{svc.Name: svc.Domain, "brand-new": ""} {
		var got fleet.OfferingConnection
		getJSON(t, base+"/api/block/connection?offering=postgresql&service="+url.QueryEscape(name)+"&configuration=database", http.StatusOK, &got)
		if w := strings.ReplaceAll(want.Secret, "{name}", delivery.ResourceName(domain, name, "database", "")); got.Secret != w || !reflect.DeepEqual(got.Keys, want.Keys) {
			t.Errorf("%s: secret %q keys %+v, want %q %+v", name, got.Secret, got.Keys, w, want.Keys)
		}
	}
}

// TestPlanViewCarriesNotes: the notes a plan found that do not stop it
// (RouteServesNoEnvironment) reach the review, code and next step whole.
func TestPlanViewCarriesNotes(t *testing.T) {
	n := block.Note{Code: refusal.RouteServesNoEnvironment, Path: "configurations.r.values.gateway", Message: "the route would answer nowhere", Next: "ask team-b"}
	if v := planView(block.Plan{Kind: block.KindService, Notes: []block.Note{n}}, ""); len(v.Notes) != 1 || v.Notes[0] != n {
		t.Fatalf("%+v", v.Notes)
	}
}

// TestBlockGetNamesNeedsAndServes: the summary of a block names the sibling
// configurations its schema needs, from the schema alone, so a user-made
// offering lists its needs as a starter does; a plan view carries a
// service's parts and empty slots.
func TestBlockGetNamesNeedsAndServes(t *testing.T) {
	b := testBlock(t, "reg.io/acme/seen")
	b.Params = schemax.Doc{"type": "object", "required": []any{"store"}, "properties": map[string]any{
		"store": map[string]any{"type": "string", "x-pacto-dependency": "bucket"}, "size": map[string]any{"type": "integer"}}}
	b.Files[block.ProducersFile] = []byte("cost: none\n")
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{"seen@x": {ResolvedRef: "oci://reg.io/acme/seen@sha256:d"}}})
	k := block.NewKernel(block.Options{Registry: &testBlocks{blocks: []block.Block{b}}})
	base := mapServer(t, Options{Fleet: fleetOf(q), Blocks: k})
	var d BlockDetail
	getJSON(t, base+"/api/block/get?ref="+url.QueryEscape(seenRef), http.StatusOK, &d)
	// Every field of the shared summary reaches the answer as the kernel
	// composed it, so the dashboard's copy of the fields cannot drift from
	// the CLI's and MCP's (app.BlockView.WithSummary).
	sum := reflect.ValueOf(k.Summary(t.Context(), b))
	for i := range sum.NumField() {
		name := sum.Type().Field(i).Name
		got := reflect.ValueOf(d).FieldByName(name)
		if !got.IsValid() || !reflect.DeepEqual(got.Interface(), sum.Field(i).Interface()) {
			t.Errorf("summary field %s: answer %v, kernel %v", name, got, sum.Field(i))
		}
	}
	if d.Cost[block.AnyEnvironment].Runs != producer.RunsInCluster {
		t.Errorf("cost %+v", d.Cost)
	}
	if len(d.Needs) != 1 || d.Needs[0] != (block.Need{Path: "store", Offering: "bucket", Required: true}) || d.Serves != nil {
		t.Fatalf("needs %+v serves %+v", d.Needs, d.Serves)
	}
	var code BlockDetail
	getJSON(t, base+"/api/block/get?ref="+url.QueryEscape(seenRef)+"&detail=code", http.StatusOK, &code)
	if code.Needs != nil {
		t.Fatalf("a detail view names needs: %+v", code.Needs)
	}
	p := block.Plan{Kind: block.KindService, Parts: map[string][]string{"lgtm": {"backups", "grafana-db"}}, Slots: []block.EmptySlot{{Configuration: "lgtm", Path: "storage", Needs: "bucket"}},
		Admits: []block.Admit{{Entry: "payments/cart@dev", Admits: "payments/cart"}}, Says: []string{"lgtm uses backups"}}
	if v := planView(p, ""); len(v.Parts["lgtm"]) != 2 || len(v.Slots) != 1 || v.Slots[0].Needs != "bucket" || len(v.Admits) != 1 || len(v.Says) != 1 {
		t.Fatalf("%+v %+v %+v", v.Parts, v.Slots, v.Admits)
	}
}

// digestlessWriter plans with no intent digest and no refusal.
type digestlessWriter struct{ *fakeBlockWriter }

func (d digestlessWriter) Plan(r *http.Request, w *DeclareWorkload, c block.Change) (block.Plan, string, error) {
	p, t, err := d.fakeBlockWriter.Plan(r, w, c)
	p.IntentDigest = ""
	return p, t, err
}

// TestBlockPlanWithoutDigestIsRefused (R15-fields): a plan publish cannot
// take always carries its refusal, so a page never words why it did not plan.
func TestBlockPlanWithoutDigestIsRefused(t *testing.T) {
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: digestlessWriter{&fakeBlockWriter{}}})
	var e struct{ Code, Message string }
	postJSON(t, base+"/api/block/plan", BlockChangeInput{Kind: "ladder", Name: "platform-map"}, http.StatusUnprocessableEntity, &e)
	if e.Code != string(refusal.Unplannable) || !strings.Contains(e.Message, "no intent digest") {
		t.Fatalf("%+v", e)
	}
}

// TestAcceptVulnerabilityReasonIsThePlans (R17-07, RC05): an empty reason
// reaches the plan, whose own rule refuses it at --reason with a code, so a
// form shows it at its field once the person typed there. The request schema
// refused the whole request before (422, "validation failed" at
// acceptVulnerability.reason), which the exception form read as a check that
// could not run and said before anything was typed.
func TestAcceptVulnerabilityReasonIsThePlans(t *testing.T) {
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: &fakeBlockWriter{}})
	in := BlockChangeInput{Kind: "service", Name: "pay", AcceptVulnerability: &BlockAcceptVulnerability{ID: "CVE-2026-0001", Until: "2026-12-31"}}
	postJSON(t, base+"/api/block/plan", in, http.StatusOK, nil)
}
