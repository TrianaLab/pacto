package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// conformanceDir holds the cross-layer conformance table and its fixtures.
const conformanceDir = "../../pkg/block/testdata"

// conformancePaths are the fields each row's refusals sit at, sorted.
var conformancePaths = map[string][]string{
	"out of range":                                             {"environments[production].values.storageGi", "values.storageGi"},
	"parameter not below its sibling":                          {"values.walGi"},
	"unknown key":                                              {"values.storegeGi"},
	"class not offered":                                        {"values.class"},
	"target not allowed":                                       {"values.target"},
	"contract field per environment":                           {"environments[production].values.engine"},
	"sensitive value inline":                                   {"values.password"},
	"required parameter missing":                               {"values.region"},
	"required parameter missing from empty values":             {"values.region"},
	"offering not accepted":                                    {"offerings[postgresql]"},
	"offering acceptance unknown":                              {"offerings[postgresql]"},
	"public route without TLS":                                 {"values.tls"},
	"public gateway without TLS":                               {"values.tls"},
	"UI exposed without login":                                 {"values.ui.login"},
	"replicas without persistence":                             {"values.persistence"},
	"offering schema open":                                     {"values"},
	"default out of range":                                     {"values"},
	"schema too large":                                         {"values"},
	"offering reference not pinned":                            {"reg.example/offerings/postgresql:16.1.0"},
	"overlay adds a property":                                  {"overlay.properties.backups"},
	"a field the offering hides":                               {"values.storageGi"},
	"overlay loosens a tier":                                   {"overlay.properties.engine.x-pacto-tier"},
	"value inside the publisher range and outside the overlay": {"values.storageGi"},
	"over budget":                                              {"budget"},
	"leaves the free allowance":                                {"budget"},
	"producer declares no cost":                                {"budget"},
}

// conformanceRefs are the refs of the rows whose mistake is the ref itself.
var conformanceRefs = map[string]string{
	"offering reference not pinned": "oci://reg.example/offerings/postgresql:16.1.0",
}

// conformanceFacts are the installation facts of the rows the kernel
// judges from them, not from values.
var conformanceFacts = map[string]block.Facts{
	"offering not accepted":       {Consumable: []string{"redis"}, Read: true},
	"offering acceptance unknown": {Consumable: []string{"redis"}},
}

// mcpElsewhere are the rows whose MCP code a planner answers, with the
// test that pins it there; TestPlannerRefusalReachesMCP pins that a
// planner's refusal reaches pacto_block_plan as it is.
var mcpElsewhere = map[string]string{
	"live test needs local credentials": "internal/mcp TestBlockTestLive",
	"unknown environment":               "internal/app TestEnvironmentNotDeclared",
	"golden path signature unverified":  "internal/app TestCreateUnverifiedPathHeld",
	// pacto_block_plan plans a draft offering through Kernel.PlanChange,
	// which judges its bindings.
	"unbound parameter":              "pkg/block TestUnboundParameterNotDeclared",
	"parameter wider than its field": "pkg/block TestWiderThanBoundIsOutOfRange",
	"privileged field tunable":       "pkg/block TestPrivilegedTunableIsTierNotTunable",
	"privileged field exposed":       "pkg/block TestPrivilegedEnumNeedsPerson",
	// The golden-path planner answers these on pacto_block_plan with start
	// upgrade_origin or golden_path, as notes that need a person.
	"golden path upgrade conflict":   "internal/app TestUpgradeOriginMergesAndReportsConflicts",
	"sensitive template file":        "internal/app TestCreateHoldsSensitiveFilesForAPerson",
	"template variable out of range": "internal/app TestBlockPlanVariables",
	// pacto_delivery_operation_plan answers a restore.
	"restore over a non-empty namespace": "internal/mcp TestMCPPlanRestore",
	"restore into another namespace":     "internal/mcp TestMCPPlanRestore",
	// pacto_block_plan is Kernel.PlanChange: the producer rows reach it as
	// the plan column answers them.
	"producer package not digest pinned":           "pkg/block TestProducerPlanChecksTheDeclaration",
	"producer resource not allowed":                "pkg/block TestOfferingInventoryAtPlanAndPublish",
	"offering without producer for an environment": "pkg/block TestProducersKeyedByEnvironment",
	"producer change on a production member":       "internal/app TestProducerPlanProductionNeedsPerson",
	"offering binding needs a person":              "tests/catalog TestStarterBindingGate",
	"producer publisher not trusted":               "internal/app TestProducerUntrustedPublisherHeld",
	// pacto_block_get with detail install reads it per member.
	"producer not installed on a member": "internal/cli TestBlockGetInstallParity",
	// pacto_check answers these with the validation pacto check runs on the
	// fixture, which TestConformanceCheck drives.
	"environment offering before 2.6":          "internal/app TestConformanceCheck",
	"environment offering produces no cluster": "internal/app TestConformanceCheck",
	"untrusted publisher":                      "internal/app TestImportHeldUntrustedPublisher",
	"applier overlap":                          "internal/app TestSourcePlanApplierOverlap",
	"catalog in use":                           "internal/app TestCatalogDocumentPlan",
	"source in use":                            "internal/app TestSourceDeleteInUse",
	"member in use":                            "internal/app TestMemberPlan",
	// A federated read answers in pacto_fleet_status, never a block plan.
	"federation cycle":    "internal/mcp TestStatusFederationRefusals",
	"federation too deep": "internal/mcp TestStatusFederationRefusals",
	// The installation's own kinds and the adoption plan answer on pacto_block_plan.
	"settings owned by GitOps":        "internal/app TestSettingsGitOpsOwnedReturnsCode",
	"adoption target ambiguous":       "internal/app TestAdoptPlanAmbiguousName; internal/cli TestAdoptPlanShapesMatch",
	"settings key not declared":       "TestSettingsRowsOverMCP",
	"settings value out of range":     "TestSettingsRowsOverMCP",
	"setting needs a person":          "TestSettingsRowsOverMCP",
	"gate declaration open":           "TestSettingsRowsOverMCP",
	"placement in a system namespace": "TestSettingsRowsOverMCP",
	"stage gate out of range":         "TestSettingsRowsOverMCP",
}

const conformanceRef = "oci://reg.example/offerings/postgresql:16.1.0@sha256:pg"

// conformanceBlock is the block the kernel resolves for fixture: the
// offering's own schema when the fixture carries one (the mistake is in
// it), else the pg fixture, narrowed by the fixture's overlay if any.
func conformanceBlock(t *testing.T, fixture string) block.Block {
	t.Helper()
	path := filepath.Join(conformanceDir, "conformance", fixture, "schema.json")
	if _, err := os.Stat(path); fixture == "" || err != nil {
		path = filepath.Join(conformanceDir, "conformance/pg/schema.json")
	}
	// An offering folder with a producers file narrows its schema by its
	// overlay (D2): read it as the kernel reads a pulled offering.
	if offering, ok := overlaidOffering(t, fixture); ok {
		return offering
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc schemax.Doc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	b := block.Block{Ref: block.ParseRef(conformanceRef), Kind: block.KindOffering, Name: "postgresql", Params: doc}
	// A fixture's overlay.json is the consumer's narrowing, as the import's
	// acceptance carries it.
	if raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", fixture, "overlay.json")); fixture != "" && err == nil {
		if err := json.Unmarshal(raw, &b.Overlay); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// overlaidOffering is the offering folder fixture's configuration refers
// to, read through block.FromBundle, when that folder has a producers
// file; false otherwise.
func overlaidOffering(t *testing.T, fixture string) (block.Block, bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", fixture, "pacto.yaml"))
	if fixture == "" || err != nil {
		return block.Block{}, false
	}
	var c struct {
		Configurations []struct{ Ref string } `yaml:"configurations"`
	}
	if contract.DecodeYAML(raw, &c) != nil || len(c.Configurations) == 0 || !strings.HasPrefix(c.Configurations[0].Ref, "../") {
		return block.Block{}, false
	}
	dir := filepath.Join(conformanceDir, "conformance", strings.TrimPrefix(c.Configurations[0].Ref, "../"))
	if _, err := os.Stat(filepath.Join(dir, block.ProducersFile)); err != nil {
		return block.Block{}, false
	}
	files := map[string][]byte{}
	for _, name := range []string{"pacto.yaml", "schema.json", block.ProducersFile} {
		if files[name], err = os.ReadFile(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	oc, err := contract.Parse(bytes.NewReader(files["pacto.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	return block.FromBundle(block.ParseRef(conformanceRef), oc, files), true
}

// conformanceArgs are the values a fixture sets, as the block tools take
// them: inline, and per environment from its production file.
func conformanceArgs(t *testing.T, fixture string) (map[string]any, map[string]map[string]any) {
	t.Helper()
	if fixture == "" {
		return map[string]any{"region": "eu"}, nil
	}
	dir := filepath.Join(conformanceDir, "conformance", fixture)
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Configurations []struct {
			Values map[string]any `yaml:"values"`
		} `yaml:"configurations"`
	}
	if err := contract.DecodeYAML(raw, &c); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "environments/production.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return c.Configurations[0].Values, nil
	}
	var env struct {
		Database map[string]any `yaml:"database"`
	}
	if err == nil {
		err = contract.DecodeYAML(raw, &env)
	}
	if err != nil {
		t.Fatal(err)
	}
	return c.Configurations[0].Values, map[string]map[string]any{"production": env.Database}
}

// budgetFixture is a budget row's fixture: the offering's producers file
// and the installation's budget and claims (budget.yaml); ok false for a
// fixture with no budget.yaml.
func budgetFixture(t *testing.T, fixture string) (producers []byte, facts block.Facts, ok bool) {
	t.Helper()
	dir := filepath.Join(conformanceDir, "conformance", fixture)
	raw, err := os.ReadFile(filepath.Join(dir, "budget.yaml"))
	if fixture == "" || err != nil {
		return nil, block.Facts{}, false
	}
	var doc struct {
		Budget block.Budget
		Claims []block.Claim
	}
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if producers, err = os.ReadFile(filepath.Join(dir, "producers.yaml")); err != nil {
		t.Fatal(err)
	}
	return producers, block.Facts{Read: true, Trust: &block.Trust{Budget: doc.Budget}, Claims: doc.Claims}, true
}

// answeredRefusals are the refusals a block tool answered, every one.
func answeredRefusals(t *testing.T, res *mcpsdk.CallToolResult) []refusal.Refusal {
	t.Helper()
	b, _ := json.Marshal(res.StructuredContent)
	var sc struct {
		Refusals []refusal.Refusal `json:"refusals"`
	}
	_ = json.Unmarshal(b, &sc)
	return sc.Refusals
}

// TestConformanceMCP: every row with an MCP code gets it from both
// pacto_block_check and pacto_block_plan on an in-process server, at the
// row's fields and with no other code; the rows a planner answers name the
// test that pins them.
func TestConformanceMCP(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct{ Name, Fixture, MCP string }
	}
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, row := range doc.Rows {
		if row.MCP == "n/a" || mcpElsewhere[row.Name] != "" {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			want, ok := conformancePaths[row.Name]
			if !ok {
				t.Fatalf("row %q has no MCP driver: add its fields to conformancePaths, or the test that pins it to mcpElsewhere", row.Name)
			}
			facts, pg := conformanceFacts[row.Name], conformanceBlock(t, row.Fixture)
			if producers, budget, ok := budgetFixture(t, row.Fixture); ok {
				facts, pg.Files = budget, map[string][]byte{block.ProducersFile: producers}
			}
			ref := cmp.Or(conformanceRefs[row.Name], conformanceRef)
			k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}},
				Registry: &fakeBlocks{blocks: []block.Block{pg}}, Facts: func(context.Context) block.Facts { return facts }})
			s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}}))
			values, envs := conformanceArgs(t, row.Fixture)
			for tool, args := range map[string]map[string]any{
				"pacto_block_check": {"ref": ref, "values": values, "environments": envs},
				"pacto_block_plan":  {"kind": "service", "name": "orders", "block": ref, "values": values, "environments": envs},
			} {
				res := blockCall(t, s, tool, args)
				var codes, paths []string
				for _, r := range answeredRefusals(t, res) {
					codes, paths = append(codes, string(r.Code)), append(paths, r.Path)
				}
				slices.Sort(paths)
				if !res.IsError || len(codes) == 0 || slices.ContainsFunc(codes, func(c string) bool { return c != row.MCP }) || !slices.Equal(paths, want) {
					t.Errorf("%s answered %v at %v, the table says %s at %v: %s", tool, codes, paths, row.MCP, want, contentText(res))
				}
			}
		})
	}
}

// TestPlannerRefusalReachesMCP: a refusal a planner answers (the golden
// path's environments and signature) reaches pacto_block_plan with its
// code and path unchanged.
func TestPlannerRefusalReachesMCP(t *testing.T) {
	for _, code := range []refusal.Code{refusal.EnvironmentNotDeclared, refusal.BlockSignatureUnverified} {
		s := blockServer(t, true, &echoPlanner{err: refusal.New(code, "environments[staging]", "refused by the planner")})
		res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"golden_path": pgRef}})
		if r := structuredRefusal(t, res); !res.IsError || r == nil || r.Code != code || r.Path != "environments[staging]" {
			t.Errorf("%s: %+v %s", code, r, contentText(res))
		}
	}
}

// TestBudgetEstimateTextOverMCP: pacto_block_plan refuses an agent's plan
// past the budget with the estimate as text, the same words POST
// /api/block/check holds for a person (pkg/dashboard TestBudgetRowsOnTheCheck),
// and answers the estimate itself.
func TestBudgetEstimateTextOverMCP(t *testing.T) {
	producers, facts, _ := budgetFixture(t, "budget-over")
	pg := conformanceBlock(t, "budget-over")
	pg.Files = map[string][]byte{block.ProducersFile: producers}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}},
		Registry: &fakeBlocks{blocks: []block.Block{pg}}, Facts: func(context.Context) block.Facts { return facts }})
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}}))
	values, _ := conformanceArgs(t, "budget-over")
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "block": conformanceRef, "values": values})
	rs := answeredRefusals(t, res)
	if len(rs) != 1 || !strings.Contains(rs[0].Message, "8 USD a month, ceiling 0; unknown: none") {
		t.Fatalf("%+v %s", rs, contentText(res))
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"estimate":{"currency":"USD","monthly":8}`) {
		t.Fatalf("no estimate in %s", b)
	}
}
