package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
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

func (f *fakeBlocks) Head(context.Context, string) (string, error) { return "", nil }

func (f *fakeBlocks) Previous(context.Context, block.Ref) (block.Ref, error) { return block.Ref{}, nil }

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
	pubErr    error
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
	if e.pubErr != nil {
		return block.Ref{}, e.pubErr
	}
	e.published = append(e.published, a)
	if strings.HasPrefix(p.Change.Name, "./") { // a checkout edit writes its folder
		return block.Ref{Repo: p.Change.Name, Version: "1.0.1"}, nil
	}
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
	for detail, key := range map[string]string{"": "setup", "schema": "schemaFields", "setup": "providers", "code": "declarations", "graph": "produces", "suite": "suite"} {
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

// TestBlockGetInstallAndSchemaFields: detail schema also answers a page of
// field details; detail install refuses what is no producer; cluster
// narrows only install, path and cursor only schema.
func TestBlockGetInstallAndSchemaFields(t *testing.T) {
	s := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	m := blockAnswer(t, blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "schema", "path": "storageGi"}))
	if f, _ := m["schemaFields"].(map[string]any); f == nil || len(f["fields"].([]any)) != 1 || f["completeness"] != "complete" {
		t.Fatalf("schema fields: %v", m)
	}
	for _, args := range []map[string]any{{"ref": pgRef, "detail": "install"}, {"ref": pgRef, "detail": "schema", "cluster": "hub"},
		{"ref": pgRef, "cursor": "1"}} {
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

// TestBlockPlanActionDelete: deleting a block, with no port that reads
// what uses it, is refused with the kind's in-use code: an unread use is
// never "not in use"; the refused plan shows only its refusal, never the
// person a publish would need (unified audit R13-33, RC80).
func TestBlockPlanActionDelete(t *testing.T) {
	res := blockCall(t, blockServer(t, true, &echoPlanner{}), "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "action": "delete"})
	sc, _ := json.Marshal(res.StructuredContent)
	if r := structuredRefusal(t, res); !res.IsError || r.Code != refusal.VersionInUse || strings.Contains(string(sc), `"needsPerson"`) {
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
	// R10-30: no name, and the placeholder a next step shows, are no person
	refusesOnBehalfOf(t, s, "", refusal.AskPerson, "<their Kubernetes username>", "ask the person")
	m = blockAnswer(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana"}))
	if m["written"] != true || m["ref"] != "oci://reg.io/acme/orders:draft-1" || !seen.Agent || seen.OnBehalfOf != "ana" || len(pl.published) != 1 {
		t.Fatalf("%v %+v", m, seen)
	}
	if r := structuredRefusal(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:other", "on_behalf_of": "ana"})); r == nil || r.Code != refusal.IntentRequired {
		t.Fatalf("unplanned digest: %+v", r)
	}
}

// refusesOnBehalfOf: a publish naming each of names as the person it acts for
// is refused at on_behalf_of.
func refusesOnBehalfOf(t *testing.T, s *mcpsdk.ClientSession, names ...string) {
	t.Helper()
	for _, ph := range names {
		if r := structuredRefusal(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": ph})); r == nil || r.Path != "on_behalf_of" {
			t.Fatalf("on_behalf_of %q accepted: %+v", ph, r)
		}
	}
}

// TestBlockPublishCheckout (cold test r12 B7): an agent's publish of a
// checkout edit answers the folder it wrote and that the person pushes it
// with pacto publish, never a draft in the registry.
func TestBlockPublishCheckout(t *testing.T) {
	pl := &echoPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "svc", Change: block.Change{Kind: block.KindService, Name: "./svc"}, IntentDigest: "sha256:svc"})
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true}, plans)
	m := blockAnswer(t, blockCall(t, catalogSession(t, server), "pacto_block_publish", map[string]any{"intent_digest": "sha256:svc", "on_behalf_of": "ana"}))
	if m["written"] != true || m["checkout"] != "./svc" || m["version"] != "1.0.1" || m["draft"] != nil || !strings.Contains(m["next"].(string), "pacto publish ./svc") {
		t.Fatalf("%v", m)
	}
}

// TestBlockPublishUnsignedAgent: a publish the engine refuses because the
// agent holds no signer answers SignerUnavailable at intent_digest with the
// plan a person publishes, never BlockSignatureUnverified (flow audit B14).
func TestBlockPublishUnsignedAgent(t *testing.T) {
	pl := &echoPlanner{pubErr: refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was published")}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:orders"})
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true}, plans)
	s := catalogSession(t, server)
	res := blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana"})
	r := structuredRefusal(t, res)
	sc, _ := json.Marshal(res.StructuredContent)
	if r == nil || r.Code != refusal.SignerUnavailable || r.Path != "intent_digest" || r.MCP != "" || !strings.Contains(r.CLI, "--plan plan.json") ||
		!strings.Contains(string(sc), `"intentDigest":"sha256:orders"`) {
		t.Fatalf("%s", sc)
	}
	res = blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digests": []any{"sha256:orders"}, "on_behalf_of": "ana"})
	if m, _ := res.StructuredContent.(map[string]any); !res.IsError || !strings.Contains(fmt.Sprint(m["steps"]), "SignerUnavailable") {
		t.Fatalf("a set refuses as one plan does: %v", res.StructuredContent)
	}
	if _, ok := unsignedAgent(errors.New("boom"), block.Plan{}); ok {
		t.Fatal("a plain error is no unsigned agent")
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
	if m := blockAnswer(t, blockCall(t, s, "pacto_block_test", map[string]any{"ref": pgRef})); m["verdict"] == nil {
		t.Fatalf("%v", m)
	}
	if m := blockAnswer(t, blockCall(t, s, "pacto_block_test", map[string]any{"ref": "oci://reg.io/acme/gone:1@sha256:x"})); m["verdict"] != block.VerdictFailed {
		t.Fatalf("%v", m)
	}
}

// TestBlockTestReadsKindSlashName (R10-31): the help's recipe, a block named
// by kind/name, tests its newest published version, as pacto_block_get reads
// it, never BlockRefNotPinned.
func TestBlockTestReadsKindSlashName(t *testing.T) {
	s := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	m := blockAnswer(t, blockCall(t, s, "pacto_block_test", map[string]any{"ref": "offering/postgresql"}))
	if ref, _ := m["ref"].(map[string]any); ref["digest"] != "sha256:pg" {
		t.Fatalf("offering/postgresql tests the pinned newest: %v", m)
	}
	if res := blockCall(t, s, "pacto_block_test", map[string]any{"ref": "offering/nothing"}); !res.IsError {
		t.Fatal("a kind/name with no published version is refused")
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

// viewedBlocksSession serves one block in the caller's view and one hidden
// block over HTTP; viewErr makes the view review fail.
func viewedBlocksSession(t *testing.T, viewErr *error) (*FleetMode, *mcpsdk.ClientSession) {
	t.Helper()
	seen := pgBlock(t)
	hidden := pgBlock(t)
	hidden.Ref.Repo = "reg.io/acme/hidden"
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{seen, hidden}}})
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"postgresql@x": {ResolvedRef: "oci://reg.io/acme/postgresql@sha256:pg"}}})
	f := &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, *viewErr }}}
	b := ViewedBlocks(k, f)
	if b.Writes || b.Caller != nil {
		t.Fatal("ViewedBlocks plans and publishes nothing")
	}
	return f, catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: b}))
}

// TestViewedBlockListStaysInTheView: a caller never makes the server read an
// index outside its view (sec-c SEC-C-071).
func TestViewedBlockListStaysInTheView(t *testing.T) {
	var viewErr error
	_, s := viewedBlocksSession(t, &viewErr)
	if res := blockCall(t, s, "pacto_block_list", map[string]any{"registry": "169.254.169.254/x"}); !res.IsError || !strings.Contains(contentText(res), "NotFound") {
		t.Fatalf("list outside the view: %s", contentText(res))
	}
}

// TestBlockNotFoundNamesServedTools (cold test r12 C26): a block read
// refused as missing names the block list this server serves as its next
// step, never a delivery read it does not serve.
func TestBlockNotFoundNamesServedTools(t *testing.T) {
	var viewErr error
	_, s := viewedBlocksSession(t, &viewErr)
	tools, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	served := map[string]bool{}
	for _, tl := range tools.Tools {
		served[tl.Name] = true
	}
	for _, call := range []struct {
		tool string
		args map[string]any
	}{{"pacto_block_get", map[string]any{"ref": "oci://reg.io/acme/hidden:1.0.0@sha256:pg"}}, {"pacto_block_list", map[string]any{"registry": "169.254.169.254/x"}}} {
		r := structuredRefusal(t, blockCall(t, s, call.tool, call.args))
		if r == nil || r.Code != refusal.NotFound {
			t.Fatalf("%s: %+v", call.tool, r)
		}
		tool := mcpTool.FindString(r.MCP)
		if tool != "pacto_block_list" || !served[tool] || strings.Contains(r.MCP, notServedHere) {
			t.Errorf("%s: next %q", call.tool, r.MCP)
		}
	}
}

// TestRefusalMarksUnservedTools (cold test r12 C26): one rule marks, in
// every refusal's next step and its text, the tools the session is not
// served.
func TestRefusalMarksUnservedTools(t *testing.T) {
	r := refusal.New(refusal.NotFound, "x", "gone")
	res := refusalResult(r, nil)
	markRefusal(res, func(n string) bool { return n == "pacto_block_list" })
	got := res.StructuredContent.(map[string]any)["refusal"].(*refusal.Refusal)
	if got.MCP != "pacto_delivery_status"+notServedHere || !strings.Contains(contentText(res), "Next: pacto_delivery_status"+notServedHere) {
		t.Fatalf("%q\n%s", got.MCP, contentText(res))
	}
	if r.MCP != "pacto_delivery_status" {
		t.Fatalf("the refusal built is changed in place: %q", r.MCP)
	}
	odd := &mcpsdk.CallToolResult{StructuredContent: map[string]any{"refusal": "not a refusal"}}
	markRefusal(odd, func(string) bool { return false }) // left as it is
	failing := func(context.Context, string, mcpsdk.Request) (mcpsdk.Result, error) { return nil, errors.New("down") }
	if _, ok := sessionTools(t.Context(), failing, &mcpsdk.CallToolRequest{}); ok {
		t.Fatal("a failed tools/list read as served")
	}
	served := refusalResult(refusal.New(refusal.NotFound, "x", "gone"), nil)
	markRefusal(served, func(string) bool { return true })
	if strings.Contains(contentText(served), notServedHere) {
		t.Fatal(contentText(served))
	}
}

// TestViewedBlocksHideOutsideTheView: over HTTP the block reads answer only
// the blocks a revision in the caller's view comes from; the rest are
// counted on a list page and read as missing, and a view that cannot be
// read fails the call.
func TestViewedBlocksHideOutsideTheView(t *testing.T) {
	var viewErr error
	f, s := viewedBlocksSession(t, &viewErr)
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
	// Over HTTP the failed review reads fixed words (sec-c p12 fixD).
	if res := blockCall(t, s, "pacto_block_list", map[string]any{}); !res.IsError || !strings.Contains(contentText(res), refusal.Sentence(refusal.CauseHidden).String()) || strings.Contains(contentText(res), "review failed") {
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

// TestViewedBlocksShowTheRegistryCatalog: a caller with a view lists, by
// default in the installation's registry, the catalog kinds it holds (as
// pacto_fleet_entities shows the offerings) and reads them; a service outside
// the view stays a count with its reason and reads as missing.
func TestViewedBlocksShowTheRegistryCatalog(t *testing.T) {
	seen, offering, service := pgBlock(t), pgBlock(t), pgBlock(t)
	offering.Ref.Repo, offering.Name = "reg.io/acme/redis", "redis"
	service.Ref.Repo, service.Kind, service.Name = "reg.io/acme/payroll", block.KindService, "payroll"
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{seen, offering, service}}})
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"postgresql@x": {ResolvedRef: "oci://reg.io/acme/postgresql@sha256:pg"}}})
	b := ViewedBlocks(k, &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }})
	b.Registry = "reg.io/acme"
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: b}))
	page := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{}))
	if blocks := page["blocks"].([]any); len(blocks) != 2 || page["hidden"] != float64(1) ||
		!strings.Contains(page["hiddenReason"].(string), "offering, golden-path") {
		t.Fatalf("list: %v", page)
	}
	if res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": "oci://reg.io/acme/redis:1.0.0@sha256:pg"}); res.IsError {
		t.Errorf("a catalog block of the registry: %s", contentText(res))
	}
	for _, ref := range []string{"oci://reg.io/acme/payroll:1.0.0@sha256:pg", "oci://reg.io/acme/gone:1.0.0@sha256:pg"} {
		if res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": ref}); !res.IsError || !strings.Contains(contentText(res), "your view") {
			t.Errorf("%s: %s", ref, contentText(res))
		}
	}
}

// TestBlockGetConsumersOverHTTPHideOutsideTheView (A39): over HTTP a
// consumer outside the caller's view, and a place, is counted in hidden,
// never named; over stdio every use is named. The consumers page by a
// cursor no other detail takes, and history answers the block's version.
func TestBlockGetConsumersOverHTTPHideOutsideTheView(t *testing.T) {
	uses := func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
		return []block.Use{{Service: "postgresql"}, {Service: "payroll"}, {Place: "ladder main"}}, nil
	}
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{pgBlock(t)}}, Uses: uses})
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"postgresql@x": {ResolvedRef: "oci://reg.io/acme/postgresql@sha256:pg"}}})
	http := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: ViewedBlocks(k, &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }})}))
	got := blockAnswer(t, blockCall(t, http, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "consumers"}))["consumers"].(map[string]any)
	if c := got["consumers"].([]any); len(c) != 1 || c[0].(map[string]any)["service"] != "postgresql" || got["hidden"] != float64(2) {
		t.Fatalf("http consumers: %v", got)
	}
	stdio := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k}}))
	first := blockAnswer(t, blockCall(t, stdio, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "consumers", "page_size": 2}))["consumers"].(map[string]any)
	if c := first["consumers"].([]any); len(c) != 2 || first["hidden"] != float64(0) || first["next"] == nil {
		t.Fatalf("stdio consumers: %v", first)
	}
	next := blockAnswer(t, blockCall(t, stdio, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "consumers", "cursor": first["next"]}))["consumers"].(map[string]any)
	if c := next["consumers"].([]any); len(c) != 1 || c[0].(map[string]any)["place"] != "ladder main" {
		t.Fatalf("stdio consumers page 2: %v", next)
	}
	for _, args := range []map[string]any{{"detail": "history", "cursor": first["next"]}, {"detail": "schema", "cursor": first["next"]}, {"detail": "consumers", "path": "x"}} {
		args["ref"] = pgRef
		if res := blockCall(t, stdio, "pacto_block_get", args); !res.IsError {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
}

// TestBlockGetConsumersViewLostAndHistory: a view read for the block and
// lost before its consumers is refused; history pages by a cursor too and
// answers the block's version.
func TestBlockGetConsumersViewLostAndHistory(t *testing.T) {
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{pgBlock(t)}}})
	stdio := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k}}))
	reads := 0
	once := &BlockMode{Kernel: k, scope: func(context.Context, *mcpsdk.CallToolRequest) (map[string]bool, error) {
		if reads++; reads > 1 {
			return nil, errors.New("review failed")
		}
		return map[string]bool{block.ParseRef(pgRef).Repo: true}, nil
	}}
	if res := blockCall(t, catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: once})), "pacto_block_get",
		map[string]any{"ref": pgRef, "detail": "consumers"}); !res.IsError || !strings.Contains(contentText(res), refusal.Sentence(refusal.CauseHidden).String()) || strings.Contains(contentText(res), "review failed") {
		t.Errorf("consumers with a view lost: %s", contentText(res))
	}
	older := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{Registry: olderBlocks{&fakeBlocks{blocks: []block.Block{pgBlock(t)}}}})}}))
	if h := blockAnswer(t, blockCall(t, older, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "history", "page_size": 1}))["history"].(map[string]any); h["next"] == nil {
		t.Fatalf("history page 1: %v", h)
	}
	h := blockAnswer(t, blockCall(t, stdio, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "history"}))["history"].(map[string]any)
	if v := h["versions"].([]any); len(v) != 1 || v[0].(map[string]any)["ref"] != strings.TrimPrefix(pgRef, "oci://") {
		t.Fatalf("history: %v", h)
	}
}

// renderOne renders one ConfigMap for every block, labelled as the kernel
// labels what it writes.
type renderOne struct{}

func (renderOne) Render(_ context.Context, b block.Block, _ map[string]any) ([]block.Object, error) {
	return []block.Object{{"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": b.Name, "namespace": "team-a",
		"labels": map[string]any{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: b.Name}}}}, nil
}

// TestBlockPlanShowsRender: pacto_block_plan answers the test render the
// kernel made of the draft (C21), so an agent reviews the objects before
// it publishes.
func TestBlockPlanShowsRender(t *testing.T) {
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}, Registry: &fakeBlocks{}, Renderer: renderOne{}})
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}}))
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"scratch": map[string]any{}}})
	render, _ := blockAnswer(t, res)["render"].([]any)
	if res.IsError || len(render) != 1 || render[0].(map[string]any)["kind"] != "ConfigMap" {
		t.Errorf("render: %s", contentText(res))
	}
}

// TestBlockGetSchemaFieldPage: detail schema answers the field page (C45):
// schemaFields, each field's path, binding and reference, narrowed by path
// and paged by a cursor tied to the same arguments; path outside detail
// schema is refused.
func TestBlockGetSchemaFieldPage(t *testing.T) {
	s := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "schema", "page_size": 1})
	m, _ := blockAnswer(t, res)["schemaFields"].(map[string]any)
	fields, _ := m["fields"].([]any)
	if res.IsError || len(fields) != 1 || m["next"] == nil || m["completeness"] != "complete" || m["asOf"] == nil {
		t.Fatalf("first page: %s", contentText(res))
	}
	f := fields[0].(map[string]any)
	if _, ok := f["reference"]; !ok || f["path"] == nil {
		t.Errorf("field: %v", f)
	}
	next, _ := blockAnswer(t, blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "schema", "page_size": 1, "cursor": m["next"]}))["schemaFields"].(map[string]any)
	if got, _ := next["fields"].([]any); len(got) != 1 || got[0].(map[string]any)["path"] == f["path"] {
		t.Errorf("second page: %v", next)
	}
	one, _ := blockAnswer(t, blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "schema", "path": "storageGi"}))["schemaFields"].(map[string]any)
	if got, _ := one["fields"].([]any); len(got) != 1 || got[0].(map[string]any)["path"] != "storageGi" {
		t.Errorf("path storageGi: %v", one)
	}
	for _, args := range []map[string]any{
		{"ref": pgRef, "detail": "code", "path": "storageGi"},
		{"ref": pgRef, "detail": "schema", "cursor": m["next"], "path": "region"},
		{"ref": pgRef, "detail": "schema", "page_size": -1},
		{"ref": "oci://reg.io/acme/gone:1@sha256:x", "detail": "schema"},
	} {
		if res := blockCall(t, s, "pacto_block_get", args); !res.IsError {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
}

// pagedInventory pages its objects by position, as the app's does.
type pagedInventory []block.TouchedObject

func (o pagedInventory) Touched(_ context.Context, q block.ListQuery) (block.TouchedPage, error) {
	start, _ := strconv.Atoi(q.Cursor)
	var page block.TouchedPage
	for i := start; i < len(o); i++ {
		if q.Relation != "" && o[i].Relation != q.Relation {
			continue
		}
		if len(page.Objects) == q.Limit {
			page.Next = strconv.Itoa(i)
			break
		}
		page.Objects = append(page.Objects, o[i])
	}
	return page, nil
}

// touchedServer is a stdio server whose kernel lists n managed objects in
// prod and one observed object in dev.
func touchedServer(t *testing.T, n int) *mcpsdk.ClientSession {
	t.Helper()
	inv := pagedInventory{{Name: "orders-cache", Relation: block.RelationObserved, Environment: "dev"}}
	for i := range n {
		inv = append(inv, block.TouchedObject{Name: "obj-" + strconv.Itoa(i), Relation: block.RelationManaged, Environment: "prod"})
	}
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{}, Inventory: inv})
	return catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k}}))
}

// TestBlockListTouchedCursor: touched lists the objects Pacto touches,
// cursor-paged with the same arguments, narrowed by relation, q and
// environment; another installation lists nothing and says why; relation,
// environment and installation without touched are refused (A38).
func TestBlockListTouchedCursor(t *testing.T) {
	s := touchedServer(t, 3)
	first := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{"touched": true, "relation": "managed", "page_size": 2}))
	objs, _ := first["objects"].([]any)
	if len(objs) != 2 || first["nextCursor"] == nil || first["pinned"] != false {
		t.Fatalf("first: %v", first)
	}
	next := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{"touched": true, "relation": "managed", "page_size": 2, "cursor": first["nextCursor"]}))
	if objs, _ := next["objects"].([]any); len(objs) != 1 || objs[0].(map[string]any)["name"] != "obj-2" || next["nextCursor"] != nil {
		t.Fatalf("next: %v", next)
	}
	if res := blockCall(t, s, "pacto_block_list", map[string]any{"touched": true, "relation": "observed", "cursor": first["nextCursor"]}); !res.IsError {
		t.Errorf("a cursor of other arguments: %s", contentText(res))
	}
	for args, want := range map[string]map[string]any{
		"orders-cache": {"touched": true, "q": "CACHE"},
		"obj-1":        {"touched": true, "q": "obj-1", "environment": "prod"},
	} {
		page := blockAnswer(t, blockCall(t, s, "pacto_block_list", want))
		if objs, _ := page["objects"].([]any); len(objs) != 1 || objs[0].(map[string]any)["name"] != args {
			t.Errorf("%v: %v", want, page)
		}
	}
}

// TestBlockListTouchedRefusals: another installation lists nothing and
// says why; relation, environment and installation without touched, a bad
// relation or page size, and touched over HTTP are refused (A38).
func TestBlockListTouchedRefusals(t *testing.T) {
	s := touchedServer(t, 1)
	if page := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{"touched": true, "installation": "eu-child"})); page["partial"] == nil || len(page["objects"].([]any)) != 0 {
		t.Errorf("installation: %v", page)
	}
	for _, args := range []map[string]any{{"relation": "managed"}, {"environment": "prod"}, {"installation": "eu"}, {"touched": true, "relation": "owned"}, {"touched": true, "page_size": -1}} {
		if res := blockCall(t, s, "pacto_block_list", args); !res.IsError {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	viewed := ViewedBlocks(block.NewKernel(block.Options{Registry: &fakeBlocks{}}), &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }})
	// the delivery tools the refusal names are served beside it (a server
	// without them drops the MCP step, TestRefusalNamesOnlyServedTools)
	h := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: viewed,
		Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: (&stubReads{}).reads}}))
	if r := structuredRefusal(t, blockCall(t, h, "pacto_block_list", map[string]any{"touched": true})); r == nil || r.Code != refusal.ExecuteNeedsStdio ||
		r.MCP != `pacto_delivery_environments {"environment":"<environment>"}` {
		t.Errorf("touched over HTTP: %+v", r)
	}
	// The managed-objects run: the refusal points at the delivery board for
	// the environment named, never at a workload service plan.
	r := structuredRefusal(t, blockCall(t, h, "pacto_block_list", map[string]any{"touched": true, "environment": "eu-prod", "relation": "managed"}))
	if r == nil || r.MCP != `pacto_delivery_environments {"environment":"eu-prod"}` || r.CLI != "pacto delivery environments --environment eu-prod" ||
		!strings.Contains(r.Message, "pacto_delivery_status") {
		t.Errorf("touched in eu-prod over HTTP: %+v", r)
	}
}

// stageSandbox records the Stage a sandbox landed on, which the BlockMode
// put in ctx.
type stageSandbox struct{ got *string }

type stageKey struct{}

func (s stageSandbox) Start(ctx context.Context, b block.Block, _ map[string]any, _ time.Time) (string, error) {
	*s.got, _ = ctx.Value(stageKey{}).(string)
	return "sandbox-" + b.Name, nil
}

// TestBlockTestDraftSandbox: pacto_block_test tests the draft of the
// caller's plan by its intent digest, and with sandbox starts a test
// instance of a published offering that costs nothing on the Stage named,
// answering its Operation; a sandbox that may cost money waits for a
// person, and a server with no Stage to start one on refuses it (A37).
func TestBlockTestDraftSandbox(t *testing.T) {
	free := pgBlock(t)
	free.Requires = []block.Requirement{{Kind: block.RequirementProducer, Name: "local", Cost: block.CostNone}}
	var landed string
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}, Registry: &fakeBlocks{blocks: []block.Block{free}},
		Sandbox: stageSandbox{&landed}})
	sandbox := func(ctx context.Context, ns, name, class string) (context.Context, error) {
		if class == "broken" {
			return ctx, errors.New("no cluster")
		}
		return context.WithValue(ctx, stageKey{}, ns+"/"+name+":"+class), nil
	}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true, Sandbox: sandbox}}))
	plan := blockAnswer(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"scratch": map[string]any{}}}))
	rep := blockAnswer(t, blockCall(t, s, "pacto_block_test", map[string]any{"intent_digest": plan["intentDigest"]}))
	if rep["verdict"] == nil || rep["ref"] == nil {
		t.Fatalf("draft: %v", rep)
	}
	rep = blockAnswer(t, blockCall(t, s, "pacto_block_test", map[string]any{"ref": pgRef, "sandbox": true, "stage": "team-a/dev", "class": "small"}))
	if sb, _ := rep["sandbox"].(map[string]any); sb["operation"] != "sandbox-postgresql" || landed != "team-a/dev:small" {
		t.Fatalf("sandbox: %v landed %q", rep, landed)
	}
	paid := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	for _, c := range []struct {
		s    *mcpsdk.ClientSession
		args map[string]any
		code refusal.Code
	}{
		{s, map[string]any{}, refusal.ArgumentInvalid},
		{s, map[string]any{"ref": pgRef, "intent_digest": "sha256:x"}, refusal.ArgumentInvalid},
		{s, map[string]any{"intent_digest": "sha256:never-planned"}, refusal.IntentRequired},
		{s, map[string]any{"ref": pgRef, "stage": "team-a/dev"}, refusal.ArgumentInvalid},
		{s, map[string]any{"ref": pgRef, "sandbox": true, "stage": "dev"}, refusal.ArgumentInvalid},
		{s, map[string]any{"ref": "oci://reg.io/acme/gone:1@sha256:x", "sandbox": true, "stage": "a/b"}, ""},
		{paid, map[string]any{"ref": pgRef, "sandbox": true, "stage": "team-a/dev"}, refusal.ExecuteNeedsStdio},
	} {
		res := blockCall(t, c.s, "pacto_block_test", c.args)
		if r := structuredRefusal(t, res); c.code != "" && (r == nil || r.Code != c.code) {
			t.Errorf("%v: %s", c.args, contentText(res))
		}
	}
	if res := blockCall(t, s, "pacto_block_test", map[string]any{"ref": pgRef, "sandbox": true, "stage": "a/b", "class": "broken"}); !res.IsError {
		t.Errorf("a Stage that cannot be reached: %s", contentText(res))
	}
	k2 := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{pgBlock(t)}}, Sandbox: stageSandbox{&landed}})
	s2 := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k2, Sandbox: sandbox}}))
	rep = blockAnswer(t, blockCall(t, s2, "pacto_block_test", map[string]any{"ref": pgRef, "sandbox": true, "stage": "team-a/dev"}))
	if sb, _ := rep["sandbox"].(map[string]any); sb == nil || sb["operation"] != nil || sb["refusals"] == nil {
		t.Errorf("a sandbox that may cost money: %v", rep)
	}
}

// downInventory cannot be read.
type downInventory struct{}

func (downInventory) Touched(context.Context, block.ListQuery) (block.TouchedPage, error) {
	return block.TouchedPage{}, errors.New("apiserver down")
}

// TestBlockReadsSayWhatTheyCouldNotRead: a schema page read in part is
// partial, an inventory that cannot be read fails the touched list, and a
// draft whose caller cannot be read is not tested.
func TestBlockReadsSayWhatTheyCouldNotRead(t *testing.T) {
	unread := pgBlock(t)
	unread.ParamsUnread = "the producer's schema was not read"
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}, Registry: &fakeBlocks{blocks: []block.Block{unread}},
		Inventory: downInventory{}})
	callerErr := errors.New("no cluster")
	var plans int
	bm := &BlockMode{Kernel: k, Writes: true, Caller: func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
		if plans++; plans > 1 {
			return ctx, callerErr
		}
		return ctx, nil
	}}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: bm}))
	if m, _ := blockAnswer(t, blockCall(t, s, "pacto_block_get", map[string]any{"ref": pgRef, "detail": "schema"}))["schemaFields"].(map[string]any); m["completeness"] != "partial" || m["partial"] == nil {
		t.Errorf("schema read in part: %v", m)
	}
	if res := blockCall(t, s, "pacto_block_list", map[string]any{"touched": true}); !res.IsError || !strings.Contains(contentText(res), "Apiserver down") {
		t.Errorf("touched: %s", contentText(res))
	}
	plan := blockAnswer(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"scratch": map[string]any{}}}))
	if res := blockCall(t, s, "pacto_block_test", map[string]any{"intent_digest": plan["intentDigest"]}); !res.IsError || !strings.Contains(contentText(res), "No cluster") {
		t.Errorf("draft with no caller: %s", contentText(res))
	}
}

// TestBlockPlanEditAndAdoptLive: edit, its reset and start adopt_live
// reach the kernel, which refuses them at their path on a kind whose row
// does not take them; the tool lists the ladder's edit paths (A36, DM-28).
func TestBlockPlanEditAndAdoptLive(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{}, pgBlock(t))
	for args, path := range map[string]map[string]any{
		"edit.environments.dev.offerings": {"kind": "service", "name": "orders", "edit": map[string]any{"environments.dev.offerings": []any{"pg"}}},
		"edit.reset":                      {"kind": "service", "name": "orders", "edit": map[string]any{"reset": []any{"replicas"}}},
		"start.adopt_live":                {"kind": "service", "name": "orders", "start": map[string]any{"adopt_live": true}},
	} {
		res := blockCall(t, s, "pacto_block_plan", path)
		if r := structuredRefusal(t, res); r == nil || r.Code != refusal.ArgumentInvalid || r.Path != args {
			t.Errorf("%s: %s", args, contentText(res))
		}
	}
	tools := listTools(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Writes: true}}))
	if d := schemaProps(tools["pacto_block_plan"])["edit"]; !strings.Contains(fmt.Sprint(d), "ladders.<ladder>.gates.<from>><to>") {
		t.Errorf("edit property: %v", d)
	}
}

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
		len(lim) != 1 || !strings.Contains(lim[0].(string), "catalog other") || page["asOf"] == nil || page["hidden"] != float64(0) {
		t.Fatalf("%v", page)
	}
}

// olderBlocks publishes 0.9.0 below every version but itself.
type olderBlocks struct{ *fakeBlocks }

func (olderBlocks) Previous(_ context.Context, r block.Ref) (block.Ref, error) {
	if r.Version == "0.9.0" {
		return block.Ref{}, nil
	}
	return block.Ref{Repo: r.Repo, Version: "0.9.0", Digest: "sha256:old"}, nil
}

// TestDraftsPlanInTheCallersView: a draft server plans every change in the
// caller's view, which the caller's planners read (ViewSnapshot), answers
// it as a draft that names its author and waits for a person, and refuses
// a pinned block or a published subject outside that view as a missing
// one; a view that cannot be read fails the call.
func TestDraftsPlanInTheCallersView(t *testing.T) {
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"orders@1": {ResolvedRef: "oci://reg.io/acme/orders:1.0.0@sha256:o"}, "pg@1": {ResolvedRef: pgRef}}})
	var viewErr error
	f := &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, viewErr }}}
	pl := &echoPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}, Registry: &fakeBlocks{blocks: []block.Block{pgBlock(t)}}})
	b := ViewedBlocks(k, f)
	var seen *fleet.FleetSnapshot
	b.Plans, b.Drafts, b.Caller = true, true, func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
		seen = ViewSnapshot(ctx)
		return ctx, nil
	}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: b}))
	for _, args := range []map[string]any{
		{"kind": "service", "name": "orders", "registry": "reg.io/acme"},
		{"kind": "service", "name": "oci://reg.io/acme/orders"},
		{"kind": "service", "name": "new", "start": map[string]any{"golden_path": pgRef}},
	} {
		if got := blockAnswer(t, blockCall(t, s, "pacto_block_plan", args)); !isDraft(got) || seen == nil {
			t.Errorf("%v: %v", args, got)
		}
	}
	for _, args := range []map[string]any{
		{"kind": "service", "name": "hidden", "registry": "reg.io/acme"},
		{"kind": "service", "name": "orders", "registry": "reg.io/acme", "block": "oci://reg.io/hidden/pg:1.0.0@sha256:h"},
	} {
		if r := structuredRefusal(t, blockCall(t, s, "pacto_block_plan", args)); r == nil || r.Code != refusal.NotFound {
			t.Errorf("%v: %+v", args, r)
		}
	}
	viewErr = errors.New("review failed")
	if res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme"}); !res.IsError {
		t.Errorf("a view that cannot be read: %s", contentText(res))
	}
	if blockdraft.Outside(block.Change{Kind: block.KindLadder, Name: "web"}, nil) != "" || blockdraft.Outside(block.Change{Kind: block.KindService}, nil) != "" {
		t.Error("an installation's document or a change pinning nothing names a block")
	}
	tools, _ := s.ListTools(t.Context(), nil)
	for _, tool := range tools.Tools {
		if tool.Name == "pacto_block_plan" && !strings.Contains(tool.Description, "waits for a person") || tool.Name == "pacto_block_publish" {
			t.Errorf("%s: %s", tool.Name, tool.Description)
		}
	}
}

// TestDraftsPlanWhatTheListShows: a golden path pacto_block_list shows
// under the installation's registry, which no revision in the caller's view
// comes from, is planned from too; a block outside the view is still a
// missing one, and in a partial view the refusal says the view is partial
// and why, naming the hidden cluster.
func TestDraftsPlanWhatTheListShows(t *testing.T) {
	const joined = "cluster pr-482 joined through the registry and has no live channel yet, so its services are hidden from signed-in readers"
	q := fleet.NewQuery(&fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{
		{Code: fleet.LimitationClusterHidden, Source: "pr-482", Message: joined}, {Code: "OTHER", Message: "not a cluster"}}})
	f := &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, nil }}}
	gp := pgBlock(t)
	gp.Ref, gp.Kind, gp.Name = block.Ref{Repo: "reg.io/acme/agent-service", Version: "2.0.1", Digest: "sha256:gp"}, block.KindGoldenPath, "agent-service"
	svc := pgBlock(t)
	svc.Ref, svc.Kind, svc.Name = block.Ref{Repo: "reg.io/acme/secret", Version: "1.0.0", Digest: "sha256:s"}, block.KindService, "secret"
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}, Registry: &fakeBlocks{blocks: []block.Block{gp, svc}}})
	b := ViewedBlocks(k, f)
	b.Plans, b.Drafts, b.Registry = true, true, "reg.io/acme"
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "http", Blocks: b}))
	gpRef := "oci://reg.io/acme/agent-service:2.0.1@sha256:gp"
	if res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": gpRef}); res.IsError {
		t.Fatalf("get: %s", contentText(res))
	}
	if got := blockAnswer(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "new", "start": map[string]any{"golden_path": gpRef}})); !isDraft(got) {
		t.Errorf("plan from the listed golden path: %v", got)
	}
	for _, pinned := range []string{"oci://reg.io/acme/secret:1.0.0@sha256:s", "oci://reg.io/hidden/pg:1.0.0@sha256:h"} {
		r := structuredRefusal(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "new", "start": map[string]any{"golden_path": pinned}}))
		if r == nil || r.Code != refusal.NotFound || !strings.Contains(r.Message, "your view is partial") || !strings.Contains(r.Message, joined) || strings.Contains(r.Message, "not a cluster") {
			t.Errorf("%s: %+v", pinned, r)
		}
	}
}

// isDraft is whether a plan answer is a draft of its change, by the local
// caller, that waits for a person and names how they accept it.
func isDraft(got map[string]any) bool {
	d, _ := got["draft"].(map[string]any)
	accept, _ := d["accept"].(string)
	return d["actorClass"] == ActorAgent && d["waitsFor"] == "person" && d["author"] == "local" && got["change"] != nil &&
		strings.Contains(accept, "pacto block publish --plan")
}

// TestDraftsOffWithoutAView: a draft server whose blocks carry no view
// plans with no view snapshot, and a server that answers no drafts says
// nothing of them.
func TestDraftsOffWithoutAView(t *testing.T) {
	b := &BlockMode{Kernel: block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}}), Plans: true, Drafts: true}
	got := blockAnswer(t, blockCall(t, catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: b})), "pacto_block_plan", map[string]any{"kind": "service", "name": "x"}))
	if got["draft"] == nil {
		t.Errorf("%v", got)
	}
	if draftsNote(&BlockMode{}) != "" {
		t.Error("a server that answers no drafts names them")
	}
}

// TestBlockKindsListedWithPurposes: pacto_block_plan's kind names every
// kind the kernel plans with its purpose (friday-hold planned no policy
// since "such as service, offering or golden-path" hid it), and a first
// page of pacto_block_list says the same; a later page and a server that
// plans nothing say none.
func TestBlockKindsListedWithPurposes(t *testing.T) {
	pl := &echoPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl, block.KindPolicy: pl}, Registry: &fakeBlocks{}})
	tools := listTools(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}}))
	kind := fmt.Sprint(schemaProps(tools["pacto_block_plan"])["kind"])
	if !strings.Contains(kind, "policy (a delivery gate") || !strings.Contains(kind, "service (a service's contract") || strings.Contains(kind, "ladder (") {
		t.Errorf("plan kind: %s", kind)
	}
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Plans: true}}))
	kinds, _ := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{}))["plannableKinds"].([]any)
	if len(kinds) != 2 || kinds[1].(map[string]any)["kind"] != "policy" || kinds[1].(map[string]any)["purpose"] == "" {
		t.Errorf("plannableKinds: %v", kinds)
	}
	if got := plannableKinds(&BlockMode{Kernel: k, Writes: true}, blockListArgs{pageArgs: pageArgs{Cursor: "c"}}); got != nil {
		t.Errorf("later page: %v", got)
	}
	if got := plannableKinds(&BlockMode{Kernel: k, Writes: true}, blockListArgs{Kind: "offering"}); got != nil {
		t.Errorf("a filtered listing repeats the kinds: %v", got) // said once, on an unfiltered first page (unified audit U53)
	}
	if got := plannableKinds(&BlockMode{Kernel: k}, blockListArgs{}); got != nil {
		t.Errorf("read-only server: %v", got)
	}
}

// TestBlockKindsInInstructionsAndAgentContext: the instructions of a server
// that writes or drafts blocks, and the agent context of one that serves
// pacto_block_plan, name every kind it plans with its purpose, from the
// kind registry, so an agent that greps them finds a recurring hold in a
// timezone (a window policy) and a Crossplane provider (a producer); a
// server that plans only services, and an agent context without
// pacto_block_plan, list none.
func TestBlockKindsInInstructionsAndAgentContext(t *testing.T) {
	pl := &echoPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl, block.KindPolicy: pl, block.KindProducer: pl}})
	for name, b := range map[string]*BlockMode{"writes": {Kernel: k, Writes: true}, "drafts": {Kernel: k, Plans: true, Drafts: true}} {
		got := instructionsFor(Authoring{}, Modes{Blocks: b})
		for _, want := range []string{"The kinds it plans: service (", "policy (a delivery gate", "a recurring hold by day and hour in a timezone", "producer (", "a Crossplane provider"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s instructions lack %q:\n%s", name, want, got)
			}
		}
	}
	if got := instructionsFor(Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Plans: true}}); strings.Contains(got, "The kinds it plans") {
		t.Errorf("a server that plans only services lists kinds:\n%s", got)
	}
	ctx := AgentContext(func(string) bool { return true })
	for _, s := range block.Kinds() {
		if line := "- " + string(s.Kind) + ": " + s.Purpose + ".\n"; strings.Contains(ctx, line) != (s.Pending == "") {
			t.Errorf("agent context and %s (pending %q)", s.Kind, s.Pending)
		}
	}
	if strings.Contains(AgentContext(func(n string) bool { return n != "pacto_block_plan" }), "## Block kinds") {
		t.Error("an agent context without pacto_block_plan lists block kinds")
	}
}

// TestBlockPublishSet: intent_digests publishes the plans in dependency
// order as drafts under one change set, which the audit line names; the
// first failure stops the rest and resume_from retries from it; exactly one
// of intent_digest and intent_digests, the person acted for, plans of the
// caller and plans that need no person are required before anything is
// written.
func TestBlockPublishSet(t *testing.T) {
	pl := &echoPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl, block.KindLadder: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", Change: block.Change{Kind: block.KindService, Name: "orders"}, IntentDigest: "sha256:orders"})
	plans.put("local", block.Plan{Kind: block.KindLadder, Name: "web", Change: block.Change{Kind: block.KindLadder, Name: "web"}, IntentDigest: "sha256:web"})
	plans.put("local", block.Plan{Kind: block.KindService, Name: "held", IntentDigest: "sha256:held", NeedsPerson: []refusal.Code{refusal.DestructiveNeedsPerson}})
	failOn := ""
	caller := func(ctx context.Context, c block.Change, _ block.Approval) (context.Context, error) {
		if c.Name == failOn {
			return nil, errors.New("no cluster")
		}
		return ctx, nil
	}
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, Caller: caller}, plans)
	buf := &strings.Builder{}
	ctx := jsonLogger(buf)
	s := loggedSession(t, ctx, server)
	publish := func(args map[string]any) *mcpsdk.CallToolResult { return blockCall(t, s, "pacto_block_publish", args) }
	publishSetInOrder(t, publish, pl, buf)
	failOn = "web"
	res := publish(map[string]any{"intent_digests": []any{"sha256:orders", "sha256:web"}, "on_behalf_of": "ana"})
	m, _ := res.StructuredContent.(map[string]any)
	steps, _ := m["steps"].([]any)
	if r := structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.CallFailed || !strings.HasPrefix(m["wouldCreate"].(map[string]any)["changeSet"].(string), "cs-") || m["written"] != false || steps[0].(map[string]any)["status"] != "failed" || steps[1].(map[string]any)["status"] != "skipped" || len(pl.published) != 2 {
		t.Fatalf("%v", m)
	}
	m = blockAnswer(t, publish(map[string]any{"intent_digests": []any{"sha256:orders", "sha256:web"}, "resume_from": 1, "on_behalf_of": "ana"}))
	if steps, _ = m["steps"].([]any); steps[1].(map[string]any)["status"] != "drafted" || len(pl.published) != 3 {
		t.Fatalf("%v", m)
	}
	if m = blockAnswer(t, publish(map[string]any{"intent_digests": []any{"sha256:orders", "sha256:held"}, "on_behalf_of": "ana"})); m["written"] != false || len(pl.published) != 3 {
		t.Fatalf("%v", m)
	}
	publishSetRefuses(t, publish, pl)
}

// publishSetInOrder: orders and the ladder it needs publish ladder first as
// agent drafts under change set canvas-1, which the one audit line names.
func publishSetInOrder(t *testing.T, publish func(map[string]any) *mcpsdk.CallToolResult, pl *echoPlanner, buf *strings.Builder) {
	t.Helper()
	m := blockAnswer(t, publish(map[string]any{"intent_digests": []any{"sha256:orders", "sha256:web"}, "change_set": "canvas-1", "on_behalf_of": "ana"}))
	steps, _ := m["steps"].([]any)
	if m["changeSet"] != "canvas-1" || len(steps) != 2 || steps[0].(map[string]any)["name"] != "web" || steps[1].(map[string]any)["status"] != "drafted" ||
		len(pl.published) != 2 || pl.published[0].ChangeSet != "canvas-1" || !pl.published[1].Agent {
		t.Fatalf("%v %+v", m, pl.published)
	}
	if lines := auditLines(t, buf); len(lines) != 1 || lines[0]["changeSet"] != "canvas-1" {
		t.Fatalf("audit %v", lines)
	}
}

// publishSetRefuses: neither or both of intent_digest and intent_digests,
// no person acted for, a plan the caller lacks and a resume_from with no
// change set are refused at their path and write nothing.
func publishSetRefuses(t *testing.T, publish func(map[string]any) *mcpsdk.CallToolResult, pl *echoPlanner) {
	t.Helper()
	for _, c := range []struct {
		args map[string]any
		path string
	}{
		{map[string]any{"on_behalf_of": "ana"}, "intent_digest"},
		{map[string]any{"intent_digest": "sha256:web", "intent_digests": []any{"sha256:web"}, "on_behalf_of": "ana"}, "intent_digest"},
		{map[string]any{"intent_digests": []any{"sha256:web"}}, "on_behalf_of"},
		{map[string]any{"intent_digests": []any{"sha256:web"}, "on_behalf_of": ""}, "on_behalf_of"},
		{map[string]any{"intent_digests": []any{"sha256:web"}, "on_behalf_of": "<ask the person>"}, "on_behalf_of"},
		{map[string]any{"intent_digests": []any{"sha256:web", "sha256:none"}, "on_behalf_of": "ana"}, "intent_digests[1]"},
		{map[string]any{"intent_digests": []any{"sha256:web"}, "resume_from": 1, "on_behalf_of": "ana"}, "resumeFrom"},
	} {
		if r := structuredRefusal(t, publish(c.args)); r == nil || r.Path != c.path {
			t.Errorf("%v: %+v", c.args, r)
		}
	}
	if len(pl.published) != 3 {
		t.Fatalf("a refused call published: %+v", pl.published)
	}
}

// headBlocks is fakeBlocks whose Head is the digest of the last block of
// a repository, "" for none.
type headBlocks struct{ fakeBlocks }

func (h *headBlocks) Head(_ context.Context, repo string) (string, error) {
	for i := len(h.blocks) - 1; i >= 0; i-- {
		if h.blocks[i].Ref.Repo == repo {
			return h.blocks[i].Ref.Digest, nil
		}
	}
	return "", nil
}

// declPlanner plans every change with decl as its declarations.
type declPlanner struct{ decl string }

func (d declPlanner) Plan(context.Context, block.Change) (block.Plan, error) {
	return block.Plan{Declarations: []byte(d.decl), IntentDigest: "sha256:intent"}, nil
}

func (declPlanner) Publish(_ context.Context, p block.Plan, _ block.Approval) (block.Ref, error) {
	return block.Ref{Repo: "reg.io/acme/" + p.Name, Digest: "sha256:out"}, nil
}

// lgtmIface is the stack interface: otlp to the services ingest.allow
// admits, ui to its own.
const lgtmIface = "pactoVersion: \"2.6\"\nservice: {name: lgtm, version: 1.0.0}\n" +
	"interface: {apiVersion: catalog.acme.io/v1, kind: LGTM, xrd: xrd.yaml, category: observability, family: lgtm, outputs: {}, conditions: [Ready], creates: [], " +
	"serves: [{name: otlp, protocol: grpc, port: 4317, route: ingest.route, allow: ingest.allow}, {name: ui, protocol: http, port: 3000, route: ui.route}]}\n"

// stackParts are the ten parts of obs-platform's stack.
var stackParts = []string{"backups", "grafana-db", "ingest-cert", "ingest-dns", "ingest-route", "telemetry", "ui-cert", "ui-dns", "ui-login", "ui-route"}

// stackDecl is obs-platform: the lgtm head with values (its needs), its
// parts and the extra configurations given.
func stackDecl(values, extra string) string {
	out := "pactoVersion: \"2.6\"\nservice: {name: obs-platform, version: 1.0.0, domain: platform}\nconfigurations:\n" +
		"  - {name: lgtm, required: true, ref: 'oci://reg.io/acme/lgtm:1.0.0@sha256:lgtm', values: " + values + "}\n"
	for _, p := range stackParts {
		v := "{}"
		if p == "grafana-db" {
			v = "{backupBucket: backups}"
		}
		ref := "part:1.0.0@sha256:part"
		if p == "ingest-route" || p == "ui-route" {
			ref = strings.TrimPrefix(p, "ingest-") + ":1.0.0@sha256:" + p
		}
		out += "  - {name: " + p + ", required: true, ref: 'oci://reg.io/acme/" + ref + "', values: " + v + "}\n"
	}
	return out + extra
}

// stackValues are the lgtm head's values naming every part.
const stackValues = "{database: grafana-db, storage: telemetry, ui: {route: ui-route, tls: ui-cert, hostname: ui-dns, login: ui-login}, " +
	"ingest: {route: ingest-route, tls: ingest-cert, hostname: ingest-dns, allow: ['payments/checkout@dev']}}"

// stackBlocks are the lgtm offering (implementing the lgtm interface), the
// interface, a part offering, a bucket offering, a collector offering
// whose backend uses otlp, and obs-platform at its head.
func stackBlocks(t *testing.T) *headBlocks {
	t.Helper()
	dep := func(offering string) map[string]any { return map[string]any{schemax.DependencyKeyword: offering} }
	lgtm := schemax.Doc{"title": "LGTM stack", "required": []any{"database", "storage"}, "properties": map[string]any{
		"database": dep("postgresql"), "storage": dep("bucket"),
		"ui":     map[string]any{"properties": map[string]any{"route": dep("http-route"), "tls": dep("certificate"), "hostname": dep("dns-record"), "login": dep("oidc-auth")}},
		"ingest": map[string]any{"properties": map[string]any{"route": dep("grpc-route"), "tls": dep("certificate"), "hostname": dep("dns-record"), "allow": map[string]any{"type": "array"}}},
	}}
	files := func(s string) map[string][]byte { return map[string][]byte{"pacto.yaml": []byte(s)} }
	backend := schemax.Doc{"properties": map[string]any{schemax.BackendProperty: map[string]any{"type": "object"}}}
	return &headBlocks{fakeBlocks{blocks: []block.Block{
		{Ref: block.Ref{Repo: "reg.io/acme/lgtm-iface", Version: "1.0.0", Digest: "sha256:li"}, Kind: block.KindInterface, Name: "lgtm", Files: files(lgtmIface)},
		{Ref: block.Ref{Repo: "reg.io/acme/lgtm", Version: "1.0.0", Digest: "sha256:lgtm"}, Kind: block.KindOffering, Name: "lgtm", Params: lgtm,
			Files: files("pactoVersion: \"2.6\"\nservice: {name: lgtm, version: 1.0.0, implements: {ref: 'oci://reg.io/acme/lgtm-iface:1.0.0@sha256:li'}}\n")},
		{Ref: block.Ref{Repo: "reg.io/acme/part", Version: "1.0.0", Digest: "sha256:part"}, Kind: block.KindOffering, Name: "part",
			Params: schemax.Doc{"properties": map[string]any{"backupBucket": dep("bucket")}}},
		{Ref: block.Ref{Repo: "reg.io/acme/route", Version: "1.0.0", Digest: "sha256:ingest-route"}, Kind: block.KindOffering, Name: "grpc-route", Params: backend},
		{Ref: block.Ref{Repo: "reg.io/acme/ui-route", Version: "1.0.0", Digest: "sha256:ui-route"}, Kind: block.KindOffering, Name: "http-route", Params: backend},
		{Ref: block.Ref{Repo: "reg.io/acme/bucket", Version: "1.0.0", Digest: "sha256:bucket"}, Kind: block.KindOffering, Name: "bucket"},
		{Ref: block.Ref{Repo: "reg.io/acme/collector", Version: "1.1.0", Digest: "sha256:col"}, Kind: block.KindOffering, Name: "otel-collector",
			Params: schemax.Doc{"properties": map[string]any{"backend": map[string]any{"type": "string", schemax.ServiceKeyword: "otlp"}}}},
		{Ref: block.Ref{Repo: "reg.io/acme/obs-platform", Version: "1.0.0", Digest: "sha256:obs"}, Kind: block.KindService, Name: "obs-platform", Files: files(stackDecl(stackValues, ""))},
	}}}
}

// stackServer is a server that plans every service change with decl over
// stackBlocks.
func stackServer(t *testing.T, decl string) *mcpsdk.ClientSession {
	t.Helper()
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: declPlanner{decl}}, Registry: stackBlocks(t)})
	return catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Plans: true, Registry: "reg.io/acme"}}))
}

// answerKey is res's answer at key, re-encoded as JSON with want's key
// order when it means the same as want.
func answerKey(t *testing.T, res *mcpsdk.CallToolResult, key, want string) string {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	got := blockAnswer(t, res)[key]
	if reflect.DeepEqual(got, w) {
		return want
	}
	data, _ := json.Marshal(got)
	return string(data)
}

// TestBlockGetListsNeedsAndServes: the summary of offering lgtm answers
// spec 7.2's needs and serves.
func TestBlockGetListsNeedsAndServes(t *testing.T) {
	res := blockCall(t, stackServer(t, ""), "pacto_block_get", map[string]any{"ref": "oci://reg.io/acme/lgtm:1.0.0@sha256:lgtm"})
	needs := `[{"path":"database","offering":"postgresql","required":true},{"path":"ingest.hostname","offering":"dns-record"},` +
		`{"path":"ingest.route","offering":"grpc-route"},{"path":"ingest.tls","offering":"certificate"},{"path":"storage","offering":"bucket","required":true},` +
		`{"path":"ui.hostname","offering":"dns-record"},{"path":"ui.login","offering":"oidc-auth"},{"path":"ui.route","offering":"http-route"},{"path":"ui.tls","offering":"certificate"}]`
	serves := `[{"name":"otlp","protocol":"grpc","port":4317,"route":"ingest.route","allow":"ingest.allow"},{"name":"ui","protocol":"http","port":3000,"route":"ui.route"}]`
	if got := answerKey(t, res, "needs", needs); got != needs {
		t.Errorf("needs: %s", got)
	}
	if got := answerKey(t, res, "serves", serves); got != serves {
		t.Errorf("serves: %s", got)
	}
}

// TestBlockPlanGroupsParts: the plan of obs-platform names its ten parts
// under lgtm.
func TestBlockPlanGroupsParts(t *testing.T) {
	res := blockCall(t, stackServer(t, stackDecl(stackValues, "")), "pacto_block_plan", map[string]any{"kind": "service", "name": "obs-platform"})
	want, _ := json.Marshal(map[string]any{"lgtm": stackParts})
	if got := answerKey(t, res, "parts", string(want)); got != string(want) {
		t.Fatalf("%s: %s", got, contentText(res))
	}
}

// TestBlockPlanEmptySlotNext: a stack with no storage answers the slot and
// the call that fills it.
func TestBlockPlanEmptySlotNext(t *testing.T) {
	values := strings.Replace(stackValues, "storage: telemetry, ", "", 1)
	res := blockCall(t, stackServer(t, strings.Replace(stackDecl(values, ""), "  - {name: telemetry, required: true, ref: 'oci://reg.io/acme/part:1.0.0@sha256:part', values: {}}\n", "", 1)),
		"pacto_block_plan", map[string]any{"kind": "service", "name": "obs-platform"})
	want := `[{"configuration":"lgtm","path":"storage","needs":"bucket","next":{"set":"lgtm.storage=bucket","add_configuration_refs":"bucket=oci://reg.io/acme/bucket:1.0.0@sha256:bucket"}}]`
	if got := answerKey(t, res, "slots", want); got != want {
		t.Fatalf("%s: %s", got, contentText(res))
	}
}

// TestUseNotAllowedCarriesNext: a collector obs-platform does not admit is
// refused with the draft that admits it.
func TestUseNotAllowedCarriesNext(t *testing.T) {
	checkout := "pactoVersion: \"2.6\"\nservice: {name: checkout, version: 1.0.0, domain: payments}\nenvironments: [{name: prod}]\nconfigurations:\n" +
		"  - {name: telemetry, ref: 'oci://reg.io/acme/collector:1.1.0@sha256:col', values: {backend: obs-platform}}\n"
	res := blockCall(t, stackServer(t, checkout), "pacto_block_plan", map[string]any{"kind": "service", "name": "checkout"})
	r := structuredRefusal(t, res)
	if r == nil || r.Code != refusal.UseNotAllowed || r.Next == nil || r.Next.Draft != "service/obs-platform" || r.Next.Set != "lgtm.ingest.allow+=payments/checkout" || r.Next.Entry != "payments/checkout" {
		t.Fatalf("%+v: %s", r, contentText(res))
	}
	if data, _ := json.Marshal(res.StructuredContent); !strings.Contains(string(data), `"service":"obs-platform","set":"lgtm.ingest.allow+=payments/checkout"}`) {
		t.Fatalf("the answer carries no next: %s", data)
	}
}

// TestBlockGetTakesKindName (cold test r2 M15): pacto_block_get reads a
// block by <kind>/<name> in a registry's organization index, as pacto
// block get does, so no pacto_block_list round trip pins it first.
func TestBlockGetTakesKindName(t *testing.T) {
	s := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": "offering/postgresql", "registry": "reg.io/acme"})
	if res.IsError || blockAnswer(t, res)["ref"] != strings.TrimPrefix(pgRef, "oci://") {
		t.Fatalf("offering/postgresql: %s", contentText(res))
	}
	if res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": "offering/mysql", "registry": "reg.io/acme"}); !res.IsError || !strings.Contains(contentText(res), "NotFound") {
		t.Errorf("an unknown name: %s", contentText(res))
	}
}

// TestBlockGetInputSchemaReadsTheInstallation (cold test r2 C4): on a
// server that reads the installation's detection, an offering's
// input_schema lists the issuers it allows as an enum.
func TestBlockGetInputSchemaReadsTheInstallation(t *testing.T) {
	var doc schemax.Doc
	_ = json.Unmarshal([]byte(`{"type":"object","properties":{"issuer":{"type":"string","x-pacto-allowed":"issuers"}}}`), &doc)
	cert := block.Block{Ref: block.Ref{Repo: "reg.io/acme/certificate", Version: "1.0.0", Digest: "sha256:c"}, Kind: block.KindOffering, Name: "certificate", Params: doc}
	k := block.NewKernel(block.Options{Registry: &fakeBlocks{blocks: []block.Block{cert}}})
	m := Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{InstallationConfig: func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		return &fleet.InstallationDeclared{Allowed: &validation.AllowedLists{Issuers: []string{"internal-ca"}}}, fleet.SourceState{Status: fleet.SourceAvailable}
	}}}, Blocks: &BlockMode{Kernel: k}}
	res := blockCall(t, catalogSession(t, mustNew("test", Authoring{}, m)), "pacto_block_get", map[string]any{"ref": "oci://reg.io/acme/certificate:1.0.0@sha256:c", "detail": "input_schema"})
	if !strings.Contains(contentText(res), `"enum":["internal-ca"]`) {
		t.Errorf("input_schema: %s", contentText(res))
	}
	m.Fleet.Opts.InstallationConfig = func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		return nil, fleet.SourceState{Status: fleet.SourceUnavailable}
	}
	if res := blockCall(t, catalogSession(t, mustNew("test", Authoring{}, m)), "pacto_block_get", map[string]any{"ref": "oci://reg.io/acme/certificate:1.0.0@sha256:c", "detail": "input_schema"}); strings.Contains(contentText(res), "enum") {
		t.Errorf("an unread detection: %s", contentText(res))
	}
}

// TestRefusalNamesOnlyServedTools (cold test 8 B2, flow audit B16): a
// refusal whose catalog MCP step names a tool this server does not serve
// (NotPublished's pacto_publish_plan, served by the publish server) keeps the
// step and says where that tool is served, so the agent is never sent to a
// tool missing from its tools/list without being told; one the handler set to
// a served tool keeps it as it is.
func TestRefusalNamesOnlyServedTools(t *testing.T) {
	for err, want := range map[error]string{
		refusal.New(refusal.NotPublished, "name", "none").WithMCP("pacto_publish_plan, then publish"): "pacto_publish_plan is not served here",
		refusal.New(refusal.NotPublished, "name", "none"):                                             "", // its catalog step, pacto_block_plan, is served
		refusal.New(refusal.NotPublished, "name", "none").WithMCP(`pacto_block_list {"q":"x"}`):       "",
	} {
		s := blockServer(t, true, &echoPlanner{err: err})
		res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "payments-webhooks", "registry": "reg.io/acme"})
		r := structuredRefusal(t, res)
		if r == nil || (want == "") == strings.Contains(r.Message, "is not served here") || (want != "" && !strings.Contains(r.Message, want)) {
			t.Errorf("%v: %+v", err, r)
		}
	}
}

// TestRefusalNamesServedAlternative (agent-infra refusals on kind): a remote
// server serves no pacto_check, so a parameter refusal whose catalog step is
// pacto_check names a served step instead: the caller's own pacto_block_plan
// call with the field set (unified audit V20).
func TestRefusalNamesServedAlternative(t *testing.T) {
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{err: refusal.New(refusal.ParameterOutOfRange, "size", "99")}}, Registry: &fakeBlocks{}})
	s := catalogSession(t, mustNew("test", Authoring{Remote: true}, Modes{Transport: "http", Blocks: &BlockMode{Kernel: k, Writes: true}}))
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "payments-webhooks", "registry": "reg.io/acme"})
	if r := structuredRefusal(t, res); r == nil || !strings.HasPrefix(r.MCP, `pacto_block_plan {"edit":{"size":"<value>"},"kind":"service"`) {
		t.Errorf("want the corrected pacto_block_plan step, got %+v", *r)
	}
}

// TestCatalogToolsAreServed: every tool a catalog entry's MCP step names is
// in the tools/list of a Pacto server.
func TestCatalogToolsAreServed(t *testing.T) {
	all := map[string]bool{}
	servers := failingWorld(t)
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}}, Registry: &fakeBlocks{}})
	servers["blocks"] = mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}})
	servers["export"] = mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return nil, errDown },
		Opts: FleetOptions{Export: func(context.Context, ExportArgs) (any, error) { return nil, errDown }}}})
	for _, s := range servers {
		for n := range listTools(t, s) {
			all[n] = true
		}
	}
	for _, e := range refusal.Catalog() {
		if tool := mcpTool.FindString(e.MCP); tool != "" && !all[tool] {
			t.Errorf("%s: %s is served by no server", e.Code, tool)
		}
	}
}

// TestBlockPlanCallerNext: a pacto_block_plan refusal names the argument,
// not the CLI flag, and its next step is the caller's own call plus the
// argument it lacks (flow audit B16).
func TestBlockPlanCallerNext(t *testing.T) {
	r := callerNext(refusal.New(refusal.OwnerRequired, "--owner", "no owner"), map[string]any{"kind": "service", "name": "orders"})
	if r.Path != "owner" || r.MCP != `pacto_block_plan {"kind":"service","name":"orders","owner":"<owner>"}` {
		t.Fatalf("%s %s", r.Path, r.MCP)
	}
	r = callerNext(refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "x"), map[string]any{"kind": "service"})
	if r.Path != "--sign-key" || strings.HasPrefix(r.MCP, "pacto_block_plan {\"kind\":\"service\"}") {
		t.Fatalf("%+v", r)
	}
	if r = callerNext(refusal.New(refusal.OwnerRequired, "edit", "x"), map[string]any{"kind": "service"}); r.Path != "edit" || r.MCP != `pacto_block_plan {"kind":"service"}` {
		t.Fatalf("%+v", r)
	}
	boom := errors.New("boom")
	if err := planRefusal(boom, nil); err != boom { //nolint:errorlint // the same error back
		t.Fatal(err)
	}
	res := blockCall(t, blockServer(t, true, &echoPlanner{}), "pacto_block_plan", map[string]any{"kind": "nope"})
	if r := structuredRefusal(t, res); r == nil || !res.IsError {
		t.Fatalf("%s", contentText(res))
	}
}

// TestBlockListRefRoundTrips: a ref pacto_block_list answers is taken as
// it is: pacto_block_get reads it, and a plan that names it in an edit
// plans it as oci:// (cold test r11 C25).
func TestBlockListRefRoundTrips(t *testing.T) {
	pl := &echoPlanner{}
	s := blockServer(t, true, pl, pgBlock(t))
	m := blockAnswer(t, blockCall(t, s, "pacto_block_list", map[string]any{"registry": "reg.io/acme"}))
	blocks, _ := m["blocks"].([]any)
	if len(blocks) == 0 {
		t.Fatalf("%v", m)
	}
	ref, _ := blocks[0].(map[string]any)["ref"].(string)
	if res := blockCall(t, s, "pacto_block_get", map[string]any{"ref": ref}); res.IsError {
		t.Fatal(contentText(res))
	}
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders",
		"edit": map[string]any{"add_configuration_refs": []any{map[string]any{"name": "db", "ref": ref}}}})
	if res.IsError || !strings.Contains(contentText(res), `"ref":"oci://`+ref+`"`) {
		t.Fatal(contentText(res))
	}
}

// TestBlockPlanEditFieldAtTopLevel: an edit field passed beside edit is
// refused naming where it belongs, never only "unexpected additional
// properties"; another unknown argument keeps the schema's words (cold test
// r11 C25).
func TestBlockPlanEditFieldAtTopLevel(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{})
	r := structuredRefusal(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "x", "attach": []any{}}))
	if r == nil || r.Path != "attach" || !strings.Contains(r.Message, `it belongs inside edit, as {"edit": {"attach": ...}}`) {
		t.Fatalf("%+v", r)
	}
	r = structuredRefusal(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "x", "nonsense": 1}))
	if r == nil || !strings.Contains(r.Message, "unexpected additional properties") {
		t.Fatalf("%+v", r)
	}
	r = structuredRefusal(t, blockCall(t, s, "pacto_block_get", map[string]any{"ref": "x", "attach": 1}))
	if r == nil || strings.Contains(r.Message, "belongs inside") {
		t.Fatalf("a tool with no edit: %+v", r)
	}
}

// TestCallerNextKeepsAnotherBlocksCall: a plan refusal whose next step is
// about another block (its subject), such as the gateway a route goes
// through, keeps that call; one about the block planned is the caller's
// own call (cold test r11 C28).
func TestCallerNextKeepsAnotherBlocksCall(t *testing.T) {
	gw := refusal.New(refusal.PublicRouteWithoutTLS, "x", "m").WithSubject("edge").WithMCP(`pacto_block_plan {"name":"edge"}`)
	if got := callerNext(gw, map[string]any{"kind": "service", "name": "orders"}); got.MCP != `pacto_block_plan {"name":"edge"}` {
		t.Fatal(got.MCP)
	}
	if got := callerNext(gw, map[string]any{"kind": "service", "name": "edge"}); got.MCP != `pacto_block_plan {"kind":"service","name":"edge"}` {
		t.Fatal(got.MCP)
	}
}

// TestHelpPutsAttachInsideEdit (cold test r12 M15): every tool description,
// prompt rule and block rule shows attach as edit.attach, where
// pacto_block_plan takes it, never at the top level.
func TestHelpPutsAttachInsideEdit(t *testing.T) {
	top := regexp.MustCompile(`(^|[^.])attach \[`)
	texts := []string{several, block.RuleBackup, block.RuleAttach, block.RuleRouteTLS, block.RuleSharedTLS}
	for _, tl := range listTools(t, mustNew("test", Authoring{}, composedModes(t, true))) {
		texts = append(texts, tl.Description)
	}
	for _, s := range texts {
		if m := top.FindString(s); m != "" {
			t.Errorf("attach at the top level: …%s…", s[max(0, strings.Index(s, m)-60):min(len(s), strings.Index(s, m)+40)])
		}
	}
}

// TestValidateEditedKeepsARefusalCode (cold test r13 B2): a finding
// validate answers as a refusal (a route through a missing gateway) keeps
// its code and next step, as the plan answers it; any other is
// ContractInvalid.
func TestValidateEditedKeepsARefusalCode(t *testing.T) {
	raw := []byte("pactoVersion: \"2.6\"\nservice: {name: pay, version: 1.0.0}\n")
	c, _ := contract.Parse(bytes.NewReader(raw))
	report := func(code string) Validator {
		return func(context.Context, string) (validation.Report, error) {
			var r validation.ValidationResult
			r.AddError("configurations.web.values.gateway", code, "the route names gateway nowhere. Next: pacto block plan golden-path/nowhere")
			return validation.Report{ValidationResult: r}, nil
		}
	}
	err := osFileOps().validateEdited(t.Context(), report("ParameterOutOfRange"), t.TempDir(), fstest.MapFS{"pacto.yaml": {Data: raw}}, raw, c, true)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterOutOfRange || r.CLI != "pacto block plan golden-path/nowhere" || strings.Contains(r.Message, "Next:") {
		t.Fatalf("%+v", err)
	}
	err = osFileOps().validateEdited(t.Context(), report("SCHEMA_VIOLATION"), t.TempDir(), fstest.MapFS{"pacto.yaml": {Data: raw}}, raw, c, true)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ContractInvalid {
		t.Fatalf("%+v", err)
	}
}

// checkoutDraftPlanner answers every publish as a checkout draft.
type checkoutDraftPlanner struct{ *echoPlanner }

func (checkoutDraftPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{Repo: "/cache/pacto/checkout-drafts/pay-1", Version: "checkout-draft"}, nil
}

// TestBlockPublishCheckoutDraft (cold test r13 B2): an agent's publish of
// a checkout edit answers the draft written outside the checkout and the
// person's next step, never a written checkout.
func TestBlockPublishCheckoutDraft(t *testing.T) {
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: checkoutDraftPlanner{&echoPlanner{}}}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	ch := block.Change{Kind: block.KindService, Name: "./pay", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}
	p, err := k.PlanChange(t.Context(), ch)
	if err != nil {
		t.Fatal(err)
	}
	plans.put("local", p)
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true}, plans)
	res := blockCall(t, catalogSession(t, server), "pacto_block_publish", map[string]any{"intent_digest": p.IntentDigest, "on_behalf_of": "ana"})
	m, _ := res.StructuredContent.(map[string]any)
	if res.IsError || m["draft"] != true || m["checkout"] != "./pay" || m["draftDir"] != "/cache/pacto/checkout-drafts/pay-1" || !strings.Contains(fmt.Sprint(m["next"]), "plan.json") {
		t.Fatalf("%v %s", m, contentText(res))
	}
}

// TestCorrectedCallNamesEveryField: a field refusal's next step is the
// caller's own call with every field of that code marked, never the
// refused call again or a tool that does not fix it (unified audit U20).
func TestCorrectedCallNamesEveryField(t *testing.T) {
	args := map[string]any{"kind": "offering", "name": "postgresql", "edit": map[string]any{"adapter": "oci://a@sha256:1"}}
	first := refusal.New(refusal.ParameterRequired, "adapterValues.region", "adapterValues.region is required")
	r := callerNext(first, args, *first, *refusal.New(refusal.ParameterRequired, "adapterValues.subnetGroup", "x"), *refusal.New(refusal.ArgumentInvalid, "name", "y"))
	if r.MCP != `pacto_block_plan {"edit":{"adapter":"oci://a@sha256:1","adapterValues.region":"<adapterValues.region>","adapterValues.subnetGroup":"<adapterValues.subnetGroup>"},"kind":"offering","name":"postgresql"}` ||
		!strings.HasSuffix(r.Message, "; also adapterValues.subnetGroup.") || args["edit"].(map[string]any)["adapterValues.region"] != nil {
		t.Fatalf("%s | %s", r.MCP, r.Message)
	}
	bad := refusal.New(refusal.ArgumentInvalid, "start", "start takes one of ...")
	if r = callerNext(bad, map[string]any{"kind": "service", "start": map[string]any{"scratch": "bogus"}}); r.MCP != `pacto_block_plan {"kind":"service","start":"<a valid start>"}` {
		t.Fatalf("%s", r.MCP)
	}
	nested := refusal.New(refusal.ArgumentInvalid, "edit.core.properties.x", "z")
	if r = callerNext(nested, map[string]any{"kind": "interface", "edit": map[string]any{"core.properties.x": 1}}); r.MCP != `pacto_block_plan {"edit":{"core.properties.x":"<a valid edit.core.properties.x>"},"kind":"interface"}` {
		t.Fatalf("%s", r.MCP)
	}
	for _, b := range checkMCPNext(toolRegistry(t), r.MCP) {
		t.Error(b)
	}
	// a field under no argument goes into a new edit; one under an absent argument opens it; a whole-tool path marks nothing
	r = callerNext(refusal.New(refusal.ParameterRequired, "region", "x"), map[string]any{"kind": "offering"}, *refusal.New(refusal.ParameterRequired, "values.size", "y"),
		*refusal.New(refusal.ParameterRequired, "pacto_block_plan", "z"))
	if r.MCP != `pacto_block_plan {"edit":{"region":"<region>"},"kind":"offering","values":{"size":"<values.size>"}}` || !strings.HasSuffix(r.Message, "; also values.size.") {
		t.Fatalf("%s | %s", r.MCP, r.Message)
	}
}

// TestFieldOwnersRuleOnEveryAgentSurface (unified audit R9-26, RC80): the
// one field-owner rule is in pacto_block_plan's tools/list description, the
// offering task's caveat pacto_capabilities lists and the catalog's
// ExtensionOwnerMismatch next step, word for word.
func TestFieldOwnersRuleOnEveryAgentSurface(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	if p := tools["pacto_block_plan"]; p == nil || !strings.Contains(p.Description, block.RuleFieldOwners) {
		t.Fatal("pacto_block_plan does not state the field-owner rule")
	}
	i := slices.IndexFunc(block.Tasks(), func(tk block.Task) bool { return strings.Contains(tk.CLI, "adapterValues.") })
	if i < 0 || !strings.Contains(block.Tasks()[i].CaveatFor(true), "platform-") || !strings.Contains(block.Tasks()[i].CaveatFor(false), "platform-owned") {
		t.Fatal("the offering values task does not say who owns its fields")
	}
	if e, _ := refusal.Lookup(refusal.ExtensionOwnerMismatch); !strings.Contains(e.MCP, block.RuleFieldOwners) {
		t.Fatalf("%+v", e)
	}
}

// gatedEchoPlanner plans as echoPlanner, every plan one only a person
// publishes.
type gatedEchoPlanner struct{ echoPlanner }

func (g *gatedEchoPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, err := g.echoPlanner.Plan(ctx, c)
	p.NeedsPerson = []refusal.Code{refusal.DestructiveNeedsPerson}
	return p, err
}

// TestBlockPublishFreshPlanHeld: a stored plan that named no person, whose
// fresh plan at publish needs one, is held as the CLI holds it: nothing is
// written and the answer is the decision to prepare (R9-14).
func TestBlockPublishFreshPlanHeld(t *testing.T) {
	pl := &gatedEchoPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", Change: block.Change{Kind: block.KindService, Name: "orders"}, IntentDigest: "sha256:orders"})
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true}, plans)
	m := blockAnswer(t, blockCall(t, catalogSession(t, server), "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana"}))
	if m["written"] != false || !strings.Contains(fmt.Sprint(m["prepareDecision"]), "DestructiveNeedsPerson") || len(pl.published) != 0 {
		t.Fatalf("%v", m)
	}
}

// TestBlockListCLIArgumentName (R17-29, RC18): a call that carries the CLI's --limit as limit is refused naming the
// tool's own argument, page_size, and its next step is the same call with it, never a bare refusal; a tool that takes
// no page_size keeps the schema's words.
func TestBlockListCLIArgumentName(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{})
	r := structuredRefusal(t, blockCall(t, s, "pacto_block_list", map[string]any{"limit": 5}))
	if r == nil || r.Path != "limit" || r.Message != "The argument limit is the CLI's --limit; pacto_block_list names it page_size." || r.MCP != `pacto_block_list {"page_size":5}` {
		t.Fatalf("%+v", r)
	}
	r = structuredRefusal(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "x", "limit": 5}))
	if r == nil || strings.Contains(r.Message, "page_size") {
		t.Fatalf("a tool with no page_size: %+v", r)
	}
}
