//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/internal/fleetsrc"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/auditlog"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/logging"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
)

// canaryPlanner plans a service with no files: the canary enters through
// the render, never through the plan.
type canaryPlanner struct{}

func (canaryPlanner) Plan(context.Context, block.Change) (block.Plan, error) {
	return block.Plan{IntentDigest: "sha256:intent"}, nil
}

func (canaryPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, errors.New("the canary sweep never publishes")
}

// canaryRenderer renders what a Helm chart generating a Secret, a
// ProviderConfig credential and a wrapped provider-kubernetes Object render:
// the secret value in data (base64), stringData, an Object's manifest and a
// List's items.
type canaryRenderer struct{ canary string }

func (r canaryRenderer) Render(context.Context, block.Block, map[string]any) ([]block.Object, error) {
	secret := func(name string) map[string]any {
		return map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"name": name},
			"data":       map[string]any{"password": base64.StdEncoding.EncodeToString([]byte(r.canary))},
			"stringData": map[string]any{"credentials": "[default]\naws_secret_access_key = " + r.canary}}
	}
	return []block.Object{
		secret("chart-generated"),
		{"apiVersion": "kubernetes.crossplane.io/v1alpha2", "kind": "Object", "metadata": map[string]any{"name": "wrapped"},
			"spec": map[string]any{"forProvider": map[string]any{"manifest": secret("provider-config-creds")}}},
		{"apiVersion": "v1", "kind": "List", "items": []any{secret("listed")}},
	}, nil
}

// TestNoSurfaceLeaksTheCanary seeds one canary secret value into every
// secret entry point present on the branch (a Backstage reader token, a
// Secret a chart generates at render, a ProviderConfig credential wrapped in
// an Object, credentials in a source, gate provider or Evidence Server URL,
// a credential header and URL in a log line) and reads every output surface
// Pacto writes or serves for it: raw, base64 and URL-escaped (sec-c P8;
// SEC-C-062 to SEC-C-066).
func TestNoSurfaceLeaksTheCanary(t *testing.T) {
	canary := "pacto-canary-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	cred := "https://bot:" + canary + "@h.example/p?token=" + canary

	var sentAuth string
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"items":[{"kind":"Component","metadata":{"name":"postgres-pacto"},"spec":{"owner":"group:default/team-db"}}],"pageInfo":{}}`))
	}))
	t.Cleanup(catalog.Close)
	svc := app.NewService(nil, nil)
	snap, err := svc.Fleet(t.Context(), app.FleetOptions{LocalRoots: []string{filepath.Dir(writePostgresBundle(t))},
		BackstageURL: catalog.URL, BackstageToken: canary})
	if err != nil {
		t.Fatal(err)
	}
	if sentAuth != "Bearer "+canary {
		t.Fatalf("the catalog never received the token (%q): the fixture is not read", sentAuth)
	}
	kernel := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: canaryPlanner{}}, Renderer: canaryRenderer{canary}})

	surfaces := []struct {
		name string
		read func(t *testing.T) []byte
	}{
		{"fleet snapshot and the Data sources payload", func(t *testing.T) []byte { return mustJSON(t, snap) }},
		{"test render and the Code view payload", func(t *testing.T) []byte {
			p, err := kernel.PlanChange(t.Context(), block.Change{Kind: block.KindService, Name: "canary"})
			if len(p.Render) != 3 {
				t.Fatalf("render = %v (%v): the fixture is not rendered", p.Render, err)
			}
			return append(mustJSON(t, p), errText(err)...)
		}},
		{"every MCP listing and tool answer", func(t *testing.T) []byte { return mcpSweep(t, svc, snap, kernel) }},
		{"PR comment, check-run annotations and plan JSON", func(t *testing.T) []byte {
			p := &ci.Plan{Index: cred, Refused: cred, Notes: []string{cred}, ConsumerSources: []string{cred},
				Snapshot: ci.SnapshotInfo{Sources: []ci.SourceLine{{Name: cred, Status: "unavailable"}}},
				Rows:     []ci.Row{{Service: "postgres-pacto", Reason: cred, Errors: []string{cred}, Impact: ci.Impact{Gate: "unverified", Text: cred, Sources: []string{cred}}}}}
			p.SettlePublish("repo")
			return append(mustJSON(t, p), mustJSON(t, ci.RenderComment(p, ci.CommentOptions{}))...)
		}},
		{"logs at debug level", func(t *testing.T) []byte {
			var buf bytes.Buffer
			logging.New(&buf, true).Debug("read "+cred, "error", errors.New("Get \""+cred+"\": EOF"), "Authorization", "Bearer "+canary,
				"headers", http.Header{"Cookie": {canary}, "Set-Cookie": {canary}})
			return buf.Bytes()
		}},
		{"refusal and error texts", func(t *testing.T) []byte {
			var out []byte
			refused := func(what string, err error) {
				if err == nil {
					t.Errorf("%s accepted credentials in its URL", what)
				}
				out = append(out, errText(err)...)
			}
			for _, kind := range []string{"mira", "backstage", "evidence"} {
				refused(kind+" source", fleetsrc.CheckSourceURL(kind, cred))
			}
			_, err := delivery.NewGates([]delivery.ProviderConfig{{Name: "eval", Type: "webhook", URL: cred}}, http.DefaultClient, nil)
			refused("gate provider", err)
			_, err = svc.Fleet(t.Context(), app.FleetOptions{EvidenceURLs: []string{cred}})
			refused("evidence fleet source", err)
			_, err = svc.PostEnvelope(t.Context(), cred, evidenceenvelope.Envelope{})
			refused("evidence send", err)
			return out
		}},
		{"OpenCost and child installation tokens in source state", func(t *testing.T) []byte {
			// Each stub echoes the token it was sent: in a 200 that is no
			// answer and in a 500 (SEC-C-067).
			var out []byte
			for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
				echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"code":"` + r.Header.Get("Authorization") + `","message":"` + r.Header.Get("Authorization") + `"}`))
				}))
				now := func() time.Time { return time.Unix(0, 0) }
				for _, src := range []fleet.Source{
					fleetsrc.NewOpenCostSource(fleetsrc.OpenCostSpec{Name: "cost", URL: echo.URL, Token: canary}, nil, now),
					fleetsrc.NewInstallationSource(fleetsrc.InstallationSpec{Name: "eu", URL: echo.URL, Token: canary}, nil, nil, now),
				} {
					col, err := src.Collect(t.Context())
					out = append(append(out, mustJSON(t, col)...), errText(err)...)
				}
				echo.Close()
			}
			return out
		}},
		{"gate provider credential in verdicts", func(t *testing.T) []byte {
			// The provider echoes its bearer credential in its answer (SEC-C-068).
			const subject = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
			echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"subject": subject, "result": "Fail", "message": r.Header.Get("Authorization"),
					"citation": map[string]string{"auth": r.Header.Get("Authorization")}})
			}))
			defer echo.Close()
			gates, err := delivery.NewGates([]delivery.ProviderConfig{{Name: "checks", Type: delivery.ProviderHTTP, URL: echo.URL, AllowPrivate: true, Token: canary}}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			v := delivery.RunChecks(t.Context(), gates, []delivery.GateCheck{{Name: "checks", Provider: "checks"}}, delivery.GateInput{Subjects: []string{subject}})
			if len(v) != 1 || v[0].Result != delivery.Fail {
				t.Fatalf("verdicts = %+v: the provider was not read", v)
			}
			return mustJSON(t, v)
		}},
		{"Audit log page, NDJSON and CSV export", func(t *testing.T) []byte { return auditSweep(t, cred) }},
		{"OpenAPI document", func(t *testing.T) []byte {
			doc, err := os.ReadFile("../../pkg/dashboard/frontend/src/lib/generated/openapi.json")
			if err != nil {
				t.Fatal(err)
			}
			// The Audit log routes are served: their page, NDJSON and CSV
			// rows are the next surface of this sweep (SEC-C-070).
			if !bytes.Contains(doc, []byte(`"/api/audit/export"`)) {
				t.Error("the Audit log export is no longer served: drop its row from TestNoSurfaceLeaksTheCanary")
			}
			for _, bad := range []string{"Bearer ", "://bot:", "token="} {
				if bytes.Contains(doc, []byte(bad)) {
					t.Errorf("an OpenAPI example carries a credential shape %q", bad)
				}
			}
			return doc
		}},
	}
	forms := []string{canary, base64.StdEncoding.EncodeToString([]byte(canary)), url.QueryEscape(canary)}
	for _, s := range surfaces {
		t.Run(s.name, func(t *testing.T) {
			out := s.read(t)
			for _, form := range forms {
				if i := bytes.Index(out, []byte(form)); i >= 0 {
					t.Errorf("the canary (%q) leaked: ...%s...", form, out[max(0, i-120):min(len(out), i+40)])
				}
			}
		})
	}
}

// canaryRegistry is a registry with one published event in good/x and a
// repository bad/x whose read fails with an error that names the credential
// URL it dialled, as a transport error does.
type canaryRegistry struct{ cred string }

func (r canaryRegistry) Tags(_ context.Context, path string, fn func([]string) error) error {
	if path == "bad.example/x" {
		return errors.New("Get " + r.cred + ": dial tcp: connection refused")
	}
	return fn([]string{"v1"})
}

func (r canaryRegistry) Manifest(context.Context, string, string) (ociindex.Descriptor, error) {
	return ociindex.Descriptor{Digest: "sha256:" + strings.Repeat("a", 64), ArtifactType: "application/vnd.pacto.bundle.v1",
		Annotations: map[string]string{ociindex.AnnAction: "published", ociindex.AnnObject: "postgres-pacto", ociindex.AnnCreated: time.Now().UTC().Format(time.RFC3339)}}, nil
}

func (canaryRegistry) Referrers(context.Context, string, string, func([]ociindex.Descriptor) error) error {
	return ociindex.ErrReferrersUnsupported
}

// auditSweep reads the Audit log over canaryRegistry as GET /api/audit and
// GET /api/audit/export serve it: the page with the unreadable repository's
// reason, and every event as NDJSON and CSV.
func auditSweep(t *testing.T, cred string) []byte {
	t.Helper()
	paths := []string{"good.example/x", "bad.example/x"}
	ix := ociindex.New(canaryRegistry{cred}, ociindex.Options{})
	_ = ix.SyncAll(t.Context(), paths) // bad.example/x fails: its part of the log is unknown
	rd := &auditlog.Reader{Index: ix, Paths: paths}
	p, err := rd.Read(auditlog.Filter{Limit: 50}, nil)
	if err != nil || len(p.Events) != 1 || p.Completeness != auditlog.Partial {
		t.Fatalf("page = %+v, err = %v: the fixture is not read", p, err)
	}
	out := mustJSON(t, p)
	events, _, err := rd.Collect(auditlog.Filter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{auditlog.FormatNDJSON, auditlog.FormatCSV} {
		var b bytes.Buffer
		if err := auditlog.Write(&b, f, events); err != nil {
			t.Fatal(err)
		}
		out = append(out, b.Bytes()...)
	}
	return out
}

// mcpSweep serves Pacto's MCP over snap and kernel, then reads every
// listing and calls every tool with no arguments, and pacto_block_plan with
// the canary block, whose render it plans.
func mcpSweep(t *testing.T, svc *app.Service, snap *fleet.FleetSnapshot, kernel *block.Kernel) []byte {
	t.Helper()
	ctx := t.Context()
	server, err := pactomcp.New("canary", pactomcp.Authoring{Validate: svc.ValidationReport}, pactomcp.Modes{
		Fleet:  &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(snap), nil }},
		Blocks: &pactomcp.BlockMode{Kernel: kernel, Plans: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "canary", Version: "1"}, nil).Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) < 10 {
		t.Fatalf("tools = %v, err = %v", tools, err)
	}
	out := mustJSON(t, tools)
	for _, list := range []func() (any, error){
		func() (any, error) { return session.ListPrompts(ctx, nil) },
		func() (any, error) { return session.ListResources(ctx, nil) },
		func() (any, error) { return session.ListResourceTemplates(ctx, nil) },
	} {
		if v, err := list(); err == nil {
			out = append(out, mustJSON(t, v)...)
		}
	}
	calls := map[string]map[string]any{"pacto_block_plan": {"kind": "service", "name": "canary"}}
	for _, tl := range tools.Tools {
		args := calls[tl.Name]
		if args == nil {
			args = map[string]any{}
		}
		res, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: tl.Name, Arguments: args})
		out = append(append(out, mustJSON(t, res)...), errText(err)...)
	}
	if !bytes.Contains(out, []byte(`"intentDigest":"sha256:intent","kind":"service","name":"canary"`)) {
		t.Fatal("pacto_block_plan never planned the canary block")
	}
	return out
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func errText(err error) []byte {
	if err == nil {
		return nil
	}
	return []byte(strings.TrimSpace(err.Error()))
}
