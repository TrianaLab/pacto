package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

const (
	installParityRepo = "reg.io/acme/platform/producers/provider-aws"
	installParityRef  = "oci://" + installParityRepo + ":1.14.0@sha256:aaaa"
	installParityPkg  = "xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a"
)

// installParityBlocks are a producer installing on hub and eu-prod with an
// IRSA identity on eu-prod, and the offering pg naming it for production.
type installParityBlocks struct{ parityRegistry }

var installParityProducer = block.Block{Ref: block.Ref{Repo: installParityRepo, Version: "1.14.0", Digest: "sha256:aaaa"}, Kind: block.KindProducer, Name: "provider-aws",
	Files: map[string][]byte{producer.File: []byte("kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n  package: " + installParityPkg + "\n" +
		"  install:\n    - {member: hub}\n    - {member: eu-prod}\n" +
		"  identity:\n    - {member: eu-prod, cloud: aws, source: IRSA, principal: \"arn:aws:iam::210987654321:role/p\"}\n")}}

var installParityOffering = block.Block{Ref: block.Ref{Repo: "reg.io/acme/offerings/pg", Version: "1.0.0", Digest: "sha256:pg"}, Kind: block.KindOffering, Name: "pg",
	Requires: []block.Requirement{{Kind: block.RequirementProducer, Name: "production", Ref: installParityRef, Environments: []string{"production"}}},
	Params:   map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"storageGi": map[string]any{"type": "integer", "maximum": 500, "description": "The disk."}}},
	Files: map[string][]byte{block.ProducersFile: []byte("producers: {production: \"" + installParityRef + "\"}\n" +
		"creates:\n  - {group: rds.aws.upbound.io, version: v1beta1, kind: Instance}\n")}}

func (installParityBlocks) Resolve(_ context.Context, r block.Ref) (block.Block, error) {
	if r.Repo == installParityRepo {
		return installParityProducer, nil
	}
	return installParityOffering, nil
}

func (installParityBlocks) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{Blocks: []block.Block{installParityOffering}}, nil
}

// installSurfaces are pacto block get, a stdio pacto_block_get and GET
// /api/block/get over one kernel whose facts read eu-prod's inventory.
type installSurfaces struct {
	d       deps
	session *mcpsdk.ClientSession
	http    http.Handler
}

func newInstallSurfaces(t *testing.T) *installSurfaces {
	t.Helper()
	k := block.NewKernel(block.Options{Registry: installParityBlocks{}, Facts: func(context.Context) block.Facts {
		return block.Facts{Producers: map[string][]block.InstalledProducer{"eu-prod": {}}}
	}, Uses: func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
		return []block.Use{{Service: "orders", Environment: "production"}, {Hidden: true}}, nil
	}})
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel { return k }
	d.producerInstall = func(_ *app.Service, ctx context.Context, ref, cluster string) (block.InstallDetail, error) {
		return k.Install(ctx, block.ParseRef(ref), cluster, time.Now())
	}
	d.blockSchema = func(_ *app.Service, ctx context.Context, ref, path, cursor string, limit int) (block.SchemaDetail, error) {
		return k.SchemaDetail(ctx, block.ParseRef(ref), path, block.Page{Cursor: cursor, Limit: limit}, time.Now())
	}
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(t.Context())
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return &installSurfaces{d: d, session: session, http: dashboard.NewServer(dashboard.Options{Blocks: k}).APIHandler()}
}

// answers are what the CLI (-o json), MCP (key) and the dashboard (key of
// GET /api/block/get) answer for ref with detail and the narrowing flags,
// each with asOf dropped: every surface stamps its own read.
func (s *installSurfaces) answers(t *testing.T, ref, detail, key string, flags map[string]string) (cli, mcp, route map[string]any) {
	t.Helper()
	args := []string{"block", "get", ref, "--detail", detail, "-o", "json"}
	margs := map[string]any{"ref": ref, "detail": detail}
	q := url.Values{"ref": {ref}, "detail": {detail}}
	for f, v := range flags {
		args, margs[f] = append(args, "--"+f, v), v
		q.Set(f, v)
	}
	out, stderr, err := runRoot(t, s.d, nil, args...)
	if err != nil || json.Unmarshal([]byte(out), &cli) != nil {
		t.Fatalf("pacto %v: %v\n%s%s", args, err, out, stderr)
	}
	res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_get", Arguments: margs})
	if err != nil || res.IsError {
		t.Fatalf("pacto_block_get: %v %+v", err, res)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(res.Content[0].(*mcpsdk.TextContent).Text), &m); err != nil || json.Unmarshal(m[key], &mcp) != nil {
		t.Fatal(err, string(m[key]))
	}
	w := httptest.NewRecorder()
	s.http.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/block/get?"+q.Encode(), nil))
	var h map[string]json.RawMessage
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &h) != nil || json.Unmarshal(h[key], &route) != nil {
		t.Fatalf("GET /api/block/get: %d %s", w.Code, w.Body)
	}
	for _, a := range []map[string]any{cli, mcp, route} {
		delete(a, "asOf")
	}
	return cli, mcp, route
}

// TestBlockGetInstallParity: pacto block get --detail install -o json,
// pacto_block_get {detail: install} and GET /api/block/get?detail=install
// answer the same install detail for one producer, narrowed or not.
func TestBlockGetInstallParity(t *testing.T) {
	s := newInstallSurfaces(t)
	for _, flags := range []map[string]string{nil, {"cluster": "eu-prod"}} {
		cli, mcp, route := s.answers(t, installParityRef, "install", "install", flags)
		if !reflect.DeepEqual(cli, mcp) || !reflect.DeepEqual(cli, route) {
			t.Fatalf("%v:\n cli   %v\n mcp   %v\n route %v", flags, cli, mcp, route)
		}
		raw, _ := json.Marshal(cli)
		if !strings.Contains(string(raw), `"state":"missing"`) || !strings.Contains(string(raw), "rds:CreateDBInstance") || !strings.Contains(string(raw), `"usedBy":["pg"]`) {
			t.Fatalf("%v: %s", flags, raw)
		}
	}
}

// TestBlockGetSchemaDetailParity: the field details of one offering read
// the same on the three surfaces, each field with its description.
func TestBlockGetSchemaDetailParity(t *testing.T) {
	s := newInstallSurfaces(t)
	ref := "oci://reg.io/acme/offerings/pg:1.0.0@sha256:pg"
	cli, mcp, route := s.answers(t, ref, "schema", "schemaFields", map[string]string{"path": "storageGi"})
	if !reflect.DeepEqual(cli, mcp) || !reflect.DeepEqual(cli, route) {
		t.Fatalf("\n cli   %v\n mcp   %v\n route %v", cli, mcp, route)
	}
	if raw, _ := json.Marshal(cli); !strings.Contains(string(raw), `"description":"The disk."`) {
		t.Fatalf("%s", raw)
	}
}

// TestBlockGetConsumersHistoryParity (A39): pacto block get --detail
// consumers and history -o json, pacto_block_get and GET /api/block/get
// answer the same page for one offering: who uses it, the hidden use
// counted, and its published versions.
func TestBlockGetConsumersHistoryParity(t *testing.T) {
	s := newInstallSurfaces(t)
	ref := "oci://reg.io/acme/offerings/pg:1.0.0@sha256:pg"
	for detail, want := range map[string]string{"consumers": `"consumers":[{"environment":"production","service":"orders"}],"hidden":1`,
		"history": `"versions":[{"digest":"sha256:pg","ref":"reg.io/acme/offerings/pg:1.0.0@sha256:pg","version":"1.0.0"}]`} {
		cli, mcp, route := s.answers(t, ref, detail, detail, nil)
		if !reflect.DeepEqual(cli, mcp) || !reflect.DeepEqual(cli, route) {
			t.Fatalf("%s:\n cli   %v\n mcp   %v\n route %v", detail, cli, mcp, route)
		}
		if raw, _ := json.Marshal(cli); !strings.Contains(string(raw), want) {
			t.Fatalf("%s: %s", detail, raw)
		}
	}
}

// TestBlockDetailDefaultsReadTheServiceKernel: the default readers go
// through the service's own kernel, which refuses what is no pinned block.
func TestBlockDetailDefaultsReadTheServiceKernel(t *testing.T) {
	svc := app.NewService(nil, nil)
	if _, err := producerInstallDetail(svc, t.Context(), "oci://reg.io/acme/pg:1.0.0", ""); err == nil {
		t.Fatal("an unpinned producer read")
	}
	if _, err := blockSchemaDetail(svc, t.Context(), "reg.io/acme/pg:1.0.0", "", "", 0); err == nil {
		t.Fatal("an unpinned block was explained")
	}
}
