package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// strictSchema is a tiered offering schema that closes its properties.
const strictSchema = `{"type":"object","additionalProperties":false,"properties":{
  "class":{"type":"string","enum":["small","large"],"x-pacto-tier":"tunable"},
  "storageGi":{"type":"integer","maximum":100,"x-pacto-tier":"tunable"},
  "version":{"type":"string","x-pacto-tier":"contract"}}}`

// acceptedSignature is a signature a publisher rule verified, of a CI
// identity whose certificate attests the platform team's source
// repository.
func acceptedSignature() *fleet.BundleProvenance {
	return &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci@acme", SignerRepository: platformSource, SignerWorkflow: platformSource + "/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push",
		SignerRepositoryID: platformSourceID, SignerRepositoryOwnerID: acmeOwnerID, SignerRef: "refs/heads/main"}}
}

// platformSource is the source repository acceptedSignature's CI attests.
const platformSource = "https://github.com/acme/platform"

// platformSourceID is platformSource's immutable repository id.
const platformSourceID = "491435723"

// ciDeclarers is an installation signer policy whose owner policy gives
// every registry repository to team platform and platformSource to its
// source repositories: acceptedSignature's CI publishes anywhere.
func ciDeclarers() *fleet.DeclarationSignerPolicy {
	return &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{},
		TeamRepositories:       map[string][]string{"platform": {"*", "*/*", "*/*/*", "*/*/*/*", "*/*/*/*/*"}},
		TeamSourceRepositories: map[string][]fleet.SourceRepository{"platform": {{Repository: platformSource, ID: platformSourceID, Ref: "refs/heads/main"}}}, SourceOwnerID: acmeOwnerID}
}

// provisionIn is a provision of to, the revision running in staging, after
// from, by the promoter on an auto-nonbreaking Stage, with every offering
// accepted and the provisioning reports read in whole.
func provisionIn(from, to Revision) PlanInput {
	in := PlanInput{
		Spec: OperationSpec{Type: TypeProvision, Stage: "invoices-staging", Facet: FacetProvision,
			Params: Params{From: from.ContractRef, To: to.ContractRef}, Actor: Actor{User: "system:serviceaccount:pacto:promoter"}},
		Stage:     StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging", ApplyRef: ApplyRef{Name: "invoices"}},
		Status:    StageStatus{Level: LevelAutoNonBreaking},
		Namespace: "team-billing", From: from, To: to, Class: ClassController, Running: to.ContractRef, LastProvisioned: from.ContractRef,
		Snapshot: &fleet.FleetSnapshot{GeneratedAt: now, Services: map[fleet.ServiceKey]*fleet.ServiceRecord{}},
	}
	for _, r := range to.ConfigRefs {
		in.Offerings = append(in.Offerings, OfferingRevision{Ref: r.Ref, Signature: acceptedSignature(), Declarers: ciDeclarers()})
	}
	return in
}

// declareEnvironment moves in to the Stage environment env, which To's
// contract declares.
func declareEnvironment(in *PlanInput, env string) {
	in.Stage.Environment = env
	if c := in.To.Bundle.Contract; !slices.ContainsFunc(c.Environments, func(e contract.Environment) bool { return e.Name == env }) {
		c.Environments = append(c.Environments, contract.Environment{Name: env})
	}
}

// createIn provisions a first stateless postgresql in staging.
func createIn() PlanInput {
	return provisionIn(Revision{}, consumer(c2, "", offeringRef(c3, pgSchema, false)))
}

func verdictOf(t *testing.T, p Plan, gate string) Verdict {
	t.Helper()
	for _, v := range p.Verdicts {
		if v.Gate == gate {
			return v
		}
	}
	t.Fatalf("no %s verdict in %+v", gate, p.Verdicts)
	return Verdict{}
}

func planOf(in PlanInput) Plan { return PlanFor(context.Background(), in) }

// TestProvisionEnvironmentNotDeclaredRefused: a contract that declares
// environments but not the Stage's is refused, since no report of what is
// provisioned there would be accepted.
func TestProvisionEnvironmentNotDeclaredRefused(t *testing.T) {
	in := createIn()
	in.Stage.Environment = "qa"
	p := planOf(in)
	if v := verdictOf(t, p, GateProvisionTarget); v.Result != Fail || v.Citation["code"] != string(refusal.EnvironmentNotDeclared) {
		t.Fatalf("got %+v", v)
	}
	in.To.Bundle.Contract.Environments = nil
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Pass {
		t.Fatalf("a contract with no environments: got %+v", v)
	}
}

func TestProvisionNonDestructiveStagingAutoProceeds(t *testing.T) {
	p := planOf(createIn())
	for _, v := range p.Verdicts {
		if v.Result != Pass {
			t.Errorf("%s = %s: %s", v.Gate, v.Result, v.Message)
		}
	}
	if len(p.Verdicts) != 5 || p.Predicted != PredictProceeds || p.Floor.Human || p.Provision == nil || len(p.Provision.Changes) != 1 {
		t.Fatalf("got %+v", p)
	}
	if p.Floor.Owners[0] != "team-invoices" {
		t.Errorf("owners = %v", p.Floor.Owners)
	}
}

func TestProvisionInferredOfferingRejected(t *testing.T) {
	r := offeringRef(c3, pgSchema, false)
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat,
		Fields: []contract.Inferred{{Field: "service.offering", Value: "postgresql", Source: "xrd.yaml", Confidence: contract.ConfidenceLikely}}}
	r.OfferingFS = fstest.MapFS{contract.InferredRecordFile: {Data: rec.Marshal()}}
	p := planOf(provisionIn(Revision{}, consumer(c2, "", r)))
	if v := verdictOf(t, p, GateOffering); v.Result != Fail || v.Citation["code"] != string(refusal.OfferingNotAccepted) || !strings.Contains(v.Message, "inferred") {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictRejected || p.Floor.Human {
		t.Errorf("got %s %+v", p.Predicted, p.Floor)
	}
	// A person's declaration keeps the record: the offering is no longer
	// inferred, and neither is a folder's completion record.
	for name, rec := range map[string]*contract.InferredRecord{
		"declared": {Format: contract.InferredRecordFormat, Fields: rec.Fields, Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker: contract.InferredSigner{Subject: "carol@example.com", Issuer: "https://dex.example", Class: contract.SignerClassHuman}}},
		"folder": {Format: contract.InferredRecordFormat},
	} {
		r.OfferingFS = fstest.MapFS{contract.InferredRecordFile: {Data: rec.Marshal()}}
		if v := verdictOf(t, planOf(provisionIn(Revision{}, consumer(c2, "", r))), GateOffering); strings.Contains(v.Message, "is inferred") {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

func TestProvisionNotAcceptedRejected(t *testing.T) {
	in := createIn()
	in.Offerings[0].Signature = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified, Source: fleet.SignatureSourceOperator}}
	v := verdictOf(t, planOf(in), GateOffering)
	if v.Result != Fail || v.Citation["code"] != string(refusal.OfferingNotAccepted) || !strings.Contains(v.Citation["next"], "pacto block plan offering/postgresql") {
		t.Fatalf("got %+v", v)
	}
}

func TestProvisionAcceptanceUnknownAsksPerson(t *testing.T) {
	in := createIn()
	in.Offerings = nil
	p := planOf(in)
	if v := verdictOf(t, p, GateOffering); v.Result != Unknown || !strings.Contains(v.Message, "checks no signatures") {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown || !strings.Contains(p.Question, "Asked of: team-invoices") {
		t.Errorf("got %s %+v %q", p.Predicted, p.Floor, p.Question)
	}
}

func TestProvisionUnpinnedRefIsUnknown(t *testing.T) {
	r := offeringRef(c3, pgSchema, false)
	r.Ref = "oci://reg.example/offerings/postgresql:1.0.0"
	v := verdictOf(t, planOf(provisionIn(Revision{}, consumer(c2, "", r))), GateOffering)
	if v.Result != Unknown || v.Citation["next"] != "pacto lock" || v.Citation["code"] != string(refusal.OfferingRefNotPinned) {
		t.Fatalf("got %+v", v)
	}
}

// withDependency is to with a dependency on the postgresql offering.
func withDependency(to Revision, d contract.Dependency) Revision {
	d.Name, d.Ref = "postgresql", "oci://reg.example/offerings/postgresql"
	to.Bundle.Contract.Dependencies = append(to.Bundle.Contract.Dependencies, d,
		contract.Dependency{Name: "other", Ref: "oci://reg.example/pactos/other", Compatibility: "^9.0.0"}, contract.Dependency{Name: "external"})
	return to
}

func TestProvisionOutOfRangeRejected(t *testing.T) {
	to := withDependency(consumer(c2, "", offeringRef(c3, pgSchema, false)), contract.Dependency{Compatibility: "^2.0.0"})
	v := verdictOf(t, planOf(provisionIn(Revision{}, to)), GateOffering)
	if v.Result != Fail || v.Citation["code"] != string(refusal.OfferingNotAccepted) || !strings.Contains(v.Message, "outside the range ^2.0.0") {
		t.Fatalf("got %+v", v)
	}
	inRange := withDependency(consumer(c2, "", offeringRef(c3, pgSchema, false)), contract.Dependency{Compatibility: "^1.0.0"})
	if v := verdictOf(t, planOf(provisionIn(Revision{}, inRange)), GateOffering); v.Result != Pass {
		t.Errorf("in range: got %+v", v)
	}
	unknown := withDependency(consumer(c2, "", offeringRef(c3, pgSchema, false)), contract.Dependency{Compatibility: contract.CompatibilityUnknown})
	if v := verdictOf(t, planOf(provisionIn(Revision{}, unknown)), GateOffering); v.Result != Unknown || !strings.Contains(v.Message, "range not declared") {
		t.Errorf("unknown range: got %+v", v)
	}
}

func TestProviderCannotSatisfyListsEveryMismatch(t *testing.T) {
	to := withDependency(consumer(c2, "", offeringRef(c3, pgSchema, false)), contract.Dependency{
		Requires: []contract.Requirement{{Interface: "sql"}, {Interface: "replication"}}})
	v := verdictOf(t, planOf(provisionIn(Revision{}, to)), GateOffering)
	if v.Result != Fail || v.Citation["code"] != string(refusal.ProviderCannotSatisfy) || !strings.Contains(v.Message, "interface sql") || !strings.Contains(v.Message, "interface replication") {
		t.Fatalf("got %+v", v)
	}
}

// strictRef is the postgresql offering under strictSchema, its schema
// compiled as a bundle resolver compiles it.
func strictRef(t *testing.T) validation.ResolvedConfigRef {
	t.Helper()
	return offeringRef(c3, strictSchema, true)
}

func TestProvisionParametersListEveryCode(t *testing.T) {
	to := consumer(c2, "database: {storageGi: 999, class: medim, extra: 1, version: '17'}\n", strictRef(t))
	v := verdictOf(t, planOf(provisionIn(Revision{}, to)), GateParameters)
	for _, code := range []string{"ParameterOutOfRange", "ClassNotOffered", "ParameterNotDeclared", "TierNotTunable"} {
		if !strings.Contains(v.Citation["code"], code) {
			t.Errorf("no %s in %+v", code, v)
		}
	}
	if v.Result != Fail {
		t.Fatalf("got %+v", v)
	}
	if v := verdictOf(t, planOf(provisionIn(Revision{}, consumer(c2, "database: {storageGi: 50}\n", strictRef(t)))), GateParameters); v.Result != Pass {
		t.Errorf("values inside the parameters: got %+v", v)
	}
	// No compiled schema: the values cannot be checked.
	r := strictRef(t)
	r.Schema = nil
	if v := verdictOf(t, planOf(provisionIn(Revision{}, consumer(c2, "", r))), GateParameters); v.Result != Unknown {
		t.Errorf("uncompiled schema: got %+v", v)
	}
}

// reportOf is a verified, current Observed report of service naming object.
func reportOf(service, object string) fleet.ProvisioningRecord {
	return fleet.ProvisioningRecord{ServiceKey: fleet.NewServiceKey(service), Service: service, Outcome: string(evidence.Observed),
		Verified: true, ObservedAt: now, ExternalRef: fleet.ManagedObjectRef("PostgreSQLInstance", "team-billing", object[strings.IndexByte(object, '/')+1:])}
}

func TestProvisionImpactOtherConsumerAsksTheirOwners(t *testing.T) {
	in := createIn()
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{reportOf("reports", "team-billing/invoices-database-staging")}
	in.Snapshot.Services[fleet.NewServiceKey("reports")] = &fleet.ServiceRecord{Name: "reports", Owner: contract.Owner{Team: "team-reports"}}
	p := planOf(in)
	v := verdictOf(t, p, GateImpact)
	if v.Result != Fail || !strings.Contains(v.Message, "reports reports using it too") || !strings.Contains(v.Citation["next"], "ask team-reports") {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictRejected {
		t.Errorf("got %s", p.Predicted)
	}
}

func TestProvisionImpactHiddenConsumerNotNamed(t *testing.T) {
	in := createIn()
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{reportOf("secret-service", "team-billing/invoices-database-staging")}
	v := verdictOf(t, planOf(in), GateImpact)
	if v.Result != Fail || strings.Contains(v.Message+v.Citation["next"], "secret-service") || !strings.Contains(v.Message, "another consumer you may not see") {
		t.Fatalf("got %+v", v)
	}
}

func TestProvisionImpactUnknownWithoutEvidenceSource(t *testing.T) {
	in := createIn()
	in.ProvisionedWhy = "no Evidence Server is configured"
	p := planOf(in)
	if v := verdictOf(t, p, GateImpact); v.Result != Unknown || !strings.Contains(v.Message, "no Evidence Server") {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictHeld {
		t.Errorf("got %s", p.Predicted)
	}
}

// deleteIn drops a stateless postgresql in staging.
func deleteIn() PlanInput {
	from := consumer(c1, "", offeringRef(c3, pgSchema, false))
	return provisionIn(from, consumer(c2, ""))
}

func TestProvisionImpactNoCoverageIsUnknown(t *testing.T) {
	in := deleteIn()
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Unknown || !strings.Contains(v.Message, "no current report shows this resource") {
		t.Fatalf("no report: got %+v", v)
	}
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{reportOf("invoices", "team-billing/invoices-database-staging")}
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Pass {
		t.Fatalf("own report: got %+v", v)
	}
	silent := reportOf("invoices", "team-billing/invoices-database-staging")
	silent.ObservedAt = now.Add(-4 * time.Hour)
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{silent}
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Unknown || !strings.Contains(v.Message, "no current report shows this resource") {
		t.Fatalf("a report its adapter stopped renewing: got %+v", v)
	}
	cluster := reportOf("invoices", "")
	cluster.ExternalRef = fleet.ManagedObjectRef("Backup", "", ClusterResourceName("team-billing", "invoices-database-staging"))
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{cluster}
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Pass {
		t.Fatalf("own report of a cluster-scoped composite: got %+v", v)
	}
	stale := reportOf("invoices", "team-billing/invoices-database-staging")
	stale.Verified = false
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{stale}
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Unknown {
		t.Fatalf("unverified report: got %+v", v)
	}
}

// TestProvisionImpactRetireKnowsItsOwnReport: as the environment retires a
// provision has no To, and the service's own report, which carries its
// domain, is still its own, never another consumer.
func TestProvisionImpactRetireKnowsItsOwnReport(t *testing.T) {
	in := deleteIn()
	in.Spec.Params.To, in.To = "", Revision{}
	own := reportOf("invoices", "team-billing/invoices-database-staging")
	own.Domain = contract.OCIDomain(in.Spec.Params.From)
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{own}
	in.Snapshot.Services[own.ServiceKey] = &fleet.ServiceRecord{Name: "invoices", Owner: contract.Owner{Team: "team-invoices"}}
	if own.Domain == "" {
		t.Fatal("the fixture names no domain")
	}
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Pass {
		t.Fatalf("got %+v", v)
	}
}

// TestProvisionImpactStaleOtherConsumerIsUnknown: another consumer's stale
// report naming the resource is unknown, never "no other consumer".
func TestProvisionImpactStaleOtherConsumerIsUnknown(t *testing.T) {
	in := createIn()
	stale := reportOf("reports", "team-billing/invoices-database-staging")
	stale.ObservedAt = now.Add(-30 * 24 * time.Hour)
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{stale}
	in.Snapshot.Services[stale.ServiceKey] = &fleet.ServiceRecord{Name: "reports", Owner: contract.Owner{Team: "team-reports"}}
	if !in.Snapshot.ReportStale(stale.ObservedAt) {
		t.Fatal("the fixture is not stale")
	}
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Unknown || !strings.Contains(v.Message, "reports naming it is stale") {
		t.Fatalf("got %+v", v)
	}
}

// destructiveIn deletes a stateful postgresql in staging that reports.
func destructiveIn() PlanInput {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	in := provisionIn(from, consumer(c2, ""))
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{reportOf("invoices", "team-billing/invoices-database-staging")}
	return in
}

func TestDestructiveGateNeverPasses(t *testing.T) {
	p := planOf(destructiveIn())
	v := verdictOf(t, p, GateDestructive)
	if v.Result != Unknown || v.Citation["code"] != string(refusal.DestructiveNeedsPerson) || !strings.Contains(v.Message, "delete resource team-billing/invoices-database-staging") {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictHeld || p.Floor.Decision != Approve || !strings.HasPrefix(p.Question, "Provision invoices") || !strings.Contains(p.Question, "delete resource team-billing/invoices-database-staging") {
		t.Errorf("got %s %+v %q", p.Predicted, p.Floor, p.Question)
	}
}

func TestProvisionFloorIgnoresAutonomyForDestructive(t *testing.T) {
	in := destructiveIn()
	in.Status.Level = LevelAutonomous
	if p := planOf(in); !p.Floor.Human || p.Predicted != PredictHeld {
		t.Fatalf("got %+v", p)
	}
}

func TestProvisionFloorProductionAlwaysPerson(t *testing.T) {
	in := createIn()
	in.Status.Level = LevelAutonomous
	declareEnvironment(&in, "prod")
	p := planOf(in)
	if !p.Floor.Human || p.Predicted != PredictHeld || !strings.Contains(p.Question, "prod is production") {
		t.Fatalf("got %+v", p)
	}
}

func TestProvisionFloorLastRungIsProduction(t *testing.T) {
	in := createIn()
	view := &EnvironmentsView{Declared: []LadderRung{{Name: "dev"}, {Name: "staging", Upstream: "dev"}, {Name: "live", Upstream: "staging"}},
		Confirmed: []LadderRung{{Name: "preview"}}}
	in.Production, in.Ladder, in.Status.Level = view.Production(), view.Rungs(), LevelAutonomous
	if p := planOf(in); p.Floor.Human {
		t.Fatalf("staging held: %+v", p)
	}
	// An environment the known ladder does not name is one Pacto cannot
	// tell is not production.
	for _, env := range []string{"customer-acme", "eu-live"} {
		declareEnvironment(&in, env)
		if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "cannot tell it is not") {
			t.Fatalf("%s, off the ladder, proceeds: %+v", env, p)
		}
	}
	in.Stage.Environment = "staging"
	declareEnvironment(&in, "live")
	if p := planOf(in); !p.Floor.Human {
		t.Fatalf("live, the rung that ends the declared ladder, proceeds: %+v", p)
	}
	// A confirmed rung is a leaf beside the declared ladder: it ends none.
	declareEnvironment(&in, "preview")
	if p := planOf(in); p.Floor.Human {
		t.Fatalf("preview, a confirmed leaf, held: %+v", p)
	}
	// A temporary environment never ends a ladder, even when its name does.
	temporary := func(env string) {
		declareEnvironment(&in, env)
		envs := in.To.Bundle.Contract.Environments
		envs[slices.IndexFunc(envs, func(e contract.Environment) bool { return e.Name == env })].Lifetime = contract.EnvironmentTemporary
	}
	temporary("live")
	if p := planOf(in); p.Floor.Human {
		t.Fatalf("a temporary live held: %+v", p)
	}
	temporary("prod")
	if p := planOf(in); !p.Floor.Human {
		t.Fatalf("a temporary prod, production by name, proceeds: %+v", p)
	}
	view.LadderUnread = "more than 64 ladder records"
	in.Production, in.Ladder = view.Production(), view.Rungs()
	declareEnvironment(&in, "qa")
	if p := planOf(in); in.Production != nil || in.Ladder != nil || !p.Floor.Human {
		t.Fatalf("a ladder read in part is unknown, so qa asks a person: %+v", p)
	}
	if (*EnvironmentsView)(nil).Production() != nil || (&EnvironmentsView{}).Production() != nil {
		t.Error("no view is no ladder")
	}
}

func TestProvisionFloorProdSegmentIsProduction(t *testing.T) {
	for _, name := range []string{"prod-eu", "eu-prod", "production", "eu-production-1"} {
		if !ProductionEnvironment(name, nil) {
			t.Errorf("%s is not production", name)
		}
	}
	if ProductionEnvironment("staging", nil) || ProductionEnvironment("product", []string{"live"}) || !ProductionEnvironment("live", []string{"live"}) {
		t.Error("only a segment or a listed name is production")
	}
	if !productionUnclear("live", "", false) || productionUnclear("live", "", true) || productionUnclear("pr-1", contract.EnvironmentTemporary, false) ||
		productionUnclear("dev", "", false) || productionUnclear("stage", "", false) {
		t.Error("unclear only with no ladder, outside development, staging and temporary environments")
	}
	in := createIn()
	in.Status.Level = LevelAutonomous
	declareEnvironment(&in, "live")
	if p := planOf(in); !p.Floor.Human {
		t.Fatalf("live with no ladder proceeds: %+v", p)
	}
}

func TestProvisionFloorLevelNotAutomaticAsks(t *testing.T) {
	in := createIn()
	in.Status.Level = LevelAdvise
	if p := planOf(in); !p.Floor.Human || p.Floor.Decision != Approve {
		t.Fatalf("got %+v", p)
	}
}

func TestProvisionUnknownNeverProceeds(t *testing.T) {
	for name, mutate := range map[string]func(*PlanInput){
		"unpinned": func(in *PlanInput) {
			r := in.To.ConfigRefs["database"]
			r.Ref = "oci://reg.example/offerings/postgresql:1.0.0"
			in.To.ConfigRefs["database"] = r
		},
		"acceptance unknown": func(in *PlanInput) { in.Offerings = nil },
		"partial evidence":   func(in *PlanInput) { in.ProvisionedWhy = "the Evidence Server did not answer" },
		"running unknown":    func(in *PlanInput) { in.Running, in.RunningWhy = "", "two Pactos disagree" },
		"unreadable side": func(in *PlanInput) {
			in.From = Revision{Digest: c1, ContractRef: "oci://reg.example/pactos/invoices@" + c1, Err: "down"}
		},
		"destructive": func(in *PlanInput) {
			*in = destructiveIn()
		},
	} {
		in := createIn()
		mutate(&in)
		in.Status.Level = LevelAutonomous
		if p := planOf(in); p.Predicted == PredictProceeds || !p.Floor.Human {
			t.Errorf("%s: got %s %+v", name, p.Predicted, p.Verdicts)
		}
	}
}

func TestProvisionToMustBeRunning(t *testing.T) {
	in := createIn()
	in.Running = "oci://reg.example/pactos/invoices@" + c1
	p := planOf(in)
	v := verdictOf(t, p, GateProvisionTarget)
	if v.Result != Fail || v.Citation["code"] != string(refusal.ProvisionNotRunning) || v.Citation["next"] != "pacto delivery rollback invoices-staging" {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictRejected {
		t.Errorf("got %s", p.Predicted)
	}
	// The running reference read without its scheme is the same revision.
	in.Running = strings.TrimPrefix(in.Spec.Params.To, "oci://")
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Pass {
		t.Errorf("same revision: got %+v", v)
	}
}

func TestProvisionTooLargeIsRefused(t *testing.T) {
	var refs []validation.ResolvedConfigRef
	for i := range MaxProvisionChanges + 1 {
		r := offeringRef(c3, pgSchema, false)
		r.Name = "db" + string(rune('a'+i))
		refs = append(refs, r)
	}
	v := verdictOf(t, planOf(provisionIn(Revision{}, consumer(c2, "", refs...))), GateProvisionTarget)
	if v.Result != Fail || v.Citation["code"] != string(refusal.ProvisionTooLarge) {
		t.Fatalf("got %+v", v)
	}
}

// TestProvisionFollowsConsumerRollback: once the consumer is rolled back,
// the provision of the earlier revision now running is planned like any
// other: a growth back proceeds, a shrink of a stateful resource waits.
func TestProvisionFollowsConsumerRollback(t *testing.T) {
	newer := consumer(c2, "database:\n  storageGi: 20\n", offeringRef(c3, pgSchema, false))
	older := consumer(c1, "database:\n  storageGi: 30\n", offeringRef(c3, pgSchema, false))
	in := provisionIn(newer, older)
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{reportOf("invoices", "team-billing/invoices-database-staging")}
	if p := planOf(in); p.Predicted != PredictProceeds || p.Provision.Changes[0].Action != ProvisionUpdate {
		t.Fatalf("growth back: got %s %+v", p.Predicted, p.Verdicts)
	}
	newer = consumer(c2, "database:\n  storageGi: 30\n", offeringRef(c3, pgSchema, true))
	older = consumer(c1, "database:\n  storageGi: 20\n", offeringRef(c3, pgSchema, true))
	if p := planOf(provisionIn(newer, older)); p.Predicted != PredictHeld || verdictOf(t, p, GateDestructive).Result != Unknown {
		t.Fatalf("shrink back: got %s %+v", p.Predicted, p.Verdicts)
	}
}

func TestProvisionPlanDigestStable(t *testing.T) {
	a := planOf(createIn()).Provision.Changes
	if ProvisionPlanDigest(a) != ProvisionPlanDigest(planOf(createIn()).Provision.Changes) || !strings.HasPrefix(ProvisionPlanDigest(a), "sha256:") {
		t.Fatal("unstable digest")
	}
	b := planOf(provisionIn(Revision{}, consumer(c2, "", offeringRef(dC, pgSchema, false)))).Provision.Changes
	if ProvisionPlanDigest(a) == ProvisionPlanDigest(b) {
		t.Fatal("a new offering digest keeps the plan digest")
	}
}

func TestProvisionTypeDescriptor(t *testing.T) {
	ty, ok := TypeByID(TypeProvision)
	again, _ := TypeByID(TypeProvision)
	if !ok || ty.Facet != FacetProvision || ty.Inverse != "" || ty.Digest() != again.Digest() || len(ty.PreGates) != 5 ||
		ty.PreGates[0] != GateProvisionTarget || ty.PreGates[4] != GateDestructive {
		t.Fatalf("got %+v", ty)
	}
	for class, want := range map[ActorClass]bool{ClassController: true, ClassHuman: true, ClassAgent: true, ClassBreakGlass: false} {
		if MayRaise(TypeProvision, class, false) != want {
			t.Errorf("%s may raise: %v", class, !want)
		}
	}
}

// TestProvisionQuestionPutsDestructiveFirst: the question names a
// destructive change before a delete and a create, and a plan with no
// change says so.
func TestProvisionQuestionPutsDestructiveFirst(t *testing.T) {
	stateful, stateless, created := offeringRef(c3, pgSchema, true), offeringRef(c3, pgSchema, false), offeringRef(c3, pgSchema, false)
	stateful.Name, stateless.Name, created.Name = "a-db", "b-cache", "c-queue"
	from := consumer(c1, "", stateless, stateful)
	in := provisionIn(from, consumer(c2, "", created))
	q := planOf(in).Question
	a, b, c := strings.Index(q, "invoices-a-db-staging"), strings.Index(q, "invoices-b-cache-staging"), strings.Index(q, "invoices-c-queue-staging")
	if a < 0 || b < a || c < b {
		t.Fatalf("got %q", q)
	}
	none := provisionIn(Revision{}, consumer(c2, ""))
	none.Running, none.RunningWhy = "", "no Pacto reports a revision"
	if q := planOf(none).Question; !strings.Contains(q, ": no change.") {
		t.Fatalf("got %q", q)
	}
	none = createIn()
	none.Snapshot = nil
	if v := verdictOf(t, planOf(none), GateImpact); v.Result != Unknown {
		t.Fatalf("no graph: got %+v", v)
	}
}

// TestProvisionPlanDigestBindsPlan: an operation raised for one set of
// changes is refused when its plan now holds others.
func TestProvisionPlanDigestBindsPlan(t *testing.T) {
	in := createIn()
	in.Spec.Params.PlanDigest = ProvisionPlanDigest(planOf(in).Provision.Changes)
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Pass {
		t.Fatalf("same changes: got %+v", v)
	}
	in.Spec.Params.PlanDigest = ProvisionPlanDigest(nil)
	v := verdictOf(t, planOf(in), GateProvisionTarget)
	if v.Result != Fail || v.Citation["code"] != "PlanStale" {
		t.Fatalf("other changes: got %+v", v)
	}
}

// TestProvisionWaitsForTheRunningRevision: an operation raised for a revision
// Pacto could tell is running waits, never refused PlanStale, while admission
// cannot tell it (a Pacto re-evaluating, a pointer the Stage just moved).
func TestProvisionWaitsForTheRunningRevision(t *testing.T) {
	in := createIn()
	in.Spec.Params.PlanDigest = ProvisionPlanDigest(planOf(in).Provision.Changes)
	in.Running, in.RunningWhy = "", "Pacto team-billing/invoices of invoices has not evaluated a revision yet"
	in.To = Revision{ContractRef: in.Spec.Params.To, Err: "not read: only the revision running in staging is"}
	p := planOf(in)
	if v := verdictOf(t, p, GateProvisionTarget); v.Result != Unknown || v.Citation["code"] == "PlanStale" {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictWaits || len(p.Conflicts) != 1 || !strings.Contains(p.Conflicts[0], "has not evaluated a revision yet") {
		t.Fatalf("got %s %q", p.Predicted, p.Conflicts)
	}
}

// wrapIn keeps a stateless postgresql in staging whose adapter reports the
// wrapped workload in state wrap.
func wrapIn(wrap string) PlanInput {
	ref := offeringRef(c3, pgSchema, false)
	in := provisionIn(consumer(c1, "", ref), consumer(c2, "", ref))
	r := reportOf("invoices", "team-billing/invoices-database-staging")
	r.Wrap = wrap
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{r}
	return in
}

func TestWrapSwitchIsAGatedUpdate(t *testing.T) {
	p := planOf(wrapIn(evidence.WrapReadyToManage))
	if p.Provision == nil || len(p.Provision.Changes) != 1 {
		t.Fatalf("got %+v", p.Provision)
	}
	c := p.Provision.Changes[0]
	if c.Action != ProvisionUpdate || c.Wrap != WrapManage || c.Destructive || c.Name != "invoices-database-staging" {
		t.Fatalf("change = %+v", c)
	}
	if len(p.Verdicts) != 5 || p.Predicted != PredictProceeds {
		t.Fatalf("verdicts %+v predicted %s", p.Verdicts, p.Predicted)
	}
	in := wrapIn(evidence.WrapReadyToManage)
	in.Status.Level = LevelAutonomous
	declareEnvironment(&in, "prod")
	in.Snapshot.Provisioning[0].ExternalRef = fleet.ManagedObjectRef("PostgreSQLInstance", "team-billing", "invoices-database-prod")
	if p := planOf(in); !p.Floor.Human || p.Predicted != PredictHeld || len(p.Provision.Changes) != 1 {
		t.Fatalf("production: %+v", p)
	}
	// Still observing, or a newer report that says nothing of the wrap: no switch.
	if p := planOf(wrapIn(evidence.WrapObserve)); len(p.Provision.Changes) != 0 {
		t.Errorf("observe planned %+v", p.Provision.Changes)
	}
	in = wrapIn(evidence.WrapReadyToManage)
	newer := reportOf("invoices", "team-billing/invoices-database-staging")
	newer.ObservedAt = now.Add(time.Minute)
	in.Snapshot.Provisioning = append(in.Snapshot.Provisioning, newer)
	if p := planOf(in); len(p.Provision.Changes) != 0 {
		t.Errorf("managed planned %+v", p.Provision.Changes)
	}
}

// TestWrapHelmValuesUnobservable: an observe-only Helm release reads no
// values, so its switch is offered only as unknown, for a person, while its
// render matches the values captured at draft.
func TestWrapHelmValuesUnobservable(t *testing.T) {
	p := planOf(wrapIn(evidence.WrapValuesUnobservable))
	if p.Provision == nil || len(p.Provision.Changes) != 1 || p.Provision.Changes[0].Wrap != WrapManage {
		t.Fatalf("captured values: not offered: %+v", p.Provision)
	}
	v := verdictOf(t, p, GateProvisionTarget)
	if v.Result != Unknown || v.Citation["code"] != string(refusal.WrapValuesUnobservable) || !strings.Contains(v.Message, "not a verdict") ||
		!strings.Contains(v.Message, "matches the values captured at draft") || v.Citation["next"] == "" {
		t.Fatalf("captured values: %+v", v)
	}
	if !p.Floor.Human || p.Floor.Decision != AcceptUnknown || p.Predicted != PredictHeld || !strings.Contains(p.Question, "captured at draft") {
		t.Fatalf("captured values: not held for a person: %+v %s %q", p.Floor, p.Predicted, p.Question)
	}
}

// TestWrapHelmValuesDifferFromDraft: where an observe-only Helm release's
// render differs from the values captured at draft, the switch is not offered
// and the hold names the way forward; once a re-capture or a value edit makes
// them match, it is offered again.
func TestWrapHelmValuesDifferFromDraft(t *testing.T) {
	in := wrapIn(evidence.WrapValuesUnobservable)
	in.Snapshot.Provisioning[0].Mismatches = []string{"replicaCount"}
	p := planOf(in)
	if len(p.Provision.Changes) != 0 {
		t.Fatalf("differs from the draft: offered %+v", p.Provision.Changes)
	}
	v := verdictOf(t, p, GateProvisionTarget)
	if v.Result != Unknown || v.Citation["code"] != string(refusal.WrapValuesUnobservable) || !strings.Contains(v.Message, "at replicaCount") ||
		!strings.Contains(v.Message, "re-capture the draft from what runs now, or edit the wrap's values to match") ||
		!strings.Contains(v.Citation["next"], "re-capture the draft") || !p.Floor.Human {
		t.Fatalf("differs from the draft: %+v %+v", v, p.Floor)
	}
	// A re-capture or a value edit: the adapter's newer report finds the
	// render matching the draft, and the switch is offered again.
	newer := in.Snapshot.Provisioning[0]
	newer.Mismatches, newer.ObservedAt = nil, now.Add(time.Minute)
	in.Snapshot.Provisioning = append(in.Snapshot.Provisioning, newer)
	if p := planOf(in); len(p.Provision.Changes) != 1 || p.Provision.Changes[0].Wrap != WrapManage || p.Predicted != PredictHeld {
		t.Fatalf("after a re-capture: %+v %s", p.Provision, p.Predicted)
	}
}

// TestWrapSwitchUnknownWithReportsUnread: a client that reads no reports
// cannot tell whether a wrapped workload may move, so its plan says so
// rather than leave the switch out in silence.
func TestWrapSwitchUnknownWithReportsUnread(t *testing.T) {
	r := offeringRef(c3, pgSchema, false)
	r.OfferingFS.(fstest.MapFS)["producers.yaml"] = &fstest.MapFile{Data: []byte("adopts: true\ncreates: [{group: apps, kind: Deployment}]\n")}
	in := provisionIn(consumer(c1, "", r), consumer(c2, "", r))
	in.ProvisionedWhy = "this client reads no provisioning reports"
	v := verdictOf(t, planOf(in), GateProvisionTarget)
	if v.Result != Unknown || !strings.Contains(v.Message, "cannot tell whether the wrapped workload team-billing/invoices-database-staging is ready to manage") {
		t.Fatalf("got %+v", v)
	}
	in.ProvisionedWhy = ""
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Pass {
		t.Fatalf("reports read: %+v", v)
	}
}

// TestParameterNotesThroughBlockCheck: the parameters gate judges an
// environment's values with block.Check, one Fail per refusal with its
// catalog code; values that replace the configuration whole are
// TierNotTunable, and values it cannot check are Unknown.
func TestParameterNotesThroughBlockCheck(t *testing.T) {
	r := offeringRef(c3, strictSchema, true)
	if n := parameterNotes(r, nil, nil, map[string]any{"storageGi": 500}, "staging", nil); len(n) != 1 || n[0].result != Fail || n[0].code != refusal.ParameterOutOfRange ||
		!strings.HasPrefix(n[0].msg, "configuration database: environments[staging].values.storageGi: ") {
		t.Fatalf("out of range: %+v", n)
	}
	if n := parameterNotes(r, nil, nil, "large", "staging", nil); len(n) != 1 || n[0].code != refusal.TierNotTunable {
		t.Fatalf("whole: %+v", n)
	}
	if n := parameterNotes(r, nil, map[string]any{"class": "small"}, nil, "staging", nil); len(n) != 0 {
		t.Fatalf("defaults alone: %+v", n)
	}
	r.Err, r.Schema = errors.New("registry down"), nil
	if n := parameterNotes(r, nil, nil, nil, "staging", nil); len(n) != 1 || n[0].result != Unknown || !strings.Contains(n[0].msg, "registry down") {
		t.Fatalf("unknown: %+v", n)
	}
}

// TestParameterNotesUncheckedRuleIsUnknown: a field closed against an
// installation list the gate did not read asks a person (Unknown), never
// passes and never fails; read, the list refuses with its code.
func TestParameterNotesUncheckedRuleIsUnknown(t *testing.T) {
	r := offeringRef(c3, `{"type":"object","additionalProperties":false,"properties":{"host":{"type":"string","x-pacto-allowed":"domains","x-pacto-tier":"tunable"}}}`, true)
	n := parameterNotes(r, nil, nil, map[string]any{"host": "a.apps.acme.io"}, "staging", nil)
	if len(n) != 1 || n[0].result != Unknown || n[0].code != "" || !strings.Contains(n[0].msg, "About the field environments[staging].values.host: unchecked here") || n[0].next == "" {
		t.Fatalf("%+v", n)
	}
	n = parameterNotes(r, nil, nil, map[string]any{"host": "a.example.com"}, "staging", &validation.AllowedLists{Domains: []string{"apps.acme.io"}})
	if len(n) != 1 || n[0].result != Fail || n[0].code != refusal.HostNotAllowed {
		t.Fatalf("%+v", n)
	}
}

// TestOfferingServiceDropsTheTag: the service a publisher rule's services
// match is the repository's last segment, its scheme, tag and digest
// dropped by the one ref parser (operator-offerings-service-name-includes-tag).
func TestOfferingServiceDropsTheTag(t *testing.T) {
	for _, ref := range []string{"oci://reg.example/offerings/prod-db:9.9.9-dev@sha256:" + strings.Repeat("a", 64), "reg.example/offerings/prod-db", "localhost:5000/prod-db:1"} {
		if got := OfferingService(ref); got.Name != "prod-db" {
			t.Errorf("%s: %+v", ref, got)
		}
	}
}
