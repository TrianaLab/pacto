package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// blockParams are an offering's closed parameters: a bounded size, a
// required region and a writeOnly password.
const blockParams = `{"type":"object","additionalProperties":false,"required":["region"],"properties":{
  "storageGi":{"type":"integer","minimum":10,"maximum":500,"x-pacto-tier":"tunable"},
  "region":{"type":"string","x-pacto-tier":"tunable"},
  "password":{"type":"string","writeOnly":true}}}`

// fakeBlocks is a registry of blocks listed in order, read by repo@digest.
type fakeBlocks struct {
	blocks []block.Block
	err    error
}

func (f *fakeBlocks) Resolve(_ context.Context, r block.Ref) (block.Block, error) {
	for _, b := range f.blocks {
		if b.Ref.Repo == r.Repo && b.Ref.Digest == r.Digest {
			return b, nil
		}
	}
	return block.Block{}, refusal.New(refusal.NotFound, r.String(), "no such block")
}

func (f *fakeBlocks) List(_ context.Context, q block.ListQuery) (block.ListPage, error) {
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
		if q.Kind == "" || f.blocks[i].Kind == q.Kind {
			page.Blocks = append(page.Blocks, f.blocks[i])
		}
	}
	return page, nil
}

// echoPlanner plans every change with its start's name in the
// declarations and publishes a draft.
type echoPlanner struct {
	published []block.Approval
	err       error
}

func (e *echoPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	if e.err != nil {
		return block.Plan{}, e.err
	}
	decl := "start: " + c.Start.Name() + "\n"
	if c.Start != nil && c.Start.Skeleton != "" {
		decl += "language: " + c.Start.Skeleton + "\n"
	}
	if c.Start != nil && c.Start.Variables != nil {
		data, _ := json.Marshal(c.Start.Variables)
		decl += "variables: " + string(data) + "\n"
	}
	return block.Plan{Declarations: []byte(decl), Files: map[string][]byte{"a.json": []byte("{}")}, IntentDigest: "sha256:" + c.Name}, nil
}

func (e *echoPlanner) Publish(_ context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	e.published = append(e.published, a)
	return block.Ref{Repo: "reg.io/acme/" + p.Name, Version: "draft-1"}, nil
}

// pgBlock is a pinned offering with parameters, a setup provider and a
// declaration.
func pgBlock(t *testing.T) block.Block {
	t.Helper()
	var doc schemax.Doc
	if err := json.Unmarshal([]byte(blockParams), &doc); err != nil {
		t.Fatal(err)
	}
	return block.Block{Ref: block.Ref{Repo: "reg.io/acme/postgresql", Version: "1.0.0", Digest: "sha256:pg"}, Kind: block.KindOffering, Name: "postgresql",
		Params: doc, Produces: []block.Output{{Kind: "interface", Name: "sql"}}, Suite: []contract.Check{{Name: "smoke"}},
		Files: map[string][]byte{"pacto.yaml": []byte("service: postgresql\n"), "docs/setup/aws.md": []byte("1. create a role\n")}}
}

const pgRef = "oci://reg.io/acme/postgresql:1.0.0@sha256:pg"

// blockServer is a server with block tools over the fake registry.
func blockServer(t *testing.T, writes bool, pl *echoPlanner, blocks ...block.Block) *mcpsdk.ClientSession {
	t.Helper()
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}, Registry: &fakeBlocks{blocks: blocks}})
	return catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: writes}}))
}

func blockCall(t *testing.T, s *mcpsdk.ClientSession, name string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

func blockAnswer(t *testing.T, res *mcpsdk.CallToolResult) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(contentText(res)), &m); err != nil {
		t.Fatalf("%v: %s", err, contentText(res))
	}
	return m
}

// TestBlockToolsRegisterOnlyWithKernel: no kernel registers no block tool;
// one registers the reads, and plan and publish only when it writes.
func TestBlockToolsRegisterOnlyWithKernel(t *testing.T) {
	count := func(s *mcpsdk.Server) int {
		n := 0
		for name := range listTools(t, s) {
			if strings.HasPrefix(name, "pacto_block_") {
				n++
			}
		}
		return n
	}
	k := block.NewKernel(block.Options{})
	for _, tc := range []struct {
		m    *BlockMode
		want int
	}{{nil, 0}, {&BlockMode{Kernel: k}, 4}, {&BlockMode{Kernel: k, Writes: true}, 6}} {
		if got := count(mustNew("test", Authoring{}, Modes{Blocks: tc.m})); got != tc.want {
			t.Errorf("%+v: %d block tools, want %d", tc.m, got, tc.want)
		}
	}
	if !servedBy(Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}})("pacto_block_publish") || servedBy(Authoring{}, Modes{})("pacto_block_get") {
		t.Error("servedBy misreads the block tools")
	}
}

// TestBlockValuesNeverArgumentInvalid: a value outside a block's schema
// reaches block.Check and answers its parameter code at its field, on check
// and on plan; the SDK never refuses it first.
func TestBlockValuesNeverArgumentInvalid(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{}, pgBlock(t))
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"pacto_block_check", map[string]any{"ref": pgRef, "values": map[string]any{"region": "eu", "storageGi": "x"}}},
		{"pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "block": pgRef, "values": map[string]any{"region": "eu", "storageGi": "x"}}},
	} {
		res := blockCall(t, s, tc.tool, tc.args)
		r := structuredRefusal(t, res)
		if !res.IsError || r == nil || r.Code != refusal.ParameterOutOfRange || r.Path != "values.storageGi" {
			t.Errorf("%s: %+v %s", tc.tool, r, contentText(res))
		}
	}
	res := blockCall(t, s, "pacto_block_check", map[string]any{"ref": pgRef, "values": map[string]any{"region": "eu"}})
	if res.IsError || blockAnswer(t, res)["ref"] != pgRef {
		t.Errorf("good values: %s", contentText(res))
	}
}

// TestToolInputMirrorsBlockSchema: pacto_block_get's input_schema is
// block.InputSchema byte for byte.
func TestToolInputMirrorsBlockSchema(t *testing.T) {
	b := pgBlock(t)
	res := blockCall(t, blockServer(t, false, &echoPlanner{}, b), "pacto_block_get", map[string]any{"ref": pgRef, "detail": "input_schema"})
	var out struct {
		InputSchema json.RawMessage `json:"inputSchema"`
	}
	_ = json.Unmarshal([]byte(contentText(res)), &out)
	if string(out.InputSchema) != string(block.InputSchema(b)) {
		t.Fatalf("got %s\nwant %s", out.InputSchema, block.InputSchema(b))
	}
}

// TestBlockGetDetails: each detail answers its one view; an unknown
// provider and an unreadable block are refused.
func TestBlockGetDetails(t *testing.T) {
	s := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	for detail, key := range map[string]string{"": "setup", "schema": "schema", "setup": "providers", "code": "declarations", "graph": "produces", "suite": "suite"} {
		args := map[string]any{"ref": pgRef}
		if detail != "" {
			args["detail"] = detail
		}
		res := blockCall(t, s, "pacto_block_get", args)
		if res.IsError || blockAnswer(t, res)[key] == nil {
			t.Errorf("detail %q: %s", detail, contentText(res))
		}
	}
	if m := blockAnswer(t, blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "setup", "provider": "aws"})); m["steps"] != "1. create a role\n" {
		t.Errorf("setup aws: %v", m)
	}
	for _, args := range []map[string]any{{"ref": pgRef, "detail": "setup", "provider": "gcp"}, {"ref": "oci://reg.io/acme/gone:1@sha256:x"}} {
		if res := blockCall(t, s, "pacto_block_get", args); !res.IsError || structuredRefusal(t, res) == nil {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
}

// TestBlockListCursor: a list pages by an opaque cursor bound to its
// arguments, says it pins nothing, and refuses a cursor for other arguments.
func TestBlockListCursor(t *testing.T) {
	var blocks []block.Block
	for i := range 3 {
		b := pgBlock(t)
		b.Name, b.Ref.Repo = "pg"+strconv.Itoa(i), "reg.io/acme/pg"+strconv.Itoa(i)
		blocks = append(blocks, b)
	}
	s := blockServer(t, false, &echoPlanner{}, blocks...)
	first := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{"page_size": 2}))
	cursor, _ := first["nextCursor"].(string)
	if len(first["blocks"].([]any)) != 2 || cursor == "" || first["pinned"] != false {
		t.Fatalf("first page: %v", first)
	}
	second := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{"page_size": 2, "cursor": cursor}))
	if bs := second["blocks"].([]any); len(bs) != 1 || bs[0].(map[string]any)["name"] != "pg2" || second["nextCursor"] != nil {
		t.Fatalf("second page: %v", second)
	}
	for _, args := range []map[string]any{{"cursor": cursor, "kind": "service"}, {"cursor": "not-a-cursor"}, {"page_size": 501}} {
		if res := blockCall(t, s, "pacto_block_list", args); !res.IsError {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
	var many []block.Block
	for range 60 {
		many = append(many, pgBlock(t))
	}
	capped := blockAnswer(t, blockCall(t, blockServer(t, false, &echoPlanner{}, many...), "pacto_block_list", nil))
	if c, _ := capped["capped"].(map[string]any); c == nil || c["rest"].(map[string]any)["arguments"].(map[string]any)["cursor"] == nil {
		t.Errorf("a page over the cap names no next page: %v", capped["capped"])
	}
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{err: errors.New("index down")}})
	res := blockCall(t, catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k}})), "pacto_block_list", nil)
	if !res.IsError {
		t.Errorf("an unreadable index answered: %s", contentText(res))
	}
}

// TestBlockPlanStarts: each start key reaches the kernel as its start
// (upgrade_origin and revision included); an unknown key, two starts or a
// bad action are refused before the planner runs.
func TestBlockPlanStarts(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{}, pgBlock(t))
	for key, v := range map[string]any{"scratch": map[string]any{"dir": "."}, "workload": "billing/invoices", "inferred": pgRef, "golden_path": pgRef,
		"catalog": pgRef, "import": pgRef, "external": map[string]any{"identity": "rds:x"}, "wrap": map[string]any{"kind": "helm"},
		"upgrade_origin": map[string]any{"to": pgRef}, "revision": map[string]any{"digest": "sha256:old"}} {
		res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{key: v}})
		want := "start: " + strings.ReplaceAll(key, "_", "-") + "\n"
		if res.IsError || blockAnswer(t, res)["declarations"] != want {
			t.Errorf("start %s: %s", key, contentText(res))
		}
	}
	for _, args := range []map[string]any{
		{"kind": "service", "start": map[string]any{"adopt_live": true}},
		{"kind": "service", "start": map[string]any{"workload": "a", "catalog": pgRef}},
		{"kind": "service", "action": "explode"},
		{"kind": "nope"},
	} {
		res := blockCall(t, s, "pacto_block_plan", args)
		if r := structuredRefusal(t, res); !res.IsError || r == nil {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
	if res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "start": nil, "accept": []any{map[string]any{"field": "db"}}, "overlay": map[string]any{"a": 1}}); !res.IsError ||
		structuredRefusal(t, res).Path != "overlay" {
		t.Errorf("overlay: %s", contentText(res))
	}
}

// TestBlockPlanLanguage: language reaches a golden-path start as the
// skeleton the service starts from, and is refused with any other start.
func TestBlockPlanLanguage(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{}, pgBlock(t))
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"golden_path": pgRef}, "language": "python"})
	if res.IsError || blockAnswer(t, res)["declarations"] != "start: golden-path\nlanguage: python\n" {
		t.Errorf("golden path: %s", contentText(res))
	}
	res = blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "start": map[string]any{"workload": "billing/invoices"}, "language": "python"})
	if r := structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "language" {
		t.Errorf("workload: %s", contentText(res))
	}
}

// TestBlockPlanVariables: variables reach a golden-path start as the
// template variables it renders, and are refused with any other start.
func TestBlockPlanVariables(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{}, pgBlock(t))
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"golden_path": pgRef},
		"variables": map[string]any{"replicas": 3}})
	if res.IsError || blockAnswer(t, res)["declarations"] != "start: golden-path\nvariables: {\"replicas\":3}\n" {
		t.Errorf("golden path: %s", contentText(res))
	}
	res = blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "start": map[string]any{"workload": "billing/invoices"}, "variables": map[string]any{"replicas": 3}})
	if r := structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "variables" {
		t.Errorf("workload: %s", contentText(res))
	}
}

// TestBlockPlanActionDelete: deleting a block names the person it needs
// and, with no port that reads what uses it, is refused with the kind's
// in-use code: an unread use is never "not in use".
func TestBlockPlanActionDelete(t *testing.T) {
	res := blockCall(t, blockServer(t, true, &echoPlanner{}), "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "action": "delete"})
	sc, _ := json.Marshal(res.StructuredContent)
	if r := structuredRefusal(t, res); !res.IsError || r.Code != refusal.VersionInUse || !strings.Contains(string(sc), `"needsPerson":["DestructiveNeedsPerson"]`) {
		t.Fatalf("%s", contentText(res))
	}
}

// TestBlockPlanUpgradeOrigin and TestBlockPlanRollbackByDigest are in
// TestBlockPlanStarts: the upgrade_origin and revision starts reach the
// kernel as Start.UpgradeOrigin and Start.Revision.

// TestBlockPublishPersonCodeReturnsPrompt: publishing a plan that needs a
// person writes nothing and answers the decision to prepare; any other plan
// writes a draft for the person named, and a digest nobody planned is
// refused.
func TestBlockPublishPersonCodeReturnsPrompt(t *testing.T) {
	pl := &echoPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:person", NeedsPerson: []refusal.Code{refusal.DestructiveNeedsPerson}})
	var seen block.Approval
	caller := func(ctx context.Context, _ block.Change, a block.Approval) (context.Context, error) {
		seen = a
		return ctx, nil
	}
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, Caller: caller}, plans)
	s := catalogSession(t, server)
	m := blockAnswer(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:person", "on_behalf_of": "ana"}))
	if m["written"] != false || !strings.Contains(m["prepareDecision"].(string), "DestructiveNeedsPerson") || len(pl.published) != 0 {
		t.Fatalf("%v", m)
	}
	if res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"workload": "orders"}}); res.IsError {
		t.Fatal(contentText(res))
	}
	if r := structuredRefusal(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders"})); r == nil || r.Path != "on_behalf_of" {
		t.Fatalf("no on_behalf_of: %+v", r)
	}
	m = blockAnswer(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana"}))
	if m["written"] != true || m["ref"] != "oci://reg.io/acme/orders:draft-1" || !seen.Agent || seen.OnBehalfOf != "ana" || len(pl.published) != 1 {
		t.Fatalf("%v %+v", m, seen)
	}
	if r := structuredRefusal(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:other"})); r == nil || r.Code != refusal.IntentRequired {
		t.Fatalf("unplanned digest: %+v", r)
	}
}

// TestBlockWritesFail: a caller that cannot be built and a planner or
// publish that fails answer as refusals, never as a write.
func TestBlockWritesFail(t *testing.T) {
	boom := errors.New("no cluster")
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "x", IntentDigest: "sha256:x"})
	plans.put("local", block.Plan{Kind: "nope", Name: "y", IntentDigest: "sha256:y"})
	for name, tc := range map[string]struct {
		caller func(context.Context, block.Change, block.Approval) (context.Context, error)
		pl     *echoPlanner
		tool   string
		args   map[string]any
	}{
		"plan caller":    {func(context.Context, block.Change, block.Approval) (context.Context, error) { return nil, boom }, &echoPlanner{}, "pacto_block_plan", map[string]any{"kind": "service"}},
		"planner":        {nil, &echoPlanner{err: boom}, "pacto_block_plan", map[string]any{"kind": "service"}},
		"publish caller": {func(context.Context, block.Change, block.Approval) (context.Context, error) { return nil, boom }, &echoPlanner{}, "pacto_block_publish", map[string]any{"intent_digest": "sha256:x", "on_behalf_of": "ana"}},
		"publish kind":   {nil, &echoPlanner{}, "pacto_block_publish", map[string]any{"intent_digest": "sha256:y", "on_behalf_of": "ana"}},
	} {
		server := newBareServer("test", mcpsdk.ServerOptions{})
		k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: tc.pl}})
		registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, Caller: tc.caller}, plans)
		if res := blockCall(t, catalogSession(t, server), tc.tool, tc.args); !res.IsError {
			t.Errorf("%s: %s", name, contentText(res))
		}
	}
}

// TestBlockTestAnswersTheReport: pacto_block_test answers the suite's
// report for the block, and a block that cannot be read fails check 1.
func TestBlockTestAnswersTheReport(t *testing.T) {
	s := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	if m := blockAnswer(t, blockCall(t, s, "pacto_block_test", map[string]any{"ref": pgRef})); m["Verdict"] == nil {
		t.Fatalf("%v", m)
	}
	if m := blockAnswer(t, blockCall(t, s, "pacto_block_test", map[string]any{"ref": "oci://reg.io/acme/gone:1@sha256:x"})); m["Verdict"] != block.VerdictFailed {
		t.Fatalf("%v", m)
	}
}

// TestBlockPlansAreBounded: the plan store keeps the newest maxBlockPlans.
func TestBlockPlansAreBounded(t *testing.T) {
	s := &blockPlans{plans: map[string]block.Plan{}}
	for i := range maxBlockPlans + 1 {
		s.put("a", block.Plan{IntentDigest: strconv.Itoa(i)})
	}
	s.put("a", block.Plan{IntentDigest: "64"})
	if _, ok := s.get("a", "0"); ok || len(s.plans) != maxBlockPlans {
		t.Fatalf("%d plans", len(s.plans))
	}
	if _, ok := s.get("a", "64"); !ok {
		t.Fatal("the newest plan is gone")
	}
}

// TestViewedBlocksHideOutsideTheView: over HTTP the block reads answer only
// the blocks a revision in the caller's view comes from; the rest are
// counted on a list page and read as missing, and a view that cannot be
// read fails the call.
func TestViewedBlocksHideOutsideTheView(t *testing.T) {
	seen := pgBlock(t)
	hidden := pgBlock(t)
	hidden.Ref.Repo = "reg.io/acme/hidden"
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{seen, hidden}}})
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"postgresql@x": {ResolvedRef: "oci://reg.io/acme/postgresql@sha256:pg"}}})
	var viewErr error
	f := &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, viewErr }}}
	b := ViewedBlocks(k, f)
	if b.Writes || b.Caller != nil {
		t.Fatal("ViewedBlocks plans and publishes nothing")
	}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: b}))
	page := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{}))
	if blocks := page["blocks"].([]any); len(blocks) != 1 || page["hidden"] != float64(1) {
		t.Fatalf("list: %v", page)
	}
	hiddenRef := "oci://reg.io/acme/hidden:1.0.0@sha256:pg"
	for _, tool := range []string{"pacto_block_get", "pacto_block_check", "pacto_block_test"} {
		if res := blockCall(t, s, tool, map[string]any{"ref": hiddenRef}); !res.IsError || !strings.Contains(contentText(res), "your view") {
			t.Errorf("%s hidden: %s", tool, contentText(res))
		}
		args := map[string]any{"ref": pgRef}
		if tool == "pacto_block_check" {
			args["values"] = map[string]any{"region": "eu"}
		}
		if res := blockCall(t, s, tool, args); res.IsError {
			t.Errorf("%s seen: %s", tool, contentText(res))
		}
	}
	viewErr = errors.New("review failed")
	if res := blockCall(t, s, "pacto_block_list", map[string]any{}); !res.IsError || !strings.Contains(contentText(res), "review failed") {
		t.Errorf("list with an unreadable view: %s", contentText(res))
	}
	if res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef}); !res.IsError {
		t.Errorf("get with an unreadable view: %s", contentText(res))
	}
	viewErr = nil
	f.Src = func(context.Context) (*fleet.Query, error) { return nil, errors.New("no fleet") }
	if res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef}); !res.IsError {
		t.Errorf("get with no fleet: %s", contentText(res))
	}
}

// Head and Previous read no history: no version precedes another here.
func (*fakeBlocks) Head(context.Context, string) (string, error) { return "", nil }

func (*fakeBlocks) Previous(context.Context, block.Ref) (block.Ref, error) { return block.Ref{}, nil }

// testCatalogs lists one offering per catalog, from another registry.
type testCatalogs struct{}

func (testCatalogs) Entries(_ context.Context, c block.Catalog) ([]block.Block, error) {
	return []block.Block{{Kind: block.KindOffering, Name: c.Name + "-pg", Ref: block.Ref{Repo: "vendor.io/" + c.Name + "/pg", Version: "1.0.0", Digest: "sha256:pg"},
		Provenance: block.Provenance{Origin: block.OriginCatalog, Catalog: c.Name}}}, nil
}

func (testCatalogs) Judge(_ context.Context, b *block.Block) { b.Provenance.Trust = block.TrustTrusted }

// TestViewedCatalogsRestrictByCatalog: over HTTP a catalog listing names
// the catalog whose repository the caller's view does not hold as a
// limitation and lists the entries of the one it holds, wherever they
// were published.
func TestViewedCatalogsRestrictByCatalog(t *testing.T) {
	trust := &block.Trust{Catalogs: []block.Catalog{{Name: "seen", Ref: "reg.io/acme/postgresql:1.0.0"}, {Name: "other", Ref: "reg.io/acme/other:1.0.0"}}}
	k := block.NewKernel(block.Options{Catalogs: testCatalogs{}, Facts: func(context.Context) block.Facts { return block.Facts{Read: true, Trust: trust} }})
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"postgresql@x": {ResolvedRef: "oci://reg.io/acme/postgresql@sha256:pg"}}})
	f := &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, nil }}}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: ViewedBlocks(k, f)}))
	page := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{"source": block.SourceCatalogs}))
	blocks, _ := page["blocks"].([]any)
	lim, _ := page["limitations"].([]any)
	if len(blocks) != 1 || blocks[0].(map[string]any)["catalog"] != "seen" || blocks[0].(map[string]any)["trust"] != block.TrustTrusted ||
		len(lim) != 1 || !strings.Contains(lim[0].(string), "catalog other") || page["asOf"] == nil || page["hidden"] != nil {
		t.Fatalf("%v", page)
	}
}
