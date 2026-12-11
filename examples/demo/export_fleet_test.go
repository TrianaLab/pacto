//go:build !(js && wasm)

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/examples/demo/orgfleet"
	"github.com/trianalab/pacto/v4/pkg/contract"
)

// TestOrgFleetNamesTheNarrative: the constants orgfleet carries for the
// Compose scenario, which cannot read the narrative's bundles, are the
// narrative's golden path digest and object store.
func TestOrgFleetNamesTheNarrative(t *testing.T) {
	src, err := NewEmbedSource(os.DirFS("bundles"))
	if err != nil {
		t.Fatal(err)
	}
	if got := demoDigest(src, "http-service", "1.0.0"); got != orgfleet.GoldenDigest {
		t.Errorf("http-service 1.0.0 is %s, orgfleet.GoldenDigest says %s", got, orgfleet.GoldenDigest)
	}
	if orgfleet.ObjectStore != demoRegistry+"objectstore" {
		t.Errorf("orgfleet.ObjectStore is %s, want %sobjectstore", orgfleet.ObjectStore, demoRegistry)
	}
}

// TestExportFleetIsTheWASMFleet: export-fleet writes every generated
// service of the organization at each of its revisions, as bundles pacto can
// parse, and two runs write the same bytes, so the Compose and Kubernetes
// demos publish the fleet the WebAssembly demo shows and never move a tag.
func TestExportFleetIsTheWASMFleet(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	clock := demoClock
	t.Cleanup(func() { demoClock = clock })
	for _, d := range []string{a, b} {
		if err := exportFleet(d, "bundles"); err != nil {
			t.Fatal(err)
		}
	}
	tsv, err := os.ReadFile(filepath.Join(a, "fleet.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	services, domains := map[string]bool{}, map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(tsv)), "\n") {
		name, version, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("fleet.tsv line %q is not <service>\\t<version>", line)
		}
		raw, err := os.ReadFile(filepath.Join(a, name, version, "pacto.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		again, _ := os.ReadFile(filepath.Join(b, name, version, "pacto.yaml"))
		if string(raw) != string(again) {
			t.Fatalf("%s %s differs between two exports", name, version)
		}
		c, _, err := contract.ParseDocument(raw)
		if err != nil {
			t.Fatalf("%s %s: %v", name, version, err)
		}
		if _, err := os.Stat(filepath.Join(a, name, version, "interfaces", "openapi.yaml")); err != nil {
			t.Fatalf("%s %s carries no interface: %v", name, version, err)
		}
		services[c.Service.Name], domains[c.Service.Domain] = true, true
	}
	if len(services) != len(orgServices()) || len(domains) < 15 {
		t.Fatalf("exported %d services over %d domains, want all %d generated services over at least 15", len(services), len(domains), len(orgServices()))
	}
}
