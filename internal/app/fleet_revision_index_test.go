package app

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/oci"
)

// TestFleetReadsTagsThroughTheRegistryIndex (#637 27j): with RegistryIndex
// a fleet registry source reads a repository's tags through the shared
// index, a tag pushed after the first read included; without it the source
// lists through its store.
func TestFleetReadsTagsThroughTheRegistryIndex(t *testing.T) {
	reg := provenanceTestRegistry(t)
	client := oci.NewClient(anonymous, oci.WithInsecureRegistries(reg.host))
	repo := reg.host + "/acme/orders"
	push := func(v string) {
		raw := "pactoVersion: \"2.6\"\nservice:\n  name: orders\n  version: " + v + "\n  owner: {team: t}\n"
		c, _ := contract.Parse(strings.NewReader(raw))
		if _, err := client.Push(t.Context(), repo+":"+v, &contract.Bundle{Contract: c, RawYAML: []byte(raw), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}}}); err != nil {
			t.Fatal(err)
		}
	}
	push("1.0.0")
	s := &Service{BundleStore: oci.NewCachedStore(client), RegistryIndex: true}
	if src := s.ociSourceFor("registry", nil, FleetOptions{}); src.Tags == nil {
		t.Fatal("the source does not read through the index")
	}
	if src := (&Service{}).ociSourceFor("registry", nil, FleetOptions{}); src.Tags != nil {
		t.Fatal("a Service without RegistryIndex reads through the index")
	}
	if tags, ok := s.revisions.tags(t.Context(), repo); !ok || !slices.Equal(tags, []string{"1.0.0"}) {
		t.Fatalf("%v %v", tags, ok)
	}
	push("1.1.0")
	if tags, ok := s.revisions.tags(t.Context(), repo); !ok || !slices.Equal(tags, []string{"1.0.0", "1.1.0"}) {
		t.Fatalf("after a push: %v %v", tags, ok)
	}
	if _, ok := s.revisions.tags(t.Context(), "not a repository"); ok {
		t.Fatal("an unreadable repository answered")
	}
}
