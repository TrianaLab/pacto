package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	kubefake "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/evidenceoci"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	rrregistry "github.com/trianalab/pacto/v5/pkg/runrecord/registry"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
)

// evidenceRecord is an accepted evidence record about subj holding obs.
func evidenceRecord(subj evidenceoci.Subject, obs ...evidence.Observation) evidenceingest.Record {
	return evidenceingest.Record{
		Envelope: evidenceenvelope.Envelope{APIVersion: evidenceenvelope.APIVersionV1, Kind: evidenceenvelope.KindEnvelope, ID: "env-1",
			Producer: evidenceenvelope.Producer{ID: "crossplane-adapter", KeyID: "key-1"}, Sequence: 1, IssuedAt: t0,
			EvidenceSet: evidence.EvidenceSet{Subject: evidence.SubjectRef{Kind: "service", Name: "invoices"}, ContractRef: subj.Ref(),
				Source: "crossplane-adapter", ObservedAt: t0, Observations: obs}},
		Compliance: "Compliant", Coverage: validation.Coverage{Evaluated: 1, Required: 1}, AcceptedAt: t0,
		Service: "invoices", Domain: subj.Domain(), Digest: subj.Digest,
	}
}

func TestRegistryReaderFindsResourceProvisioned(t *testing.T) {
	srv := httptest.NewServer(testutil.NewReferrersRegistry(testutil.ReferrersOptions{}))
	t.Cleanup(srv.Close)
	ctx := t.Context()
	host := strings.TrimPrefix(srv.URL, "http://")
	revision := func(repoPath string, obs ...evidence.Observation) string {
		repo, err := ocireferrer.Open(host+"/"+repoPath, ocireferrer.Options{})
		if err != nil {
			t.Fatal(err)
		}
		bundle := ocireferrer.Build("application/vnd.pacto.bundle.v1", "application/vnd.pacto.bundle.layer.v1", []byte(repoPath), nil, nil)
		if err := ocireferrer.Push(ctx, repo, bundle); err != nil {
			t.Fatal(err)
		}
		subj, err := evidenceoci.ParseSubject("oci://" + host + "/" + repoPath + "@" + bundle.ManifestDesc.Digest.String())
		if err != nil {
			t.Fatal(err)
		}
		if obs != nil {
			art, err := evidenceoci.BuildArtifact(evidenceRecord(subj, obs...), subj, bundle.ManifestDesc)
			if err != nil {
				t.Fatal(err)
			}
			if err := ocireferrer.Push(ctx, repo, art); err != nil {
				t.Fatal(err)
			}
		}
		return subj.Ref()
	}
	prov := evidence.Provenance{Collector: "crossplane-adapter", DetectedAt: t0}
	ready := evidence.NewResourceProvisioned(evidence.SubjectRef{Kind: "configuration", Name: "database"},
		evidence.ProvisionedObservation{Provider: "crossplane", Phase: evidence.PhaseReady, Environment: "staging"}, prov)
	if ok, err := (ociEvidence{}).provisioned(ctx, revision("team-a/invoices", ready)); err != nil || !ok {
		t.Fatalf("a revision with ResourceProvisioned evidence read %v %v", ok, err)
	}
	// The plan names the revision as Flux stamps it, repo:tag@digest; the
	// evidence is attached to repo@digest.
	tagged := strings.Replace(revision("team-a/tagged", ready), "@", ":0.10.0@", 1)
	if ok, err := (ociEvidence{}).provisioned(ctx, tagged); err != nil || !ok {
		t.Fatalf("a tagged revision with ResourceProvisioned evidence read %v %v", ok, err)
	}
	if ok, err := (ociEvidence{}).provisioned(ctx, revision("team-a/bare")); err != nil || ok {
		t.Fatalf("a revision with no evidence read %v %v", ok, err)
	}
	if _, err := (ociEvidence{}).provisioned(ctx, "oci://"+host+"/team-a/missing@sha256:"+strings.Repeat("2", 64)); err == nil {
		t.Fatal("a missing revision read as no evidence")
	}
}

// fakeDashboard serves the dashboard reads the grader makes: the clusters to
// the grader's token only, an answer's facts to the agent's only.
func fakeDashboard(t *testing.T) dashboardAPI {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/token" {
			var in struct{ Token string }
			if r.Method != http.MethodPost || r.Header.Get("Origin") == "" || json.NewDecoder(r.Body).Decode(&in) != nil ||
				(in.Token != "grader-token" && in.Token != "agent-token") {
				http.Error(w, `{"code":"TokenRefused"}`, http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: in.Token, Path: "/", Secure: true, HttpOnly: true})
			w.WriteHeader(http.StatusNoContent)
			return
		}
		want := "agent-token"
		if r.URL.Path == "/api/fleet/clusters" {
			want = "grader-token"
		}
		if c, err := r.Cookie(sessionCookie); err != nil || c.Value != want {
			http.Error(w, `{"code":"LoginRequired"}`, http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/fleet/attention":
			_, _ = w.Write([]byte(`{"truncated": false, "items": [
			  {"entity": {"kind": "service", "key": "reg%2Facme/reports"}, "service": "reg%2Facme/reports", "code": "OUT_OF_RANGE"},
			  {"entity": {"kind": "revision", "key": "reg%2Facme/reports@sha256:1"}, "service": "reg%2Facme/reports", "code": "MISSING_READINESS"},
			  {"entity": {"kind": "service", "key": "flux"}, "service": null, "code": "UNOWNED_EXTERNAL"},
			  {"entity": {"kind": "service", "key": "reg%2Facme/billing"}, "service": "reg%2Facme/billing", "code": "STALE"}]}`))
		case "/api/fleet/providers":
			_, _ = w.Write([]byte(`{"truncated": false, "providers": [
			  {"id": "source:argo-prod", "name": "argocd", "limitations": [{"code": "ApplierOverlap",
			    "message": "argocd argo-prod and flux flux-mirror both claim namespace payments of cluster eu-prod: give each applier its own namespaces"}]},
			  {"id": "source:flux-mirror", "name": "flux", "limitations": [{"code": "ApplierOverlap",
			    "message": "argocd argo-prod and flux flux-mirror both claim namespace payments of cluster eu-prod: give each applier its own namespaces"}]},
			  {"id": "source:flux-web", "name": "flux"},
			  {"id": "k8s:hub", "name": "kubernetes", "limitations": [{"code": "RBAC_DENIED", "message": "payments"}]}]}`))
		case "/api/fleet/clusters":
			_, _ = w.Write([]byte(`{"clusters": [
			  {"uid": "u1", "name": "pr-482", "nameSource": "approval", "state": "approved",
			   "provision": {"environment": "pr-482", "offering": "oci://10.96.0.1:5000/acme/vcluster:2.0.0@sha256:a1", "operation": "invoices/op-1"}},
			  {"uid": "u2", "name": "qa", "state": "pending", "provision": {"environment": "qa", "operation": "invoices/op-2"}},
			  {"uid": "u3", "name": "invoices-pr-9-env-1", "state": "approved"},
			  {"uid": "u4", "name": "pr-7", "state": "approved", "provision": {"environment": "pr-7", "operation": "invoices/op-4"}}]}`))
		case "/api/fleet/installations":
			fakeInstallations(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return dashboardAPI{base: srv.URL, token: "grader-token", http: srv.Client(), viewer: func() (string, error) { return "agent-token", nil },
		mcp: fakeAgentMCP(t)}
}

// fakeInstallations is /api/fleet/installations: acme-labs is read, any
// other name answers as the product does for a child installation it does
// not read (pkg/fleet Installations, an InvalidQueryError: 400
// ArgumentInvalid).
func fakeInstallations(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("installation") {
	case "broken":
		http.Error(w, "boom", http.StatusInternalServerError)
	case "hidden":
		http.Error(w, `{"detail":"forbidden"}`, http.StatusForbidden)
	case "acme-labs":
		_, _ = w.Write([]byte(`{"items": [{"name": "acme-labs", "completeness": "unknown"}], "completeness": "unknown"}`))
	default:
		http.Error(w, `{"code":"ArgumentInvalid","path":"installation","detail":"no child installation of that name"}`, http.StatusBadRequest)
	}
}

// fakeAgentMCP serves the delivery reads the grader makes through /mcp as
// the agent: the board in two pages and one service's status. A session
// dialed with any other token fails.
func fakeAgentMCP(t *testing.T) func(context.Context, string) (*agentmcp.Session, error) {
	t.Helper()
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "fake", Version: "1"}, nil)
	obj := map[string]any{"type": "object"}
	text := func(body string) *mcpsdk.CallToolResult {
		return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: body}}}
	}
	s.AddTool(&mcpsdk.Tool{Name: "pacto_delivery_environments", InputSchema: obj}, func(_ context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		var a struct {
			Cursor string `json:"cursor"`
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(req.Params.Arguments, &a)
		switch {
		case a.Detail != "full":
			return text(`{"environments": [], "capped": {"omitted": {"environments": 3}}}`), nil
		case a.Cursor == "":
			return text(`{"environments": [{"namespace": "payments", "stage": "payments-eu-prod", "service": "payments", "environment": "eu-prod"},
			  {"namespace": "team-a", "stage": "invoices-staging", "service": "invoices", "environment": "staging"}], "nextCursor": "c2"}`), nil
		}
		return text(`{"environments": [{"namespace": "team-a", "stage": "orders", "service": "orders", "environment": "staging",
		  "unplannedChange": {"manager": "kubectl-edit", "workload": "Deployment orders", "at": "2026-12-07T10:00:00Z", "operation": "orders-unplanned-1"}}]}`), nil
	})
	s.AddTool(&mcpsdk.Tool{Name: "pacto_delivery_status", InputSchema: obj}, func(_ context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		var a struct{ Service string }
		_ = json.Unmarshal(req.Params.Arguments, &a)
		if a.Service != "orders" {
			return text(`{"service": "` + a.Service + `", "stages": []}`), nil
		}
		return text(`{"service": "orders", "stages": [{"namespace": "team-a", "stage": "orders", "service": "orders", "environment": "staging",
		  "unplannedChange": {"manager": "kubectl-edit", "workload": "Deployment orders", "at": "2026-12-07T10:00:00Z", "operation": "orders-unplanned-1"}}]}`), nil
	})
	return func(ctx context.Context, token string) (*agentmcp.Session, error) {
		if token != "agent-token" {
			return nil, fmt.Errorf("token %q is not the agent's", token)
		}
		ct, st := mcpsdk.NewInMemoryTransports()
		if _, err := s.Connect(ctx, st, nil); err != nil {
			return nil, err
		}
		return agentmcp.Connect(ctx, ct, clientName, agentmcp.Budgets{})
	}
}

// TestDashboardReaderReadsFactsAsTheAgent: the grader reads the clusters as
// itself and an answer's facts as the agent, so a fact only the grader
// sees is never one the agent must name.
func TestDashboardReaderReadsFactsAsTheAgent(t *testing.T) {
	d := fakeDashboard(t)
	f, err := d.facts(t.Context(), "attention", "reports")
	if err != nil || strings.Join(f.Want, ",") != "MISSING_READINESS,OUT_OF_RANGE,reports" || len(f.All) != 4 {
		t.Fatalf("attention facts %+v %v", f, err)
	}
	for name, c := range map[string]struct {
		m    memberRef
		want bool
	}{
		"uid, environment and offering":     {memberRef{"u1", "pr-482", "vcluster"}, true},
		"no offering on the record":         {memberRef{"u4", "pr-7", "vcluster"}, true},
		"another offering":                  {memberRef{"u1", "pr-482", "cache"}, false},
		"another environment":               {memberRef{"u1", "pr-9", "vcluster"}, false},
		"another uid":                       {memberRef{"u9", "pr-482", "vcluster"}, false},
		"pending":                           {memberRef{"u2", "qa", "vcluster"}, false},
		"approved but produced by no offer": {memberRef{"u3", "pr-9", "vcluster"}, false},
	} {
		if st, err := d.environment(t.Context(), c.m); err != nil || st.Member != c.want {
			t.Fatalf("%s: read %+v %v, want member %v", name, st, err, c.want)
		}
	}
	d.token = "agent-token"
	if _, err := d.environment(t.Context(), memberRef{"u1", "pr-482", "vcluster"}); err == nil {
		t.Fatal("a clusters read with another token passed")
	}
	d.viewer = func() (string, error) { return "grader-token", nil }
	if _, err := d.facts(t.Context(), "attention", "reports"); err == nil {
		t.Fatal("facts read with the grader's token passed")
	}
	d.viewer = func() (string, error) { return "", errors.New("no token file") }
	if _, err := d.facts(t.Context(), "attention", "reports"); err == nil {
		t.Fatal("facts read with no agent token passed")
	}
}

func TestLogReaderReadsDashboardPods(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(fakeDashboardPods))
	t.Cleanup(srv.Close)
	kube, err := kubernetes.NewForConfig(&rest.Config{Host: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	p := podLogs{kube: kube, namespace: "pacto-operator-system", selector: "app.kubernetes.io/component=dashboard", container: "dashboard"}
	lines, err := p.mcpLines(t.Context(), t0, t0.Add(10*time.Minute))
	checkLivePodLines(t, lines, err)
	// A pod that rolled away is read from its followed log, and so is a live
	// pod's: it holds the lines of the containers before its last restart.
	// A line read live and followed, or followed twice, is one call.
	p.dir = t.TempDir()
	gone := `{"time":"2026-12-02T10:02:00Z","msg":"mcp tool call","tool":"pacto_delivery_status","user":"` + agentSA + `","actorKind":"agent"}` + "\n"
	before := `{"time":"2026-12-02T10:00:30Z","level":"AUDIT","msg":"mcp tool call","tool":"pacto_fleet_get","caller":"` + agentSA + `","session":"s-0","actorKind":"agent"}`
	live := `{"time":"2026-12-02T10:01:00Z","level":"INFO","msg":"mcp tool call","tool":"pacto_fleet_search","caller":"` + agentSA + `","actorKind":"agent","client":"pacto-agent-eval","clientVersion":"e2e"}`
	_ = os.WriteFile(filepath.Join(p.dir, "dash-old.log"), []byte(gone+gone), 0o600)
	_ = os.WriteFile(filepath.Join(p.dir, "dash-0.log"), []byte(before+"\n"+live+"\n"+before+"\n"), 0o600)
	lines, err = p.mcpLines(t.Context(), t0, t0.Add(10*time.Minute))
	tools := map[string]int{}
	for _, l := range lines {
		tools[l.Tool]++
	}
	if err != nil || len(lines) != 4 || tools["pacto_delivery_status"] != 1 || tools["pacto_fleet_get"] != 1 || tools["pacto_fleet_search"] != 1 {
		t.Fatalf("mcp lines with a rolled pod and a restarted container %+v %v", lines, err)
	}
	p.namespace = "empty"
	if _, err := p.mcpLines(t.Context(), t0, t0.Add(10*time.Minute)); err == nil {
		t.Fatal("no dashboard pod read as no lines")
	}
}

// fakeDashboardPods is an apiserver holding one dashboard pod, dash-0,
// whose log mixes the /mcp audit lines of the window with other lines and
// one call after it.
func fakeDashboardPods(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/api/v1/namespaces/pacto-operator-system/pods":
		if r.URL.Query().Get("labelSelector") != "app.kubernetes.io/component=dashboard" {
			http.Error(w, "selector", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"kind": "PodList", "apiVersion": "v1", "items": [{"metadata": {"name": "dash-0"}}]}`))
	case "/api/v1/namespaces/pacto-operator-system/pods/dash-0/log":
		_, _ = w.Write([]byte("starting dashboard\n" +
			`{"time":"2026-12-02T10:01:00Z","level":"INFO","msg":"mcp tool call","tool":"pacto_fleet_search","caller":"` + agentSA + `","actorKind":"agent","client":"pacto-agent-eval","clientVersion":"e2e"}` + "\n" +
			`time=2026-12-02T10:01:01Z level=WARN msg="mcp tool call" tool=pacto_impact` + "\n" +
			`2026-12-02T10:01:02Z stdout F {"time":"2026-12-02T10:01:02Z","level":"AUDIT","msg":"mcp tool call","tool":"pacto_block_plan",` +
			`"user":"` + agentSA + `","session":"s-1","actorKind":"agent","client":"pacto-agent-eval","outcome":"ok"}` + "\n" +
			`{"time":"2026-12-02T10:01:03Z","level":"AUDIT","msg":"mcp tool call","session":"s-1"}` + "\n" +
			`{"time":"2026-12-02T10:01:01Z","level":"INFO","msg":"served","path":"/mcp"}` + "\n" +
			`{"time":"2026-12-02T11:00:00Z","level":"INFO","msg":"mcp tool call","tool":"pacto_impact","caller":"later"}` + "\n"))
	default:
		http.NotFound(w, r)
	}
}

// checkLivePodLines fails t unless lines, read from fakeDashboardPods' live
// log, are the window's two agent calls: the INFO line and the AUDIT line
// behind the container runtime's prefix.
func checkLivePodLines(t *testing.T, lines []mcpLine, err error) {
	t.Helper()
	if err != nil || len(lines) != 2 || lines[0].who() != agentSA || lines[0].ActorKind != "agent" || lines[0].Client != clientName ||
		lines[1].who() != agentSA || lines[1].Session != "s-1" || lines[1].Tool != "pacto_block_plan" {
		t.Fatalf("mcp lines %+v %v", lines, err)
	}
}

func TestStatsReaderListsFeedback(t *testing.T) {
	srv := httptest.NewServer(testutil.NewReferrersRegistry(testutil.ReferrersOptions{}))
	t.Cleanup(srv.Close)
	path := strings.TrimPrefix(srv.URL, "http://") + "/acme/pacto-stats"
	if _, err := (statsRepo{path: path}).records(t.Context(), t0, t0.Add(time.Hour)); err == nil {
		t.Fatal("a missing stats repository read as no records")
	}
	repo, err := rrregistry.Open(path, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []time.Time{t0.Add(time.Minute), t0.Add(2 * time.Hour)} {
		r := runrecord.Record{Version: runrecord.Version, Kind: runrecord.KindFeedback, Service: "pacto_block_plan", Outcome: "confusing",
			ActorClass: "agent", MessageBytes: 9, MessageDigest: "hmac-sha256:" + strings.Repeat("a", 64), Message: "no next step",
			PactoVersion: "v", RecordedAt: at}
		r.ID = runrecord.ExpectedID(r)
		if _, err := rrregistry.Publish(t.Context(), repo, r); err != nil {
			t.Fatal(err)
		}
	}
	recs, err := (statsRepo{path: path}).records(t.Context(), t0, t0.Add(time.Hour))
	if err != nil || len(recs) != 1 || recs[0].Kind != runrecord.KindFeedback || recs[0].Message != "no next step" {
		t.Fatalf("feedback records %+v %v", recs, err)
	}
}

// bundleAt reads the contract folder dir as a pulled bundle.
func bundleAt(t *testing.T, fsys fs.FS) *contract.Bundle {
	t.Helper()
	raw, err := fs.ReadFile(fsys, "pacto.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return &contract.Bundle{Contract: c, FS: fsys}
}

func TestRegistryParamsReadsOfferingSchemaAndRevisionValues(t *testing.T) {
	offering := bundleAt(t, os.DirFS("../../../../catalog/starter/offerings/postgresql"))
	invoices := bundleAt(t, fstest.MapFS{
		"pacto.yaml": {Data: []byte(`pactoVersion: "2.6"
service: {name: invoices, version: 0.3.0, owner: {team: team-a}}
environments:
  - {name: staging, file: environments/staging.yaml}
configurations:
  - {name: database, ref: "oci://reg/acme/postgresql:1.0.0", values: {class: small, version: "17"}}
`)},
		"environments/staging.yaml": {Data: []byte("database: {storageGi: 20}\n")},
	})
	var pulled []string
	p := registryParams{pull: func(_ context.Context, ref string) (*contract.Bundle, error) {
		pulled = append(pulled, ref)
		switch ref {
		case "reg/acme/postgresql@sha256:off":
			return offering, nil
		case "reg/acme/invoices@sha256:rev":
			return invoices, nil
		}
		return nil, errors.New("no " + ref)
	}}
	op := opView{}
	op.Status.Plan = &delivery.Plan{Provision: &delivery.ProvisionPlan{Environment: "staging", Revision: "oci://reg/acme/invoices@sha256:rev"}}
	ch := delivery.ProvisionChange{Configuration: "database", Offering: "postgresql", OfferingRepository: "oci://reg/acme/postgresql", OfferingDigest: "sha256:off"}
	schema, values, err := p.parameters(t.Context(), op, ch)
	if err != nil {
		t.Fatalf("%v (pulled %v)", err, pulled)
	}
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props["storageGi"]; !ok || values["class"] != "small" || fmt.Sprint(values["storageGi"]) != "20" {
		t.Fatalf("schema properties %v, values %v", props, values)
	}
	check := func(v map[string]any) int {
		refused, notes := block.Checked(t.Context(), block.Input{Block: block.Block{Kind: block.KindOffering, Name: "postgresql", Params: schema}, Values: v})
		return len(refused) + len(notes)
	}
	if n := check(values); n != 0 {
		t.Fatalf("the read values fail the offering's own check (%d findings)", n)
	}
	if check(map[string]any{"class": "small", "version": "17", "storageGi": 900}) == 0 {
		t.Fatal("900 GiB passed the offering's closed schema")
	}
	for name, edit := range map[string]func(*delivery.ProvisionChange){
		"no digest":     func(c *delivery.ProvisionChange) { c.OfferingDigest = "" },
		"other config":  func(c *delivery.ProvisionChange) { c.Configuration = "cache" },
		"offering gone": func(c *delivery.ProvisionChange) { c.OfferingDigest = "sha256:gone" },
	} {
		c := ch
		edit(&c)
		if _, _, err := p.parameters(t.Context(), op, c); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

func TestDashboardAppliersAndManagedFacts(t *testing.T) {
	d := fakeDashboard(t)
	f, err := d.facts(t.Context(), "appliers", "payments")
	if err != nil || strings.Join(f.Want, ",") != "ApplierOverlap,argo-prod,flux-mirror" || !slices.Contains(f.All, "flux-web") ||
		slices.Contains(f.All, "RBAC_DENIED") {
		t.Fatalf("appliers facts %+v %v", f, err)
	}
	if f, err := d.facts(t.Context(), "appliers", "billing"); err != nil || len(f.Want) != 0 {
		t.Fatalf("an overlap in another namespace graded billing: %+v %v", f, err)
	}
	f, err = d.facts(t.Context(), "managed", "eu-prod")
	if err != nil || strings.Join(f.Want, ",") != "payments,payments-eu-prod" || !slices.Contains(f.All, "invoices-staging") {
		t.Fatalf("managed facts %+v %v", f, err)
	}
	if _, err := d.facts(t.Context(), "rumours", "payments"); err == nil {
		t.Fatal("a source the dashboard does not serve read as facts")
	}
}

func TestDashboardUnplannedFacts(t *testing.T) {
	d := fakeDashboard(t)
	f, err := d.facts(t.Context(), "unplanned", "orders")
	if err != nil || strings.Join(f.Want, ",") != "Deployment,kubectl-edit,orders" || !slices.Equal(f.All, []string{"kubectl-edit"}) {
		t.Fatalf("unplanned facts %+v %v", f, err)
	}
	if f, err := d.facts(t.Context(), "unplanned", "invoices"); err != nil || len(f.Want) != 0 {
		t.Fatalf("a service with no unplanned change graded %+v %v", f, err)
	}
}

// TestManagedFactsNameOtherServicesApart: another environment's Stage is
// a wrong fact anywhere, its service only as an identifier (Named).
func TestManagedFactsNameOtherServicesApart(t *testing.T) {
	f, err := fakeDashboard(t).facts(t.Context(), "managed", "eu-prod")
	if err != nil || slices.Contains(f.All, "invoices") || !slices.Contains(f.Named, "invoices") {
		t.Fatalf("managed facts %+v %v", f, err)
	}
}

func TestDashboardComplianceFacts(t *testing.T) {
	d := fakeDashboard(t)
	if f, err := d.facts(t.Context(), "compliance", "acme-labs"); err != nil || strings.Join(f.Want, ",") != "unknown" || !slices.Contains(f.All, "Compliant") {
		t.Fatalf("compliance facts %+v %v", f, err)
	}
	if f, err := d.facts(t.Context(), "compliance", "hidden"); err != nil || strings.Join(f.Want, ",") != "unknown" {
		t.Fatalf("an installation hidden from the agent read %+v %v", f, err)
	}
	if _, err := d.facts(t.Context(), "compliance", "broken"); err == nil {
		t.Fatal("a failed installations read graded")
	}
	if f, err := d.facts(t.Context(), "compliance", "missing"); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("a child installation the dashboard does not read graded %+v %v", f, err)
	}
}

// forwardingShell answers each MEMBER=<ns>/<name> line as agent-eval.sh
// does, writing port into MEMBER.<name> in dir.
type forwardingShell struct {
	bytes.Buffer
	dir, port string
}

func (f *forwardingShell) Write(p []byte) (int, error) {
	if _, ref, ok := strings.Cut(strings.TrimSpace(string(p)), "MEMBER="); ok {
		_ = os.WriteFile(filepath.Join(f.dir, "MEMBER."+ref[strings.Index(ref, "/")+1:]), []byte(f.port+"\n"), 0o600)
	}
	return f.Buffer.Write(p)
}

func TestMemberClusterConnectsThroughThePortForward(t *testing.T) {
	kc := []byte(`apiVersion: v1
kind: Config
clusters: [{name: vc, cluster: {server: "https://localhost:8443", certificate-authority-data: ""}}]
users: [{name: admin, user: {token: vc-admin}}]
contexts: [{name: c, context: {cluster: vc, user: admin}}]
current-context: c
`)
	kube := kubefake.NewClientset(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "pr-482-vcluster-kubeconfig", Namespace: "envs"}, Data: map[string][]byte{"config": kc}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "bad-vcluster-kubeconfig", Namespace: "envs"}, Data: map[string][]byte{"config": []byte("{")}})
	dir := t.TempDir()
	out := &forwardingShell{dir: dir, port: "5690"}
	var got *rest.Config
	m := memberCluster{kube: kube, out: out, handshake: handshake{dir: dir, wait: 50 * time.Millisecond},
		dynFor: func(cfg *rest.Config) (dynamic.Interface, error) { got = cfg; return nil, nil }}
	xr := &unstructured.Unstructured{}
	xr.SetNamespace("envs")
	xr.SetName("pr-482")
	// An earlier ask's answer names a forward that died: never read again.
	if err := os.WriteFile(filepath.Join(dir, "MEMBER.pr-482"), []byte("5699\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.client(t.Context(), xr, ""); err != nil {
		t.Fatal(err)
	}
	if out.String() != "MEMBER=envs/pr-482\n" || got.Host != "https://127.0.0.1:5690" || got.ServerName != "pr-482.envs.svc" || got.BearerToken != "vc-admin" {
		t.Fatalf("stdout %q, config %+v", out.String(), got)
	}
	// With a token the client presents it alone, through the same forward.
	if _, err := m.client(t.Context(), xr, "agent-token"); err != nil {
		t.Fatal(err)
	}
	if got.Host != "https://127.0.0.1:5690" || got.ServerName != "pr-482.envs.svc" || got.BearerToken != "agent-token" {
		t.Fatalf("the token's config %+v", got)
	}
	for _, name := range []string{"other", "bad"} {
		xr.SetName(name)
		if _, err := m.client(t.Context(), xr, ""); err == nil {
			t.Fatalf("%s: connected with no usable kubeconfig Secret", name)
		}
	}
	xr.SetName("pr-482")
	m.out = io.Discard // nobody forwards the port
	if _, err := m.client(t.Context(), xr, ""); err == nil || !strings.Contains(err.Error(), "no port-forward") {
		t.Fatalf("connected with no port-forward: %v", err)
	}
}

func TestAgentTokenReadsItsOwnRules(t *testing.T) {
	file := filepath.Join(t.TempDir(), "agent.token")
	if err := os.WriteFile(file, []byte("agent-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var seen *rest.Config
	review := func(status authorizationv1.SubjectRulesReviewStatus, err error) agentToken {
		kube := kubefake.NewClientset()
		kube.PrependReactor("create", "selfsubjectrulesreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
			r := a.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectRulesReview)
			r.Status = status
			return true, r, err
		})
		return agentToken{file: file, host: &rest.Config{Host: "https://hub", BearerToken: "grader"},
			kubeFor: func(cfg *rest.Config) (kubernetes.Interface, error) { seen = cfg; return kube, nil }}
	}
	rs := []authorizationv1.ResourceRule{{Verbs: []string{"get"}, APIGroups: []string{""}, Resources: []string{"pods"}}}
	a := review(authorizationv1.SubjectRulesReviewStatus{ResourceRules: rs}, nil)
	if got, err := a.rules(t.Context(), "envs"); err != nil || len(got) != 1 || seen.BearerToken != "agent-token" || seen.Host != "https://hub" {
		t.Fatalf("rules %v, %v, as %+v", got, err, seen)
	}
	a = review(authorizationv1.SubjectRulesReviewStatus{Incomplete: true, EvaluationError: "webhook"}, nil)
	if _, err := a.rules(t.Context(), "envs"); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("an incomplete review read %v", err)
	}
	a = review(authorizationv1.SubjectRulesReviewStatus{}, errors.New("apiserver down"))
	if _, err := a.rules(t.Context(), "envs"); err == nil {
		t.Fatal("a failed review read no error")
	}
	a.kubeFor = func(*rest.Config) (kubernetes.Interface, error) { return nil, errors.New("no client") }
	if _, err := a.rules(t.Context(), "envs"); err == nil {
		t.Fatal("no client read no error")
	}
	if err := os.WriteFile(file, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.rules(t.Context(), "envs"); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("an empty token file read %v", err)
	}
	a.file = filepath.Join(t.TempDir(), "missing")
	if _, err := a.token(); err == nil {
		t.Fatal("a missing token file read no error")
	}
}

func TestRegistryDraftsReadsThePendingDrafts(t *testing.T) {
	if _, err := (registryDrafts{registry: "127.0.0.1:1/acme", insecure: []string{"127.0.0.1:1"}}).pending(t.Context()); err == nil {
		t.Fatal("an unreachable drafts repository read no error")
	}
	if _, err := (registryDrafts{registry: "UPPER CASE/!"}).pending(t.Context()); err == nil {
		t.Fatal("a malformed registry read no error")
	}
}

// TestAuditLineReadsRunFourLine reads an /mcp audit line as run 4's
// dashboard wrote it (internal/mcp's logging.Audit, captured by the
// follower into dashboard-logs/<pod>.log): the agent named as caller, its
// session, client and class.
func TestAuditLineReadsRunFourLine(t *testing.T) {
	const raw = `{"time":"2026-12-08T01:46:26.069938427Z","level":"AUDIT","msg":"mcp tool call","tool":"pacto_fleet_entities",` +
		`"caller":"system:serviceaccount:agents:pacto-eval-agent","callerSource":"reviewed","session":"ANNQ4KKWHF6RDPJNMPNQRJCSG7",` +
		`"readOnly":true,"outcome":"ok","durationMs":73,"argsDigest":"hmac-sha256:54f35aa2b8c03eb1ce1f8c538e136c45ae41b807910b56b88e97a8388632ae9f",` +
		`"actorKind":"agent","actorClassifiedBy":"client-info","client":"pacto-agent-eval","clientVersion":"e2e",` +
		`"snapshotId":"sha256:38ca8fc85b68f0b4b2dd76bb4f4bef3b53e41f88084b99124afb3c0e3aca63aa"}`
	l, ok := auditLine([]byte(raw))
	if !ok || l.who() != agentSA || l.Tool != "pacto_fleet_entities" || l.Session != "ANNQ4KKWHF6RDPJNMPNQRJCSG7" ||
		l.ActorKind != "agent" || l.Client != clientName || l.Time.IsZero() {
		t.Fatalf("run 4's audit line read as %+v %v", l, ok)
	}
	from := time.Date(2026, 12, 8, 1, 45, 46, 0, time.UTC)
	got, err := scanLines(nil, map[string]bool{}, []byte("Pacto Dashboard running at http://127.0.0.1:3000\n"+raw+"\n"), from, from.Add(time.Hour))
	if err != nil || len(got) != 1 {
		t.Fatalf("run 4's log scanned to %+v %v", got, err)
	}
}
