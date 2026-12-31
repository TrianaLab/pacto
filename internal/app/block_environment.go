package app

import (
	"cmp"
	"context"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// environmentPlanner plans the environment-offering kind: an environment a
// service's newest accepted revision (or a ladder rung) declares on an
// offering that produces a cluster, planned as one Stage-less provision
// operation through delivery.PlanFor and proposed as one.
type environmentPlanner struct{ s *Service }

// EnvironmentPlan is what planning an environment read and decided, as
// pacto block plan prints it.
type EnvironmentPlan struct {
	Name     string                           `json:"name"`
	Owner    *delivery.EnvironmentDeclaration `json:"owner,omitempty"`
	Offering *contract.Contract               `json:"-"`
	Targets  *fleet.OfferingTargets           `json:"targets,omitempty"`
	WhatIf   bool                             `json:"whatIf,omitempty"`
	Plan     delivery.Plan                    `json:"plan"`
	Spec     delivery.OperationSpec           `json:"spec"`
	Reasons  []string                         `json:"reasons,omitempty"`
	// Target is the targets the values pick, each with the state of its
	// ProviderConfig, or the one that needs none.
	Target   string            `json:"target,omitempty"`
	Refusals []refusal.Refusal `json:"-"`
}

// Plan plans environment c.Name: what-if values (c.Edit.Values) that
// differ from the declaration show the change with no intent digest.
func (pl environmentPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Start.Name() == "import" {
		return importPlanner{pl.s, block.KindEnvironmentOffering}.Plan(ctx, c)
	}
	ep, err := pl.s.planEnvironment(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	seen(ctx).Environment = ep
	p := block.Plan{Name: c.Name, IntentDigest: ep.Plan.IntentDigest, Refusals: ep.Refusals}
	for _, v := range ep.Plan.Verdicts {
		first, _, _ := strings.Cut(v.Citation["code"], ",")
		code, coded := refusal.Parse(first)
		p.Gates = append(p.Gates, block.GateResult{Gate: v.Gate, Verdict: string(v.Result), Code: code})
		if v.Result == delivery.Unknown && coded {
			p.NeedsPerson = append(p.NeedsPerson, code)
		}
	}
	for _, why := range ep.Reasons {
		p.Notes = append(p.Notes, block.Note{Path: "environments[" + c.Name + "]", Message: why, Next: "a person approves it"})
	}
	if len(p.Refusals) > 0 {
		return p, &p.Refusals[0]
	}
	return p, nil
}

// planEnvironment reads what environment c.Name is planned from and plans
// it: the declarations of the newest accepted revisions in the caller's
// fleet, the offering the owner names, its targets and the installation's
// floor options.
func (s *Service) planEnvironment(ctx context.Context, c block.Change) (*EnvironmentPlan, error) {
	bc := BlockCallerOf(ctx)
	if s.scopeNamespaced(ctx, bc.Declare.Detected) {
		return nil, refusal.New(refusal.EnvironmentNeedsPlatform, "environments["+c.Name+"]", "the installation "+bc.Declare.Detected+
			" runs at scope namespace, with no promoter to propose the environment and no adapter to create it: environment offerings need profile platform at scope cluster")
	}
	snap, err := s.environmentFleet(ctx, cmp.Or(c.Registry, bc.Declare.Registry), bc.Declare.Detected)
	if err != nil {
		return nil, err
	}
	accepted := acceptedRevisions(snap)
	in := delivery.EnvironmentInput{Name: c.Name, Declarations: delivery.Declarations(accepted, nil, c.Name), Now: time.Now()}
	if gap := fleet.EnvironmentGap(snap); gap != "" {
		in.CreatedWhy = "the fleet was read in part (" + gap + ")"
	}
	if len(in.Declarations) == 0 && in.CreatedWhy == "" && !reported(snap, c.Name) {
		return nil, refusal.New(refusal.EnvironmentNotDeclared, "environments["+c.Name+"]", "no newest accepted revision of a service in "+
			"your view declares environment "+c.Name+" on an offering: a service declares it first, with a service plan's edit add_environments, then plan the environment again").
			WithCLI(strings.ReplaceAll(refusal.EnvironmentDeclareCLI, "<environment>", c.Name)).
			WithMCP(strings.ReplaceAll(refusal.EnvironmentDeclareMCP, "<environment>", c.Name)).
			AtRegistry(cmp.Or(c.Registry, bc.Declare.Registry)) // the catalog's step, filled with the caller's own arguments (unified audit R5-35)
	}
	if reported(snap, c.Name) && in.CreatedWhy == "" {
		// ponytail: the promoter keeps what it created an environment from; a client reads only that a report names it.
		in.CreatedWhy = "a provisioning report names its resource, and this client cannot read what it was created from"
	}
	ep := &EnvironmentPlan{Name: c.Name}
	if owner := firstOf(in.Declarations); owner != nil {
		ep.Owner = owner
		in.Offering = s.environmentOffering(ctx, snap, owner.Offering.Ref)
		ep.Offering = in.Offering.Contract
		in.Targets = fleet.NewQuery(snap).EnvironmentTargets(cmp.Or(in.Offering.Block.Name, path.Base(in.Offering.Block.Ref.Repo)))
		ep.Targets = in.Targets
	}
	if c.Edit != nil && c.Edit.Values != nil && (ep.Owner == nil || !sameValues(c.Edit.Values, ep.Owner.Offering.Values)) {
		in.WhatIf, ep.WhatIf = c.Edit.Values, true
	}
	policy, ladder := s.environmentPolicy(ctx, bc.Delivery)
	in.Floor, in.Production, in.Ladder = policy.EnvironmentFloor(delivery.OpenUnattended(accepted, c.Name)), policy.ProductionEnvironments, ladder
	ep.Spec = environmentSpec(c, in)
	ep.Plan = delivery.PlanFor(ctx, delivery.PlanInput{Spec: ep.Spec, Class: delivery.ClassHuman, Environment: &in, Now: in.Now})
	ep.Spec.Params.PlanDigest = delivery.ProvisionPlanDigest(ep.Plan.Provision.Changes)
	ep.Spec.IntentDigest = delivery.IntentDigest(ep.Spec, delivery.StageSpec{})
	ep.Plan.IntentDigest = ep.Spec.IntentDigest
	if ep.WhatIf {
		ep.Plan.IntentDigest = "" // a what-if publishes nothing: declare the values first
	}
	ep.Reasons, ep.Target = floorReasons(ep.Plan), targetLine(in)
	ep.Refusals = environmentRefusals(c.Name, ep)
	return ep, nil
}

// scopeNamespaced says the installation detected names advertises scope
// namespace (formerly profile hardened, still read for an older operator),
// where no environment is provisioned. An installation it cannot read is
// no refusal: the plan reads the rest and the promoter decides.
func (s *Service) scopeNamespaced(ctx context.Context, detected string) bool {
	read := s.InstallationConfig(detected) // nil when detected is empty
	if read == nil {
		return false
	}
	d, _ := read(ctx)
	return d != nil && (slices.Contains(d.Profile, fleet.ScopeNamespace) || slices.Contains(d.Profile, "hardened"))
}

// environmentFleet is the caller's fleet view: the declare request's
// fleet, else the fleet the registry publishes with the operator's
// detection at detected (k8s:<namespace>/<name> or a file), whose
// ProviderConfigs judge the targets; empty reads none, so a target with a
// ProviderConfig reads unknown.
func (s *Service) environmentFleet(ctx context.Context, registry, detected string) (*fleet.FleetSnapshot, error) {
	bc := BlockCallerOf(ctx)
	if snap := bc.Declare.Fleet; snap != nil {
		return snap, nil
	}
	if registry == "" {
		return nil, refusal.New(refusal.NoRegistry, "registry", "planning an environment reads the accepted revisions of a registry: "+refusal.NameRegistry)
	}
	return s.Fleet(ctx, environmentFleetOptions(bc.Delivery, registry, detected))
}

// environmentFleetOptions read the services of registry's organization
// index (a declaring service is no offering, so the listing drops it) and
// its offerings. With a hub client d each revision's signature is judged
// under the installation's trust, as the promoter accepts it; with none no
// revision is accepted.
func environmentFleetOptions(d *Delivery, registry, detected string) FleetOptions {
	registry = strings.TrimSuffix(contract.TrimOCIScheme(registry), "/")
	opts := FleetOptions{ReadIndex: oci.InstallationRepository(registry, oci.IndexRepository), Discover: []string{registry}, Detected: detected}
	if d != nil {
		opts.Provenance = NewProvenanceChecker()
		opts.Provenance.Trust, opts.Provenance.TrustedRoot = d.InstallationTrust, d.TrustedRoot
	}
	return opts
}

// environmentSpec is the operation an environment plan proposes.
func environmentSpec(c block.Change, in delivery.EnvironmentInput) delivery.OperationSpec {
	spec := delivery.OperationSpec{Type: delivery.TypeProvision, Environment: c.Name, Facet: delivery.FacetProvision}
	if o := firstOf(in.Declarations); o != nil {
		spec.Params.To = o.Revision
	}
	if c.OnBehalfOf != "" {
		spec.OnBehalfOf = &delivery.Principal{User: c.OnBehalfOf}
	}
	return spec
}

// targetLine names the targets a plan's values pick with the state of
// each ProviderConfig, or the target value that needs none.
func targetLine(in delivery.EnvironmentInput) string {
	if firstOf(in.Declarations) == nil {
		return ""
	}
	var parts []string
	for _, t := range delivery.ChosenTargets(in) {
		state := fleet.TargetUnknown
		if in.Targets != nil {
			if i := slices.IndexFunc(in.Targets.Items, func(s fleet.EnvironmentTarget) bool { return s.Parameter == t.Parameter && s.Name == t.Name }); i >= 0 {
				state = in.Targets.Items[i].State
			}
		}
		parts = append(parts, t.Name+" (ProviderConfig "+t.Name+", "+t.APIVersion+": "+state+")")
	}
	if len(parts) > 0 {
		return strings.Join(parts, ", ")
	}
	values := in.WhatIf
	if values == nil {
		values = firstOf(in.Declarations).Offering.Values
	}
	target, _ := values["target"].(string)
	if target == "" {
		target, _ = schemaDefault(in.Offering.Block.Params, "target").(string)
	}
	return cmp.Or(target, "none") + " (no ProviderConfig needed)"
}

// schemaDefault is the default of the top-level property name of a
// parameter schema, nil for none.
func schemaDefault(doc map[string]any, name string) any {
	props, _ := doc["properties"].(map[string]any)
	node, _ := props[name].(map[string]any)
	return node["default"]
}

// floorReasons are why the plan needs a person, read back from its
// question.
func floorReasons(p delivery.Plan) []string {
	if !p.Floor.Human {
		return nil
	}
	q := strings.TrimSuffix(p.Question, ". Approve?")
	_, why, _ := strings.Cut(q, ". ")
	return strings.Split(why, "; ")
}

// environmentRefusals are the plan's failed gates, one refusal per code.
func environmentRefusals(name string, ep *EnvironmentPlan) []refusal.Refusal {
	var out []refusal.Refusal
	for _, v := range ep.Plan.Verdicts {
		if v.Result != delivery.Fail {
			continue
		}
		for _, code := range strings.Split(cmp.Or(v.Citation["code"], string(refusal.GateFailed)), ",") {
			out = append(out, *refusal.Recorded(code, refusal.FamilyProvision, "environments["+name+"]", v.Message).WithCLI(v.Citation["next"]))
		}
	}
	return out
}

// environmentPolicy is the hub's delivery policy and ladder, read with
// the caller's cluster client; with none, the defaults and no ladder.
func (s *Service) environmentPolicy(ctx context.Context, d *Delivery) (delivery.ClassPolicy, []string) {
	if d == nil {
		return delivery.DefaultClassPolicy(), nil
	}
	caller, err := d.WhoAmI(ctx)
	if err != nil {
		return delivery.DefaultClassPolicy(), nil
	}
	view, _ := d.ladderView(ctx, cmp.Or(d.PolicyNamespace, delivery.PolicyNamespace)) //nolint:errcheck // an unread ladder is no ladder
	p := caller.Policy
	p.ProductionEnvironments = slices.Concat(p.ProductionEnvironments, view.Production()) // as the promoter's environmentInput
	return p, view.Rungs()
}

// environmentOffering reads the offering ref names: its bundle through
// the service's registry and its signature check from the fleet, made at
// ref's repository.
func (s *Service) environmentOffering(ctx context.Context, snap *fleet.FleetSnapshot, ref string) delivery.EnvironmentOfferingRevision {
	out := delivery.EnvironmentOfferingRevision{Ref: ref}
	r := block.ParseRef(ref)
	b, err := blockRegistry{s}.pull(ctx, r)
	if err != nil {
		out.Err = refusal.Cause(ctx, err)
		return out
	}
	out.Record, _ = contract.ReadInferredRecord(b.FS) // an unreadable record reads Inferred
	out.Contract, out.Block, out.Inferred = b.Contract, blockOf(r, b), validation.UnacceptedOffering(b.FS)
	out.Declarers = snap.DeclarationSignersFor(contract.OCIRepository(ref))
	// The signature check is the one made at ref's own repository: the same
	// digest read elsewhere was judged as another repository's service.
	for _, rev := range snap.Revisions {
		if r.Digest != "" && rev.Digest == r.Digest && contract.CanonicalRepositoryOf(rev.ResolvedRef) == contract.CanonicalRepositoryOf(ref) {
			out.Signature = rev.Provenance
		}
	}
	return out
}

// acceptedRevisions is the newest publisher-accepted revision of each
// service in snap: a newer revision nobody accepted leaves the accepted
// one standing.
// ponytail: the snapshot carries no acceptance time, so every revision is
// accepted at the zero time and the service name orders owners; read the
// publisher record's time when two services race for one name.
func acceptedRevisions(snap *fleet.FleetSnapshot) []delivery.AcceptedRevision {
	accepted := func(r *fleet.ContractRevision) bool {
		how, _, _, _, _ := snap.RevisionAcceptance(r)
		return r.Contract != nil && how != ""
	}
	var out []delivery.AcceptedRevision
	for _, svc := range snap.Services {
		rev := fleet.NewestRevision(snap, svc, accepted)
		if rev == nil {
			continue
		}
		_, publisher, _, _, _ := snap.RevisionAcceptance(rev)
		out = append(out, delivery.AcceptedRevision{Service: delivery.ServiceRef{Name: rev.Service, Domain: rev.Domain}, Revision: cmp.Or(rev.ResolvedRef, rev.RequestedRef),
			Digest: rev.Digest, Contract: rev.Contract, Publisher: publisher})
	}
	slices.SortFunc(out, func(a, b delivery.AcceptedRevision) int { return strings.Compare(a.Service.Name, b.Service.Name) })
	return out
}

// reported reports whether a verified provisioning report names the
// resource of environment name.
func reported(snap *fleet.FleetSnapshot, name string) bool {
	object := delivery.EnvironmentNamespaceOf(name) + "/" + delivery.ResourceName("", name, "environment", name)
	return slices.ContainsFunc(snap.Provisioning, func(r fleet.ProvisioningRecord) bool {
		_, obj, _ := strings.Cut(r.ExternalRef, " ")
		return r.Verified && obj == object
	})
}

// firstOf is the first declaration, nil for none.
func firstOf(ds []delivery.EnvironmentDeclaration) *delivery.EnvironmentDeclaration {
	if len(ds) == 0 {
		return nil
	}
	return &ds[0]
}

// sameValues reports whether two value sets are the same JSON values.
func sameValues(a, b map[string]any) bool {
	return reflect.DeepEqual(validation.EffectiveValues(a, nil), validation.EffectiveValues(b, nil))
}

// Publish proposes the Stage-less provision operation p planned, bound to
// its intent digest, with the caller's identity: the floor and the
// delivery inbox decide it as any other operation.
func (pl environmentPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if p.Change.Start.Name() == "import" {
		return importPlanner{pl.s, block.KindEnvironmentOffering}.Publish(ctx, p, a)
	}
	d := BlockCallerOf(ctx).Delivery
	if d == nil {
		return block.Ref{}, refusal.New(refusal.DeliveryNotInstalled, "cluster", "publishing an environment proposes an operation on the hub: run with a kubeconfig whose cluster runs delivery")
	}
	ep, err := pl.s.planEnvironment(ctx, p.Change)
	switch {
	case err != nil:
		return block.Ref{}, err
	case len(ep.Refusals) > 0:
		return block.Ref{}, &ep.Refusals[0] // refused now, whatever the plan said
	case ep.Plan.IntentDigest == "":
		return block.Ref{}, refusal.New(refusal.IntentRequired, "values", "a what-if publishes nothing: declare the values on the environment first, then plan it again")
	case ep.Plan.IntentDigest != p.IntentDigest:
		return block.Ref{}, refusal.New(refusal.PlanStale, "plan", "the environment, its declarations or its offering moved since the plan: plan it again")
	}
	op, err := d.ProposeEnvironment(ctx, ep.Spec)
	if err != nil {
		return block.Ref{}, err
	}
	return block.Ref{Repo: "operations/" + op.Metadata.Namespace + "/" + op.Metadata.Name}, nil
}

// PreviewOffering is the environment offering named name (vcluster when
// empty) as a preview's environment names it (fleet.Query.PreviewOffering),
// read from the caller's view of the fleet, else from registry's.
func (s *Service) PreviewOffering(ctx context.Context, registry, name string) (contract.EnvironmentOffering, error) {
	snap, err := s.environmentFleet(ctx, registry, BlockCallerOf(ctx).Declare.Detected)
	if err != nil {
		return contract.EnvironmentOffering{}, err
	}
	return fleet.NewQuery(snap).PreviewOffering(name)
}
