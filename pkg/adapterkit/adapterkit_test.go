package adapterkit

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const ifaceRef = "ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:5e1c000000000000000000000000000000000000000000000000000000000000"

func load(t *testing.T, dir string) Bundle {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(filepath.Join("testdata", dir), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(filepath.Join("testdata", dir), p)
		files[filepath.ToSlash(rel)], err = os.ReadFile(p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(files["pacto.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	return Bundle{Contract: c, Files: files}
}

// with is a copy of b whose file p has its first old swapped for new.
func with(b Bundle, p, old, new string) Bundle {
	files := maps.Clone(b.Files)
	files[p] = []byte(strings.Replace(string(files[p]), old, new, 1))
	c := *b.Contract
	return Bundle{Ref: b.Ref, Contract: &c, Files: files, Signer: b.Signer}
}

func codes(r Report) []refusal.Code {
	var out []refusal.Code
	for _, re := range r.Refusals {
		out = append(out, re.Code)
	}
	return out
}

func TestStatic(t *testing.T) {
	iface := load(t, "interface")
	iface.Ref, iface.Signer = ifaceRef, "pacto release"
	rds, bf := load(t, "aws-rds"), load(t, "acme-xpostgres")
	const prod = "producers.yaml"
	weaker := with(rds, prod, "", "")
	weaker.Contract.State = &contract.State{Type: "stateful", Persistence: contract.Persistence{Scope: "shared", Durability: "persistent"}, DataCriticality: "low"}
	noState := with(rds, prod, "", "")
	noState.Contract.State = nil
	otherSlug := with(rds, prod, "", "")
	otherSlug.Contract.Service.Implements = &contract.Implements{Ref: "oci://ghcr.io/acme/interfaces/mysql@sha256:5e1c000000000000000000000000000000000000000000000000000000000000", Adapter: "awsRds"}
	otherDigest := with(rds, prod, "", "")
	otherDigest.Contract.Service.Implements = &contract.Implements{Ref: "oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:" + strings.Repeat("9", 64), Adapter: "awsRds"}
	noKey := with(rds, prod, "", "")
	noKey.Contract.Service.Implements = nil
	noFile := with(rds, prod, "", "")
	delete(noFile.Files, prod)
	classless := with(iface, "configuration/provisioning.schema.json", `"class": {"type": "string", "enum": ["small", "medium", "large"], "x-pacto-tier": "contract"},`, "")
	stateless := with(rds, prod, "", "")
	stateless.Contract.State = &contract.State{Type: "stateless"}
	ephemeral := with(rds, prod, "", "")
	ephemeral.Contract.State = &contract.State{Type: "stateful", Persistence: contract.Persistence{Scope: "shared", Durability: "ephemeral"}, DataCriticality: "high"}
	local := with(rds, prod, "", "")
	local.Contract.State = &contract.State{Type: "stateful", Persistence: contract.Persistence{Scope: "local", Durability: "persistent"}, DataCriticality: "high"}
	claimed := with(iface, "docs.md", "", "")
	claimed.Contract.Readiness = &contract.Readiness{Claims: []contract.ReadinessClaim{{ID: "pitr"}}}
	queue := with(iface, "docs.md", "", "")
	queue.Contract.Interfaces = []contract.Interface{{Name: "messages", Guarantees: &contract.Guarantees{Delivery: "at-least-once"}}, {Name: "admin"}}
	noIface := iface
	noIface.Contract = &contract.Contract{Service: iface.Contract.Service}
	for _, tc := range []struct {
		name    string
		iface   Bundle
		adapter Bundle
		want    refusal.Code // "" is conformant
	}{
		{"starter adapter conforms", iface, rds, ""},
		{"brownfield adapter conforms", iface, bf, ""},
		{"no interface block", noIface, rds, refusal.AdapterInterfaceMismatch},
		{"no adapter key", iface, noKey, refusal.AdapterInterfaceMismatch},
		{"no producers file", iface, noFile, refusal.AdapterCoreUnmapped},
		{"unreadable producers file", iface, with(rds, prod, "creates:", "nope: 1\ncreates:"), refusal.ContractInvalid},
		{"target version not served", iface, with(bf, prod, "platform.acme.io/v1alpha1", "platform.acme.io/v2"), refusal.AdapterInterfaceMismatch},
		{"extension field mapped under spec.extensions", iface, with(rds, prod, "creates:", "fields: {extensions.awsRds.region: spec.extensions.awsRds.region}\ncreates:"), ""},
		{"field target outside spec", iface, with(bf, prod, "spec.parameters.pgVersion", "status.pgVersion"), refusal.AdapterFieldTargetInvalid},
		{"field target untyped", iface, with(bf, "crossplane/xrd.yaml", `pgVersion: {type: string, enum: ["17"]}`, `pgVersion: {enum: ["17"]}`), refusal.AdapterFieldTargetInvalid},
		{"format with two placeholders", iface, with(bf, prod, `"{}Gi"`, `"{}{}Gi"`), refusal.AdapterFieldTargetInvalid},
		{"field target of another type", iface, with(bf, prod, `{to: spec.parameters.size, format: "{}Gi"}`, "spec.parameters.size"), refusal.AdapterFieldTargetInvalid},
		{"extensions land nowhere", with(iface, "crossplane/xrd.yaml", "extensions: {type: object, x-kubernetes-preserve-unknown-fields: true}", "x: {type: string}"), rds, refusal.AdapterFieldTargetInvalid},
		{"no class served", iface, with(rds, prod, "{small: postgresql-aws-rds-small, medium: postgresql-aws-rds-medium, large: postgresql-aws-rds-large}", "{}"), refusal.ClassNotOffered},
		{"class-less interface maps default", classless, with(rds, prod, "{small: postgresql-aws-rds-small, medium: postgresql-aws-rds-medium, large: postgresql-aws-rds-large}", "{default: postgresql-aws-rds-small}"), ""},
		{"class-less interface with a class", classless, rds, refusal.ClassNotOffered},
		{"class-less default picks nothing", classless, with(rds, prod, "{small: postgresql-aws-rds-small, medium: postgresql-aws-rds-medium, large: postgresql-aws-rds-large}", "{default: nope}"), refusal.ClassNotOffered},
		{"another state type", iface, stateless, refusal.ProviderCannotSatisfy},
		{"ephemeral", iface, ephemeral, refusal.ProviderCannotSatisfy},
		{"another persistence scope", iface, local, refusal.ProviderCannotSatisfy},
		{"readiness claim missing", claimed, rds, refusal.ProviderCannotSatisfy},
		{"interface guarantee missing", queue, rds, refusal.ProviderCannotSatisfy},
		{"implements another slug", iface, otherSlug, refusal.AdapterInterfaceMismatch},
		{"implements another revision", iface, otherDigest, refusal.AdapterInterfaceMismatch},
		{"target XRD not annotated", iface, with(bf, "crossplane/xrd.yaml", "pacto.trianalab.io/implements: postgresql", "x: y"), refusal.AdapterInterfaceMismatch},
		{"core input unmapped", iface, with(bf, prod, "  version: spec.parameters.pgVersion\n", ""), refusal.AdapterCoreUnmapped},
		{"field target absent", iface, with(bf, prod, "spec.parameters.pgVersion", "spec.parameters.nope"), refusal.AdapterFieldTargetInvalid},
		{"field target under preserve-unknown", iface, with(rds, prod, "creates:", "fields: {version: spec.extensions}\ncreates:"), refusal.AdapterFieldTargetInvalid},
		{"field target under spec.crossplane", iface, with(bf, prod, "spec.parameters.pgVersion", "spec.crossplane.x"), refusal.AdapterFieldTargetInvalid},
		{"field target under writeConnectionSecretToRef", iface, with(bf, prod, "spec.parameters.pgVersion", "spec.writeConnectionSecretToRef.name"), refusal.AdapterFieldTargetInvalid},
		{"field target under providerConfigRef", iface, with(bf, prod, "spec.parameters.pgVersion", "spec.providerConfigRef.name"), refusal.AdapterFieldTargetInvalid},
		{"two sources on one target", iface, with(bf, prod, "spec.parameters.pgVersion", "spec.parameters.size"), refusal.AdapterFieldTargetInvalid},
		{"format into a non-string", iface, with(rds, prod, "creates:", "fields: {storageGi: {to: spec.storageGi, format: \"{}Gi\"}}\ncreates:"), refusal.AdapterFieldTargetInvalid},
		{"source is no core field", iface, with(rds, prod, "creates:", "fields: {nope: spec.storageGi}\ncreates:"), refusal.AdapterFieldTargetInvalid},
		{"core key missing", iface, with(rds, prod, "keys: [host, port, user, password,", "keys: [host, port, user,"), refusal.AdapterOutputMissing},
		{"required status not reported", iface, with(bf, prod, "connection.secretName", "connection.nope"), refusal.AdapterOutputMissing},
		{"unprefixed extra key", iface, with(rds, prod, "awsRds.arn", "arn"), refusal.AdapterOutputUndeclared},
		{"keyMap of no core key", iface, with(bf, prod, "keyMap: {user: username}", "keyMap: {login: username}"), refusal.AdapterOutputUndeclared},
		{"a Secret in creates", iface, with(rds, prod, "kind: Instance}", `kind: Instance}, {kind: Secret}`),
			refusal.ProducerResourceNotAllowed},
		{"creates outside the ceiling", iface, with(rds, prod, "rds.aws.upbound.io", "iam.aws.upbound.io"), refusal.ProducerResourceNotAllowed},
		{"class the interface lacks", iface, with(rds, prod, "large: postgresql-aws-rds-large", "xl: postgresql-aws-rds-large"), refusal.ClassNotOffered},
		{"class picks no Composition", iface, with(rds, prod, "large: postgresql-aws-rds-large", "large: nope"), refusal.ClassNotOffered},
		{"weaker dataCriticality", iface, weaker, refusal.ProviderCannotSatisfy},
		{"no state", iface, noState, refusal.ProviderCannotSatisfy},
		{"extension shadows core", iface, with(rds, "configuration/extensions.schema.json", `"instanceClass"`, `"storageGi"`), refusal.ExtensionShadowsCore},
	} {
		got := codes(Static(tc.iface, tc.adapter))
		if tc.want == "" && len(got) > 0 || tc.want != "" && !slices.Contains(got, tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, Static(tc.iface, tc.adapter).Refusals, tc.want)
		}
	}
}

func TestStaticRecordsServesNarrowsAndGuarantees(t *testing.T) {
	iface := load(t, "interface")
	iface.Ref, iface.Signer = ifaceRef, "pacto release"
	partial := with(load(t, "aws-rds"), "producers.yaml", "{small: postgresql-aws-rds-small, medium: postgresql-aws-rds-medium, large: postgresql-aws-rds-large}", "{small: postgresql-aws-rds-small}")
	r := Static(iface, partial)
	if len(r.Refusals) > 0 || !slices.Equal(r.Serves, []string{"small"}) || len(r.Notes) != 1 || r.Notes[0].Code != refusal.AdapterPartialCoverage {
		t.Fatalf("partial classes: %+v", r)
	}
	bf := Static(iface, load(t, "acme-xpostgres"))
	if !slices.Equal(bf.Narrows, []string{"version: enum [17] of [16 17]"}) {
		t.Fatalf("narrows %v", bf.Narrows)
	}
	if !slices.Equal(bf.Guarantees, []Guarantee{{"state", GuaranteeAttested}}) {
		t.Fatalf("guarantees %v", bf.Guarantees)
	}
}

func TestStaticRecordsHonouredGuarantees(t *testing.T) {
	iface := with(load(t, "interface"), "configuration/provisioning.schema.json", `"type": "object",`, `"type": "object", "x-pacto-restore": ["pointInTime"],`)
	iface.Ref = ifaceRef
	iface.Contract.Readiness = &contract.Readiness{Claims: []contract.ReadinessClaim{{ID: "pitr"}}}
	iface.Contract.Interfaces = []contract.Interface{{Name: "messages", Guarantees: &contract.Guarantees{Delivery: "at-least-once"}}}
	rds := load(t, "aws-rds")
	rds.Contract.Readiness = iface.Contract.Readiness
	rds.Contract.Interfaces = iface.Contract.Interfaces
	r := Static(iface, rds)
	want := []Guarantee{{"state", GuaranteeAttested}, {"readiness.pitr", GuaranteeAttested}, {"interfaces.messages", GuaranteeAttested}, {"restore.pointInTime", GuaranteeAttested}}
	if len(r.Refusals) > 0 || !slices.Equal(r.Guarantees, want) {
		t.Fatalf("%+v", r)
	}
	narrowed := Static(with(iface, "crossplane/xrd.yaml", "storageGi: {type: integer, minimum: 1, maximum: 1000}", "storageGi: {type: integer, minimum: 5, maximum: 100}"), rds)
	if !slices.Equal(narrowed.Narrows, []string{"storageGi: minimum 5", "storageGi: maximum 100"}) {
		t.Fatalf("narrows %v", narrowed.Narrows)
	}
}

func TestExtensionSchemaFindings(t *testing.T) {
	ext := map[string]any{"type": "object", "required": []any{"a"}, "properties": map[string]any{
		"a": map[string]any{"type": "string"}, "b": map[string]any{"type": "string", "x-pacto-owner": "nobody"}}}
	got := codes(Report{Refusals: ExtensionSchemaFindings(ext, nil)})
	if !slices.Equal(got, []refusal.Code{refusal.OfferingSchemaOpen, refusal.ExtensionRequired, refusal.OfferingSchemaOpen}) {
		t.Fatal(got)
	}
}

// TestIdentityNamesTheSigner: the same interface bytes signed by another
// publisher is another interface.
func TestIdentityNamesTheSigner(t *testing.T) {
	iface := load(t, "interface")
	iface.Ref = ifaceRef
	rds := load(t, "aws-rds")
	iface.Signer = "pacto release"
	a := Static(iface, rds).Interface
	iface.Signer = "someone else"
	b := Static(iface, rds).Interface
	if a == b || a.Slug != b.Slug || a.Major != 1 {
		t.Fatalf("identities %+v and %+v", a, b)
	}
}

// TestCanonicalDigest: a registry rewrite of a pinned reference keeps the
// digest, any other byte moves it; a docs change keeps the core digest.
func TestCanonicalDigest(t *testing.T) {
	d := strings.Repeat("a", 64)
	a := CanonicalDigest(map[string][]byte{"pacto.yaml": []byte("ref: oci://ghcr.io/trianalab/x:1.0.0@sha256:" + d)})
	b := CanonicalDigest(map[string][]byte{"pacto.yaml": []byte("ref: oci://registry.acme.io/catalog/x@sha256:" + d)})
	c := CanonicalDigest(map[string][]byte{"pacto.yaml": []byte("ref: oci://registry.acme.io/catalog/x@sha256:" + strings.Repeat("b", 64))})
	if a != b || a == c {
		t.Fatalf("%s %s %s", a, b, c)
	}
	iface := load(t, "interface")
	docs := with(iface, "docs.md", "A PostgreSQL", "Another")
	fixture := with(iface, "conformance/small.yaml", "storageGi: 10", "storageGi: 20")
	if CoreDigest(iface) != CoreDigest(docs) || CoreDigest(iface) == CoreDigest(fixture) {
		t.Fatal("the core digest follows the docs or ignores the fixtures")
	}
}

// TestUnpinnedMatchesThePattern: the run-by-run replacement answers what the
// pattern answers over the whole file, on references in every place a file
// holds them and on random bytes of the characters a reference is made of.
func TestUnpinnedMatchesThePattern(t *testing.T) {
	d := strings.Repeat("a", 64)
	cases := []string{
		"", "no digest here", "ref: oci://ghcr.io/x/y:1.0.0@sha256:" + d + "\nnext: z",
		`{"ref":"reg.io:5000/a/b@sha256:` + d + `","x":"oci://r.io/c@sha256:` + d + `"}`,
		"ref:oci://a.io/b@sha256:" + d + "@sha256:" + d, "x@sha256:" + d, "a.io/b@sha256:" + d[:63] + " tail",
	}
	alpha := "ao.-:/_@sha256:" + d[:8] + " \n\"A"
	for seed := uint32(1); seed < 3000; seed++ {
		b, r := make([]byte, 0, 80), seed
		for range 80 {
			r = r*1664525 + 1013904223
			b = append(b, alpha[r>>24%uint32(len(alpha))])
		}
		cases = append(cases, string(b)+"oci://r.io/x@sha256:"+d)
	}
	for _, c := range cases {
		if got, want := unpinned([]byte(c)), pinnedRef.ReplaceAll([]byte(c), []byte("$5")); !bytes.Equal(got, want) {
			t.Fatalf("%q: got %q, want %q", c, got, want)
		}
	}
}

func TestMissingOutputs(t *testing.T) {
	status := map[string]any{"properties": map[string]any{"a": map[string]any{"type": "integer"}}}
	got := MissingOutputs(status, []string{"k"}, []string{"a", "b"}, []string{"k", "l"}, "string")
	if !slices.Equal(got, []string{"status.a", "status.b", "connection secret key l"}) {
		t.Fatal(got)
	}
}

// TestBrownfieldHashes: a spec hashes alike whatever its key order, the
// target names its cluster, and a changed Composition is drift.
func TestBrownfieldHashes(t *testing.T) {
	a := map[string]any{"spec": map[string]any{"a": 1, "b": 2}}
	b := map[string]any{"metadata": map[string]any{"name": "x"}, "spec": map[string]any{"b": 2, "a": 1}}
	if SpecHash(a) != SpecHash(b) || !strings.HasPrefix(SpecHash(a), "sha256:") {
		t.Fatalf("%s %s", SpecHash(a), SpecHash(b))
	}
	was := BrownfieldOf("uid", a, map[string]map[string]any{"small": a})
	now := BrownfieldOf("uid", a, map[string]map[string]any{"small": {"spec": map[string]any{"a": 3}}})
	if was.Cluster != "uid" || (Proof{Brownfield: &was}).Drift(was) != "" || (Proof{Brownfield: &was}).Drift(now) != "the Composition small changed" {
		t.Errorf("was %+v now %+v", was, now)
	}
}
