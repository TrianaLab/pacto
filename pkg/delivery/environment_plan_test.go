package delivery

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

const vclusterRef = "oci://reg.example/offerings/environment-vcluster:1.0.0@sha256:4b2a"

// vclusterParams is the closed parameter schema of the environment offering:
// a target list (in-cluster needs no ProviderConfig in practice, but is
// marked so the floor reads both) and a size.
func vclusterParams() schemax.Doc {
	return schemax.Doc{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"target": map[string]any{"type": "string", "enum": []any{"in-cluster", "prod-eu"}, "default": "in-cluster", "x-pacto-tier": "tunable",
			envoffering.KeywordProviderConfig: map[string]any{"apiVersion": "aws.upbound.io/v1beta1", "kind": "ProviderConfig"}},
		"size": map[string]any{"type": "integer", "minimum": 1, "maximum": 10, "x-pacto-tier": "tunable"},
	}}
}

// vclusterOffering is the accepted environment offering every test plans
// from.
func vclusterOffering() EnvironmentOfferingRevision {
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "environment-vcluster", Version: "1.0.0", Offering: "environment-vcluster"},
		Capabilities: []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}}
	return EnvironmentOfferingRevision{Ref: vclusterRef, Contract: c, Signature: acceptedSignature(), Declarers: ciDeclarers(),
		Block: block.Block{Kind: block.KindOffering, Name: "environment-vcluster", Version: "1.0.0", Params: vclusterParams()}}
}

// accepted is the newest accepted revision of service, declaring env.
func accepted(service string, at time.Time, envs ...contract.Environment) AcceptedRevision {
	return AcceptedRevision{Service: ServiceRef{Name: service}, Revision: "oci://reg.example/" + service + "@sha256:" + service, Digest: "sha256:" + service,
		Contract:  &contract.Contract{Service: contract.Service{Name: service, Version: "0.9.0", Owner: contract.Owner{Team: "team-" + service}}, Environments: envs},
		Publisher: "ci@acme", Accepted: at}
}

// preview is a temporary environment built from the vcluster offering.
func preview(name, expires string, values map[string]any) contract.Environment {
	return contract.Environment{Name: name, Lifetime: contract.EnvironmentTemporary, Expires: expires,
		Offering: &contract.EnvironmentOffering{Ref: vclusterRef, Compatibility: "^1.0.0", Values: values}}
}

const later = "2026-10-21T10:00:00Z"   // after now
const earlier = "2026-10-19T10:00:00Z" // before now

// envIn plans environment name from the accepted revisions, as the
// promoter raises it.
func envIn(name string, revs ...AcceptedRevision) PlanInput {
	return PlanInput{Spec: OperationSpec{Type: TypeProvision, Environment: name, Facet: FacetProvision}, Class: ClassController,
		Environment: &EnvironmentInput{Name: name, Declarations: Declarations(revs, nil, name), Offering: vclusterOffering(),
			Floor: FloorOptions{MaxUnattendedPerOwner: 3, OpenUnattended: map[string]int{}}, Production: []string{"production"}, Now: now,
			Targets: &fleet.OfferingTargets{Items: []fleet.EnvironmentTarget{{Parameter: "target", Name: "prod-eu", State: fleet.TargetAvailable},
				{Parameter: "target", Name: "in-cluster", State: fleet.TargetAvailable}}}}}
}

// unattendedIn plans pr-482 on in-cluster, listed as unattended.
func unattendedIn(revs ...AcceptedRevision) PlanInput {
	in := envIn("pr-482", revs...)
	in.Environment.Floor.UnattendedTargets = []string{"in-cluster"}
	return in
}

func envChange(t *testing.T, p Plan) ProvisionChange {
	t.Helper()
	if p.Provision == nil {
		t.Fatal("no provision plan")
	}
	return onlyChange(t, *p.Provision)
}

// TestPlanEnvironmentCreate: a declared preview with nothing created plans
// one create of the produced cluster in the Pacto-managed namespace of that
// environment alone, and proceeds with no person.
func TestPlanEnvironmentCreate(t *testing.T) {
	p := planOf(unattendedIn(accepted("payments", now, preview("pr-482", later, nil))))
	c := envChange(t, p)
	if c.Action != ProvisionCreate || c.Produces != "cluster" || c.Namespace != "pacto-env-pr-482" || c.OfferingDigest != "sha256:4b2a" ||
		c.Name != ResourceName("", "pr-482", "environment", "pr-482") || c.Offering != "environment-vcluster" || c.DeletionPolicy != DeletionOrphan {
		t.Fatalf("change %+v", c)
	}
	if p.Floor.Human || p.Predicted != PredictProceeds || p.Provision.Revision != "oci://reg.example/payments@sha256:payments" {
		t.Fatalf("plan %+v", p)
	}
}

// TestEnvironmentNamespaceOf: each environment's composite lives in a
// namespace of its own, never the shared one the organization provisions
// its Secrets in, so the installer and the vcluster of one environment
// reach no other environment's admin kubeconfig (S-18). A long name stays
// a DNS label.
func TestEnvironmentNamespaceOf(t *testing.T) {
	a, b := EnvironmentNamespaceOf("pr-482"), EnvironmentNamespaceOf("pr-483")
	if a != "pacto-env-pr-482" || a == b || a == EnvironmentNamespace {
		t.Fatalf("namespaces %q %q", a, b)
	}
	if long := EnvironmentNamespaceOf(strings.Repeat("e", 63)); len(long) > 63 || !strings.HasPrefix(long, "pacto-env-") {
		t.Fatalf("long %q", long)
	}
}

// TestPlanEnvironmentValuesChangeIsUpdate: new values on an environment
// that exists update it, naming the fields; the same values plan nothing.
func TestPlanEnvironmentValuesChangeIsUpdate(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", later, map[string]any{"size": 3})))
	in.Environment.Created = &EnvironmentCreation{Lifetime: "temporary", Expires: later, OfferingDigest: "sha256:4b2a", Values: map[string]any{"size": 2}}
	if c := envChange(t, planOf(in)); c.Action != ProvisionUpdate || !slices.Equal(c.Fields, []string{"size"}) {
		t.Fatalf("change %+v", c)
	}
	in.Environment.Created.Values = map[string]any{"size": 3}
	if p := PlanEnvironment(*in.Environment); len(p.Changes) != 0 {
		t.Fatalf("no change: %+v", p)
	}
	in.Environment.Created.OfferingDigest = "sha256:old"
	if c := envChange(t, planOf(in)); !slices.Equal(c.Fields, []string{"offering"}) {
		t.Fatalf("offering moved: %+v", c)
	}
}

// TestNewcomerCannotBlockOwnersEnvironment: a later declaration of pr-482
// that differs fails impact on its own plan, naming the owner; the owner's
// plan is unaffected.
func TestNewcomerCannotBlockOwnersEnvironment(t *testing.T) {
	revs := []AcceptedRevision{accepted("payments", now, preview("pr-482", later, nil)), accepted("orders", now.Add(time.Hour), preview("pr-482", later, map[string]any{"size": 9}))}
	in := unattendedIn(revs...)
	if p := planOf(in); verdictOf(t, p, GateImpact).Result != Pass || p.Predicted != PredictProceeds {
		t.Fatalf("owner %+v", p.Verdicts)
	}
	newcomer := in.Environment.Declarations[1]
	in.Environment.For = &newcomer
	p := planOf(in)
	v := verdictOf(t, p, GateImpact)
	if v.Result != Fail || !strings.Contains(v.Message, "belongs to payments") || len(p.Provision.Changes) != 0 || p.Predicted != PredictRejected {
		t.Fatalf("newcomer %+v %+v", v, p.Provision)
	}
}

// TestContractCannotTakeRungName: a contract declaring a rung's name fails
// impact.
func TestContractCannotTakeRungName(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", later, nil)))
	in.Environment.Ladder = []string{"staging", "pr-482"}
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Fail || !strings.Contains(v.Message, "a rung of the installation ladder") {
		t.Fatalf("%+v", v)
	}
}

// TestPlanEnvironmentSharedDeclarationOneChange: two services declaring
// pr-482 alike share one environment: one change, no conflict.
func TestPlanEnvironmentSharedDeclarationOneChange(t *testing.T) {
	p := planOf(unattendedIn(accepted("payments", now, preview("pr-482", later, nil)), accepted("orders", now, preview("pr-482", later, nil))))
	if envChange(t, p).Action != ProvisionCreate || verdictOf(t, p, GateImpact).Result != Pass {
		t.Fatalf("%+v", p)
	}
}

// created is the vcluster environment as Pacto created it, temporary.
func created(expires string) *EnvironmentCreation {
	return &EnvironmentCreation{Lifetime: contract.EnvironmentTemporary, Expires: expires, OfferingDigest: "sha256:4b2a"}
}

// TestSharedEnvironmentExpiresOnlyWhenAllExpired: a shared environment
// retires with no person only once every sharing declaration expired.
func TestSharedEnvironmentExpiresOnlyWhenAllExpired(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)), accepted("orders", now, preview("pr-482", earlier, nil)))
	in.Environment.Created = created(earlier)
	p := planOf(in)
	if c := envChange(t, p); c.Action != ProvisionDelete || c.Destructive || c.Reason != "expired temporary environment" || c.DeletionPolicy != DeletionOrphan || p.Floor.Human {
		t.Fatalf("all expired: %+v %+v", c, p.Floor)
	}
	notYet := unattendedIn(accepted("payments", now, preview("pr-482", later, nil)), accepted("orders", now, preview("pr-482", later, nil)))
	notYet.Environment.Created = created(later)
	if p := PlanEnvironment(*notYet.Environment); len(p.Changes) != 0 {
		t.Fatalf("none expired: %+v", p)
	}
}

// TestLifetimeFlipDeleteNeedsPerson: an environment created persistent
// that a declaration turns temporary waits for a person, and its expiry
// delete does too.
func TestLifetimeFlipDeleteNeedsPerson(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", later, map[string]any{"size": 2})))
	in.Environment.Created = &EnvironmentCreation{Lifetime: contract.EnvironmentPersistent, OfferingDigest: "sha256:4b2a"}
	p := planOf(in)
	if !p.Floor.Human || !strings.Contains(p.Question, "lifetime changes from persistent to temporary") {
		t.Fatalf("flip: %+v %q", p.Floor, p.Question)
	}
	in = unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	in.Environment.Created = &EnvironmentCreation{Lifetime: contract.EnvironmentPersistent, OfferingDigest: "sha256:4b2a"}
	if v := verdictOf(t, planOf(in), GateDestructive); v.Result != Unknown || v.Citation["code"] != string(refusal.EnvironmentDeleteNeedsPerson) {
		t.Fatalf("delete: %+v", v)
	}
}

// TestPlanEnvironmentFromAcceptedNotRunning: the declarations are the
// accepted revisions given, whatever runs: a declaring revision that runs
// nowhere still plans the create, and a service whose accepted revision
// does not declare it raises nothing.
func TestPlanEnvironmentFromAcceptedNotRunning(t *testing.T) {
	if envChange(t, planOf(unattendedIn(accepted("payments", now, preview("pr-482", later, nil))))).Action != ProvisionCreate {
		t.Fatal("create")
	}
	in := unattendedIn(accepted("payments", now)) // the newer revision is not accepted, so the accepted one stands and declares nothing
	p := planOf(in)
	if v := verdictOf(t, p, GateProvisionTarget); v.Result != Fail || v.Citation["code"] != string(refusal.EnvironmentNotDeclared) {
		t.Fatalf("%+v", v)
	}
	if d := Declarations([]AcceptedRevision{{Service: ServiceRef{Name: "nil"}}}, map[string]contract.EnvironmentOffering{"staging": {Ref: vclusterRef}}, "staging"); len(d) != 1 || d[0].Source != DeclaredByLadder {
		t.Fatalf("rung: %+v", d)
	}
}

// TestTargetNotAllowedOnMarkedParameter: a target outside the list is
// TargetNotAllowed at pacto.parameters.
func TestTargetNotAllowedOnMarkedParameter(t *testing.T) {
	v := verdictOf(t, planOf(unattendedIn(accepted("payments", now, preview("pr-482", later, map[string]any{"target": "prod-us"})))), GateParameters)
	if v.Result != Fail || v.Citation["code"] != string(refusal.TargetNotAllowed) {
		t.Fatalf("%+v", v)
	}
}

// TestProviderConfigMissingRefusesAtParameters: a target whose
// ProviderConfig is missing or holds refused keys Fails with its code; an
// unknown one, or one nobody read, is Unknown.
func TestProviderConfigMissingRefusesAtParameters(t *testing.T) {
	for state, want := range map[string]Result{fleet.TargetUnavailable: Fail, fleet.TargetUnknown: Unknown, fleet.TargetRisk: Pass, "unread": Unknown} {
		in := envIn("pr-9", accepted("payments", now, preview("pr-9", later, map[string]any{"target": "prod-eu"})))
		in.Environment.Targets.Items[0] = fleet.EnvironmentTarget{Parameter: "target", Name: "prod-eu", State: state, Code: string(refusal.ProviderConfigMissing),
			Reason: "ProviderConfig prod-eu does not exist", Next: "ask a platform admin"}
		if state == "unread" {
			in.Environment.Targets = nil
		}
		v := verdictOf(t, planOf(in), GateParameters)
		if v.Result != want || want == Fail && v.Citation["code"] != string(refusal.ProviderConfigMissing) {
			t.Errorf("%s: %+v", state, v)
		}
	}
	in := envIn("pr-9", accepted("payments", now, preview("pr-9", later, map[string]any{"target": "prod-eu"})))
	in.Environment.Targets.Items[0] = fleet.EnvironmentTarget{Parameter: "target", Name: "prod-eu", State: fleet.TargetUnavailable, Code: string(refusal.StaticCredentialsRefused)}
	if v := verdictOf(t, planOf(in), GateParameters); v.Result != Fail || v.Citation["code"] != string(refusal.StaticCredentialsRefused) {
		t.Errorf("static: %+v", v)
	}
}

// TestUnrenderedPlanNeverPassesParameters: a plan that could not tell
// whether the environment exists renders nothing, so a target whose
// ProviderConfig is missing was never judged: the parameters gate is
// Unknown with the reason, never a silent pass, and a person decides.
func TestUnrenderedPlanNeverPassesParameters(t *testing.T) {
	in := envIn("pr-9", accepted("payments", now, preview("pr-9", later, map[string]any{"target": "prod-eu"})))
	in.Environment.Targets.Items[0] = fleet.EnvironmentTarget{Parameter: "target", Name: "prod-eu", State: fleet.TargetUnavailable, Code: string(refusal.ProviderConfigMissing)}
	in.Environment.CreatedWhy = "the fleet was read in part (oci down)"
	p := planOf(in)
	v := verdictOf(t, p, GateParameters)
	if v.Result != Unknown || !strings.Contains(v.Message, "were not checked") || !strings.Contains(v.Message, "oci down") || !p.Floor.Human {
		t.Fatalf("%+v %+v", v, p.Floor)
	}
}

// TestEnvironmentUnknownNeverProceeds: whatever Pacto cannot tell (the
// offering unread, its acceptance, a target's state, whether the
// environment exists, the owner count) holds the change for a person.
func TestEnvironmentUnknownNeverProceeds(t *testing.T) {
	for name, mutate := range map[string]func(*EnvironmentInput){
		"offering unread":     func(e *EnvironmentInput) { e.Offering.Err = "registry down" },
		"acceptance unknown":  func(e *EnvironmentInput) { e.Offering.Signature = nil },
		"created unknown":     func(e *EnvironmentInput) { e.CreatedWhy = "no report read" },
		"params unread":       func(e *EnvironmentInput) { e.Offering.Block.ParamsUnread = "a ref" },
		"owner count unknown": func(e *EnvironmentInput) { e.Floor.OpenUnattended = nil },
		"unpinned": func(e *EnvironmentInput) {
			e.Declarations[0].Offering.Ref = "oci://reg.example/offerings/environment-vcluster:1.0.0"
		},
		"allowed unread": func(e *EnvironmentInput) {
			e.Offering.Block.Params["properties"].(map[string]any)["host"] = map[string]any{"type": "string", "maxLength": 9, schemax.AllowedKeyword: schemax.AllowedDomains}
			e.Declarations[0].Offering.Values = map[string]any{"host": "a.b"}
		},
	} {
		in := unattendedIn(accepted("payments", now, preview("pr-482", later, nil)))
		mutate(in.Environment)
		if p := planOf(in); p.Predicted == PredictProceeds || !p.Floor.Human && p.Predicted != PredictRejected {
			t.Errorf("%s: %+v %+v", name, p.Predicted, p.Verdicts)
		}
	}
}

// TestEnvironmentFloorProductionAlwaysPerson: production waits for a
// person even on an unattended target.
func TestEnvironmentFloorProductionAlwaysPerson(t *testing.T) {
	in := envIn("production", accepted("payments", now, contract.Environment{Name: "production", Lifetime: contract.EnvironmentPersistent,
		Offering: &contract.EnvironmentOffering{Ref: vclusterRef, Compatibility: "^1.0.0"}}))
	in.Environment.Floor.UnattendedTargets = []string{"in-cluster"}
	if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "production is production") {
		t.Fatalf("%+v %q", p.Floor, p.Question)
	}
}

// TestEnvironmentFloorProductionTargetAlwaysPerson: a temporary pr-9 on
// target prod-eu, not listed as unattended, waits for a person whatever
// its name.
func TestEnvironmentFloorProductionTargetAlwaysPerson(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", later, map[string]any{"target": "prod-eu"})))
	if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "target prod-eu is not listed in platform.environments.unattendedTargets") {
		t.Fatalf("%+v %q", p.Floor, p.Question)
	}
	in.Environment.Floor.UnattendedTargets = nil // empty: every target with a ProviderConfig needs a person
	in.Environment.Declarations[0].Offering.Values = nil
	if p := planOf(in); !p.Floor.Human {
		t.Fatalf("empty list: %+v", p.Floor)
	}
}

// TestOverOwnerCapNeedsPerson: an owner at the cap waits for a person.
func TestOverOwnerCapNeedsPerson(t *testing.T) {
	revs := []AcceptedRevision{accepted("payments", now, preview("pr-482", later, nil), preview("pr-1", later, nil), preview("pr-2", later, nil), preview("pr-3", later, nil))}
	in := unattendedIn(revs...)
	in.Environment.Floor.OpenUnattended = OpenUnattended(revs, "pr-482")
	if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "holds 3 unattended environments") {
		t.Fatalf("%+v %q", p.Floor, p.Question)
	}
	in.Environment.Floor.MaxUnattendedPerOwner = 0
	if p := planOf(in); p.Floor.Human {
		t.Fatalf("no cap: %+v", p.Floor)
	}
}

// TestOwnerCapCountsEveryLifetimeByServiceOwner: an accepted contract
// that declares persistent or undeclared lifetimes, each under an owner its
// entry picks, still fills its own service owner's cap, and a contract's
// create that is not temporary waits for a person (p12-independent F13).
func TestOwnerCapCountsEveryLifetimeByServiceOwner(t *testing.T) {
	var envs []contract.Environment
	for i, lifetime := range []string{"", contract.EnvironmentPersistent, ""} {
		e := preview("qa-"+strconv.Itoa(i), "", nil)
		e.Lifetime, e.Owner = lifetime, &contract.Owner{Team: "picked-" + strconv.Itoa(i)}
		envs = append(envs, e)
	}
	revs := []AcceptedRevision{accepted("payments", now, append(envs, preview("pr-482", later, nil))...)}
	open := OpenUnattended(revs, "pr-482")
	if open["team-payments"] != 3 || len(open) != 1 {
		t.Fatalf("counted %v", open)
	}
	in := unattendedIn(revs...)
	in.Environment.Floor.OpenUnattended = open
	if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "owner team-payments holds 3 unattended environments") {
		t.Fatalf("%+v %q", p.Floor, p.Question)
	}
	persistent := preview("pr-482", "", nil)
	persistent.Lifetime = contract.EnvironmentPersistent
	in = unattendedIn(accepted("payments", now, persistent))
	if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "no temporary lifetime") {
		t.Fatalf("a persistent create: %+v %q", p.Floor, p.Question)
	}
}

// TestEnvironmentFloorRungAlwaysPerson: a rung waits for a person.
func TestEnvironmentFloorRungAlwaysPerson(t *testing.T) {
	in := unattendedIn()
	in.Environment.Name = "staging"
	in.Environment.Declarations = Declarations(nil, map[string]contract.EnvironmentOffering{"staging": {Ref: vclusterRef, Compatibility: "^1.0.0"}}, "staging")
	if p := planOf(in); !p.Floor.Human || !strings.Contains(p.Question, "a rung of the installation ladder") {
		t.Fatalf("%+v %q", p.Floor, p.Question)
	}
}

// TestEnvironmentDeleteNeedsPersonUnlessExpired: an environment no accepted
// revision declares any longer is deleted only by a person, and so is an
// expired one whose expiry was moved earlier or that is production.
func TestEnvironmentDeleteNeedsPersonUnlessExpired(t *testing.T) {
	in := unattendedIn()
	in.Environment.Created = created(later)
	p := planOf(in)
	if c := envChange(t, p); c.Action != ProvisionDelete || !c.Destructive || !p.Floor.Human ||
		verdictOf(t, p, GateDestructive).Citation["code"] != string(refusal.EnvironmentDeleteNeedsPerson) {
		t.Fatalf("dropped: %+v %+v", c, p.Floor)
	}
	moved := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	moved.Environment.Created = created(later)
	if !planOf(moved).Floor.Human {
		t.Fatal("expiry moved earlier")
	}
	prod := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	prod.Environment.Created, prod.Environment.Production = created(earlier), []string{"pr-482"}
	if !planOf(prod).Floor.Human {
		t.Fatal("production")
	}
	unparsed := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	unparsed.Environment.Created = created("soon")
	if !planOf(unparsed).Floor.Human {
		t.Fatal("unparsed expiry at creation")
	}
}

// TestUndeclaredDeleteNamesWhatWasUnread: the delete of an environment no
// revision Pacto read declares, planned from declarations read in part, says
// what was not read as unknown, so a person decides knowing an unread
// revision may still declare it, never a silent stall. An expiry delete,
// whose owner was read, carries no such note.
func TestUndeclaredDeleteNamesWhatWasUnread(t *testing.T) {
	in := unattendedIn()
	in.Environment.Created = created(later)
	in.Environment.Unread = []string{"1 organization index entries could not be read or were refused: 1a2b3c-0.9.0"}
	p := planOf(in)
	v := verdictOf(t, p, GateOffering)
	if c := p.Provision.Changes; len(c) != 1 || c[0].Action != ProvisionDelete || p.Floor.Decision != AcceptUnknown || v.Result != Unknown ||
		!strings.Contains(v.Message, "unknown: 1 organization index entries could not be read or were refused: 1a2b3c-0.9.0, so a revision Pacto did not read may still declare environment pr-482") {
		t.Fatalf("%+v %+v %+v", c, p.Floor, v)
	}
	expired := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	expired.Environment.Created, expired.Environment.Unread = created(earlier), in.Environment.Unread
	if u := planOf(expired).Provision.Unknown; len(u) != 0 {
		t.Fatalf("an expiry delete names the unread: %q", u)
	}
}

// TestEnvironmentDeleteOfUnknownOfferingHolds: a delete whose offering Pacto
// cannot read names no kind to delete, so it is never handed off alone,
// even as an expiry delete Pacto would run with no person: the offering
// gate is Unknown, naming what is missing, and a person decides.
func TestEnvironmentDeleteOfUnknownOfferingHolds(t *testing.T) {
	for name, offering := range map[string]EnvironmentOfferingRevision{
		"no creation record names it": {},
		"it could not be read":        {Ref: vclusterRef, Err: "registry down"},
	} {
		in := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
		in.Environment.Created, in.Environment.Offering = created(earlier), offering
		p := planOf(in)
		v := verdictOf(t, p, GateOffering)
		if c := envChange(t, p); c.Action != ProvisionDelete || c.Offering != "" || !p.Floor.Human || p.Floor.Decision != AcceptUnknown ||
			v.Result != Unknown || v.Citation["code"] != string(refusal.EnvironmentDeleteNeedsPerson) ||
			!strings.Contains(v.Message, "the offering that created environment pr-482 is unknown, so Pacto cannot name what to delete; a person decides") {
			t.Errorf("%s: %+v %+v %+v", name, c, p.Floor, v)
		}
		if offering.Err != "" && !strings.Contains(v.Message, "registry down") {
			t.Errorf("%s: the read error is not named: %q", name, v.Message)
		}
	}
}

// TestExpiryDeleteOrphansStateful: an expiry delete of a stateful offering
// orphans what it composed and is not destructive.
func TestExpiryDeleteOrphansStateful(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	in.Environment.Created = created(earlier)
	in.Environment.Offering.Contract.State = &contract.State{Type: contract.StateStateful}
	c := envChange(t, planOf(in))
	if c.Action != ProvisionDelete || !c.Stateful || c.Destructive || c.DeletionPolicy != DeletionOrphan {
		t.Fatalf("%+v", c)
	}
}

// TestPersistentStatefulRetireSaysItKeepsData: a person's retire of a
// persistent environment on a stateful offering keeps what it composed and
// says so plainly.
func TestPersistentStatefulRetireSaysItKeepsData(t *testing.T) {
	stateful := unattendedIn()
	stateful.Environment.Created = created(later)
	stateful.Environment.Created.Lifetime = contract.EnvironmentPersistent
	stateful.Environment.Offering.Contract.State = &contract.State{Type: contract.StateStateful}
	if c := envChange(t, planOf(stateful)); c.Action != ProvisionDelete || !c.Stateful || c.DeletionPolicy != DeletionOrphan ||
		!strings.Contains(c.Reason, "the retire leaves retained data") {
		t.Fatalf("persistent stateful retire: %+v", c)
	}
}

// TestEnvironmentDeleteRemovesWhatItComposed: a person's retire of an
// environment whose offering keeps no state deletes what it composed; an
// expiry never does, so nothing composed goes unattended; and a retire
// whose offering Pacto could not read keeps it, and a person decides.
func TestEnvironmentDeleteRemovesWhatItComposed(t *testing.T) {
	retire := unattendedIn()
	retire.Environment.Created = created(later)
	retire.Environment.Created.Lifetime = contract.EnvironmentPersistent
	if c := envChange(t, planOf(retire)); c.Action != ProvisionDelete || c.Stateful || !c.Destructive || c.DeletionPolicy != DeletionDelete || c.DeletesNamespace || c.Reason != "no accepted revision or rung declares it" {
		t.Fatalf("stateless retire: %+v", c)
	}
	in := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	in.Environment.Created = created(earlier)
	c := envChange(t, planOf(in))
	if c.Action != ProvisionDelete || c.Stateful || c.Destructive || c.DeletionPolicy != DeletionOrphan {
		t.Fatalf("stateless expiry: %+v", c)
	}
	in.Environment.Offering = EnvironmentOfferingRevision{Ref: in.Environment.Offering.Ref, Err: "registry down"}
	retire.Environment.Offering = in.Environment.Offering
	p := planOf(retire)
	if c := envChange(t, p); c.Action != ProvisionDelete || c.DeletionPolicy != DeletionOrphan {
		t.Fatalf("unread offering: %+v", c)
	}
	if v := verdictOf(t, p, GateOffering); v.Result != Unknown || v.Citation["code"] != string(refusal.EnvironmentDeleteNeedsPerson) {
		t.Fatalf("unread offering verdict %+v", v)
	}
}

// retireStateful is the plan of a person's retire of pr-482, created with
// lifetime and a stateful offering, with claims read in its namespace or
// why they could not be.
func retireStateful(lifetime string, claims []string, why string) Plan {
	in := unattendedIn()
	in.Environment.Created = &EnvironmentCreation{Lifetime: lifetime, Expires: later, OfferingDigest: "sha256:4b2a"}
	in.Environment.Offering.Contract.State = &contract.State{Type: contract.StateStateful,
		Persistence: contract.Persistence{Scope: "local", Durability: "persistent"}, DataCriticality: "medium"}
	in.Environment.Claims, in.Environment.ClaimsWhy = claims, why
	return planOf(in)
}

// TestRetireTemporaryDeletesItsNamespace: a person's retire of an
// environment created temporary deletes what it composed, even when its
// offering keeps state, and then its namespace with every volume claim in
// it; before the person approves, the plan names the namespace and the
// claims there.
func TestRetireTemporaryDeletesItsNamespace(t *testing.T) {
	p := retireStateful(contract.EnvironmentTemporary, []string{"data-vc-0", "logs-vc-0"}, "")
	c := envChange(t, p)
	want := "retiring a temporary environment deletes the objects it composed, the persistent data of offering environment-vcluster " +
		"(scope local, durability persistent, data criticality medium) included, then namespace pacto-env-pr-482 and every volume claim in it"
	if c.Action != ProvisionDelete || !c.Stateful || !c.Destructive || c.DeletionPolicy != DeletionDelete || !c.DeletesNamespace || !strings.Contains(c.Reason, want) {
		t.Fatalf("temporary: %+v", c)
	}
	if v := verdictOf(t, p, GateDestructive); v.Result != Unknown || !strings.Contains(v.Message, want+"; the volume claims there now: data-vc-0, logs-vc-0") || !p.Floor.Human {
		t.Fatalf("temporary verdict %+v floor %+v", v, p.Floor)
	}
	stateless := unattendedIn()
	stateless.Environment.Created = created(later)
	if c := envChange(t, planOf(stateless)); c.DeletionPolicy != DeletionDelete || !c.DeletesNamespace ||
		!strings.Contains(c.Reason, "retiring a temporary environment deletes the objects it composed, then namespace pacto-env-pr-482 and every volume claim in it") {
		t.Fatalf("stateless temporary: %+v", c)
	}
}

// TestRetireTemporaryPlanClaimsText: the plan says the namespace holds no
// claim, or why the claims could not be read, and the claims read never
// move the plan digest a person approves.
func TestRetireTemporaryPlanClaimsText(t *testing.T) {
	if v := verdictOf(t, retireStateful(contract.EnvironmentTemporary, nil, ""), GateDestructive); !strings.Contains(v.Message, "; it holds no volume claim now") {
		t.Fatalf("no claims: %+v", v)
	}
	if v := verdictOf(t, retireStateful(contract.EnvironmentTemporary, nil, "forbidden"), GateDestructive); !strings.Contains(v.Message, "; Pacto could not read the volume claims there: forbidden") {
		t.Fatalf("unread claims: %+v", v)
	}
	with := envChange(t, retireStateful(contract.EnvironmentTemporary, []string{"data-vc-0"}, ""))
	if c := envChange(t, retireStateful(contract.EnvironmentTemporary, nil, "")); ProvisionPlanDigest([]ProvisionChange{c}) != ProvisionPlanDigest([]ProvisionChange{with}) {
		t.Fatal("the claims read moved the plan digest")
	}
}

// TestRetireKeepsNamespaceUnlessTemporary: a retire of an environment
// created persistent, or with no lifetime declared, keeps its namespace and
// a stateful one keeps its data; an expiry keeps both.
func TestRetireKeepsNamespaceUnlessTemporary(t *testing.T) {
	for _, lifetime := range []string{contract.EnvironmentPersistent, ""} {
		p := retireStateful(lifetime, []string{"data-vc-0"}, "")
		if c := envChange(t, p); c.DeletionPolicy != DeletionOrphan || !c.Destructive || c.DeletesNamespace || strings.Contains(c.Reason, "namespace") {
			t.Fatalf("lifetime %q: %+v", lifetime, c)
		}
		if v := verdictOf(t, p, GateDestructive); strings.Contains(v.Message, "volume claim") {
			t.Fatalf("lifetime %q verdict: %+v", lifetime, v)
		}
	}
	expired := unattendedIn(accepted("payments", now, preview("pr-482", earlier, nil)))
	expired.Environment.Created = created(earlier)
	expired.Environment.Offering.Contract.State = &contract.State{Type: contract.StateStateful}
	if c := envChange(t, planOf(expired)); c.DeletionPolicy != DeletionOrphan || c.Destructive || c.DeletesNamespace {
		t.Fatalf("expiry: %+v", c)
	}
}

// TestEnvironmentFloorIgnoresAutonomy: no level reaches the floor: a
// Stage-less operation has no level, and a production environment waits
// for a person whatever the Stage fields hold.
func TestEnvironmentFloorIgnoresAutonomy(t *testing.T) {
	in := envIn("production", accepted("payments", now, contract.Environment{Name: "production", Lifetime: contract.EnvironmentPersistent,
		Offering: &contract.EnvironmentOffering{Ref: vclusterRef, Compatibility: "^1.0.0"}}))
	in.Status.Level, in.Stage.Approval.Always = LevelAutoNonBreaking, false
	in.Environment.Floor.UnattendedTargets = []string{"in-cluster"}
	if !planOf(in).Floor.Human {
		t.Fatal("production")
	}
	in.Status.Level = LevelObserve
	if p := planOf(unattendedIn(accepted("payments", now, preview("pr-482", later, nil)))); p.Floor.Human || p.Predicted != PredictProceeds {
		t.Fatalf("an observe level holds nothing: %+v", p)
	}
}

// TestEnvironmentOfferingGate: an inferred, refused or non-cluster
// offering, or one outside the range, is refused; a delete renders no
// offering, so it is not judged.
func TestEnvironmentOfferingGate(t *testing.T) {
	for name, mutate := range map[string]func(*EnvironmentInput){
		"inferred": func(e *EnvironmentInput) { e.Offering.Inferred = true },
		"not accepted": func(e *EnvironmentInput) {
			e.Offering.Signature = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: "invalid"}}
		},
		"not cluster": func(e *EnvironmentInput) { e.Offering.Contract.Capabilities = nil },
		"range":       func(e *EnvironmentInput) { e.Declarations[0].Offering.Compatibility = "^2.0.0" },
	} {
		in := unattendedIn(accepted("payments", now, preview("pr-482", later, nil)))
		mutate(in.Environment)
		if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestEnvironmentPlanDigestStale: a plan whose change moved since it was
// approved is refused PlanStale; the environment binds the intent digest.
func TestEnvironmentPlanDigestStale(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", later, nil)))
	in.Spec.Params.PlanDigest = "sha256:other"
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Fail || v.Citation["code"] != string(refusal.PlanStale) {
		t.Fatalf("%+v", v)
	}
	other := in.Spec
	other.Environment = "pr-9"
	if IntentDigest(in.Spec, StageSpec{}) == IntentDigest(other, StageSpec{}) {
		t.Fatal("the environment is not in the intent digest")
	}
}

// TestNoChangeAndNothingDeclared: nothing declared and nothing created
// plans nothing.
func TestNoChangeAndNothingDeclared(t *testing.T) {
	if p := PlanEnvironment(*unattendedIn().Environment); len(p.Changes) != 0 || p.Revision != "" {
		t.Fatalf("%+v", p)
	}
	if q := environmentQuestion(EnvironmentInput{Name: "x"}, ProvisionPlan{}, []string{"why"}); q != "Provision Environment x: no change. why. Approve?" {
		t.Fatal(q)
	}
}

// TestDeclarationOwnerAndOrder: the environment's owner beats the
// service's, and declarations are ordered by acceptance.
func TestDeclarationOwnerAndOrder(t *testing.T) {
	e := preview("pr-482", later, nil)
	e.Owner = &contract.Owner{Team: "team-env"}
	d := Declarations([]AcceptedRevision{accepted("orders", now.Add(time.Hour), preview("pr-482", later, nil)), accepted("payments", now, e)}, nil, "pr-482")
	if len(d) != 2 || d[0].Service.Name != "payments" || d[0].Owner != "team-env" || d[1].Owner != "team-orders" {
		t.Fatalf("%+v", d)
	}
	if got := OpenUnattended([]AcceptedRevision{{}, accepted("payments", now, e, preview("pr-1", later, nil))}, "pr-482"); got["team-payments"] != 1 || len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	defaults := defaultsOf(map[string]any{"properties": map[string]any{"a": map[string]any{"properties": map[string]any{"b": map[string]any{"default": 1}}}}})
	if leaf(defaults, "a.b") != 1 {
		t.Fatalf("%+v", defaults)
	}
}

// TestRungOwnerConflictAndWhatIf: a contract declaring a rung's name
// otherwise is a newcomer refused against the installation ladder, and a
// what-if plans its values instead of the declaration's.
func TestRungOwnerConflictAndWhatIf(t *testing.T) {
	revs := []AcceptedRevision{accepted("payments", now, preview("staging", later, nil))}
	in := unattendedIn(revs...)
	in.Environment.Name = "staging"
	in.Environment.Declarations = Declarations(revs, map[string]contract.EnvironmentOffering{"staging": {Ref: vclusterRef, Compatibility: "^1.0.0"}}, "staging")
	in.Environment.For = &in.Environment.Declarations[1]
	if v := verdictOf(t, planOf(in), GateImpact); v.Result != Fail || !strings.Contains(v.Message, "belongs to the installation ladder") {
		t.Fatalf("%+v", v)
	}
	what := unattendedIn(accepted("payments", now, preview("pr-482", later, nil)))
	what.Environment.WhatIf = map[string]any{"size": 99}
	if v := verdictOf(t, planOf(what), GateParameters); v.Result != Fail || v.Citation["code"] != string(refusal.ParameterOutOfRange) {
		t.Fatalf("%+v", v)
	}
}

// TestEnvironmentFloorFromPolicy: the published policy carries the
// unattended targets and the owner cap.
func TestEnvironmentFloorFromPolicy(t *testing.T) {
	f := ClassPolicy{EnvironmentUnattendedTargets: []string{"in-cluster"}, EnvironmentMaxUnattendedPerOwner: 3}.EnvironmentFloor(map[string]int{"a": 1})
	if !slices.Equal(f.UnattendedTargets, []string{"in-cluster"}) || f.MaxUnattendedPerOwner != 3 || f.OpenUnattended["a"] != 1 {
		t.Fatalf("%+v", f)
	}
}

// TestPlanEnvironmentCarriesClass: the class the declaration sets selects
// the composition, as it does for a service's configuration.
func TestPlanEnvironmentCarriesClass(t *testing.T) {
	in := unattendedIn(accepted("payments", now, preview("pr-482", later, map[string]any{"class": "small"})))
	if p := PlanEnvironment(*in.Environment); len(p.Changes) != 1 || p.Changes[0].Class != "small" {
		t.Fatalf("plan %+v", p)
	}
}

// TestEnvironmentOfferingJudgedByTheOneRule: an environment offering is
// judged with the provision gate's acceptance rule, record and installation
// signer policy included: a covered person's declaration is accepted
// though no publisher rule covers them, as on the consumable list, and an
// uncovered one is refused.
func TestEnvironmentOfferingJudgedByTheOneRule(t *testing.T) {
	declared := declaredFS(contract.DeclarationDeclared, carol)
	rec, _ := contract.ReadInferredRecord(declared)
	for name, tc := range map[string]struct {
		repos []string
		want  Result
	}{
		"covered":     {[]string{contract.OCIRepository(vclusterRef)}, Pass},
		"not covered": {[]string{"reg.example/elsewhere/*"}, Fail},
	} {
		in := unattendedIn(accepted("payments", now, preview("pr-482", later, nil)))
		in.Environment.Offering.Signature, in.Environment.Offering.Record = personSigned(carolSubject, contract.SignerClassHuman), rec
		in.Environment.Offering.Declarers = &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`, Repositories: tc.repos}}, InteractiveIssuers: []string{dexIssuer}}
		if v := verdictOf(t, planOf(in), GateOffering); v.Result != tc.want {
			t.Errorf("%s: %+v", name, v)
		}
	}
}
