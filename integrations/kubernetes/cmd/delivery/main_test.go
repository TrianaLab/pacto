package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/managerx"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestManagerSettings (452-R1, operator-05) pins what the promoter and the
// recorder ask of their managers.
func TestManagerSettings(t *testing.T) {
	m := managerx.Metrics{Addr: ":8080"}
	s := managerSettings(m, ":8081", true, "pacto-delivery-promoter", 50, 100, nil)
	if s.Scheme == nil || s.Metrics != m || s.ProbeAddr != ":8081" || !s.LeaderElect ||
		s.LeaderElectionID != "pacto-delivery-promoter" || s.QPS != 50 || s.Burst != 100 {
		t.Fatalf("settings %+v", s)
	}
	if !s.Scheme.IsGroupRegistered("delivery.pacto.trianalab.io") {
		t.Fatal("the delivery kinds are not in the scheme")
	}
}

// TestRunPromoterRefusesBadFlags: the promoter refuses a malformed
// --linked-configmap, appliers without a deployer role and an unreadable
// --environment-offerings before it reaches the cluster.
func TestRunPromoterRefusesBadFlags(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"linked": {[]string{"--linked-configmap=nameonly"}, `"nameonly" is not namespace/name`},
		"appliers": {[]string{"--environment-create-appliers"},
			"--environment-create-appliers needs --environment-deployer-role"},
		"offerings": {[]string{"--environment-offerings=" + t.TempDir() + "/absent.yaml"}, "absent.yaml"},
		"remote evidence": {
			[]string{"--remote-evidence-url=https://hub.example.io"}, "--remote-evidence-url needs --evidence-trust",
		},
	} {
		if err := runPromoter(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}

// TestPeerTrustNamesTheFlag: an unreadable pin signer or record trust config
// fails naming its flag.
func TestPeerTrustNamesTheFlag(t *testing.T) {
	absent := t.TempDir() + "/absent.yaml"
	if _, _, err := peerTrust(absent, ""); err == nil || !strings.HasPrefix(err.Error(), "--pin-signer-config: ") {
		t.Errorf("pin signer: %v", err)
	}
	if _, _, err := peerTrust("", absent); err == nil || !strings.HasPrefix(err.Error(), "--record-trust-config: ") {
		t.Errorf("record trust: %v", err)
	}
	if signer, rule, err := peerTrust("", ""); signer != nil || rule != nil || err != nil {
		t.Errorf("none named: %v %v %v", signer, rule, err)
	}
}

// TestReadOwnerPolicy: the promoter reads the mounted owner policy as the
// operator does; none named, or one that does not read, is no policy.
func TestReadOwnerPolicy(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "policy.json"), filepath.Join(dir, "bad.json")
	policy := `{"teams":{"payments":[{"name":"bob","issuer":"https://accounts.google.com","subject":"^bob@acme\\.com$"}]}}`
	if err := os.WriteFile(good, []byte(policy), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte(`{"unknown":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := readOwnerPolicy(good); p == nil || len(p.Teams["payments"]) != 1 {
		t.Fatalf("the mounted policy: %+v", p)
	}
	if readOwnerPolicy("") != nil || readOwnerPolicy(bad) != nil {
		t.Fatal("none named or unreadable must be no policy")
	}
}

// TestUnscopedPublishersWarns: with publisher rules and no team mapped to
// its source repositories the promoter warns at start, naming the missing
// mapping; with a mapping, or with no publisher rule, it does not.
func TestUnscopedPublishersWarns(t *testing.T) {
	if why := unscopedPublishers(true, nil); !strings.Contains(why, "declare.teamSourceRepositories") {
		t.Fatalf("no owner policy: %q", why)
	}
	if why := unscopedPublishers(true, &core.OwnerPolicy{TeamRepositories: map[string][]string{"t": {"r/*"}}}); why == "" {
		t.Fatal("no team source repositories must warn")
	}
	mapped := &core.OwnerPolicy{TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", ID: "301", Ref: "refs/heads/main"}}}, SourceOwnerID: "1001"}
	if unscopedPublishers(true, mapped) != "" || unscopedPublishers(false, nil) != "" {
		t.Fatal("a mapped policy, or no publisher rule, must not warn")
	}
}

// startedManager records the context the promoter starts its manager with.
type startedManager struct {
	manager.Manager
	ctx context.Context
}

func (m *startedManager) Add(manager.Runnable) error                   { return nil }
func (m *startedManager) AddReadyzCheck(string, healthz.Checker) error { return nil }
func (m *startedManager) Start(ctx context.Context) error              { m.ctx = ctx; return nil }
func (m *startedManager) GetAPIReader() client.Reader                  { return nil }
func (m *startedManager) GetClient() client.Client                     { return nil }

// TestPromoterLogsCauses (sec-c p12 fixI): every reconcile runs on a
// context that keeps a failed call's error out of the Stage and Operation
// status remote callers read, logging it instead; a gate verdict keeps it
// in its cause.
func TestPromoterLogsCauses(t *testing.T) {
	m := &startedManager{}
	if err := startPromoter(m, "promoter"); err != nil {
		t.Fatal(err)
	}
	err := errors.New("dial tcp 10.0.0.1:443: connect: connection refused")
	if got := refusal.Cause(m.ctx, err); got != refusal.CauseLogged {
		t.Fatalf("a failed call in the promoter reads %q", got)
	}
}

// TestEvidenceReader: this cluster's servers are read by their projection,
// another cluster's verified here under the trust, which an unreadable one
// reads nothing of, saying why; both read together.
func TestEvidenceReader(t *testing.T) {
	if evidenceReader(nil, nil, "", nil) != nil {
		t.Fatal("no url reads reports")
	}
	targets := `{"schemaVersion":"` + evidenceingest.TargetsSchemaVersion +
		`","generatedAt":"2026-12-18T00:00:00Z","health":{"status":"ready"},"truncated":false,"targets":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == evidenceingest.TargetsPath {
			_, _ = rw.Write([]byte(targets))
			return
		}
		_, _ = rw.Write([]byte(`{"health":{"status":"ready"},"truncated":false,"envelopes":[]}`))
	}))
	defer srv.Close()
	pub, _, _ := ed25519.GenerateKey(nil)
	trust := t.TempDir()
	key := []byte(base64.StdEncoding.EncodeToString(pub))
	if err := os.WriteFile(filepath.Join(trust, "hub.pub"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, read := range map[string]func(context.Context) ([]fleet.RawProvisioning, string){
		"own": evidenceReader([]string{srv.URL}, nil, "", nil), "remote": evidenceReader(nil, []string{srv.URL}, trust, nil),
		"both": evidenceReader([]string{srv.URL}, []string{srv.URL}, trust, nil),
	} {
		if raws, why := read(t.Context()); raws != nil || why != "" {
			t.Errorf("%s: %+v %q", name, raws, why)
		}
	}
	absent := evidenceReader([]string{srv.URL}, []string{srv.URL}, filepath.Join(t.TempDir(), "absent"), nil)
	_, why := absent(t.Context())
	if !strings.Contains(why, "evidence trust could not be read") || strings.HasPrefix(why, ";") {
		t.Fatalf("absent trust: %q", why)
	}
	if _, err := (ociContracts{oci.NewClient(nil)}).Resolve(t.Context(), "oci://::"); err == nil {
		t.Fatal("a bad ref resolved")
	}
}
