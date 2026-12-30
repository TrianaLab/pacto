//go:build !race

package mcp

import (
	"context"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// TestAgentBudget: every MCP fleet read answers within its row of the
// budget table, its size on the encoded result and its time as the fastest
// of 7 after one warm-up, the snapshot build excluded: at 3000 services
// always, at 10000 with PACTO_SCALE_FULL=1. Every time budget of this file
// is multiplied by the machine factor (testutil.BudgetFactor): the budgets
// hold on the reference machine, and a slower runner widens them by how
// much slower it runs the reference workload. Byte budgets stay exact. It
// runs through make test-fleet-budgets, never under the race detector.
func TestAgentBudget(t *testing.T) {
	factor := testutil.BudgetFactor(t)
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		session := catalogSession(t, mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(q)}}))
		for _, c := range budgetCalls(t, q) {
			row := budgetRow(t, "mcp", readOf(c.tool))
			var size int
			took := fastestOf(func() {
				name, args := asMerged(c.tool, c.args)
				res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: name, Arguments: args})
				if err != nil || res.IsError {
					t.Fatalf("%s %v: %v %s", c.tool, c.args, err, contentText(res))
				}
				size = answerBytes(res)
			})
			t.Logf("n=%d %s %v: %v, %d bytes", n, c.tool, c.args, took.Round(time.Millisecond), size)
			bytes := row.Bytes
			if c.args["detail"] == detailFull {
				bytes = fleet.Budgets().Defaults.FullAnswerBytes
			}
			if limit := testutil.ScaleBudget(row.ms(n), factor); took > limit || size > bytes {
				t.Errorf("n=%d %s %v: %v and %d bytes, budget %v (×%.2f) and %d", n, c.tool, c.args, took, size, limit, factor, bytes)
			}
		}
	}
}

// budgetCall is one representative read: a tool and its arguments.
type budgetCall struct {
	tool string
	args map[string]any
}

// budgetCalls are the representative reads over q: each fleet read, its
// widest list and its largest entity.
func budgetCalls(t *testing.T, q *fleet.Query) []budgetCall {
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
	return []budgetCall{
		{"pacto_fleet_search", map[string]any{}},
		{"pacto_fleet_search", map[string]any{"page_size": 500, "detail": "full"}},
		{"pacto_fleet_get", map[string]any{"service": svc}},
		{"pacto_fleet_graph", map[string]any{"service": svc}},
		{"pacto_fleet_status", map[string]any{}},
		{"pacto_fleet_explain", map[string]any{"subject": svc}},
		{"pacto_fleet_explain", map[string]any{"subject": svc, "detail": "full"}},
		{"pacto_fleet_explain", map[string]any{"subject": owner, "kind": "owner"}},
		{"pacto_fleet_explain", map[string]any{"subject": domain, "kind": "domain", "list": "services", "page_size": 500, "detail": "full"}},
		{"pacto_fleet_entities", map[string]any{}},
		{"pacto_fleet_entities", map[string]any{"kind": "service", "page_size": 500, "detail": "full"}},
		{"pacto_fleet_entity", map[string]any{"kind": "service", "key": svc}},
		{"pacto_fleet_entity", map[string]any{"kind": "owner", "key": owner}},
		{"pacto_fleet_entity", map[string]any{"kind": "domain", "key": domain}},
		{"pacto_fleet_entities", map[string]any{"kind": "repository"}},
		{"pacto_fleet_entities", map[string]any{"kind": "repository", "page_size": 500, "detail": "full"}},
		{"pacto_fleet_entity", map[string]any{"kind": "repository", "key": repo}},
		{"pacto_fleet_entity", map[string]any{"kind": "environment", "key": "pr-1"}},
		{"pacto_fleet_explain", map[string]any{"subject": "pr-1", "kind": "environment"}},
		{"pacto_fleet_entities", map[string]any{"kind": "environment", "page_size": 500, "detail": "full"}},
		{"pacto_fleet_attention", map[string]any{}},
		{"pacto_fleet_neighborhood", map[string]any{"service": svc}},
		{"pacto_fleet_map", map[string]any{}},
		{"pacto_fleet_map", map[string]any{"group": m.Groups[0].Key}},
		{"pacto_fleet_overview", map[string]any{}},
		{"pacto_fleet_affected", map[string]any{"query": "openssl@*"}},
	}
}

// budgetRow is the row of read on surface, failing the test without one.
func budgetRow(t *testing.T, surface, read string) budgetLine {
	t.Helper()
	for _, b := range fleet.Budgets().Reads {
		if b.Surface == surface && b.Read == read {
			return budgetLine(b)
		}
	}
	t.Fatalf("budgets.json has no %s row for %s", surface, read)
	return budgetLine{}
}

// budgetLine is a budget row with its time at a fleet size.
type budgetLine fleet.Budget

func (b budgetLine) ms(n int) time.Duration {
	if n > 3000 {
		return time.Duration(b.MS10000) * time.Millisecond
	}
	return time.Duration(b.MS3000) * time.Millisecond
}

// budgetRuns is how many timed runs fastestOf takes the minimum of.
const budgetRuns = 7

// fastestOf runs f once to warm up, then budgetRuns times with the garbage
// of earlier runs collected before each clock starts, and returns the
// fastest run. A loaded runner only ever adds time to a run, so the fastest
// is the closest reading of the work f does; a read that does more work is
// slower on every run, its fastest included, so a regression still fails.
func fastestOf(f func()) time.Duration {
	f()
	fastest := time.Duration(math.MaxInt64)
	for range budgetRuns {
		runtime.GC()
		start := time.Now()
		f()
		fastest = min(fastest, time.Since(start))
	}
	return fastest
}

// TestAgentBudgetBlocks: the block reads answer within their rows over a
// registry index of 3000 blocks (10000 with PACTO_SCALE_FULL=1): the first
// and the last page of pacto_block_list and pacto_block_get in every view.
// ponytail: the blocks are copies of one offering under the generator's
// service names; a block read costs the same whatever the fleet holds.
func TestAgentBudgetBlocks(t *testing.T) {
	factor := testutil.BudgetFactor(t)
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		l, err := genQuery(t, n).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Limit: fleet.MaxEntityLimit})
		if err != nil {
			t.Fatal(err)
		}
		reg := &fakeBlocks{}
		reg.blocks = append(reg.blocks, pgBlock(t))
		for i := range n - 1 {
			b := pgBlock(t)
			b.Name = l.Entities[i%len(l.Entities)].Key + "-" + strconv.Itoa(i)
			b.Ref.Repo = "reg.io/acme/" + b.Name
			reg.blocks = append(reg.blocks, b)
		}
		uses := make([]block.Use, n)
		for i := range uses {
			uses[i] = block.Use{Service: l.Entities[i%len(l.Entities)].Key + "-" + strconv.Itoa(i), Environment: "production", Revision: "0.9.0"}
		}
		k := block.NewKernel(block.Options{Registry: reg, Inventory: touchedInventory(2000),
			Uses: func(context.Context, block.Kind, block.Ref) ([]block.Use, error) { return uses, nil }})
		session := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k}}))
		last := fleet.EncodeCursor(strconv.Itoa(n-2), 0, fleet.QueryDigest(blockListArgs{}))
		lastTouched := fleet.EncodeCursor("1990", 0, fleet.QueryDigest(blockListArgs{Touched: true}))
		calls := []budgetCall{{"pacto_block_list", map[string]any{}}, {"pacto_block_list", map[string]any{"cursor": last}}, {"pacto_block_get", map[string]any{"ref": pgRef}},
			{"pacto_block_list", map[string]any{"touched": true}}, {"pacto_block_list", map[string]any{"touched": true, "cursor": lastTouched}}}
		for _, d := range blockGetDetails {
			if d == "install" {
				continue // a producer's detail: pgRef is an offering (TestBlockGetInstallParity reads one)
			}
			calls = append(calls, budgetCall{"pacto_block_get", map[string]any{"ref": pgRef, "detail": d}})
		}
		for _, c := range calls {
			read := c.tool
			if c.args["touched"] == true {
				read += " touched"
			}
			if d, _ := c.args["detail"].(string); slices.Contains(blockGetOwnRows, d) {
				read += " " + d
			}
			row := budgetRow(t, "mcp", read)
			var size int
			took := fastestOf(func() {
				name, args := asMerged(c.tool, c.args)
				res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: name, Arguments: args})
				if err != nil || res.IsError {
					t.Fatalf("%s %v: %v %s", c.tool, c.args, err, contentText(res))
				}
				size = answerBytes(res)
			})
			t.Logf("n=%d %s %v: %v, %d bytes", n, c.tool, c.args, took.Round(time.Millisecond), size)
			if limit := testutil.ScaleBudget(row.ms(n), factor); took > limit || size > row.Bytes {
				t.Errorf("n=%d %s %v: %v and %d bytes, budget %v (×%.2f) and %d", n, c.tool, c.args, took, size, limit, factor, row.Bytes)
			}
		}
	}
}

// blockGetOwnRows are the pacto_block_get details measured by a budgets.json
// row of their own ("pacto_block_get <detail>"): each reads beyond the block.
var blockGetOwnRows = []string{"consumers", "history"}

// TestBlockGetDetailsHaveRows (A39): every pacto_block_get detail has the
// budgets.json row TestAgentBudgetBlocks measures it by.
func TestBlockGetDetailsHaveRows(t *testing.T) {
	for _, d := range blockGetDetails {
		read := "pacto_block_get"
		if slices.Contains(blockGetOwnRows, d) {
			read += " " + d
		}
		budgetRow(t, "mcp", read)
	}
}

// touchedInventory is an inventory of n managed objects with long names,
// paged as the app's is.
func touchedInventory(n int) pagedInventory {
	inv := make(pagedInventory, n)
	for i := range inv {
		inv[i] = block.TouchedObject{GVK: block.GVK{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Kind: "Kustomization"}, Namespace: "team-" + strconv.Itoa(i%40),
			Name: "service-" + strconv.Itoa(i) + "-delivery", Relation: block.RelationManaged, Block: "service-" + strconv.Itoa(i), Service: "service-" + strconv.Itoa(i), Environment: "production"}
	}
	return inv
}

// TestAgentBudgetBlockCatalogs: pacto_block_list with source catalogs
// answers within its row at the bound of 16 catalogs of 64 entries each,
// the first and the last page: a page judges only its own entries.
func TestAgentBudgetBlockCatalogs(t *testing.T) {
	factor := testutil.BudgetFactor(t)
	trust := &block.Trust{}
	for i := range block.MaxCatalogs {
		trust.Catalogs = append(trust.Catalogs, block.Catalog{Name: "c" + strconv.Itoa(i), Ref: "reg.io/catalogs/c" + strconv.Itoa(i) + ":1.0.0"})
	}
	k := block.NewKernel(block.Options{Catalogs: boundCatalogs{}, Facts: func(context.Context) block.Facts { return block.Facts{Read: true, Trust: trust} }})
	session := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k}}))
	args := blockListArgs{Source: string(block.SourceCatalogs)}
	last := fleet.EncodeCursor(strconv.Itoa(block.MaxCatalogs*block.MaxCatalogEntries-1), 0, fleet.QueryDigest(args))
	row := budgetRow(t, "mcp", "pacto_block_list source=catalogs")
	for _, a := range []map[string]any{{"source": block.SourceCatalogs}, {"source": block.SourceCatalogs, "cursor": last}} {
		var size int
		took := fastestOf(func() {
			res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_block_list", Arguments: a})
			if err != nil || res.IsError {
				t.Fatalf("%v: %v %s", a, err, contentText(res))
			}
			size = answerBytes(res)
		})
		t.Logf("pacto_block_list %v: %v, %d bytes", a, took.Round(time.Millisecond), size)
		if limit := testutil.ScaleBudget(row.ms(3000), factor); took > limit || size > row.Bytes {
			t.Errorf("pacto_block_list %v: %v and %d bytes, budget %v (×%.2f) and %d", a, took, size, limit, factor, row.Bytes)
		}
	}
}

// boundCatalogs lists MaxCatalogEntries offerings per catalog, each with
// a long publisher identity.
type boundCatalogs struct{}

func (boundCatalogs) Entries(_ context.Context, c block.Catalog) ([]block.Block, error) {
	out := make([]block.Block, block.MaxCatalogEntries)
	for i := range out {
		name := c.Name + "-offering-" + strconv.Itoa(i)
		out[i] = block.Block{Kind: block.KindOffering, Name: name, Ref: block.Ref{Repo: "vendor.io/platform-a/offerings/" + name, Version: "1.0.0",
			Digest: "sha256:" + strings.Repeat("a", 64)}, Provenance: block.Provenance{Origin: block.OriginCatalog, Catalog: c.Name}}
	}
	return out, nil
}

func (boundCatalogs) Judge(_ context.Context, b *block.Block) {
	b.Provenance.Publisher = "https://github.com/platform-a/blocks/.github/workflows/release.yml@refs/heads/main from https://token.actions.githubusercontent.com"
	b.Provenance.Signer, b.Provenance.Trust, b.Provenance.Verdict = b.Provenance.Publisher, block.TrustTrusted, block.VerdictPassed
}

// TestAgentBudgetStatsRecords: pacto_stats with metric answers within its
// row over one BREAKING diff record per service of a 3000-service fleet
// (10000 with PACTO_SCALE_FULL=1), the first and a middle page: the provider
// totals and lists them as the app does, with the registry read excluded
// (bounded by its own read limits).
func TestAgentBudgetStatsRecords(t *testing.T) {
	factor := testutil.BudgetFactor(t)
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	for _, n := range sizes {
		var set stats.RecordSet
		for i := range n {
			svc := "svc-" + strconv.Itoa(i)
			set.Entries = append(set.Entries, stats.Entry{Record: runrecord.Record{Version: runrecord.Version,
				ID: runrecord.ID(runrecord.KindDiff, svc, "a", "b"), Kind: runrecord.KindDiff, Service: svc, OldRevision: "a", NewRevision: "b",
				Classification: "BREAKING", Outcome: runrecord.OutcomeFailed, PactoVersion: "dev", RecordedAt: now.Add(-time.Duration(i) * time.Minute)}})
		}
		q := stats.Query{Window: stats.Window{Since: now.Add(-stats.DefaultWindow), Until: now}}
		p := func(_ context.Context, _ *auth.TokenInfo, _, _ *fleet.Query, req StatsRequest) (*StatsAnswer, error) {
			recs, err := stats.Behind(set, q, stats.Scope{}, now, req.Metric, req.Environment)
			return &StatsAnswer{Stats: stats.Aggregate(set, q, stats.Scope{}, now), Records: recs}, err
		}
		session := catalogSession(t, mustNew("test", Authoring{}, statsModes(t, p, nil)))
		mid := fleet.EncodeCursor(liveContent, n/2, fleet.QueryDigest(statsArgs{Metric: "breaking"}))
		for _, args := range []map[string]any{{"metric": "breaking"}, {"metric": "breaking", "cursor": mid}} {
			row := budgetRow(t, "mcp", "pacto_stats")
			var size int
			took := fastestOf(func() {
				res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_stats", Arguments: args})
				if err != nil || res.IsError {
					t.Fatalf("pacto_stats %v: %v %s", args, err, contentText(res))
				}
				size = answerBytes(res)
			})
			t.Logf("n=%d pacto_stats %v: %v, %d bytes", n, args, took.Round(time.Millisecond), size)
			if limit := testutil.ScaleBudget(row.ms(n), factor); took > limit || size > row.Bytes {
				t.Errorf("n=%d pacto_stats %v: %v and %d bytes, budget %v (×%.2f) and %d", n, args, took, size, limit, factor, row.Bytes)
			}
		}
	}
}

// TestAgentBudgetFederation (A5): pacto_fleet_status, search, get, graph
// and explain answer within their federated rows over 3 child installations
// of 3000 services each: the child list, pages of one child's services and
// one child service.
func TestAgentBudgetFederation(t *testing.T) {
	factor := testutil.BudgetFactor(t)
	var sources []fleet.Source
	for c := range 3 {
		a := &fleet.FederationAnswer{Installation: "key-" + strconv.Itoa(c), Completeness: fleet.CompletenessComplete, Total: 3000}
		for i := range 3000 {
			a.Services = append(a.Services, fleet.FederatedService{Domain: "domain-" + strconv.Itoa(i/100), Name: "service-" + strconv.Itoa(i), Status: "Compliant"})
		}
		sources = append(sources, fleet.NewMemorySource("pacto-installation:child-"+strconv.Itoa(c), fleet.SourceKindInstallation, &fleet.Collection{Installation: a}))
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return pinNow }}, sources...)
	if err != nil {
		t.Fatal(err)
	}
	session := catalogSession(t, mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(fleet.NewQuery(snap))}}))
	for _, c := range []struct {
		tool string
		args []map[string]any
	}{
		{"pacto_fleet_status", []map[string]any{{}, {"installation": "child-1"}, {"installation": "child-2", "page_size": 50}}},
		{"pacto_fleet_search", []map[string]any{{"installation": "child-1", "text": "service-1"}, {"installation": "child-2", "text": "domain-2", "page_size": 50}}},
		{"pacto_fleet_get", []map[string]any{{"installation": "child-1", "service": "domain-29/service-2999"}}},
		{"pacto_fleet_graph", []map[string]any{{"installation": "child-2", "service": "service-1500"}}},
		{"pacto_fleet_explain", []map[string]any{{"installation": "child-0", "subject": "service-0"}}},
	} {
		row := budgetRow(t, "mcp", readOf(c.tool)+" installation=<child>")
		for _, a := range c.args {
			var size int
			took := fastestOf(func() {
				name, args := asMerged(c.tool, a)
				res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: name, Arguments: args})
				if err != nil || res.IsError {
					t.Fatalf("%s %v: %v %s", c.tool, a, err, contentText(res))
				}
				size = answerBytes(res)
			})
			t.Logf("%s %v: %v, %d bytes", c.tool, a, took.Round(time.Millisecond), size)
			if limit := testutil.ScaleBudget(row.ms(3000), factor); took > limit || size > row.Bytes {
				t.Errorf("%s %v: %v and %d bytes, budget %v (×%.2f) and %d", c.tool, a, took, size, limit, factor, row.Bytes)
			}
		}
	}
}
