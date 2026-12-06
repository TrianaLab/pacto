package producer

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

func binding(t *testing.T, data string) Binding {
	t.Helper()
	b, err := ParseBinding([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestOfferingProducersKeyedByEnvironment: the producers file maps each
// environment to one producer ref (DM-11), and an environment the offering
// is available in reads its own producer.
func TestOfferingProducersKeyedByEnvironment(t *testing.T) {
	b := binding(t, "producers:\n  staging: reg.io/p/aws@sha256:a\n  production: reg.io/p/aws@sha256:b\ncreates: [{group: rds.aws.upbound.io, kind: Instance}]\noutputs: {keys: [host]}\n")
	if b.Producers["staging"] != "reg.io/p/aws@sha256:a" || b.Producers["production"] != "reg.io/p/aws@sha256:b" || b.Creates[0].Kind != "Instance" || b.Outputs.Keys[0] != "host" {
		t.Fatalf("%+v", b)
	}
	if got := CheckBinding(b, []string{"staging", "production"}); len(got) != 0 {
		t.Fatalf("%v", at(got))
	}
}

// TestOfferingWithoutProducerAtEnvironmentPath: an environment the offering
// is available in with no producer is OfferingWithoutProducer at
// producers.<environment>; unread availability (nil) checks none.
func TestOfferingWithoutProducerAtEnvironmentPath(t *testing.T) {
	b := binding(t, "producers: {production: reg.io/p/aws@sha256:b}\n")
	if got := at(CheckBinding(b, []string{"staging", "production"})); !slices.Equal(got, []string{"OfferingWithoutProducer@producers.staging"}) {
		t.Fatal(got)
	}
	if got := CheckBinding(b, nil); len(got) != 0 {
		t.Fatal(at(got))
	}
}

// TestRendersOnDefaultsToWorkload: an unset rendersOn reads as workload,
// control-plane reads as written and any other value is refused.
func TestRendersOnDefaultsToWorkload(t *testing.T) {
	if b := binding(t, ""); b.RendersOn != RendersOnWorkload {
		t.Fatal(b.RendersOn)
	}
	if b := binding(t, "rendersOn: control-plane\n"); b.RendersOn != RendersOnControlPlane {
		t.Fatal(b.RendersOn)
	}
	if _, err := ParseBinding([]byte("rendersOn: hub\n")); err == nil || !strings.Contains(err.Error(), "rendersOn") {
		t.Fatal(err)
	}
}

// TestParseBindingRefusesWhatItCannotRead: an oversized file, an unknown
// key, too many entries, an observed producer beside refs or without its
// detection, an empty environment or ref and a creates entry with no kind.
func TestParseBindingRefusesWhatItCannotRead(t *testing.T) {
	many := "producers:\n" + strings.Repeat("x", 0)
	for i := range maxBindingEntries + 1 {
		many += "  e" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ": r@sha256:a\n"
	}
	for _, bad := range []string{
		strings.Repeat("#", MaxOfferingFileBytes+1),
		"price: none\n",
		many,
		"producers: {a: r@sha256:a}\nobserved: {name: a, detection: k8s:x}\n",
		"observed: {name: a}\n",
		"producers: {a: \"\"}\n",
		"creates: [{group: g}]\n",
	} {
		if _, err := ParseBinding([]byte(bad)); err == nil {
			t.Errorf("%.40q read", bad)
		}
	}
}

// TestControlPlaneKeysNeedSecretStore: a control-plane offering that gives
// connection keys names the secrets-store they land in; an identity output
// or a workload offering needs none.
func TestControlPlaneKeysNeedSecretStore(t *testing.T) {
	for data, want := range map[string][]string{
		"rendersOn: control-plane\noutputs: {keys: [host]}\n":                                       {"ParameterRequired@outputs.secretStore"},
		"rendersOn: control-plane\noutputs: {keys: [host], secretStore: reg.io/o/vault@sha256:a}\n": nil,
		"rendersOn: control-plane\noutputs: {identity: {serviceAccountField: spec.sa}}\n":           nil,
		"outputs: {keys: [host]}\n": nil,
	} {
		if got := at(CheckBinding(binding(t, data), nil)); !slices.Equal(got, want) {
			t.Errorf("%q: %v", data, got)
		}
	}
}

// TestCreatesNeverHoldsAccessKinds: creates may hold no RBAC, admission,
// CRD or certificate kind, no Namespace or ServiceAccount, and no Secret
// (which only outputs.keys gives).
func TestCreatesNeverHoldsAccessKinds(t *testing.T) {
	b := binding(t, "creates:\n"+
		"  - {group: rbac.authorization.k8s.io, kind: ClusterRole}\n"+
		"  - {group: admissionregistration.k8s.io, kind: ValidatingWebhookConfiguration}\n"+
		"  - {group: apiextensions.k8s.io, kind: CustomResourceDefinition}\n"+
		"  - {group: certificates.k8s.io, kind: CertificateSigningRequest}\n"+
		"  - {kind: Namespace}\n  - {kind: ServiceAccount}\n  - {kind: Secret}\n  - {kind: ConfigMap}\n")
	got := CheckBinding(b, nil)
	if len(got) != 7 || slices.ContainsFunc(got, func(r refusal.Refusal) bool { return r.Code != refusal.ProducerResourceNotAllowed }) ||
		got[0].Path != "creates[0]" || !strings.Contains(got[0].Message, "rbac.authorization.k8s.io/ClusterRole grants access") || !strings.Contains(got[6].Message, "outputs.keys") {
		t.Fatalf("%+v", got)
	}
}

// TestProducerPrivilegedList: the producer's privileged patterns are a
// copy, and they reach the fields the shared classes miss.
func TestProducerPrivilegedList(t *testing.T) {
	p := Privileged()
	p[0] = "changed"
	if Privileged()[0] == "changed" || !schemax.Privileged("spec.forProvider.publiclyAccessible", Privileged()) || schemax.Privileged("spec.forProvider.publiclyAccessible", nil) ||
		!schemax.Privileged("spec.forProvider.manifest.roleRef.name", Privileged()) {
		t.Fatal(p)
	}
}

// TestBindingAdopted: a binding adopts what already runs when it wraps a
// workload or names an observed producer; nil adopts nothing.
func TestBindingAdopted(t *testing.T) {
	var none *Binding
	for name, c := range map[string]struct {
		b    *Binding
		want bool
	}{
		"nil": {none, false}, "creates": {&Binding{}, false},
		"wrap": {&Binding{Adopts: true}, true}, "observed": {&Binding{Observed: &Observed{}}, true},
	} {
		if got := c.b.Adopted(); got != c.want {
			t.Errorf("%s: Adopted = %v", name, got)
		}
	}
}

// TestOutputsDeclareTheWorkloadSecret: a workload offering whose outputs
// name keys and the Secret they land in gives a claim of a resource that
// Secret, {name} standing for the resource; nothing else declares one, and
// each way an offering declares nothing for the workload says why.
func TestOutputsDeclareTheWorkloadSecret(t *testing.T) {
	declared := binding(t, "outputs: {keys: [uri], secret: '{name}-app'}\n")
	if s, ok := declared.WorkloadSecret("orders-db-prod"); !ok || s != "orders-db-prod-app" || declared.UndeclaredOutputs() != "" ||
		declared.UndeclaredOutputsNote("db", "postgresql") != "" {
		t.Fatalf("declared: %q %v", s, ok)
	}
	var none *Binding
	for b, why := range map[*Binding]string{
		none: "it ships no producers.yaml",
		new(binding(t, "producers: {staging: reg.io/p@sha256:a}\n")):                            "its producers.yaml declares no outputs",
		new(binding(t, "outputs: {keys: [uri]}\n")):                                             "its producers.yaml declares keys but no outputs.secret they land in",
		new(binding(t, "rendersOn: control-plane\noutputs: {keys: [uri], secret: '{name}'}\n")): "",
		new(binding(t, "outputs: {identity: {serviceAccountField: sa}}\n")):                     "",
	} {
		if _, ok := b.WorkloadSecret("r"); ok || b.UndeclaredOutputs() != why {
			t.Errorf("%+v: %v %q, want %q", b, ok, b.UndeclaredOutputs(), why)
		}
	}
	if got := none.UndeclaredOutputsNote("db", "http-route"); got != "configuration db names offering http-route, which gives the workload no keys, "+
		"so Pacto wires no connection for it: it ships no producers.yaml" {
		t.Fatalf("got %q", got)
	}
	for _, data := range []string{
		"outputs: {keys: [uri], secret: app}\n",
		"outputs: {keys: [uri], secret: '{name}-{name}'}\n",
		"outputs: {keys: [uri], secret: '{name}', keyMap: {host: h}}\n",
		"outputs: {keys: [uri], secret: '{name}', keyMap: {uri: ''}}\n",
	} {
		if _, err := ParseBinding([]byte(data)); err == nil {
			t.Errorf("%q parsed", data)
		}
	}
}

// TestReadBinding: the producers file of a bundle, nil for none or no
// bundle, and why one does not read.
func TestReadBinding(t *testing.T) {
	if b, err := ReadBinding(nil); b != nil || err != nil {
		t.Fatalf("no bundle: %v %v", b, err)
	}
	if b, err := ReadBinding(fstest.MapFS{}); b != nil || err != nil {
		t.Fatalf("no file: %v %v", b, err)
	}
	if b, err := ReadBinding(fstest.MapFS{OfferingFile: {Data: []byte("outputs: {keys: [uri], secret: '{name}'}\n")}}); err != nil || b.Outputs.Secret != "{name}" {
		t.Fatalf("file: %v %v", b, err)
	}
	if _, err := ReadBinding(fstest.MapFS{OfferingFile: {Data: []byte("nope: 1\n")}}); err == nil {
		t.Fatal("an unknown key reads")
	}
	if _, err := ReadBinding(fstest.MapFS{OfferingFile: {Mode: fs.ModeDir}}); err == nil || !strings.HasPrefix(err.Error(), "cannot read producers.yaml") {
		t.Fatalf("a directory reads: %v", err)
	}
}

// TestNamesProducer: a file that declares only outputs names no producer,
// as no file does; a producer, an observed one, a kind it creates, an
// adoption or the control plane does, and only an adoption or an observed
// producer adopts.
func TestNamesProducer(t *testing.T) {
	var none *Binding
	if none.NamesProducer() || none.Adopted() || new(binding(t, "outputs: {keys: [uri], secret: '{name}'}\n")).NamesProducer() {
		t.Fatal("outputs alone name a producer")
	}
	for _, data := range []string{"producers: {staging: reg.io/p@sha256:a}\n", "observed: {name: cnpg, detection: cnpg}\n",
		"creates: [{kind: ConfigMap}]\n", "adopts: true\n", "rendersOn: control-plane\n"} {
		b := binding(t, data)
		if !b.NamesProducer() || b.Adopted() != (b.Adopts || b.Observed != nil) {
			t.Errorf("%q", data)
		}
	}
}
