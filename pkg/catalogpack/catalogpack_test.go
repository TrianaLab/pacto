package catalogpack

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// encode is p as a pack layer, refused when p is not valid.
func encode(p Pack) ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(p)
}

const dg = "sha256:0000000000000000000000000000000000000000000000000000000000000001"

func valid() Pack {
	return Pack{Name: "starter", Version: "1.2.0", Entries: []Entry{
		{Name: "postgresql", Kind: KindOffering, Ref: "ghcr.io/x/catalog/postgresql@" + dg, Version: "1.0.0"},
		{Name: "go-http", Kind: KindGoldenPath, Ref: "ghcr.io/x/catalog/go-http@" + dg, Version: "1.0.0", References: []string{"postgresql"}},
		{Name: "postgresql", Kind: KindPackage, Ref: "localhost:5000/x/pg@" + dg, Version: "1.0.0"},
	}}
}

func TestPackRoundTrip(t *testing.T) {
	b, err := encode(valid())
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(b)
	if err != nil || p.Entries[1].References[0] != "postgresql" || p.Entries[2].Path() != "crossplane/postgresql" || p.Entries[0].Path() != "postgresql" || p.Entries[0].Repo() != "ghcr.io/x/catalog/postgresql" || p.Entries[0].Digest() != dg {
		t.Fatal(p, err)
	}
}

func TestPackRefusals(t *testing.T) {
	many := valid()
	for i := range MaxEntries {
		many.Entries = append(many.Entries, Entry{Name: fmt.Sprintf("e%d", i), Kind: KindOffering, Ref: "r/x@" + dg, Version: "1.0.0"})
	}
	cases := map[string]func(*Pack){
		"pack name":      func(p *Pack) { p.Name = "Starter" },
		"pack version":   func(p *Pack) { p.Version = "v1" },
		"no entries":     func(p *Pack) { p.Entries = nil },
		"too many":       func(p *Pack) { *p = many },
		"twice":          func(p *Pack) { p.Entries[1].Name = "postgresql"; p.Entries[1].References = nil },
		"entry name":     func(p *Pack) { p.Entries[0].Name = "a_b" },
		"kind":           func(p *Pack) { p.Entries[0].Kind = "chart" },
		"tag only":       func(p *Pack) { p.Entries[0].Ref = "ghcr.io/x/pg:1.0.0" },
		"tag and digest": func(p *Pack) { p.Entries[0].Ref = "ghcr.io/x/pg:1.0.0@" + dg },
		"no path":        func(p *Pack) { p.Entries[0].Ref = "pg@" + dg },
		"bad digest":     func(p *Pack) { p.Entries[0].Ref = "ghcr.io/x/pg@sha256:zz" },
		"other algo":     func(p *Pack) { p.Entries[0].Ref = "ghcr.io/x/pg@sha512:" + strings.Repeat("0", 128) },
		"entry version":  func(p *Pack) { p.Entries[0].Version = "latest" },
		"self":           func(p *Pack) { p.Entries[1].References = []string{"go-http"} },
		"unknown":        func(p *Pack) { p.Entries[1].References = []string{"redis"} },
		"package path":   func(p *Pack) { p.Entries[1].References = []string{"crossplane/redis"} },
		"adapter of no interface": func(p *Pack) {
			p.Entries = append(p.Entries, Entry{Name: "pg-rds", Kind: KindAdapter, Ref: "r/x@" + dg, Version: "1.0.0", Adapter: "awsRds"})
		},
		"adapter key not lowerCamelCase": func(p *Pack) {
			p.Entries = append(p.Entries, Entry{Name: "pg-rds", Kind: KindAdapter, Ref: "r/x@" + dg, Version: "1.0.0", Interface: "postgresql", Adapter: "aws-rds"})
		},
		"offering with an adapter key": func(p *Pack) { p.Entries[0].Adapter = "awsRds" },
		"adapter twice": func(p *Pack) {
			a := Entry{Name: "pg-rds", Kind: KindAdapter, Ref: "r/x@" + dg, Version: "1.0.0", Interface: "postgresql", Adapter: "awsRds"}
			b := a
			b.Name = "pg-rds-2"
			p.Entries = append(p.Entries, a, b)
		},
	}
	for name, mutate := range cases {
		p := valid()
		mutate(&p)
		if _, err := encode(p); err == nil {
			t.Errorf("%s: encoded", name)
		}
	}
}

func TestDecodeIsStrict(t *testing.T) {
	b, _ := encode(valid())
	for name, raw := range map[string]string{
		"unknown field": strings.Replace(string(b), `"name":"starter"`, `"name":"starter","x":1`, 1),
		"trailing":      string(b) + "}",
		"too large":     string(b) + strings.Repeat(" ", MaxBytes),
		"invalid":       `{"name":"starter","version":"1.0.0","entries":[]}`,
	} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Errorf("%s: decoded", name)
		}
	}
}

// TestInterfacesAndAdaptersLandUnderTheirPaths: an interface lands at
// interfaces/<x>, an adapter at adapters/<x>/<kebab key>, and an offering
// references the interface it implements by that path.
func TestInterfacesAndAdaptersLandUnderTheirPaths(t *testing.T) {
	p := valid()
	p.Entries = append(p.Entries,
		Entry{Name: "postgresql", Kind: KindInterface, Ref: "ghcr.io/x/catalog/interfaces/postgresql@" + dg, Version: "1.0.0"},
		Entry{Name: "postgresql-aws-rds", Kind: KindAdapter, Ref: "ghcr.io/x/catalog/adapters/postgresql/aws-rds@" + dg, Version: "1.0.0",
			Interface: "postgresql", Adapter: "awsRds", References: []string{"interfaces/postgresql"}})
	p.Entries[0].References = []string{"interfaces/postgresql", "adapters/postgresql/aws-rds"}
	if _, err := encode(p); err != nil {
		t.Fatal(err)
	}
	if p.Entries[3].Path() != "interfaces/postgresql" || p.Entries[4].Path() != "adapters/postgresql/aws-rds" {
		t.Fatal(p.Entries[3].Path(), p.Entries[4].Path())
	}
}

func TestKebab(t *testing.T) {
	for key, want := range map[string]string{"awsRds": "aws-rds", "cloudnativepg": "cloudnativepg", "envoyAiGateway": "envoy-ai-gateway",
		"natsJetstream": "nats-jetstream", "gcpSecretManager": "gcp-secret-manager"} {
		if got := Kebab(key); got != want {
			t.Errorf("%s: %s", key, got)
		}
	}
}

// TestBundleRefsOncePerAdapter: two classes binding one adapter name it
// once, so pinning or a copy rewrites it once and never doubles the digest;
// the contract's refs come first, the producers file's after; no producers
// file or an unreadable one adds none.
func TestBundleRefsOncePerAdapter(t *testing.T) {
	const kserve = "oci://ghcr.io/trianalab/pacto/catalog/adapters/model/kserve:1.0.0"
	data := []byte("adapterByClass:\n  a: " + kserve + "\n  b: " + kserve + "\n  c: oci://x.test/envoy:1.0.0\n")
	c := &contract.Contract{Service: contract.Service{Implements: &contract.Implements{Ref: "oci://x.test/iface:1.0.0"}}}
	if got, want := BundleRefs(c, data), []string{"oci://x.test/iface:1.0.0", kserve, "oci://x.test/envoy:1.0.0"}; !slices.Equal(got, want) {
		t.Errorf("BundleRefs = %v, want %v", got, want)
	}
	if got := BundleRefs(c, []byte("producer: oci://x.test/pkg:1.0.0\n")); !slices.Equal(got, []string{"oci://x.test/iface:1.0.0", "oci://x.test/pkg:1.0.0"}) {
		t.Errorf("BundleRefs = %v, want the implements ref and the package", got)
	}
	for _, producers := range [][]byte{nil, []byte("price: none\n")} {
		if got := BundleRefs(c, producers); !slices.Equal(got, []string{"oci://x.test/iface:1.0.0"}) {
			t.Errorf("BundleRefs(%q) = %v, want the implements ref alone", producers, got)
		}
	}
}

// TestTemplateKindReadsAsGoldenPath: a pack written before the rename
// still decodes, its template entries as golden paths, with one warning.
func TestTemplateKindReadsAsGoldenPath(t *testing.T) {
	b, _ := encode(valid())
	old := strings.Replace(string(b), `"kind":"golden-path"`, `"kind":"template"`, 1)
	if old == string(b) {
		t.Fatal("no golden path entry to rewrite")
	}
	p, err := Decode([]byte(old))
	if err != nil || p.Entries[1].Kind != KindGoldenPath || !slices.Equal(p.Warnings, []string{"catalog kind template is now golden-path"}) {
		t.Fatal(p.Entries, p.Warnings, err)
	}
	if p, _ := Decode(b); p.Warnings != nil {
		t.Errorf("a pack with no old kind warns %v", p.Warnings)
	}
}

// TestDeclarationEntries: a gate lands under gates/<name>, a ladder under
// ladders/<name>, both are declarations and nothing else is.
func TestDeclarationEntries(t *testing.T) {
	p := valid()
	p.Entries = append(p.Entries,
		Entry{Name: "approval", Kind: KindGate, Ref: "ghcr.io/x/catalog/gates/approval@" + dg, Version: "1.0.0"},
		Entry{Name: "default", Kind: KindLadder, Ref: "ghcr.io/x/catalog/ladders/default@" + dg, Version: "1.0.0"})
	b, err := encode(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(b)
	if err != nil || got.Entries[3].Path() != "gates/approval" || got.Entries[4].Path() != "ladders/default" {
		t.Fatal(got.Entries, err)
	}
	// ponytail: hard-coded on purpose, so a kind added to kinds must be
	// placed here as a bundle, a package or a declaration.
	want := map[string]bool{KindOffering: false, KindGoldenPath: false, KindPackage: false, KindInterface: false, KindAdapter: false,
		KindGate: true, KindLadder: true}
	for _, k := range kinds {
		w, ok := want[k]
		if !ok {
			t.Errorf("kind %s is neither a bundle, a package nor a declaration here", k)
		}
		if Declaration(k) != w {
			t.Errorf("Declaration(%s) = %v, want %v", k, Declaration(k), w)
		}
	}
	if len(want) != len(kinds) {
		t.Errorf("want places %d kinds, kinds lists %d", len(want), len(kinds))
	}
}

// TestKeeps: an import keeps what the target repository holds when it lists
// the entry's version and, on the installation's own starter import, when it
// lists any version (the platform's own wins by name); an empty repository
// is never kept.
func TestKeeps(t *testing.T) {
	for _, c := range []struct {
		held    []string
		starter bool
		want    bool
	}{
		{nil, false, false},
		{nil, true, false},
		{[]string{"1.0.0"}, false, false},
		{[]string{"1.0.0"}, true, true},
		{[]string{"1.0.0", "1.1.0"}, false, true},
	} {
		if got := Keeps(c.held, "1.1.0", c.starter); got != c.want {
			t.Errorf("Keeps(%v, 1.1.0, %v) = %v, want %v", c.held, c.starter, got, c.want)
		}
	}
}
