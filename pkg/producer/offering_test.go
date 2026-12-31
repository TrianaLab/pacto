package producer

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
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
	if got := CheckBinding(b, []string{"staging", "production"}, nil); len(got) != 0 {
		t.Fatalf("%v", at(got))
	}
}

// TestOfferingWithoutProducerAtEnvironmentPath: an environment the offering
// is available in with no producer is OfferingWithoutProducer at
// producers.<environment>; unread availability (nil) checks none.
func TestOfferingWithoutProducerAtEnvironmentPath(t *testing.T) {
	b := binding(t, "producers: {production: reg.io/p/aws@sha256:b}\n")
	if got := at(CheckBinding(b, []string{"staging", "production"}, nil)); !slices.Equal(got, []string{"OfferingWithoutProducer@producers.staging"}) {
		t.Fatal(got)
	}
	if got := CheckBinding(b, nil, nil); len(got) != 0 {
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
// detection, an empty environment or ref, a creates entry with no kind, too
// many classes and a target with no kind.
func TestParseBindingRefusesWhatItCannotRead(t *testing.T) {
	many := "producers:\n" + strings.Repeat("x", 0)
	classes := "producer: r@sha256:a\nclasses:\n"
	for i := range maxBindingEntries + 1 {
		key := "e" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		many += "  " + key + ": r@sha256:a\n"
		classes += "  " + key + ": c\n"
	}
	for _, bad := range []string{
		strings.Repeat("#", MaxOfferingFileBytes+1),
		"price: none\n",
		many,
		"producers: {a: r@sha256:a}\nobserved: {name: a, detection: k8s:x}\n",
		"observed: {name: a}\n",
		"producers: {a: \"\"}\n",
		"creates: [{group: g}]\n",
		classes,
		"target: {apiVersion: a/v1}\n",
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
		if got := at(CheckBinding(binding(t, data), nil, nil)); !slices.Equal(got, want) {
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
	got := CheckBinding(b, nil, nil)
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

const (
	cnpg = "reg.io/catalog/adapters/postgresql/cloudnativepg@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	rds  = "reg.io/catalog/adapters/postgresql/aws-rds@sha256:2222222222222222222222222222222222222222222222222222222222222222"
	fork = "reg.io/acme/cloudnativepg@sha256:3333333333333333333333333333333333333333333333333333333333333333"
)

// TestImplementingOfferingShape: an implementing offering binds adapters
// and carries outputs.secretStore and cost, never producers, creates,
// outputs.keys or rendersOn; an adapter names no producers or
// secretStore; no file is both.
func TestImplementingOfferingShape(t *testing.T) {
	b := binding(t, "adapter: "+cnpg+"\nadapterValues: {tier: gold}\noutputs: {secretStore: reg.io/catalog/secrets-store@sha256:a}\ncost: none\n")
	if !b.Implementing() || b.IsAdapter() || b.Outputs.SecretStore == "" || b.AdapterValues["tier"] != "gold" {
		t.Fatalf("%+v", b)
	}
	for name, data := range map[string]string{
		"creates":        "adapter: " + cnpg + "\ncreates: [{group: rds.aws.upbound.io, kind: Instance}]\n",
		"outputs.keys":   "adapter: " + cnpg + "\noutputs: {keys: [host]}\n",
		"outputs.secret": "adapter: " + cnpg + "\noutputs: {secret: '{name}-app'}\n",
		"outputs.keyMap": "adapter: " + cnpg + "\noutputs: {keyMap: {user: username}}\n",
		"rendersOn":      "adapter: " + cnpg + "\nrendersOn: workload\n",
		"producers":      "adapter: " + cnpg + "\nproducers: {staging: " + cnpg + "}\n",
		"both shapes":    "adapter: " + cnpg + "\ntarget: {apiVersion: a/v1, kind: X}\n",
		"adapter store":  "target: {apiVersion: a/v1, kind: X}\noutputs: {secretStore: x}\n",
		"empty ref":      "adapterByClass: {small: \"\"}\n",
	} {
		if _, err := ParseBinding([]byte(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	a := binding(t, "producer: "+cnpg+"\ntarget: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\nclasses: {small: pg-small}\n"+
		"fields: {storageGi: {to: spec.parameters.size, format: \"{}Gi\"}, version: spec.parameters.pgVersion}\noutputs: {keys: [host], keyMap: {user: username}, status: {secretName: connection.secretName}}\n")
	if !a.IsAdapter() || a.Fields["storageGi"].Format != "{}Gi" || a.Fields["version"].To != "spec.parameters.pgVersion" || a.Outputs.KeyMap["user"] != "username" || a.RendersOn != RendersOnWorkload {
		t.Fatalf("%+v", a)
	}
}

// TestAdapterFor: the environment's class override, then its own adapter,
// then the class default, then the default adapter; an absent class reads
// as default.
func TestAdapterFor(t *testing.T) {
	b := binding(t, "adapter: "+cnpg+"\nadapterByClass: {large: "+rds+"}\nadapters:\n  production: {ref: "+rds+", values: {region: eu-west-1}, classes: {small: "+fork+"}}\n  staging: {values: {tier: gold}}\n")
	for _, tc := range []struct{ env, class, ref, at string }{
		{"staging", "small", cnpg, "adapter"},
		{"staging", "large", rds, "adapterByClass.large"},
		{"production", "small", fork, "adapters.production.classes.small"},
		{"production", "large", rds, "adapters.production.ref"},
		{"dev", "", cnpg, "adapter"},
	} {
		if ref, at := b.AdapterFor(tc.env, tc.class); ref != tc.ref || at != tc.at {
			t.Errorf("%s/%s: %s at %s", tc.env, tc.class, ref, at)
		}
	}
	v, at := b.ValuesFor("staging")
	if v["tier"] != "gold" || at("tier") != "adapters.staging.values.tier" || at("region") != "adapterValues.region" {
		t.Fatalf("%v", v)
	}
	if v, at := b.ValuesFor("production"); v["region"] != "eu-west-1" || at("region") != "adapters.production.values.region" {
		t.Fatalf("%v", v)
	}
	classLess := binding(t, "adapterByClass: {default: "+cnpg+"}\n")
	if ref, _ := classLess.AdapterFor("staging", ""); ref != cnpg {
		t.Fatal(ref)
	}
}

// TestCheckImplementingBinding: every class resolves an adapter in every
// environment the offering is available in, and every ref is pinned.
func TestCheckImplementingBinding(t *testing.T) {
	b := binding(t, "adapterByClass: {small: "+cnpg+"}\nadapters: {production: {classes: {large: reg.io/x/rds:1.0.0}}}\n")
	got := at(CheckBinding(b, []string{"staging", "production"}, []string{"small", "large"}))
	want := []string{"OfferingWithoutProducer@adapters.staging.classes.large", "OfferingRefNotPinned@adapters.production.classes.large"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
	if got := CheckBinding(binding(t, "adapter: "+cnpg+"\n"), []string{"staging"}, nil); len(got) != 0 {
		t.Fatal(at(got))
	}
	// No class enum (model): the classes the binding names are checked.
	model := binding(t, "adapterByClass: {gpt-oss-20b: "+cnpg+"}\nadapters: {production: {classes: {claude-sonnet-4-5: "+rds+"}}}\n")
	if got := at(CheckBinding(model, []string{"staging"}, nil)); !slices.Equal(got, []string{"OfferingWithoutProducer@adapters.staging.classes.claude-sonnet-4-5"}) {
		t.Fatal(got)
	}
}

// TestAdapterKeyConflict: one adapter key resolves to one repository in
// every environment; a control-plane adapter with keys needs the
// offering's secretStore.
func TestAdapterKeyConflict(t *testing.T) {
	b := binding(t, "adapter: "+cnpg+"\nadapters: {production: {ref: "+fork+"}}\n")
	adapters := map[string]BoundAdapter{cnpg: {Key: "cloudnativepg"}, fork: {Key: "cloudnativepg"}}
	if got := at(CheckAdapters(b, adapters)); !slices.Equal(got, []string{"AdapterKeyConflict@adapters.production.ref"}) {
		t.Fatal(got)
	}
	adapters[fork] = BoundAdapter{Key: "acmePg", Binding: Binding{RendersOn: RendersOnControlPlane, Outputs: Outputs{Keys: []string{"host"}}}}
	if got := at(CheckAdapters(b, adapters)); !slices.Equal(got, []string{"ParameterRequired@outputs.secretStore"}) {
		t.Fatal(got)
	}
	b.Outputs.SecretStore = "reg.io/catalog/secrets-store@sha256:a"
	if got := CheckAdapters(b, adapters); len(got) != 0 {
		t.Fatal(at(got))
	}
	// A ref that was not read is judged by none of the rules.
	delete(adapters, fork)
	b.Outputs.SecretStore = ""
	if got := CheckAdapters(b, adapters); len(got) != 0 {
		t.Fatal(at(got))
	}
}

// TestAdapterTargetAndFields: a target keys by group and kind, a field lands
// on its fields entry or the same path under spec and a class picks its
// Composition, an absent class reading as default.
func TestAdapterTargetAndFields(t *testing.T) {
	if got := (AdapterTarget{APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "PostgreSQL"}).Key(); got != "catalog.pacto.trianalab.io/PostgreSQL" {
		t.Fatal(got)
	}
	a := binding(t, "producer: "+cnpg+"\ntarget: {apiVersion: a/v1, kind: X}\nclasses: {default: pg-default, small: pg-small}\nfields: {storageGi: {to: spec.parameters.size, format: \"{}Gi\"}}\n")
	if got := a.FieldTarget("storageGi"); got != (AdapterField{To: "spec.parameters.size", Format: "{}Gi"}) {
		t.Fatalf("%+v", got)
	}
	if got := a.FieldTarget("version"); got != (AdapterField{To: "spec.version"}) {
		t.Fatalf("%+v", got)
	}
	if a.Composition("small") != "pg-small" || a.Composition("") != "pg-default" || a.Composition("large") != "" {
		t.Fatal(a.Classes)
	}
}

// TestEndpointIsChecked: an adapter's endpoint takes a port in range, a
// NetworkPolicy protocol, and pods or an address range, never both.
func TestEndpointIsChecked(t *testing.T) {
	base := "producer: p\ntarget: {apiVersion: a/v1, kind: K}\noutputs:\n  endpoint: "
	for endpoint, want := range map[string]string{
		"{port: 5432, protocol: TCP, selector: {app: pg}}": "",
		"{port: 5432, cidr: 10.0.0.0/8}":                   "",
		"{selector: {app: pg}}":                            "",
		"{port: 70000}":                                    "outside 1-65535",
		"{port: 5432, protocol: HTTP}":                     "none of TCP, UDP and SCTP",
		"{port: 5432, cidr: 10.0.0.0/8, selector: {a: b}}": "never both",
		"{port: 5432, cidr: ten}":                          "no address range",
	} {
		_, err := ParseBinding([]byte(base + endpoint + "\n"))
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
}

// TestWorkloadKeys: the keys a binding gives the workload are outputs.keys,
// then each keyMap key they leave out, sorted; a nil binding gives none.
func TestWorkloadKeys(t *testing.T) {
	b := &Binding{Outputs: Outputs{Keys: []string{"uri", "user"}, KeyMap: map[string]string{"user": "username", "z": "zz", "a": "aa"}}}
	if got := b.WorkloadKeys(); !slices.Equal(got, []string{"uri", "user", "a", "z"}) {
		t.Fatalf("got %v", got)
	}
	if got := (*Binding)(nil).WorkloadKeys(); got != nil {
		t.Fatalf("nil: %v", got)
	}
}

// TestAllowedAccounts: an offering's allowed cloud accounts bound which
// accounts its claims reach; an entry that names no account is refused at
// its index, and more than the file bound does not parse (builder round 10 B7).
func TestAllowedAccounts(t *testing.T) {
	b := Binding{AllowedAccounts: []string{"123456789012", "Not An Account"}}
	if got := checkAccounts(b); len(got) != 1 || got[0].Path != "allowedAccounts[1]" {
		t.Fatalf("%+v", got)
	}
	if !b.Allows("123456789012") || b.Allows("999999999999") || !(Binding{}).Allows("999999999999") {
		t.Fatal("allows")
	}
	if got := CheckBinding(Binding{AllowedAccounts: []string{"x"}, Adapter: "a"}, nil, nil); len(got) == 0 || got[0].Path != "allowedAccounts[0]" {
		t.Fatalf("%+v", got)
	}
	many := make([]string, maxBindingEntries+1)
	for i := range many {
		many[i] = "123456789012"
	}
	if err := (Binding{RendersOn: RendersOnWorkload, AllowedAccounts: many}).valid(); err == nil {
		t.Fatal("too many accounts parse")
	}
}
