package block

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// needsPersonPlanner plans every change as needing the person codes it
// holds, and records what it was asked to publish.
type needsPersonPlanner struct {
	needs     []refusal.Code
	approvals []Approval
}

func (n *needsPersonPlanner) Plan(_ context.Context, c Change) (Plan, error) {
	return Plan{Declarations: []byte("service: " + c.Name), IntentDigest: "sha256:intent", NeedsPerson: n.needs}, nil
}

func (n *needsPersonPlanner) Publish(_ context.Context, p Plan, a Approval) (Ref, error) {
	n.approvals = append(n.approvals, a)
	version := "1.2.2"
	if a.Agent {
		version = "draft-1"
	}
	return Ref{Repo: "reg.io/acme/" + p.Name, Version: version, Digest: "sha256:out"}, nil
}

// TestDecideIsTheOneWriteGate is the property every write entry point
// relies on, since each one (pacto block publish with or without --draft,
// pacto block preview, pacto_block_publish and its preview, the
// dashboard's publish and pacto block starter) publishes through
// Kernel.Publish: for every signer, with and without the agent flag, and
// for every code the catalog marks person (and none), a key or no signer
// never reaches a planner as a person's approval, a plan that needs a
// person is never published by one that names no person, and what Publish
// reports is what the planner wrote (unified audit R12-13).
func TestDecideIsTheOneWriteGate(t *testing.T) {
	codes := personCodes(t)
	for _, s := range []Signer{SignerPerson, SignerKey, SignerNone, SignerRelease} {
		for _, agent := range []bool{false, true} {
			for _, needs := range codes {
				decideOnce(t, s, agent, needs)
			}
		}
	}
}

// personCodes is every code the catalog marks person, each alone, and none.
func personCodes(t *testing.T) [][]refusal.Code {
	t.Helper()
	codes := [][]refusal.Code{nil}
	for _, f := range refusal.Families {
		for _, c := range refusal.CodesOf(f) {
			if e, _ := refusal.Lookup(c); e.Person {
				codes = append(codes, []refusal.Code{c})
			}
		}
	}
	if len(codes) < 5 {
		t.Fatal("the catalog marks almost no code person: the scan no longer reads it")
	}
	return codes
}

// decideOnce publishes one plan that needs needs through a kernel whose
// caller signs as s, and checks the gate held it or wrote what it should.
func decideOnce(t *testing.T, s Signer, agent bool, needs []refusal.Code) {
	t.Helper()
	pl := &needsPersonPlanner{needs: needs}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}, Signer: func(context.Context, Kind) Signer { return s }})
	p := Plan{Kind: KindService, Name: "postgresql", Change: Change{Kind: KindService, Name: "postgresql"}, IntentDigest: "sha256:intent"}
	r, err := k.Publish(t.Context(), p, Approval{Agent: agent, OnBehalfOf: "ana"})
	noPerson := agent || s == SignerKey || s == SignerNone || s == SignerRelease && len(needs) > 0
	held := (*HeldForPerson)(nil)
	switch {
	case noPerson && len(needs) > 0:
		if !errors.As(err, &held) || len(pl.approvals) != 0 || r != (Ref{}) {
			t.Errorf("%s agent=%t %v: wrote %+v (%v), want held with nothing written", s, agent, needs, r, err)
		}
	case err != nil:
		t.Errorf("%s agent=%t %v: %v", s, agent, needs, err)
	case len(pl.approvals) != 1 || pl.approvals[0].Agent != noPerson:
		t.Errorf("%s agent=%t %v: the planner saw %+v", s, agent, needs, pl.approvals)
	case noPerson && !strings.HasPrefix(r.Version, "draft-"):
		t.Errorf("%s agent=%t %v: published %+v, want a draft", s, agent, needs, r)
	}
}

// TestEveryPublishingKernelReadsItsSigner: a kernel that publishes (its
// Options name planners) reads the caller's signer (Options.Signer), so
// Decide judges every write entry point by who signs it; a kernel with no
// planners publishes nothing and needs none. The rule is judged on the code:
// every block.NewKernel call in the repository's Go (the demo and the e2e
// tests' included) is found in its syntax tree, its Options traced to the
// literal and the field assignments that build them, and a publishing
// kernel that never sets Signer fails here.
func TestEveryPublishingKernelReadsItsSigner(t *testing.T) {
	root := "../.."
	kernels := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// tooling that holds no Go the repository builds: installed
			// dependencies and version-control or editor folders
			if d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		n, err := checkKernelSigners(t, root, path)
		kernels += n
		return err
	})
	if err != nil || kernels < 3 {
		t.Fatalf("scan: %v (%d kernels)", err, kernels)
	}
}

// checkKernelSigners checks every block kernel the Go file at path builds
// sets Options.Signer when it publishes, and counts them.
func checkKernelSigners(t *testing.T, root, path string) (int, error) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "NewKernel(") {
		return 0, err
	}
	f, err := parser.ParseFile(token.NewFileSet(), path, raw, 0)
	if err != nil {
		return 0, nil // a fixture that is not Go the compiler builds
	}
	rel, _ := filepath.Rel(root, path)
	kernels := 0
	for _, k := range publishingKernels(f) {
		kernels++
		if k.publishes && !k.signer {
			t.Errorf("%s: %s builds a block kernel with planners that never sets Options.Signer: read the caller's signer (internal/app Service.blockSigner)", rel, k.at)
		}
	}
	return kernels, nil
}

// kernelBuild is one block.NewKernel call: whether its Options name
// planners and a signer.
type kernelBuild struct {
	at                string
	publishes, signer bool
}

// publishingKernels finds every NewKernel call in f and traces its Options:
// a literal passed in place, or a variable of the enclosing function built
// from a literal and field assignments (o.Signer = ...).
func publishingKernels(f *ast.File) []kernelBuild {
	var out []kernelBuild
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 || !isNewKernel(call.Fun) {
				return true
			}
			k := kernelBuild{at: fn.Name.Name}
			switch a := call.Args[0].(type) {
			case *ast.CompositeLit:
				k.publishes, k.signer = optionFields(a)
			case *ast.Ident:
				k.publishes, k.signer = traceOptions(fn.Body, a.Name)
			}
			out = append(out, k)
			return true
		})
	}
	return out
}

func isNewKernel(e ast.Expr) bool {
	switch f := e.(type) {
	case *ast.SelectorExpr:
		return f.Sel.Name == "NewKernel"
	case *ast.Ident:
		return f.Name == "NewKernel"
	}
	return false
}

// optionFields reads which of Planners and Signer an Options literal sets.
func optionFields(c *ast.CompositeLit) (planners, signer bool) {
	for _, e := range c.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				planners = planners || id.Name == "Planners"
				signer = signer || id.Name == "Signer"
			}
		}
	}
	return planners, signer
}

// traceOptions reads the Options a variable of body is built with: the
// literal it is declared or assigned from and its field assignments.
func traceOptions(body *ast.BlockStmt, name string) (planners, signer bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			if i >= len(as.Rhs) {
				break
			}
			switch x := l.(type) {
			case *ast.Ident:
				if c, ok := as.Rhs[i].(*ast.CompositeLit); ok && x.Name == name {
					p, s := optionFields(c)
					planners, signer = planners || p, signer || s
				}
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == name {
					planners = planners || x.Sel.Name == "Planners"
					signer = signer || x.Sel.Name == "Signer"
				}
			}
		}
		return true
	})
	return planners, signer
}
