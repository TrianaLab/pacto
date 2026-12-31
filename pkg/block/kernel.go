package block

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Scratch starts a block from nothing: Dir is the folder a person wrote,
// or, with no folder, Interfaces are the interfaces the new service
// exposes, each with only its port and protocol.
type Scratch struct {
	Dir        string            `json:"dir,omitempty"`
	Interfaces []InlineInterface `json:"interfaces,omitempty"`
	// Domain is the business domain a new service starts in, "" for none.
	Domain string `json:"domain,omitempty"`
}

// InlineInterface is one interface a new service or an external system
// exposes, named with only its port and protocol (http or grpc): the draft
// writes a blank spec for it.
type InlineInterface struct {
	Name     string `json:"name"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
}

// WrapSource is a workload that already runs, as the caller read it, and
// the values a person chose to expose: a Helm release (Kind "helm": Chart,
// ChartVersion, Repository, Values) or plain objects (Kind "objects").
type WrapSource struct {
	Kind         string           `json:"kind"`
	Name         string           `json:"name,omitempty"`
	Namespace    string           `json:"namespace,omitempty"`
	Chart        string           `json:"chart,omitempty"`
	ChartVersion string           `json:"chartVersion,omitempty"`
	Repository   string           `json:"repository,omitempty"`
	Values       map[string]any   `json:"values,omitempty"`
	Objects      []map[string]any `json:"objects,omitempty"`
	Choices      []WrapChoice     `json:"choices,omitempty"`
}

// WrapChoice is one running value a person exposes as a parameter: its
// dotted path, its tier, its bounds and whether it is sensitive.
type WrapChoice struct {
	Path      string   `json:"path"`
	Tier      string   `json:"tier,omitempty"`
	Minimum   *float64 `json:"minimum,omitempty"`
	Maximum   *float64 `json:"maximum,omitempty"`
	Enum      []any    `json:"enum,omitempty"`
	Sensitive bool     `json:"sensitive,omitempty"`
}

// ExternalRef is an external system a service block claims: its identity,
// the offering it is meant to join and the interfaces it exposes.
type ExternalRef struct {
	Identity   string            `json:"identity"`
	Offering   string            `json:"offering,omitempty"`
	Interfaces []InlineInterface `json:"interfaces,omitempty"`
}

// Start is where a block's first draft comes from; exactly one is set.
type Start struct {
	Scratch       *Scratch     `json:"scratch,omitempty"`
	Workload      *string      `json:"workload,omitempty"`
	Inferred      *Ref         `json:"inferred,omitempty"`
	Wrap          *WrapSource  `json:"wrap,omitempty"`
	GoldenPath    *Ref         `json:"goldenPath,omitempty"`
	Catalog       *Ref         `json:"catalog,omitempty"`
	Import        *Ref         `json:"import,omitempty"`
	External      *ExternalRef `json:"external,omitempty"`
	UpgradeOrigin *Ref         `json:"upgradeOrigin,omitempty"`
	Revision      *Ref         `json:"revision,omitempty"`
	// AdoptLive starts the draft from the running values of what the kind
	// declares (its live settings), for a kind whose row says Live.
	AdoptLive bool `json:"adoptLive,omitempty"`
	// Skeleton is the language a golden-path start creates the service
	// in, among the path's skeletons; empty picks the only one.
	Skeleton string `json:"skeleton,omitempty"`
	// Variables are the values of the golden path's template variables a
	// golden-path start renders, checked against its variables schema.
	Variables map[string]any `json:"variables,omitempty"`
	// Without are the offerings the golden path requests that a
	// golden-path start leaves out of the service it creates.
	Without []string `json:"without,omitempty"`
}

// Name is the start's name as the CLI types it (workload, golden-path),
// "" for none.
func (s *Start) Name() string {
	if s == nil {
		return ""
	}
	for _, n := range []struct {
		name string
		set  bool
	}{{"scratch", s.Scratch != nil}, {"workload", s.Workload != nil}, {"inferred", s.Inferred != nil}, {"wrap", s.Wrap != nil},
		{"golden-path", s.GoldenPath != nil}, {"catalog", s.Catalog != nil}, {"import", s.Import != nil}, {"external", s.External != nil},
		{"upgrade-origin", s.UpgradeOrigin != nil}, {"revision", s.Revision != nil}, {"adopt-live", s.AdoptLive}} {
		if n.set {
			return n.name
		}
	}
	return ""
}

// Action is what a change does to its block.
type Action string

// The actions; the zero value is an edit. A create is an edit that makes a
// new block: a kind whose planner tells a new instance from the next
// version of one (a data source) refuses a create whose name is held.
const (
	ActionCreate Action = "create"
	ActionEdit   Action = "edit"
	ActionDelete Action = "delete"
	ActionRetire Action = "retire"
)

// AcceptRange is one dependency range a service accepts: Field names the
// dependency (every proposed range when empty) and Range the range when it
// differs from the proposed one.
type AcceptRange struct {
	Field string `json:"field,omitempty"`
	Range string `json:"range,omitempty"`
}

// AcceptVulnerability is one vulnerability a service owner accepts for
// the service's newest published version: its id, the last day it is
// accepted (YYYY-MM-DD) and why. Withdraw ends the exception the version
// holds for the id instead, with no until: the newest record wins.
type AcceptVulnerability struct {
	ID       string `json:"id"`
	Until    string `json:"until,omitempty"`
	Reason   string `json:"reason"`
	Withdraw bool   `json:"withdraw,omitempty"`
}

// Edit is a change to a block's values: once and per environment, against
// the parameters of Block (the block they fill, such as the offering a
// service consumes), the ranges or the vulnerability it accepts and an
// overlay.
type Edit struct {
	Values       map[string]any            `json:"values,omitempty"`
	Environments map[string]map[string]any `json:"environments,omitempty"`
	Accept       []AcceptRange             `json:"accept,omitempty"`
	Overlay      []byte                    `json:"overlay,omitempty"`
	Block        *Ref                      `json:"block,omitempty"`
	// Set sets fields of the kind's document by dotted path (a ladder's
	// environments.<env>.offerings), each path one the kind's row lists in
	// EditPaths; Reset drops the keys back to their defaults, for a kind
	// whose row says Live.
	Set   map[string]any `json:"set,omitempty"`
	Reset []string       `json:"reset,omitempty"`
	// Vulnerability is an accept edit's exception for one vulnerability.
	Vulnerability *AcceptVulnerability `json:"vulnerability,omitempty"`
}

// Change is one change to a block: its kind and name, the registry it is
// published under, the version and owner a person sets, where its draft
// starts or what edit it makes, for whom an agent runs it and the surface
// that drew it.
// Its JSON keys are camelCase, as every other answer's (unified audit
// U53); a plan file saved with Go-cased keys still reads, since JSON keys
// match without regard to case.
type Change struct {
	Kind       Kind   `json:"kind"`
	Name       string `json:"name,omitempty"`
	Registry   string `json:"registry,omitempty"`
	Version    string `json:"version,omitempty"`
	Owner      string `json:"owner,omitempty"`
	Action     Action `json:"action,omitempty"`
	Start      *Start `json:"start,omitempty"`
	Edit       *Edit  `json:"edit,omitempty"`
	OnBehalfOf string `json:"onBehalfOf,omitempty"`
	// Scopes, on an applier source, is the scopes a form offers it: the
	// plan answers which another applier holds and the first free one
	// (ScopesOf), from the instances it judges overlap against.
	Scopes *ScopeQuery `json:"scopes,omitempty"`
	// Origin is the surface that drew the change, OriginCanvas or "": an
	// environment a canvas ladder change adds denies by default.
	Origin string `json:"origin,omitempty"`
	// AvailableIn, on an offering, is the environments the platform map
	// change published in the same set offers it in: its plan then never
	// notes OfferingAvailableNowhere.
	AvailableIn []string `json:"availableIn,omitempty"`
	// Preview, on a service edit or a new service, is the preview the
	// revision runs in: it publishes as a prerelease of that preview
	// (PreviewVersion), with the preview's environment its edit adds.
	Preview string `json:"preview,omitempty"`
	// repo is the repository the change's block lives at, read once
	// through Options.Repository when the kernel plans it (unified audit
	// RC95): every head, base, draft and test of the plan reads it.
	repo string
}

// OriginCanvas is the Origin of a change the dashboard's canvas drew.
const OriginCanvas = "canvas"

// Affected is one consumer a change reaches and why.
type Affected struct {
	Service string `json:"service" doc:"The consumer the change reaches"`
	Why     string `json:"why" doc:"Why it reaches it and what happens to it"`
}

// GateResult is one gate's verdict on a plan and the code it cites.
type GateResult struct {
	Gate, Verdict string
	Code          refusal.Code
}

// Plan is what a change would publish, decided without writing: the exact
// declarations, their grading, who they reach, the gates, the codes that
// need a person, the intent digest that names exactly this plan, the head
// of the block's repository and the facts it was planned from, and the
// refusals that stop it.
type Plan struct {
	Kind         Kind
	Name         string
	Change       Change
	Declarations []byte
	// Files are the draft's other files, by path, when it writes more than
	// its declarations (a wrapped workload's schema and composition), and
	// Params the parameter schema it drafts, nil when it drafts none.
	Files map[string][]byte
	// Content is what the artifact carries beyond its declarations and
	// files when the planner writes more than it drafts (a folder's whole
	// bundle on pacto push and pacto publish): the secret scan reads it,
	// nothing else does.
	Content     map[string][]byte
	Params      schemax.Doc
	Diff        diff.Result
	Impact      []Affected
	Gates       []GateResult
	NeedsPerson []refusal.Code
	// Notes are the rules the check could not judge, by field: why each
	// NeedsPerson code from the check is there.
	Notes []Note
	// Prerequisites are what a service plan's blocks need that Pacto does
	// not make (pkg/prereq), each with every field a person reads; each is
	// a note too.
	Prerequisites []prereq.Finding
	// Resolves are the published head's prerequisites, by the same rule
	// over the same environments, that this plan no longer has: what the
	// change resolves, the one source of every "resolved by this change".
	Resolves []prereq.Finding
	// Destroys are the data stores a removal of a service deletes: each
	// configuration of its published head that claims a stateful offering,
	// with the offering. The one source of what a removal's Review says it
	// deletes.
	Destroys     []Destroyed
	IntentDigest string
	// BaseDigest is the head digest of the block's repository at plan time
	// ("" for a new block); IntentDigest binds it, and publish compares it.
	BaseDigest string
	// FactsDigest is the digest of the facts the plan was decided from
	// (what uses a removed block, the installation facts an edit's values
	// were checked against), "" when it read none; IntentDigest binds it,
	// and publish compares it.
	FactsDigest string
	// Render is the objects the draft writes at its defaults, every secret
	// value scrubbed; nil with no renderer. A planner that knows the
	// objects itself (a placement's namespace and limits) sets them.
	Render   []Object
	Refusals []refusal.Refusal
	// RemoveParts, set when the plan drops a head no use needs, proposes
	// the parts only it used (removedHeads); nil for none.
	RemoveParts *PartRemoval
	// Parts are, on a service plan, the parts of each head (PartsOf), by
	// head, sorted; Slots the required needs its configurations leave
	// unset, each with the call that fills it.
	Parts map[string][]string
	Slots []EmptySlot
	// Admits are, on a service plan, the allow-list entries it adds to
	// what its published head admits (planAdmits), sorted.
	Admits []Admit
	// Says are, on a service plan, what it does in plain sentences
	// (planSays): what a Review states, from the plan alone.
	Says []string
	// Estimate is the monthly estimate the budget rule judged an edit by,
	// nil with no budget: every surface shows the same numbers.
	Estimate *Estimate `json:"estimate,omitempty"`
	// Detail is the planner's own plan when it says more than the
	// declarations (an adoption's source switch and objects diff), which
	// every surface answers whole; nil for none.
	Detail any
	// Covers are the revisions (by version) a vulnerability exception's
	// record covers, set by its planner: the one scope its review, its
	// record and its Audit log entry name (R16-09); nil for any other plan.
	Covers []string
	// plannerIntent is the planner's own intent digest, before the kernel
	// bound the head and facts to it.
	plannerIntent string
}

// Grade is how p's declarations grade against the head of the block's
// repository (BREAKING, POTENTIAL_BREAKING or NON_BREAKING), "" when the
// planner graded nothing.
func (p Plan) Grade() string {
	if len(p.Diff.Changes) == 0 {
		return ""
	}
	return p.Diff.Classification.String()
}

// GradeWhy is why the plan grades as Grade says: each change classified
// as the plan is, as <path>: <reason>, each once and at most three, so a grade is never
// given with no reason (cold test r13 M15).
func (p Plan) GradeWhy() []string {
	var out []string
	for _, c := range p.Diff.Changes {
		why := c.Path + ": " + cmp.Or(c.Reason, c.Type.String()+gradeReason[c.Classification])
		if c.Classification == p.Diff.Classification && len(out) < 3 && !slices.Contains(out, why) {
			out = append(out, why)
		}
	}
	return out
}

// gradeReason is why a change the classifier gave no reason of its own
// grades as it does, so a grade never reads as a bare "added" (unified
// audit R4-37: a defaulted field graded POTENTIAL_BREAKING with no reason).
var gradeReason = map[diff.Classification]string{
	diff.Breaking:          ", which breaks a consumer that relies on what it was",
	diff.PotentialBreaking: ", which Pacto cannot prove leaves every consumer working, so a person reviews who uses it",
	diff.NonBreaking:       ", which no consumer relies on",
}

// Approval is who publishes a plan: a person signs, an agent writes a
// draft on behalf of OnBehalfOf that a person accepts. ChangeSet, when
// set, groups the publish with the others of one action (a canvas publish
// of several blocks) in the audit records the surfaces write.
type Approval struct {
	Agent      bool
	OnBehalfOf string
	ChangeSet  string
}

// Signer is who signs a publish, as Options.Signer reads it from the
// caller before anything is written.
type Signer string

// The signers Decide tells apart.
const (
	// SignerPerson is a person's interactive login: their approval stands.
	SignerPerson Signer = "person"
	// SignerKey is a key: it names no person, so what it signs is an
	// agent's draft, written for the person the agent names (OnBehalfOf).
	SignerKey Signer = "key"
	// SignerToken is an ambient OIDC token (a CI workflow): it names no
	// person either, so what it signs is a draft, and it acts for no one.
	SignerToken Signer = "token"
	// SignerNone is no signer at all.
	SignerNone Signer = "none"
	// SignerRelease is an identity the organization publishes with: a
	// release pipeline writing what it owns (pacto push and pacto publish
	// of a service's folder, the installation's starter import) or a key
	// the installation trusts as a publisher of the block's kind
	// (blocks.publishers). Its approval stands, but it names no person, so
	// a plan that needs one is still held.
	SignerRelease Signer = "release"
)

// Decision is what Decide answers: the approval every planner writes
// under, and whether the plan is held for a person (nothing is written but
// a pending draft).
type Decision struct {
	Approval Approval
	Held     bool
}

// Decide is the one gate every publish passes before any registry write
// (Kernel.Publish calls it for every surface: pacto block publish and
// preview, pacto_block_publish, the dashboard, pacto block starter): a key
// or no signer names no person, so its publish is an agent's draft
// whatever the flags; and an agent's draft of a plan that needs a person
// (needsPerson, the codes of the plan planned again now) is held, never
// published (unified audit R12-13).
func Decide(s Signer, a Approval, needsPerson []refusal.Code) Decision {
	if s == SignerKey || s == SignerToken || s == SignerNone || s == SignerRelease && len(needsPerson) > 0 {
		a.Agent = true
	}
	return Decision{Approval: a, Held: a.Agent && len(needsPerson) > 0}
}

// HeldForPerson is what Publish answers an agent's publish of a plan only
// a person publishes (its NeedsPerson): nothing is written, and the
// surface keeps Plan as a pending draft for a person to publish.
type HeldForPerson struct{ Plan Plan }

func (h *HeldForPerson) Error() string { return h.Unwrap().Error() }

// Unwrap is the hold as the refusal of the plan's first needs-person code,
// so a surface that reads codes reads why nothing was written.
func (h *HeldForPerson) Unwrap() error {
	code := h.Plan.NeedsPerson[0]
	if e, ok := refusal.Lookup(code); !ok || e.Family == refusal.FamilyInfo {
		code = refusal.SettingNeedsPerson
	}
	return refusal.New(code, "plan", "nothing was written: only a person publishes this plan ("+string(h.Plan.NeedsPerson[0])+"), so it waits as a pending draft for a person")
}

// Planner plans and publishes the changes of one kind.
type Planner interface {
	Plan(ctx context.Context, c Change) (Plan, error)
	Publish(ctx context.Context, p Plan, a Approval) (Ref, error)
}

// ErrNotFound is what a Resolver's Resolve wraps when the registry answered
// that the reference it was asked for does not exist; any other failure is
// a read that did not happen.
var ErrNotFound = errors.New("the registry holds no such reference")

// Resolver reads published blocks: one by its pinned reference (an error
// wrapping ErrNotFound when the registry answers it is missing), a page of
// those a registry lists, the digest of a repository's newest version (""
// when the repository holds none) and the pinned reference of the newest
// version before r's (no digest when there is none).
type Resolver interface {
	Resolve(ctx context.Context, r Ref) (Block, error)
	List(ctx context.Context, q ListQuery) (ListPage, error)
	Head(ctx context.Context, repo string) (digest string, err error)
	Previous(ctx context.Context, r Ref) (Ref, error)
}

// Options are a kernel's planners, its registry, how it reads the
// installation facts (nil reads none), who uses a block of a kind in the
// caller's view (nil reads none, so nothing is deleted or retired; hidden
// uses are counted, never named), and the ports that render, dry-run and
// start a sandbox instance of a block: a nil port leaves the checks that
// need it not run, never passed.
type Options struct {
	Planners map[Kind]Planner
	Registry Resolver
	Facts    func(context.Context) Facts
	Uses     func(ctx context.Context, kind Kind, r Ref) ([]Use, error)
	// Runs reads the environments the service published at repo runs in
	// (its Stages, or its targets); nil, or none read, judges no route
	// against where its gateway runs.
	Runs func(ctx context.Context, repo string) []string
	// Running reads the environments a target reports the service published
	// at repo running in, apart from Runs where its Stages place it: a shared
	// gateway a route goes through is read with both, as the fleet's
	// prerequisites read it (fleet.Query.Prerequisites: Running from targets,
	// Delivered from Stages), so the plan and the service page say one
	// finding. nil reads Runs for both.
	Running func(ctx context.Context, repo string) []string
	// SignedHead is the digest of the newest revision of the service
	// published at repo whose publisher signature verified, as delivery
	// reads it (fleet.Query.SignedRevision): a use reads its provider's
	// allow list, and its consumer's business domain, only from there.
	// judged says Pacto read a signature verdict for one of its revisions,
	// so "" with judged is a service none of whose revisions verified. nil
	// reads the repository's head as it is (a kernel with no fleet view).
	SignedHead func(ctx context.Context, repo string) (digest string, judged bool)
	// Availability reads the platform map: the offerings each environment
	// of each ladder offers.
	Availability func(context.Context) (Availability, error)
	Renderer     Renderer
	Applier      Applier
	// Render renders a block's fixtures against its committed golden for
	// suite check 9; nil leaves the check not run (see [RenderFunc]).
	Render RenderFunc
	// Sandbox starts a test's sandbox instance; internal/app proposes it as
	// a provision operation carrying the sandbox (512-S7c).
	Sandbox Sandbox
	// Live runs an adapter's live leg with the caller's kube credentials;
	// nil runs none, so a live test is LiveTestNeedsLocalCredentials.
	Live func(ctx context.Context, b Block, t LiveTest) (*adapterkit.LiveReport, error)
	// Inventory lists the objects Pacto touches; nil answers a partial
	// empty page (unknown, never "touches nothing").
	Inventory Inventory
	// ProducerSchema reads a producer's schema at the exact package its
	// declaration pins, from the member t.Cluster names first; nil reads
	// none, so a packaged producer's schema is unknown.
	ProducerSchema func(ctx context.Context, d producer.Doc, t Target) (producer.Schema, error)
	// Installation reads the live installation facts the install detail
	// needs (Producers, Profile) where Facts carries none; nil reads none.
	// Only the install detail reads it, so no plan's intent depends on live
	// cluster state.
	Installation func(context.Context) Facts
	// Catalogs reads the catalogs the installation lists (blocks.catalogs);
	// nil reads none, so a catalog listing is partial.
	Catalogs Catalogs
	// AdapterProofs reads the conformance proofs attached to the adapter
	// ref names under the installation's trust (D14); nil reads none, so
	// an implementing offering's plan leaves each adapter's conformance to
	// a person.
	AdapterProofs func(ctx context.Context, ref string) adapterkit.Proofs
	// Signer reads who signs a publish of kind from its context (Decide);
	// nil is a person, so the caller's approval stands.
	Signer func(ctx context.Context, kind Kind) Signer
	// Repository is the repository the block c names lives at, as the
	// organization index lists it (an adapter under adapters/<interface>/);
	// nil, or "", is <registry>/<name>. Plan, test, head and base all read
	// it (unified audit RC95), so a test grades the plan against the
	// version the index lists.
	Repository func(ctx context.Context, c Change) string
}

// ListQuery asks for one page of a registry's blocks of Kind (every kind
// when empty), in State and from Source, only the offerings the caller may
// consume when Consumable, from Cursor, at most Limit. Source is where the
// blocks are listed from: this installation's organization index ("" or
// SourceInstallation) or the catalogs the installation reads
// (SourceCatalogs). Touched asks instead for the objects Pacto touches
// (Kernel.Touched), only those of Relation when set.
type ListQuery struct {
	Kind       Kind
	Registry   string
	State      State
	Source     ListSource
	Consumable bool
	Cursor     string
	Limit      int
	Touched    bool
	Relation   Relation
	// Visible is the bundle repositories a caller with a view may see (nil:
	// a caller with no view, which sees every block). Such a caller lists
	// only a registry that holds one of them, and a registry reads no entry
	// outside them, so a shared host never reads an index or a bundle
	// elsewhere for it. A catalog listing lists only the catalogs whose
	// repository it holds, and names the others in its limitations.
	Visible map[string]bool
	// Q keeps the blocks, or touched objects, whose name holds it, ignoring
	// case.
	Q string
	// Environment and Installation narrow the touched objects to one
	// environment (its environment label) and one installation.
	Environment, Installation string
}

// touchedOnly refuses a block listing that names an environment or an
// installation: those narrow the objects Pacto touches.
func touchedOnly(q ListQuery) *refusal.Refusal {
	const why = "environment and installation narrow the objects Pacto touches: list them with touched"
	switch {
	case q.Environment != "":
		return refusal.New(refusal.ArgumentInvalid, "environment", why)
	case q.Installation != "":
		return refusal.New(refusal.ArgumentInvalid, "installation", why)
	}
	return nil
}

// named is whether name holds q's text, ignoring case.
func (q ListQuery) named(name string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(q.Q))
}

// Named is named for a lister that filters an entry by its name before it
// reads the block (unified audit U51).
func (q ListQuery) Named(name string) bool { return q.named(name) }

// Sees reports whether q's caller may see a block of repo.
func (q ListQuery) Sees(repo string) bool { return q.Visible == nil || q.Visible[repo] }

// CatalogKinds are the kinds a caller with a view reads in the registry it
// lists, whatever repository holds them: what the platform offers to
// consume, which the fleet shows that caller too (pacto_fleet_entities
// lists the offerings). Every other kind stays in the view of the services
// it comes from.
var CatalogKinds = []Kind{KindOffering, KindGoldenPath, KindEnvironmentOffering, KindInterface, KindAdapter}

// Shared reports whether repo sits under q's registry, where a caller with
// a view reads the blocks of the catalog kinds (SeesBlock).
func (q ListQuery) Shared(repo string) bool {
	reg := strings.TrimSuffix(contract.TrimOCIScheme(q.Registry), "/")
	return reg != "" && strings.HasPrefix(repo, reg+"/")
}

// SeesBlock reports whether q's caller may see b: a block of a repository
// in its view, or one of the catalog kinds under q's registry.
func (q ListQuery) SeesBlock(b Block) bool {
	return q.Sees(b.Ref.Repo) || q.Shared(b.Ref.Repo) && slices.Contains(CatalogKinds, b.Kind)
}

// Visible reports whether q's caller may see the block r pins: one of a
// repository in q's view, a kind's own document (no one's block) or, read to
// learn its kind, one of the catalog kinds under q's registry (SeesBlock).
// One that cannot be read is not seen. Every surface that refuses a hidden
// block as a missing one asks this, so a block a listing shows is one they
// read and plan.
func (k *Kernel) Visible(ctx context.Context, q ListQuery, r Ref) bool {
	if q.Sees(r.Repo) || KindSchemaRef(r) != nil {
		return true
	}
	if !q.Shared(r.Repo) {
		return false
	}
	b, _, err := k.Get(ctx, r)
	return err == nil && q.SeesBlock(b)
}

// State is how far a listed block got: built (a published version), draft
// (written for a person to accept) or inferred (read from what runs).
type State string

const (
	StateBuilt    State = "built"
	StateDraft    State = "draft"
	StateInferred State = "inferred"
)

// States are the states in the order surfaces list them.
var States = []State{StateBuilt, StateDraft, StateInferred}

// ListSource is where a listed block comes from: this installation's
// registry or the catalogs it imports from.
type ListSource string

const (
	SourceInstallation ListSource = "installation"
	SourceCatalogs     ListSource = "catalogs"
)

// ListPage is one page of blocks, the cursor of the next ("" at the end)
// and why the page may miss blocks ("" when the listing was read whole).
// A catalog listing also says when it was read (RFC 3339) and, per
// catalog, what it left out and why.
type ListPage struct {
	Blocks      []Block
	Next        string
	Partial     string
	AsOf        string
	Limitations []string
	// Hidden counts the blocks of the page the caller's view hides, never
	// naming them.
	Hidden int
}

// SetupIndex names the providers a block has setup steps for
// (docs/setup/<provider>.md).
type SetupIndex struct{ Providers []string }

// MaxListPage is the most blocks one page holds, and the page size when a
// query sets none.
const MaxListPage = 50

// Kernel is the one door every block goes through: it plans, publishes,
// resolves, lists, reads and tests the blocks of every registered kind.
type Kernel struct {
	o       Options
	mu      sync.Mutex
	schemas map[schemaKey]schemaEntry
	order   []schemaKey
}

// NewKernel is a kernel over o.
func NewKernel(o Options) *Kernel { return &Kernel{o: o} }

// planner is kind's planner and row; a kind with no row or no planner is
// ArgumentInvalid, naming the kinds that have both. A pending row has no
// planner: none plans it, even one registered for it.
func (k *Kernel) planner(kind Kind) (Planner, KindSpec, error) {
	var names []string
	for _, s := range Kinds() {
		p, ok := k.o.Planners[s.Kind]
		ok = ok && s.Pending == ""
		if ok && s.Kind == kind {
			return p, s, nil
		}
		if ok {
			names = append(names, string(s.Kind))
		}
	}
	msg := "no planner is registered for kind " + string(kind) + "; registered: " + strings.Join(names, ", ")
	if hint := kindHints[kind]; hint != "" {
		msg += "; " + hint
	}
	var closest string
	sits := func(n string) bool { return kind != "" && strings.Contains(n, string(kind)) }
	if i := slices.IndexFunc(names, sits); i >= 0 {
		closest = names[i]
	}
	return nil, KindSpec{}, refusal.New(refusal.ArgumentInvalid, "kind", msg).WithClosest(closest)
}

// kindHints say where a change an agent names by a kind that is no kind is
// planned instead.
var kindHints = map[Kind]string{
	"environment": "a service's environment is a field of the service: plan kind service with edit add_environments; " +
		"an environment the platform offers is kind environment-offering",
}

// plannerFor is the planner and row of c's kind, refusing a change whose
// shape the row does not take (shapeOf).
func (k *Kernel) plannerFor(c Change) (Planner, KindSpec, error) {
	pl, spec, err := k.planner(c.Kind)
	if err == nil {
		if r := shapeOf(spec, c); r != nil {
			return pl, spec, r
		}
	}
	return pl, spec, err
}

// PlanChange plans c: the kind's person rule names the codes that need a
// person, the edit's values are checked against the block they fill, then
// the kind's planner drafts the declarations and the intent. A refused
// change returns the plan with its refusals and the first as the error. A
// kind whose schema cannot be read refuses every edit. A name no contract
// carries is NameInvalid and a new block whose repository holds another
// block NameTaken; an offering names what produces it.
// Deleting or retiring is refused with the kind's in-use code while
// anything uses the block, or while nothing can tell (in use unknown is
// never "not in use"); an overlay is refused unless the change imports a
// block, the only block an overlay narrows.
// The plan binds the head of the block's repository into its intent
// digest, which Publish compares.
func (k *Kernel) PlanChange(ctx context.Context, c Change) (Plan, error) {
	p, err := k.planChange(ctx, c)
	corrected(c, &p, err)
	for i := range p.Refusals {
		p.Refusals[i] = p.Refusals[i].Redacted() // no echoed argument reads as a credential (unified audit RC61)
	}
	if r, ok := refusal.As(err); ok {
		*r = r.Redacted()
	}
	p.Notes = withPersonNotes(p.NeedsPerson, p.Notes, p.Detail)
	for i, n := range p.Notes {
		p.Notes[i] = Readable(n) // every note, refused plan or not, reads the same on every surface
	}
	p.Notes = uniqueNotes(p.Notes)
	if r, ok := refusal.As(err); ok && len(p.Refusals) == 0 {
		p.Refusals = []refusal.Refusal{*r} // every refused plan carries its refusal, so every surface gates on one field (RC80)
	}
	if len(p.Refusals) > 0 || err != nil {
		// A refused plan is nothing to publish, so it carries no intent
		// digest a publish could name (cold test r13 B2).
		p.IntentDigest, p.plannerIntent = "", ""
		// nothing to publish, so the echo of the change repeats no credential (unified audit RC61)
		p.Change = p.Change.Redacted()
	}
	return p, err
}

// uniqueNotes is notes with each (code, field) once, the first kept: pacto
// block plan prints and Review lists one plan's notes, so neither repeats a
// finding (#706 B2). A note with no code is told apart by its words.
func uniqueNotes(notes []Note) []Note {
	seen := map[[3]string]bool{}
	return slices.DeleteFunc(notes, func(n Note) bool {
		k := [3]string{string(n.Code), n.Path}
		if n.Code == "" {
			k[2] = n.Message
		}
		if seen[k] {
			return true
		}
		seen[k] = true
		return false
	})
}

// withPersonNotes is notes with one note for every code of needsPerson
// that none of them names, in the catalog's words: a plan never says a
// person decides with no note saying why, whichever planner asked (unified
// audit R4-37: SettingNeedsPerson cited notes the plan did not carry).
func withPersonNotes(needsPerson []refusal.Code, notes []Note, detail any) []Note {
	// a document plan names the paths only a person changes (detail.needsPerson)
	var doc struct {
		NeedsPerson []string `json:"needsPerson"`
	}
	if raw, err := json.Marshal(detail); err == nil {
		_ = json.Unmarshal(raw, &doc) //nolint:errcheck // a detail with no such list names no path
	}
	for _, code := range needsPerson {
		if slices.ContainsFunc(notes, func(n Note) bool { return n.Code == code }) {
			continue
		}
		e, _ := refusal.Lookup(code)
		n := Note{Code: code, Message: e.Meaning, Next: e.Next}
		if len(doc.NeedsPerson) > 0 {
			n.Path, n.Message = doc.NeedsPerson[0], "only a person changes "+FieldsSaid(doc.NeedsPerson)
		}
		notes = append(notes, n)
	}
	for i, n := range notes {
		// every note of a code only a person clears names the one command
		// the person publishes the plan with, as the plan's next step does
		// (unified audit R5-35)
		if e, _ := refusal.Lookup(n.Code); e.Person && slices.Contains(needsPerson, n.Code) && n.Command == "" && !strings.HasPrefix(n.Next, "pacto ") {
			action, _, _ := strings.Cut(e.Next, ": "+refusal.PersonPublishCommand)
			notes[i].Next, notes[i].Command = action, refusal.PersonPublishCommand
		}
	}
	return notes
}

func (k *Kernel) planChange(ctx context.Context, c Change) (Plan, error) {
	c = withOCIRefs(c)
	if k.o.Repository != nil {
		c.repo = k.o.Repository(ctx, c) // "" keeps repoOf
	}
	pl, spec, err := k.plannerFor(c)
	if err != nil {
		return k.unplannedInUse(ctx, c, err)
	}
	p := k.precheck(ctx, spec, c)
	if removes(c) && c.Kind == KindService {
		// what the removal deletes is said whether or not it is refused: the Review states it from the plan alone
		p.Destroys = k.destroys(ctx, p)
	}
	if len(p.Refusals) > 0 {
		p.NeedsPerson = anypath.Unique(p.NeedsPerson)
		return p, &p.Refusals[0]
	}
	planned, err := pl.Plan(ctx, c)
	planned.Kind, planned.Change, planned.Name = c.Kind, c, cmp.Or(planned.Name, c.Name)
	if err == nil && c.Preview != "" {
		err = previewsCatalog(planned, "name")
	}
	planned.NeedsPerson = anypath.Unique(append(slices.Clone(p.NeedsPerson), planned.NeedsPerson...)) // the planner adds, never drops
	planned.Notes = append(p.Notes, planned.Notes...)
	planned.Estimate = p.Estimate
	if err != nil {
		return planned, err
	}
	if !removes(c) {
		if refused := k.scanPlan(&planned); len(refused) > 0 {
			return secretRefused(planned, refused), &refused[0]
		}
	}
	planned.Destroys = k.plannedDestroys(ctx, planned, p.Destroys)
	k.producerImpact(ctx, &planned)
	k.consumersMoved(ctx, &planned)
	k.adaptersFollow(ctx, &planned)
	if !removes(c) {
		if refused := k.checkPlanned(ctx, spec, &planned); len(refused) > 0 {
			return planned, &refused[0]
		}
	}
	return planned, k.seal(ctx, spec, &planned)
}

// plannedDestroys is what the planned change deletes: the precheck's
// destroys, or for a service removal named under no registry (which reads
// no head) what the contract its planner answers deletes.
func (k *Kernel) plannedDestroys(ctx context.Context, planned Plan, destroys []Destroyed) []Destroyed {
	if removes(planned.Change) && planned.Change.Kind == KindService && len(destroys) == 0 && len(planned.Declarations) > 0 {
		return k.destroysOf(ctx, declaredContract(planned), planFS(planned))
	}
	return destroys
}

// precheck is the plan of c before its planner runs: what a removal still in
// use, a stray overlay, an invalid name or the edit's checks refuse, and the
// rules a person decides.
func (k *Kernel) precheck(ctx context.Context, spec KindSpec, c Change) Plan {
	p := Plan{Kind: c.Kind, Name: c.Name, Change: c, NeedsPerson: spec.Person(c)}
	switch {
	case removes(c):
		if r, uses := k.inUse(ctx, spec, c); r != nil {
			p.Refusals, p.Impact = []refusal.Refusal{*r}, uses
		}
	case strayOverlay(c):
		p.Refusals = []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "overlay", "an overlay narrows a block you import: pass it with an import start, or narrow the values instead")}
	case c.Start != nil && c.Name != "" && validation.NameRefusal("name", string(c.Kind), c.Name) != nil:
		p.Refusals = []refusal.Refusal{*validation.NameRefusal("name", string(c.Kind), c.Name)}
	default:
		edit, notes, est := k.checkEdit(ctx, c)
		p.Estimate = est
		// A rule the check could not judge is unknown, never a pass: a
		// person decides it.
		p.Notes = notes
		for _, n := range notes {
			p.NeedsPerson = append(p.NeedsPerson, n.Code)
		}
		p.Refusals = slices.Concat(k.schemaRead(ctx, spec, c), edit, UnpinnedEditRefs(c), k.nameTaken(ctx, c))
	}
	return p
}

// adaptersFollow notes, on an interface change that edits its core, the
// adapters the registry lists that implement the interface: each must
// follow the new core before an offering binds the new version (unified
// audit V21). A listing that does not read names none and says so.
func (k *Kernel) adaptersFollow(ctx context.Context, p *Plan) {
	if p.Kind != KindInterface || p.Change.Start != nil || removes(p.Change) || len(p.Diff.Changes) == 0 || p.Change.Edit == nil {
		return
	}
	core := false
	for key := range p.Change.Edit.Set {
		core = core || strings.HasPrefix(key, "core")
	}
	if !core {
		return
	}
	e, _ := refusal.Lookup(refusal.AdaptersMustFollow)
	adapters, err := k.implementers(ctx, p.Change.Registry, p.Name)
	names := make([]string, len(adapters))
	for i, a := range adapters {
		names[i] = a.Name + " " + a.Version
	}
	iface := contract.TrimOCIScheme(k.repoOf(ctx, p.Change))
	registry := cmp.Or(p.Change.Registry, refusal.RegistryPlaceholder)
	if under, _, ok := strings.Cut(iface, "/interfaces/"); ok && p.Change.Registry == "" {
		registry = under
	}
	if err != nil {
		p.Notes = append(p.Notes, Note{Code: e.Code, Path: "core", Next: e.Next, Command: "pacto block list --kind adapter --registry " + registry,
			Message: "the adapters that implement " + p.Name + " could not be listed (" + err.Error() + "), so which must follow this core change is unknown"})
		return
	}
	if len(names) == 0 {
		return
	}
	// The command plans the first adapter against the interface version
	// this change publishes (unified audit W24): the note names a command.
	// It names the version this change publishes, which the adapter plan
	// pins to its digest once published (unified audit RC95): a real ref,
	// never a placeholder.
	first, _, _ := strings.Cut(names[0], " ")
	publishes := contract.OCIScheme + Ref{Repo: iface, Version: draftOf(*p).Version}.String()
	p.Notes = append(p.Notes, Note{Code: e.Code, Path: "core", Next: e.Next,
		Command: "pacto block plan adapter/" + first + " --set implements=" + publishes + " --registry " + registry,
		Message: "the core of " + p.Name + " changes, so the adapters that implement it must follow before an offering binds the new version: " + strings.Join(names, ", ") +
			". Publish this interface plan first: the command then plans the adapter with implements pinned to the digest the registry holds for " + publishes +
			", the one resolver pacto block plan and pacto block test read"})
}

// implementers are the adapters registry lists that implement the
// interface named name, across every page.
func (k *Kernel) implementers(ctx context.Context, registry, name string) ([]Block, error) {
	var out []Block
	q := ListQuery{Kind: KindAdapter, Registry: registry, Limit: MaxListPage}
	for {
		page, err := k.List(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, b := range page.Blocks {
			if slices.ContainsFunc(b.Requires, func(r Requirement) bool { return r.Kind == string(KindInterface) && r.Name == name }) {
				out = append(out, b)
			}
		}
		if page.Next == "" {
			return out, nil
		}
		q.Cursor = page.Next
	}
}

// checkPlanned runs the checks a plan that adds or changes something gets
// once its planner answered: uses, state, producer and contract rules,
// the draft, the render and the network, then words every note for a
// person. It answers the plan's refusals.
func (k *Kernel) checkPlanned(ctx context.Context, spec KindSpec, planned *Plan) []refusal.Refusal {
	planned.Refusals = append(planned.Refusals, k.usersBehind(ctx, planned)...)
	used := k.uses(ctx, *planned)
	planned.Impact = append(planned.Impact, used.impact...)
	planned.Notes = append(planned.Notes, used.notes...)
	k.prerequisites(ctx, planned, used)
	if n := k.stateStillStateless(ctx, *planned); n != nil {
		planned.Notes = append(planned.Notes, *n)
	}
	if n := availableNowhere(planned.Change, planned.Name, k.facts(ctx).Map); n != nil {
		planned.Notes = append(planned.Notes, *n)
	}
	planned.Refusals = append(planned.Refusals, used.refusals...)
	planned.Refusals = append(planned.Refusals, k.editedRefs(ctx, *planned)...)
	k.planSlots(ctx, planned)
	k.planAdmits(ctx, planned)
	k.planSays(ctx, planned)
	planned.Refusals = append(planned.Refusals, k.producerRules(ctx, planned)...)
	planned.Refusals = append(planned.Refusals, k.contractRefusals(ctx, spec, *planned)...)
	planned.Refusals = append(planned.Refusals, k.checkDraft(ctx, spec, planned)...)
	var refused []refusal.Refusal
	planned.Render, refused = k.renderOf(ctx, *planned)
	planned.Refusals = append(planned.Refusals, refused...)
	k.planNetwork(ctx, planned)
	annotateFrom(planned.Render, NodeID(planned.Kind, planned.Name))
	for i, n := range planned.Notes {
		planned.Notes[i] = Readable(n)
	}
	if PreviewLifetime(planned.Change) {
		planned.Refusals = lifetimeRefusals(planned.Refusals)
	}
	nameConfigurations(planned)
	return planned.Refusals
}

// unplannedInUse is the answer to a change no planner plans (err): a removal
// of a block whose row reads its uses is still refused while anything uses
// it, with the uses as the impact, since what uses it is the first thing a
// person must move whoever plans the removal; anything else is err.
func (k *Kernel) unplannedInUse(ctx context.Context, c Change, err error) (Plan, error) {
	if !removes(c) {
		return Plan{}, err
	}
	for _, s := range Kinds() {
		if s.Kind == c.Kind && s.InUse != nil {
			if r, uses := k.inUse(ctx, s, c); r != nil {
				return Plan{Kind: c.Kind, Name: c.Name, Change: c, Refusals: []refusal.Refusal{*r}, Impact: uses}, r
			}
		}
	}
	return Plan{}, err
}

// strayOverlay says c carries an overlay without importing a block.
func strayOverlay(c Change) bool {
	return c.Edit != nil && len(c.Edit.Overlay) > 0 && (c.Start == nil || c.Start.Import == nil)
}

// nameTaken refuses a new block whose repository already holds a block of
// another kind or name; a change with no start, registry or name starts no
// new block here.
func (k *Kernel) nameTaken(ctx context.Context, c Change) []refusal.Refusal {
	if c.Start == nil || c.Registry == "" || c.Name == "" || k.o.Registry == nil {
		return nil
	}
	repo := repoOf(c.Kind, c.Registry, c.Name)
	head, err := k.o.Registry.Head(ctx, repo)
	if err != nil {
		return []refusal.Refusal{*refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error()+"; whether the name is free is unknown")}
	}
	if head == "" {
		return nil
	}
	b, rerr := k.resolve(ctx, Ref{Repo: repo, Digest: head})
	if rerr != nil {
		return []refusal.Refusal{*rerr}
	}
	kind := c.Kind
	if kind == KindEnvironmentOffering {
		kind = KindOffering // an environment offering is published as the offering it is
	}
	if b.Kind != kind || b.Name != c.Name {
		return []refusal.Refusal{*refusal.New(refusal.NameTaken, "name", "The repository "+repo+" already holds the "+string(b.Kind)+" block "+b.Name+": a "+string(c.Kind)+
			" block named "+c.Name+" cannot be published there")}
	}
	return nil
}

// producerRules is what a plan p checks of producers: what produces an
// offering it drafts, and the claims it makes directly
// (OfferingClaimsDirectly), or what a producer change upgrades.
func (k *Kernel) producerRules(ctx context.Context, p *Plan) []refusal.Refusal {
	switch {
	case draftsOffering(p.Change):
		return append(validation.OfferingClaimRefusals(declaredContract(*p)), k.producersOf(ctx, p)...)
	case p.Change.Kind == KindProducer:
		return k.producerUpgrade(ctx, *p)
	}
	return nil
}

// draftsOffering reports whether c drafts one offering, whose producer
// producersOf checks: a catalog or import start copies signed blocks whose
// producers were checked where they were published.
func draftsOffering(c Change) bool {
	return c.Kind == KindOffering && (c.Start == nil || c.Start.Catalog == nil && c.Start.Import == nil)
}

// producersOf checks what produces the offering plan p drafts, through
// its producers file: a producer per environment the offering is available
// in (with the availability unread, at least one producer by ref or one
// the draft hosts, the plan says availability unread and producers keyed
// by environment leave the plan to a person), each pinned and held by the
// registry; nothing that grants access in creates; and every object kind
// the draft's hosted files and the named producers' files can create, at
// any depth, inside creates. An offering naming no producer and hosting
// none is OfferingWithoutProducer. An implementing offering binds adapters
// instead: an adapter per class in every environment, each pinned, read
// and judged with its platform values (adaptersOf). A composed offering
// (D3) is produced by its parts, each checked where it was published, so
// it names no producer of its own.
func (k *Kernel) producersOf(ctx context.Context, p *Plan) []refusal.Refusal {
	if len(declaredContract(*p).Service.Parts) > 0 {
		return nil
	}
	b, err := producer.ParseBinding(p.Files[ProducersFile])
	if err != nil {
		return []refusal.Refusal{*refusal.New(refusal.ContractInvalid, ProducersFile, "the producers file does not parse").WithCause(err)}
	}
	available, unread := k.availability(ctx, p.Name)
	if unread != nil {
		p.Gates = append(p.Gates, GateResult{Gate: "producers", Verdict: availabilityUnread})
		if len(b.Producers) > 0 || len(b.Adapters) > 0 { // keyed by environment over a map not read: a person decides
			n := availabilityNote(ProducersFile, unread)
			p.Notes, p.NeedsPerson = append(p.Notes, n), append(p.NeedsPerson, n.Code)
		}
	}
	reqs := requirements(b)
	out := producer.CheckBinding(b, available, offeringClasses(p.Files))
	if b.Implementing() {
		out = append(out, k.boundAdapters(ctx, p, b, available)...)
	}
	if len(reqs) == 0 && !hostsProducer(p.Files) && len(out) == 0 {
		out = append(out, *refusal.New(refusal.OfferingWithoutProducer, ProducersFile, "the "+p.Name+" offering names no producer in "+ProducersFile+
			" and hosts none, so nothing would make what a consumer asks for"))
	}
	files := maps.Clone(p.Files)
	for _, q := range reqs {
		if q.Kind != RequirementProducer {
			continue // an adapter: adaptersOf read it
		}
		got, refused := k.producerRule(ctx, q)
		out = append(out, refused...)
		for name, data := range got.Files {
			files["producers/"+q.Name+"/"+name] = data
		}
	}
	if len(b.AllowedAccounts) > 0 && Touches(p.Change, "allowedAccounts") {
		p.Notes = append(p.Notes, k.accountNotes(ctx, p, b, reqs)...)
	}
	inv, refused := producer.Inventory(files, k.chartFiles(ctx))
	return slices.Concat(out, refused, producer.Allowed(inv, b))
}

// boundAdapters judges the adapters implementing binding b binds
// (adaptersOf), noting on p what the change touches, and answers the
// refusals.
func (k *Kernel) boundAdapters(ctx context.Context, p *Plan, b producer.Binding, available []string) []refusal.Refusal {
	refused, notes := k.adaptersOf(ctx, p.Files, b, available)
	for _, n := range notes {
		if !Touches(p.Change, n.Path) {
			continue // a binding the change leaves as it is was judged when it was published (cold test r14 C15)
		}
		p.Notes = append(p.Notes, n)
		if n.Code == refusal.AdapterNotConformant || n.Code == refusal.ConformanceUnknown { // a conformance Pacto could not prove: a person decides
			p.NeedsPerson = append(p.NeedsPerson, n.Code)
		}
	}
	return refused
}

// accountNotes judge the allowedAccounts restriction of binding b, which
// plan p sets, against the accounts the producers bound to the offering
// run as on each member, direct or behind an adapter it binds (cold test
// r18 R18-14, unified audit V21), and only those (unified audit R16-13):
// an account it leaves out is ACCOUNT_EXCLUDED, naming the producer, the
// member and the environments that bind it; a bound producer naming no
// account Pacto reads is ACCOUNTS_UNCHECKED about that producer, and none
// bound is ACCOUNTS_UNCHECKED whose next step binds one, never silence.
func (k *Kernel) accountNotes(ctx context.Context, p *Plan, b producer.Binding, reqs []Requirement) []Note {
	registry := cmp.Or(p.Change.Registry, refusal.RegistryPlaceholder)
	producers, unpinned := k.boundProducers(ctx, p.Change.Registry, reqs)
	if len(producers) == 0 && len(unpinned) == 0 {
		return []Note{k.bindProducerNote(ctx, p)}
	}
	var notes []Note
	for _, pkg := range unpinned {
		notes = append(notes, unpinnedPackageNote(pkg, p.Change.Registry))
	}
	seen := map[string]bool{}
	for _, q := range producers {
		// a binding's producer requirement is named for its environment, so
		// the producer's own name is its repository's last segment
		name, read := path.Base(ParseRef(q.Ref).Repo), false
		got, _ := k.producerRule(ctx, q)
		if d, err := producer.Parse(got.Files[producer.File]); err == nil {
			name = d.Name
			for _, id := range d.Spec.Identity {
				acct := producer.Account(id)
				if acct == "" {
					continue
				}
				read = true
				if b.Allows(acct) || seen[acct+id.Member] {
					continue
				}
				seen[acct+id.Member] = true
				where := cmp.Or(strings.Join(q.Environments, ", "), "every environment that binds it")
				e, _ := refusal.Lookup(refusal.AccountExcluded)
				notes = append(notes, Note{Code: e.Code, Path: "allowedAccounts", Next: e.Next,
					Message: "account " + acct + ", which producer " + name + " runs as on member " + id.Member + " (" + where + "), is left out: claims there lose access to it"})
			}
		}
		if !read && !seen[name] {
			seen[name] = true
			notes = append(notes, unreadProducerNote(name, registry))
		}
	}
	return notes
}

// unreadProducerNote is ACCOUNTS_UNCHECKED about the producer named name,
// bound to the offering, whose identity names no account Pacto reads: the
// next step reads that identity, as the CLI takes it, kind/name with the
// caller's registry (W24), filled in Next as in Command (unified audit
// R9-32).
func unreadProducerNote(name, registry string) Note {
	e, _ := refusal.Lookup(refusal.AccountsUnchecked)
	n := Note{Code: e.Code, Path: "allowedAccounts",
		Message: "producer " + name + ", bound to this offering, names no account Pacto can read, so whether allowedAccounts leaves one out is unknown",
		Command: "pacto block get producer/" + name + " --detail install --registry " + registry,
		MCP: refusal.MCPCall("pacto_block_get", struct {
			Ref      string `json:"ref"`
			Detail   string `json:"detail"`
			Registry string `json:"registry"`
		}{"producer/" + name, "install", registry})}
	n.Next = "read the identity of producer " + name + " with " + n.Command + ", or check its accounts with the platform team before publishing"
	return n
}

// unpinnedPackageNote is ACCOUNTS_UNCHECKED for pkg, the package an
// adapter bound to the offering installs, which no producer the registry
// holds pins: the next step plans the producer that pins it, which names
// what else it needs (its members, its identity) in its own refusals.
func unpinnedPackageNote(pkg, registry string) Note {
	e, _ := refusal.Lookup(refusal.AccountsUnchecked)
	call := CallOf(Change{Kind: KindProducer, Name: path.Base(ParseRef(pkg).Repo), Registry: registry}, map[string]any{"values.package": pkg})
	return Note{Code: e.Code, Path: "allowedAccounts", Command: call.CLI, MCP: call.MCP,
		Message: "the adapter bound to this offering installs package " + pkg + ", which no producer the registry holds pins, so the accounts it runs as cannot be checked until one does",
		Next:    "publish the producer that pins the package with " + call.CLI + ", then plan allowedAccounts again"}
}

// bindProducerNote is ACCOUNTS_UNCHECKED for the offering plan p sets
// allowedAccounts on while it binds no producer (unified audit R16-13): a
// producer the registry holds is never judged for it, so the next step is
// the caller's own plan binding the first adapter the registry lists for
// the interface the offering implements, which brings its producer; with
// none listed, the listing of the adapters.
func (k *Kernel) bindProducerNote(ctx context.Context, p *Plan) Note {
	e, _ := refusal.Lookup(refusal.AccountsUnchecked)
	registry := cmp.Or(p.Change.Registry, refusal.RegistryPlaceholder)
	n := Note{Code: e.Code, Path: "allowedAccounts",
		Message: "the accounts cannot be checked until a producer is bound to this offering: offering " + p.Name + " binds none, and a producer it does not bind is never judged"}
	if ad := k.adapterToBind(ctx, p); ad != "" {
		call := CallOf(p.Change, map[string]any{"adapter": ad})
		n.Command, n.MCP = call.CLI, call.MCP
		n.Next = "bind a producer to this offering through its adapter with " + n.Command + ", which judges allowedAccounts against the producer it binds"
		return n
	}
	n.Command = "pacto block list --kind adapter --registry " + registry
	n.MCP = refusal.MCPCall("pacto_block_list", struct {
		Kind     string `json:"kind"`
		Registry string `json:"registry"`
	}{"adapter", registry})
	n.Next = "no adapter of the interface this offering implements is listed: list the adapters with " + n.Command + ", then bind one to this offering with its adapter edit"
	return n
}

// adapterToBind is the pinned ref of the first adapter the registry lists
// for the interface the offering plan p drafts implements: "" when it
// implements none, or none is listed.
func (k *Kernel) adapterToBind(ctx context.Context, p *Plan) string {
	oc, re := ContractOf(Block{Files: p.Files})
	if re != nil || oc.Service.Implements == nil {
		return ""
	}
	adapters, _ := k.implementers(ctx, p.Change.Registry, path.Base(ParseRef(contract.TrimOCIScheme(oc.Service.Implements.Ref)).Repo))
	for _, a := range adapters {
		if a.Ref.Digest != "" {
			return contract.OCIScheme + a.Ref.String()
		}
	}
	return ""
}

// boundProducers is what produces the offering through the requirements
// reqs it binds (unified audit R16-13): each requirement that names a
// producer by ref, and for each adapter bound by ref the producers the
// registry under registry holds that pin the package the adapter installs
// (packageProducers), in the adapter requirement's environments. A
// requirement that names none, such as an observed producer, binds none,
// and an adapter that does not resolve adds none; unpinned is each package
// a bound adapter installs that no producer pins.
func (k *Kernel) boundProducers(ctx context.Context, registry string, reqs []Requirement) (producers []Requirement, unpinned []string) {
	var held []heldProducer
	read := false
	for _, q := range reqs {
		switch {
		case q.Ref == "":
		case q.Kind == RequirementProducer:
			producers = append(producers, q)
		case q.Kind == string(KindAdapter):
			a, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(q.Ref)))
			if r != nil {
				continue
			}
			ab, err := producer.ParseBinding(a.Files[ProducersFile])
			if err != nil || ab.Producer == "" {
				continue
			}
			if !read {
				held, read = k.heldProducers(ctx, registry), true
			}
			pkg := contract.TrimOCIScheme(ab.Producer)
			got := packageProducers(held, pkg)
			if len(got) == 0 {
				unpinned = append(unpinned, pkg)
			}
			for _, h := range got {
				producers = append(producers, Requirement{Kind: RequirementProducer, Name: h.doc.Name, Ref: h.ref.String(), Environments: q.Environments})
			}
		}
	}
	return producers, unpinned
}

// heldProducer is a producer the registry holds, pinned, and its document.
type heldProducer struct {
	ref Ref
	doc producer.Doc
}

// heldProducers are the producers the registry under registry lists,
// across every page, each read by digest; one that does not read is left
// out, as a listing that does not read lists none.
func (k *Kernel) heldProducers(ctx context.Context, registry string) []heldProducer {
	var out []heldProducer
	q := ListQuery{Kind: KindProducer, Registry: registry, Limit: MaxListPage}
	for {
		page, err := k.List(ctx, q)
		if err != nil {
			return out
		}
		for _, b := range page.Blocks {
			got, r := k.resolve(ctx, b.Ref)
			if d, err := producer.Parse(got.Files[producer.File]); r == nil && err == nil {
				out = append(out, heldProducer{ref: b.Ref, doc: d})
			}
		}
		if page.Next == "" {
			return out
		}
		q.Cursor = page.Next
	}
}

// packageProducers are the producers of held that pin pkg, by repository
// and digest (a package named with no digest is pinned by none). One whose
// identity names no account, such as a configuration, whose managed
// resources run under its providers' identities, stands for the producers
// of held that pin the packages it depends on, when held has any.
func packageProducers(held []heldProducer, pkg string) []heldProducer {
	var out []heldProducer
	for _, h := range pinning(held, pkg) {
		var deps []heldProducer
		if !slices.ContainsFunc(h.doc.Spec.Identity, func(id producer.Identity) bool { return producer.Account(id) != "" }) {
			for _, d := range h.doc.Spec.Dependencies {
				deps = append(deps, pinning(held, d.Package)...)
			}
		}
		if len(deps) == 0 {
			deps = []heldProducer{h}
		}
		out = append(out, deps...)
	}
	return out
}

// pinning are the producers of held whose package is pkg, by repository
// and digest.
func pinning(held []heldProducer, pkg string) []heldProducer {
	want := ParseRef(contract.TrimOCIScheme(pkg))
	if want.Digest == "" {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(held), func(h heldProducer) bool {
		got := ParseRef(contract.TrimOCIScheme(h.doc.Spec.Package))
		return got.Repo != want.Repo || got.Digest != want.Digest
	})
}

// availabilityUnread is the producers gate's verdict when the environments
// an offering is available in were not read: Unknown, never a pass.
const availabilityUnread = "availability unread"

// availability is the environments the offering named name is available
// in: the installation facts' when they hold them, else the environments
// of the platform map's ladders that offer it; an error when neither was
// read, which leaves an environment without a producer unknown.
func (k *Kernel) availability(ctx context.Context, name string) ([]string, error) {
	if a := k.facts(ctx).Availability; a != nil {
		return slices.Clone(a[name]), nil
	}
	av, err := k.platformMap(ctx)
	if err != nil {
		return nil, err
	}
	if env := av.unlisted(); env != "" {
		return nil, errors.New("the platform map lists no offerings for " + env)
	}
	var out []string
	for _, ladder := range sortedLadders(av) {
		for _, e := range av[ladder] {
			if slices.Contains(e.Offerings, name) && !slices.Contains(out, e.Name) {
				out = append(out, e.Name)
			}
		}
	}
	return out, nil
}

// platformMap is the platform map the kernel reads, an error when it
// reads none: what each environment offers is then unknown. The map the
// plan's facts hold is the one source (the network and availability
// checks read it); the reader only reads one when the facts hold none.
func (k *Kernel) platformMap(ctx context.Context) (Availability, error) {
	if m := k.facts(ctx).Map; m != nil {
		return m.Availability(), nil
	}
	if k.o.Availability == nil {
		return nil, errors.New("no reader of the platform map is configured")
	}
	return k.o.Availability(ctx)
}

// chartFiles reads the files of the chart a ref pins by digest, through
// the registry.
func (k *Kernel) chartFiles(ctx context.Context) producer.ChartReader {
	return func(ref string) (map[string][]byte, error) {
		r := ParseRef(strings.TrimPrefix(ref, "oci://"))
		switch {
		case r.Digest == "":
			return nil, errors.New("the chart ref names no digest")
		case k.o.Registry == nil:
			return nil, noRegistry()
		}
		b, err := k.o.Registry.Resolve(ctx, r)
		return b.Files, err
	}
}

// checkDraft holds the draft plan p would publish to its kind's own suite
// checks that need no port, and the parameters it drafts to the suite's
// parameter checks, bindings included; it adds ParameterPrivileged to the
// codes that need a person when one exposes a field that grants access.
func (k *Kernel) checkDraft(ctx context.Context, spec KindSpec, p *Plan) []refusal.Refusal {
	if p.Change.Start != nil && p.Change.Start.Catalog != nil {
		return nil // a catalog copies signed blocks, each judged by its import (importEntries)
	}
	draft := draftOf(*p)
	var out []refusal.Refusal
	for _, c := range spec.Suite {
		if c.run != nil {
			out = append(out, c.run(ctx, k, draft)...)
		}
	}
	if draft.Params == nil {
		return out
	}
	_, person := checkBindings(ctx, k, spec, draft)
	for _, n := range k.touched(ctx, spec, *p, draft, person) { // every code that needs a person says where and why (unified audit U49)
		p.NeedsPerson, p.Notes = append(p.NeedsPerson, n.Code), append(p.Notes, n)
	}
	return append(out, CheckParams(ctx, k, draft)...)
}

// touched is the notes of draft, the block plan p would publish, that are
// about what p changes: a parameter the published head declares the same
// way, setting the same field, was cleared when the head was published, so
// it needs no person again (unified audit V21, cold test r18 R18-12). A new
// block, or a head that does not read, keeps every note.
func (k *Kernel) touched(ctx context.Context, spec KindSpec, p Plan, draft Block, notes []Note) []Note {
	head, r := k.head(ctx, p.Change)
	if r != nil || head == "" || len(notes) == 0 {
		return notes
	}
	base, r := k.resolve(ctx, Ref{Repo: k.repoOf(ctx, p.Change), Digest: head})
	if r != nil {
		return notes
	}
	_, was := checkBindings(ctx, k, spec, base)
	nodes := map[string]map[string]any{}
	for _, q := range leafParams(base.Params) {
		nodes["parameters."+q.path] = q.node
	}
	now := map[string]map[string]any{}
	for _, q := range leafParams(draft.Params) {
		now["parameters."+q.path] = q.node
	}
	return slices.DeleteFunc(slices.Clone(notes), func(n Note) bool {
		return slices.Contains(was, n) && reflect.DeepEqual(nodes[n.Path], now[n.Path])
	})
}

// checkEdit is [Checked] over the values c's edit gives the block they
// fill, nil when the edit fills none. A block named by no digest is
// OfferingRefNotPinned: the values would fill whatever it resolves to next.
func (k *Kernel) checkEdit(ctx context.Context, c Change) ([]refusal.Refusal, []Note, *Estimate) {
	if c.Edit == nil || c.Edit.Block == nil {
		return nil, nil, nil
	}
	if r := *c.Edit.Block; r.Digest == "" {
		// the one unpinned-ref next step resolve answers for the same ref (unified audit R9-32)
		cli, mcp := UnpinnedNext(r)
		return []refusal.Refusal{*refusal.New(refusal.OfferingRefNotPinned, r.String(), "The reference "+r.String()+" names no digest, so what it resolves to may change").WithCLI(cli).WithMCP(mcp)}, nil, nil
	}
	b, err := k.resolve(ctx, *c.Edit.Block)
	if err != nil {
		return []refusal.Refusal{*err}, nil, nil
	}
	f := k.facts(ctx)
	refused, notes := Checked(ctx, Input{Block: b, Values: c.Edit.Values, Environments: c.Edit.Environments, Facts: f})
	over, held, est := budgetRule(ctx, f, b, c.Edit)
	return append(refused, over...), append(notes, held...), est
}

// CheckValues is [Checked] over the values given the block r pins, with
// the kernel's installation facts: what pacto_block_check and POST
// /api/block/check answer, with a note for each field it could not judge.
func (k *Kernel) CheckValues(ctx context.Context, r Ref, values map[string]any, envs map[string]map[string]any) ([]refusal.Refusal, []Note) {
	refused, notes, _ := k.checkEdit(ctx, Change{Edit: &Edit{Block: &r, Values: values, Environments: envs}})
	return refused, notes
}

// facts are the installation facts, none when the kernel reads none.
func (k *Kernel) facts(ctx context.Context) Facts {
	if k.o.Facts == nil {
		return Facts{}
	}
	return k.o.Facts(ctx)
}

// draftNamesItsPerson: an agent's draft names the person it is for, and a
// placeholder names nobody (R10-30); a draft names the person it is written
// for on every surface alike (unified audit R13-35 and R14-32, RC89): one
// the caller asks for (pacto block publish --draft, pacto_block_publish) and
// one a key's signature makes a draft (a key names no person, Decide),
// checked before a hold, which keeps a draft for a person too. draft: the
// caller asked for a draft or a key signs it.
func draftNamesItsPerson(a Approval, c Change, draft bool) error {
	if a.Agent && a.OnBehalfOf != "" && !refusal.PersonNamed(a.OnBehalfOf) {
		return refusal.New(refusal.ArgumentInvalid, "on_behalf_of", "The field on_behalf_of holds a placeholder, "+a.OnBehalfOf+": ask the person you act for their name and pass it")
	}
	if draft && writesDraft(c) && !refusal.PersonNamed(a.OnBehalfOf) {
		return OnBehalfOfRequired()
	}
	return nil
}

// Publish writes p through its kind's planner: a person's approval signs,
// an agent's writes a draft. An approval whose change set id is malformed
// (CheckChangeSet) writes nothing. A plan with refusals, or with no intent
// digest, writes nothing. The change is planned again (PlanChange), so
// every check runs on what would be written and a refusal of the fresh
// plan writes nothing; an object its render writes without the block's
// labels is ObjectNotLabeled, and a fresh plan that read another head or
// other facts is PlanStale, so two plans from the same head cannot both
// publish.
func (k *Kernel) Publish(ctx context.Context, p Plan, a Approval) (Ref, error) {
	if err := CheckChangeSet(a.ChangeSet); err != nil {
		return Ref{}, err
	}
	if len(p.Refusals) > 0 {
		return Ref{}, &p.Refusals[0]
	}
	if p.IntentDigest == "" {
		return Ref{}, refusal.New(refusal.IntentRequired, "plan", "publishing takes the plan a person reviewed, with its intent digest: plan the change first")
	}
	// The change is planned again and every check runs on what would be
	// written: a plan file carries no refusals of its own, so a refused
	// plan saved and passed back still writes nothing (cold test r13 B2).
	again := p.Change
	again.Kind = cmp.Or(again.Kind, p.Kind)
	fresh, err := k.PlanChange(ctx, again)
	if err != nil {
		return Ref{}, err
	}
	signer := k.signerOf(ctx, again.Kind)
	asked := a.Agent // the caller asked for a draft: --draft, pacto_block_publish
	d := Decide(signer, a, fresh.NeedsPerson)
	a = d.Approval
	if err := draftNamesItsPerson(a, again, asked || signer == SignerKey); err != nil {
		return Ref{}, err
	}
	if err := publishedSecrets(p, a.Agent); err != nil {
		return Ref{}, err
	}
	pl, spec, _ := k.planner(again.Kind) // PlanChange found it
	if err := k.recheck(ctx, spec, fresh); err != nil {
		return Ref{}, err
	}
	reviewed := p
	if p, err = swap(p, fresh); err != nil {
		return Ref{}, err
	}
	if d.Held {
		// The one publish path of every surface (CLI, MCP, the dashboard's
		// /mcp) holds a plan only a person publishes, whoever's key signs
		// it: no planner runs, so no tag is written (unified audit R9-14,
		// R12-13).
		reviewed.NeedsPerson, reviewed.Notes = fresh.NeedsPerson, fresh.Notes
		return Ref{}, &HeldForPerson{Plan: reviewed}
	}
	return pl.Publish(ctx, p, a)
}

// signerOf is the signer the surfaces resolve for kind, a person when no
// resolver is configured.
func (k *Kernel) signerOf(ctx context.Context, kind Kind) Signer {
	if k.o.Signer == nil {
		return SignerPerson
	}
	return k.o.Signer(ctx, kind)
}

// publishedSecrets runs the secret scan again on what p writes, a removal
// aside: a plan file can be edited between plan and publish, and an
// exception expires. Only a person grants an exception: an agent's publish
// counts none.
func publishedSecrets(p Plan, agent bool) error {
	if removes(p.Change) {
		return nil
	}
	approve := func() string { return "the person who publishes the plan" }
	if agent {
		approve = nil
	}
	if refused, _ := SecretRefusals(ScanSecrets(contentOf(p), time.Now(), approve)); len(refused) > 0 {
		return &refused[0]
	}
	return nil
}

// writesDraft is whether publishing c can write a draft for a person: a
// catalog import copies and rewrites the catalog's signed bundles into the
// registry under the publish's signer and writes no draft (catalogPlanner),
// so it names nobody it is written for.
func writesDraft(c Change) bool { return c.Start == nil || c.Start.Catalog == nil }

// OnBehalfOfRequired refuses an agent's draft that names nobody it is
// written for: the one rule of every surface's write (unified audit
// R13-35, RC89).
func OnBehalfOfRequired() *refusal.Refusal {
	return refusal.New(refusal.ArgumentInvalid, "on_behalf_of", "The field on_behalf_of (--on-behalf-of) is required to write a draft: ask the person you act for their name and pass it, never a placeholder "+
		"(asserted, never verified, and never a service account)")
}

// recheck refuses publishing fresh, the plan Publish planned again, when an
// object its draft renders lacks the block's labels; with no renderer, or
// for a removal, nothing is rendered. The draft is the one planned again,
// never read from the plan passed, so a plan cannot carry a render of its
// own.
func (k *Kernel) recheck(ctx context.Context, spec KindSpec, fresh Plan) error {
	if k.o.Renderer == nil || removes(fresh.Change) {
		return nil
	}
	draft := draftOf(fresh)
	objs, refused := k.render(ctx, draft)
	refused = append(refused, CheckLabels(written(spec, objs), blockLabels(draft))...)
	if len(refused) > 0 {
		return &refused[0]
	}
	return nil
}

// keepVisible is page with the blocks q's caller may not see counted
// hidden, whatever the registry returned.
func keepVisible(q ListQuery, page ListPage) ListPage {
	blocks := page.Blocks[:0:0]
	for _, b := range page.Blocks {
		if q.SeesBlock(b) {
			blocks = append(blocks, b)
		} else {
			page.Hidden++
		}
	}
	page.Blocks = blocks
	return page
}

// holdsVisible reports whether q's registry ("" is the host's own) holds a
// repository q's caller may see; always for a caller with no view.
func holdsVisible(q ListQuery) bool {
	reg := strings.TrimSuffix(contract.TrimOCIScheme(q.Registry), "/")
	if q.Visible == nil || reg == "" {
		return true
	}
	for repo := range q.Visible {
		if repo == reg || strings.HasPrefix(repo, reg+"/") {
			return true
		}
	}
	return false
}

// Get is the block r pins and the providers it has setup steps for.
func (k *Kernel) Get(ctx context.Context, r Ref) (Block, SetupIndex, error) {
	b, err := k.resolve(ctx, r)
	if err != nil {
		return Block{}, SetupIndex{}, err
	}
	var idx SetupIndex
	for name := range b.Files {
		if p, ok := strings.CutPrefix(name, "docs/setup/"); ok && strings.HasSuffix(p, ".md") && !strings.Contains(p, "/") && p != "agent-prompt.md" {
			idx.Providers = append(idx.Providers, strings.TrimSuffix(p, ".md"))
		}
	}
	slices.Sort(idx.Providers)
	return b, idx, nil
}

// UnpinnedNext is the next step of the reference r with no digest, built
// from r itself (unified audit V20): the listing of its name, every row
// pinned, and the read of its newest by kind/name; the registry stays a
// placeholder only where r names none.
func UnpinnedNext(r Ref) (cli, mcp string) {
	repo := strings.TrimPrefix(r.Repo, contract.OCIScheme)
	name, kind := path.Base(repo), path.Dir(repo)
	registry := refusal.RegistryPlaceholder
	if kind == "." { // a bare name: no registry and no kind (unified audit W24: never --registry .)
		kind = ""
	} else if strings.Contains(kind, ".") || strings.Contains(kind, ":") { // a registry path, as host/path names it
		registry, kind = kind, ""
	}
	if !slices.ContainsFunc(Kinds(), func(s KindSpec) bool { return string(s.Kind) == kind }) {
		kind = ""
	}
	cli = "pacto block list --q " + name + " --registry " + registry
	// the MCP call names the registry the CLI does, so filling one fills
	// both (refusal.AtRegistry, unified audit R13-34); its arguments are one
	// encoded object, so no value breaks out of its JSON string
	mcp = "pacto_block_list " + encodeMCPArgs(map[string]string{"q": name, "registry": registry})
	if kind != "" {
		cli = "pacto block get " + kind + "/" + name + " --registry " + registry + ", which reads the newest, or " + cli
		mcp = "pacto_block_get " + encodeMCPArgs(map[string]string{"ref": kind + "/" + name, "registry": registry}) + ", which reads the newest, or " + mcp
	}
	return cli + " (every row pinned to its digest)", mcp
}

// resolve reads the block r pins: a reference with no digest is
// BlockRefNotPinned and an unreadable one RegistryUnreadable, unless the
// registry answered a refusal of its own. The bare name of a whole-document
// kind (settings, policy, agent-access, ladder) is that kind's own
// document as the parameters, read with no registry.
func (k *Kernel) resolve(ctx context.Context, r Ref) (Block, *refusal.Refusal) {
	if doc := KindSchemaRef(r); doc != nil {
		return Block{Ref: r, Kind: Kind(r.Repo), Name: r.Repo, Params: doc}, nil
	}
	if k.o.Registry == nil {
		return Block{}, noRegistry()
	}
	if r.Digest == "" {
		// Never back to pacto block get (cold test r15 M17): the listing
		// answers each block's pinned reference.
		cli, mcp := UnpinnedNext(r)
		return Block{}, refusal.New(refusal.BlockRefNotPinned, r.String(), "The reference "+r.String()+" names no digest, so what it resolves to may change").
			WithCLI(cli).WithMCP(mcp)
	}
	b, err := k.o.Registry.Resolve(ctx, r)
	if err == nil {
		return b, nil
	}
	if re, ok := refusal.As(err); ok {
		return Block{}, re
	}
	return Block{}, refusal.New(refusal.RegistryUnreadable, r.String(), "reading "+r.String()+": "+err.Error()).AtRegistry(path.Dir(strings.TrimPrefix(r.Repo, contract.OCIScheme)))
}

// noRegistry refuses a read with no registry configured.
func noRegistry() *refusal.Refusal {
	return refusal.New(refusal.RegistryUnreadable, "registry", "no registry is configured, so no block can be read")
}

// String is r as an OCI reference: repo[:version][@digest].
func (r Ref) String() string {
	s := r.Repo
	if r.Version != "" {
		s += ":" + r.Version
	}
	if r.Digest != "" {
		s += "@" + r.Digest
	}
	return s
}

// editRefKeys are the edit fields whose entries name a contract by ref.
var editRefKeys = []string{"add_configuration_refs", "add_dependencies", "add_policy_refs"}

// withOCIRefs is c with every ref its edit names as a registry reference
// with no scheme (host/path[:tag][@digest], as pacto block list answers a
// ref) given oci://, the one form a published contract's refs take: a
// listing's ref is passed on as it is (cold test r11 C25). c itself is left
// as it was; a local path is left for the planner to refuse.
func withOCIRefs(c Change) Change {
	if c.Edit == nil || len(c.Edit.Set) == 0 {
		return c
	}
	set := maps.Clone(c.Edit.Set)
	for _, key := range editRefKeys {
		if list, ok := set[key]; ok {
			set[key] = mapEntries(list, func(e map[string]any) {
				if r, ok := e["ref"]; ok {
					e["ref"] = ociRef(r)
				}
			})
		}
	}
	if list, ok := set["add_environments"]; ok {
		set["add_environments"] = mapEntries(list, func(e map[string]any) {
			if o, ok := e["offering"].(map[string]any); ok && o["ref"] != nil {
				o = maps.Clone(o)
				o["ref"] = ociRef(o["ref"])
				e["offering"] = o
			}
		})
	}
	e := *c.Edit
	e.Set, c.Edit = set, &e
	return c
}

// mapEntries is list, a JSON array, with fn applied to a copy of each
// object entry; anything else is list as it is.
func mapEntries(list any, fn func(map[string]any)) any {
	items, ok := list.([]any)
	if !ok {
		return list
	}
	out := make([]any, len(items))
	for i, it := range items {
		out[i] = it
		if m, ok := it.(map[string]any); ok {
			m = maps.Clone(m)
			fn(m)
			out[i] = m
		}
	}
	return out
}

// ociRef is v with oci:// added when it is a registry reference with no
// scheme: a host (holding a dot or a port, or localhost) and a path.
func ociRef(v any) any {
	s, ok := v.(string)
	host, _, path := strings.Cut(s, "/")
	if !ok || !path || strings.Contains(s, "://") || !strings.ContainsAny(host, ".:") && host != "localhost" || strings.HasPrefix(host, ".") {
		return v
	}
	return contract.OCIScheme + s
}

// ParseRef reads an OCI reference (oci:// optional) into a Ref.
func ParseRef(s string) Ref {
	repo, tag, digest := contract.SplitOCIRef(contract.TrimOCIScheme(s))
	return Ref{Repo: repo, Version: tag, Digest: digest}
}

// OfferingNameMismatch is the one refusal of an offering accepted under a
// name its source does not offer: the source (a found revision, a folder,
// named in words after "The")
// offers offers, and the offering accepting it is named name; nil when they
// agree. The accept planners and the dashboard's name field ask it, so a
// rename is refused with one code and one sentence everywhere (#706).
func OfferingNameMismatch(path, source, offers, name string) *refusal.Refusal {
	if offers == name {
		return nil
	}
	return refusal.New(refusal.OfferingMismatch, path, "The "+source+" offers "+cmp.Or(offers, "nothing")+", not "+name+": accept it as offering:"+cmp.Or(offers, "<name>"))
}

// OwnerRequiredFirst is the one refusal of a block's first version that names no owner team, at the change's owner
// field: name is offered (or accepted, how) for the first time. Every planner, the hosts' and the browser demo's, refuses
// a first version with it, so the words and the code never differ between them.
func OwnerRequiredFirst(name, how string) *refusal.Refusal {
	return refusal.New(refusal.OwnerRequired, "owner", "Name the team that owns "+name+": it is "+how+" for the first time.")
}

// NoStart refuses a change whose start its kind's planner does not
// register, naming the kinds whose planners take it (KindSpec.Starts) as
// the closest values and the plan of the first as the next step.
func NoStart(c Change) error {
	name := c.Start.Name()
	if name == "" {
		return refusal.New(refusal.ArgumentInvalid, "start", "A change of kind "+string(c.Kind)+" names where its draft starts.")
	}
	r := refusal.New(refusal.ArgumentInvalid, "start", "No "+name+" start is registered for kind "+string(c.Kind)+".")
	var takers []string
	for _, s := range Kinds() {
		if s.Kind != c.Kind && slices.Contains(s.Starts, name) {
			takers = append(takers, string(s.Kind))
		}
	}
	if len(takers) == 0 {
		return r
	}
	key := strings.ReplaceAll(name, "-", "_")
	r.WithMessage(refusal.Clause(r.Message) + "; kind " + strings.Join(takers, " or kind ") + " takes it: plan kind " + takers[0] + " with start " + key + ".")
	return r.WithClosest(strings.Join(takers, ", ")).
		WithCLI("pacto block plan " + takers[0] + "/" + cmp.Or(c.Name, "<name>") + " --start " + name + ":<value>").
		WithMCP(`pacto_block_plan {"kind":"` + takers[0] + `","name":"` + cmp.Or(c.Name, "<name>") + `","start":{"` + key + `":<value>}}`)
}

// PlannableKinds are the kinds a change plans on k: a row with a planner,
// not pending, in Kinds' order.
func (k *Kernel) PlannableKinds() []KindSpec {
	var out []KindSpec
	for _, s := range Kinds() {
		if _, ok := k.o.Planners[s.Kind]; ok && s.Pending == "" {
			out = append(out, s)
		}
	}
	return out
}
