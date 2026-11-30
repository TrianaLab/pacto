package delivery

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// conformanceDir holds the cross-layer conformance table and its fixtures.
const conformanceDir = "../block/testdata"

// planElsewhere are the rows whose plan code another gate answers, with the
// test that pins it there; the parameters gate and the kernel never see
// them.
var planElsewhere = map[string]string{
	"unknown environment":              "TestProvisionEnvironmentNotDeclaredRefused",
	"raw claim in the deploy artifact": "TestRawInfraRefusedOnlyUnderIDP",
	"golden path signature unverified": "internal/app TestCreateUnverifiedPathHeld",
	"offering without producer":        "pkg/block TestOfferingWithoutProducerAtPublish",
	"producer not found":               "pkg/block TestProducerNotFound",
	"producer version missing":         "pkg/block TestProducerVersionMissing",
	"name taken":                       "pkg/block TestNameTakenByAnotherBlock",
	"name invalid":                     "pkg/block TestNameInvalidReplacesTemplateName",
	"slot required":                    "pkg/block TestResolveSlots",
	"slot type mismatch":               "pkg/block TestResolveSlots",
	"default out of range":             "pkg/block TestDefaultOutsideNodeIsDefaultOutOfRange",
	"bundled offering unavailable in a ladder environment": "pending 515-S8, the DM-09 rule's emitter",
	"offering in use":                              "pkg/block TestDeleteInUseRefusedWithCode",
	"version in use":                               "pkg/block TestRetireVersionInUse",
	"golden path in use":                           "pending 515-S8",
	"ladder in use":                                "pending 511-S9",
	"placement in use":                             "pending 511-S9",
	"catalog in use":                               "pending 515-S14",
	"block in use":                                 "pkg/block TestProducerDeleteInUseIsBlockInUse",
	"producer package not digest pinned":           "pkg/block TestProducerPlanChecksTheDeclaration",
	"unbound parameter":                            "pkg/block TestUnboundParameterNotDeclared",
	"parameter wider than its field":               "pkg/block TestWiderThanBoundIsOutOfRange",
	"privileged field tunable":                     "pkg/block TestPrivilegedTunableIsTierNotTunable",
	"privileged field exposed":                     "pkg/block TestPrivilegedEnumNeedsPerson",
	"producer resource not allowed":                "pkg/block TestOfferingInventoryAtPlanAndPublish",
	"offering without producer for an environment": "pkg/block TestOfferingProducersFallbackWithoutAvailability",
	"producer change on a production member":       "internal/app TestProducerPlanProductionNeedsPerson",
	"producer publisher not trusted":               "internal/app TestProducerUntrustedPublisherHeld",
	"producer not installed on a member":           "TestProvisionProducerNotInstalledFails",
}

// conformancePlanner is a planner that plans nothing: the rows are judged
// before a planner runs.
type conformancePlanner struct{}

func (conformancePlanner) Plan(context.Context, block.Change) (block.Plan, error) {
	return block.Plan{IntentDigest: "sha256:conformance"}, nil
}

func (conformancePlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}

// conformanceRegistry resolves the one offering the fixtures consume.
type conformanceRegistry struct{ b block.Block }

func (g conformanceRegistry) Resolve(context.Context, block.Ref) (block.Block, error) {
	return g.b, nil
}

func (g conformanceRegistry) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{}, nil
}

func (g conformanceRegistry) Head(context.Context, string) (string, error) {
	return "", nil
}

func (g conformanceRegistry) Previous(context.Context, block.Ref) (block.Ref, error) {
	return block.Ref{}, nil
}

// readConformance reads a file of the conformance fixtures.
func readConformance(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(conformanceDir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// conformanceOffering is the pg fixture as a resolved configuration ref and
// as the block the kernel resolves.
func conformanceOffering(t *testing.T) (validation.ResolvedConfigRef, block.Block) {
	t.Helper()
	o, err := contract.Parse(strings.NewReader(string(readConformance(t, "conformance/pg/pacto.yaml"))))
	if err != nil {
		t.Fatal(err)
	}
	schema := string(readConformance(t, "conformance/pg/schema.json"))
	fsys := fstest.MapFS{"schema.json": {Data: []byte(schema)}}
	r := validation.ResolvedConfigRef{Name: "database", Ref: "oci://reg.example/offerings/postgresql@sha256:pg", Provider: o, Offering: o,
		OfferingFS: fsys, ProviderFS: fsys, SchemaPath: "schema.json", Schema: compileSchema(schema)}
	doc, why := validation.OfferingSchema(r)
	if why != "" {
		t.Fatal(why)
	}
	return r, block.Block{Ref: block.Ref{Repo: "reg.example/offerings/postgresql", Version: "16.1.0", Digest: "sha256:pg"}, Kind: block.KindOffering, Name: "postgresql", Params: doc}
}

// fixtureValues are the database values a fixture sets inline and in its
// production file (nil when it has none).
func fixtureValues(t *testing.T, fixture string) (inline map[string]any, production any) {
	t.Helper()
	c, err := contract.Parse(strings.NewReader(string(readConformance(t, "conformance/"+fixture+"/pacto.yaml"))))
	if err != nil {
		t.Fatal(err)
	}
	inline = c.Configurations[0].Values
	if raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", fixture, "environments/production.yaml")); err == nil {
		var env map[string]any
		if err := contract.DecodeYAML(raw, &env); err != nil {
			t.Fatal(err)
		}
		production = env["database"]
	}
	return inline, production
}

// TestConformancePlan: every row the plan layer sees gets its plan code
// from both the delivery parameters gate and Kernel.PlanChange, the same
// code at both; the acceptance rows are judged by the kernel from the
// facts, and the rows another gate answers name the test that pins them.
func TestConformancePlan(t *testing.T) {
	var doc struct {
		Rows []struct{ Name, Fixture, Plan string }
	}
	if err := contract.DecodeYAML(readConformance(t, "conformance.yaml"), &doc); err != nil {
		t.Fatal(err)
	}
	r, offering := conformanceOffering(t)
	facts := map[string]block.Facts{
		"offering not accepted":       {Consumable: []string{"redis"}, Read: true},
		"offering acceptance unknown": {Consumable: []string{"redis"}},
	}
	for _, row := range doc.Rows {
		if row.Plan == "n/a" || planElsewhere[row.Name] != "" {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			var inline map[string]any
			var production any
			if row.Fixture != "" {
				inline, production = fixtureValues(t, row.Fixture)
				var gate []string
				for _, n := range parameterNotes(r, inline, production, "production") {
					gate = append(gate, string(n.code))
				}
				if len(gate) == 0 || slices.ContainsFunc(gate, func(c string) bool { return c != row.Plan }) {
					t.Fatalf("the parameters gate answered %v, the table says %s", gate, row.Plan)
				}
			} else if _, ok := facts[row.Name]; !ok {
				t.Fatalf("row %q has no fixture, no facts and no gate that pins it", row.Name)
			}
			k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: conformancePlanner{}}, Registry: conformanceRegistry{offering},
				Facts: func(context.Context) block.Facts { return facts[row.Name] }})
			edit := &block.Edit{Block: &offering.Ref, Values: inline}
			if m, ok := production.(map[string]any); ok {
				edit.Environments = map[string]map[string]any{"production": m}
			}
			p, _ := k.PlanChange(t.Context(), block.Change{Kind: block.KindService, Name: "orders", Edit: edit})
			var codes []string
			for _, x := range p.Refusals {
				codes = append(codes, string(x.Code))
			}
			if len(codes) == 0 || slices.ContainsFunc(codes, func(c string) bool { return c != row.Plan }) {
				t.Fatalf("Kernel.PlanChange answered %v, the table says %s", codes, row.Plan)
			}
		})
	}
}
