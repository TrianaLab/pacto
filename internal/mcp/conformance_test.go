package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// conformanceDir holds the cross-layer conformance table and its fixtures.
const conformanceDir = "../../pkg/block/testdata"

// conformancePaths are the fields each row's refusals sit at, sorted.
var conformancePaths = map[string][]string{
	"out of range":                   {"environments[production].values.storageGi", "values.storageGi"},
	"unknown key":                    {"values.storegeGi"},
	"class not offered":              {"values.class"},
	"contract field per environment": {"environments[production].values.engine"},
	"sensitive value inline":         {"values.password"},
	"required parameter missing":     {"values.region"},
	"offering not accepted":          {"offerings[postgresql]"},
	"offering acceptance unknown":    {"offerings[postgresql]"},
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
	"unknown environment":              "internal/app TestEnvironmentNotDeclared",
	"golden path signature unverified": "internal/app TestCreateUnverifiedPathHeld",
	"settings owned by GitOps":         "internal/app TestSettingsGitOpsOwnedReturnsCode",
	// pacto_block_check and pacto_block_plan reach the kernel these tests
	// drive: a coded rule over a consumer's values, the offering's own
	// parameter schema (pacto_block_test runs the same suite) and its
	// producer bindings.
	"public route without TLS":        "pkg/block TestCheckOfferingValuesAppliesRules",
	"offering schema open":            "pkg/block TestKernelTestChecks",
	"default out of range":            "pkg/block TestKernelTestChecks",
	"schema too large":                "pkg/block TestKernelTestChecks",
	"offering reference not pinned":   "pkg/block TestUnpinnedRefErrorUnderIdp",
	"unbound parameter":               "pkg/block TestUnboundParameterNotDeclared",
	"parameter wider than its field":  "pkg/block TestWiderThanBoundIsOutOfRange",
	"privileged field tunable":        "pkg/block TestPrivilegedTunableIsTierNotTunable",
	"privileged field exposed":        "pkg/block TestPrivilegedEnumNeedsPerson",
	"adoption target ambiguous":       "internal/app TestAdoptPlanAmbiguousName; internal/cli TestAdoptPlanShapesMatch",
	"settings key not declared":       "TestSettingsRowsOverMCP",
	"settings value out of range":     "TestSettingsRowsOverMCP",
	"setting needs a person":          "TestSettingsRowsOverMCP",
	"gate declaration open":           "TestSettingsRowsOverMCP",
	"placement in a system namespace": "TestSettingsRowsOverMCP",
}

const conformanceRef = "oci://reg.example/offerings/postgresql:16.1.0@sha256:pg"

// conformanceBlock is the pg fixture as the block the kernel resolves.
func conformanceBlock(t *testing.T) block.Block {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance/pg/schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc schemax.Doc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return block.Block{Ref: block.ParseRef(conformanceRef), Kind: block.KindOffering, Name: "postgresql", Params: doc}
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
	pg := conformanceBlock(t)
	for _, row := range doc.Rows {
		if row.MCP == "n/a" || mcpElsewhere[row.Name] != "" {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			want, ok := conformancePaths[row.Name]
			if !ok {
				t.Fatalf("row %q has no MCP driver: add its fields to conformancePaths, or the test that pins it to mcpElsewhere", row.Name)
			}
			facts := conformanceFacts[row.Name]
			k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &echoPlanner{}},
				Registry: &fakeBlocks{blocks: []block.Block{pg}}, Facts: func(context.Context) block.Facts { return facts }})
			s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Writes: true}}))
			values, envs := conformanceArgs(t, row.Fixture)
			for tool, args := range map[string]map[string]any{
				"pacto_block_check": {"ref": conformanceRef, "values": values, "environments": envs},
				"pacto_block_plan":  {"kind": "service", "name": "orders", "block": conformanceRef, "values": values, "environments": envs},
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
