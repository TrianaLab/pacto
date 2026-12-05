package catalogpack

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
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
		{Name: "go-http", Kind: KindTemplate, Ref: "ghcr.io/x/catalog/go-http@" + dg, Version: "1.0.0", References: []string{"postgresql"}},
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
