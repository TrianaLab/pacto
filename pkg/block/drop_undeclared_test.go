package block

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// dropAdapter is an adapter bundle whose extensions schema declares props.
func dropAdapter(props string) *contract.Bundle {
	return &contract.Bundle{
		Contract: &contract.Contract{Service: contract.Service{Name: "a", Implements: &contract.Implements{Ref: "oci://r/i@sha256:" + strings.Repeat("1", 64), Adapter: "a"}},
			Configurations: []contract.Configuration{{Name: contract.ExtensionsConfiguration, Schema: "ext.json"}}},
		FS: fstest.MapFS{"ext.json": {Data: []byte(`{"properties":` + props + `}`)}},
	}
}

// TestDropUndeclared: the one rule of an adapter switch (builder round 10
// B6), for every planner of an offering binding.
func TestDropUndeclared(t *testing.T) {
	ref := "oci://r/a@sha256:" + strings.Repeat("2", 64)
	file := []byte("adapter: " + ref + "\nadapters:\n  prod:\n    ref: " + ref + "\n    values: {region: x, size: 1}\n")
	read := func(Ref) *contract.Bundle { return dropAdapter(`{"size":{"type":"integer"}}`) }
	out, notes := DropUndeclared(file, map[string]any{"adapters.prod.ref": ref}, read)
	if strings.Contains(string(out), "region") || !strings.Contains(string(out), "size") || len(notes) != 1 ||
		notes[0].Path != "adapters.prod.values.region" || notes[0].Message != "region will be removed: no adapter bound there takes it" {
		t.Fatalf("%+v\n%s", notes, out)
	}
	for name, tc := range map[string]struct {
		file []byte
		set  map[string]any
		read func(Ref) *contract.Bundle
	}{
		"a value edit is no switch":            {file, map[string]any{"adapters.prod.values.size": 2}, read},
		"a value the edit sets stays":          {file, map[string]any{"adapter": ref, "adapters.prod.values.region": "y"}, read},
		"an adapter that does not read":        {file, map[string]any{"adapter": ref}, func(Ref) *contract.Bundle { return nil }},
		"a bundle that is no adapter":          {file, map[string]any{"adapter": ref}, func(Ref) *contract.Bundle { return &contract.Bundle{Contract: &contract.Contract{}} }},
		"an unpinned adapter":                  {[]byte("adapter: oci://r/a:1.0.0\nadapterValues: {region: x}\n"), map[string]any{"adapter": "oci://r/a:1.0.0"}, read},
		"a producers file that does not parse": {[]byte("adapter: [\n"), map[string]any{"adapter": ref}, read},
	} {
		got, notes := DropUndeclared(tc.file, tc.set, tc.read)
		if len(notes) != 0 || string(got) != string(tc.file) {
			t.Errorf("%s: %+v\n%s", name, notes, got)
		}
	}
}
