package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
	(&Service{}).ciGoldenPaths(t.Context(), p, []*ciFolder{f, plain}, snap)
	if len(p.GoldenPaths) != 1 {
		t.Fatalf("golden paths = %+v", p.GoldenPaths)
	}
	g := p.GoldenPaths[0]
	if !usageByRevisionOK(g) {
		t.Fatalf("change = %+v", g)
	}
	// Two services behind with no bundle to read: none sampled, unknown.
	if g.Total != 2 || g.Sampled != 0 || !slices.Contains(g.Unchecked, ci.UncheckedUpgrade) {
		t.Errorf("upgrade with no readable bundle: %+v", g)
	}

	p = &ci.Plan{}
	(&Service{}).ciGoldenPaths(t.Context(), p, []*ciFolder{f}, nil)
	if g := p.GoldenPaths[0]; g.Usage != nil || !slices.Contains(g.Unchecked, ci.UncheckedUsage) || !slices.Contains(g.Unchecked, ci.UncheckedUpgrade) {
		t.Fatalf("no snapshot must leave usage unknown: %+v", g)
	}
	if newServiceFiles(nil) != nil {
		t.Fatal("newServiceFiles(nil)")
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

// pathBundle is a golden path bundle holding files.
func pathBundle(version string, files map[string]string) *contract.Bundle {
	fsys := fstest.MapFS{"pacto.yaml": {Data: []byte("pactoVersion: \"2.4\"\n")}}
	for n, d := range files {
		fsys[n] = &fstest.MapFile{Data: []byte(d)}
	}
	return &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "go-http", Version: version, Template: &contract.Template{}}}, FS: fsys}
}

// TestGoldenPathUpgradeSampleBounded: the upgrade merges over at most 20 of
// the services behind the path, by name, counting per file the services that
// merge cleanly and those that conflict; a service on the new revision is
// never sampled and one whose bundle cannot be read is skipped.
func TestGoldenPathUpgradeSampleBounded(t *testing.T) {
	path := fleet.NewServiceKeyDomain("ghcr.io/acme", "go-http")
	snap := &fleet.FleetSnapshot{
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
			"p1": {Version: "1.0.0", ResolvedRef: "oci://ghcr.io/acme/go-http:1.0.0"},
			"p2": {Version: "1.1.0", ResolvedRef: "oci://ghcr.io/acme/go-http:1.1.0"},
		},
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{"current": {Name: "current", Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "p2"}}},
	}
	for i := range 25 {
		name := fmt.Sprintf("svc%02d", i)
		rev := fleet.RevisionKey("r" + name)
		snap.Revisions[rev] = &fleet.ContractRevision{Version: "1.0.0", ResolvedRef: "ghcr.io/acme/" + name + ":1.0.0"}
		snap.Services[fleet.ServiceKey(name)] = &fleet.ServiceRecord{Name: name, Revisions: []fleet.RevisionKey{rev}, Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "p1"}}
	}
	base := pathBundle("1.0.0", map[string]string{"README.md": "a\nb\nc\n"})
	store := &mockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		switch {
		case ref == "ghcr.io/acme/go-http:1.0.0":
			return base, nil
		case ref == "ghcr.io/acme/svc00:1.0.0":
			return nil, errors.New("gone")
		case ref < "ghcr.io/acme/svc10":
			return pathBundle("1.0.0", map[string]string{"README.md": "a\nb\nX\n"}), nil // edits the line the path changes
		}
		return pathBundle("1.0.0", map[string]string{"README.md": "A\nb\nc\n"}), nil
	}}
	f := &ciFolder{row: ci.Row{Changed: "yes", Repository: "ghcr.io/acme/go-http"}, b: pathBundle("1.1.0", map[string]string{"README.md": "a\nb\nC\n"}), base: base}
	p := &ci.Plan{}
	(&Service{BundleStore: store}).ciGoldenPaths(t.Context(), p, []*ciFolder{f}, snap)
	g := p.GoldenPaths[0]
	// svc00..svc19 are the 20 by name; svc00 is unreadable, svc01..svc09 conflict.
	if g.Total != 25 || g.Sampled != 19 || g.Conflicted != 9 || len(g.Files) != 1 || g.Files[0].Path != "README.md" ||
		g.Files[0].Clean != 10 || g.Files[0].Conflict != 9 || g.Files[0].ConflictNames[0] != "svc01" || len(g.Unchecked) != 0 {
		t.Fatalf("sample = %+v", g)
	}
}

// TestNarrowedVariableIsBreaking: a template variable that admits fewer
// values is a breaking variable change; one that only widens is compatible.
func TestNarrowedVariableIsBreaking(t *testing.T) {
	schema := func(max int) string {
		return fmt.Sprintf(`{"type":"object","properties":{"replicas":{"type":"integer","maximum":%d},"tier":{"type":"string"}}}`, max)
	}
	base := pathBundle("1.0.0", map[string]string{"template/variables.schema.json": schema(10)})
	narrowed := &ciFolder{row: ci.Row{Changed: "yes"}, b: pathBundle("1.1.0", map[string]string{"template/variables.schema.json": schema(5)}), base: base}
	p := &ci.Plan{}
	(&Service{}).ciGoldenPaths(t.Context(), p, []*ciFolder{narrowed}, nil)
	v := p.GoldenPaths[0].Variables
	if v == nil || v.BreakingTotal != 1 || v.Breaking[0].Path != "service.template.variables.replicas" || !strings.Contains(v.Breaking[0].Reason, "ParameterOutOfRange") {
		t.Fatalf("narrowed = %+v", v)
	}
	widened := &ciFolder{row: ci.Row{Changed: "yes"}, b: pathBundle("1.1.0", map[string]string{"template/variables.schema.json": schema(20)}), base: base}
	same := &ciFolder{row: ci.Row{Changed: "yes"}, b: base, base: base}
	p = &ci.Plan{}
	(&Service{}).ciGoldenPaths(t.Context(), p, []*ciFolder{widened, same}, nil)
	if v := p.GoldenPaths[0].Variables; v == nil || v.BreakingTotal != 0 || v.CompatibleTotal != 1 || p.GoldenPaths[1].Variables != nil {
		t.Fatalf("widened = %+v, same = %+v", v, p.GoldenPaths[1].Variables)
	}
}

// TestSensitiveTemplateFileFlagged: a revision that adds, changes or
// removes a CI workflow, code owners, a Dockerfile or a file naming a secret
// lists each as TemplateFileSensitive; an unchanged sensitive file and a
// plain file are not listed.
func TestSensitiveTemplateFileFlagged(t *testing.T) {
	base := pathBundle("1.0.0", map[string]string{"Dockerfile": "FROM a\n", "CODEOWNERS": "* @a\n", "deploy.yaml": "x: 1\n", "README.md": "a\n"})
	next := pathBundle("1.1.0", map[string]string{"Dockerfile": "FROM a\n", ".github/workflows/ci.yml": "on: push\n",
		"deploy.yaml": "valueFrom:\n  secretKeyRef: {}\n", "README.md": "b\n", "skeletons/go/.github/workflows/pr.yml": "on: pull_request_target\n"})
	p := &ci.Plan{}
	(&Service{}).ciGoldenPaths(t.Context(), p, []*ciFolder{{row: ci.Row{Changed: "yes"}, b: next, base: base}}, nil)
	var got []string
	for _, r := range p.GoldenPaths[0].Sensitive {
		if r.Code != refusal.TemplateFileSensitive || r.Subject != r.Path {
			t.Fatalf("refusal %+v", r)
		}
		got = append(got, r.Path)
	}
	if !slices.Equal(got, []string{".github/workflows/ci.yml", "CODEOWNERS", "deploy.yaml", "skeletons/go/.github/workflows/pr.yml"}) {
		t.Fatalf("sensitive = %v", got)
	}
}

// TestGoldenPathUpgradeSampleSkips: a service whose skeleton the path no
// longer offers or whose recorded revision cannot be pulled is not sampled;
// a file the path drops counts as a conflict.
func TestGoldenPathUpgradeSampleSkips(t *testing.T) {
	path := fleet.NewServiceKeyDomain("ghcr.io/acme", "go-http")
	go1 := &contract.Contract{Service: contract.Service{Origin: &contract.Origin{Skeleton: "go"}}}
	snap := &fleet.FleetSnapshot{
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
			"p0": {Version: "0.9.0", ResolvedRef: "ghcr.io/acme/go-http:0.9.0"}, "p1": {Version: "1.0.0", ResolvedRef: "ghcr.io/acme/go-http:1.0.0"},
			"r1": {Version: "1.0.0", ResolvedRef: "ghcr.io/acme/s1:1.0.0", Contract: go1},
			"r2": {Version: "1.0.0", ResolvedRef: "ghcr.io/acme/s2:1.0.0"}, "r3": {Version: "1.0.0", ResolvedRef: "ghcr.io/acme/s3:1.0.0"},
		},
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
			"s1": {Name: "s1", Revisions: []fleet.RevisionKey{"r1"}, Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "p1"}},
			"s2": {Name: "s2", Revisions: []fleet.RevisionKey{"r2"}, Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "p0"}},
			"s3": {Name: "s3", Revisions: []fleet.RevisionKey{"r3"}, Origin: &fleet.ServiceOrigin{GoldenPath: path, Revision: "p1"}},
		},
	}
	base := pathBundle("1.0.0", map[string]string{"old.txt": "o\n"})
	store := &mockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		switch ref {
		case "ghcr.io/acme/go-http:0.9.0":
			return nil, errors.New("gone")
		case "ghcr.io/acme/go-http:1.0.0":
			return base, nil
		}
		return pathBundle("1.0.0", map[string]string{"old.txt": "o\n"}), nil
	}}
	f := &ciFolder{row: ci.Row{Changed: "yes", Repository: "ghcr.io/acme/go-http"}, b: pathBundle("1.1.0", nil), base: base}
	p := &ci.Plan{}
	(&Service{BundleStore: store}).ciGoldenPaths(t.Context(), p, []*ciFolder{f}, snap)
	g := p.GoldenPaths[0]
	if g.Total != 3 || g.Sampled != 1 || g.Conflicted != 1 || len(g.Files) != 1 || g.Files[0].Path != "old.txt" || g.Files[0].ConflictNames[0] != "s3" {
		t.Fatalf("sample = %+v", g)
	}
}
