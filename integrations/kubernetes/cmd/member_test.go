package main

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/base64"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/adapterworkload"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/controller"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/dashboard"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/inferredpublish"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installkey"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/member"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/offeringpublish"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/targetsnapshot"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
)

// fakeManager is the slice of ctrl.Manager the installation wiring uses.
type fakeManager struct {
	ctrl.Manager
	c     client.Client
	added []manager.Runnable
}

func newFakeManager() *fakeManager {
	return &fakeManager{c: fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).Build()}
}

func (m *fakeManager) Add(r manager.Runnable) error { m.added = append(m.added, r); return nil }
func (m *fakeManager) GetClient() client.Client     { return m.c }
func (m *fakeManager) GetAPIReader() client.Reader  { return m.c }
func (m *fakeManager) GetConfig() *rest.Config {
	return &rest.Config{Host: "https://member.example:6443"}
}
func (m *fakeManager) GetScheme() *runtime.Scheme { return clientgoscheme.Scheme }

func (m *fakeManager) has(match func(manager.Runnable) bool) bool {
	return slices.ContainsFunc(m.added, match)
}

func isLink(r manager.Runnable) bool { _, ok := r.(*member.Link); return ok }

func isInferred(r manager.Runnable) bool { _, ok := r.(*inferredpublish.InferredPublisher); return ok }

func isOfferings(r manager.Runnable) bool { _, ok := r.(*offeringpublish.Publisher); return ok }

var testIdent = kubecluster.Identity{ID: "uid-1", Name: "eu-prod"}

// TestAddTargetSnapshotMLDSAKey: --installation-key-algorithm mlDsa65
// makes the installation key post-quantum, and the snapshot key the
// installation advertises is that key (sec-c SEC-C-095).
func TestAddTargetSnapshotMLDSAKey(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	inst := &detect.Installation{}
	o := &options{registry: "registry.example/acme", installKeyAlgorithm: "mlDsa65"}
	key, _, err := addTargetSnapshot(newFakeManager(), o, "pacto", testIdent, nil, nil, inst, nil, nil, nil)
	ml, ok := key.(*mldsa.PrivateKey)
	if err != nil || !ok || ml.PublicKey().Parameters() != mldsa.MLDSA65() {
		t.Fatalf("addTargetSnapshot = %T, %v; want an ML-DSA-65 installation key", key, err)
	}
	der, _ := base64.StdEncoding.DecodeString(inst.SnapshotKey)
	if pub, err := x509.ParsePKIXPublicKey(der); err != nil || !ml.PublicKey().Equal(pub) {
		t.Fatalf("advertised snapshot key = %v, %v", pub, err)
	}
	o.installKeyAlgorithm = "rsa"
	_, _, err = addTargetSnapshot(newFakeManager(), o, "pacto", testIdent, nil, nil, &detect.Installation{}, nil, nil, nil)
	if err == nil {
		t.Fatal("an unknown installation key algorithm started the target snapshot")
	}
}

func TestAddTargetSnapshotReturnsKey(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	m := newFakeManager()
	inst := &detect.Installation{}
	o := &options{registry: "registry.example/acme"}
	key, _, err := addTargetSnapshot(m, o, "pacto", testIdent, nil, nil, inst, nil, nil, nil)
	if _, ok := key.(ed25519.PrivateKey); err != nil || !ok {
		t.Fatalf("addTargetSnapshot = %T, %v; want the Ed25519 installation key", key, err)
	}
	if !m.has(isInferred) || inst.SnapshotKeyID == "" {
		t.Fatal("a registry install publishes inferred contracts and advertises the snapshot key")
	}
	o = &options{crossplaneOfferings: true}
	inst = &detect.Installation{}
	key, offerings, err := addTargetSnapshot(newFakeManager(), o, "pacto", testIdent, nil, nil, inst, nil, nil, nil)
	if key != nil || offerings != nil || err != nil {
		t.Fatalf("addTargetSnapshot without --registry = %v, %v; want no key", key, err)
	}
}

func TestMemberDoesNotPublishInferred(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	m := newFakeManager()
	o := &options{registry: "registry.example/acme", hubURL: "https://pacto.acme.dev", profile: "govern"}
	if _, _, err := addPublishers(m, o, "pacto", testIdent, nil, nil, nil, &controller.PactoReconciler{}); err != nil {
		t.Fatal(err)
	}
	if m.has(isInferred) || !m.has(isLink) {
		t.Fatalf("a member adds its link and publishes no inferred contracts: %T", m.added)
	}
}

func TestAddMemberNoopWithoutHubURL(t *testing.T) {
	m := newFakeManager()
	if err := addMember(m, &options{registry: "registry.example/acme"}, testIdent, nil); err != nil || len(m.added) != 0 {
		t.Fatalf("addMember without --hub-url = %v, %d runnables; want a no-op", err, len(m.added))
	}
}

func TestHubURLNeedsRegistry(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	err := addMember(newFakeManager(), &options{hubURL: "https://pacto.acme.dev"}, testIdent, key)
	if err == nil || !strings.Contains(err.Error(), "--registry") {
		t.Fatalf("addMember without --registry = %v; want refused", err)
	}
	err = addMember(newFakeManager(), &options{hubURL: "http://pacto.acme.dev", registry: "r.example/a"}, testIdent, key)
	if err == nil || !strings.Contains(err.Error(), "--hub-url") {
		t.Fatalf("addMember with an http URL = %v; want refused", err)
	}
	o := &options{hubURL: "https://pacto.acme.dev", registry: "r.example/a"}
	err = addMember(newFakeManager(), o, kubecluster.Identity{}, key)
	if err == nil || !strings.Contains(err.Error(), "cluster id") {
		t.Fatalf("addMember without a cluster id = %v; want refused", err)
	}
}

// Detection writes the evidence and recorder rows only under profile platform.
func TestIDPPiecesOnlyUnderIDP(t *testing.T) {
	if idpPieces(&detect.Installation{Profile: []string{"govern"}}, nil, false, "", nil, namespaceGuard{}) != nil {
		t.Fatal("pieces outside platform")
	}
	got := idpPieces(&detect.Installation{Profile: []string{"platform"}}, nil, true, "no-signer", nil,
		namespaceGuard{})(context.Background())
	if len(got) != 2 ||
		got[0].Kind != "evidence" || got[0].Value != "on" ||
		got[1].Kind != "recorder" || got[1].Value != "off" {
		t.Fatalf("pieces %+v", got)
	}
}

func TestIdpPiecesListsProvisioner(t *testing.T) {
	got := idpPieces(&detect.Installation{Profile: []string{"platform"}}, nil, true, "on", &adapterworkload.Adapter{},
		namespaceGuard{})(context.Background())
	if len(got) != 3 || got[2].Kind != fleet.ProviderProvisioner || got[2].Completeness != detect.Unknown {
		t.Fatalf("pieces %+v", got)
	}
}

// The namespace guard row follows the provisioner when the chart passed its
// state; a chart state other than on reads nothing.
func TestIdpPiecesListsNamespaceGuard(t *testing.T) {
	got := idpPieces(&detect.Installation{Profile: []string{"platform"}}, nil, true, "on", &adapterworkload.Adapter{},
		namespaceGuard{state: "adapter-disabled"})(context.Background())
	if len(got) != 4 || got[3].Kind != "namespace-guard" || got[3].Value != "off" || got[3].Source != "chart values" {
		t.Fatalf("pieces %+v", got)
	}
}

func TestProvisionerOffWhy(t *testing.T) {
	off := detect.ProvisionerPiece("off", "the Evidence Server is off", nil, detect.Complete, "")
	on := detect.ProvisionerPiece("on", "runs", nil, detect.Complete, "")
	if got := provisionerOffWhy([]detect.Entry{detect.RecorderPiece("on"), off}); got != "the Evidence Server is off" {
		t.Errorf("off: %q", got)
	}
	if got := provisionerOffWhy([]detect.Entry{on}); got != "" {
		t.Errorf("on: %q", got)
	}
	if got := provisionerOffWhy(nil); got != "" {
		t.Errorf("none: %q", got)
	}
}

func TestNewAdapterNeedsItsFlags(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "")
	if a, err := newAdapter(nil, &options{}); a != nil || err != nil {
		t.Fatalf("off with no fullname: %v %v", a, err)
	}
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto")
	if a, err := newAdapter(nil, &options{}); err != nil || a == nil || !a.Off || a.Name() != "pacto-crossplane-adapter" {
		t.Fatalf("off: %+v %v", a, err)
	}
	for _, o := range []adapterOptions{
		{auto: true},
		{auto: true, image: "ghcr.io/x/d:latest", records: "r", trust: "ns/n"},
		{auto: true, image: "ghcr.io/x/d:1", records: "r", trust: "ns/n", resources: component.Resources{CPURequest: "x"}},
	} {
		if _, err := newAdapter(nil, &options{adapter: o}); err == nil {
			t.Errorf("%+v: accepted", o)
		}
	}
}

// TestChartVersionFlagAdvertised: --chart-version reaches the installation
// block detection advertises, the version a generated member install pins.
func TestChartVersionFlagAdvertised(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if err := fs.Parse([]string{"--chart-version=0.42.0", "--profile=default"}); err != nil {
		t.Fatal(err)
	}
	inst, _, err := addPublishers(newFakeManager(), o, "pacto", testIdent, nil, nil, nil, &controller.PactoReconciler{})
	if err != nil || inst.ChartVersion != "0.42.0" {
		t.Fatalf("installation = %+v, %v", inst, err)
	}
}

// TestClusterInventoryFlagsParse: the inventory flags parse into the
// Detector's config, and a namespace that is not a DNS label stops the
// operator at start.
func TestClusterInventoryFlagsParse(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if err := fs.Parse([]string{"--cluster-inventory", "--cluster-inventory-namespaces=argocd,flux-system"}); err != nil {
		t.Fatal(err)
	}
	if !o.inventory.Enabled || !slices.Equal(o.inventory.SecretNamespaces, []string{"argocd", "flux-system"}) {
		t.Fatalf("inventory = %+v", o.inventory)
	}
	fs = flag.NewFlagSet("t", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bindFlags(fs, &options{})
	err := fs.Parse([]string{"--cluster-inventory-namespaces=argocd,Flux_System"})
	if err == nil || !strings.Contains(err.Error(), `"Flux_System" is not a namespace name`) {
		t.Fatalf("a bad namespace = %v", err)
	}
}

const testReg = "registry.example/acme"

func TestAddTargetSnapshotRunsOfferings(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	for _, tc := range []struct {
		name string
		o    options
		want bool
	}{
		{"on", options{registry: testReg, crossplaneOfferings: true}, true},
		{"member", options{registry: testReg, crossplaneOfferings: true, hubURL: "https://pacto.acme.dev"}, true},
		{"off", options{registry: testReg}, false},
		{"scoped", options{registry: testReg, crossplaneOfferings: true, namespaces: []string{"team-a"}}, false},
	} {
		m := newFakeManager()
		_, offerings, err := addTargetSnapshot(m, &tc.o, "pacto", testIdent, nil, nil, &detect.Installation{}, nil, nil, nil)
		if err != nil || m.has(isOfferings) != tc.want || (offerings != nil) != tc.want {
			t.Fatalf("%s: offerings = %v, added %T, err %v", tc.name, offerings != nil, m.added, err)
		}
		if tc.want && offerings().Repository != "registry.example/acme/pacto-inferred/crossplane-uid-1/services" {
			t.Fatalf("%s: advertisement = %+v", tc.name, offerings())
		}
	}
}

// TestPublisherJoinRequestsFollowIntake: the target publisher asks the
// running intake what its join block says about requests, and nothing runs
// or answers while --member-requests is off.
func TestPublisherJoinRequestsFollowIntake(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	for _, on := range []bool{false, true} {
		m := newFakeManager()
		o := &options{registry: "registry.example/acme", profile: "govern", memberRequests: on,
			deliveryPolicyConfigMap: "pacto-delivery/pacto-delivery-identities"}
		if _, _, err := addPublishers(m, o, "pacto", testIdent, nil, nil, nil, &controller.PactoReconciler{}); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(m.added, func(r manager.Runnable) bool {
			_, ok := r.(*targetsnapshot.TargetPublisher)
			return ok
		})
		if i < 0 || m.has(isIntake) != on {
			t.Fatalf("member requests %v: want the publisher and an intake only when on, got %T", on, m.added)
		}
		if pub := m.added[i].(*targetsnapshot.TargetPublisher); pub.Requests == nil || pub.Requests() != nil {
			t.Fatalf("member requests %v: the publisher asks the intake, which answers nothing before it read a policy", on)
		}
	}
}

// TestInferredReadsDetectorInProcess: the inferred publisher reads the
// detector's last Result through lastDetected, never the ConfigMap.
func TestInferredReadsDetectorInProcess(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	res := &detect.Result{Cluster: "uid-1"}
	lastDetected = func() *detect.Result { return res }
	t.Cleanup(func() { lastDetected = nil })
	m := newFakeManager()
	o := &options{registry: "registry.example/acme"}
	_, _, err := addTargetSnapshot(m, o, "pacto", testIdent, nil, nil, &detect.Installation{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(m.added, isInferred)
	if p := m.added[i].(*inferredpublish.InferredPublisher); p.Detected == nil || p.Detected() != res {
		t.Fatal("the inferred publisher does not read the detector's last Result")
	}
}

func isIntake(r manager.Runnable) bool { _, ok := r.(*member.Intake); return ok }

func TestAddIntakeRefusals(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	cases := map[string]struct {
		o    options
		key  crypto.Signer
		want string
	}{
		"no registry key": {options{memberRequests: true}, nil, "needs --registry"},
		"no policy map": {options{memberRequests: true, registry: "registry.example/acme"}, key,
			"--delivery-policy-configmap"},
		"bad registry name": {options{memberRequests: true, registry: "Not A Registry", deliveryPolicyConfigMap: "a/b"}, key,
			"member request repository"},
	}
	for name, tc := range cases {
		in, err := addIntake(newFakeManager(), &tc.o, testIdent, tc.key, nil, nil)
		if in != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: addIntake = %v, %v; want an error naming %q", name, in, err, tc.want)
		}
	}
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	o := &options{registry: "registry.example/acme", profile: "govern", memberRequests: true}
	_, _, err := addPublishers(newFakeManager(), o, "pacto", testIdent, nil, nil, nil, &controller.PactoReconciler{})
	if err == nil {
		t.Fatal("an intake that cannot start stops the operator")
	}
}

func TestDashboardCheckpointsEnsuresItsOwnKey(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	m := newFakeManager()
	var cfg dashboard.Config
	err := dashboardCheckpoints(m, &options{registry: "registry.example/acme/", enableDashboard: true}, "pacto", &cfg)
	if err != nil || cfg.AuditCheckpoints != "registry.example/acme/pacto-audit-index" ||
		cfg.AuditCheckpointKeySecret != "pacto-operator-audit-index-key" {
		t.Fatalf("dashboardCheckpoints = %+v %v", cfg, err)
	}
	if _, err := installkey.Read(t.Context(), m.GetAPIReader(), "pacto", cfg.AuditCheckpointKeySecret); err != nil {
		t.Fatalf("the checkpoint key Secret: %v", err)
	}
	for _, o := range []*options{{registry: "registry.example/acme"}, {enableDashboard: true}} {
		var cfg dashboard.Config
		if err := dashboardCheckpoints(newFakeManager(), o, "pacto", &cfg); cfg.AuditCheckpoints != "" || err != nil {
			t.Fatalf("%+v: %+v %v", o, cfg, err)
		}
	}
	on := &options{registry: "r.io/a", enableDashboard: true}
	if err := dashboardCheckpoints(newFakeManager(), on, "", &dashboard.Config{}); err == nil {
		t.Fatal("a key Secret outside a namespace was accepted")
	}
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "")
	cfg = dashboard.Config{}
	_ = dashboardCheckpoints(newFakeManager(), on, "pacto", &cfg)
	if cfg.AuditCheckpoints != "" {
		t.Fatal("no Deployment name, no key Secret")
	}
}

// TestIntakeWakesTargetPublisher: the intake signals the channel the target
// publisher wakes on, so a new approver issuer reaches the join block before
// the next snapshot interval.
func TestIntakeWakesTargetPublisher(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	m := newFakeManager()
	o := &options{registry: "registry.example/acme", profile: "govern", memberRequests: true,
		deliveryPolicyConfigMap: "pacto/policy"}
	if _, _, err := addPublishers(m, o, "pacto", testIdent, nil, nil, nil, &controller.PactoReconciler{}); err != nil {
		t.Fatal(err)
	}
	in := m.added[slices.IndexFunc(m.added, isIntake)].(*member.Intake)
	pub := m.added[slices.IndexFunc(m.added, func(r manager.Runnable) bool {
		_, ok := r.(*targetsnapshot.TargetPublisher)
		return ok
	})].(*targetsnapshot.TargetPublisher)
	in.IssuersChanged <- struct{}{}
	select {
	case <-pub.Wake:
	default:
		t.Fatal("the intake's signal does not wake the target publisher")
	}
}

// TestMemberBaselineFromFlags: the member baseline holds the hub URL and CA
// ConfigMap the flags name, the registry, chart version and publisher trust,
// the policy signers' public keys and the pull Secret's name only.
func TestMemberBaselineFromFlags(t *testing.T) {
	signers := filepath.Join(t.TempDir(), "policy-signers.yaml")
	if err := os.WriteFile(signers, []byte("keys: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if err := fs.Parse([]string{"--hub-public-url=https://pacto.acme.example", "--hub-public-ca-configmap=hub-ca",
		"--registry=ghcr.io/acme", "--chart-version=7.0.0", "--registry-pull-secret=pacto-system/regcreds",
		"--publishers-registry=ghcr.io/acme", "--publishers-policy=ghcr.io/acme/policy:current",
		"--publishers-policy-signers=" + signers, "--trusted-root=/etc/root.json",
		"--hub-evidence-url=http://evidence.acme.example:8686",
		"--hub-evidence-trust-secret=hub-evidence-trust"}); err != nil {
		t.Fatal(err)
	}
	b := memberBaseline(o)
	want := adapterworkload.MemberBaseline{HubURL: "https://pacto.acme.example", Registry: "ghcr.io/acme",
		CAConfigMap:  "hub-ca",
		ChartVersion: "7.0.0", RegistryPullSecret: "regcreds", PublishersRegistry: "ghcr.io/acme",
		PublishersDefaultBranch: "main", PublishersPolicy: "ghcr.io/acme/policy:current",
		PublishersPolicySigners: "keys: []\n", TrustedRoot: true,
		HubEvidenceURL: "http://evidence.acme.example:8686", HubEvidenceTrustSecret: "hub-evidence-trust"}
	if *b != want {
		t.Fatalf("baseline = %+v", *b)
	}
}

// TestRefresherIsNilUnderObserve: profile observe grants no patch on
// Applications, so the target snapshot asks Argo CD for no refresh there.
func TestRefresherIsNilUnderObserve(t *testing.T) {
	m := newFakeManager()
	if refresher(m, &options{profiles: []string{"observe"}}) != nil || refresher(m, &options{}) == nil {
		t.Fatal("the refresher ignores profile observe")
	}
}
