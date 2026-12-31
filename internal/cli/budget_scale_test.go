//go:build !race

package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/fleetgen"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestAgentBudgetCLI: every CLI twin of an MCP fleet read, with
// --output-format json, answers within its row of the budget table: its
// output size and its time as the fastest of 7 after one warm-up, over one
// generated snapshot whose build is excluded: at 3000 services always, at
// 10000 with PACTO_SCALE_FULL=1. The time budget is multiplied by the
// machine factor (testutil.BudgetFactor); the byte budget is exact. It runs through make test-fleet-budgets,
// never under the race detector.
func TestAgentBudgetCLI(t *testing.T) {
	factor := testutil.BudgetFactor(t)
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	for _, n := range sizes {
		q := mapFleet(t, n)
		buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) { return q, nil }
		for _, args := range cliBudgetCalls(t, q) {
			row := cliBudgetRow(t, args)
			var size int
			took := fastestRun(func() func() { return cliBudgetRun(t, args, &size) })
			t.Logf("n=%d %v: %v, %d bytes", n, args, took.Round(time.Millisecond), size)
			limit := time.Duration(row.MS3000) * time.Millisecond
			if n > 3000 {
				limit = time.Duration(row.MS10000) * time.Millisecond
			}
			limit = testutil.ScaleBudget(limit, factor)
			if took > limit || size > row.Bytes {
				t.Errorf("n=%d %v: %v and %d bytes, budget %v (×%.2f) and %d", n, args, took, size, limit, factor, row.Bytes)
			}
		}
	}
}

// cliBudgetCalls are the CLI twins of TestAgentBudget's reads over q.
func cliBudgetCalls(t *testing.T, q *fleet.Query) [][]string {
	t.Helper()
	first := func(kind fleet.EntityKind) string {
		l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{kind}, Limit: 1})
		if err != nil || len(l.Entities) == 0 {
			t.Fatalf("no %s in the generated fleet: %v", kind, err)
		}
		return l.Entities[0].Key
	}
	svc, owner, domain, repo := first(fleet.KindService), first(fleet.KindOwner), first(fleet.KindDomain), first(fleet.KindRepository)
	m, err := q.Map(fleet.MapQuery{})
	if err != nil {
		t.Fatal(err)
	}
	return [][]string{
		{"fleet", "search"},
		{"fleet", "get", svc},
		{"fleet", "graph", svc},
		{"fleet", "status"},
		{"fleet", "explain", svc},
		{"fleet", "explain", svc, "--detail", "full"},
		{"fleet", "explain", owner, "--kind", "owner"},
		{"fleet", "entities"},
		{"fleet", "entities", "--kind", "service", "--page-size", "500"},
		{"fleet", "entity", "service", svc},
		{"fleet", "entity", "owner", owner},
		{"fleet", "entity", "domain", domain},
		{"fleet", "repositories"},
		{"fleet", "repositories", "--page-size", "500"},
		{"fleet", "entity", "repository", repo},
		{"fleet", "entity", "environment", "pr-1"},
		{"fleet", "explain", fleet.EnvironmentSubjectPrefix + "pr-1"},
		{"fleet", "attention"},
		{"fleet", "neighborhood", svc},
		{"fleet", "map"},
		{"fleet", "map", "--group", m.Groups[0].Key},
		{"fleet", "overview"},
		{"fleet", "offerings"},
		{"fleet", "providers"},
		{"fleet", "affected", "openssl@*"},
	}
}

// cliBudgetRow is the cli row of the command args run.
func cliBudgetRow(t *testing.T, args []string) fleet.Budget {
	t.Helper()
	return cliBudgetRowFor(t, "cli", strings.Join(args[:2], " "))
}

// cliBudgetRowFor is the row of read on surface.
func cliBudgetRowFor(t *testing.T, surface, read string) fleet.Budget {
	t.Helper()
	for _, b := range fleet.Budgets().Reads {
		if b.Surface == surface && b.Read == read {
			return b
		}
	}
	t.Fatalf("budgets.json has no %s row for %s", surface, read)
	return fleet.Budget{}
}

// runCLIBudget runs a pacto command with --output-format json and returns
// the size of what it printed.
// cliBudgetRun builds a root command for args, the fixture, and returns the
// read the budget times: executing it, its output's size written to size.
func cliBudgetRun(t *testing.T, args []string, size *int) func() {
	t.Helper()
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	root.SetArgs(append(slices.Clone(args), "--output-format", "json"))
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	return func() {
		if err := root.Execute(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, errb.String())
		}
		*size = out.Len()
	}
}

// fastestRun times the steady state of the read prepare returns: once to
// warm up, then the fastest of 7. prepare builds each run's fixture and the
// garbage of earlier reads is collected before the clock starts, so neither
// is charged to the read. A loaded runner only ever adds time to a run, so
// the fastest is the closest reading of the work the read does; a read that
// does more work is slower on every run, so a regression still fails.
func fastestRun(prepare func() func()) time.Duration {
	prepare()()
	fastest := time.Duration(math.MaxInt64)
	for range 7 {
		run := prepare()
		runtime.GC()
		start := time.Now()
		run()
		fastest = min(fastest, time.Since(start))
	}
	return fastest
}

// TestAgentBudgetEnvironmentPlan: pacto_block_plan of an environment
// (kind environment-offering) answers within its row over a generated
// fleet of 3000 services (10000 with PACTO_SCALE_FULL=1) whose every
// revision is accepted, so the planner reads every declaration: the real
// environment planner behind the MCP tool, the snapshot build excluded.
// ponytail: the generator's previews expired against the wall clock the
// planner reads, so the plan creates nothing; its cost is the scan of every
// declaration, and reading the offering bundle of a live one adds one pull.
func TestAgentBudgetEnvironmentPlan(t *testing.T) {
	factor := testutil.BudgetFactor(t)
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	row := cliBudgetRowFor(t, "mcp", "pacto_block_plan")
	for _, n := range sizes {
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return mapNow }, DeclarationSigners: ciScope()},
			fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(n, 1, mapNow)))
		if err != nil {
			t.Fatal(err)
		}
		for _, rev := range snap.Revisions {
			// Published by the CI of a source repository team platform owns.
			rev.Provenance = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci@acme", SignerRepository: "https://github.com/acme/platform", SignerWorkflow: "https://github.com/acme/platform/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "491435723", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}} // team platform's CI (ciScope)
			rev.ResolvedRef = cmp.Or(rev.ResolvedRef, rev.RequestedRef)
		}
		store := &testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("not published") }}
		svc := app.NewService(store, nil)
		server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Blocks: &pactomcp.BlockMode{Kernel: svc.BlockKernel(), Plans: true,
			Caller: func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
				return app.WithBlockCaller(ctx, app.BlockCaller{Declare: app.DeclareRequest{Fleet: snap}, Seen: &app.BlockSeen{}}), nil
			}}})
		if err != nil {
			t.Fatal(err)
		}
		session := sessionOn(t, server)
		args := map[string]any{"kind": string(block.KindEnvironmentOffering), "name": "pr-1"}
		var size int
		took := fastestRun(func() func() {
			return func() {
				res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: args})
				if err != nil || res.IsError {
					t.Fatalf("pacto_block_plan %v: %v %+v", args, err, res)
				}
				b, _ := json.Marshal(res)
				size = len(b)
			}
		})
		t.Logf("n=%d pacto_block_plan %v: %v, %d bytes", n, args, took.Round(time.Millisecond), size)
		limit := time.Duration(row.MS3000) * time.Millisecond
		if n > 3000 {
			limit = time.Duration(row.MS10000) * time.Millisecond
		}
		limit = testutil.ScaleBudget(limit, factor)
		if took > limit || size > row.Bytes {
			t.Errorf("n=%d pacto_block_plan %v: %v and %d bytes, budget %v (×%.2f) and %d", n, args, took, size, limit, factor, row.Bytes)
		}
	}
}
