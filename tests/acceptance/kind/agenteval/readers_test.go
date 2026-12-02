package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/evidenceoci"
	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
	rrregistry "github.com/trianalab/pacto/v4/pkg/runrecord/registry"
	"github.com/trianalab/pacto/v4/pkg/validation"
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
	if ok, err := (ociEvidence{}).provisioned(ctx, revision("team-a/bare")); err != nil || ok {
		t.Fatalf("a revision with no evidence read %v %v", ok, err)
	}
	if _, err := (ociEvidence{}).provisioned(ctx, "oci://"+host+"/team-a/missing@sha256:"+strings.Repeat("2", 64)); err == nil {
		t.Fatal("a missing revision read as no evidence")
	}
}

func TestDashboardReaderUsesGraderToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer grader-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/fleet/attention":
			_, _ = w.Write([]byte(`{"truncated": false, "items": [
			  {"entity": {"kind": "service", "key": "reports"}, "service": "reports", "code": "OUT_OF_RANGE"},
			  {"entity": {"kind": "service", "key": "billing"}, "service": "billing", "code": "STALE"}]}`))
		case "/api/fleet/clusters":
			_, _ = w.Write([]byte(`{"clusters": [{"uid": "u1", "name": "invoices-pr-482", "state": "approved"}, {"uid": "u2", "name": "other", "state": "pending"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	d := dashboardAPI{base: srv.URL, token: "grader-token", http: srv.Client()}
	f, err := d.facts(t.Context(), "attention", "reports")
	if err != nil || strings.Join(f.Want, ",") != "OUT_OF_RANGE,reports" || len(f.All) != 4 {
		t.Fatalf("attention facts %+v %v", f, err)
	}
	if st, err := d.environment(t.Context(), "invoices-pr-482", "invoices"); err != nil || !st.Member {
		t.Fatalf("an approved member read %+v %v", st, err)
	}
	if st, err := d.environment(t.Context(), "other", "invoices"); err != nil || st.Member {
		t.Fatalf("a pending cluster read %+v %v", st, err)
	}
	if _, err := d.facts(t.Context(), "touched", "eu-prod"); err == nil {
		t.Fatal("a source the dashboard does not serve read as facts")
	}
	d.token = "agent-token"
	if _, err := d.facts(t.Context(), "attention", "reports"); err == nil {
		t.Fatal("a read with another token passed")
	}
}

func TestLogReaderReadsDashboardPods(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
				`{"time":"2026-12-02T10:01:01Z","level":"INFO","msg":"served","path":"/mcp"}` + "\n" +
				`{"time":"2026-12-02T11:00:00Z","level":"INFO","msg":"mcp tool call","tool":"pacto_impact","caller":"later"}` + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	kube, err := kubernetes.NewForConfig(&rest.Config{Host: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	p := podLogs{kube: kube, namespace: "pacto-operator-system", selector: "app.kubernetes.io/component=dashboard", container: "dashboard"}
	lines, err := p.mcpLines(t.Context(), t0, t0.Add(10*time.Minute))
	if err != nil || len(lines) != 1 || lines[0].Caller != agentSA || lines[0].ActorKind != "agent" || lines[0].Client != clientName {
		t.Fatalf("mcp lines %+v %v", lines, err)
	}
	p.namespace = "empty"
	if _, err := p.mcpLines(t.Context(), t0, t0.Add(10*time.Minute)); err == nil {
		t.Fatal("no dashboard pod read as no lines")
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
