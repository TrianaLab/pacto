package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/vuln"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// IntentDigest is the hash of what was asked. Plans, approvals and records bind
// to it. The Stage spec is folded in as the policy snapshot, so a plan made
// against one policy cannot be admitted under another. The cited cause is
// bound, so a proposal cannot cite a cause the reviewed plan did not show; the
// correlation id is not, so changing a ticket id never stales a reviewed plan.
// The source switch of an adopt or release is bound too, so an approval
// covers exactly the switch the person saw. A cause-less and source-less
// spec hashes as it did before either was bound, but a client
// and a promoter of different releases disagree on a digest that cites either, and
// the promoter finishes such an operation Rejected PlanStale.
func IntentDigest(spec OperationSpec, stage StageSpec) string {
	b, _ := json.Marshal(struct {
		Type                string        `json:"type"`
		Stage               string        `json:"stage"`
		Environment         string        `json:"environment,omitempty"`
		Facet               string        `json:"facet"`
		Params              Params        `json:"params"`
		Reason              string        `json:"reason"`
		OnBehalfOf          *Principal    `json:"onBehalfOf"`
		Cause               *Cause        `json:"cause,omitempty"`
		Source              *SourceSwitch `json:"source,omitempty"`
		StagePolicySnapshot StageSpec     `json:"stagePolicySnapshot"`
	}{spec.Type, spec.Stage, spec.Environment, spec.Facet, spec.Params, spec.Reason, spec.OnBehalfOf, spec.Cause, spec.Source, stage})
	return sha256Hex(b)
}

// MaxCorrelationID is the longest correlation id, in bytes.
const MaxCorrelationID = 128

// CheckCorrelationID refuses a correlation id longer than MaxCorrelationID or
// holding anything other than printable ASCII. The id is printed raw by
// explain and history and signed into records, so control characters,
// bidirectional overrides and escape sequences are refused.
func CheckCorrelationID(id string) error {
	if len(id) > MaxCorrelationID {
		return fmt.Errorf("the correlation id is %s; at most %d printable ASCII characters are allowed", words.Count(len(id), "byte", "bytes"), MaxCorrelationID)
	}
	for i := range len(id) {
		if id[i] < 0x20 || id[i] > 0x7e {
			return fmt.Errorf("the correlation id holds byte 0x%02x at %d; only printable ASCII characters (space to ~) are allowed", id[i], i)
		}
	}
	return nil
}

func sha256Hex(b []byte) string {
	return digest.Of(b)
}

// Revision is one side of a pointer move: the artifact digest and, when it could
// be read, the contract it carries.
type Revision struct {
	// Digest is the artifact manifest digest ("" for an empty Stage).
	Digest string
	// Repository is the repository the digest was read from (no scheme, no
	// tag): the one the Stage's applier fetches versions from.
	Repository string
	// ContractRef is the digest-pinned contract reference the artifact names.
	ContractRef string
	// Bundle is the contract; nil when it could not be read.
	Bundle *contract.Bundle
	// ConfigRefs is what the contract's configuration refs resolved to, for
	// the environment gate to check values against.
	ConfigRefs validation.ConfigRefs `json:"-"`
	// Err says why Bundle is nil.
	Err string
	// NoContract is true when the artifact was read and names no
	// digest-pinned contract: it was not published by pacto publish.
	NoContract bool
	// SourceRevision is the source revision pacto publish stamped on the
	// artifact (SourceRevisionAnnotation). An annotation, not signed.
	SourceRevision string
	// resolver read ConfigRefs (pullContract): a sandbox over the contract
	// reads the interface and adapters its offering binds through it.
	resolver validation.BundleResolver
}

// PlanInput is everything plan() reads. Gathering it is the caller's job, so the
// promoter and a client given the same cluster and registry state plan the same.
type PlanInput struct {
	Spec   OperationSpec
	Stage  StageSpec
	Status StageStatus
	// Namespace is the Stage's namespace, where the resources it provisions
	// live.
	Namespace string
	// Name is the Stage's name and Cluster the cluster a reader that merges
	// several read it from: pacto.waves places the Stage among its targets.
	Name, Cluster string
	From          Revision
	To            Revision
	// Snapshot is the operational graph the impact pre-gate projects onto.
	Snapshot *fleet.FleetSnapshot
	// StatusValues are the configuration values the listed Pactos' status
	// records, by revision digest and configuration name (see
	// [StatusValues]): another service's revision in Snapshot carries none.
	StatusValues map[string]map[string]map[string]any
	// Provisioned is every provisioning report a provision plan read,
	// including those Snapshot drops because they name a revision it does
	// not hold: a resource a service's earlier revision provisioned, and no
	// later provision changed, still holds its host.
	Provisioned []fleet.RawProvisioning
	// Rotated is the revision the Stage runs, whose claim a rotate-secret
	// names (rotateRefusal); zero for any other type.
	Rotated Revision
	// Class is the actor class of whoever raises the operation.
	Class ActorClass
	// RequireOwnerTeam is the promoter's ClassPolicy.RequireOwnerTeam: the
	// question then says nobody may answer when no team is declared.
	RequireOwnerTeam bool
	// Upstream is the upstream Stage's status when the Stage takes its
	// candidates from one; nil when it could not be read.
	Upstream *StageStatus
	// UpstreamErr says why the records of an upstream Stage in another
	// cluster gave no Upstream.
	UpstreamErr string
	// Stages are every Stage the caller could list, in every namespace, and
	// StagesErr why they could not be listed. They place the consumers of a
	// blocked change: which Stage delivers each in this environment and what
	// its upstream Stage verified.
	Stages    []StageObject
	StagesErr error
	// PeerStages are the Stages of the same service and environment that
	// other member clusters record, read from their signed streams (the
	// remote view UpstreamFromRecords builds), and PeerStagesErr why some
	// could not be read. Only pacto.waves reads them: they deliver nothing
	// this cluster moves, so they stay out of Stages.
	PeerStages    []StageObject
	PeerStagesErr error
	// Misplaced are the Pactos whose environment label no Stage declares
	// (EnvironmentPactos): they count everywhere, and while one of them is a
	// consumer of the service the impact gate cannot clear the change until
	// the label is fixed or a person accepts the unknown. One that does not
	// depend on the service holds nothing.
	Misplaced []Misplaced
	// Candidates reads what a digest on a consumer's Stage carries. It is the
	// one registry read planning makes beyond the two sides of the change,
	// only for a blocked change, and it must be bounded (ResolveRevision is).
	// Nil reads nothing: every candidate is unknown.
	Candidates func(ctx context.Context, stage StageObject, digest string) Revision
	// InspectManifests is the published ClassPolicy.ManifestInspector: a
	// promote runs pacto.manifests over Manifests.
	InspectManifests bool
	// ProductionEnvironments is the published
	// ClassPolicy.ProductionEnvironments; callers copy it as they copy
	// RefuseRawInfra. PlanFor always adds canonical production.
	ProductionEnvironments []string
	// ProductionUnknown says why the caller cannot tell which environments
	// are production (the delivery policy is unreadable): pacto.readiness is
	// then planned Unknown wherever a readiness does not pass.
	ProductionUnknown string
	// Owned says which Stages Pacto created, for an autonomy ramp: the
	// promoter fills it from its private state (the UIDs it recorded), a
	// client from the label Pacto writes on them, a claim that decides nothing. Nil
	// owns nothing.
	Owned func(StageObject) bool
	// Now is when the plan is made: the readiness gate judges expiry by it,
	// and a zero Now leaves the readiness Unknown.
	Now time.Time
	// RefuseRawInfra is the published ClassPolicy.RefuseRawInfra: raw
	// infrastructure in the artifact fails pacto.manifests instead of asking
	// a person.
	RefuseRawInfra bool
	// Managed says Pacto created the Stage, so in platform mode it writes
	// the connection patch (ConnectionPatch) on its Kustomization and
	// pacto.manifests refuses a version that patch cannot name a container
	// of. The promoter fills it from its private state, a client from the
	// label Pacto writes on the Stage; it only ever refuses.
	Managed bool
	// Manifests inspects the deploy artifact of To. It reads the registry,
	// so pacto.manifests calls it only once pacto.published did not fail and
	// pacto.applier passed (AssemblePlanInput sets it lazily).
	Manifests func(ctx context.Context) ManifestInspection
	// FromManifests inspects the deploy artifact of From, for the objects
	// diff of a promote or a rollback; nil leaves From unread.
	FromManifests func(ctx context.Context) ManifestInspection
	// AdoptionObjects is, for an adopt or a release, the objects diff the
	// operator's adoption pass read: the live objects the applier applies
	// against the signed bundle. Nil reads unknown.
	AdoptionObjects *ObjectsDiff
	// ErrorBudget reads the service's error budget in the Stage's
	// environment from the named source ("" for the default order
	// Budgets.Read follows). pacto.errorbudget and a progressive gate block
	// with a budget call it; nil reads nothing, so the budget is unknown.
	ErrorBudget func(ctx context.Context, source string) ErrorBudget
	// Vulnerabilities reads the evidence attached to the images of To and
	// the person-signed exceptions that cover it. pacto.vulnerabilities calls
	// it only on a Stage that opts into the gate; nil reads nothing, so the
	// gate is Unknown.
	Vulnerabilities func(ctx context.Context) (vuln.Evidence, []vuln.Exception)
	// VulnerabilityDefaults is the published ClassPolicy.Vulnerabilities:
	// the limits a Stage's gates.vulnerabilities may only tighten.
	VulnerabilityDefaults VulnerabilityDefaults
	// Running is the consumer contract reference running in the Stage's
	// environment (RunningRevision) for a provision, RunningWhy why it is
	// unknown and RunningCause the failed call behind it, which the verdict
	// that says RunningWhy carries in its cause (sec-c p12 fixL; the same
	// for ProvisionBaseCause and ProvisionedCause).
	Running, RunningWhy, RunningCause string
	// LastProvisioned is the consumer contract reference the Stage's last
	// succeeded provision handed off ("" for none): the only From a
	// provision may plan from (PlanSources.LastProvisioned).
	LastProvisioned string
	// ProvisionBase is, on a promote, the revision the Stage's last
	// succeeded provision handed off, read: the provision the promote
	// raises plans from it, so its preview does too. Nil when it is unknown
	// (ProvisionBaseWhy says why) or not read; the preview then plans from
	// From.
	ProvisionBase                        *Revision
	ProvisionBaseWhy, ProvisionBaseCause string
	// RestoreTarget is a restore's target namespace as the reader sees it
	// (PlanSources.Namespace); nil when it was not read.
	RestoreTarget *NamespaceView
	// Backups is the backup inventory of the namespace a restore reads
	// from (BackupSource), nil when it was not read: the restore gate then
	// does not judge whether a backup exists.
	Backups *BackupInventory
	// Offerings are the signature checks of the offerings a provision's
	// configuration references name (PlanSources.Offerings).
	Offerings []OfferingRevision
	// Adapters are the conformance proofs of the adapters a provision's
	// implementing offerings bind (PlanSources.AdapterProofs); an adapter
	// missing here has proofs nobody read, so its conformance is unknown.
	Adapters []AdapterProofs
	// ProvisionedWhy says why the provisioning reports folded into Snapshot
	// are not complete; "" when every report source was read.
	ProvisionedWhy, ProvisionedCause string
	// Allowed are the lists of the installation the Stage runs in (the
	// promoter's --allowed-* flags) that a provision's values are judged
	// against; nil when none was read, which leaves every field closed
	// against one unchecked (a person decides).
	Allowed *validation.AllowedLists
	// Production are the rungs that end the installation ladder
	// (EnvironmentsView.Production), each one production; nil when the
	// ladder is unknown, and then a provision outside development, staging
	// and temporary environments asks a person.
	Production []string
	// Ladder is every rung of the installation ladder, declared or
	// confirmed (EnvironmentsView.Rungs); nil when the ladder is unknown. An
	// environment off the ladder is one Pacto cannot tell is not production.
	Ladder []string
	// Environment is what a Stage-less provision operation plans an
	// environment from (Spec.Environment set); nil for every other plan.
	Environment *EnvironmentInput
	// Gates are the promoter's gate providers, like RequireOwnerTeam
	// promoter configuration: the suites pre-gate reads which checks run on
	// an eval provider. A client plans with ClassPolicy.PlanGates, the types
	// the chart publishes; nil sees none.
	Gates map[string]Gate
	// Place is where the Stage's claims can render and the producers each
	// cluster holds (PlanSources.Place), read for a provision and a promote.
	Place RenderPlace
	// BreakGlassMinutes is the published ClassPolicy.BreakGlassMinutes: the
	// longest break-glass elevation, zero when break-glass is off.
	BreakGlassMinutes int32
	// ReplicaMax is, for a scale-override, the most replicas the Stage's
	// namespace has room for (ReplicaBound); nil when Pacto read no quota.
	ReplicaMax *int
	// DeclaredGates are the gate blocks the platform map's ladder step into
	// the Stage lists, which a promote plans as verdicts cited by the
	// block (declaredGates); nil when none applies.
	DeclaredGates []DeclaredGate
}

// PlanFor predicts what the promoter will do with an operation: its intent digest,
// the pre-gate verdicts, the approval floor, the one question a human would
// be asked and, for a change a consumer does not accept, what must move first.
// It is pure apart from in.Candidates, and the promoter runs the same function
// when it admits the operation and again before it moves the pointer.
func PlanFor(ctx context.Context, in PlanInput) Plan {
	if in.Manifests != nil {
		// pacto.manifests and the objects diff read To once.
		in.Manifests = once(in.Manifests)
	}
	p := Plan{
		IntentDigest: IntentDigest(in.Spec, in.Stage),
		Type:         in.Spec.Type,
		From:         in.Spec.Params.From,
		To:           in.Spec.Params.To,
	}
	if in.To.Bundle != nil && in.To.Bundle.Contract != nil {
		p.ToVersion = in.To.Bundle.Contract.Service.Version
	}
	rejected := planRefusal(in)
	if rejected != "" {
		p.Conflicts = append(p.Conflicts, rejected)
		p.Predicted = PredictRejected
		return p
	}
	planByType(ctx, in, &p)
	inputCauses(in, &p)
	conclude(ctx, in, &p)
	return p
}

// inputCauses puts each failed call the plan input collected on the
// verdicts that say its why (sec-c p12 fixL), so the person running Pacto
// and the promoter's plan read why and a remote caller reads fixed words
// (refusal.HideCauses). A promote's provision preview is no verdict, so the
// provision base's cause rides on its impact verdict, or on its last verdict
// when the plan stopped before the impact gate.
// ponytail: matches a verdict by the why text it embeds; a gate that
// rewords a why loses its cause, which TestPlanInputCausesReachTheVerdicts
// catches.
func inputCauses(in PlanInput, p *Plan) {
	add := func(v *Verdict, cause string) {
		if !strings.Contains(v.Cause, cause) {
			v.Cause = strings.TrimPrefix(v.Cause+"; "+cause, "; ")
		}
	}
	for _, c := range [][2]string{{in.RunningWhy, in.RunningCause}, {in.ProvisionedWhy, in.ProvisionedCause}} {
		for i := range p.Verdicts {
			if c[1] != "" && strings.Contains(p.Verdicts[i].Message, c[0]) {
				add(&p.Verdicts[i], c[1])
			}
		}
	}
	if in.ProvisionBaseCause != "" && p.Provision != nil && slices.ContainsFunc(p.Provision.Unknown, func(u string) bool { return strings.Contains(u, in.ProvisionBaseWhy) }) {
		i := slices.IndexFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateImpact })
		if i < 0 {
			i = len(p.Verdicts) - 1
		}
		if i >= 0 {
			add(&p.Verdicts[i], in.ProvisionBaseCause)
		}
	}
}

// planByType fills p with the gates and floor the operation's type plans.
func planByType(ctx context.Context, in PlanInput, p *Plan) {
	switch in.Spec.Type {
	case TypePromote:
		promoteGates(ctx, in, p)
		if in.Stage.Approval.Always && !p.Floor.Human {
			p.Floor = Floor{Human: true, Decision: Approve}
			p.Question = "This Stage asks a person to approve every promote. Approve " + RevisionWord(p) + "?"
		}
		levelPromote(in, p)
		wavesGate(in, p)
		ownCause(ctx, in, p, errorBudgetGate)
		ownCause(ctx, in, p, declaredGates)
		routeToServiceTeam(in, p)
		p.Provision = previewProvision(in)
	case TypeAutonomy:
		autonomyGate(in, p)
		routeToServiceTeam(in, p)
	case TypeRollback:
		ownCause(ctx, in, p, rollbackImpact)
		routeToServiceTeam(in, p)
	case TypeTrust:
		trustFloor(in, p)
	case TypeAutonomyRamp:
		ownCause(ctx, in, p, rampGate)
		routeToServiceTeam(in, p)
	case TypeProvision:
		if in.Environment != nil {
			planEnvironmentOp(in, p)
			break
		}
		planProvisionOp(in, p)
		routeToServiceTeam(in, p)
	case TypeRestore, TypeBackup:
		planRestoreOp(in, p)
		routeToServiceTeam(in, p)
	case TypeDeleteData:
		planDeleteDataOp(in, p)
		routeToServiceTeam(in, p)
	case TypeAdopt, TypeRelease:
		sourceFloor(in, p)
		routeToServiceTeam(in, p)
	case TypeRestart, TypeScaleOverride, TypeRotateSecret, TypePause, TypeResume, TypeBreakGlass:
		day2Plan(in, p)
		routeToServiceTeam(in, p)
	}
}

// conclude predicts p and, for a promote or a rollback that is not refused,
// diffs the objects both sides apply.
func conclude(ctx context.Context, in PlanInput, p *Plan) {
	holdForRecords(in, p)
	p.Predicted = predict(in, p)
	if p.Predicted == PredictRejected {
		// A refused change never reaches a person: nobody is asked anything.
		p.Floor, p.Question = Floor{}, ""
		return
	}
	switch in.Spec.Type {
	case TypePromote, TypeRollback:
		p.Objects = objectsDiff(ctx, in)
	case TypeAdopt, TypeRelease:
		p.Source, p.Objects = in.Spec.Source, in.AdoptionObjects
		if p.Objects == nil {
			d := DiffObjects(DiffSide{Unread: []string{"the adoption pass has not read the live objects yet"}}, DiffSide{}, false)
			p.Objects = &d
		}
	}
}

// once is f called at most once: the first call's context reads, later calls
// get its answer.
func once(f func(context.Context) ManifestInspection) func(context.Context) ManifestInspection {
	var ins *ManifestInspection
	return func(ctx context.Context) ManifestInspection {
		if ins == nil {
			v := f(ctx)
			ins = &v
		}
		return *ins
	}
}

// objectsDiff is what To applies differently from From, compared whole
// document by whole document: nil when To is not inspected. With no From
// everything To applies is added; a From Pacto does not read leaves every
// object unknown.
func objectsDiff(ctx context.Context, in PlanInput) *ObjectsDiff {
	if in.Manifests == nil {
		return nil
	}
	var from DiffSide
	switch {
	case in.Spec.Params.From == "":
	case in.FromManifests == nil:
		from.Unread = []string{"Pacto did not read what " + short(in.Spec.Params.From) + " applies"}
	default:
		from = in.FromManifests(ctx).Side()
	}
	d := DiffObjects(from, in.Manifests(ctx).Side(), true)
	return &d
}

// previewProvision is what provisioning will plan once the promote ships To
// in the Stage's environment, nil when To cannot be read or asks for no
// change.
//
// It plans from the revision the last succeeded provision handed off, as
// the provision raised after the promote does, and from From when that is
// unknown, saying so.
func previewProvision(in PlanInput) *ProvisionPlan {
	if in.To.Bundle == nil {
		return nil
	}
	from := in.From
	if in.ProvisionBase != nil {
		from = *in.ProvisionBase
	}
	p := PlanProvision(ProvisionInput{Environment: in.Stage.Environment, Namespace: in.Namespace, Service: in.Stage.Service,
		From: from, To: in.To, Snapshot: in.Snapshot, Place: in.Place, Stage: in.Spec.Stage})
	if in.ProvisionBaseWhy != "" && len(offeringRefs(in.To)) > 0 {
		p.Unknown = append(p.Unknown, "the revision the last provision handed off is unknown, so these are the changes from the running one: "+in.ProvisionBaseWhy)
	}
	if len(p.Changes) == 0 && len(p.Unknown) == 0 {
		return nil
	}
	return &p
}

// rollbackImpact holds a rollback a person or agent raised that a consumer
// does not accept, for that consumer's team: going back to a version a
// consumer has moved past breaks it as surely as a promote. A rollback runs
// no other gate, and nothing Pacto cannot see holds it: an emergency must not
// wait on an unreadable registry. The promoter's own rollbacks are never held.
func rollbackImpact(ctx context.Context, in PlanInput, p *Plan) {
	if in.Class == ClassController || in.Snapshot == nil || in.From.Bundle == nil || in.To.Bundle == nil {
		return
	}
	res := impact.Analyze(ctx, in.From.Bundle.Contract, in.To.Bundle.Contract, in.From.Bundle.FS, in.To.Bundle.FS, in.Snapshot,
		impact.Options{Domain: contract.OCIDomain(in.To.ContractRef), IncludeObserved: true})
	incompatible, unmet, _ := sortConsumers(res)
	if len(incompatible) == 0 && len(unmet) == 0 {
		return
	}
	names, owners := consumerNamesOwners(append(slices.Clone(incompatible), unmet...))
	if len(owners) == 0 {
		owners = serviceTeam(in)
	}
	p.Verdicts = append(p.Verdicts, Verdict{Gate: GateImpact, Phase: "pre", Result: Pass, Message: "rolling back breaks " + strings.Join(names, ", "),
		Citation: map[string]string{"classification": res.Classification, "completeness": string(res.Completeness)}})
	p.Floor = Floor{Human: true, Decision: Approve, Owners: owners, Consumers: names}
	p.Question = breaksQuestion("Rolling "+in.Stage.Service.Name+" back to "+res.NewVersion, incompatible, unmet) +
		" Approve the rollback anyway? Asked of: " + ownersOrAnyone(owners, in.RequireOwnerTeam)
}

// unmetRequired reports whether the change leaves c, a consumer that requires
// the service, with a guarantee it declares it needs and the version does not
// meet. An optional dependency's unmet guarantee holds nothing, as in pacto
// validate, where it is a warning.
func unmetRequired(c impact.AffectedConsumer) bool {
	return c.Required && len(c.Unmet) > 0
}

// breaksQuestion says which consumers the change (what) breaks: the ones
// whose range does not accept it and the ones it leaves with a required
// guarantee unmet.
func breaksQuestion(what string, incompatible, unmet []impact.AffectedConsumer) string {
	var parts []string
	if len(incompatible) > 0 {
		parts = append(parts, what+" is not accepted by "+describeRanges(incompatible)+".")
	}
	if len(unmet) > 0 {
		parts = append(parts, what+" does not meet what its consumers require: "+describeUnmet(unmet)+".")
	}
	return strings.Join(parts, " ")
}

// describeUnmet names each guarantee the consumers require that the version
// does not meet, naming consumer, provider and guarantee.
func describeUnmet(cs []impact.AffectedConsumer) string {
	var parts []string
	for _, c := range cs {
		for _, m := range c.Unmet {
			parts = append(parts, m.String())
		}
	}
	return strings.Join(parts, "; ")
}

// planRefusal is why an operation is rejected before any gate runs, or "".
func planRefusal(in PlanInput) string {
	switch {
	case !MayRaise(in.Spec.Type, in.Class, in.Spec.Witnessed):
		return fmt.Sprintf("NotPermitted: %s may not raise %s: ask a person to propose it", ClassPhrase(in.Class), in.Spec.Type)
	case in.Spec.Facet == FacetPointer && in.Spec.Params.From != in.Status.Pointer:
		return fmt.Sprintf("PointerMoved: from is %q but the Stage runs %q", in.Spec.Params.From, in.Status.Pointer)
	case in.Spec.Facet == FacetProvision && in.Spec.Environment == "" && !sameRef(in.Spec.Params.From, in.LastProvisioned):
		return fmt.Sprintf("ProvisionFromMoved: from is %q but the last provision handed off %q", in.Spec.Params.From, in.LastProvisioned)
	case in.Spec.Facet == FacetLevel && Level(in.Spec.Params.From) != CurrentLevel(in.Stage, in.Status):
		return fmt.Sprintf("LevelMoved: from is %q but the Stage is on %q", in.Spec.Params.From, CurrentLevel(in.Stage, in.Status))
	case in.Spec.Type == TypeTrust && in.Spec.Params.Publisher == nil:
		return "NoPublisher: a trust operation names the signer it asks a person to confirm"
	}
	if why := planPromoteRefusal(in); why != "" {
		return why
	}
	if why := restoreRefusal(in.Spec); why != "" {
		return why
	}
	if why := deleteDataRefusal(in.Spec); why != "" {
		return why
	}
	return admitRefusal(in)
}

// admitRefusal is a pause's refusal, then the type's own parameter checks.
func admitRefusal(in PlanInput) string {
	if why := pausedRefusal(in); why != "" {
		return why
	}
	if why := reasonRefusal(in); why != "" {
		return why
	}
	if why := AdmitDay2(in.Spec, in.Namespace, in.Now, in.BreakGlassMinutes); why != "" {
		return why
	}
	if r := in.Spec.Params.Replicas; in.Spec.Type == TypeScaleOverride && in.ReplicaMax != nil && r != nil && int(*r) > *in.ReplicaMax {
		return replicaRange(*in.ReplicaMax, *r) + ": the namespace's pod quota leaves room for no more"
	}
	if why := rotateRefusal(in); why != "" {
		return why
	}
	return AdmitAcknowledge(in.Spec, in.Stage)
}

// reasonAsks are the operations whose record keeps the reason a person gives,
// and what that reason answers.
var reasonAsks = map[string]string{
	TypeFreeze:        "why it is frozen",
	TypeUnfreeze:      "why it is unfrozen",
	TypeRestart:       "why it restarts",
	TypeScaleOverride: "why it is overridden",
	TypeBreakGlass:    "why access is elevated",
}

// reasonRefusal is why an operation a person or an agent raises, of a type
// that keeps a reason, is refused for the one it gives, by the one reason
// rule (validation.ReasonRefusal), or "". The message starts with the
// parameter it names, reason. What the controller raises on its own says
// its own why.
func reasonRefusal(in PlanInput) string {
	ask, ok := reasonAsks[in.Spec.Type]
	if !ok || (in.Class != ClassHuman && in.Class != ClassAgent) {
		return ""
	}
	if r := validation.ReasonRefusal("reason", ask, in.Spec.Reason); r != nil {
		return string(r.Code) + ": reason: " + r.Message
	}
	return ""
}

// planPromoteRefusal is why a promote is rejected before any gate runs, or "":
// its Stage observes, or its digest already failed there.
func planPromoteRefusal(in PlanInput) string {
	switch {
	case in.Spec.Type != TypePromote:
		return ""
	case CurrentLevel(in.Stage, in.Status) == LevelObserve:
		return "Observing: " + in.Spec.Stage + " observes, so GitOps owns the applyRef; propose " + TypeAutonomy + " to advise first"
	case slices.Contains(in.Status.FailedDigests, in.Spec.Params.To):
		return "FailedDigest: " + in.Spec.Params.To + " is one of the last 50 versions that failed on this Stage, which are never promoted again"
	}
	return ""
}

// holdForRecords asks a person to approve a promote or rollback an agent or
// the promoter raised while a Stage that requires records cannot have them
// written. A plan that already asks a person keeps its own question.
func holdForRecords(in PlanInput, p *Plan) {
	why := RecordsUnavailable(in.Stage, in.Status)
	if why == "" || in.Class == ClassHuman || in.Class == ClassBreakGlass || p.Floor.Human ||
		in.Spec.Type != TypePromote && in.Spec.Type != TypeRollback {
		return
	}
	p.Floor.Human, p.Floor.Decision = true, Approve
	p.Question = "This Stage requires records, and " + why + ". Approve the " + path.Base(in.Spec.Type) + " to " + RevisionWord(p) + " without a record yet?"
}

// ConditionRecordStoreReady is the recorder's Stage condition.
const ConditionRecordStoreReady = "RecordStoreReady"

// MaxRecordsPending is how many concluded operations may wait for a record
// before a Stage that requires records stops moving on its own.
// ponytail: a constant; make it a Stage field if one size does not fit.
const MaxRecordsPending = 5

// RecordsUnavailable says why a Stage that requires records cannot have them
// written now, or "" when it does not require them or they are being written.
func RecordsUnavailable(spec StageSpec, st StageStatus) string {
	if !spec.Records.Required {
		return ""
	}
	i := slices.IndexFunc(st.Conditions, func(c Condition) bool { return c.Type == ConditionRecordStoreReady })
	switch {
	case i < 0:
		return "the recorder has not reported on it"
	case st.Conditions[i].Status != "True":
		return "the recorder is not writing its records (" + st.Conditions[i].Reason + ": " + st.Conditions[i].Message + ")"
	case st.Stream.Seq-st.Stream.RecordedSeq > MaxRecordsPending:
		return fmt.Sprintf("%s for a record, more than %d", words.Count(st.Stream.Seq-st.Stream.RecordedSeq, "operation", "operations", "waits", "wait"), MaxRecordsPending)
	}
	return ""
}

// routeToServiceTeam sends a question that names no consumer's owner to the
// team of the Stage's own service, the one the contract running now declares:
// the author of the incoming version does not pick who approves it. Only a
// first version, with nothing running, is routed to its own team. It is set
// even when nothing is asked yet: a version that stays Unknown after it shipped
// is held for that same team. Only the named teams may answer (the promoter
// ignores anyone else); with no team declared anywhere, any person may, or
// nobody when the promoter requires an owner team.
func routeToServiceTeam(in PlanInput, p *Plan) {
	if len(p.Floor.Owners) == 0 {
		p.Floor.Owners = serviceTeam(in)
	}
	if p.Floor.Human && !strings.Contains(p.Question, "Asked of: ") {
		p.Question += " Asked of: " + ownersOrAnyone(p.Floor.Owners, in.RequireOwnerTeam)
	}
}

// trustFloor asks a person to confirm the signer a trust operation names,
// of the team of the service running on the Stage. The candidate is exactly
// what is not trusted yet, so its own contract never names who confirms it.
// The promoter writes the lead (new signer, or signer changed) as the reason.
func trustFloor(in PlanInput, p *Plan) {
	id, svc := in.Spec.Params.Publisher, in.Stage.Service.Name
	p.Floor = Floor{Human: true, Decision: Approve, Owners: runningTeam(in)}
	p.Question = fmt.Sprintf("%s: %s (issuer %s, repository %s, attested). Confirm it may publish %s? Asked of: %s",
		svc, cmp.Or(in.Spec.Reason, "new signer "+id.Subject), id.Issuer, id.Repository, svc, ownersOrAnyone(p.Floor.Owners, in.RequireOwnerTeam))
}

// sourceFloor always asks a person: a source switch changes what applies,
// whatever the Stage's level, and no agent or promoter approval counts.
func sourceFloor(in PlanInput, p *Plan) {
	p.Floor = Floor{Human: true, Decision: Approve}
	what := "Move " + in.Stage.Service.Name + " to its signed OCI bundle"
	if in.Spec.Type == TypeRelease {
		what = "Return " + in.Stage.Service.Name + " to its previous source"
	}
	p.Question = what + "? The applier keeps applying."
}

// runningTeam is the owner team the contract running on the Stage declares,
// nil when nothing runs or it declares none. It never reads the candidate.
func runningTeam(in PlanInput) []string {
	if in.From.Digest == "" {
		return nil
	}
	return serviceTeam(in)
}

// serviceTeam is the owner team the contract running on the Stage declares;
// for a first version, with nothing running, the one it declares itself. Nil
// when that contract declares none or, with a version running, cannot be
// read: the incoming version's author never picks who answers for it, so then
// only break-glass may answer when the promoter requires an owner team.
func serviceTeam(in PlanInput) []string {
	r := in.From
	if r.Digest == "" {
		r = in.To
	}
	if r.Bundle != nil && r.Bundle.Contract != nil {
		if team := r.Bundle.Contract.Service.Owner.DisplayString(); team != "" {
			return []string{team}
		}
	}
	return nil
}

// predict turns verdicts, floor and Stage state into the expected outcome.
func predict(in PlanInput, p *Plan) Prediction {
	for _, v := range p.Verdicts {
		// Nobody can accept an applier Pacto cannot tell: it rejects too.
		if v.Refuses() || v.Gate == GateApplier && v.Result != Pass {
			return PredictRejected
		}
	}
	// The freeze is recorded even when a person must decide first: once
	// approved, a frozen Stage still waits until a person unfreezes it.
	frozen := in.Status.Frozen && in.Spec.Type == TypePromote
	if frozen {
		p.Conflicts = append(p.Conflicts, "StageFrozen: "+in.Status.FrozenReason)
	}
	// The promoter raises a provision only for a revision it can tell is
	// running; one it cannot tell at admission (a Pacto re-evaluating, a
	// pointer the Stage just moved) waits until it reads again.
	unknownRunning := HandsOffIntent(in.Spec.Type) && in.Spec.Params.Sandbox == nil && in.RunningWhy != ""
	if unknownRunning {
		p.Conflicts = append(p.Conflicts, "Pacto cannot tell the revision running in "+in.Stage.Environment+" yet: "+in.RunningWhy)
	}
	switch {
	case unknownRunning:
		return PredictWaits
	case slices.ContainsFunc(p.Conflicts, func(c string) bool {
		return strings.HasPrefix(c, conflictWindowClosed) || strings.HasPrefix(c, conflictWavePending)
	}):
		return PredictWaits // a person is asked once the window opens or the earlier waves verified
	case p.Floor.Human:
		return PredictHeld
	case frozen:
		return PredictWaits
	}
	return PredictProceeds
}

// promoteGates runs pacto.published, pacto.applier, pacto.manifests (with the
// inspector on), pacto.readiness (into a production Stage), pacto.diff and pacto.impact and derives the approval floor. A
// version pacto publish did not publish goes no further, and neither does one
// whose deploy artifact the inspector refuses.
func promoteGates(ctx context.Context, in PlanInput, p *Plan) {
	pub := publishedGate(in)
	p.Verdicts = append(p.Verdicts, pub)
	if pub.Result == Fail {
		return
	}
	// The applier is judged before a person is asked to accept an unknown
	// publication: an applier that is not Pass rejects, and nobody can accept
	// it by answering another question.
	if !applierGate(in, p) {
		return
	}
	var ins ManifestInspection // zero with the inspector off: no values were read
	if in.InspectManifests && in.Manifests != nil {
		var ok bool
		var unread string
		ownCause(ctx, in, p, func(ctx context.Context, in PlanInput, p *Plan) { ins, ok, unread = manifestsGate(ctx, in, p, pub) })
		if !ok {
			return
		}
		// An unknown inspection is asked after every later gate, joined with
		// their questions: a breaking change still asks its consumers'
		// owners, and accepting the unknown never skips them.
		if unread != "" {
			defer holdUnknown(p, p.Verdicts[len(p.Verdicts)-1], "Pacto cannot tell "+unread, "Pacto cannot tell "+unread+". Accept the unknown?")
		}
	}
	// Readiness and vulnerabilities are judged before a person is asked
	// anything: a gate that fails rejects, and nobody can accept it. What
	// they cannot tell joins the later questions.
	judged, unread := gatesBeforeAsking(ctx, in, p)
	if !judged {
		return
	}
	for _, v := range unread {
		defer holdUnknown(p, v, v.Message, v.Message+". Accept the unknown?")
	}
	if pub.Result == Unknown {
		if offeringRefused(in, p) {
			return
		}
		p.Floor = Floor{Human: true}
		p.Floor.askUnknown(pub)
		p.Question = "Pacto cannot tell whether pacto publish published " + RevisionWord(p) + ": " + pub.Message + ". Accept the unknown?"
		return
	}
	ownCause(ctx, in, p, func(ctx context.Context, in PlanInput, p *Plan) { p.Verdicts = append(p.Verdicts, diffGate(ctx, in)) })
	diffV := p.Verdicts[len(p.Verdicts)-1]
	if diffV.Result != Pass {
		// Without both contracts there is nothing to project onto the graph.
		p.Verdicts = append(p.Verdicts, Verdict{Gate: GateImpact, Phase: "pre", Result: Unknown,
			Message: "impact needs the contracts the diff could not read"})
		if diffV.Result == Unknown {
			if offeringRefused(in, p) {
				return
			}
			p.Floor = Floor{Human: true}
			p.Floor.askUnknown(diffV)
			p.Question = "Pacto cannot see enough to judge " + RevisionWord(p) + ": " + diffV.Message + ". Accept the unknown?"
		}
		return
	}
	ownCause(ctx, in, p, impactGate)
	suitesGate(in, p)
	if !environmentGate(in, p, ins) {
		return
	}
	ownerGate(in, p)
}

// environmentGate holds a version whose contract does not back the Stage's
// environment (spec.environment): it declares environments but none of that
// name, or the values it declares there fail its configuration schemas. Both
// are confirmed, so, as for a consumer the change breaks, the gate reports
// what it found and the team of the service approves shipping it anyway.
// Values Pacto could not check against a schema are Unknown, for a person to
// accept. A contract that declares no environments is not judged: the gate
// passes and says so. The check is pacto validate's environments stage, run on
// the version's own bundle. Values outside a tiered offering's parameter
// space (a parameter code) fail and nobody can approve them: the space is the
// offering owner's, never the consuming team's. ins is what pacto.manifests
// read: when the applier applies a chart values file that is not the values
// the contract declares for the environment, Pacto has not checked the
// values that run, so the gate is Unknown, for a person to accept. It
// reports whether the promote may go on.
func environmentGate(in PlanInput, p *Plan, ins ManifestInspection) bool {
	c, env := in.To.Bundle.Contract, in.Stage.Environment
	v := Verdict{Gate: GateEnvironment, Phase: "pre", Result: Pass, Citation: map[string]string{"environment": env, "contract": in.To.ContractRef}}
	a := appliedValues(ins)
	a.cite(v.Citation)
	defer func() { p.Verdicts = append(p.Verdicts, v) }()
	if len(c.Environments) == 0 {
		v.Citation["applicable"] = "false"
		v.Message = "not applicable: the contract of " + short(p.To) + " declares no environments" + a.clause()
		return true
	}
	var errs, codes, unverified []string
	i := slices.IndexFunc(c.Environments, func(e contract.Environment) bool { return e.Name == env })
	if i >= 0 {
		errs, codes, unverified = environmentFindings(c, in.To.Bundle.FS, in.To.ConfigRefs, i)
	} else {
		names := make([]string, len(c.Environments))
		for j, e := range c.Environments {
			names[j] = e.Name
		}
		errs = []string{fmt.Sprintf("version %s declares no environment %s for Stage %s (it declares %s)",
			c.Service.Version, env, in.Spec.Stage, strings.Join(names, ", "))}
	}
	code, next, refused := parameterRefusal(codes)
	switch {
	case refused:
		v.Result, v.Citation["code"], v.Citation["next"], v.Message = Fail, code, next, strings.Join(errs, "; ")
		return false
	case len(errs) > 0:
		v.Message = strings.Join(errs, "; ")
		holdFor(p, Approve, v.Message, v.Message+". Approve shipping "+short(p.To)+" anyway?")
		askServiceTeam(in, p)
	case len(unverified) > 0:
		v.Result, v.Message = Unknown, strings.Join(unverified, "; ")
		holdUnknown(p, v, v.Message, "Pacto cannot verify the values of environment "+env+" in "+short(p.To)+": "+v.Message+". Accept the unknown?")
		askServiceTeam(in, p)
	default:
		v.Message = "the values of environment " + env + " satisfy the configuration schemas"
	}
	switch why := cmp.Or(a.unchecked(c, in.To.Bundle.FS, i, env), observedElsewhere(in, env)); {
	case why != "":
		v.Result, v.Message = Unknown, v.Message+"; "+why
		holdUnknown(p, v, why, "Pacto cannot verify the values of environment "+env+" in "+short(p.To)+": "+why+". Accept the unknown?")
		askServiceTeam(in, p)
	case a.chart:
		v.Citation["checkedValues"] = fmt.Sprintf("environments[%d].file", i)
		v.Message += "; Argo CD applies the same values as " + v.Citation["checkedValues"]
	}
	return true
}

// offeringRefused runs pacto.environment's refusal of values outside a tiered
// offering's parameter space on its own, for a gate that stops before
// environmentGate to ask a person to accept an unknown: nobody can accept
// values past the offering owner's space, so a refusal ends the plan with a
// Fail. It needs only the version's own bundle, and reports whether it
// refused.
func offeringRefused(in PlanInput, p *Plan) bool {
	if in.To.Bundle == nil || in.To.Bundle.Contract == nil {
		return false
	}
	c, env := in.To.Bundle.Contract, in.Stage.Environment
	i := slices.IndexFunc(c.Environments, func(e contract.Environment) bool { return e.Name == env })
	if i < 0 {
		return false
	}
	errs, codes, _ := environmentFindings(c, in.To.Bundle.FS, in.To.ConfigRefs, i)
	code, next, refused := parameterRefusal(codes)
	if refused {
		p.Verdicts = append(p.Verdicts, Verdict{Gate: GateEnvironment, Phase: "pre", Result: Fail, Message: strings.Join(errs, "; "),
			Citation: map[string]string{"environment": env, "contract": in.To.ContractRef, "code": code, "next": next}})
	}
	return refused
}

// observedElsewhere is why the values the applier selects, as the promoter
// observed them on the applyRef object (status.applier.values), are another
// selection than environment env's own, when pacto.manifests read nothing
// itself; "" when they are env's own or nothing was observed.
func observedElsewhere(in PlanInput, env string) string {
	if in.InspectManifests && in.Manifests != nil || in.Status.Applier == nil {
		return ""
	}
	v := in.Status.Applier.Values
	if v == "" || v == "values-"+env+".yaml" || path.Base(path.Dir(v)) == "overlays" && path.Base(v) == env {
		return ""
	}
	return "the applier selects " + v + " (observed as of " + in.Status.Applier.AsOf + ") for environment " + env + ", so Pacto has not checked the values that run"
}

// applied is the values file or overlay the applier applies, as
// pacto.manifests read it from the version: chart says it is a chart's
// values file, read and decoded into values, not an overlay.
type applied struct {
	file, digest string
	values       map[string]any
	chart        bool
}

// appliedValues is what ins read of the values the applier applies.
func appliedValues(ins ManifestInspection) applied {
	return applied{ins.ValuesFile, ins.ValuesDigest, ins.Values, ins.ValuesDigest != ""}
}

// cite records the applied values file and its digest in citation.
func (a applied) cite(citation map[string]string) {
	if a.file != "" {
		citation["appliedValues"] = a.file
	}
	if a.digest != "" {
		citation["appliedValuesDigest"] = a.digest
	}
}

// clause says what the applier applies, "" for nothing read.
func (a applied) clause() string {
	switch {
	case a.chart:
		return "; the applier applies " + a.file + " (" + a.digest + ")"
	case a.file != "":
		return "; the applier applies " + a.file
	}
	return ""
}

// unchecked is why the chart values the applier applies are not the values c
// declares for environment env (at index i, -1 for none), "" when they are
// or when no chart values file was read. An overlay is a directory with no
// Helm values: pacto.manifests judges its objects, and it is never
// compared.
func (a applied) unchecked(c *contract.Contract, fsys fs.FS, i int, env string) string {
	if !a.chart {
		return ""
	}
	lead, tail := "the applier applies "+a.file+" ("+a.digest+")", ", so Pacto has not checked the values that run"
	if i < 0 {
		return lead + ", and the contract declares no environment " + env + tail
	}
	e := c.Environments[i]
	if e.File == "" {
		return fmt.Sprintf("%s, and environments[%d] declares no file%s", lead, i, tail)
	}
	cfg, ok := chartConfiguration(c)
	if !ok {
		return lead + ", and no one configuration of the contract has the chart's values.schema.json as its schema" + tail
	}
	if _, values, err := contract.ReadEnvironmentValues(fsys, e); err != nil || !reflect.DeepEqual(values[cfg], any(a.values)) {
		return fmt.Sprintf("%s, different values from environments[%d].file%s", lead, i, tail)
	}
	return ""
}

// chartConfiguration is the one configuration of c whose schema is a chart's
// values.schema.json, the configuration a chart values file sets.
// ponytail: matched by file name, since the contract names no chart
// directory; two such configurations name none, and the gate asks a person.
func chartConfiguration(c *contract.Contract) (string, bool) {
	var names []string
	for _, cfg := range c.Configurations {
		if path.Base(cfg.Schema) == "values.schema.json" {
			names = append(names, cfg.Name)
		}
	}
	if len(names) != 1 {
		return "", false
	}
	return names[0], true
}

// parameterRefusal is every code of codes that refuses values outside an
// offering's parameter space, comma separated as the provision gate cites
// them, their catalog next steps, and whether there is one.
func parameterRefusal(codes []string) (code, next string, refused bool) {
	var cited, nexts []string
	for _, c := range codes {
		if PromoteRefuses(c) {
			code, _ := refusal.Parse(c) // PromoteRefuses names catalog codes only
			e, _ := refusal.Lookup(code)
			cited, nexts = appendNew(cited, c), appendNew(nexts, e.Next)
		}
	}
	return strings.Join(cited, ","), strings.Join(nexts, "; "), len(cited) > 0
}

// PromoteRefuses reports whether pacto.environment refuses a promote whose
// values give code: values outside a tiered offering's parameter space,
// which no person can approve, so they never reach the provision gate.
func PromoteRefuses(code string) bool {
	rc, _ := refusal.Parse(code)
	return slices.Contains(spaceCodes, rc)
}

// spaceCodes are the codes of values outside an offering's parameter space,
// the ones block.Check gives.
var spaceCodes = []refusal.Code{refusal.TierNotTunable, refusal.ParameterOutOfRange, refusal.ParameterNotDeclared, refusal.ClassNotOffered,
	refusal.ParameterRequired, refusal.ParameterSensitive}

// environmentFindings runs the environments stage on a contract and returns
// the errors, located in their values file, with their codes, and the
// unverified warnings it reports for its environment i, with refs the
// contract's configuration refs.
func environmentFindings(c *contract.Contract, bundleFS fs.FS, refs validation.ConfigRefs, i int) (errs, codes, unverified []string) {
	at := fmt.Sprintf("environments[%d]", i)
	under := func(path string) bool {
		rest, ok := strings.CutPrefix(path, at)
		return ok && (rest == "" || rest[0] == '.')
	}
	st := validation.EnvironmentStageWith(c, bundleFS, refs)
	for _, e := range st.Errors {
		if under(e.Path) {
			loc := cmp.Or(e.File, e.Path) // a file-less environment's finding is at environments[i]
			if e.Line > 0 {
				loc += ":" + strconv.Itoa(e.Line)
			}
			errs, codes = append(errs, loc+": "+e.Code+": "+e.Message), append(codes, e.Code)
		}
	}
	for _, w := range st.Warnings {
		if under(w.Path) && w.Code == string(finding.CodeEnvironmentValuesUnverified) {
			unverified = append(unverified, w.Code+": "+w.Message)
		}
	}
	return errs, codes, unverified
}

// gatesBeforeAsking runs pacto.readiness, then pacto.vulnerabilities. ok is
// false when one failed; unread are, in that order, the Unknown verdicts they
// gave (each gate's own, the last it planned), for a person to accept.
func gatesBeforeAsking(ctx context.Context, in PlanInput, p *Plan) (ok bool, unread []Verdict) {
	readiness := func(_ context.Context, in PlanInput, p *Plan) (bool, string) { return readinessGate(in, p) }
	for _, gate := range []func(context.Context, PlanInput, *Plan) (bool, string){readiness, vulnerabilityGate} {
		var passed bool
		var why string
		ownCause(ctx, in, p, func(ctx context.Context, in PlanInput, p *Plan) { passed, why = gate(ctx, in, p) })
		if !passed {
			return false, nil
		}
		if why != "" {
			unread = append(unread, p.Verdicts[len(p.Verdicts)-1])
		}
	}
	return true, unread
}

// ownCause runs one pre-gate on a cause collector of its own (sec-c p12
// fixK): the error of a call it could not complete is the cause of each
// verdict it adds, apart from the message, so the person running Pacto and
// the promoter's status read why and a remote caller reads fixed words
// (refusal.HideCauses). A gate whose read failed writes no text without a
// verdict, so a cause never outlives the verdict that carries it.
func ownCause(ctx context.Context, in PlanInput, p *Plan, gate func(context.Context, PlanInput, *Plan)) {
	gctx, causes := refusal.CollectCauses(ctx)
	n := len(p.Verdicts)
	gate(gctx, in, p)
	if cause := causes(); cause != "" {
		for i := n; i < len(p.Verdicts); i++ {
			p.Verdicts[i].Cause = strings.TrimPrefix(p.Verdicts[i].Cause+"; "+cause, "; ")
		}
	}
}

// holdFor asks a person to decide, adding why to a question already asked:
// approve is the stronger decision, so it is never lowered to accept-unknown.
func holdFor(p *Plan, d Decision, why, question string) {
	if p.Floor.Human {
		p.Question = why + ". " + p.Question
		if d == Approve {
			p.Floor.Decision = Approve
		}
		return
	}
	p.Floor.Human, p.Floor.Decision, p.Question = true, d, question
}

// ownerGate holds, on every level and whoever raised it, a promote that
// changes service.owner: every later question about the service, autonomy
// raises included, goes to its owner, so a change of owner is approved by the
// team that owns the service now. The diff calls it non-breaking, which on
// its own would let it ship with no person.
func ownerGate(in PlanInput, p *Plan) {
	i := slices.IndexFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateDiff })
	if i < 0 || p.Verdicts[i].Citation["owner"] == "" {
		return
	}
	msg := short(p.To) + " changes who owns " + in.Stage.Service.Name + " (" + p.Verdicts[i].Citation["owner"] +
		"), and the owner answers every later question about it, so the team that owns it now approves"
	if p.Floor.Human {
		p.Question = msg + ". " + p.Question
	} else {
		p.Question = msg + ". Approve " + RevisionWord(p) + "?"
	}
	p.Floor.Human, p.Floor.Decision = true, Approve
	askServiceTeam(in, p)
}

// askServiceTeam adds the service's team to the owners a held plan asks, and
// to the question's "Asked of" when an earlier gate already named its owners:
// a hold about the service itself is never left to its consumers' teams.
func askServiceTeam(in PlanInput, p *Plan) {
	if len(p.Floor.Owners) == 0 {
		return // routeToServiceTeam asks the service's team
	}
	before := "Asked of: " + ownersOrAnyone(p.Floor.Owners, in.RequireOwnerTeam)
	for _, t := range serviceTeam(in) {
		if !slices.Contains(p.Floor.Owners, t) {
			p.Floor.Owners = append(p.Floor.Owners, t)
		}
	}
	p.Question = strings.Replace(p.Question, before, "Asked of: "+ownersOrAnyone(p.Floor.Owners, in.RequireOwnerTeam), 1)
}

// suitesGate holds a version whose contract does not ship a suite one of the
// Stage's checks runs: the check could never pass on it, so a person decides
// whether it ships unverified rather than the promoter failing or passing it.
// It also holds, on every level and whoever raised it, a version that changes
// the suites it ships (any checks change the diff saw): a person reviews
// the new checks before they judge the version that ships them.
func suitesGate(in PlanInput, p *Plan) {
	var missing []string
	if i := slices.IndexFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateDiff }); i >= 0 && p.Verdicts[i].Citation["checks"] != "" {
		missing = append(missing, short(p.To)+" changes the checks it is verified by ("+p.Verdicts[i].Citation["checks"]+
			"), so a person reviews the new checks before they judge it")
	}
	checks := in.To.Bundle.Contract.Checks
	for _, c := range in.Stage.Gates.Verify.Checks {
		_, eval := in.Gates[c.Provider].(Eval)
		before := len(missing)
		switch {
		case c.Suite != "" && !slices.ContainsFunc(checks, func(k contract.Check) bool { return k.Name == c.Suite }):
			missing = append(missing, "the check "+c.Name+" runs the suite "+c.Suite+", but the contract of "+short(p.To)+" ships no check of that name")
		case c.Suite == "" && eval:
			// An eval check with no suite runs the only check the version ships.
			if _, why := pickSuite(checks, "", short(p.To)); why != "" {
				missing = append(missing, "the check "+c.Name+" names no suite and "+why)
			}
		}
		if c.SuiteDigest != "" && len(missing) == before {
			switch s, why := readSuite(in.To, c.Suite); {
			case why != "":
				missing = append(missing, "the check "+c.Name+" pins its suite, but "+why)
			case s.Digest != c.SuiteDigest:
				missing = append(missing, "the check "+c.Name+": "+pinMismatch(s, c.SuiteDigest))
			}
		}
	}
	if len(missing) == 0 {
		return
	}
	msg := strings.Join(missing, "; ")
	v := Verdict{Gate: GateSuites, Phase: "pre", Result: Unknown, Message: msg, Citation: map[string]string{"contract": in.To.ContractRef}}
	p.Verdicts = append(p.Verdicts, v)
	holdUnknown(p, v, msg, "Pacto cannot verify "+RevisionWord(p)+": "+msg+". Accept the unknown?")
}

// publishedGate admits only a version pacto publish published. From a
// candidate OCIRepository that is a digest Flux verified the signature of, and
// from the registry watch one the publisher check accepted (Status.Published
// holds both), whose artifact names its digest-pinned contract; from an
// upstream Stage it is a digest that Stage offers: it passed this gate there,
// with a pass rather than an accepted unknown, and verified. An upstream
// Stage that cannot be read offers nothing: the gate never asks a person to
// accept an unknown source. A Stage with no candidate source promotes nothing.
func publishedGate(in PlanInput) Verdict {
	v := Verdict{Gate: GatePublished, Phase: "pre", Result: Fail, Citation: map[string]string{}}
	c := in.Stage.Candidates
	switch {
	case c.UpstreamStage != nil || c.UpstreamRecords != nil:
		upstreamOffers(in, &v)
	case c.OCIRepositoryRef != nil:
		candidatePublished(in, &v)
	case c.Registry != nil:
		registryPublished(in, &v)
	default:
		v.Message = "this Stage names no candidate source, so nothing it could promote was verified as published by pacto publish: set spec.candidates on the Stage"
	}
	return v
}

// upstreamOffers judges the published gate for a Stage that takes its
// candidates from an upstream Stage, here or in another cluster.
func upstreamOffers(in PlanInput, v *Verdict) {
	to, c := in.Spec.Params.To, in.Stage.Candidates
	v.Citation["upstream"] = upstreamName(c)
	if in.Upstream != nil && c.UpstreamRecords != nil {
		// The upstream records this verdict relied on: an auditor replays
		// the stream up to this record and gets the same answer.
		v.Citation["upstreamHead"], v.Citation["upstreamSeq"] = in.Upstream.Stream.Head, strconv.FormatInt(in.Upstream.Stream.Seq, 10)
	}
	switch {
	case in.Upstream == nil && c.UpstreamRecords != nil:
		v.Message = "the records of the upstream Stage " + v.Citation["upstream"] + " cannot be read or verified (" +
			in.UpstreamErr + "), so it offers no candidate"
	case in.Upstream == nil && in.UpstreamErr != "":
		v.Message = in.UpstreamErr + ", so it offers no candidate"
	case in.Upstream == nil:
		v.Message = "the upstream Stage " + v.Citation["upstream"] + " does not exist or cannot be read, so it offers no candidate"
	case slices.Contains(in.Upstream.Verified, to) && slices.Contains(in.Upstream.Offered, to):
		v.Result, v.Message = Pass, short(to)+" passed pacto.published and verified on the upstream Stage"
	case slices.Contains(in.Upstream.FailedDigests, to):
		v.Message = short(to) + " failed after release on the upstream Stage " + v.Citation["upstream"] + ", so it is not a candidate here: ship a fixed version through " + v.Citation["upstream"] + " first"
	default:
		v.Message = short(to) + " is not offered by the upstream Stage " + v.Citation["upstream"] +
			": it never passed pacto.published there or never verified, so it is not a candidate here. Promote it on " +
			v.Citation["upstream"] + " first, and plan again here once it verifies there"
	}
}

// candidatePublished judges the published gate for a Stage whose candidates
// come from an OCIRepository Flux verifies; the registry watch is the other
// source of verified versions (registryPublished).
func candidatePublished(in PlanInput, v *Verdict) {
	to, ref := in.Spec.Params.To, in.Stage.Candidates.OCIRepositoryRef
	v.Citation["source"] = ref.Name
	if !slices.Contains(in.Status.Published, to) {
		v.Message = "Flux has not verified a signature of " + short(to) + " on the candidate OCIRepository " + ref.Name +
			": only versions pacto publish published and signed are promoted, and the OCIRepository must set spec.verify " +
			"with a secretRef or matchOIDCIdentity naming the publisher"
		return
	}
	publishedArtifact(in, v)
}

// registryPublished judges the published gate for a Stage whose candidates
// come from the promoter's registry watch: only a digest the publisher check
// accepted is in Status.Published.
func registryPublished(in PlanInput, v *Verdict) {
	to, repo := in.Spec.Params.To, watchedRepository(in.Stage.Candidates.Registry)
	v.Citation["source"] = repo
	if !slices.Contains(in.Status.Published, to) {
		v.Message = "no publisher check accepted " + short(to) + " on " + repo + ": see pacto delivery trust " + in.Stage.Service.Name
		return
	}
	publishedArtifact(in, v)
}

// publishedArtifact judges a verified digest by its artifact: it must name
// its digest-pinned contract.
func publishedArtifact(in PlanInput, v *Verdict) {
	to := in.Spec.Params.To
	switch {
	case in.To.NoContract:
		v.Message = short(to) + " names no digest-pinned " + ContractAnnotation + " annotation, so pacto publish did not publish it"
	case in.To.ContractRef == "":
		v.Result, v.Message = Unknown, "the artifact "+short(to)+" could not be read: "+in.To.Err
	default:
		v.Result, v.Message = Pass, short(to)+" is signed and names its contract"
		v.Citation["contract"] = in.To.ContractRef
	}
}

func diffGate(ctx context.Context, in PlanInput) Verdict {
	v := Verdict{Gate: GateDiff, Phase: "pre", Citation: map[string]string{}}
	to := in.To
	if to.Bundle == nil {
		v.Result, v.Message = Unknown, "the contract of "+short(to.Digest)+" could not be read: "+to.Err
		return v
	}
	v.Citation["to"] = to.ContractRef
	if name := to.Bundle.Contract.Service.Name; name != in.Stage.Service.Name {
		v.Result, v.Message = Fail, fmt.Sprintf("the contract of %s is service %q, but this Stage delivers %q", short(to.Digest), name, in.Stage.Service.Name)
		return v
	}
	from := in.From
	if from.Digest == "" {
		v.Result, v.Message = Pass, "first version on this Stage"
		v.Citation["classification"] = "INITIAL"
		return v
	}
	if from.Bundle == nil {
		v.Result, v.Message = Unknown, "the contract of the running version "+short(from.Digest)+" could not be read: "+from.Err
		return v
	}
	v.Citation["from"] = from.ContractRef
	d := diff.Compare(ctx, from.Bundle.Contract, to.Bundle.Contract, from.Bundle.FS, to.Bundle.FS)
	v.Result = Pass
	v.Citation["classification"] = d.Classification.String()
	// The suites the version ships changed: suitesGate holds it for a person.
	var suites []string
	for _, c := range d.Changes {
		if c.Path == "checks" || strings.HasPrefix(c.Path, "checks.") {
			suites = append(suites, c.Reason)
		}
	}
	if len(suites) > 0 {
		v.Citation["checks"] = strings.Join(suites, "; ")
	}
	// Who owns the service changed: ownerGate asks the team that owns it now.
	// Only the owner Pacto asks counts (Owner.DisplayString); a contacts-only
	// edit, or a DRI edit under an unchanged team, routes nothing elsewhere.
	if old, nu := from.Bundle.Contract.Service.Owner.DisplayString(), to.Bundle.Contract.Service.Owner.DisplayString(); old != nu {
		var owner []string
		for _, c := range d.Changes {
			if strings.HasPrefix(c.Path, "service.owner") {
				owner = append(owner, c.Path)
			}
		}
		v.Citation["owner"] = strings.Join(owner, ", ")
	}
	v.Message = classWords(d.Classification.String()) + ": " + words.Count(len(d.Changes), "contract change", "contract changes")
	if d.Classification == diff.Breaking || d.Classification == diff.PotentialBreaking {
		v.Citation[CiteHolds] = v.Message
	}
	return v
}

// CiteHolds is the citation of a verdict that passed only in that it ran: its finding is one a person looks at (a breaking
// contract diff; an impact that breaks consumers, which asks their owners). Unified audit R18-03 (RC10): "✓ Diff: ok,
// Breaking: 10 contract changes" and "✓ Impact: ok, breaks checkout, orders" drew a tick over what holds the change, so
// every surface that draws a verdict (the step evaluation's gate result, the operation dialogs' checks) reads this one key
// and never draws such a verdict as ok. Its value is the finding, in words.
const CiteHolds = "holds"

// Holds is what v's finding holds the change on, in words; "" for a verdict that holds nothing (see CiteHolds).
func (v Verdict) Holds() string { return v.Citation[CiteHolds] }

// impactGate projects the change onto the graph. The floor follows the design:
// an incompatible consumer asks that consumer's owners; anything Pacto cannot
// see (partial graph, unknown confidence, an unknown range on a change that is
// not plainly non-breaking, an unverified rollback target) asks a person to
// accept the unknown; otherwise no person is needed.
func impactGate(ctx context.Context, in PlanInput, p *Plan) {
	old := in.From.Bundle
	if old == nil { // first version: compare it with itself, so only ranges speak
		old = in.To.Bundle
	}
	res := impact.Analyze(ctx, old.Contract, in.To.Bundle.Contract, old.FS, in.To.Bundle.FS, in.Snapshot,
		impact.Options{Domain: contract.OCIDomain(in.To.ContractRef), IncludeObserved: true})
	resJSON, _ := json.Marshal(res)
	p.ImpactDigest = sha256Hex(resJSON)
	v := Verdict{Gate: GateImpact, Phase: "pre", Result: Pass, Citation: map[string]string{
		"impact":         p.ImpactDigest,
		"classification": res.Classification,
		"completeness":   string(res.Completeness),
		"snapshot":       res.SnapshotID,
	}}

	if res.Completeness == fleet.CompletenessPartial {
		v.Citation["limitations"] = limitationCodes(res.Limitations) // the codes PartialGraphSaid words
	}
	incompatible, unmet, unknown := sortConsumers(res)
	citeCallers(in, res, v.Citation)
	unseenConsumers := unseenConsumersOf(in, res, unknown)
	unseen := slices.Clone(unseenConsumers)
	if localConsumers(in.Snapshot, res) == 0 && res.Classification != diff.NonBreaking.String() && !in.Stage.Gates.Impact.DeclaredConsumersOnly {
		unseen = append(unseen, "no Pacto depends on "+in.Stage.Service.Name+", but a service with no contract can still call it")
	}
	unseen = append(unseen, versionDoubts(in, res)...)
	if in.From.Digest != "" && !slices.Contains(in.Status.Verified, in.From.Digest) {
		unseen = append(unseen, "the version a rollback would return to ("+short(in.From.Digest)+") was never verified here")
	}

	switch {
	case len(incompatible) > 0 || len(unmet) > 0:
		names, owners := consumerNamesOwners(append(slices.Clone(incompatible), unmet...))
		if len(owners) == 0 {
			owners = serviceTeam(in)
		}
		v.Message = "breaks " + strings.Join(names, ", ")
		v.Citation[CiteHolds] = v.Message
		p.Floor = Floor{Human: true, Decision: Approve, Owners: owners, Consumers: names}
		p.Question = breaksQuestion(in.Stage.Service.Name+" "+res.NewVersion, incompatible, unmet) +
			" Approve shipping it anyway? Asked of: " + ownersOrAnyone(owners, in.RequireOwnerTeam)
		if len(incompatible) > 0 {
			p.Order = orderFor(ctx, in, res, incompatible, unseenConsumers)
			p.Question += orderQuestion(p.Order)
		}
	case len(unseen) > 0:
		v.Result = Unknown
		v.Message = strings.Join(unseen, "; ")
		p.Floor = Floor{Human: true}
		p.Floor.askUnknown(v)
		p.Question = "Pacto cannot see enough to clear " + in.Stage.Service.Name + " " + res.NewVersion + ": " + v.Message + ". Accept the unknown?"
	default:
		// RC10: who the change reaches is counted once, on the step's record (the dashboard joins this plan's floor with
		// the callers the fleet sees); the verdict says none breaks and never counts its own set of consumers
		v.Message = "no consumer it reaches is incompatible"
	}
	p.Verdicts = append(p.Verdicts, v)
}

// sortConsumers splits the consumers the change reaches: those whose range
// does not accept it, those it leaves with a required guarantee unmet and
// those Pacto cannot judge. Like a range, an unmet guarantee is a confirmed
// contradiction wherever the consumer runs, including where Pacto cannot
// place it.
func sortConsumers(res *impact.Result) (incompatible, unmet, unknown []impact.AffectedConsumer) {
	for _, c := range res.Consumers {
		switch {
		case c.CompatibilityVerdict == impact.CompatibilityIncompatible:
			incompatible = append(incompatible, c)
		case unmetRequired(c):
			unmet = append(unmet, c)
		case unknownConsumer(res, c):
			unknown = append(unknown, c)
		}
	}
	return incompatible, unmet, unknown
}

// versionDoubts are why the candidate, against the running version, cannot be
// judged by consumer ranges: a bump smaller than its change needs, or a
// contract moved to another domain (the impact is keyed on the candidate's
// domain, which its author chooses, so consumers declared against the old one
// would drop out). None for a first version.
func versionDoubts(in PlanInput, res *impact.Result) []string {
	if in.From.Digest == "" {
		return nil
	}
	var out []string
	if why := bumpRefusal(res); why != "" {
		out = append(out, why)
	}
	if a, b := contract.OCIDomain(in.From.ContractRef), contract.OCIDomain(in.To.ContractRef); a != b {
		out = append(out, fmt.Sprintf("the contract moved from %q to %q, so consumers that depend on it in %q are not counted", a, b, a))
	}
	return out
}

// bumpRefusal says why the candidate's version cannot be trusted to speak for
// its change, or "": consumer ranges are judged against service.version,
// which the publisher chooses, and pacto publish checks the bump only on the
// publisher's machine. A breaking change published as a minor would pass every
// ^1 range, so the promoter checks the bump itself.
func bumpRefusal(res *impact.Result) string {
	if res.Classification == diff.NonBreaking.String() {
		return "" // any version, the same one included, carries a change that breaks no one
	}
	cls := diff.PotentialBreaking
	if res.Classification == diff.Breaking.String() {
		cls = diff.Breaking
	}
	need := diff.RequiredBump(cls, res.OldVersion)
	if err := diff.CheckBump(res.OldVersion, res.NewVersion, need); err != nil {
		return fmt.Sprintf("%s is %s but not a %s bump over %s, so consumer ranges cannot judge it (%v)",
			res.NewVersion, res.Classification, need, res.OldVersion, err)
	}
	return ""
}

// citeCallers cites what keeps autonomous from being proposed whatever the
// classification: runtime callers with no contract, and callers the graph
// cannot see.
func citeCallers(in PlanInput, res *impact.Result, citation map[string]string) {
	uncontracted := 0
	for _, c := range res.Consumers {
		if c.Uncontracted {
			uncontracted++
		}
	}
	if uncontracted > 0 {
		citation["uncontracted"] = strconv.Itoa(uncontracted)
	}
	if n := len(callersUnseen(in.Snapshot, fleet.NewServiceKeyDomain(contract.OCIDomain(in.To.ContractRef), in.Stage.Service.Name))); n > 0 {
		citation["callersUnseen"] = strconv.Itoa(n)
	}
}

// unknownConsumer reports whether Pacto cannot tell if the change breaks c:
// its evidence is unknown, or it is a direct consumer with no usable range of
// a change that is not plainly non-breaking.
func unknownConsumer(res *impact.Result, c impact.AffectedConsumer) bool {
	return c.Confidence == impact.ConfidenceUnknown ||
		c.Direct && c.CompatibilityVerdict == impact.CompatibilityUnknown && res.Classification != diff.NonBreaking.String()
}

// unseenConsumersOf says which consumers the impact gate cannot see: a
// partial graph, consumers with no usable range, dependencies the graph could
// not resolve and misplaced Pactos that are consumers of the service.
func unseenConsumersOf(in PlanInput, res *impact.Result, unknown []impact.AffectedConsumer) []string {
	var out []string
	if res.Completeness == fleet.CompletenessPartial {
		out = append(out, PartialGraphSaid(res.Limitations))
	}
	for _, c := range unknown {
		if c.Uncontracted {
			// ponytail: the node agent is delivery's only caller source today (design section 2.1).
			out = append(out, c.Service+" calls "+in.Stage.Service.Name+" at runtime (ebpf) but has no contract: run `"+
				InitClusterCommand(callerNamespace(c.Service))+"` for it, or declare its range")
			continue
		}
		name := c.Service
		if c.Compatibility == contract.CompatibilityUnknown {
			name += " (" + contract.RangeLabel(c.Compatibility) + ")"
		}
		out = append(out, name+" has no usable compatibility range for this change")
	}
	if res.Classification != diff.NonBreaking.String() {
		// A non-breaking change weakens no guarantee, so it breaks no requirement.
		out = append(out, requirementsUnseen(in.Snapshot, res)...)
	}
	if res.Classification != diff.NonBreaking.String() {
		out = append(out, callersUnseen(in.Snapshot, fleet.NewServiceKeyDomain(contract.OCIDomain(in.To.ContractRef), in.Stage.Service.Name))...)
		out = append(out, unreadReason(in.Snapshot)...)
	}
	out = append(out, staleMemberReasons(in.Snapshot, res)...)
	out = append(out, unresolvedConsumers(in.Snapshot, in.Stage.Service.Name)...)
	consumers := map[string]bool{}
	for _, c := range res.Consumers {
		consumers[c.Service] = true
	}
	for _, r := range in.Snapshot.Relationships {
		if unresolvedTo(r, in.Stage.Service.Name) {
			_, name := fleet.ParseServiceKey(r.FromService) // a Misplaced names the bare service
			consumers[name] = true
		}
	}
	for _, m := range in.Misplaced {
		if m.Service == "" || consumers[m.Service] { // a Pacto with no contract cannot be ruled out
			out = append(out, m.Note)
		}
	}
	return out
}

// memberStates are the states of the members' sources by cluster id: every
// source that names its cluster but the hub's own (whose Pactos sit in the
// hub's cluster only once members exist, and never name it in their state).
// Empty with no members.
func memberStates(snap *fleet.FleetSnapshot) map[string]fleet.SourceState {
	out := map[string]fleet.SourceState{}
	for _, st := range snap.Sources {
		if st.ID != SnapshotSourceID && st.Cluster != nil {
			out[st.Cluster.ID] = st
		}
	}
	return out
}

// targetCluster is the cluster of target key tk, "" when Pacto cannot tell.
func targetCluster(snap *fleet.FleetSnapshot, tk string) string {
	if t := snap.Targets[fleet.TargetKey(tk)]; t != nil {
		return t.Cluster
	}
	return ""
}

// localConsumers counts the consumers with a target outside every member, or
// no target: a consumer seen only in members never removes the doubt a
// service with no contract leaves, since member data raises a gate and never
// clears it. With no members every consumer counts.
func localConsumers(snap *fleet.FleetSnapshot, res *impact.Result) int {
	members, n := memberStates(snap), 0
	for _, c := range res.Consumers {
		if len(c.Targets) == 0 || slices.ContainsFunc(c.Targets, func(tk string) bool { _, member := members[targetCluster(snap, tk)]; return !member }) {
			n++
		}
	}
	return n
}

// staleMemberReasons names every consumer with a target in a member whose
// snapshot is stale or could not be read: the instance there may run
// another revision whose range refuses the change.
func staleMemberReasons(snap *fleet.FleetSnapshot, res *impact.Result) []string {
	members := memberStates(snap)
	var out []string
	for _, c := range res.Consumers {
		for _, tk := range c.Targets {
			st, member := members[targetCluster(snap, tk)]
			if !member || st.Status != fleet.SourceStale && st.Status != fleet.SourceUnavailable {
				continue
			}
			age := "could not be read"
			if st.LastSuccessfulSync != nil {
				age = "is " + ageWords(max(snap.GeneratedAt.Sub(*st.LastSuccessfulSync), 0)) + " old"
			}
			out = append(out, c.Service+" runs in cluster "+cmp.Or(st.Cluster.Name, st.Cluster.ID)+", whose snapshot "+age)
			break
		}
	}
	return out
}

// unreadReason says that clusters publish to this hub and are not members,
// or that this cluster is a member whose hub reads the others, so consumers
// there are unknown. It reads the typed count, never the
// limitation prose a cap or a restricted view may drop.
func unreadReason(snap *fleet.FleetSnapshot) []string {
	switch n := snap.UnreadClusters; {
	case n > 0 && slices.ContainsFunc(snap.Limitations, func(l fleet.Limitation) bool { return l.Source == MemberUnreadID }):
		return []string{"this cluster is a member of a hub, so consumers in other clusters are unknown here: " +
			"check the change on the hub (pacto impact --k8s) and approve it here (pacto delivery approve)"}
	case n == 1:
		return []string{"1 cluster publishes to this hub and is not a member, so consumers there are unknown: approve or remove it (pacto cluster list)"}
	case n > 1:
		return []string{words.Count(n, "cluster", "clusters", "publishes", "publish") + " to this hub and " + words.Plural(n, "is not a member", "are not members") + ", so consumers there are unknown: approve or remove them (pacto cluster list)"}
	}
	return nil
}

// requirementsUnseen says which direct consumers' requirements Pacto cannot
// read: every revision of them the snapshot holds came from a status an older
// operator wrote.
func requirementsUnseen(snap *fleet.FleetSnapshot, res *impact.Result) []string {
	var out []string
	for _, c := range res.Consumers {
		svc := snap.Services[fleet.NewServiceKeyDomain(c.Domain, c.Service)]
		if !c.Direct || svc == nil || len(c.Unmet) > 0 {
			continue
		}
		why := ""
		for _, rk := range svc.Revisions {
			if why = snap.Revisions[rk].GuaranteesUnseen(); why == "" {
				break
			}
		}
		if why != "" {
			out = append(out, why)
		}
	}
	return out
}

// unresolvedConsumers names the services that declare a dependency on service
// the graph could not resolve to it: the graph resolves a dependency by name
// within the consumer's own domain, so a consumer published elsewhere (or
// declared inline) never shows up as a consumer at all. A consumer Pacto cannot
// place is a consumer it cannot rule out.
func unresolvedConsumers(snap *fleet.FleetSnapshot, service string) []string {
	var out []string
	for _, r := range snap.Relationships {
		msg := string(r.FromService) + " depends on " + service + " through " + r.RequestedRef +
			", which does not resolve to this service in its domain"
		if unresolvedTo(r, service) && !slices.Contains(out, msg) {
			out = append(out, msg)
		}
	}
	return out
}

// unresolvedTo reports whether r is a declared dependency on service the
// graph could not resolve. Dependencies only: an unresolved configuration
// reference to the service already makes the impact answer partial
// (CONFIG_REF_CONSUMERS_UNRESOLVED).
func unresolvedTo(r fleet.Relationship, service string) bool {
	return r.Type == fleet.RelationshipDependency && r.Provenance == fleet.ProvenanceDeclared && !r.Resolved && !r.External && r.To == service
}

func consumerNamesOwners(cs []impact.AffectedConsumer) (names, owners []string) {
	for _, c := range cs {
		names = append(names, c.Service)
		if c.Owner != "" && !slices.Contains(owners, c.Owner) {
			owners = append(owners, c.Owner)
		}
	}
	slices.Sort(owners)
	return names, owners
}

// describeRanges names each consumer with the range it accepts and, for one
// that references the service's policy, that the policy also speaks: a
// policy referrer with no range fails the new policy.
func describeRanges(cs []impact.AffectedConsumer) string {
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		policy := slices.Contains(c.Via, fleet.RelationshipPolicyRef)
		switch {
		case c.Compatibility == contract.CompatibilityUnknown && policy:
			parts = append(parts, c.Service+" ("+contract.RangeLabel(c.Compatibility)+" and references its policy)")
		case c.Compatibility == contract.CompatibilityUnknown:
			parts = append(parts, c.Service+" ("+contract.RangeLabel(c.Compatibility)+")")
		case contract.IsRange(c.Compatibility) && policy:
			parts = append(parts, fmt.Sprintf("%s (accepts %s and references its policy)", c.Service, c.Compatibility))
		case contract.IsRange(c.Compatibility):
			parts = append(parts, fmt.Sprintf("%s (accepts %s)", c.Service, c.Compatibility))
		case policy:
			parts = append(parts, c.Service+" (fails its new policy)")
		default:
			parts = append(parts, c.Service)
		}
	}
	return strings.Join(parts, ", ")
}

// ownersOrAnyone names who may answer, and says plainly when no team is
// declared: then any person may, or nobody but break-glass.
func ownersOrAnyone(owners []string, requireOwnerTeam bool) string {
	switch {
	case len(owners) > 0:
		return strings.Join(owners, ", ")
	case requireOwnerTeam:
		return "nobody. No team is declared and only an owner team may answer, so only break-glass can override. Declare service.owner"
	default:
		return "any person, because no team is declared. Declare service.owner to limit who may answer"
	}
}

// partialLead opens the impact gate's doubt about a partial graph (PartialGraphSaid): what follows names, in plain
// words, each reason it could not check every caller.
const partialLead = "Pacto could not check every caller: "

// limitationWords is each graph limitation the impact gate meets as a reason it could not check every caller, in the
// words a person reads: the ONE record PartialGraphSaid writes and PartialGraphCodes reads back. No phrase holds a comma
// or a semicolon, so a list of them reads back whole. A code it does not name reads as its own words (lower case).
var limitationWords = map[string]string{
	impact.LimitationServiceNotInFleet:              "the fleet records no service of this name in the registry this version was published to so the check could not tie this version to its callers",
	fleet.LimitationClustersUnread:                  "callers in the clusters it could not read are not seen",
	fleet.LimitationSourcePartial:                   "a source of callers answered only in part",
	fleet.LimitationSourceUnavailable:               "a source of callers could not be reached",
	fleet.LimitationSourceStale:                     "a source of callers is out of date",
	fleet.LimitationExternalCatalogMismatch:         "the external catalog lists services the fleet does not match",
	impact.LimitationObservedEvidenceAbsent:         "no calls to it were observed at runtime",
	"PACTO_NOT_RECONCILED":                          "a Pacto object has no reconciled contract yet",
	fleet.LimitationDeclarationUnverified:           "a caller's declaration is not verified",
	fleet.LimitationServiceInferred:                 "a caller is only inferred from what runs",
	fleet.LimitationEdgeSourcePartial:               "a source of calls answered only in part",
	fleet.LimitationUnresolvedDep:                   "a caller names a dependency Pacto could not resolve",
	fleet.LimitationEvidenceMissing:                 "the runtime evidence of some callers is missing",
	fleet.LimitationNoSourcesConfigured:             "no source of callers is configured",
	fleet.LimitationPactoCRDNotInstalled:            "a cluster has no Pacto objects to read",
	fleet.LimitationSourceRecordInvalid:             "a source sent a record Pacto could not read",
	impact.LimitationConfigRefConsumersUnresolved:   "services that reference its configuration without a pinned version may call it",
	impact.LimitationPolicyRefConsumersUnresolved:   "services that reference its policy without a pinned version may call it",
	impact.LimitationDerivedNameConsumersUnresolved: "services that name it without a pinned version may call it",
	impact.LimitationGraphTruncated:                 "the walk of its callers stopped at its bound",
	impact.LimitationConsumerEvidenceStale:          "the evidence of some callers is out of date",
	"PACTOS_UNREADABLE":                             "the Pacto objects could not be read",
}

// PartialGraphSaid is the impact gate's doubt when the graph it judged is partial: "Pacto could not check every
// caller: callers in the clusters it could not read are not seen, a source of callers answered only in part", each
// limitation once, in plain words (limitationWords). The verdict's citation keeps the codes.
func PartialGraphSaid(ls []fleet.Limitation) string {
	return partialLead + strings.Join(PartialGraphReasons(limitationCodes(ls)), ", ")
}

// PartialGraphReasons are the limitation codes of an impact verdict (its citation's "limitations", comma separated)
// as the reasons PartialGraphSaid names, each once and in plain words (limitationWords): what a page lists one per line
// so four causes never read as one run-on sentence (W9 cold approver).
func PartialGraphReasons(codes string) []string {
	var said []string
	for _, c := range strings.Split(codes, ", ") {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		w := limitationWords[c]
		if w == "" {
			w = strings.ToLower(strings.ReplaceAll(c, "_", " "))
		}
		if !slices.Contains(said, w) {
			said = append(said, w)
		}
	}
	return said
}

// PartialGraphCodes are the limitation codes of an impact question whose only doubt is a partial graph (impactGate:
// "Pacto cannot see enough to clear <service> <version>: <PartialGraphSaid>. Accept the unknown?"), read back through
// limitationWords; false when the question asks anything else or names another doubt beside it.
func PartialGraphCodes(question string) ([]string, bool) {
	rest, ok := strings.CutPrefix(question, "Pacto cannot see enough to clear ")
	if !ok {
		return nil, false
	}
	if _, rest, ok = strings.Cut(rest, ": "); !ok {
		return nil, false
	}
	msg, _, ok := strings.Cut(rest, ". Accept the unknown?")
	list, lead := strings.CutPrefix(msg, partialLead)
	if !ok || !lead || strings.Contains(list, "; ") {
		return nil, false
	}
	var codes []string
	for _, w := range strings.Split(list, ", ") {
		code := strings.ToUpper(strings.ReplaceAll(w, " ", "_"))
		for c, said := range limitationWords {
			if said == w {
				code = c
			}
		}
		codes = append(codes, code)
	}
	return codes, true
}

func limitationCodes(ls []fleet.Limitation) string {
	var codes []string
	for _, l := range ls {
		if !slices.Contains(codes, l.Code) {
			codes = append(codes, l.Code)
		}
	}
	if len(codes) == 0 {
		return "a source is not available"
	}
	return strings.Join(codes, ", ")
}

// classWords names a diff classification in plain words for a message; the
// citation keeps the code.
func classWords(c string) string {
	switch c {
	case diff.NonBreaking.String():
		return "Non-breaking"
	case diff.PotentialBreaking.String():
		return "May break"
	case diff.Breaking.String():
		return "Breaking"
	}
	return c
}

// countText is countOf for a count a citation keeps as text; empty reads 0.
func countText(n, noun string) string {
	i, err := strconv.Atoi(n)
	if err != nil {
		return cmp.Or(n, "0") + " " + noun + "s"
	}
	return words.Count(i, noun, noun+"s")
}

// short trims a digest for messages.
// RevisionWord names p's revision in a person's question: the version its
// contract declares, never the digest (unified audit RC22: a digest stays
// behind Code); "this revision" when no contract names one.
func RevisionWord(p *Plan) string { return cmp.Or(p.ToVersion, "this revision") }

func short(d string) string {
	if d == "" {
		return "(none)"
	}
	return digest.Short(d)
}

// StillPasses reports whether an approval given on prev still covers cur:
// every gate that passed still passes (a Pass that comes back empty is Unknown,
// and Unknown never passes), and cur asks for nothing the approval did not
// answer: it is routed to no team and names no consumer the approval was not
// asked about, and the impact gate is unknown for the reason the person saw.
func StillPasses(prev, cur Plan) bool {
	for _, v := range prev.Verdicts {
		if v.Result != Pass {
			continue
		}
		if !slices.ContainsFunc(cur.Verdicts, func(c Verdict) bool { return c.Gate == v.Gate && c.Result == Pass }) {
			return false
		}
	}
	if !cur.Floor.Human {
		return true
	}
	if !subset(cur.Floor.Owners, prev.Floor.Owners) || !subset(cur.Floor.Consumers, prev.Floor.Consumers) {
		return false
	}
	// ponytail: only the impact gate's message is compared, as it lists what
	// Pacto cannot see; other gates' Unknown messages carry error text that
	// changes from one read to the next.
	for _, v := range cur.Verdicts {
		if v.Gate == GateImpact && v.Result == Unknown &&
			!slices.ContainsFunc(prev.Verdicts, func(p Verdict) bool {
				return p.Gate == v.Gate && p.Result == v.Result && p.Message == v.Message
			}) {
			return false
		}
	}
	return cur.Floor.Decision == prev.Floor.Decision || prev.Floor.Decision == Approve
}

// subset reports whether every element of a is in b.
func subset(a, b []string) bool {
	return !slices.ContainsFunc(a, func(x string) bool { return !slices.Contains(b, x) })
}
