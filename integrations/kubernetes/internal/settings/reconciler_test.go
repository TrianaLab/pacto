/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package settings

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settingsdecl"
	core "github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

const issuer = "https://accounts.google.com"

// apiServer starts an envtest API server for the test, or skips it when no
// control plane is installed.
func apiServer(t *testing.T) client.Client {
	t.Helper()
	env := &envtest.Environment{}
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		dirs, _ := filepath.Glob(filepath.Join("..", "..", "bin", "k8s", "*"))
		if len(dirs) == 0 {
			t.Skip("no envtest control plane: run make setup-envtest")
		}
		sort.Strings(dirs)
		env.BinaryAssetsDirectory = dirs[len(dirs)-1]
	}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("envtest: %v", err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	c, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// operator is the operator Deployment the reconciler owns its ConfigMap by.
func operator() *appsv1.Deployment {
	labels := map[string]string{"app": "pacto"}
	return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "pacto-operator", Namespace: "default"},
		Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "manager", Image: "pacto"}}}}}}
}

// sigstore is a private Sigstore whose person signs declarations, and the
// policy that names the person an approver.
type sigstore struct {
	ss     *testutil.Sigstore
	policy core.ClassPolicy
}

func newSigstore(t *testing.T) *sigstore {
	t.Helper()
	ss := testutil.New(t)
	return &sigstore{ss: ss, policy: core.ClassPolicy{Signers: []core.PersonSigner{{Issuer: issuer, Subjects: `.*@acme\.com`, TrustedRoot: string(ss.RootJSON)}}}}
}

// sign is d signed keyless as email.
func (s *sigstore) sign(t *testing.T, email string, d core.SettingsDeclaration) []byte {
	t.Helper()
	tok := testutil.TokenWith(map[string]string{"sub": email, "email": email, "email_verified": "true", "iss": issuer})
	signer, err := signing.Keyless(s.ss.Fulcio, s.ss.TSA, "", func(context.Context) (string, error) { return tok, nil }, s.ss.Root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := core.SignSettings(t.Context(), signer, d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// newest serves one declaration at a time.
type newest struct {
	bundle []byte
	digest string
	err    error
}

func (n *newest) read(context.Context) ([]byte, string, error) { return n.bundle, n.digest, n.err }

func (n *newest) set(b []byte, digest string) { n.bundle, n.digest, n.err = b, digest, nil }

// settingsOf is the applied ConfigMap and the digest the operator's pods
// last rolled for.
func settingsOf(t *testing.T, c client.Client) (*corev1.ConfigMap, string) {
	t.Helper()
	cm := &corev1.ConfigMap{}
	if err := c.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "pacto-operator-settings"}, cm); err != nil {
		t.Fatal(err)
	}
	d := &appsv1.Deployment{}
	if err := c.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "pacto-operator"}, d); err != nil {
		t.Fatal(err)
	}
	return cm, d.Spec.Template.Annotations[DigestAnnotation]
}

// On a real API server: a person's declaration is applied to the settings
// ConfigMap; a key the schema marks x-pacto-restart rolls the operator,
// another key does not; an agent's sensitive change, a declaration no
// approver signed and an unreadable registry keep the last good
// declaration and say why; a release Argo CD applies takes it too.
func TestSettingsReconcilerRollsOnRestartKey(t *testing.T) {
	c := apiServer(t)
	ctx := t.Context()
	if err := c.Create(ctx, operator()); err != nil {
		t.Fatal(err)
	}
	s := newSigstore(t)
	n := &newest{}
	r := &Reconciler{Reader: c, Writer: c, Namespace: "default", Deployment: "pacto-operator", Newest: n.read,
		Policy: func(context.Context) (core.ClassPolicy, error) { return s.policy, nil }}

	n.set(s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 2\n", Tag: "settings-1"}), "sha256:a")
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	cm, rolled := settingsOf(t, c)
	if cm.Data[ValuesKey] != "replicaCount: 2\n" || cm.Annotations[DigestAnnotation] != "sha256:a" || cm.Annotations[StateAnnotation] != "applied sha256:a" || rolled != "" {
		t.Fatalf("first declaration: %v %v rolled %q", cm.Data, cm.Annotations, rolled)
	}
	if len(cm.OwnerReferences) != 1 || cm.OwnerReferences[0].Name != "pacto-operator" {
		t.Fatalf("owner %v", cm.OwnerReferences)
	}

	n.set(s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 2\nprofile: observe\n", Tag: "settings-2"}), "sha256:b")
	_ = r.Sync(ctx)
	if cm, rolled = settingsOf(t, c); cm.Annotations[DigestAnnotation] != "sha256:b" || cm.Annotations[TagAnnotation] != "settings-2" || rolled != "sha256:b" {
		t.Fatalf("a restart key: %v rolled %q", cm.Annotations, rolled)
	}
	_ = r.Sync(ctx) // the same declaration again changes nothing

	for _, tc := range []struct {
		name, want string
		bundle     []byte
	}{
		{"an agent's sensitive change", "SettingNeedsPerson", s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 2\nprofile: govern\n", Agent: true})},
		{"no approver", "is no approver", s.sign(t, "eve@evil.io", core.SettingsDeclaration{Values: "replicaCount: 3\n"})},
		{"another Sigstore", "does not verify", newSigstore(t).sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 3\n"})},
		// An older declaration a person signed reads as the newest once the
		// newer tags are deleted; it is never applied after a newer one
		// (sec-c p12 F1).
		{"an older declaration", "settings-1 is not newer than the applied settings-2", s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 3\n", Tag: "settings-1"})},
		{"another declaration under the applied number", "is not newer", s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 3\n", Tag: "settings-2"})},
	} {
		n.set(tc.bundle, "sha256:c")
		keptB(t, r, c, tc.name, tc.want)
	}

	n.err = errors.New("registry down")
	_ = r.Sync(ctx) // the same state is not written again
	keptB(t, r, c, "an unreadable registry", "unknown:")

	gitopsApplies(t, r, c, n, s)
}

// gitopsApplies: a release Argo CD applies takes the declaration too
// (OCIOps): the state names how the tool reads the chart keys, never a Git
// commit.
func gitopsApplies(t *testing.T, r *Reconciler, c client.Client, n *newest, s *sigstore) {
	t.Helper()
	ctx := t.Context()
	d := &appsv1.Deployment{}
	_ = c.Get(ctx, client.ObjectKey{Namespace: "default", Name: "pacto-operator"}, d)
	d.Annotations = map[string]string{"argocd.argoproj.io/tracking-id": "pacto:apps/Deployment:default/pacto-operator"}
	if err := c.Update(ctx, d); err != nil {
		t.Fatal(err)
	}
	n.set(s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 4\n", Tag: "settings-3"}), "sha256:d")
	_ = r.Sync(ctx)
	if cm, _ := settingsOf(t, c); cm.Annotations[DigestAnnotation] != "sha256:d" || cm.Data[ValuesKey] != "replicaCount: 4\n" ||
		!strings.HasPrefix(cm.Annotations[StateAnnotation], "applied sha256:d; Argo CD applies Pacto's release: the Application reads the chart values from a second source {repoURL: oci://<registry>/pacto-settings-values") {
		t.Fatalf("a release Argo CD applies: %v %v", cm.Annotations, cm.Data)
	}
}

// keptB syncs r and checks declaration sha256:b stays applied and rolled,
// with a state that says want and that b stays.
func keptB(t *testing.T, r *Reconciler, c client.Client, name, want string) {
	t.Helper()
	_ = r.Sync(t.Context())
	cm, rolled := settingsOf(t, c)
	state := cm.Annotations[StateAnnotation]
	if cm.Annotations[DigestAnnotation] != "sha256:b" || !strings.Contains(state, want) || !strings.HasSuffix(state, "keeping sha256:b") ||
		cm.Data[ValuesKey] != "profile: observe\nreplicaCount: 2\n" || rolled != "sha256:b" {
		t.Fatalf("%s: %v %v rolled %q", name, cm.Data, cm.Annotations, rolled)
	}
}

// TestSettingsReconcilerWaits: with no Deployment, an unreadable ConfigMap
// or no approver signer, nothing is applied; a failed write is no
// applied state and rolls nothing.
func TestSettingsReconcilerWaits(t *testing.T) {
	ctx := t.Context()
	s := newSigstore(t)
	n := &newest{}
	n.set(s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "profile: observe\n"}), "sha256:a")
	none := fake.NewClientBuilder().Build()
	r := &Reconciler{Reader: none, Writer: none, Namespace: "default", Deployment: "pacto-operator", Newest: n.read}
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	broken := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
		return errors.New("forbidden")
	}}).Build()
	r.Reader = broken
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	refused := fake.NewClientBuilder().WithObjects(operator()).WithInterceptorFuncs(interceptor.Funcs{
		Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
			return errors.New("forbidden")
		},
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			t.Fatal("rolled with no applied state")
			return nil
		}}).Build()
	r.Reader, r.Writer = refused, refused
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	r.Policy = func(context.Context) (core.ClassPolicy, error) { return s.policy, nil }
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	r.Policy = func(context.Context) (core.ClassPolicy, error) { return core.ClassPolicy{}, errors.New("no policy") }
	if _, _, _, why := settingsdecl.Open(ctx, r.Policy, n.bundle, nil); !strings.Contains(why, "no policy") {
		t.Fatal(why)
	}
	r.Policy = nil
	if _, _, _, why := settingsdecl.Open(ctx, r.Policy, n.bundle, nil); !strings.Contains(why, "no approver signer") {
		t.Fatal(why)
	}
	rolls := fake.NewClientBuilder().WithObjects(operator()).WithInterceptorFuncs(interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("forbidden")
		}}).Build()
	r.Reader, r.Writer, r.Policy = rolls, rolls, func(context.Context) (core.ClassPolicy, error) { return s.policy, nil }
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestNewestReadsTheHighestSettingsTag: the newest declaration is the
// highest settings-<n>; a repository with none, or a tag that names
// nothing, has none; another artifact is an error.
func TestNewestReadsTheHighestSettingsTag(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	repo, _ := ocireferrer.Open(oci.InstallationRepository(strings.TrimPrefix(srv.URL, "http://"), oci.SettingsRepository), ocireferrer.Options{})
	read := Newest(repo)
	if b, d, err := read(t.Context()); b != nil || d != "" || err != nil {
		t.Fatalf("an empty repository: %v %s %v", b, d, err)
	}
	s := newSigstore(t)
	var two []byte
	for _, tag := range []string{"settings-1", "settings-2"} {
		b := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 2\n", Tag: tag})
		art := ocireferrer.Build(core.SettingsArtifactType, core.BundleMediaType, b, nil, nil)
		if err := ocireferrer.PushWriteOnce(t.Context(), repo, art, tag); err != nil {
			t.Fatal(err)
		}
		two = b
	}
	if b, d, err := read(t.Context()); string(b) != string(two) || !strings.HasPrefix(d, "sha256:") || err != nil {
		t.Fatalf("%s %s %v", b, d, err)
	}
	other := ocireferrer.Build("application/x-other", "application/x-other", []byte("x"), nil, nil)
	if err := ocireferrer.PushWriteOnce(t.Context(), repo, other, core.SettingsTagPrefix+"10"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := read(t.Context()); err == nil {
		t.Fatal("another artifact read as a declaration")
	}
	for status, code := range map[int]string{http.StatusNotFound: "NAME_UNKNOWN", http.StatusInternalServerError: "UNKNOWN"} {
		want := status != http.StatusNotFound
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"errors":[{"code":"`+code+`","message":"no repo"}]}`)
		}))
		t.Cleanup(srv.Close)
		r, _ := ocireferrer.Open(strings.TrimPrefix(srv.URL, "http://")+"/acme/pacto-settings", ocireferrer.Options{})
		if b, _, err := Newest(r)(t.Context()); b != nil || (err != nil) != want {
			t.Fatalf("listing answered %d: %v", status, err)
		}
	}
}

// TestNewestRefusesARetaggedDeclaration: the declaration signed for
// settings-1, re-tagged settings-9, is a replay, never the newest
// (sec-c p12 F1).
func TestNewestRefusesARetaggedDeclaration(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	repo, _ := ocireferrer.Open(oci.InstallationRepository(strings.TrimPrefix(srv.URL, "http://"), oci.SettingsRepository), ocireferrer.Options{})
	one := newSigstore(t).sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 1\n", Tag: "settings-1"})
	if err := ocireferrer.PushWriteOnce(t.Context(), repo, ocireferrer.Build(core.SettingsArtifactType, core.BundleMediaType, one, nil, nil), "settings-9"); err != nil {
		t.Fatal(err)
	}
	if b, _, err := Newest(repo)(t.Context()); b != nil || !errors.Is(err, core.ErrDeclarationRetagged) {
		t.Fatalf("a re-tagged declaration: %v", err)
	}
}

// TestStartSyncsUntilStopped: the runnable syncs once and stops with its
// context.
func TestStartSyncsUntilStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	none := fake.NewClientBuilder().Build()
	r := &Reconciler{Reader: none, Writer: none, Namespace: "default", Deployment: "pacto-operator", Newest: (&newest{}).read}
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestSettingsReconcilerProposesAdoptingItsOwnRelease: on first start, with
// no declaration published, the operator publishes nothing and says how a
// person adopts the values its release runs with, a release Argo CD
// applies included; once a declaration was applied, a registry
// that answers none changes nothing.
func TestSettingsReconcilerProposesAdoptingItsOwnRelease(t *testing.T) {
	ctx := t.Context()
	c := fake.NewClientBuilder().WithObjects(operator()).Build()
	r := &Reconciler{Reader: c, Writer: c, Namespace: "default", Deployment: "pacto-operator", Newest: (&newest{}).read, Registry: "zot.acme/pacto"}
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	cm, _ := settingsOf(t, c)
	if state := cm.Annotations[StateAnnotation]; !strings.HasSuffix(state, "pacto block publish settings --detected k8s:default/pacto-operator --registry zot.acme/pacto") ||
		cm.Annotations[DigestAnnotation] != "" || len(cm.Data) != 0 {
		t.Fatalf("%v %v", cm.Annotations, cm.Data)
	}

	argo := operator()
	argo.Annotations = map[string]string{"argocd.argoproj.io/tracking-id": "pacto:apps/Deployment:default/pacto-operator"}
	c = fake.NewClientBuilder().WithObjects(argo).Build()
	r.Reader, r.Writer = c, c
	_ = r.Sync(ctx)
	if cm, _ = settingsOf(t, c); !strings.Contains(cm.Annotations[StateAnnotation], "; Argo CD applies Pacto's release. A person adopts") ||
		!strings.HasSuffix(cm.Annotations[StateAnnotation], "pacto block publish settings --detected k8s:default/pacto-operator --registry zot.acme/pacto") {
		t.Fatalf("argo: %v", cm.Annotations)
	}

	applied := operator()
	c = fake.NewClientBuilder().WithObjects(applied, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "pacto-operator-settings", Namespace: "default",
		Annotations: map[string]string{DigestAnnotation: "sha256:a", StateAnnotation: "applied sha256:a"}}}).Build()
	r.Reader, r.Writer = c, c
	_ = r.Sync(ctx)
	if cm, _ = settingsOf(t, c); cm.Annotations[StateAnnotation] != "applied sha256:a" {
		t.Fatalf("applied before: %v", cm.Annotations)
	}
}

// TestSettingsReconcilerReconcilesTheDeclaredLevel: a declared profile the
// operator does not run at is applied with the upgrade that changes its
// RBAC, which only a person runs (the operator holds no bind or escalate);
// one it runs at, or no running level, adds nothing.
func TestSettingsReconcilerReconcilesTheDeclaredLevel(t *testing.T) {
	ctx := t.Context()
	s := newSigstore(t)
	for _, tc := range []struct{ values, level, want string }{
		{"profile: platform\n", "govern", "applied sha256:a; profile platform is declared and the operator runs at govern: its RBAC changes with " +
			"helm upgrade pacto oci://ghcr.io/trianalab/charts/pacto-operator -n default --reuse-values --set profile=platform"},
		{"replicaCount: 2\n", "platform", "applied sha256:a; profile govern is declared and the operator runs at platform"},
		{"profile: observe\n", "observe", "applied sha256:a"},
		{"profile: observe\n", "", "applied sha256:a"},
	} {
		d := operator()
		d.Annotations = map[string]string{"meta.helm.sh/release-name": "pacto"}
		c := fake.NewClientBuilder().WithObjects(d).Build()
		n := &newest{}
		n.set(s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: tc.values}), "sha256:a")
		r := &Reconciler{Reader: c, Writer: c, Namespace: "default", Deployment: "pacto-operator", Newest: n.read, Level: tc.level,
			Policy: func(context.Context) (core.ClassPolicy, error) { return s.policy, nil }}
		_ = r.Sync(ctx)
		cm, _ := settingsOf(t, c)
		if got := cm.Annotations[StateAnnotation]; !strings.HasPrefix(got, tc.want) || !strings.Contains(tc.want, ";") && got != tc.want {
			t.Errorf("%q at %q: %v", tc.values, tc.level, cm.Annotations)
		}
	}
}

// TestAgentNeverWidensTrust: a settings declaration an agent signs that
// changes any list deciding who or what the installation trusts (block
// publishers and catalogs, source hosts, trust stores, recorder keys, the
// private and insecure allow lists) is refused SettingNeedsPerson; the same
// change a person signs is applied (sec-c p12 fixD).
func TestAgentNeverWidensTrust(t *testing.T) {
	s := newSigstore(t)
	r := &Reconciler{Policy: func(context.Context) (core.ClassPolicy, error) { return s.policy, nil }}
	for _, key := range []string{
		"blocks.publishers", "blocks.catalogs", "blocks.helmRepositories", "sources.allowedHosts",
		"producers.installer.publishers", "crossplane.adapter.providerRepositories",
		"hub.caConfigMap", "hub.memberRecorderKeySecret", "hub.memberEvidenceTrustSecret",
		"delivery.recorder.trust", "evidence.trust", "dashboard.delivery.trust", "delivery.promoter.upstreamTrust",
		"delivery.gates.caBundle", "insecureRegistries", "delivery.insecureRegistries", "platform.allowed",
	} {
		values := "widened: true\n"
		parts := strings.Split(key, ".")
		for _, part := range slices.Backward(parts) {
			values = part + ":\n" + indent(values)
		}
		for _, who := range []struct {
			agent bool
			want  string
		}{{true, "SettingNeedsPerson: only a person changes " + key}, {false, ""}} {
			bundle := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: values, Agent: who.agent, OnBehalfOf: "ana"})
			got, _, _, why := settingsdecl.Open(t.Context(), r.Policy, bundle, map[string]any{})
			if (who.want == "") != (why == "") || !strings.HasPrefix(why, who.want) || (why == "") != (got != nil) {
				t.Errorf("%s agent=%v: why %q values %v", key, who.agent, why, got)
			}
		}
	}
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n  ") + "\n"
}

// TestAppliedList: a list the applied declaration sets is read from the
// settings ConfigMap; an unset key, a key that holds no string list, no
// ConfigMap and no deployment keep the chart's flag.
func TestAppliedList(t *testing.T) {
	ctx := t.Context()
	c := fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "pacto-operator-settings", Namespace: "default"},
		Data: map[string]string{ValuesKey: "dashboard:\n  badges: [team:billing, service:reports]\n  index: auto\n  none: []\n  mixed: [a, 1]\n"}}).Build()
	if got, ok := AppliedList(ctx, c, "default", "pacto-operator", "dashboard.badges"); !ok || len(got) != 2 || got[1] != "service:reports" {
		t.Fatalf("%v %v", got, ok)
	}
	if got, ok := AppliedList(ctx, c, "default", "pacto-operator", "dashboard.none"); !ok || len(got) != 0 {
		t.Fatalf("an empty list opts everyone out: %v %v", got, ok)
	}
	for _, tc := range []struct{ deployment, key string }{{"pacto-operator", "dashboard.stats"}, {"pacto-operator", "dashboard.index"},
		{"pacto-operator", "dashboard.mixed"}, {"other", "dashboard.badges"}, {"", "dashboard.badges"}} {
		if got, ok := AppliedList(ctx, c, "default", tc.deployment, tc.key); ok {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}

// TestSettingsReachAFluxReleaseFromOCI: on a release Flux applies, the
// applied ConfigMap is labelled for helm-controller to watch, the state
// names the valuesFrom wiring, and the applied values are pushed to the
// values repository once per declaration, again after a failed push.
func TestSettingsReachAFluxReleaseFromOCI(t *testing.T) {
	c := apiServer(t)
	ctx := t.Context()
	d := operator()
	d.Labels = map[string]string{"helm.toolkit.fluxcd.io/name": "pacto", "helm.toolkit.fluxcd.io/namespace": "default"}
	if err := c.Create(ctx, d); err != nil {
		t.Fatal(err)
	}
	s := newSigstore(t)
	n := &newest{}
	var pushed []string
	fail := true
	r := &Reconciler{Reader: c, Writer: c, Namespace: "default", Deployment: "pacto-operator", Newest: n.read, Registry: "reg.example/acme",
		Policy: func(context.Context) (core.ClassPolicy, error) { return s.policy, nil },
		PushValues: func(_ context.Context, values []byte) (string, error) {
			pushed = append(pushed, string(values))
			if fail {
				fail = false
				return "", errors.New("registry down")
			}
			return "sha256:v", nil
		}}
	n.set(s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 2\n", Tag: "settings-1"}), "sha256:a")
	_ = r.Sync(ctx)
	cm, _ := settingsOf(t, c)
	if cm.Labels[FluxWatchLabel] != "Enabled" || cm.Annotations[ValuesAnnotation] != "" ||
		!strings.HasPrefix(cm.Annotations[StateAnnotation], "applied sha256:a; Flux applies Pacto's release: a Flux HelmRelease reads the chart keys from spec.valuesFrom") ||
		!strings.Contains(cm.Annotations[StateAnnotation], "Flux watches") {
		t.Fatalf("first pass: %v %v", cm.Labels, cm.Annotations)
	}
	_ = r.Sync(ctx) // the failed push is tried again
	_ = r.Sync(ctx) // and not a third time once it landed
	if cm, _ = settingsOf(t, c); cm.Annotations[ValuesAnnotation] != "sha256:a" || len(pushed) != 2 || pushed[1] != "replicaCount: 2\n" {
		t.Fatalf("values pushed %q, annotations %v", pushed, cm.Annotations)
	}
}

// TestPushValuesTagsTheValuesArtifact: the values land as one gzipped tar
// holding values.yaml, tagged values; the same values build the same
// digest.
func TestPushValuesTagsTheValuesArtifact(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	repo, _ := ocireferrer.Open(oci.InstallationRepository(strings.TrimPrefix(srv.URL, "http://"), oci.SettingsValuesRepository), ocireferrer.Options{})
	digest, err := PushValues(repo)(t.Context(), []byte("replicaCount: 2\n"))
	if err != nil || digest != ValuesArtifact([]byte("replicaCount: 2\n")).ManifestDesc.Digest.String() {
		t.Fatalf("push: %s %v", digest, err)
	}
	desc, err := repo.Resolve(t.Context(), core.SettingsValuesTag)
	if err != nil || desc.Digest.String() != digest {
		t.Fatalf("the values tag names %v (%v)", desc.Digest, err)
	}
	art := ValuesArtifact([]byte("replicaCount: 2\n"))
	gz, err := gzip.NewReader(bytes.NewReader(art.Payload))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	body, _ := io.ReadAll(tr)
	if err != nil || h.Name != ValuesKey || string(body) != "replicaCount: 2\n" || art.PayloadDesc.MediaType != ValuesLayerMediaType {
		t.Fatalf("layer: %v %q %v", h, body, err)
	}
}

// TestSeedTakesOnlyAVerifiedDeclaration: a child installation is seeded
// with the newest declaration of its registry once an approver signed it;
// none published seeds nothing, and a declaration no approver signed, an
// agent's sensitive key or a missing approver policy is refused with why.
func TestSeedTakesOnlyAVerifiedDeclaration(t *testing.T) {
	s := newSigstore(t)
	policy := func(context.Context) (core.ClassPolicy, error) { return s.policy, nil }
	person := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "profile: platform\nreplicaCount: 2\n"})
	agent := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "profile: platform\n", Agent: true, OnBehalfOf: "ana"})
	stranger := s.sign(t, "eve@evil.com", core.SettingsDeclaration{Values: "replicaCount: 2\n"})
	for _, c := range []struct {
		name   string
		bundle []byte
		digest string
		policy func(context.Context) (core.ClassPolicy, error)
		values bool
		why    string
	}{
		{"person", person, "sha256:a", policy, true, ""},
		{"none published", nil, "", policy, false, ""},
		{"agent sensitive key", agent, "sha256:b", policy, false, "SettingNeedsPerson"},
		{"no approver", stranger, "sha256:c", policy, false, "does not verify"},
		{"no policy", person, "sha256:d", nil, false, "no approver signer"},
	} {
		var asked string
		seed := settingsdecl.Seed(func(_ context.Context, registry string) ([]byte, string, error) {
			asked = registry
			return c.bundle, c.digest, nil
		}, c.policy)
		values, digest, why, err := seed(t.Context(), "ghcr.io/acme/b")
		switch {
		case err != nil || asked != "ghcr.io/acme/b":
			t.Errorf("%s: err %v, read %q", c.name, err, asked)
		case c.values != (values != nil) || (values != nil && (values["replicaCount"] != 2 || digest != c.digest)):
			t.Errorf("%s: values %v digest %q", c.name, values, digest)
		case c.why == "" && why != "", c.why != "" && !strings.Contains(why, c.why):
			t.Errorf("%s: why %q, want %q", c.name, why, c.why)
		}
	}
	if _, _, _, err := settingsdecl.Seed(func(context.Context, string) ([]byte, string, error) { return nil, "", io.ErrUnexpectedEOF }, policy)(t.Context(), "r"); err == nil {
		t.Error("a registry read failure is no error")
	}
}
