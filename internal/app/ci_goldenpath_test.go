package app

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestGoldenPathUsageByRevision: the services whose service.origin resolves
// to each revision of the changed golden path, newest revision first by
// semver; a service from another path or with no origin is not counted.
func TestGoldenPathUsageByRevision(t *testing.T) {
	path := fleet.NewServiceKeyDomain("ghcr.io/acme", "go-http")
	other := fleet.NewServiceKeyDomain("ghcr.io/acme", "other")
	snap := &fleet.FleetSnapshot{
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{"r9": {Version: "1.9.0"}, "r10": {Version: "1.10.0"}},
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
			"a": {Name: "billing", Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "r9"}},
			"b": {Name: "accounts", Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "r9"}},
			"c": {Name: "invoices", Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "r10"}},
			"d": {Name: "elsewhere", Origin: &fleet.ServiceOrigin{GoldenPath: other, Revision: "r9"}},
			"e": {Name: "plain"},
		},
	}
	tmpl := &contract.Contract{Service: contract.Service{Name: "go-http", Version: "1.10.0", Template: &contract.Template{}}}
	f := &ciFolder{row: ci.Row{Changed: "yes", Repository: "ghcr.io/acme/go-http"},
		b:    &contract.Bundle{Contract: tmpl, FS: fstest.MapFS{"pacto.yaml": {}, "src/main.go": {}}},
		base: &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Version: "1.9.0"}}}}
	plain := &ciFolder{row: ci.Row{Changed: "yes"}, b: &contract.Bundle{Contract: &contract.Contract{}}}

	p := &ci.Plan{}
	ciGoldenPaths(p, []*ciFolder{f, plain}, snap)
	if len(p.GoldenPaths) != 1 {
		t.Fatalf("golden paths = %+v", p.GoldenPaths)
	}
	g := p.GoldenPaths[0]
	if !usageByRevisionOK(g) {
		t.Fatalf("change = %+v", g)
	}
	for _, part := range []string{ci.UncheckedUpgrade, ci.UncheckedVariables, ci.UncheckedTemplateFiles} {
		if !slices.Contains(g.Unchecked, part) {
			t.Errorf("%s not marked unchecked: %v", part, g.Unchecked)
		}
	}

	p = &ci.Plan{}
	ciGoldenPaths(p, []*ciFolder{f}, nil)
	if g := p.GoldenPaths[0]; g.Usage != nil || !slices.Contains(g.Unchecked, ci.UncheckedUsage) {
		t.Fatalf("no snapshot must leave usage unknown: %+v", g)
	}
	if newServiceFiles(nil) != nil || compareVersions("b", "a") <= 0 {
		t.Fatal("newServiceFiles(nil) or the text fallback")
	}
}

// usageByRevisionOK holds the fixture expectations of
// TestGoldenPathUsageByRevision apart so the test stays under gocyclo 15.
func usageByRevisionOK(g ci.GoldenPathChange) bool {
	return g.From == "1.9.0" && g.To == "1.10.0" && len(g.Usage) == 2 &&
		g.Usage[0].Revision == "1.10.0" && g.Usage[0].Services == 1 &&
		g.Usage[1].Revision == "1.9.0" && g.Usage[1].Services == 2 && g.Usage[1].Names[0] == "accounts" &&
		len(g.NewServiceFiles) == 2 && g.NewServiceFiles[1].Path == "src/main.go"
}
