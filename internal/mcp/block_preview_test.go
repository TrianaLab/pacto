package mcp

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// previewPlanner plans every change as itself and keeps what it published;
// held needs a person.
type previewPlanner struct {
	published []block.Plan
	pubErr    error
}

func (p *previewPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	pl := block.Plan{IntentDigest: "sha256:" + c.Name + c.Preview}
	if c.Name == "orders" {
		pl.Declarations = []byte(routeContract)
	}
	if c.Name == "held" && c.Preview != "" {
		pl.NeedsPerson = []refusal.Code{refusal.DestructiveNeedsPerson}
	}
	return pl, nil
}

func (p *previewPlanner) Publish(_ context.Context, pl block.Plan, _ block.Approval) (block.Ref, error) {
	if p.pubErr != nil {
		return block.Ref{}, p.pubErr
	}
	p.published = append(p.published, pl)
	return block.Ref{Repo: "reg.io/acme/" + pl.Name, Version: "0.3.1-preview." + pl.Change.Preview, Digest: "sha256:9"}, nil
}

// routeContract is a service whose route serves orders.example.com.
const routeContract = "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: web, ref: oci://r/http-route:1.0.0, values: {host: orders.example.com, visibility: public}, required: true}\n"

// TestAppURL: the first route of a plan's contract gives the address; a
// contract with none, or none that parses, gives none, and a certificate's
// host is no route (unified audit U19).
func TestAppURL(t *testing.T) {
	cert := "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: tls, ref: oci://r/certificate:1.0.0, values: {host: postgresql, issuer: internal-ca}}\n" + routeContract[strings.Index(routeContract, "  - {name: web"):]
	for decl, want := range map[string]string{routeContract: "http://orders.example.com/", cert: "http://orders.example.com/", "pactoVersion: \"2.6\"\nservice: {name: a, version: 1.0.0}\n": "", "": "", "{: [": ""} {
		if got := appURL(block.Plan{Declarations: []byte(decl)}, ""); got != want {
			t.Errorf("%q: %q", decl, got)
		}
	}
	// audit r3 W07 (RC17): the preview's own address, the one the dashboard's Open app opens
	if got := appURL(block.Plan{Declarations: []byte(routeContract)}, "preview-ab12"); got != "http://preview-ab12.orders.example.com/" {
		t.Errorf("preview address %q", got)
	}
}

// previewView is a view holding vcluster 2.0.0.
func previewView(t *testing.T) func(context.Context, *mcpsdk.CallToolRequest) (*fleet.Query, error) {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "vcluster", Version: "2.0.0", Offering: "vcluster"},
		Capabilities: []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: c}, Domain: "acme", RequestedRef: "oci://reg.io/acme/vcluster:2.0.0", Digest: "sha256:ab"}}}))
	if err != nil {
		t.Fatal(err)
	}
	return func(context.Context, *mcpsdk.CallToolRequest) (*fleet.Query, error) { return fleet.NewQuery(snap), nil }
}

// TestBlockPublishPreview: preview runs the reviewed edits as drafts in an
// environment of their own, on the view's vcluster or the oci:// offering
// named; discard_preview ends it; a server with no view, an offering the
// view lacks, a block it cannot run, a preview that needs a person and a
// caller that cannot plan write nothing.
func TestBlockPublishPreview(t *testing.T) {
	pl := &previewPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl, block.KindLadder: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	edit := func(name string) block.Change {
		return block.Change{Kind: block.KindService, Name: name, Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}
	}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", Change: edit("orders"), IntentDigest: "sha256:orders"})
	plans.put("local", block.Plan{Kind: block.KindService, Name: "held", Change: edit("held"), IntentDigest: "sha256:held"})
	plans.put("local", block.Plan{Kind: block.KindLadder, Name: "web", Change: block.Change{Kind: block.KindLadder, Name: "web"}, IntentDigest: "sha256:web"})
	var failCaller bool
	mode := &BlockMode{Kernel: k, Writes: true, view: previewView(t), Caller: func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
		if failCaller {
			return nil, errors.New("no cluster")
		}
		return ctx, nil
	}}
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, mode, plans)
	s := loggedSession(t, jsonLogger(&strings.Builder{}), server)
	publish := func(args map[string]any) *mcpsdk.CallToolResult { return blockCall(t, s, "pacto_block_publish", args) }

	previewPublishesDrafts(t, publish, pl)
	m := blockAnswer(t, publish(map[string]any{"discard_preview": []any{"oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9"}, "change_set": "canvas-2", "on_behalf_of": "ana"}))
	if m["changeSet"] != "canvas-2" || len(pl.published) != 3 || pl.published[2].Change.Edit.Set["remove_environments"] == nil {
		t.Fatalf("%v %+v", m, pl.published)
	}
	if m = blockAnswer(t, publish(map[string]any{"discard_preview": []any{"oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9"}, "on_behalf_of": "ana"})); !strings.HasPrefix(m["changeSet"].(string), "cs-") {
		t.Fatalf("%v", m)
	}
	m = blockAnswer(t, publish(map[string]any{"extend_preview": []any{"oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9"}, "extend_minutes": 120, "on_behalf_of": "ana"}))
	if m["expires"] == nil || len(pl.published) != 5 || !block.PreviewExtends(pl.published[4].Change) {
		t.Fatalf("extend: %v %+v", m, pl.published)
	}
	previewRefuses(t, publish, pl, mode, &failCaller)
}

// previewPublishesDrafts: a preview on the view's vcluster publishes the
// reviewed edit as a draft with the preview's environment added, under the
// change set named; one on an oci:// offering publishes too.
func previewPublishesDrafts(t *testing.T, publish func(map[string]any) *mcpsdk.CallToolResult, pl *previewPlanner) {
	t.Helper()
	m := blockAnswer(t, publish(map[string]any{"intent_digest": "sha256:orders", "change_set": "canvas-1", "on_behalf_of": "ana",
		"preview": map[string]any{"values": map[string]any{"target": "in-cluster"}, "ttl_minutes": 60}}))
	pv, _ := m["preview"].(map[string]any)
	got := pl.published[0].Change
	entry, _ := got.Edit.Set["add_environments"].([]any)
	if pv["changeSet"] != "canvas-1" || pv["environment"] != "preview-"+got.Preview || len(entry) != 1 ||
		entry[0].(map[string]any)["offering"].(map[string]any)["ref"] != "oci://reg.io/acme/vcluster@sha256:ab" || m["draft"] != true ||
		m["environment"] != pv["environment"] {
		t.Fatalf("%v %+v", m, got)
	}
	previewDraftRunsNothing(t, m, pv)
	m = blockAnswer(t, publish(map[string]any{"intent_digests": []any{"sha256:orders"}, "on_behalf_of": "ana",
		"preview": map[string]any{"offering": "oci://reg.io/acme/eks@sha256:cd", "compatibility": "^1.0.0"}}))
	if pv, _ = m["preview"].(map[string]any); pv == nil || len(pl.published) != 2 {
		t.Fatalf("%v", m)
	}
}

// previewDraftRunsNothing: a drafted preview names the environment its
// acceptCommand starts and runs nothing until then.
func previewDraftRunsNothing(t *testing.T, m, pv map[string]any) {
	t.Helper()
	// a drafted preview runs nothing yet: no end, no address, and the person
	// starts it with acceptCommand (cold test r15 M19, C20)
	if _, ok := pv["expires"]; ok || m["url"] != nil || pv["ttlMinutes"] != float64(60) ||
		!strings.HasPrefix(m["acceptCommand"].(string), "save plans[i] of this answer as plan-<i+1>.json, then run pacto block preview --plan plan-1.json") ||
		!strings.Contains(m["next"].(string), "lives 60 minutes from then") {
		t.Fatalf("drafted: %v", m)
	}
	// the environment the draft names is the one its acceptCommand starts: the id comes from the plans and the
	// change set the command passes (cold test r16 C21)
	if pv["id"] != block.PreviewID([]block.Plan{{IntentDigest: "sha256:orders"}}, "canvas-1") || !strings.HasSuffix(m["acceptCommand"].(string), " --change-set canvas-1") {
		t.Fatalf("the drafted environment is not the accepted one: %v", m)
	}
}

// previewRefuses: an offering the view lacks, a block it cannot run, a
// preview that needs a person, a ref that names no preview, no person acted
// for, a caller that cannot plan, an unreadable view and no view write
// nothing.
func previewRefuses(t *testing.T, publish func(map[string]any) *mcpsdk.CallToolResult, pl *previewPlanner, mode *BlockMode, failCaller *bool) {
	t.Helper()
	n := len(pl.published)
	for _, args := range []map[string]any{
		{"intent_digests": []any{"sha256:orders"}, "on_behalf_of": "ana", "preview": map[string]any{"offering": "eks"}},
		{"intent_digests": []any{"sha256:web"}, "on_behalf_of": "ana", "preview": map[string]any{}},
		{"intent_digests": []any{"sha256:held"}, "on_behalf_of": "ana", "preview": map[string]any{}},
		{"discard_preview": []any{"oci://reg.io/acme/orders:0.3.1@sha256:9"}, "on_behalf_of": "ana"},
		{"extend_preview": []any{"oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9"}, "extend_minutes": 5, "on_behalf_of": "ana"},
	} {
		if r := structuredRefusal(t, publish(args)); r == nil {
			t.Errorf("%v: no refusal", args)
		}
	}
	if r := structuredRefusal(t, publish(map[string]any{"discard_preview": []any{"oci://x:1.0.0-preview.ab@sha256:9"}, "on_behalf_of": ""})); r == nil || r.Path != "on_behalf_of" {
		t.Errorf("no on_behalf_of: %+v", r)
	}
	*failCaller = true
	for _, args := range []map[string]any{
		{"intent_digests": []any{"sha256:orders"}, "on_behalf_of": "ana", "preview": map[string]any{}},
		{"discard_preview": []any{"oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9"}, "on_behalf_of": "ana"},
	} {
		if res := publish(args); !res.IsError {
			t.Errorf("%v: %s", args, contentText(res))
		}
	}
	*failCaller = false
	mode.view = func(context.Context, *mcpsdk.CallToolRequest) (*fleet.Query, error) {
		return nil, errors.New("view down")
	}
	if res := publish(map[string]any{"intent_digests": []any{"sha256:orders"}, "on_behalf_of": "ana", "preview": map[string]any{}}); !res.IsError {
		t.Errorf("an unreadable view: %s", contentText(res))
	}
	mode.view = nil
	if r := structuredRefusal(t, publish(map[string]any{"intent_digests": []any{"sha256:orders"}, "on_behalf_of": "ana", "preview": map[string]any{}})); r == nil || r.Path != "preview.offering" ||
		!strings.Contains(r.Message, "the default preview offering vcluster") || !strings.Contains(r.Message, "oci://<registry>/vcluster@sha256:<digest>") {
		t.Errorf("no view names the default offering and the ref to pass (flow audit C17): %+v", r)
	}
	if len(pl.published) != n {
		t.Fatalf("a refused call published: %+v", pl.published[n:])
	}
}

// TestBlockPreviewUnsignedAgent: a preview, an extend and a discard on a
// server that holds no signer an agent may use refuse SignerUnavailable as
// a plain publish does (isError), name the reviewed intent digest, carry
// the plans to save and the person's exact pacto block preview command,
// and write nothing (cold test r11 B6).
func TestBlockPreviewUnsignedAgent(t *testing.T) {
	pl := &previewPlanner{pubErr: refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was published")}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	ch := block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", Change: ch, IntentDigest: "sha256:reviewed"})
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, view: previewView(t)}, plans)
	s := catalogSession(t, server)
	res := blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:reviewed", "on_behalf_of": "ana", "change_set": "cs-1",
		"preview": map[string]any{"values": map[string]any{"class": "it's"}, "ttl_minutes": 60}})
	r := structuredRefusal(t, res)
	want := `save plans[i] of this answer as plan-<i+1>.json, then run pacto block preview --plan plan-1.json --registry reg.io/acme --values '{"class":"it'\''s"}' --ttl 60m --change-set cs-1`
	if !res.IsError || r == nil || r.Code != refusal.SignerUnavailable || r.CLI != want || r.MCP != "" ||
		!strings.Contains(r.Message, "sha256:reviewed") || !strings.Contains(r.Message, "digests of their own") {
		t.Fatalf("%+v", r)
	}
	// A refusal reports no draft-looking value (cold test r14 C22): what
	// the preview would have created sits under wouldCreate.
	m, _ := res.StructuredContent.(map[string]any)
	if w, _ := m["wouldCreate"].(map[string]any); m["written"] != false || m["plans"] == nil || w["preview"] == nil || w["environment"] == nil {
		t.Fatalf("%v", res.StructuredContent)
	}
	for _, k := range []string{"draft", "environment", "preview", "url", "expires", "changeSet"} {
		if _, ok := m[k]; ok {
			t.Errorf("a refused preview reports %s at the top: %v", k, m)
		}
	}
	unsignedAgentSetAndPreviews(t, s)
	unsignedAgentFailures(t, s, pl)
}

// unsignedAgentSetAndPreviews: a set, a discard and an extend an agent
// cannot sign each answer the person's own command.
func unsignedAgentSetAndPreviews(t *testing.T, s *mcpsdk.ClientSession) {
	t.Helper()
	res := blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digests": []any{"sha256:reviewed"}, "on_behalf_of": "ana", "change_set": "cs-2"})
	var r *refusal.Refusal
	if r = structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.SignerUnavailable ||
		!strings.HasSuffix(r.CLI, "run pacto block publish --plan plan-1.json --change-set cs-2") {
		t.Fatalf("set: %+v", r)
	}
	for args, cli := range map[string]string{
		"discard_preview": "pacto block preview --discard oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9 --change-set cs-3",
		"extend_preview":  "pacto block preview --extend oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9 --ttl 120m --change-set cs-3",
	} {
		res = blockCall(t, s, "pacto_block_publish", map[string]any{args: []any{"oci://reg.io/acme/orders:0.3.1-preview.ab@sha256:9"}, "extend_minutes": 120,
			"on_behalf_of": "ana", "change_set": "cs-3"})
		if r = structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.SignerUnavailable || r.CLI != cli || r.Path != args || r.MCP != "" {
			t.Fatalf("%s: %+v", args, r)
		}
	}
}

// unsignedAgentFailures: a failure that is no signer's is said as itself,
// and nothing is published.
func unsignedAgentFailures(t *testing.T, s *mcpsdk.ClientSession, pl *previewPlanner) {
	t.Helper()
	pl.pubErr = errors.New("registry down")
	var r *refusal.Refusal
	res := blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digests": []any{"sha256:reviewed"}, "on_behalf_of": "ana"})
	if r = structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.CallFailed || !strings.Contains(r.Message, "registry down") {
		t.Fatalf("a plain failure: %s", contentText(res))
	}
	pl.pubErr = refusal.New(refusal.NotFound, "block", "gone")
	if r = structuredRefusal(t, blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digests": []any{"sha256:reviewed"}, "on_behalf_of": "ana"})); r == nil || r.Code != refusal.NotFound {
		t.Fatalf("a refused step: %+v", r)
	}
	if len(pl.published) != 0 {
		t.Fatalf("%+v", pl.published)
	}
}

// TestPreviewCommand: the person's command names an oci:// offering with
// its compatibility, and leaves out what the agent left unset.
func TestPreviewCommand(t *testing.T) {
	a := blockPreviewArgs{Offering: "oci://r/eks@sha256:1", Compatibility: "^1.0.0"}
	if got := a.command("--plan p.json", "", "cs"); got != "pacto block preview --plan p.json --offering oci://r/eks@sha256:1 --compatibility '^1.0.0' --change-set cs" {
		t.Fatal(got)
	}
}

// TestBlockPreviewOfferingFromRegistry: a server with no fleet view finds
// the preview's offering by name in the fleet the plan's registry
// publishes, as pacto block preview does; a caller it cannot build or an
// offering it cannot find writes nothing (cold test r11 C26).
func TestBlockPreviewOfferingFromRegistry(t *testing.T) {
	pl := &previewPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	ch := block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", Change: ch, IntentDigest: "sha256:orders"})
	var asked string
	var failCaller bool
	mode := &BlockMode{Kernel: k, Writes: true, PreviewOffering: func(_ context.Context, registry, name string) (contract.EnvironmentOffering, error) {
		asked = registry + " " + name
		if name == "missing" {
			return contract.EnvironmentOffering{}, refusal.New(refusal.NotFound, "offering", "none")
		}
		return contract.EnvironmentOffering{Ref: "oci://reg.io/acme/vcluster@sha256:ab", Compatibility: "^1.0.0"}, nil
	}, Caller: func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
		if failCaller {
			return nil, errors.New("no cluster")
		}
		return ctx, nil
	}}
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, mode, plans)
	s := catalogSession(t, server)
	call := func(preview map[string]any) *mcpsdk.CallToolResult {
		return blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana", "preview": preview})
	}
	m := blockAnswer(t, call(map[string]any{"values": map[string]any{"class": "vcluster-small"}}))
	entry, _ := pl.published[0].Change.Edit.Set["add_environments"].([]any)
	if asked != "reg.io/acme " || m["preview"] == nil || len(entry) != 1 || entry[0].(map[string]any)["offering"].(map[string]any)["ref"] != "oci://reg.io/acme/vcluster@sha256:ab" {
		t.Fatalf("%s %v %+v", asked, m, entry)
	}
	if r := structuredRefusal(t, call(map[string]any{"offering": "missing"})); r == nil || r.Code != refusal.NotFound {
		t.Fatalf("%+v", r)
	}
	failCaller = true
	if res := call(map[string]any{}); !res.IsError {
		t.Fatal(contentText(res))
	}
	if len(pl.published) != 1 {
		t.Fatalf("%+v", pl.published)
	}
}

// TestBlockPreviewRefusesACheckout (cold test r13 B3): a preview of a
// checkout's plan is refused with the reason before anything is read or
// written, and the reviewed plan stays as it was.
func TestBlockPreviewRefusesACheckout(t *testing.T) {
	pl := &previewPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	ch := block.Change{Kind: block.KindService, Name: "./payments-webhooks", Registry: "reg.io/acme", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "payments-webhooks", Change: ch, IntentDigest: "sha256:reviewed"})
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, view: previewView(t)}, plans)
	res := blockCall(t, catalogSession(t, server), "pacto_block_publish", map[string]any{"intent_digest": "sha256:reviewed", "on_behalf_of": "ana", "preview": map[string]any{}})
	if r := structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.Message, "is a checkout") {
		t.Fatalf("%+v %s", r, contentText(res))
	}
	if p, ok := plans.get("local", "sha256:reviewed"); !ok || p.Change.Edit.Set["add_environments"] != nil {
		t.Fatalf("the reviewed plan moved: %+v", p)
	}
}

// TestBlockPreviewKeepsPendingDrafts: on a server that keeps pending drafts
// an agent's preview keeps each reviewed plan as a pending preview draft,
// so pacto block drafts lists it and --withdraw removes it, and its
// acceptCommand starts it with pacto block preview --pending (cold test r16
// C22), the one start command every surface names (r17 M14); a store that cannot keep one says so and carries the plans.
func TestBlockPreviewKeepsPendingDrafts(t *testing.T) {
	fail := false
	st := draftStore(t, func(r *http.Request) bool { return fail && r.Method != http.MethodGet && r.Method != http.MethodHead })
	pl := &previewPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:orders",
		Change: block.Change{Kind: block.KindService, Name: "orders", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}})
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, view: previewView(t), Pending: st}, plans)
	s := catalogSession(t, server)
	args := map[string]any{"intent_digest": "sha256:orders", "change_set": "canvas-1", "on_behalf_of": "ana", "preview": map[string]any{}}
	m := blockAnswer(t, blockCall(t, s, "pacto_block_publish", args))
	ds, err := st.List(t.Context())
	if err != nil || len(ds) != 1 || ds[0].Preview != m["environment"] || m["plans"] != nil ||
		m["acceptCommand"] != "pacto block preview --pending "+ds[0].ID+" --registry "+st.Registry+" --change-set canvas-1" {
		t.Fatalf("%v %+v %v", m, ds, err)
	}
	// one start command per draft (cold test r17 M14): the draft's start is
	// the acceptCommand, the same command the stored draft names
	if kept := m["pending"].([]any)[0].(map[string]any); kept["start"] != m["acceptCommand"] || blockdraft.AcceptCommand(st.Registry, ds[0]) != m["acceptCommand"] {
		t.Fatalf("%v", kept)
	}
	fail = true
	plans.put("local", block.Plan{Kind: block.KindService, Name: "billing", IntentDigest: "sha256:billing",
		Change: block.Change{Kind: block.KindService, Name: "billing", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}})
	args["intent_digest"] = "sha256:billing"
	m = blockAnswer(t, blockCall(t, s, "pacto_block_publish", args))
	if m["pendingUnstored"] == nil || m["plans"] == nil || !strings.HasPrefix(m["acceptCommand"].(string), "save plans[i]") {
		t.Fatalf("%v", m)
	}
}

// TestAcceptAnswerNextReadsAsSentences (cold test r17 M4): the next step of
// a draft-writing answer joins its rule as a sentence of its own, never
// pasted mid-sentence after a semicolon.
func TestAcceptAnswerNextReadsAsSentences(t *testing.T) {
	ans := map[string]any{}
	(&BlockMode{}).acceptAnswer(t.Context(), nil, ans, []block.Plan{{Kind: block.KindService, Name: "orders"}}, func(files string) string { return "pacto block publish " + files })
	next, _ := ans["next"].(string)
	if regexp.MustCompile(`; [A-Z]`).MatchString(next) || !strings.Contains(next, "signed as them. "+block.RuleDeliver) {
		t.Fatalf("%q", next)
	}
}

// TestBlockPreviewUnsignedKeepsNoDraft: a preview refused because the
// server holds no signer an agent may use stores no pending draft, so its
// "nothing was written" is true (unified audit R12-13).
func TestBlockPreviewUnsignedKeepsNoDraft(t *testing.T) {
	st := draftStore(t, func(*http.Request) bool { return false })
	pl := &previewPlanner{pubErr: refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was published")}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:orders",
		Change: block.Change{Kind: block.KindService, Name: "orders", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}})
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, view: previewView(t), Pending: st}, plans)
	s := catalogSession(t, server)
	res := blockCall(t, s, "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana", "preview": map[string]any{}})
	if r := structuredRefusal(t, res); r == nil || r.Code != refusal.SignerUnavailable || !strings.Contains(r.Message, "nothing was written") {
		t.Fatalf("%+v", r)
	}
	if ds, err := st.List(t.Context()); err != nil || len(ds) != 0 {
		t.Fatalf("a refused preview kept a draft: %+v %v", ds, err)
	}
}
