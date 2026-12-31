package delivery

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// conformanceDir holds the cross-layer conformance table and its fixtures.
const conformanceDir = "../block/testdata"

// planElsewhere are the rows whose plan code another gate answers, with the
// test that pins it there; the parameters gate and the kernel never see
// them.
var planElsewhere = map[string]string{
	"host held on the cluster":                                 "TestGateRefusesHostHeldOnTheSameCluster; internal/app TestServiceEditRefusesOneHostInTwoEnvironments; examples/demo TestEveryClusterServesAHostOnce, TestADraftsOwnPreviewNeverHoldsItsHost",
	"attachment not accepted":                                  "pkg/block TestAttach; internal/app TestServiceAttach",
	"route through an unknown gateway":                         "pkg/block TestRouteGatewayRefusals; cmd/seedregistry TestSeedServesTheStarterCatalog",
	"a connection env name the offering does not give":         "pkg/validation TestCheckConnectionEnv",
	"no port for a network policy":                             "pkg/block TestNetworkRefusals; pkg/block TestServicePlanRendersItsNetwork",
	"no egress target":                                         "pkg/block TestNetworkExternalEgress",
	"egress unenforceable":                                     "pkg/block TestNetworkRefusals; pkg/block TestDataEndpoints",
	"would deny an observed flow":                              "pkg/block TestServicePlanRendersItsNetwork; pkg/block TestLadderTurningDefaultDenyOn",
	"unknown environment":                                      "TestProvisionEnvironmentNotDeclaredRefused",
	"raw claim in the deploy artifact":                         "TestRawInfraRefusedOnlyUnderIDP",
	"golden path signature unverified":                         "internal/app TestCreateUnverifiedPathHeld",
	"golden path upgrade conflict":                             "internal/app TestUpgradeOriginMergesAndReportsConflicts",
	"sensitive template file":                                  "internal/app TestCreateHoldsSensitiveFilesForAPerson",
	"offering without producer":                                "pkg/block TestOfferingWithoutProducerAtPublish",
	"producer not found":                                       "pkg/block TestProducerNotFound",
	"producer version missing":                                 "pkg/block TestProducerVersionMissing",
	"schema file missing":                                      "pkg/block TestMissingSchemaFileIsNoOutage",
	"name taken":                                               "pkg/block TestNameTakenByAnotherBlock",
	"name invalid":                                             "pkg/block TestNameInvalidReplacesTemplateName",
	"slot required":                                            "pkg/block TestResolveSlots",
	"use not allowed":                                          "pkg/block TestAllowEntryNeverAdmitsAnotherEnvironment",
	"hosts disagree":                                           "pkg/block TestHostsDisagreeRefusesThePlan",
	"slot type mismatch":                                       "pkg/block TestResolveSlots",
	"default out of range":                                     "pkg/block TestDefaultOutsideNodeIsDefaultOutOfRange",
	"bundled offering unavailable in a ladder environment":     "pkg/block TestBundledOfferingUnavailableOnLadder",
	"offering in use":                                          "pkg/block TestDeleteInUseRefusedWithCode",
	"version in use":                                           "pkg/block TestRetireVersionInUse",
	"golden path in use":                                       "pkg/block TestGoldenPathDeleteInUseRetireAllowed",
	"ladder in use":                                            "pkg/block TestLadderAndPlacementDeleteInUse; internal/app TestLadderPlanRefusesDroppingAFollowedLadder",
	"adapter interface mismatch":                               "pkg/block TestAdaptersOf",
	"adapter key conflict":                                     "pkg/block TestAdaptersOf",
	"extension shadows core":                                   "pkg/block TestOfferingPlanRerunsStaticLeg",
	"adapter core unmapped":                                    "pkg/block TestOfferingPlanRerunsStaticLeg",
	"adapter field target invalid":                             "pkg/block TestOfferingPlanRerunsStaticLeg",
	"adapter output missing":                                   "pkg/block TestOfferingPlanRerunsStaticLeg",
	"adapter output undeclared":                                "pkg/block TestOfferingPlanRerunsStaticLeg",
	"adapter partial coverage":                                 "pkg/block TestOfferingPlanRerunsStaticLeg",
	"adapter not conformant":                                   "TestAdapterProofGate",
	"extension not applied":                                    "TestProvisionPicksTheAdapterPerEnvironment",
	"extension owner mismatch":                                 "pkg/validation TestBindingValueFindings",
	"composites unchecked":                                     "internal/app TestCatalogPlanWithNoClusterNotesUnknownUse",
	"interface not served":                                     "TestProvisionInterfaceRefRefused",
	"placement in use":                                         "pkg/block TestLadderAndPlacementDeleteInUse; internal/app TestPlacementDeleteInUse",
	"block in use":                                             "pkg/block TestProducerDeleteInUseIsBlockInUse",
	"unbound parameter":                                        "pkg/block TestUnboundParameterNotDeclared",
	"parameter wider than its field":                           "pkg/block TestWiderThanBoundIsOutOfRange",
	"privileged field tunable":                                 "pkg/block TestPrivilegedTunableIsTierNotTunable",
	"privileged field exposed":                                 "pkg/block TestPrivilegedEnumNeedsPerson",
	"offering reference not pinned":                            "TestUnpinnedRefSameCodeCheckAndGate",
	"restore over a non-empty namespace":                       "TestRestoreOverNonEmptyNamespaceNeedsPersonAndListsObjects",
	"restore into another namespace":                           "TestRestoreTargetBounds",
	"producer package not digest pinned":                       "pkg/block TestProducerPlanChecksTheDeclaration",
	"producer resource not allowed":                            "pkg/block TestOfferingInventoryAtPlanAndPublish",
	"offering without producer for an environment":             "pkg/block TestOfferingProducersFallbackWithoutAvailability",
	"producer change on a production member":                   "internal/app TestProducerPlanProductionNeedsPerson",
	"offering binding needs a person":                          "tests/catalog TestStarterBindingGate",
	"producer publisher not trusted":                           "internal/app TestProducerUntrustedPublisherHeld",
	"producer not installed on a member":                       "TestProvisionProducerNotInstalledFails",
	"environment offering produces no cluster":                 "TestEnvironmentOfferingGate",
	"cluster interface missing":                                "internal/app TestDeclareClusterOfferingRefusedWithoutInterface, the offering acceptance plan",
	"provider config missing":                                  "TestProviderConfigMissingRefusesAtParameters",
	"static credentials refused":                               "TestProviderConfigMissingRefusesAtParameters",
	"environment delete needs a person":                        "TestEnvironmentDeleteNeedsPersonUnlessExpired",
	"environment offering at scope namespace":                  "internal/app TestEnvironmentRefusedAtScopeNamespace",
	"applier overlap":                                          "internal/app TestSourcePlanApplierOverlap",
	"catalog in use":                                           "internal/app TestCatalogDocumentPlan; examples/demo TestDemoCatalogInUse",
	"source in use":                                            "internal/app TestSourceDeleteInUse",
	"member in use":                                            "internal/app TestMemberPlan",
	"overlay adds a property":                                  "pkg/block TestKernelPlanOverlay",
	"overlay loosens a tier":                                   "pkg/block TestKernelPlanOverlay",
	"value inside the publisher range and outside the overlay": "pkg/block TestKernelPlanOverlay",
	"untrusted publisher":                                      "internal/app TestImportHeldUntrustedPublisher",
	"adoption target ambiguous":                                "internal/app TestAdoptPlanAmbiguousName",
	"settings key not declared":                                "internal/app TestSettingsPlanRefusesUnknownAndOutOfRange",
	"settings value out of range":                              "internal/app TestSettingsPlanRefusesUnknownAndOutOfRange",
	"setting needs a person":                                   "internal/app TestSettingsPlanAgentSensitiveKeyNeedsPerson",
	"gate declaration open":                                    "internal/app TestPolicyKindRefusesOpenDeclaration",
	"placement in a system namespace":                          "internal/app TestPlacementPlanTargets",
	"stage gate out of range":                                  "internal/app TestStagePlanRefusesAndDeletes",
	"interface core edit opens the core":                       "internal/app TestInterfaceCoreEditRefusesAnOpenCore",
	"brownfield adapter sets its mapping":                      "internal/app TestAdapterMappingEditPublishes",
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

// conformanceOffering is the offering fixture dir (pg, or a row's own) as a
// resolved configuration ref and as the block the kernel resolves.
func conformanceOffering(t *testing.T, dir string) (validation.ResolvedConfigRef, block.Block) {
	t.Helper()
	o, err := contract.Parse(strings.NewReader(string(readConformance(t, "conformance/"+dir+"/pacto.yaml"))))
	if err != nil {
		t.Fatal(err)
	}
	schema := string(readConformance(t, "conformance/"+dir+"/schema.json"))
	fsys := fstest.MapFS{"schema.json": {Data: []byte(schema)}}
	// an offering's producers file narrows its schema by its overlay (D2)
	if raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", dir, block.ProducersFile)); err == nil {
		fsys[block.ProducersFile] = &fstest.MapFile{Data: raw}
	}
	r := validation.ResolvedConfigRef{Name: "database", Ref: "oci://reg.example/offerings/postgresql@sha256:pg", Provider: o, Offering: o,
		OfferingFS: fsys, ProviderFS: fsys, SchemaPath: "schema.json", Schema: compileSchema(schema)}
	doc, why := validation.OfferingSchema(r)
	if why != "" {
		t.Fatal(why)
	}
	return r, block.Block{Ref: block.Ref{Repo: "reg.example/offerings/" + o.Service.Offering, Version: o.Service.Version, Digest: "sha256:pg"}, Kind: block.KindOffering, Name: o.Service.Offering, Params: doc}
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

// gateFixture loads a conformance fixture, asserts the delivery parameters
// gate answers only the row's plan code for it, and returns the offering and
// values the kernel is then asked to plan with.
func gateFixture(t *testing.T, fixture, plan string, lists *validation.AllowedLists) (offering block.Block, inline map[string]any, production any) {
	t.Helper()
	c, err := contract.Parse(strings.NewReader(string(readConformance(t, "conformance/"+fixture+"/pacto.yaml"))))
	if err != nil {
		t.Fatal(err)
	}
	from := "pg" // the offering folder the fixture's configuration refers to
	if len(c.Configurations) > 0 && strings.HasPrefix(c.Configurations[0].Ref, "../") {
		from = strings.TrimPrefix(c.Configurations[0].Ref, "../")
	}
	r, offering := conformanceOffering(t, from)
	if c.Service.Offering != "" {
		r, offering = conformanceOffering(t, fixture)
	} else {
		inline, production = fixtureValues(t, fixture)
	}
	var gate []string
	for _, n := range parameterNotes(r, nil, inline, production, "production", lists) {
		gate = append(gate, string(n.code))
	}
	if len(gate) == 0 || slices.ContainsFunc(gate, func(c string) bool { return c != plan }) {
		t.Fatalf("the parameters gate answered %v, the table says %s", gate, plan)
	}
	return offering, inline, production
}

// TestConformancePlan: every row the plan layer sees gets its plan code
// from both the delivery parameters gate and Kernel.PlanChange, the same
// code at both; the acceptance rows are judged by the kernel from the
// facts, and the rows another gate answers name the test that pins them. A
// row whose fixture is an offering consumes it with no values.
func TestConformancePlan(t *testing.T) {
	var doc struct {
		Rows []struct{ Name, Fixture, Plan string }
	}
	if err := contract.DecodeYAML(readConformance(t, "conformance.yaml"), &doc); err != nil {
		t.Fatal(err)
	}
	// The installation lists the fixtures' closed fields are judged against.
	lists := &validation.AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"letsencrypt"}, IdentityProviders: []string{"corp"}, StorageLocations: []string{"default", "offsite"}}
	facts := map[string]block.Facts{
		"offering not accepted":       {Consumable: []string{"redis"}, Read: true},
		"offering acceptance unknown": {Consumable: []string{"redis"}},
	}
	for _, row := range doc.Rows {
		if row.Plan == "n/a" || strings.HasPrefix(row.Plan, "pending: ") || planElsewhere[row.Name] != "" {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			if codes, ok := planBudgetRow(t, row.Fixture); ok {
				if len(codes) == 0 || slices.ContainsFunc(codes, func(c string) bool { return c != row.Plan }) {
					t.Fatalf("Kernel.PlanChange answered %v as an agent, the table says %s", codes, row.Plan)
				}
				return
			}
			var inline map[string]any
			var production any
			_, offering := conformanceOffering(t, "pg")
			if row.Fixture != "" {
				offering, inline, production = gateFixture(t, row.Fixture, row.Plan, lists)
			} else if _, ok := facts[row.Name]; !ok {
				t.Fatalf("row %q has no fixture, no facts and no gate that pins it", row.Name)
			}
			k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: conformancePlanner{}}, Registry: conformanceRegistry{offering},
				Facts: func(context.Context) block.Facts { f := facts[row.Name]; f.Allowed = lists; return f }})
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

// budgetFixture is a budget row's fixture: the offering's producers file
// and the installation's budget and claims (budget.yaml); ok false for a
// fixture with no budget.yaml.
func budgetFixture(t *testing.T, fixture string) (producers []byte, facts block.Facts, ok bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", fixture, "budget.yaml"))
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
	return readConformance(t, "conformance/"+fixture+"/producers.yaml"), block.Facts{Read: true, Trust: &block.Trust{Budget: doc.Budget}, Claims: doc.Claims}, true
}

// planBudgetRow is the codes Kernel.PlanChange answers a budget row's
// fixture when an agent plans it; ok false for any other row.
func planBudgetRow(t *testing.T, fixture string) (codes []string, ok bool) {
	t.Helper()
	producers, facts, ok := budgetFixture(t, fixture)
	if !ok {
		return nil, false
	}
	_, offering := conformanceOffering(t, "pg")
	offering.Files = map[string][]byte{block.ProducersFile: producers}
	inline, _ := fixtureValues(t, fixture)
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: conformancePlanner{}}, Registry: conformanceRegistry{offering},
		Facts: func(context.Context) block.Facts { return facts }})
	p, _ := k.PlanChange(block.WithAgent(t.Context()), block.Change{Kind: block.KindService, Name: "orders", Edit: &block.Edit{Block: &offering.Ref, Values: inline}})
	for _, x := range p.Refusals {
		codes = append(codes, string(x.Code))
	}
	return codes, true
}

// TestUnpinnedRefSameCodeCheckAndGate: the conformance fixture's tag-only
// offering reference is OfferingRefNotPinned from the check pacto check
// runs (block.UnpinnedOfferings, refused under the platform profile), from
// the provision gate (Unknown, held) and from Kernel.PlanChange.
func TestUnpinnedRefSameCodeCheckAndGate(t *testing.T) {
	c, err := contract.Parse(strings.NewReader(string(readConformance(t, "conformance/unpinned/pacto.yaml"))))
	if err != nil {
		t.Fatal(err)
	}
	r, offering := conformanceOffering(t, "pg")
	r.Ref = c.Configurations[0].Ref
	found, refused := block.UnpinnedOfferings(c, validation.ConfigRefs{"database": r}, block.Facts{Profile: block.ProfilePlatform})
	if !refused || len(found) != 1 || found[0].Code != refusal.OfferingRefNotPinned {
		t.Fatalf("check: %v %v", refused, found)
	}
	to := consumer(c2, "", r)
	in := provisionIn(Revision{}, to)
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || v.Citation["code"] != string(refusal.OfferingRefNotPinned) {
		t.Fatalf("gate: %+v", v)
	}
	unpinned := offering.Ref
	unpinned.Digest = ""
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: conformancePlanner{}}, Registry: conformanceRegistry{offering}})
	p, _ := k.PlanChange(t.Context(), block.Change{Kind: block.KindService, Name: "orders", Edit: &block.Edit{Block: &unpinned}})
	if len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.OfferingRefNotPinned || p.IntentDigest != "" {
		t.Fatalf("kernel: %+v", p)
	}
}
