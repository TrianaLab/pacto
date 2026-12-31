package ci

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Plan is one pacto ci run: every detected value with its source, one row
// per service folder and the gate the rows settle to.
type Plan struct {
	Platform string `json:"platform"`
	Registry Value  `json:"registry"`
	Base     Value  `json:"base"`
	OIDC     bool   `json:"oidc"`
	// Notes are the text of NoteDetail; add one with AddNote.
	Notes      []string `json:"notes,omitempty"`
	NoteDetail []Note   `json:"noteDetail,omitempty"`
	// Unreadable counts the folders the walk could not read: each may hide
	// a service, so the plan cannot read clear.
	Unreadable      int          `json:"unreadable,omitempty"`
	ConsumerSources []string     `json:"consumerSources,omitempty"`
	Snapshot        SnapshotInfo `json:"snapshot"`
	// Index says where the least complete impact answer read consumers from
	// in the organization index (IndexText, see NoteIndex), "" when no answer
	// read one.
	Index string `json:"index,omitempty"`
	// indexComplete is whether Index says complete.
	indexComplete bool
	// IndexRepository is the organization index an answer listed, "" when
	// none listed one. Its consumers are never a consumer source alone
	// (CONSUMER_INDEX_UNCHECKED), but the plan says it read them.
	IndexRepository string `json:"indexRepository,omitempty"`
	Skipped         []Skip `json:"skipped,omitempty"`
	// Ranges is the range coverage of every walked service's dependencies
	// on other services; nil when none was read.
	Ranges *impact.RangeCoverage `json:"ranges,omitempty"`
	Rows   []Row                 `json:"rows"`
	Gate   string                `json:"gate"`
	Exit   int                   `json:"exit"`
	// FailOn is which plan exits non-zero (a FailOn constant); "" is
	// FailOnBreaking.
	FailOn string `json:"failOn,omitempty"`
	// Reason is the line a non-zero exit writes to stderr, "" on exit 0.
	Reason string `json:"reason"`
	// Refused is why a publish run as a whole was refused, "" when it ran.
	Refused string `json:"refused,omitempty"`
	// Pacto is the build of the CLI that made the plan.
	Pacto PactoBuild `json:"pacto"`
	// PromotionsUnknown is why the plan could not read the installation
	// ladder, so no row says what merging triggers; "" when it read it.
	PromotionsUnknown string `json:"promotionsUnknown,omitempty"`
	// GoldenPaths are the golden paths the change revises, each with the
	// services created from it and what the revision would do for them.
	GoldenPaths []GoldenPathChange `json:"goldenPaths,omitempty"`
	// Environment is the declared environment a publish run publishes
	// into (--environment), "" for none; Held is why the run stopped
	// waiting for it to be ready, "" when it is.
	Environment string `json:"environment,omitempty"`
	Held        string `json:"held,omitempty"`
}

// PactoBuild is the version and commit of the CLI that made a plan.
type PactoBuild struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
}

// SnapshotInfo is the fleet snapshot impact ran over: when, how complete
// and what each consumer source answered. A plan where no row reached impact
// read no snapshot, so it carries no asOf.
type SnapshotInfo struct {
	AsOf         time.Time    `json:"asOf,omitzero"`
	Completeness string       `json:"completeness,omitempty"`
	Sources      []SourceLine `json:"sources,omitempty"`
}

// SourceLine is one consumer source and its status.
type SourceLine struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Skip is a folder the root .pactoignore hid, with the deciding rule.
type Skip struct {
	Rel  string `json:"rel"`
	Rule string `json:"rule"`
}

// Row is one service folder's plan.
type Row struct {
	Service        string `json:"service"`
	Dir            string `json:"dir"`
	Repository     string `json:"repository,omitempty"`
	Changed        string `json:"changed,omitempty"` // "yes", "no" or "" (not decided)
	Baseline       string `json:"baseline,omitempty"`
	BaselineDigest string `json:"baselineDigest,omitempty"`
	Next           string `json:"next,omitempty"`
	Derived        bool   `json:"derived,omitempty"`
	Classification string `json:"classification,omitempty"`
	Impact         Impact `json:"impact"`
	Inferred       int    `json:"inferred"`
	// Accepted is how many inferred fields signed acceptances made
	// declared, carried from the baseline into this bundle.
	Accepted int `json:"accepted,omitempty"`
	// Carried is what a registry declaration or a signed acceptance
	// decided for this bundle: each field carried into pacto.yaml, left to
	// pacto.yaml (overridden) or not carried (dropped), and why.
	Carried []Carried `json:"carried,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	// Notes are the text of NoteDetail; add one with AddNote.
	Notes      []string `json:"notes,omitempty"`
	NoteDetail []Note   `json:"noteDetail,omitempty"`
	Errors     []string `json:"errors,omitempty"`
	// Publish mode only (pacto ci --publish), empty in plan mode: the version
	// published, the tool that built the image, who signed, the bundle as
	// <ref>@<digest>, the outcome (a State constant) and the attempts made.
	To        string `json:"to,omitempty"`
	Tool      string `json:"tool,omitempty"`
	Identity  string `json:"identity,omitempty"`
	Published string `json:"published,omitempty"`
	State     string `json:"state,omitempty"`
	Attempts  int    `json:"attempts,omitempty"`
	// Images are the images the published bundle deploys, as
	// <repository>@<digest>, recorded with it.
	Images []string `json:"images,omitempty"`
	// Advisories are the possible breaks on inferred interfaces the row's
	// impact answer found; they never change its gate or exit code.
	Advisories []impact.InferredAdvisory `json:"advisories,omitempty"`
	// Consumers are who the row's change affects, breaking ones first, at
	// most MaxConsumers; ConsumersTotal counts them all.
	Consumers      []Consumer `json:"consumers,omitempty"`
	ConsumersTotal int        `json:"consumersTotal,omitempty"`
	// Changes is the row's semantic diff, grouped; nil when it has none.
	Changes *Changes `json:"changes,omitempty"`
	// Readiness is the readiness score before and after; nil when neither
	// revision declares readiness.
	Readiness *ReadinessDelta `json:"readiness,omitempty"`
	// Compliance is the changed service's compliance as the snapshot read it
	// (a Compliance constant), "" when no snapshot was read.
	Compliance string `json:"compliance,omitempty"`
	// Vulnerabilities is the vulnerability verdict of the published revision
	// the change replaces (its baseline) as the snapshot read it; nil when no
	// snapshot was read.
	Vulnerabilities *Vulnerabilities `json:"vulnerabilities,omitempty"`
	// Refusals are the catalog refusals behind a blocked row and Suggestions
	// the fixes Pacto knows for its pacto.yaml, each at most MaxRefusals and
	// MaxSuggestions.
	Refusals         []refusal.Refusal `json:"refusals,omitempty"`
	RefusalsTotal    int               `json:"refusalsTotal,omitempty"`
	Suggestions      []Suggestion      `json:"suggestions,omitempty"`
	SuggestionsTotal int               `json:"suggestionsTotal,omitempty"`
	// Promotions are the environments merging promotes the row into, in
	// ladder order, each with the gates the promoter runs there.
	Promotions []Promotion `json:"promotions,omitempty"`
	// Behind is set when the golden path the service came from has a newer
	// version: an info line that never changes the gate or exit code.
	Behind *Behind `json:"behind,omitempty"`
}

// Promotion is one environment merging promotes a row into and the gates
// the promoter runs there.
type Promotion struct {
	Environment string `json:"environment"`
	Production  bool   `json:"production,omitempty"`
	Gates       []Gate `json:"gates,omitempty"`
}

// Gate is one promotion gate: Met is true or false when the plan can judge
// it, nil when only the promoter can.
type Gate struct {
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
	Met    *bool  `json:"met,omitempty"`
}

// The gate names of a Promotion. Approvals and the change window are the
// segment's rules, unread (Met nil) until the plan can read them.
const (
	GateImpact       = "impact gate"
	GateReadiness    = "readiness"
	GateApprovals    = "approvals"
	GateChangeWindow = "change window"
)

// Behind says a service came from an older version of its golden path:
// the golden path, the version service.origin names, the newest and the
// command that plans the upgrade.
type Behind struct {
	GoldenPath string `json:"goldenPath"`
	Version    string `json:"version"`
	Newest     string `json:"newest"`
	Upgrade    string `json:"upgrade"`
}

// GoldenPathChange is one golden path the change revises from From to To:
// the services created from each revision, the upgrade sampled over
// Sampled of Total of them (Conflicted of the sampled conflict in at least
// one file), per file, the template variable changes, the
// sensitive template files, the offerings added and removed and the files a
// new service gets.
type GoldenPathChange struct {
	Name             string            `json:"name"`
	From             string            `json:"from,omitempty"`
	To               string            `json:"to"`
	Usage            []Usage           `json:"usage,omitempty"`
	Sampled          int               `json:"sampled,omitempty"`
	Total            int               `json:"total,omitempty"`
	Conflicted       int               `json:"conflicted,omitempty"`
	Files            []UpgradeFile     `json:"files,omitempty"`
	Variables        *Changes          `json:"variables,omitempty"`
	Sensitive        []refusal.Refusal `json:"sensitive,omitempty"`
	OfferingsAdded   []string          `json:"offeringsAdded,omitempty"`
	OfferingsRemoved []string          `json:"offeringsRemoved,omitempty"`
	NewServiceFiles  []FileNote        `json:"newServiceFiles,omitempty"`
	// Unchecked names the parts the plan could not check (Unchecked…
	// constants): the comment reads each as unknown, never as clean.
	Unchecked []string `json:"unchecked,omitempty"`
}

// The parts of a golden-path change a plan may leave unchecked.
const (
	UncheckedUsage   = "usage"
	UncheckedUpgrade = "upgrade"
)

// unchecked reports whether the plan left part of g unchecked.
func (g GoldenPathChange) unchecked(part string) bool { return slices.Contains(g.Unchecked, part) }

// Usage is how many services a golden path revision created, and the first
// of their names.
type Usage struct {
	Revision string   `json:"revision"`
	Services int      `json:"services"`
	Names    []string `json:"names,omitempty"`
}

// UpgradeFile is one template file of an upgrade: how many sampled
// services merge it cleanly, how many conflict and the first of those.
type UpgradeFile struct {
	Path          string   `json:"path"`
	Clean         int      `json:"clean"`
	Conflict      int      `json:"conflict"`
	ConflictNames []string `json:"conflictNames,omitempty"`
}

// FileNote is one file a new service gets and what it holds.
type FileNote struct {
	Path string `json:"path"`
	Note string `json:"note,omitempty"`
}

// The bounds on a row's detail: a longer list keeps its first entries and
// its …Total field counts them all.
const (
	MaxConsumers   = 50
	MaxChanges     = 50 // per group
	MaxRefusals    = 50
	MaxSuggestions = 50
)

// Consumer is one service a row's change affects: its domain, its owner,
// the environments its targets run in, the impact confidence, the verdict
// (a Verdict constant) and whether it requires the changed service.
type Consumer struct {
	Service      string   `json:"service"`
	Domain       string   `json:"domain,omitempty"`
	Owner        string   `json:"owner,omitempty"`
	OwnerKey     string   `json:"ownerKey,omitempty"`
	Environments []string `json:"environments,omitempty"`
	Confidence   string   `json:"confidence"`
	Verdict      string   `json:"verdict"`
	// Why says why the verdict is what it is: the range it declares and the
	// version it excludes, a guarantee left unmet, else impact's note.
	Why      string `json:"why,omitempty"`
	Required bool   `json:"required"`
}

// The verdicts of a Consumer: impact's own ([impact.AffectedConsumer.Verdict]).
const (
	VerdictBreaks     = impact.VerdictBreaks
	VerdictCompatible = impact.VerdictCompatible
	VerdictUnknown    = impact.VerdictUnknown
)

// The compliance values of a Row.
const (
	ComplianceCompliant    = "compliant"
	ComplianceNonCompliant = "noncompliant"
	ComplianceInvalid      = "invalid"
	ComplianceWarning      = "warning"
	ComplianceUnknown      = "unknown"
	// ComplianceNotRunning: the snapshot holds a record of the changed
	// service that lists no target. Its badge reads "not running".
	ComplianceNotRunning = "notRunning"
)

// Vulnerabilities is a row's vulnerability verdict: affected (Open
// vulnerabilities no VEX or exception covers in trusted evidence),
// notAffected (none in the scan of LastScan) or unknown, with Reason
// (vuln's reasons, or notPublished for a service with no baseline in the
// snapshot and notRead for one no evidence was read for). Revision is the
// baseline's version.
type Vulnerabilities struct {
	Status   string    `json:"status"`
	Reason   string    `json:"reason,omitempty"`
	Revision string    `json:"revision,omitempty"`
	Open     int       `json:"open,omitempty"`
	LastScan time.Time `json:"lastScan,omitzero"`
}

// The statuses and the reasons of their own of Vulnerabilities.
const (
	VulnAffected     = "affected"
	VulnNotAffected  = "notAffected"
	VulnUnknown      = "unknown"
	VulnNotPublished = "notPublished"
	VulnNotRead      = "notRead"
)

// Changes is a row's semantic diff: breaking, compatible and potentially
// breaking (unknown) changes, each at most MaxChanges with its total.
type Changes struct {
	Breaking        []Change `json:"breaking,omitempty"`
	BreakingTotal   int      `json:"breakingTotal,omitempty"`
	Compatible      []Change `json:"compatible,omitempty"`
	CompatibleTotal int      `json:"compatibleTotal,omitempty"`
	Unknown         []Change `json:"unknown,omitempty"`
	UnknownTotal    int      `json:"unknownTotal,omitempty"`
}

// Change is one field-level change of a contract.
type Change struct {
	Path   string `json:"path"`
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

// ReadinessDelta is the readiness score before and after the change, the
// minimum score the new revision asks for (nil when a side declares none)
// and the checks whose status changed.
type ReadinessDelta struct {
	Before *int             `json:"before,omitempty"`
	After  *int             `json:"after,omitempty"`
	Min    *int             `json:"min,omitempty"`
	Checks []ReadinessCheck `json:"checks,omitempty"`
}

// ReadinessCheck is one readiness check whose status changed; "" is a side
// that does not declare it.
type ReadinessCheck struct {
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Suggestion is a fix for lines Line to EndLine of File in the pull
// request: Replace is the new text, Code the catalog code and Message why.
type Suggestion struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
	Replace string `json:"replace"`
}

// Carried is one field a registry decision names for a row: the record key
// (service.owner, dependencies[<name>] or dependencies[<name>].compatibility),
// its value, where the published value comes from (registry, pacto.yaml or
// derived), the decision kind (declared, accepted or derived), the decision
// record and its signer, the state (carried, overridden or dropped) and why
// a dropped one was dropped.
type Carried struct {
	Field  string `json:"field"`
	Value  string `json:"value"`
	From   string `json:"from"`
	Kind   string `json:"kind"`
	Record string `json:"record,omitempty"`
	Signer string `json:"signer,omitempty"`
	State  string `json:"state,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// The states of a Carried field.
const (
	CarriedCarried    = "carried"
	CarriedOverridden = "overridden"
	CarriedDropped    = "dropped"
)

// The outcomes of a row in publish mode.
const (
	StatePublished = "published"
	StateUnchanged = "unchanged"
	StateFailed    = "failed"
	StateBlocked   = "blocked"
	StateRefused   = "refused"
	// StateHeld is a publish run whose environment was not ready in time.
	StateHeld = "held"
)

// Impact is a row's gate and the text the IMPACT column prints.
type Impact struct {
	Gate     string   `json:"gate"` // impact.GateClear, GateBlocked or GateUnverified
	Text     string   `json:"text"`
	Blocking []string `json:"blocking,omitempty"`
	// Code is impact's gate code of a blocked row ([impact.Result.GateCode]),
	// "" for any other.
	Code string `json:"code,omitempty"`
	// Sources are the consumer sources that answered for the row, empty
	// when none did or impact never ran.
	Sources []string `json:"sources"`
	// Digest is the content digest of a content-addressed consumer source,
	// empty for a live or file source.
	Digest string `json:"digest"`
}

// The values of Plan.FailOn: breaking exits 1 on any blocked row, which
// includes a BREAKING change a declared consumer does not accept, running
// or not (D1); running exits 2 instead when every consumer that blocks a
// row is seen running nowhere; unverified exits 1 on an unverified plan too.
const (
	FailOnBreaking   = "breaking"
	FailOnRunning    = "running"
	FailOnUnverified = "unverified"
)

// FailOns are the values of Plan.FailOn, the default first.
var FailOns = []string{FailOnBreaking, FailOnRunning, FailOnUnverified}

// gate is r's gate as p.FailOn counts it: a row blocked only by declared
// consumers seen running nowhere is unverified under FailOnRunning. Every
// reader of the plan's verdict (the exit, the comment's heading, the
// check-run annotations, the .pactoignore hint) reads it, never
// r.Impact.Gate; the comment still names every broken consumer (D1).
func (p *Plan) gate(r Row) string {
	if p.FailOn == FailOnRunning && r.Impact.Code == impact.GateCodeConsumersDeclaredIncompatible {
		return impact.GateUnverified
	}
	return r.Impact.Gate
}

// Settle redacts every note, reason and error the plan carries, then sets
// its gate, exit code and reason from its rows as FailOn counts them (see
// [Plan.gate]): any blocked row exits 1, else any unverified row or
// unreadable folder 2 (1 under FailOnUnverified), else 0. No rows under
// root is unverified: nothing verified is not clear.
func (p *Plan) Settle(root string) {
	p.settle(root)
	p.Exit = p.exit(p.Exit)
}

// RowExit is the gate and exit code of row r alone, by the rule Settle
// applies to the whole plan: --explain exits with it.
func (p *Plan) RowExit(r Row) (string, int) {
	gate := p.gate(r)
	return gate, p.exit(map[string]int{impact.GateBlocked: 1, impact.GateUnverified: 2}[gate])
}

// exit is code as FailOn counts it: unverified (2) exits 1 under
// FailOnUnverified.
func (p *Plan) exit(code int) int {
	if p.FailOn == FailOnUnverified && code == 2 {
		return 1
	}
	return code
}

// settle is Settle before FailOnUnverified.
func (p *Plan) settle(root string) {
	p.redact()
	p.Gate, p.Exit, p.Reason = impact.GateClear, 0, ""
	if len(p.Rows) == 0 {
		p.Gate, p.Exit, p.Reason = impact.GateUnverified, 2, "unverified: no pacto.yaml under "+root
		return
	}
	count := map[string]int{}
	for i, r := range p.Rows {
		count[p.gate(r)]++
		if p.gate(r) == impact.GateBlocked {
			p.Rows[i].AddNote(ignoreHint(r.Dir)...)
		}
		if r.Impact.Sources == nil {
			p.Rows[i].Impact.Sources = []string{}
		}
	}
	switch {
	case count[impact.GateBlocked] > 0:
		p.Gate, p.Exit = impact.GateBlocked, 1
	case count[impact.GateUnverified] > 0:
		p.Gate, p.Exit = impact.GateUnverified, 2
	case p.Unreadable > 0:
		p.Gate, p.Exit = impact.GateUnverified, 2
		p.Reason = fmt.Sprintf("unverified: %s could not be read", words.Count(p.Unreadable, "folder", "folders"))
		return
	default:
		return
	}
	p.Reason = fmt.Sprintf("%s: %d of %s", p.Gate, count[p.Gate], words.Count(len(p.Rows), "service", "services"))
}

// testFolders hold test inputs, never a service to publish.
var testFolders = map[string]bool{"tests": true, "testdata": true, "scenarios": true}

// ignoreHint is the note naming the .pactoignore line that leaves out the
// test folder the slash path dir sits in, none when it sits in none.
func ignoreHint(dir string) []Note {
	parts := strings.Split(dir, "/")
	for i, part := range parts {
		if testFolders[part] {
			line := strings.Join(parts[:i+1], "/") + "/"
			return []Note{{Says: "a test folder", Means: "a test input read as a service holds the gate like one",
				Do: "if it is no service, add " + line + " to .pactoignore to leave it out"}}
		}
	}
	return nil
}

// SettlePublish redacts the plan, then sets a publish run's gate, exit code
// and reason from its rows: 1 when the run was refused, found no pacto.yaml
// under root, skipped a folder it could not read (a service there may have
// changed) or any row failed, was blocked or refused, else 0. Publish mode
// never exits 2: an unverified impact never stops a publish, the version
// rule and later gates protect consumers.
func (p *Plan) SettlePublish(root string) {
	p.redact()
	bad := 0
	for i, r := range p.Rows {
		if r.State == StateBlocked {
			p.Rows[i].AddNote(ignoreHint(r.Dir)...)
		}
		if r.State == StateFailed || r.State == StateBlocked || r.State == StateRefused {
			bad++
		}
	}
	p.Gate, p.Exit, p.Reason = StatePublished, 0, ""
	switch {
	case p.Refused != "":
		p.Gate, p.Exit, p.Reason = StateRefused, 1, "refused: "+p.Refused
	case len(p.Rows) == 0:
		p.Gate, p.Exit, p.Reason = StateFailed, 1, "not published: no pacto.yaml under "+root
	case bad > 0:
		p.Gate, p.Exit, p.Reason = StateFailed, 1, fmt.Sprintf("not published: %d of %s", bad, words.Count(len(p.Rows), "service", "services"))
	case p.Unreadable > 0:
		p.Gate, p.Exit, p.Reason = StateFailed, 1, fmt.Sprintf("not published: %s could not be read", words.Count(p.Unreadable, "folder", "folders"))
	case p.Held != "":
		p.Gate, p.Exit, p.Reason = StateHeld, 1, "held: "+p.Held
	}
}

// redact passes every text a pull request or a source can shape through
// Redact, before any renderer, the JSON or a record file reads it: a step
// summary can be public.
func (p *Plan) redact() {
	redactAll(p.Notes)
	redactNotes(p.NoteDetail)
	redactAll(p.ConsumerSources)
	p.Registry.Value, p.Index, p.Refused, p.Held = Redact(p.Registry.Value), Redact(p.Index), Redact(p.Refused), Redact(p.Held)
	p.IndexRepository = Redact(p.IndexRepository)
	p.Environment = Redact(p.Environment)
	for i := range p.Snapshot.Sources {
		p.Snapshot.Sources[i].Name = Redact(p.Snapshot.Sources[i].Name)
	}
	for i := range p.Rows {
		r := &p.Rows[i]
		r.Impact.Text, r.Reason, r.Repository = Redact(r.Impact.Text), Redact(r.Reason), Redact(r.Repository)
		r.Published, r.Identity = Redact(r.Published), Redact(r.Identity)
		redactAll(r.Impact.Sources)
		redactAll(r.Impact.Blocking)
		redactAll(r.Notes)
		redactNotes(r.NoteDetail)
		redactAll(r.Errors)
		for j := range r.Carried {
			c := &r.Carried[j]
			c.Value, c.Reason, c.Signer, c.Record = Redact(c.Value), Redact(c.Reason), Redact(c.Signer), Redact(c.Record)
		}
		r.redactDetail()
	}
	p.PromotionsUnknown = Redact(p.PromotionsUnknown)
	for i := range p.GoldenPaths {
		p.GoldenPaths[i].redact()
	}
}

// redact redacts every text of a golden path change.
func (g *GoldenPathChange) redact() {
	g.Name = Redact(g.Name)
	for i := range g.Usage {
		redactAll(g.Usage[i].Names)
	}
	for i := range g.Files {
		g.Files[i].Path = Redact(g.Files[i].Path)
		redactAll(g.Files[i].ConflictNames)
	}
	if g.Variables != nil {
		g.Variables.redact()
	}
	redactRefusals(g.Sensitive)
	redactAll(g.OfferingsAdded)
	redactAll(g.OfferingsRemoved)
	for i := range g.NewServiceFiles {
		g.NewServiceFiles[i].Path, g.NewServiceFiles[i].Note = Redact(g.NewServiceFiles[i].Path), Redact(g.NewServiceFiles[i].Note)
	}
}

// redact redacts every path and reason of c.
func (c *Changes) redact() {
	for _, g := range [][]Change{c.Breaking, c.Compatible, c.Unknown} {
		for i := range g {
			g[i].Path, g[i].Reason = Redact(g[i].Path), Redact(g[i].Reason)
		}
	}
}

// redactRefusals redacts every text of fs in place.
func redactRefusals(fs []refusal.Refusal) {
	for i := range fs {
		f := &fs[i]
		f.Subject, f.Path, f.Message, f.Closest = Redact(f.Subject), Redact(f.Path), Redact(f.Message), Redact(f.Closest)
		f.CLI, f.MCP = Redact(f.CLI), Redact(f.MCP)
	}
}

// redactDetail redacts every text of a row's detail.
func (r *Row) redactDetail() {
	for i := range r.Consumers {
		c := &r.Consumers[i]
		c.Service, c.Domain, c.Owner, c.OwnerKey = Redact(c.Service), Redact(c.Domain), Redact(c.Owner), Redact(c.OwnerKey)
		redactAll(c.Environments)
	}
	if r.Changes != nil {
		r.Changes.redact()
	}
	if r.Readiness != nil {
		for i := range r.Readiness.Checks {
			r.Readiness.Checks[i].Name = Redact(r.Readiness.Checks[i].Name)
		}
	}
	redactRefusals(r.Refusals)
	for i := range r.Suggestions {
		s := &r.Suggestions[i]
		s.File, s.Message, s.Replace = Redact(s.File), Redact(s.Message), Redact(s.Replace)
	}
	for i := range r.Promotions {
		pr := &r.Promotions[i]
		pr.Environment = Redact(pr.Environment)
		for j := range pr.Gates {
			pr.Gates[j].Detail = Redact(pr.Gates[j].Detail)
		}
	}
	if b := r.Behind; b != nil {
		b.GoldenPath, b.Upgrade = Redact(b.GoldenPath), Redact(b.Upgrade)
	}
}

// redactAll redacts each string of ss in place.
func redactAll(ss []string) {
	for i, s := range ss {
		ss[i] = Redact(s)
	}
}
