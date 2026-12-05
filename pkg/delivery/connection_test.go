package delivery

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"

	"github.com/trianalab/pacto/v4/pkg/validation"
)

// withProducers is r with file as its producers file.
func withProducers(r validation.ResolvedConfigRef, file string) validation.ResolvedConfigRef {
	fsys := fstest.MapFS{}
	for k, v := range r.OfferingFS.(fstest.MapFS) {
		fsys[k] = v
	}
	fsys["producers.yaml"] = &fstest.MapFile{Data: []byte(file)}
	r.OfferingFS = fsys
	return r
}

// placed is the succeeded provision of to, each change rendering on cid.
func placed(t *testing.T, to Revision) OperationObject {
	op := provisioned(t, to, Succeeded)
	for i := range op.Status.Plan.Provision.Changes {
		op.Status.Plan.Provision.Changes[i].Cluster = "cid"
	}
	op.Spec.Params.PlanDigest = ProvisionPlanDigest(op.Status.Plan.Provision.Changes)
	return op
}

// TestConnectionSecretInServiceNamespace: a claim's connection Secret is
// named like its resource and lives in the Stage's namespace, beside the
// resource the plan creates; an identity output or a control-plane offering
// gives none in it, and an unreadable revision gives none.
func TestConnectionSecretInServiceNamespace(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	rev := consumer(c2, "", offeringRef(c3, pgSchema, false))
	want := ResourceName("", "invoices", "database", "staging")
	if got := ConnectionSecrets(svc, rev, "staging"); !slices.EqualFunc(got, []Connection{{Secret: want}}, equalConnection) {
		t.Fatalf("got %v, want %s", got, want)
	}
	c := planProvision(Revision{}, rev, nil).Changes[0]
	if c.Namespace != "team-billing" || c.Name != want {
		t.Fatalf("the resource %s/%s is not where its Secret is", c.Namespace, c.Name)
	}
	keys := withProducers(offeringRef(c3, pgSchema, false), "producers: {staging: "+pgProducer+"}\noutputs: {keys: [host]}\n")
	if got := ConnectionSecrets(svc, consumer(c2, "", keys), "staging"); !slices.EqualFunc(got, []Connection{{Secret: want}}, equalConnection) {
		t.Fatalf("keys output: got %v", got)
	}
	for _, file := range []string{
		"producers: {staging: " + pgProducer + "}\noutputs: {identity: {serviceAccountField: sa}}\n",
		"producers: {staging: " + pgProducer + "}\nrendersOn: control-plane\noutputs: {keys: [host], secretStore: oci://reg.example/offerings/vault@" + c1 + "}\n",
	} {
		r := withProducers(offeringRef(c3, pgSchema, false), file)
		if got := ConnectionSecrets(svc, consumer(c2, "", r), "staging"); len(got) != 0 {
			t.Errorf("%q: got %v", file, got)
		}
	}
	cache := offeringRef(c3, pgSchema, false)
	cache.Name = "cache"
	if got := ConnectionSecrets(svc, consumer(c2, "", offeringRef(c3, pgSchema, false), cache), "staging"); len(got) != 2 ||
		got[0].Secret != ResourceName("", "invoices", "cache", "staging") || got[1].Secret != want {
		t.Fatalf("two configurations: got %v", got)
	}
	if got := ConnectionSecrets(svc, Revision{Digest: c1Digest, Err: "unreadable"}, "staging"); got != nil {
		t.Fatalf("unreadable: got %v", got)
	}
}

// TestConnectionPatchExact: the patch is one exact strategic-merge entry
// adding each Secret to the container named like the service, the same
// bytes for the same input, and nothing for no Secret.
func TestConnectionPatchExact(t *testing.T) {
	svc, w := ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}
	p := ConnectionPatch(svc, w, []Connection{{Secret: "a"}, {Secret: "b"}})
	want := `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices"},"spec":{"template":{"spec":{"containers":[{"envFrom":[{"secretRef":{"name":"a"}},{"secretRef":{"name":"b"}}],"name":"invoices"}]}}}}`
	if p["patch"] != want || p["target"].(map[string]any)["kind"] != "Deployment" || p["target"].(map[string]any)["name"] != "invoices" {
		t.Fatalf("got %v", p)
	}
	if ConnectionPatch(svc, w, nil) != nil {
		t.Fatal("no Secret is no patch")
	}
}

// TestIntentCarriesAllowlist: the intent of an offering naming its
// producers carries its allowlist as group/kind, and the workload's
// ServiceAccount only for an identity output; an offering with no
// producers file carries neither.
func TestIntentCarriesAllowlist(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	for _, tc := range []struct {
		file, sa string
		creates  []string
	}{
		{"producers: {staging: " + pgProducer + "}\ncreates: [{group: rds.aws.upbound.io, version: v1beta1, kind: Instance}, {version: v1, kind: ConfigMap}]\n", "", []string{"rds.aws.upbound.io/Instance", "ConfigMap"}},
		{"producers: {staging: " + pgProducer + "}\noutputs: {identity: {serviceAccountField: sa}}\n", "invoices-sa", nil},
	} {
		to := consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), tc.file))
		p, err := ProvisionIntentOf("cid", svc, placed(t, to), to, "invoices-sa")
		if err != nil || !slices.Equal(p.Changes[0].Creates, tc.creates) || p.Changes[0].ServiceAccount != tc.sa {
			t.Errorf("%q: got %+v %v", tc.file, p.Changes, err)
		}
	}
	to := invoicesRevision()
	p, _ := ProvisionIntentOf("cid", svc, provisioned(t, to, Succeeded), to, "invoices-sa")
	if p.Changes[0].Creates != nil || p.Changes[0].ServiceAccount != "" ||
		p.Changes[0].ConnectionSecret != ResourceName("", "invoices", p.Changes[0].Configuration, p.Environment) {
		t.Fatalf("no producers file: got %+v", p.Changes[0])
	}
}

// TestIdentityOutputBindsServiceAccount: an identity output hands the
// adapter the workload's ServiceAccount, and no connection Secret is wired.
func TestIdentityOutputBindsServiceAccount(t *testing.T) {
	to := consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), "producers: {staging: "+pgProducer+"}\noutputs: {identity: {serviceAccountField: spec.sa}}\n"))
	p, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, placed(t, to), to, "invoices")
	if err != nil || p.Changes[0].ServiceAccount != "invoices" || p.Changes[0].ConnectionSecret != "" || ConnectionSecrets(ServiceRef{Name: "invoices"}, to, "staging") != nil {
		t.Fatalf("got %+v %v", p, err)
	}
}

func equalConnection(a, b Connection) bool {
	return a.Secret == b.Secret && slices.Equal(a.Keys, b.Keys)
}

// TestConnectionPatchRemapsKeys: a connection whose adapter renames keys
// is read key by key from the XR's own Secret: an env var per canonical
// key from the platform key, and a volume whose items project each
// platform key at its canonical path; a connection read whole stays an
// envFrom entry beside it.
func TestConnectionPatchRemapsKeys(t *testing.T) {
	svc, w := ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}
	p := ConnectionPatch(svc, w, []Connection{{Secret: "cache"},
		{Secret: "db", Keys: []ConnectionKey{{Canonical: "host", Platform: "host"}, {Canonical: "user", Platform: "username"}}}})
	want := `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices"},"spec":{"template":{"spec":{"containers":[{` +
		`"env":[{"name":"host","valueFrom":{"secretKeyRef":{"key":"host","name":"db"}}},{"name":"user","valueFrom":{"secretKeyRef":{"key":"username","name":"db"}}}],` +
		`"envFrom":[{"secretRef":{"name":"cache"}}],"name":"invoices"}],` +
		`"volumes":[{"name":"db","secret":{"items":[{"key":"host","path":"host"},{"key":"username","path":"user"}],"secretName":"db"}}]}}}}`
	if p["patch"] != want {
		t.Fatalf("got %s", p["patch"])
	}
}

// TestBrownfieldAdapterKeyMap: an adapter whose platform Secret says
// username for the interface's user maps it in the environment it is
// bound in, reading the XR's own Secret; an adapter with no keyMap reads
// the Secret whole.
func TestBrownfieldAdapterKeyMap(t *testing.T) {
	cnpg := cnpgFixture(t)
	cnpg.Files["producers.yaml"] = []byte(strings.Replace(string(cnpg.Files["producers.yaml"]),
		"outputs: {keys: [host, port, user, password, cloudnativepg.arn]}", "outputs: {keys: [host, port, user, password, cloudnativepg.arn], keyMap: {user: username}}", 1))
	cnpg = bundleOf(t, cnpg.Files)
	to := consumer(c2, "", cnpgByDefault(t, c3, cnpg))
	to.Bundle.Contract.Environments = append(to.Bundle.Contract.Environments, contract.Environment{Name: "production", File: "staging.yaml"})
	svc := ServiceRef{Name: "invoices"}
	got := ConnectionSecrets(svc, to, "staging")
	want := []ConnectionKey{{"cloudnativepg.arn", "cloudnativepg.arn"}, {"host", "host"}, {"password", "password"}, {"port", "port"}, {"user", "username"}}
	if len(got) != 1 || got[0].Secret != ResourceName("", "invoices", "database", "staging") || !slices.Equal(got[0].Keys, want) {
		t.Fatalf("staging: %+v", got)
	}
	if got := ConnectionSecrets(svc, to, "production"); len(got) != 1 || got[0].Keys != nil {
		t.Fatalf("production: %+v", got)
	}
}
