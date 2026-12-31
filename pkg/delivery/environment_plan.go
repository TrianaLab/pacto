package delivery

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// EnvironmentNamespace is the Pacto-managed namespace the organization
// provisions the Secrets every produced cluster shares in (the member
// recorder key, the Evidence Server trust, the Sigstore trusted root). No
// composite and no admin kubeconfig lives there.
const EnvironmentNamespace = "pacto-environments"

// EnvironmentNamespacePrefix starts the name of each environment's own
// namespace.
const EnvironmentNamespacePrefix = "pacto-env-"

// EnvironmentNamespaceOf is the Pacto-managed namespace the composite of
// environment env lives in, one per environment: the composition's
// installer account and the vcluster there reach that environment alone,
// never another one's admin kubeconfig (S-18).
func EnvironmentNamespaceOf(env string) string {
	return ResourceName("", "pacto", "env", env)
}

// EnvironmentOperationLabel names the environment a Stage-less provision operation
// changes, on the Operation: one open operation per environment.
const EnvironmentOperationLabel = "delivery.pacto.trianalab.io/environment"

// The sources of an environment declaration.
const (
	DeclaredByContract = "contract"
	DeclaredByLadder   = "ladder"
)

// AcceptedRevision is the newest publisher-accepted revision of one
// service: its contract reference and digest, the contract, who published
// it (the verified signer, and the issuer of its certificate) and as what
// kind of actor, and when it was accepted. Environments are declared only by these, never by a revision
// that merely runs somewhere.
type AcceptedRevision struct {
	Service              ServiceRef
	Revision, Digest     string
	Contract             *contract.Contract
	Publisher, ActorKind string
	Issuer               string
	Accepted             time.Time
}

// MaxRevisionEnvironments is the most environments with an offering one
// accepted revision provisions, the 2.6 schema's environments maxItems: a
// revision of an older version that declares more provisions the first ones
// alone (sec-c p12 F13).
const MaxRevisionEnvironments = 32

// EnvironmentDeclaration is one declaration of an environment built from
// an offering: by a service's newest accepted revision (Source contract)
// or by a rung of the installation ladder (Source ladder, no Service).
type EnvironmentDeclaration struct {
	Name                 string
	Source               string `enum:"contract,ladder"`
	Service              *ServiceRef
	Revision, Digest     string
	Version              string
	Publisher, ActorKind string
	Issuer               string
	Lifetime, Expires    string
	Owner                string
	// ServiceOwner is the declaring service's own owner: the bucket of the
	// owner cap, which the environment entry cannot pick.
	ServiceOwner string
	Offering     contract.EnvironmentOffering
	Accepted     time.Time
}

// Declarations are the declarations of environment name: the rung first,
// then each service's newest accepted revision that declares it with an
// offering, in the order they were accepted (service name breaks a tie).
// The first owns the name.
func Declarations(accepted []AcceptedRevision, rungs map[string]contract.EnvironmentOffering, name string) []EnvironmentDeclaration {
	var out []EnvironmentDeclaration
	if o, ok := rungs[name]; ok {
		out = append(out, EnvironmentDeclaration{Name: name, Source: DeclaredByLadder, Lifetime: contract.EnvironmentPersistent, Offering: o})
	}
	var fromContracts []EnvironmentDeclaration
	for _, a := range accepted {
		if a.Contract == nil {
			continue
		}
		for _, e := range a.Contract.Environments {
			if e.Name == name && e.Offering != nil {
				fromContracts = append(fromContracts, declarationOf(a, e))
			}
		}
	}
	slices.SortStableFunc(fromContracts, func(a, b EnvironmentDeclaration) int {
		return cmp.Or(a.Accepted.Compare(b.Accepted), cmp.Compare(a.Service.Name, b.Service.Name))
	})
	return append(out, fromContracts...)
}

// declarationOf is environment e as revision a declares it; its owner is
// the environment's, else the service's.
func declarationOf(a AcceptedRevision, e contract.Environment) EnvironmentDeclaration {
	owner := a.Contract.Service.Owner.DisplayString()
	if e.Owner != nil && e.Owner.DisplayString() != "" {
		owner = e.Owner.DisplayString()
	}
	svc := a.Service
	return EnvironmentDeclaration{Name: e.Name, Source: DeclaredByContract, Service: &svc, Revision: a.Revision, Digest: a.Digest, Version: a.Contract.Service.Version,
		Publisher: a.Publisher, ActorKind: a.ActorKind, Issuer: a.Issuer, Lifetime: e.Lifetime, Expires: e.Expires, Owner: owner,
		ServiceOwner: a.Contract.Service.Owner.DisplayString(), Offering: *e.Offering, Accepted: a.Accepted}
}

// shares reports whether b declares the same environment as a: the same
// offering reference, values, lifetime, expiry and owner.
func (a EnvironmentDeclaration) shares(b EnvironmentDeclaration) bool {
	return a.Offering.Ref == b.Offering.Ref && reflect.DeepEqual(a.Offering.Values, b.Offering.Values) &&
		a.Lifetime == b.Lifetime && a.Expires == b.Expires && a.Owner == b.Owner
}

// expired reports whether d is temporary and its expiry passed at now.
func (d EnvironmentDeclaration) expired(now time.Time) bool {
	return d.Lifetime == contract.EnvironmentTemporary && contract.Environment{Expires: d.Expires}.ExpiredAt(now)
}

// subject names who declares d: its service and revision, or the rung.
func (d EnvironmentDeclaration) subject() string {
	if d.Service == nil {
		return "the installation ladder"
	}
	return d.Service.Name + " " + short(d.Revision)
}

// EnvironmentCreation is what the environment that exists was created
// from: its lifetime and expiry at creation, and the offering reference,
// digest and values its composite renders now. The reference is what a
// delete reads the offering from once nothing declares the environment:
// without it the adapter cannot tell which kind to delete.
type EnvironmentCreation struct {
	Lifetime, Expires string
	Offering          string
	OfferingDigest    string
	Values            map[string]any
}

// EnvironmentOfferingRevision is the offering an environment declaration
// names, as read: its reference, contract and parameters (Block), what the
// installation's publisher rules made of its signature (nil when nothing
// checked it), the inferred record its bundle carries (nil for none), the
// installation signer policy a person's declaration of it is judged with
// (nil when none was read), whether nobody accepted its inferred offering
// (validation.UnacceptedOffering) and why it could not be read. It is
// judged with the provision gate's one acceptance rule.
type EnvironmentOfferingRevision struct {
	Ref       string
	Contract  *contract.Contract
	Block     block.Block
	Signature *fleet.BundleProvenance
	Record    *contract.InferredRecord
	Declarers *fleet.DeclarationSignerPolicy
	// Marks is raised with the revision when the gate judges it accepted
	// (fleet.OfferingAcceptance), nil for none.
	Marks    *fleet.AcceptedMarks `json:"-"`
	Inferred bool
	Err      string
}

// FloorOptions are the installation's limits on environments created with
// no person: the ProviderConfig names a target may use
// (platform.environments.unattendedTargets; empty means only targets with no
// ProviderConfig), how many such environments one owner may hold
// (platform.environments.maxUnattendedPerOwner, 0 for no cap) and how many each
// owner holds now (nil when Pacto could not count them).
type FloorOptions struct {
	UnattendedTargets     []string
	MaxUnattendedPerOwner int
	OpenUnattended        map[string]int
}

// EnvironmentInput is what planning one environment reads.
type EnvironmentInput struct {
	Name string
	// Declarations are Declarations(...) for Name; For is the declaration
	// the plan is for, nil for the owner's.
	Declarations []EnvironmentDeclaration
	For          *EnvironmentDeclaration
	// Ladder is every rung name of the installation ladder: a contract
	// never takes one.
	Ladder []string
	// Offering is the offering the owner's declaration names, as read.
	Offering EnvironmentOfferingRevision
	// WhatIf are values planned instead of the declaration's: the plan
	// shows the change and carries no intent.
	WhatIf map[string]any
	// Created is what Pacto created, nil for nothing; CreatedWhy says why
	// Pacto cannot tell.
	Created    *EnvironmentCreation
	CreatedWhy string
	// Unread says what the declarations were read from in part: the
	// delete of an environment no revision read declares names each as
	// unknown, since a revision not read may still declare it.
	Unread []string
	// Claims are the names of the volume claims in the environment's
	// namespace, read for the retire of one created temporary; ClaimsWhy
	// says why they could not be read.
	Claims    []string
	ClaimsWhy string
	// Targets are the states of the offering's targets (fleet), nil when
	// none were read.
	Targets    *fleet.OfferingTargets
	Floor      FloorOptions
	Production []string
	Allowed    *validation.AllowedLists
	Now        time.Time
}

// owner is the declaration that owns the name, nil for none.
func (in EnvironmentInput) owner() *EnvironmentDeclaration {
	if len(in.Declarations) == 0 {
		return nil
	}
	return &in.Declarations[0]
}

// shared is every declaration that shares the owner's environment; the
// owner exists.
func (in EnvironmentInput) shared() []EnvironmentDeclaration {
	o := in.owner()
	return slices.DeleteFunc(slices.Clone(in.Declarations), func(d EnvironmentDeclaration) bool { return !o.shares(d) })
}

// conflicting reports whether the plan is for a declaration that does not
// share the owner's environment.
func (in EnvironmentInput) conflicting() bool {
	o := in.owner()
	return in.For != nil && o != nil && !o.shares(*in.For)
}

// values are the values the plan renders: the what-if's, else the
// owner's, which exists.
func (in EnvironmentInput) values() map[string]any {
	if in.WhatIf != nil {
		return in.WhatIf
	}
	return in.owner().Offering.Values
}

// allExpired reports whether every declaration sharing the owner's
// environment, which exists, is temporary and expired.
func (in EnvironmentInput) allExpired() bool {
	return !slices.ContainsFunc(in.shared(), func(d EnvironmentDeclaration) bool { return !d.expired(in.Now) })
}

// PlanEnvironment is the one change environment in.Name asks for: create
// it from the owner's declaration, update it when its offering digest or
// values moved, delete it when no accepted revision or rung declares it or
// every sharing declaration expired. A conflicting newcomer's plan changes
// nothing.
func PlanEnvironment(in EnvironmentInput) ProvisionPlan {
	p := ProvisionPlan{Environment: in.Name}
	owner := in.owner()
	if owner != nil {
		p.Revision = owner.Revision
	}
	switch {
	case in.CreatedWhy != "":
		p.Unknown = append(p.Unknown, "Pacto cannot tell whether environment "+in.Name+" exists: "+in.CreatedWhy)
		return p
	case in.conflicting():
		return p
	}
	wanted := owner != nil && !in.allExpired()
	if wanted && in.Offering.Err != "" {
		p.Unknown = append(p.Unknown, "the offering "+owner.Offering.Ref+" of environment "+in.Name+" could not be read: "+in.Offering.Err)
		return p
	}
	if c, ok := environmentChange(in, owner, wanted); ok {
		p.Changes = []ProvisionChange{c}
		if owner == nil { // the delete of an environment nothing read declares
			for _, u := range in.Unread {
				p.Unknown = append(p.Unknown, "unknown: "+u+", so a revision Pacto did not read may still declare environment "+in.Name)
			}
		}
	}
	return p
}

// environmentChange is the change from what exists to what is wanted, and
// false when nothing changes. Only a person's retire (no accepted revision
// or rung declares it) deletes what the environment composed: of an
// offering that keeps no state, or of an environment created temporary,
// whose retire then deletes its namespace with every volume claim in it.
// An expiry, a stateful offering created persistent or with no lifetime,
// and an offering Pacto could not read orphan what was composed.
func environmentChange(in EnvironmentInput, owner *EnvironmentDeclaration, wanted bool) (ProvisionChange, bool) {
	c := ProvisionChange{Configuration: fleet.EnvironmentUse, Produces: envoffering.ProducesCluster, Namespace: EnvironmentNamespaceOf(in.Name),
		Name: ResourceName("", in.Name, fleet.EnvironmentUse, in.Name), DeletionPolicy: DeletionOrphan}
	if in.Offering.Contract != nil {
		c.Offering = in.Offering.Contract.Service.Offering
		c.Stateful = in.Offering.Contract.State != nil && in.Offering.Contract.State.Type == contract.StateStateful
	}
	switch {
	case !wanted && in.Created == nil:
		return c, false
	case !wanted && owner != nil:
		c.Action, c.OfferingDigest, c.Reason = ProvisionDelete, in.Created.OfferingDigest, "expired temporary environment"
		return c, true
	case !wanted:
		c.Action, c.OfferingDigest = ProvisionDelete, in.Created.OfferingDigest
		c.Destructive, c.Reason = true, "no accepted revision or rung declares it"
		switch {
		case in.Offering.Contract == nil:
		case in.Created.Lifetime == contract.EnvironmentTemporary:
			c.DeletionPolicy, c.DeletesNamespace = DeletionDelete, true
			data := ","
			if c.Stateful {
				data = ", " + statefulParts(in) + " included,"
			}
			c.Reason += "; retiring a temporary environment deletes the objects it composed" + data + " then namespace " + c.Namespace + " and every volume claim in it"
		case !c.Stateful:
			c.DeletionPolicy = DeletionDelete
		default:
			c.Reason += "; the retire leaves retained data: a persistent environment on a stateful offering keeps what it composed " +
				"(deletionPolicy Orphan), which stays, unowned, until a person's delete-data removes it"
		}
		return c, true
	}
	c.OfferingRepository, _, c.OfferingDigest = contract.SplitOCIRef(owner.Offering.Ref)
	c.Class, _ = in.values()[schemax.ClassProperty].(string) // the class the declaration sets, as a configuration sets one
	if in.Created == nil {
		c.Action = ProvisionCreate
		return c, true
	}
	c.Fields = changedPaths(decodedValues(encodedValues(in.Created.Values)), decodedValues(encodedValues(in.values())), "")
	if in.Created.OfferingDigest != c.OfferingDigest {
		c.Fields = append([]string{"offering"}, c.Fields...)
	}
	c.Action = ProvisionUpdate
	return c, len(c.Fields) > 0
}

// statefulParts names the data the offering of in declares it keeps.
func statefulParts(in EnvironmentInput) string {
	c := in.Offering.Contract
	var about []string
	for _, kv := range [][2]string{{"scope", c.State.Persistence.Scope}, {"durability", c.State.Persistence.Durability}, {"data criticality", c.State.DataCriticality}} {
		if kv[1] != "" {
			about = append(about, kv[0]+" "+kv[1])
		}
	}
	what := "the persistent data of offering " + c.Service.Offering
	if len(about) > 0 {
		what += " (" + strings.Join(about, ", ") + ")"
	}
	return what
}

// planEnvironmentOp plans a Stage-less provision of in.Environment: the
// change, the gates, the floor and the question.
func planEnvironmentOp(in PlanInput, p *Plan) {
	env := *in.Environment
	plan := PlanEnvironment(env)
	p.Provision = &plan
	if v, ok := environmentTargetGate(in, env, plan); ok {
		p.Verdicts = append(p.Verdicts, v)
	}
	p.Verdicts = append(p.Verdicts, environmentOfferingGate(env, plan), environmentParametersGate(env, plan),
		environmentImpactGate(env), environmentDestructiveGate(env, plan))
	var reasons []string
	p.Floor, reasons = environmentFloor(env, plan, p.Verdicts)
	if p.Floor.Human {
		p.Question = environmentQuestion(env, plan, reasons)
	}
}

// environmentTargetGate refuses an environment nothing declares and a plan
// whose changes moved since it was approved; false when it has nothing to
// say.
func environmentTargetGate(in PlanInput, env EnvironmentInput, plan ProvisionPlan) (Verdict, bool) {
	var notes []note
	if len(env.Declarations) == 0 && env.Created == nil && env.CreatedWhy == "" {
		e, _ := refusal.Lookup(refusal.EnvironmentNotDeclared)
		notes = append(notes, note{Fail, refusal.EnvironmentNotDeclared, e.Next, "no accepted revision or rung declares environment " + env.Name})
	}
	if want := in.Spec.Params.PlanDigest; want != "" && want != ProvisionPlanDigest(plan.Changes) {
		notes = append(notes, note{Fail, refusal.PlanStale, "plan the environment again and review the new change",
			"the change differs from the one this operation was raised and approved for (" + short(want) + ")"})
	}
	return gateVerdict(GateProvisionTarget, "", notes), len(notes) > 0
}

// rendering reports whether plan renders the offering: a create or update.
func rendering(plan ProvisionPlan) bool {
	return len(plan.Changes) == 1 && plan.Changes[0].Action != ProvisionDelete
}

// environmentOfferingGate admits the offering a create or update renders
// only when its reference pins a digest, it is declared and accepted, it
// produces a cluster and its version is inside the declaration's range.
func environmentOfferingGate(env EnvironmentInput, plan ProvisionPlan) Verdict {
	var notes []note
	for _, u := range plan.Unknown {
		notes = append(notes, note{result: Unknown, msg: u})
	}
	if owner := env.owner(); owner != nil && rendering(plan) {
		notes = append(notes, environmentOfferingNotes(env, *owner)...)
	}
	if n, ok := deleteOfferingNote(env, plan); ok {
		notes = append(notes, n)
	}
	return gateVerdict(GateOffering, "the offering is pinned, accepted, produces a cluster and is in range", notes)
}

// deleteOfferingNote holds a delete that names no offering: the adapter
// finds the kind to delete by it, so Pacto cannot name what to delete and
// never hands it off alone; false for any other plan.
func deleteOfferingNote(env EnvironmentInput, plan ProvisionPlan) (note, bool) {
	if len(plan.Changes) != 1 || plan.Changes[0].Action != ProvisionDelete || plan.Changes[0].Offering != "" {
		return note{}, false
	}
	msg := "the offering that created environment " + env.Name + " is unknown, so Pacto cannot name what to delete; a person decides"
	if env.Offering.Err != "" {
		msg += " (offering " + env.Offering.Ref + " could not be read: " + env.Offering.Err + ")"
	}
	return note{Unknown, refusal.EnvironmentDeleteNeedsPerson, "delete the environment's composite as a person, or restore the offering it was created from", msg}, true
}

// environmentOfferingNotes judges the offering owner names.
func environmentOfferingNotes(env EnvironmentInput, owner EnvironmentDeclaration) []note {
	o := env.Offering
	slug := cmp.Or(o.Block.Name, owner.Offering.Ref)
	if _, _, digest := contract.SplitOCIRef(owner.Offering.Ref); digest == "" {
		return []note{{result: Unknown, code: refusal.OfferingRefNotPinned, next: "pacto lock",
			msg: "environment " + env.Name + " names offering " + owner.Offering.Ref + ", which pins no digest; run pacto lock"}}
	}
	if o.Inferred {
		return []note{{Fail, refusal.OfferingNotAccepted, "pacto block plan offering/" + slug + " --start inferred:<ref>",
			"offering " + slug + " of environment " + env.Name + " is inferred, so nobody accepted its parameters"}}
	}
	var out []note
	scope, version := fleet.DeclarationScope{Repository: contract.OCIRepository(owner.Offering.Ref)}, ""
	if o.Contract != nil {
		scope.Service, version = o.Contract.Service.Name, o.Contract.Service.Version
	}
	_, _, reason, why, fix := fleet.OfferingAcceptance(o.Marks, version, o.Signature, o.Record, o.Declarers, scope)
	switch reason {
	case fleet.ConsumableExcludedNotAccepted:
		out = append(out, note{Fail, refusal.OfferingNotAccepted, "pacto block plan offering/" + slug + " --start inferred:<ref>", "offering " + slug + " is not accepted: " + why})
	case fleet.ConsumableExcludedAcceptanceUnknown:
		out = append(out, note{result: Unknown, next: fix, msg: "Pacto cannot tell whether offering " + slug + " is accepted: " + why})
	}
	if !envoffering.Produces(o.Contract) {
		e, _ := refusal.Lookup(refusal.EnvironmentOfferingNotCluster)
		out = append(out, note{Fail, refusal.EnvironmentOfferingNotCluster, e.Next, "offering " + slug + " does not declare that it produces a cluster"})
	}
	if n, ok := rangeNote(contract.Dependency{Name: "environment " + env.Name, Compatibility: owner.Offering.Compatibility}, slug, o.Block.Version); ok {
		out = append(out, n)
	}
	return out
}

// environmentParametersGate refuses values outside the offering's closed
// parameters through block.Check, and a target whose ProviderConfig is
// missing or holds keys the installation refuses; a target Pacto could not
// judge is unknown. A plan Pacto could not make renders nothing, so its
// values and targets were never judged: unknown, never a pass.
func environmentParametersGate(env EnvironmentInput, plan ProvisionPlan) Verdict {
	var notes []note
	switch {
	case rendering(plan):
		notes = append(notes, environmentValueNotes(env)...)
		notes = append(notes, environmentTargetNotes(env)...)
	case len(plan.Unknown) > 0:
		notes = append(notes, note{result: Unknown, msg: "the values and targets of environment " + env.Name + " were not checked: " + plan.Unknown[0]})
	}
	return gateVerdict(GateParameters, "every value is inside the offering's parameters and every target is available", notes)
}

// environmentValueNotes judges the values against the offering's parameters.
func environmentValueNotes(env EnvironmentInput) []note {
	subject, next := "environment "+env.Name, "change the offering values of environment "+env.Name
	if why := env.Offering.Block.ParamsUnread; why != "" {
		return []note{{result: Unknown, msg: "cannot check the values of " + subject + ": " + why}}
	}
	refused, unchecked := block.Checked(context.Background(), block.Input{Block: env.Offering.Block, Values: env.values(), Facts: block.Facts{Allowed: env.Allowed}})
	var out []note
	for _, f := range refused {
		out = append(out, note{Fail, f.Code, next, subject + ": " + f.Error()})
	}
	for _, n := range unchecked {
		out = append(out, note{result: Unknown, next: n.Next, msg: subject + ": " + n.Path + ": " + n.Message})
	}
	return out
}

// ChosenTargets are the targets the values of a plan that renders the
// offering pick, each of a parameter marked
// envoffering.KeywordProviderConfig and in its list: a value outside the
// list is TargetNotAllowed already.
func ChosenTargets(env EnvironmentInput) []envoffering.Target {
	all, _ := envoffering.TargetParameters(env.Offering.Block.Params)
	var out []envoffering.Target
	for _, t := range all {
		v := leaf(env.values(), t.Parameter)
		if v == nil {
			v = leaf(defaultsOf(env.Offering.Block.Params), t.Parameter)
		}
		if v == t.Name {
			out = append(out, t)
		}
	}
	return out
}

// defaultsOf is the default of every property of a parameter schema, by
// path, as values.
func defaultsOf(doc map[string]any) map[string]any {
	props, _ := doc["properties"].(map[string]any)
	out := map[string]any{}
	for k, p := range props {
		node, _ := p.(map[string]any)
		if d, ok := node["default"]; ok {
			out[k] = d
		} else if sub := defaultsOf(node); len(sub) > 0 {
			out[k] = sub
		}
	}
	return out
}

// environmentTargetNotes judges each chosen target by its state.
func environmentTargetNotes(env EnvironmentInput) []note {
	var out []note
	for _, t := range ChosenTargets(env) {
		subject := "environment " + env.Name + ": target " + t.Name + " (" + t.Parameter + ")"
		i := -1
		if env.Targets != nil {
			i = slices.IndexFunc(env.Targets.Items, func(s fleet.EnvironmentTarget) bool { return s.Parameter == t.Parameter && s.Name == t.Name })
		}
		if i < 0 {
			out = append(out, note{result: Unknown, next: "read the installation's ProviderConfigs (platform.environments.providerConfigResources)",
				msg: subject + ": Pacto read no ProviderConfig for it"})
			continue
		}
		switch s := env.Targets.Items[i]; s.State {
		case fleet.TargetUnavailable:
			code, _ := refusal.Parse(s.Code) // the fleet writes catalog codes only
			out = append(out, note{Fail, code, s.Next, subject + ": " + s.Reason})
		case fleet.TargetUnknown:
			out = append(out, note{result: Unknown, next: s.Next, msg: subject + ": " + s.Reason})
		}
	}
	return out
}

// environmentImpactGate refuses a newcomer's declaration that conflicts
// with the owner's, naming the owner, and a contract that takes the name
// of a rung of the installation ladder.
func environmentImpactGate(env EnvironmentInput) Verdict {
	var notes []note
	owner := env.owner()
	if env.conflicting() {
		notes = append(notes, note{Fail, refusal.NameTaken, "pick another environment name, or declare it exactly as " + owner.subject() + " does",
			"environment " + env.Name + " belongs to " + owner.subject() + " (owner " + cmp.Or(owner.Owner, "not declared") + "), which declares it otherwise"})
	}
	for _, d := range env.Declarations {
		if d.Source == DeclaredByContract && slices.ContainsFunc(env.Ladder, func(r string) bool { return SameEnvironment(r, env.Name) }) {
			notes = append(notes, note{Fail, refusal.NameTaken, "pick another environment name in the contract of " + d.Service.Name,
				d.subject() + " declares environment " + env.Name + ", a rung of the installation ladder"})
		}
	}
	return gateVerdict(GateImpact, "nobody else owns environment "+env.Name, notes)
}

// expiryUnattended reports whether the delete of an expired environment
// runs with no person: created temporary, every sharing declaration
// temporary and expired, its expiry not moved earlier than at creation
// and not production.
func expiryUnattended(env EnvironmentInput) bool {
	c, owner := env.Created, env.owner()
	if c == nil || owner == nil || c.Lifetime != contract.EnvironmentTemporary || !env.allExpired() || ProductionEnvironment(env.Name, env.Production) {
		return false
	}
	now, okNow := contract.Environment{Expires: owner.Expires}.ExpiresAt()
	then, okThen := contract.Environment{Expires: c.Expires}.ExpiresAt()
	return okNow && okThen && !now.Before(then)
}

// environmentDestructiveGate asks a person for every delete other than an
// expiry delete Pacto may run alone: the only destructive environment
// change.
func environmentDestructiveGate(env EnvironmentInput, plan ProvisionPlan) Verdict {
	var notes []note
	for _, c := range plan.Changes {
		if c.Action == ProvisionDelete && (c.Destructive || !expiryUnattended(env)) {
			notes = append(notes, note{Unknown, refusal.EnvironmentDeleteNeedsPerson, "approve the delete as a person",
				changeText(c) + ": " + c.Reason + claimsText(env, c) + ", which is no expiry Pacto runs alone"})
		}
	}
	return gateVerdict(GateDestructive, "no change deletes an environment a person must decide on", notes)
}

// claimsText names the volume claims the namespace c deletes holds now, as
// read, or says they could not be read; "" for a change that deletes no
// namespace. It is shown, never bound: the claims are read again on each
// plan, and the namespace takes every claim in it.
// ponytail: every name; cap them if a temporary environment ever holds
// hundreds.
func claimsText(env EnvironmentInput, c ProvisionChange) string {
	switch {
	case !c.DeletesNamespace:
		return ""
	case env.ClaimsWhy != "":
		return "; Pacto could not read the volume claims there: " + env.ClaimsWhy
	case len(env.Claims) == 0:
		return "; it holds no volume claim now"
	}
	return "; the volume claims there now: " + strings.Join(env.Claims, ", ")
}

// environmentFloor is when an environment change needs a person, with why:
// a target with a ProviderConfig outside the unattended list (decided
// first, whatever the name), a service owner at the cap, a contract's create
// that is not temporary, a gate Pacto cannot
// answer, production, a rung, a destructive change and a lifetime that
// changes from persistent to temporary. No autonomy level is read.
func environmentFloor(env EnvironmentInput, plan ProvisionPlan, verdicts []Verdict) (Floor, []string) {
	owner := env.owner()
	f := Floor{Decision: Approve}
	if owner != nil && owner.Owner != "" {
		f.Owners = []string{owner.Owner}
	}
	reasons := targetReasons(env, plan)
	if owner != nil && rendering(plan) && plan.Changes[0].Action == ProvisionCreate {
		reasons = append(reasons, capReasons(env.Floor, owner.ServiceOwner)...)
		if owner.Source == DeclaredByContract && owner.Lifetime != contract.EnvironmentTemporary {
			reasons = append(reasons, "a contract declares "+env.Name+" with no temporary lifetime, and only a temporary one is created with no person")
		}
	}
	if slices.ContainsFunc(verdicts, func(v Verdict) bool { return v.Result == Unknown && v.Gate != GateDestructive }) {
		f.Decision = AcceptUnknown
	}
	for _, v := range verdicts {
		if v.Result == Unknown {
			reasons = append(reasons, v.Gate+": "+v.Message)
		}
	}
	reasons = append(reasons, standingReasons(env, owner)...)
	f.Human = len(reasons) > 0
	if !f.Human {
		f.Decision = ""
	}
	return f, reasons
}

// targetReasons asks a person for each target the change renders whose
// ProviderConfig is not listed in the unattended targets.
func targetReasons(env EnvironmentInput, plan ProvisionPlan) []string {
	if !rendering(plan) {
		return nil
	}
	var out []string
	for _, t := range ChosenTargets(env) {
		if !slices.Contains(env.Floor.UnattendedTargets, t.Name) {
			out = append(out, "target "+t.Name+" is not listed in platform.environments.unattendedTargets")
		}
	}
	return out
}

// capReasons asks a person when owner already holds the most environments
// with no person, or when Pacto could not count them.
func capReasons(o FloorOptions, owner string) []string {
	switch {
	case o.MaxUnattendedPerOwner <= 0:
		return nil
	case o.OpenUnattended == nil:
		return []string{"Pacto could not count the environments " + cmp.Or(owner, "this owner") + " holds with no person"}
	case o.OpenUnattended[owner] >= o.MaxUnattendedPerOwner:
		return []string{"owner " + cmp.Or(owner, "not declared") + " holds " + strconv.Itoa(o.OpenUnattended[owner]) + " unattended environments, at most " +
			strconv.Itoa(o.MaxUnattendedPerOwner) + " (platform.environments.maxUnattendedPerOwner)"}
	}
	return nil
}

// standingReasons asks a person for production, a rung and a lifetime that
// changes from persistent to temporary.
func standingReasons(env EnvironmentInput, owner *EnvironmentDeclaration) []string {
	var out []string
	if ProductionEnvironment(env.Name, env.Production) {
		out = append(out, env.Name+" is production")
	}
	if owner != nil && owner.Source == DeclaredByLadder || slices.ContainsFunc(env.Ladder, func(r string) bool { return SameEnvironment(r, env.Name) }) {
		out = append(out, env.Name+" is a rung of the installation ladder")
	}
	if c := env.Created; c != nil && owner != nil && c.Lifetime == contract.EnvironmentPersistent && owner.Lifetime == contract.EnvironmentTemporary {
		out = append(out, "its lifetime changes from persistent to temporary")
	}
	return out
}

// environmentQuestion asks a person about the change and why.
func environmentQuestion(env EnvironmentInput, plan ProvisionPlan, reasons []string) string {
	change := "no change"
	if len(plan.Changes) == 1 {
		change = changeText(plan.Changes[0])
	}
	return "Provision Environment " + env.Name + ": " + change + ". " + strings.Join(reasons, "; ") + ". Approve?"
}

// OpenUnattended counts, per service owner, the environments with an
// offering the accepted revisions declare, whatever their lifetime,
// environment except excluded: what the owner cap of the floor reads. The
// bucket is the declaring service's owner, never the owner an environment
// entry names, so a contract cannot spread its environments over owners it
// picks (p12-independent F13).
// ponytail: every declared environment counts, whatever its target; count
// only those on unattended targets, and open operations rather than
// declarations, when an owner declares more than it runs.
func OpenUnattended(accepted []AcceptedRevision, except string) map[string]int {
	out := map[string]int{}
	seen := map[string]bool{}
	for _, a := range accepted {
		if a.Contract == nil {
			continue
		}
		for _, e := range a.Contract.Environments {
			if e.Offering == nil || e.Name == except || seen[e.Name] {
				continue
			}
			seen[e.Name] = true
			out[declarationOf(a, e).ServiceOwner]++
		}
	}
	return out
}
