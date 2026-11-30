package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// exitRefusal is the refusal of a CLI JSON exit document.
func exitRefusal(t *testing.T, out string) refusal.Refusal {
	t.Helper()
	var doc struct {
		Exit struct {
			Refusal *refusal.Refusal `json:"refusal"`
		} `json:"exit"`
	}
	if err := json.NewDecoder(strings.NewReader(out)).Decode(&doc); err != nil || doc.Exit.Refusal == nil {
		t.Fatalf("no refusal in the exit document (%v):\n%s", err, out)
	}
	return *doc.Exit.Refusal
}

// toolRefusal is the refusal of an MCP tool result's structured content.
func toolRefusal(t *testing.T, res *mcpsdk.CallToolResult) refusal.Refusal {
	t.Helper()
	raw, _ := json.Marshal(res.StructuredContent)
	var sc struct {
		Refusal *refusal.Refusal `json:"refusal"`
	}
	if err := json.Unmarshal(raw, &sc); err != nil || !res.IsError || sc.Refusal == nil {
		t.Fatalf("no structured refusal (%v): %s", err, raw)
	}
	return *sc.Refusal
}

// freshDigest is the fresh plan's intent digest a PlanStale message names:
// each surface plans for its own signer, so the digest is each one's own.
var freshDigest = regexp.MustCompile(`it is now sha256:[0-9a-f]+`)

// TestRefusalParityAcrossSurfaces: a refusal says the same thing on the CLI,
// over MCP and over the dashboard API. Path names each surface's own input
// (a flag, a tool argument, a request field) and the next step each one's
// own command (the CLI's with the fresh digest); every other field is equal.
func TestRefusalParityAcrossSurfaces(t *testing.T) {
	t.Run("PlanStale", parityPlanStale)
	t.Run("VersionBumpRequired", parityVersionBump)
	t.Run("uncatalogued record code", parityUncatalogued)
}

// beyondSurface is r without what names a surface's own input and command.
func beyondSurface(r refusal.Refusal) refusal.Refusal {
	r.Path, r.CLI = "", ""
	r.Message = freshDigest.ReplaceAllString(r.Message, "it is now <fresh>")
	return r
}

func parityPlanStale(t *testing.T) {
	e := newDeclareE2E(t)
	out, err := e.run(t, "declare", "invoices", "--registry", e.host+"/acme", "--accept", "ledger", "--intent", "sha256:stale", "--yes",
		"--output-format", "json", "--fulcio-url", e.ss.Fulcio, "--timestamp-url", e.ss.TSA, "--rekor-url", "", "--trusted-root", e.root)
	if err == nil {
		t.Fatalf("a stale intent was accepted:\n%s", out)
	}
	cli := exitRefusal(t, out)
	_, res := callTool(t, stdioDeclareServer(t), "pacto_declare", e.args(map[string]any{"dry_run": false, "intent_digest": "sha256:stale", "on_behalf_of": "ana"}))
	tool := toolRefusal(t, res)
	h := newDeclareHost(t, false, true)
	h.freshLogin(t, personToken())
	h.plan(t, dashboard.DeclareInput{})
	ans := h.accept(t, wl, dashboard.DeclareAcceptInput{IntentDigest: "sha256:stale", Mode: "sign"})
	if ans.Refusal == nil {
		t.Fatalf("POST declare accepted a stale intent: %+v", ans)
	}
	dash := ans.Refusal.Refusal
	if beyondSurface(tool) != beyondSurface(cli) || beyondSurface(dash) != beyondSurface(cli) {
		t.Errorf("CLI %+v, MCP %+v, HTTP %+v", cli, tool, dash)
	}
	if paths := [3]string{cli.Path, tool.Path, dash.Path}; cli.Code != refusal.PlanStale || paths != [3]string{"--intent", "intent_digest", "intentDigest"} ||
		!strings.Contains(cli.CLI, "--intent sha256:") {
		t.Errorf("paths or next steps: CLI %+v, MCP %+v, HTTP %+v", cli, tool, dash)
	}
}

func parityVersionBump(t *testing.T) {
	p := publish.Plan{Service: "payments", Version: "2.4.3", Baseline: "2.4.2", RequiredBump: "major", Classification: "BREAKING",
		Checks: []publish.Check{publish.Failed("version", "service.version", refusal.VersionBumpRequired, "BREAKING since 2.4.2: needs a major bump")}}
	var got app.PublishOptions
	out, _ := runPublish(t, publishDeps(&publish.Result{Plan: p}, nil, &got), "json", "--plan")
	cli := exitRefusal(t, out)
	server := pactomcp.NewPublishServer("v", func(context.Context, pactomcp.PublishArgs, bool) (*publish.Result, error) {
		return &publish.Result{Plan: p}, nil
	}, pactomcp.Authoring{})
	_, res := callTool(t, server, "pacto_publish_plan", map[string]any{})
	tool := toolRefusal(t, res)
	// The row a dashboard lists for the signed record publish keeps.
	pr, _ := publish.VersionRefusal(p, time.Now())
	row := dashboard.PublishRefusal{Service: pr.Service, Version: pr.Version, Check: "version", Reason: pr.Message,
		Baseline: pr.Baseline, RequiredBump: pr.RequiredBump, At: pr.At}.Next(pr.Refusal())
	if tool != cli {
		t.Errorf("MCP %+v, CLI %+v", tool, cli)
	}
	// A row keeps its released keys: it has no path or message; its
	// reason is the message and the closest version is in its next step.
	if row.Code != cli.Code || row.CLI != cli.CLI || row.MCP != cli.MCP || cli.Closest != "3.0.0" || !strings.Contains(row.CLI, cli.Closest) {
		t.Errorf("row %+v, CLI %+v", row, cli)
	}
}

func parityUncatalogued(t *testing.T) {
	// The fixture's stream already holds MaxApplyRefusals records and the
	// reader keeps the first of them in listing order, so a 21st there may be
	// cut: the record goes to billing's own stream, as
	// TestPublishRefusalsReadsEveryDomainOfAService reads it.
	id, _, streams, push := applyRefusalsFixture(t)
	billing := delivery.ServiceRef{Domain: "billing", Name: "payments"}
	push(billing, "prod", "c-payments", 40, "FutureCode")
	next := id.newClient
	id.newClient = func(cfg *rest.Config) (dynamic.Interface, error) {
		c, err := next(cfg)
		_, _ = c.Resource(gvrStagesTest).Namespace("prod").Create(context.Background(), u("delivery.pacto.trianalab.io/v1", "Stage", "c-payments", map[string]any{
			"spec":   map[string]any{"service": map[string]any{"name": "payments", "domain": "billing"}, "applyRef": map[string]any{"name": "payments"}},
			"status": map[string]any{"stream": map[string]any{"id": "payments-billing", "anchor": deliveryrecord.AnchorRef(streams, "payments-billing")}},
		}), metav1.CreateOptions{})
		return c, err
	}
	api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := api.PublishRefusals(context.Background(), "prod")
	if err != nil {
		t.Fatal(err)
	}
	var row *dashboard.PublishRefusal
	for i, r := range rows.Refusals {
		if r.Record == "rec-40" {
			row = &rows.Refusals[i]
		}
	}
	// pacto delivery refusals and pacto_delivery_refusals answer this
	// route; a command that fails on the record exits with its reader's
	// refusal.
	rec := delivery.ApplyRefusal{Service: billing, Namespace: "prod", Stage: "c-payments", Code: "FutureCode", Message: "why"}
	cli := jsonExitOf(rec.Refusal())
	if row == nil || row.Code != "FutureCode" || cli.Refusal == nil || cli.Refusal.Code != row.Code ||
		cli.Refusal.CLI != row.CLI || !strings.Contains(cli.Refusal.Message, refusal.CatalogVersion) {
		t.Errorf("row %+v, CLI %+v", row, cli.Refusal)
	}
}

// TestHubRefusalInJSONExit: a hub refusal on the CLI carries the catalog
// shape in the JSON exit document, its next step in cli.
func TestHubRefusalInJSONExit(t *testing.T) {
	out, _, err := runRoot(t, readDeps(nil), nil, "delivery", "plan", "--service", "invoices", "--environment", "prod", "--stage", "s", "--output-format", "json")
	if err == nil {
		t.Fatalf("both a Stage and members were accepted:\n%s", out)
	}
	if r := exitRefusal(t, out); r.Code != refusal.StageOrMembers || !strings.HasPrefix(r.CLI, "pass --stage") || r.Path != "request" {
		t.Fatalf("%+v", r)
	}
}
