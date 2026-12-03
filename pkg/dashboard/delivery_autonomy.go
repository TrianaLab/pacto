package dashboard

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// ── the path to autonomy ───────────────────────────────────────────────
//
// How far each Stage has climbed the autonomy ladder (observe, advise,
// auto-nonbreaking, autonomous), what Pacto proposes next and what stands in
// the way. The dashboard only reads: a level moves through a proposed and
// approved operation, and a fix is a command or snippet a person copies.

// AutonomyBlocker is one thing that keeps a Stage from the next level.
type AutonomyBlocker struct {
	Kind    string `json:"kind" doc:"missing-contract, undeclared-range, unlabelled-apply-ref, no-observed-digest, no-record-store, needs-verified, needs-cleared-breaking, incident or partial-graph"`
	Subject string `json:"subject" doc:"The service, consumer or caller it is about"`
	Message string `json:"message,omitempty"`
	// Stages names the Stages (namespace/name) whose proposal lists it; none
	// for an uncontracted caller only the fleet snapshot saw.
	Stages []string    `json:"stages,omitempty"`
	Fix    *BlockerFix `json:"fix,omitempty"`
}

// BlockerKind is how many blockers of one kind match, over every page, so a
// page that shows a few of them can say how many there are.
type BlockerKind struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// BlockerFix is what a person copies to clear a blocker. The dashboard never
// runs it.
type BlockerFix struct {
	Command string `json:"command,omitempty" doc:"A shell command to run"`
	Snippet string `json:"snippet,omitempty" doc:"YAML to add to a contract"`
}

// AutonomyProposal is the next level Pacto proposes for a Stage, or why not.
type AutonomyProposal struct {
	Level    string            `json:"level,omitempty" doc:"Empty: nothing to propose yet"`
	Evidence []string          `json:"evidence,omitempty" doc:"The digests or operations that earned it"`
	Blockers []AutonomyBlocker `json:"blockers,omitempty"`
}

// ShadowDecision is what Pacto would have done with one candidate on an
// observe Stage, and what GitOps then did. It is advisory status, not a
// signed record.
type ShadowDecision struct {
	Candidate    string   `json:"candidate"`
	From         string   `json:"from,omitempty"`
	Predicted    string   `json:"predicted" doc:"Proceeds, Held, Rejected or Waits, as a fully automatic Stage would have"`
	Decision     string   `json:"decision,omitempty" doc:"The decision a person would have been asked: approve or accept-unknown"`
	Owners       []string `json:"owners,omitempty"`
	Question     string   `json:"question,omitempty"`
	IntentDigest string   `json:"intentDigest,omitempty"`
	PlannedAt    string   `json:"plannedAt,omitempty"`
	ObservedAt   string   `json:"observedAt,omitempty" doc:"When GitOps' source reported this candidate; not when it rolled out"`
	Verification string   `json:"verification,omitempty"`
}

// stageLadder is the part of a Stage's status the ladder writes.
type stageLadder struct {
	Level    string            `json:"level"`
	Proposal *AutonomyProposal `json:"proposal"`
	Shadow   []ShadowDecision  `json:"shadow"`
	Stream   struct {
		Concluded []ladderConcluded `json:"concluded"`
	} `json:"stream"`
}

// ladderConcluded is how one operation in a Stage's window concluded.
type ladderConcluded struct {
	Type    string `json:"type"`
	Person  bool   `json:"person"`
	Outcome string `json:"outcome"`
}

// uncontractedCaller is a workload seen calling a contracted service that no
// contract describes.
type uncontractedCaller struct {
	Caller    string `json:"caller"`
	ToService string `json:"toService"`
}

// ladderOf maps the Stage's typed ladder status onto the dashboard's wire
// shape field by field: a JSON round trip of every Stage's status was most of
// the autonomy answer's time on a large fleet. Both are vars so tests can
// supply a ladder without building a whole status.
var (
	ladderOf       = ladderFrom
	uncontractedOf = func(snap *fleet.FleetSnapshot) []uncontractedCaller {
		var out []uncontractedCaller
		for _, c := range snap.UncontractedCallers {
			out = append(out, uncontractedCaller{Caller: c.Caller, ToService: string(c.ToService)})
		}
		return out
	}
)

// AutonomyStage is one Stage's level, its proposal and its newest would-have
// decision.
type AutonomyStage struct {
	Namespace   string            `json:"namespace"`
	Stage       string            `json:"stage"`
	Service     string            `json:"service"`
	Environment string            `json:"environment"`
	Level       string            `json:"level,omitempty" doc:"observe, advise, auto-nonbreaking or autonomous; empty when the Stage does not report one"`
	Proposal    *AutonomyProposal `json:"proposal,omitempty"`
	LastShadow  *ShadowDecision   `json:"lastShadow,omitempty"`
	RaisedWith  string            `json:"raisedWith,omitempty" doc:"The open service-wide autonomy raise (an autonomy-ramp operation in the anchor Stage's namespace) that lifts this Stage together with the others of its service; set only when the caller can read the anchor Stage"`
}

// ContractShare is how many of the services Pacto has seen have a contract.
type ContractShare struct {
	Services            int `json:"services" doc:"Services with a contract"`
	UncontractedCallers int `json:"uncontractedCallers" doc:"Distinct workloads seen calling a contracted service with no contract of their own"`
}

// PromotionCount is how many promotions in the Stages' windows no person
// asked for or approved.
type PromotionCount struct {
	Count int `json:"count"`
	Of    int `json:"of" doc:"Succeeded promotions in the windows: the last 20 operations per Stage"`
	// Untyped is how many operations in the windows carry no type, so Pacto
	// cannot tell whether they were promotions.
	Untyped int `json:"untyped" doc:"Operations in the windows with no type: Pacto cannot tell whether they were promotions"`
}

// autonomyPage is how many Stages, and how many blockers, one page holds.
const autonomyPage = 25

type autonomyInput struct {
	PageQuery
	Blockers int `query:"blockers" minimum:"0" doc:"Where the page of blockers starts; limit and q apply to it too"`
	// Level is the figure's card: its count opens the Stages it counts.
	Level string `query:"level" enum:"observe,advise,auto-nonbreaking,autonomous,none" doc:"Keep only the Stages at this level; none keeps those that report no level the ladder knows. It narrows the Stages, never byLevel or the blockers"`
	// Service and Domain narrow the Stages and byLevel, like q.
	Service string `query:"service" doc:"Keep only the Stages of the service with exactly this name; it narrows byLevel too, never the blockers or promotionsWithoutPerson"`
	Domain  string `query:"domain" doc:"With service: the service's registry domain, empty for the default. A Stage that names another domain is left out; one that names none matches any"`
	ShowingInput
}

type autonomyOutput struct {
	Body struct {
		Listing
		Showing
		// Contracted is absent when the dashboard has no fleet snapshot.
		Contracted              *ContractShare    `json:"contracted,omitempty"`
		PromotionsWithoutPerson PromotionCount    `json:"promotionsWithoutPerson" doc:"Counted over every Stage, not only this page"`
		Stages                  []AutonomyStage   `json:"stages"`
		Page                    Page              `json:"page" doc:"Which Stages this page holds"`
		Blockers                []AutonomyBlocker `json:"blockers"`
		BlockersPage            Page              `json:"blockersPage" doc:"Which blockers this page holds, grouped by kind"`
		BlockerKinds            []BlockerKind     `json:"blockerKinds" doc:"How many blockers of each kind match, over every page, in page order"`
		CanMoveUp               int               `json:"canMoveUp" doc:"Stages, over every page, Pacto proposes a next level for"`
		ByLevel                 []LevelCount      `json:"byLevel" doc:"Stages at each level, over every page after q, service and domain: observe, advise, auto-nonbreaking, autonomous, then those that report none"`
	}
}

// LevelCount is how many Stages sit at one level of the autonomy ladder.
type LevelCount struct {
	Level  string `json:"level" doc:"observe, advise, auto-nonbreaking or autonomous; empty for Stages that report no level"`
	Stages int    `json:"stages"`
}

// ladderLevels are the ladder's levels, lowest first.
var ladderLevels = []string{"observe", "advise", "auto-nonbreaking", "autonomous", ""}

// countByLevel counts rows by level, every level present, in ladder order; a
// level the ladder does not know counts as none reported.
func countByLevel(rows []AutonomyStage) []LevelCount {
	out := make([]LevelCount, len(ladderLevels))
	for i, l := range ladderLevels {
		out[i].Level = l
	}
	for _, r := range rows {
		i := len(ladderLevels) - 1
		if l := levelOf(r); l != "none" {
			i = slices.Index(ladderLevels, l)
		}
		out[i].Stages++
	}
	return out
}

// levelOf is the level filter a row answers to: its level, or none when the
// ladder does not know it, so the filter lists exactly what countByLevel counts.
func levelOf(r AutonomyStage) string {
	if r.Level == "" || !slices.Contains(ladderLevels, r.Level) {
		return "none"
	}
	return r.Level
}

func (s *Server) deliveryAutonomy(ctx context.Context, in *autonomyInput) (*autonomyOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	stages, _, l, err := s.lists(ctx, api, false)
	if err != nil {
		return nil, err
	}
	stages, _, sh, err := s.showing(ctx, in.ShowingInput, stages, nil)
	if err != nil {
		return nil, err
	}
	var callers []uncontractedCaller
	out := &autonomyOutput{}
	if q := s.publishedQuery(ctx); q != nil {
		snap := q.SnapshotForSerialization()
		callers = uncontractedOf(snap)
		out.Body.Contracted = &ContractShare{Services: declaredServices(snap), UncontractedCallers: distinctCallers(callers)}
	}
	b := &out.Body
	b.Listing, b.Showing = l, sh
	rows, blockers, count := autonomy(stages, callers)
	// ponytail: one operations list in the dashboard's scope, best effort: a
	// caller who may not list it there sees no raisedWith, which claims
	// nothing. Per-namespace lists if that ever hides a raise people need.
	if ops, err := api.Operations(ctx, l.scope); err == nil {
		raisedWith(rows, ops, delivery.StagesByName(stages))
	}
	b.PromotionsWithoutPerson = count
	ofService := map[string]bool{}
	for _, st := range stages {
		ofService[delivery.StageKey(st.Metadata, st.Metadata.Name)] = delivery.OfService(st, in.Service, in.Domain)
	}
	rows = filter(rows, func(r AutonomyStage) bool {
		k := delivery.StageKey(delivery.ObjectMeta{Namespace: r.Namespace}, r.Stage)
		return ofService[k] && matches(in.Q, k, r.Service, r.Environment)
	})
	blockers = filter(blockers, func(x AutonomyBlocker) bool {
		return matches(in.Q, append([]string{x.Kind, x.Subject}, x.Stages...)...)
	})
	b.ByLevel = countByLevel(rows)
	if in.Level != "" {
		rows = filter(rows, func(r AutonomyStage) bool { return levelOf(r) == in.Level })
	}
	b.Stages, b.Page = pageOf(rows, in.Offset, in.Limit, autonomyPage)
	for _, r := range rows {
		if r.Proposal != nil && r.Proposal.Level != "" {
			b.CanMoveUp++
		}
	}
	b.BlockerKinds = []BlockerKind{}
	for _, x := range blockers { // sorted by kind, so one kind is one run
		if n := len(b.BlockerKinds); n > 0 && b.BlockerKinds[n-1].Kind == x.Kind {
			b.BlockerKinds[n-1].Count++
		} else {
			b.BlockerKinds = append(b.BlockerKinds, BlockerKind{Kind: x.Kind, Count: 1})
		}
	}
	b.Blockers, b.BlockersPage = pageOf(blockers, in.Blockers, in.Limit, autonomyPage)
	return out, nil
}

// raisedWith names, on each row a still open service-wide raise lifts, that
// raise; only when the caller listed its anchor Stage, so a raise on a Stage
// they cannot read is never named.
func raisedWith(rows []AutonomyStage, ops []delivery.OperationObject, byStage map[string]*delivery.StageObject) {
	with := map[string]string{}
	for _, o := range ops {
		if o.Spec.Type != delivery.TypeAutonomyRamp || o.Status.Phase == delivery.PhaseConcluded || byStage[o.Metadata.Namespace+"/"+o.Spec.Stage] == nil {
			continue
		}
		for _, k := range o.Spec.Params.Stages {
			with[k] = o.Metadata.Name
		}
	}
	for i, r := range rows {
		rows[i].RaisedWith = with[r.Namespace+"/"+r.Stage]
	}
}

func ladderFrom(st delivery.StageObject) stageLadder {
	ss := st.Status
	lad := stageLadder{Level: string(ss.Level)}
	if p := ss.Proposal; p != nil {
		lad.Proposal = &AutonomyProposal{Level: string(p.Level), Evidence: p.Evidence}
		for _, b := range p.Blockers {
			lad.Proposal.Blockers = append(lad.Proposal.Blockers, AutonomyBlocker{Kind: b.Kind, Subject: b.Subject, Message: b.Message})
		}
	}
	for _, sh := range ss.Shadow {
		lad.Shadow = append(lad.Shadow, ShadowDecision{Candidate: sh.Candidate, From: sh.From, Predicted: string(sh.Predicted),
			Decision: string(sh.Decision), Owners: sh.Owners, Question: sh.Question, IntentDigest: sh.IntentDigest,
			PlannedAt: sh.PlannedAt, ObservedAt: sh.ObservedAt, Verification: string(sh.Verification)})
	}
	for _, c := range ss.Stream.Concluded {
		lad.Stream.Concluded = append(lad.Stream.Concluded, ladderConcluded{Type: c.Type, Person: c.Person, Outcome: string(c.Outcome)})
	}
	return lad
}

func distinctCallers(cs []uncontractedCaller) int {
	seen := map[string]bool{}
	for _, c := range cs {
		seen[c.Caller] = true
	}
	return len(seen)
}

// autonomy folds the Stages and the uncontracted callers into the page.
func autonomy(stages []delivery.StageObject, callers []uncontractedCaller) ([]AutonomyStage, []AutonomyBlocker, PromotionCount) {
	rows, count := []AutonomyStage{}, PromotionCount{}
	byKey := map[[2]string]*AutonomyBlocker{}
	add := func(b AutonomyBlocker, stage, service string) {
		k := [2]string{b.Kind, b.Subject}
		have := byKey[k]
		if have == nil {
			have = &AutonomyBlocker{Kind: b.Kind, Subject: b.Subject, Message: b.Message}
			byKey[k] = have
		}
		if stage != "" && !slices.Contains(have.Stages, stage) {
			have.Stages = append(have.Stages, stage)
		}
		have.Fix = fixFor(have.Kind, have.Subject, service, have.Fix)
	}
	for _, st := range stages {
		lad := ladderOf(st)
		row := AutonomyStage{Namespace: st.Metadata.Namespace, Stage: st.Metadata.Name, Service: st.Spec.Service.Name,
			Environment: st.Spec.Environment, Level: lad.Level, Proposal: lad.Proposal}
		if len(lad.Shadow) > 0 {
			row.LastShadow = &lad.Shadow[0]
		}
		rows = append(rows, row)
		if lad.Proposal != nil {
			for _, b := range lad.Proposal.Blockers {
				add(b, delivery.StageKey(delivery.ObjectMeta{Namespace: row.Namespace}, row.Stage), row.Service)
			}
		}
		for _, c := range lad.Stream.Concluded {
			if c.Type == "" {
				count.Untyped++
			}
			if c.Type == delivery.TypePromote && c.Outcome == string(delivery.Succeeded) {
				count.Of++
				if !c.Person {
					count.Count++
				}
			}
		}
	}
	for _, c := range callers {
		add(AutonomyBlocker{Kind: "missing-contract", Subject: c.Caller,
			Message: c.Caller + " calls " + c.ToService + " at runtime but has no contract"}, "", "")
	}
	blockers := []AutonomyBlocker{}
	for _, b := range byKey {
		slices.Sort(b.Stages)
		blockers = append(blockers, *b)
	}
	slices.SortFunc(blockers, func(a, b AutonomyBlocker) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Subject, b.Subject))
	})
	slices.SortFunc(rows, func(a, b AutonomyStage) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Environment, b.Environment), cmp.Compare(a.Namespace, b.Namespace))
	})
	return rows, blockers, count
}

// namespaceName is a Kubernetes namespace name (an RFC 1123 label).
var namespaceName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// fixFor is what a person copies for a blocker: a pacto init command for a
// missing contract, a dependencies entry for a range the consumer does not
// declare. service is the Stage's service the blocker came from; an
// undeclared-range fix grows by one entry per service.
func fixFor(kind, subject, service string, have *BlockerFix) *BlockerFix {
	switch kind {
	case "missing-contract":
		_, ns, _, _, _ := fleet.ParseK8sCaller(subject)
		cmd := "pacto init --cluster --out ./pacto-drafts"
		// The caller name comes from telemetry, so only a Kubernetes namespace
		// name reaches the shell command a person copies.
		if namespaceName.MatchString(ns) {
			cmd = "pacto init --cluster --namespace " + ns + " --out ./pacto-drafts"
		}
		return &BlockerFix{Command: cmd}
	case "undeclared-range":
		if service == "" || have != nil && strings.Contains(have.Snippet, "- name: "+service+"\n") {
			return have
		}
		if have == nil {
			// Placeholders that do not parse as a range, so the copied
			// snippet fails validation until a person picks the versions.
			have = &BlockerFix{Snippet: "# in " + subject + "'s pacto.yaml\ndependencies:\n"}
		}
		have.Snippet += "  - name: " + service + "\n    ref: \"<where " + service + " is published>\"\n    required: true\n" +
			"    compatibility: \"<the " + service + " versions " + subject + " accepts>\"\n"
		return have
	}
	return have
}

// declaredServices counts the services a contract describes: an inferred
// service has none.
func declaredServices(snap *fleet.FleetSnapshot) int {
	n := 0
	for _, svc := range snap.Services {
		if !svc.Inferred() {
			n++
		}
	}
	return n
}
