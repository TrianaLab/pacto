package block

import (
	"context"
	"errors"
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

// TestEveryPublishingKernelReadsItsSigner: the only kernel built with
// planners is internal/app's BlockKernel, and it reads the caller's signer
// (Options.Signer), so every write entry point (the CLI, MCP, the
// dashboard and the seed registry all take their kernel from it) passes
// Decide; a new kernel constructed anywhere else fails here.
func TestEveryPublishingKernelReadsItsSigner(t *testing.T) {
	allowed := map[string]string{
		"internal/app/block.go":          "Signer: s.blockSigner",
		"pkg/dashboard/fleet_product.go": "block.NewKernel(block.Options{})", // no planners: it publishes nothing
	}
	root := "../.."
	seen := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			return skipDir(rel, d.Name())
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(raw), "block.NewKernel(") {
			return err
		}
		seen++
		if want, ok := allowed[filepath.ToSlash(rel)]; !ok || !strings.Contains(string(raw), want) {
			t.Errorf("%s builds a block kernel that does not read the caller's signer: take it from app.Service.BlockKernel", rel)
		}
		return nil
	})
	if err != nil || seen < 2 {
		t.Fatalf("scan: %v (%d files)", err, seen)
	}
}

// skipDir skips what holds no source the module builds: dependencies,
// fixtures, hidden folders, the examples and the e2e tests.
func skipDir(rel, name string) error {
	if name == "node_modules" || name == "testdata" || strings.HasPrefix(name, ".") && rel != "." || rel == "examples" || rel == "tests" {
		return filepath.SkipDir
	}
	return nil
}
