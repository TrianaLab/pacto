package dashboard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Rule (e) of the facts layer (unified audit round 6, lane sources; RC10 RC12
// RC06): a fact the dashboard serves (a page's rows and total, the platform
// map's gates on each step, the ladder shape, a step's gates, the environment
// order) is computed by ONE helper. Each fact has a primitive, the call that
// computes it; the primitive may appear in exactly one function, its helper.
// A second handler that computes the fact again fails here, so two pages can
// never answer the same question two ways.
var factHelpers = []struct{ fact, primitive, helper string }{
	{"a list's page and total", "fleet.Paginate", "pageWithin"},
	{"the published platform map", "block.ParsePlatformMap", "mapGates"},
	{"the platform map's gates on each step", "withMapGates", "namedGates"},
	{"the ladder shape (chains of Stages)", "stageChains", "deliveryLadders"},
	{"the installation's ladder shape", "installationChains", "deliveryLadders"},
	{"a step's gates", "stageGates", "segmentOf"},
	{"a step of a ladder", "segmentOf", "deliveryLadders"},
	{"the environment order", "placeDepths", "orderEnvironments"},
	{"changes moving on a ladder", "movingChanges", "liveMap"},
	{"a gate's verdict on a ladder step (the step's judgement, judgeGates)", "judge", "judgeAll"},
	{"the changes held on a ladder step", "judgeAll", "segmentOf"},
	// RC10: the path to production evaluated once per step and candidate (gates and results, hold, approvals, Approve)
	{"a step's evaluation", "evaluateStep", "serviceSteps"},
	{"the step a Stage sits on (its ladder, from and gates)", "stepOnLadder", "evaluateStep"},
	// round 8 (M6): every other fact a handler could compute twice
	{"a Stage's row per environment (its resolved status)", "delivery.RowOf", "environmentRowOf"},
	{"a Stage's state", "delivery.StageState", "stageState"},
	{"the Stages counted per environment", "countByEnvironment", "deliveryEnvironments"},
	{"the published revisions counted", "countPublished", "deliveryPublished"},
	{"a data box's pending operations", "pendingDataOps", "fleetBackups"},
	{"a team's pending operations", "pendingOn", "fleetTeam"},
	{"whether a decision is offered (the permission pre-check)", "delivery.ApprovalRefusalAsking", "answerRefusal"},
	{"whether a decision is counted (the permission at accept)", "delivery.ApprovalRefusal", "deliveryDecide"},
	{"a metric's window", "stats.ParseWindow", "readStats"},
	{"a metric's coverage", "stats.CoverageOf", "getStats"},
	// round 10 (S0 g): the count registry's server side, one aggregate per fact
	{"the events a scope holds (fact audit.events)", "auditScopeWithin", "auditScope"},
	{"the fleet summary (fact fleet.status: Home, pacto fleet, pacto_fleet_status)", "q.Status", "fleetStatus"},
	{"the records a metric's window and scope hold (facts metric.*)", "narrowRecords", "narrowStats"},
	// GET /api/stats' records (narrowStats) and the facts' Live.Backups (factsLive) both join through backupsFor
	{"the backup runs joined into a metric's records (fact metric.backups)", "s.joinBackupRuns", "backupsFor"},
}

// funcsCalling maps each primitive to the functions (in non-test files of dir)
// whose bodies call it.
func funcsCalling(t *testing.T, files map[string]*ast.File) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, f := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := ""
				switch x := c.Fun.(type) {
				case *ast.Ident:
					name = x.Name
				case *ast.SelectorExpr:
					if id, ok := x.X.(*ast.Ident); ok {
						name = id.Name + "." + x.Sel.Name
					}
				case *ast.IndexExpr: // a generic call: f[T](…)
					if id, ok := x.X.(*ast.Ident); ok {
						name = id.Name
					}
				}
				if name != "" && !slices.Contains(out[name], fn.Name.Name) {
					out[name] = append(out[name], fn.Name.Name)
				}
				return true
			})
		}
	}
	return out
}

func parseDir(t *testing.T, dir string) map[string]*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*ast.File{}
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files[n] = f
	}
	return files
}

// offendingHelpers is the rule: for each fact, the functions other than its
// helper that call its primitive, and whether the helper is missing.
func offendingHelpers(calls map[string][]string) []string {
	var bad []string
	for _, h := range factHelpers {
		got := calls[h.primitive]
		if !slices.Contains(got, h.helper) {
			bad = append(bad, h.fact+": its helper "+h.helper+" no longer computes it ("+h.primitive+")")
		}
		for _, fn := range got {
			if fn != h.helper {
				bad = append(bad, h.fact+": "+fn+" computes it again ("+h.primitive+"); read "+h.helper)
			}
		}
	}
	return bad
}

// TestFleetSummaryOneAggregate is R10 S0 (g): the CLI's `pacto fleet` and
// MCP's pacto_fleet_status read the fleet summary from the very aggregate the
// dashboard serves (fleet.Query.Status), so the three surfaces cannot count
// the fleet two ways.
func TestFleetSummaryOneAggregate(t *testing.T) {
	for _, dir := range []string{"../../internal/cli", "../../internal/mcp"} {
		if calls := funcsCalling(t, parseDir(t, dir)); len(calls["q.Status"]) == 0 {
			t.Errorf("%s computes the fleet summary without fleet.Query.Status", dir)
		}
	}
}

// TestFactsReadOneFunction: the dashboard (GET /api/facts), `pacto fleet
// facts` and pacto_fleet_facts answer a figure through facts.Many, the one
// function per key of pkg/facts; none counts the fleet itself.
func TestFactsReadOneFunction(t *testing.T) {
	for _, dir := range []string{".", "../../internal/cli", "../../internal/mcp"} {
		if calls := funcsCalling(t, parseDir(t, dir)); len(calls["facts.Many"]) == 0 {
			t.Errorf("%s answers the facts without facts.Many", dir)
		}
	}
}

func TestOneHelperPerFact(t *testing.T) {
	if bad := offendingHelpers(funcsCalling(t, parseDir(t, "."))); len(bad) > 0 {
		t.Fatalf("a fact is computed by more than one helper:\n  %s", strings.Join(bad, "\n  "))
	}
}

// The seeded cases: a second handler that pages a list itself, and a helper
// that stopped computing its fact, are both caught.
func TestOneHelperPerFactCatchesSeeds(t *testing.T) {
	dir := t.TempDir()
	src := "package x\nimport \"fleet\"\n" +
		"func pageWithin() { fleet.Paginate() }\n" +
		"func handlerB() { fleet.Paginate() }\n"
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := offendingHelpers(funcsCalling(t, parseDir(t, dir)))
	if !slices.ContainsFunc(bad, func(s string) bool { return strings.Contains(s, "handlerB computes it again") }) {
		t.Fatalf("a second pager is not caught: %v", bad)
	}
	if !slices.ContainsFunc(bad, func(s string) bool { return strings.Contains(s, "mapGates no longer computes it") }) {
		t.Fatalf("a missing helper is not caught: %v", bad)
	}
}

// R6-02 (RC03): a read the dashboard computes a fact from reads published blocks only: every block listing a handler
// makes for itself names its State, so a proposal waiting for its owners (a draft) never becomes the platform map, a
// gate or the base a change diffs against. The block list API passes the caller's own query (blockList) and a
// visibility check lists nothing.
func TestEveryBlockListingNamesItsState(t *testing.T) {
	allowed := map[string]bool{"blockList": true, "blockGet": true}
	var bad []string
	for name, f := range parseDir(t, ".") {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if !allowed[fn.Name.Name] && listsWithoutState(n) {
					bad = append(bad, filepath.Base(name)+": "+fn.Name.Name)
				}
				return true
			})
		}
	}
	if len(bad) > 0 {
		t.Fatalf("a block listing reads drafts as published (name its State):\n  %s", strings.Join(bad, "\n  "))
	}
}

// listsWithoutState reports whether n is a List(ctx, ListQuery{...}) call
// whose query names no State.
func listsWithoutState(n ast.Node) bool {
	c, ok := n.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "List" || len(c.Args) != 2 {
		return false
	}
	lit, ok := c.Args[1].(*ast.CompositeLit)
	if !ok {
		return false
	}
	if ts, ok := lit.Type.(*ast.SelectorExpr); !ok || ts.Sel.Name != "ListQuery" {
		return false
	}
	return !slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		id, _ := kv.Key.(*ast.Ident)
		return id != nil && id.Name == "State"
	})
}
