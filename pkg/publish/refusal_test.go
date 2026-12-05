package publish

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// failedChecks are every failed check of p.
func failedChecks(p Plan) []Check {
	var out []Check
	for _, c := range p.Checks {
		if !c.Passed {
			out = append(out, c)
		}
	}
	return out
}

// TestEveryFailedCheckHasCode: each failing branch of Pacto's checks carries
// a catalog code, its path and a next step.
func TestEveryFailedCheckHasCode(t *testing.T) {
	host, reg := newRegistry(t)
	ctx := context.Background()
	nopub := bundleOf(host, "1.0.0", workloadService)
	nopub.Contract.Publish = nil
	clash := bundleOf(host, "1.0.0", workloadService)
	clash.Contract.Publish.Artifacts[0].Ref = clash.Contract.Publish.Artifacts[1].Ref
	docker := bundleOf(host, "1.0.0", workloadService)
	docker.Contract.Publish.Artifacts[0].Build = contract.PublishBuild{Dockerfile: &contract.DockerfileBuild{Context: "."}}
	off := false
	keyless := bundleOf(host, "1.0.0", workloadService)
	keyless.Contract.Publish.Sign = &contract.PublishSign{Keyless: true, TransparencyLog: &off}
	cases := []struct {
		name string
		reg  Registry
		in   Input
		code refusal.Code
		path string
	}{
		{"publish", reg, Input{Bundle: nopub}, refusal.PublishSectionMissing, "publish"},
		{"sign", reg, Input{Bundle: keyless, Revision: "r"}, refusal.SigningNeedsTransparencyLog, "publish.sign"},
		{"refs", reg, Input{Bundle: clash, Revision: "r"}, refusal.ArtifactRepositoryShared, "publish.artifacts[chart].ref"},
		{"sbom", reg, Input{Bundle: docker, Revision: "r"}, refusal.SBOMNotProduced, "publish.artifacts[api].sbom"},
		{"revision", reg, Input{Bundle: bundleOf(host, "1.0.0", workloadService)}, refusal.RevisionMissing, "--revision"},
		{"version", brokenRegistry{reg, "tags"}, Input{Bundle: bundleOf(host, "1.0.0", workloadService), Revision: "r"}, refusal.RegistryUnreadable, host + "/pacto/payments"},
	}
	for _, c := range cases {
		f := failedChecks(MakePlan(ctx, c.reg, c.in))
		if len(f) != 1 || f[0].Name != c.name || f[0].Code != c.code || f[0].Path != c.path || f[0].Next == "" {
			t.Errorf("%s: %+v", c.name, f)
			continue
		}
		if _, ok := refusal.Lookup(f[0].Code); !ok {
			t.Errorf("%s: %s is not in the catalog", c.name, f[0].Code)
		}
	}
}

// TestNoFailedCheckLiteral: no Check literal in pkg/publish or internal/app
// is a failed one, so every failure goes through Failed and carries a code.
func TestNoFailedCheckLiteral(t *testing.T) {
	for _, dir := range []string{".", "../../internal/app"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, path := range files {
			if !strings.HasSuffix(path, "_test.go") {
				checkLiterals(t, path)
			}
		}
	}
}

// checkLiterals fails every failed Check literal in the file at path.
func checkLiterals(t *testing.T, path string) {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok && fn.Name.Name == "Failed" {
			return false // the one constructor of a failed check
		}
		if lit, ok := n.(*ast.CompositeLit); ok && isCheckType(lit.Type) && len(lit.Elts) > 0 && !passes(lit) {
			t.Errorf("%s: a failed Check literal; build it with Failed so it carries a code", path)
		}
		return true
	})
}

// isCheckType reports whether t names Check or publish.Check.
func isCheckType(t ast.Expr) bool {
	switch x := t.(type) {
	case *ast.Ident:
		return x.Name == "Check"
	case *ast.SelectorExpr:
		return x.Sel.Name == "Check" && x.X.(*ast.Ident).Name == "publish"
	}
	return false
}

// passes reports whether a Check literal sets Passed: true.
func passes(lit *ast.CompositeLit) bool {
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok && kv.Key.(*ast.Ident).Name == "Passed" {
			v, ok := kv.Value.(*ast.Ident)
			return ok && v.Name == "true"
		}
	}
	return false
}

// TestPlanRefusalsPaths: every refusal of a plan names its input, the
// version rule's the closest version, and conflicting or unreadable tags
// refuse too.
func TestPlanRefusalsPaths(t *testing.T) {
	host, reg := newRegistry(t)
	ctx := context.Background()
	if _, err := Apply(ctx, reg, newTools(), Input{Bundle: bundleOf(host, "1.0.0", workloadService), Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	res, err := Apply(ctx, reg, newTools(), Input{Bundle: bundleOf(host, "1.1.0", "job"), Revision: "r2"})
	r, ok := refusal.As(err)
	if !errors.Is(err, ErrNotReady) || !ok || r.Code != refusal.VersionBumpRequired || r.Closest != "2.0.0" {
		t.Fatalf("a refused publish carries its first refusal: %v %+v", err, r)
	}
	rs := res.Plan.Refusals()
	if len(rs) != 1 || rs[0].Path != "service.version" || rs[0].Subject != "payments 1.1.0" {
		t.Fatalf("version rule: %+v", rs)
	}
	p := MakePlan(ctx, brokenRegistry{reg, "pull"}, Input{Bundle: bundleOf(host, "1.1.0", workloadService), Revision: "r"})
	if rs := p.Refusals(); len(rs) != 1 || rs[0].Code != refusal.RegistryUnreadable || rs[0].Path != host+"/pacto/payments:1.0.0" {
		t.Fatalf("baseline unreadable: %+v", rs)
	}
}

// TestPlanRefusalsOfTags: a conflicting tag and an unreadable one refuse.
func TestPlanRefusalsOfTags(t *testing.T) {
	p := Plan{Service: "payments", Version: "1.0.0", Items: []Item{{Ref: "reg/a:1.0.0", State: Conflict, Reason: "held"}, {Ref: "reg/b:1.0.0", State: Unreadable, Reason: "down"}, {State: Absent}}}
	rs := p.Refusals()
	if len(rs) != 2 || rs[0].Code != refusal.VersionConflict || rs[0].Path != "service.version" || rs[0].MCP != "pacto_publish_plan" ||
		rs[1].Code != refusal.RegistryUnreadable || rs[1].Path != "reg/b:1.0.0" || rs[1].MCP != "pacto_publish_plan" {
		t.Fatalf("items: %+v %+v", rs[0], rs[1])
	}
}
