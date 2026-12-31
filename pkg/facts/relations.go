package facts

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Relations (unified audit round 17, rule 7 "related facts agree"): the rules
// that hold between DIFFERENT facts about one object or population, declared
// here once. A key answers one figure; a relation says how two or more of
// them must agree, so a surface that draws one of them can never contradict
// the other (a service with open problems whose To do says "Nothing to do",
// a ladder that names v1.2.0 beside a Stage header that cannot name it, a
// legend whose buckets do not add up to its headline). Each is enforced
// twice: Hold over every scope of the demo and scale fixtures for every
// persona (examples/demo relations_property_test.go), and the behavioural
// detector's rule 7 (e2e-functional/fact-divergence-lib.mjs), which reads
// this list (testdata/facts-relations.json) and holds every rendered page to
// it.
//
// The kinds:
//   - sum      Key is the sum of Parts over one scope (a headline and its breakdown, a legend and its total); a page
//     that draws the whole and two parts draws every part, adding up
//   - subset   every row of Parts[0] is a row of Key over one scope (a share is never more than its whole)
//   - share    subset, and a page that draws both with different figures says the share "of" its whole
//   - reason   every row of Key the caller is not asked about in Parts[0] is one MayOf refuses them: a problem in
//     Problems is a To do of its reader or one their owners fix, so a page never says "Nothing to do" over it
//   - opens    a figure of Key is a way to its rows: a page draws it as a link to the list of every one of them, so "13 to
//     look at" never sits over 5 chips with no way to the rest; and each row is one of Parts[0] over the environment the
//     object names (the Stages to look at in prod are Stages in prod)
//   - within   every row of Parts[0] over the scope is a row of Key over the whole fleet (a service's ladders are ladders the
//     platform map publishes); a page draws a service's set through data-state-of, one set on every page (oneword)
//   - unmoved  Key over every live scope reads the same whether a temporary environment (a preview of a draft) runs or not:
//     a preview never changes live facts. It compares two moments, so Hold has nothing to hold over one; the demo's
//     TestPreviewNeverMovesLiveFacts starts a preview and holds every unmoved relation across it
//   - oneword  each object Key's rows name has one state word, so every page that draws a state for it (the Requests list,
//     the request page, the service's data) draws that one word; the detector holds every page's data-state-of words
//     across pages to one per object
//   - addressed  Key is registered person-scoped (Def.PersonScoped: its answer depends on who reads it), so a page draws
//     its figure only in words addressed to its reader (you, your, To do), never as the fleet's; with Parts, every row of
//     Key is a row of Parts[0], the fleet's figure a fleet card draws instead (todo.decide is part of decisions.waiting).
//     Every other fact never reads its viewer (examples/demo TestFleetFactsIgnoreTheViewer). One per person-scoped key,
//     made from the registry itself (R17-04: "3 decisions wait at a gate" for Alice and 0 for Val on one Everything view)
//   - partition  Key over the whole fleet is Key over each business domain the fleet holds, plus the services with no domain
//     (fleet.NoBusinessDomain) and those whose domain Pacto cannot tell (fleet.UnknownBusinessDomain): each service is in
//     exactly one, so Home's figure is its domains' figures added up (an Invalid contract's service is of no known domain)
//   - names    every environment service.versionStates names a running version in is one status.perEnv's record of
//     names that version in: no surface says "a version Pacto cannot name" for a version the ladder names
//
// The kinds about a person's own flow (a form, a drawer, a draft, a Review, a next step) relate what the page shows to what
// its plan, its draft or its route holds, not one figure to another: they name no Key or Parts, Hold is nothing for them,
// and their Guard test holds them (lane flow, round 17):
//   - sent-draft        a sent draft is never offered again until its publish reads back
//   - pristine          a field shows an error only after input or submit; a default passes the server's validator
//   - review-from-plan  the Review states only what the plan does: what it resolves is the plan's own answer
//   - landing           every next step lands on a route at the reader's level, focused on what it names
//   - refresh           a background refresh never unmounts, resets or re-validates an open drawer or form
//   - once              a page says each fact and offers each action once (a list repeats on its rows by design)
//
// Every relation names Guard, the test that holds it ("<package dir>.<TestName>" for Go, "<file>: <test name>" for the
// dashboard's unit tests), and Check, the rule 7 check of the behavioural detector that holds it on the page ("" when a
// page it only reads cannot show it); TestRelationsAreEnforced fails a relation without both.
type Relation struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Key   string   `json:"key,omitempty"`
	Parts []string `json:"parts,omitempty"`
	// On is the scope the relation holds over: view (a team, a domain, an environment, a cluster, one service's
	// slice), person (the caller's own), service (object: one service's name), advisory (object: an advisory id),
	// audit (object: the Audit log's filters), environment (object: an environment's name; Parts are read over it as env)
	// or service-slice (service: one service's slice).
	On    string `json:"on"`
	Says  string `json:"says"`
	Guard string `json:"guard"`
	// Guards are the further tests that hold the relation on the flows its
	// Guard does not run, each named as Guard names its test.
	Guards []string `json:"guards,omitempty"`
	Check  string   `json:"check,omitempty"`
}

// wholeKey holds a within relation's key read over the whole fleet, apart from its part read under the same key.
const wholeKey = "\x00whole"

// The relation kinds.
const (
	RelSum       = "sum"
	RelSubset    = "subset"
	RelShare     = "share"
	RelReason    = "reason"
	RelNames     = "names"
	RelOpens     = "opens"
	RelUnmoved   = "unmoved"
	RelOneWord   = "oneword"
	RelAddressed = "addressed"
	RelWithin    = "within"
	RelPartition = "partition"

	RelSentDraft      = "sent-draft"
	RelPristine       = "pristine"
	RelReviewFromPlan = "review-from-plan"
	RelLanding        = "landing"
	RelRefresh        = "refresh"
	RelOnce           = "once"
)

// flowKinds are the kinds about a person's own flow: no figure to compute, held by their Guard and rule 7's page checks.
var flowKinds = []string{RelSentDraft, RelPristine, RelReviewFromPlan, RelLanding, RelRefresh, RelOnce}

// IsFlow says r is about a person's own flow, with no Key or Parts to compute.
func (r Relation) IsFlow() bool { return slices.Contains(flowKinds, r.Kind) }

// guardFacts is the property test that holds every relation between facts over the demo and scale fixtures.
const guardFacts = "examples/demo.TestRelatedFactsAgree"

// guardPreview holds every unmoved relation across a preview it starts; guardOneWord holds a oneword relation's rows to
// one state word per object (rule 7's oneword check holds it across pages).
const (
	guardPreview = "examples/demo.TestPreviewNeverMovesLiveFacts"
	guardOneWord = "pkg/facts.TestRelationHoldNamesAndOneWord"
	// guardAddressed: no fleet fact reads its viewer, so every viewer-dependent figure is a person-scoped key's
	guardAddressed = "examples/demo.TestFleetFactsIgnoreTheViewer"
)

// addressed is one addressed relation per person-scoped key, in key order, with the fleet's figure its Def declares
// (Def.fleet) as its part; a key that declares its figure its own has none. TestPersonScopedKeysDeclareTheirFleetFigure
// fails a person-scoped key that declares neither.
func addressed() []Relation {
	var out []Relation
	for _, k := range Keys() {
		if !defs[k].PersonScoped() {
			continue
		}
		r := Relation{ID: k + "=>addressed", Kind: RelAddressed, Key: k, Parts: []string{}, On: "person", Says: "your own figure is said to you, never drawn as the fleet's",
			Guard: guardAddressed, Check: RelAddressed}
		if f := defs[k].fleet; f != OwnFigure {
			r.Parts = []string{f}
		}
		out = append(out, r)
	}
	return out
}

var relations = []Relation{
	{ID: "todo.view=sum", Kind: RelSum, Key: "todo.view", Parts: []string{"todo.decide", "todo.fix", "todo.review"}, On: "view", Says: "the To do is its Decide, Fix and Review", Guard: guardFacts, Check: RelSum},
	{ID: "todo.own=sum", Kind: RelSum, Key: "todo.own", Parts: []string{"todo.own.decide", "todo.own.fix", "todo.own.review"}, On: "person", Says: "your To do is its Decide, Fix and Review", Guard: guardFacts, Check: RelSum},
	{ID: "services=sum", Kind: RelSum, Key: "services", Parts: []string{"services.declared", "services.inferred"}, On: "view", Says: "the services are the declared and the inferred ones", Guard: guardFacts, Check: RelSum},
	{ID: "services.error=domains", Kind: RelPartition, Key: "services.error", On: "view", Says: "the fleet's erring services are its domains' erring services, with the ones of no domain and of an unknown domain", Guard: guardFacts, Guards: []string{"examples/demo.TestFactsUIFixture"}},
	{ID: "services.warning=domains", Kind: RelPartition, Key: "services.warning", On: "view", Says: "the fleet's services with a warning at worst are its domains', with the ones of no domain and of an unknown domain", Guard: guardFacts},
	{ID: "services.problem=sum", Kind: RelSum, Key: "services.problem", Parts: []string{"services.error", "services.warning"}, On: "view", Says: "a service with a problem has an error or a warning at worst, never both", Guard: guardFacts, Check: RelSum},
	{ID: "offerings.declared=sum", Kind: RelSum, Key: "offerings.declared", Parts: []string{"offerings.requestable", "offerings.unavailable"}, On: "person", Says: "the declared offerings are the ones you can add and the ones you cannot", Guard: guardFacts, Check: RelSum},
	{ID: "offerings.notAvailable=sum", Kind: RelSum, Key: "offerings.notAvailable", Parts: []string{"offerings.unavailable", "offerings.found"}, On: "person", Says: "Not available to you is the declared ones you cannot add and what Pacto found running", Guard: guardFacts, Check: RelSum},
	{ID: "offerings.all=sum", Kind: RelSum, Key: "offerings.all", Parts: []string{"offerings.requestable", "offerings.notAvailable"}, On: "person", Says: "the catalog is what you can add and what you cannot", Guard: guardFacts, Check: RelSum},
	{ID: "audit.events=sum", Kind: RelSum, Key: "audit.events", Parts: auditGroupKeys(), On: "audit", Says: "the Audit log's legend adds up to its heading", Guard: guardFacts, Check: RelSum},
	// R17-01: the advisory's legend omitted the services running outside production, so it added up to 2 of 3 affected
	{ID: "cve.affected=sum", Kind: RelSum, Key: "cve.affected", Parts: []string{"cve.production", "cve.runningElsewhere", "cve.idle"}, On: "advisory", Says: "the services an advisory affects run in production, run elsewhere or run nowhere", Guard: guardFacts, Check: RelSum},
	{ID: "todo.fix<problems.open", Kind: RelSubset, Key: "problems.open", Parts: []string{"todo.fix"}, On: "view", Says: "every problem you are asked to fix is an open problem", Guard: guardFacts, Check: RelSubset},
	{ID: "todo.own<todo.view", Kind: RelSubset, Key: "todo.view", Parts: []string{"todo.own"}, On: "person", Says: "your own To do is part of the To do of every team", Guard: guardFacts, Check: RelSubset},
	// R17-13: "over 80 promotions" beside "Promotions 114": the lead time is taken over the promotions that measured one
	{ID: "metric.leadTime<metric.promotions", Kind: RelShare, Key: "metric.promotions", Parts: []string{"metric.leadTime"}, On: "view", Says: "the lead time is taken over the promotions that measured one, said as a share of all of them", Guard: guardFacts, Check: RelShare},
	// R17-02: orders-service had two Problem cards and a To do that said "Nothing to do on orders-service"
	{ID: "problems.open=>todo.fix", Kind: RelReason, Key: "problems.open", Parts: []string{"todo.fix"}, On: "view", Says: "a problem in Problems is a To do of its reader, or one its owners fix, said with who they are", Guard: guardFacts, Check: RelReason},
	// R17-02, R17-03: the orders-service prod Stage said "a version Pacto cannot name" beside a ladder naming v1.2.0
	{ID: "service.versionStates=>status.perEnv", Kind: RelNames, Key: "service.versionStates", Parts: []string{"status.perEnv"}, On: "service", Says: "the version a service runs in an environment is the one its status there names", Guard: guardFacts, Check: RelNames},
	// R17-01: Delivery's prod box said "13 to look at" over 5 chips, with no way to the rest
	{ID: "environment.attention=>opens", Kind: RelOpens, Key: "environment.attention", Parts: []string{"delivery.stages"}, On: "environment", Says: "the Stages to look at in an environment are Stages there, and a link to every one of them", Guard: guardFacts, Check: RelOpens},
	// R17-02: a draft running in a preview turned payments-webhooks' live Runtime conforms to Problem and raised the To do
	{ID: "findings.open~preview", Kind: RelUnmoved, Key: "findings.open", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never changes the open findings of what runs live", Guard: guardPreview},
	{ID: "problems.open~preview", Kind: RelUnmoved, Key: "problems.open", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never changes the open problems of what runs live", Guard: guardPreview},
	{ID: "services.problem~preview", Kind: RelUnmoved, Key: "services.problem", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never changes which live services have a problem", Guard: guardPreview},
	{ID: "todo.fix~preview", Kind: RelUnmoved, Key: "todo.fix", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never adds a live problem to fix", Guard: guardPreview},
	{ID: "status.perEnv~preview", Kind: RelUnmoved, Key: "status.perEnv", Parts: []string{"delivery.temporary"}, On: "service", Says: "a preview never changes the status of a live environment", Guard: guardPreview},
	{ID: "service.versionStates~preview", Kind: RelUnmoved, Key: "service.versionStates", Parts: []string{"delivery.temporary"}, On: "service", Says: "a preview never changes what runs in a live environment", Guard: guardPreview},
	// R17-02: the Requests list said "Creating, step 3 of 4" for a request its service page called "Claimed, not created"
	{ID: "service.claims=oneword", Kind: RelOneWord, Key: "service.claims", Parts: []string{"service.claims"}, On: "service", Says: "a request reads one state word on the Requests list, its page and its service's page", Guard: guardOneWord, Check: RelOneWord},
	{ID: "sent-draft", Kind: RelSentDraft, On: "flow", Says: "a sent draft is never offered again until its publish reads back",
		Guard: "src/app/data/draftStore.sent.property.test.ts: every draft kind has a value here"},
	{ID: "pristine", Kind: RelPristine, On: "flow", Says: "a field shows an error only after input or submit; a default passes the server's validator",
		Guard: "pkg/dashboard.TestEveryPlanFieldReachesThePlanEmpty", Check: RelPristine},
	{ID: "review-from-plan", Kind: RelReviewFromPlan, On: "flow", Says: "the Review states only what the plan does: what it resolves is the plan's own answer",
		Guard:  "pkg/block.TestPlanResolvesIsTheHeadsFindingsItDrops",
		Guards: []string{"pkg/block.TestPlanSaysWhatItDoes", "src/app/views/arrives/CombineResult.test.ts: plans one offering change with parts"}},
	{ID: "landing", Kind: RelLanding, On: "flow", Says: "every next step lands on a route at the reader's level, focused on what it names",
		Guard: "src/app/views/home/cause.registry.test.ts: every conformance check names its own fix", Check: RelLanding},
	{ID: "refresh", Kind: RelRefresh, On: "flow", Says: "a background refresh never unmounts, resets or re-validates an open drawer or form",
		Guard: "src/app/RenderView.test.ts: refreshes 20 times", Check: RelRefresh},
	{ID: "once", Kind: RelOnce, On: "flow", Says: "a page says each fact and offers each action once",
		Guard: "e2e-functional/fact-divergence-probe.mjs: a page says one restriction twice", Check: RelOnce},
	// R17-03: pay-agent was one ladder on its page and its Stage page, two on Delivery
	{ID: "ladders.service<ladders", Kind: RelWithin, Key: "ladders", Parts: []string{"ladders"}, On: "service-slice", Says: "the ladders a service follows are ladders the platform map publishes, one set on its page, its Stage page and Delivery", Guard: guardFacts, Check: RelOneWord},
}

// Relations is every declared relation, in declaration order.
func Relations() []Relation {
	return append(slices.Clone(relations), addressed()...)
}

// Hold is every way r fails over in at s, each a sentence; none when it
// holds or does not apply. judged is false when r does not apply at s (a key
// s does not scope, a fact that refuses the request or an unknown fact, a
// flow relation): nothing was checked there, so a property test never counts
// that scope as held. An error is a read that failed.
func (r Relation) Hold(in Input, s Scope) (bad []string, judged bool, err error) {
	if r.IsFlow() {
		return nil, false, nil // a flow relation computes no figure: its Guard and rule 7 hold it
	}
	got, ok, err := r.read(in, s)
	if !ok || err != nil {
		return nil, false, err
	}
	at := fmt.Sprintf("%s over %+v", r.ID, s)
	switch r.Kind {
	case RelSum:
		return holdSum(r, got, at), true, nil
	case RelSubset, RelShare, RelOpens, RelAddressed, RelWithin:
		return holdRows(r, got, at), true, nil
	case RelOneWord:
		return holdOneWord(got[r.Key], at), true, nil
	case RelReason:
		return holdReason(in, s, r, at, got[r.Parts[0]])
	case RelNames:
		return holdNames(got[r.Key], got[r.Parts[0]], at), true, nil
	case RelPartition:
		return holdPartition(in, r, s, got[r.Key], at)
	}
	return nil, false, nil // a kind Hold has no rule for checks nothing
}

// read is r's key and parts computed at s, by name; not ok when r does not
// apply there (a key s does not scope, a fact that refuses the request or an
// unknown fact, never a disagreement). An opens relation reads its parts in
// the environment s.Object names.
func (r Relation) read(in Input, s Scope) (map[string]Fact, bool, error) {
	keys := append([]string{r.Key}, r.Parts...)
	got := map[string]Fact{}
	for i, k := range keys {
		ks := s
		if r.Kind == RelOpens && i > 0 {
			ks = Scope{Env: s.Object}
		}
		if r.Kind == RelWithin && i == 0 {
			ks = Scope{}
		}
		if err := checkScope(defs[k], ks); err != nil {
			return nil, false, nil
		}
		f, err := Compute(in, k, ks)
		var refused *Error
		if errors.As(err, &refused) {
			return nil, false, nil // a request the fact refuses (an object the caller cannot see) is no scope it holds over
		}
		if err != nil {
			return nil, false, err
		}
		if !f.Known {
			return nil, false, nil // unknown is never a disagreement: a surface says unknown for it
		}
		if r.Kind == RelWithin && i == 0 {
			got[wholeKey] = f // the whole fleet's, apart from the part read over the scope under the same key
			continue
		}
		got[k] = f
	}
	return got, true, nil
}

// holdPartition: over the whole fleet, r.Key's total is r.Key's totals over
// every business domain the fleet holds, no domain and an unknown one added
// up. A narrower scope is no partition of the fleet: nothing is judged there.
func holdPartition(in Input, r Relation, s Scope, whole Fact, at string) ([]string, bool, error) {
	if s != (Scope{}) {
		return nil, false, nil
	}
	doms := []string{fleet.NoBusinessDomain, fleet.UnknownBusinessDomain}
	for _, sv := range in.Q.SnapshotForSerialization().Services {
		if sv.BusinessDomain != "" && !slices.Contains(doms, sv.BusinessDomain) {
			doms = append(doms, sv.BusinessDomain)
		}
	}
	n := 0
	for _, d := range doms {
		f, err := Compute(in, r.Key, Scope{Domain: d})
		if err != nil || !f.Known {
			return nil, false, err // a domain unread is no disagreement
		}
		n += f.Total
	}
	if n != whole.Total {
		return []string{fmt.Sprintf("%s: %s is %d over the fleet, over its domains (no domain and an unknown one with them) %d", at, r.Key, whole.Total, n)}, true, nil
	}
	return nil, true, nil
}

// holdSum: r.Key's total is its parts' totals added up.
func holdSum(r Relation, got map[string]Fact, at string) []string {
	n := 0
	for _, p := range r.Parts {
		n += got[p].Total
	}
	if whole := got[r.Key]; n != whole.Total {
		return []string{fmt.Sprintf("%s: %s is %d, its parts add up to %d", at, r.Key, whole.Total, n)}
	}
	return nil
}

// holdRows: every row of the smaller fact is a row of the larger one. A
// subset or share relation's first part sits inside its key; an opens or
// addressed relation's key sits inside its first part, and an addressed key
// must be a person-scoped fact.
func holdRows(r Relation, got map[string]Fact, at string) []string {
	if r.Kind == RelAddressed && !defs[r.Key].PersonScoped() {
		return []string{fmt.Sprintf("%s: %s is drawn as the reader's own, and no person-scoped fact", at, r.Key)}
	}
	if len(r.Parts) == 0 {
		return nil
	}
	sub, sup := r.Parts[0], r.Key
	if r.Kind == RelOpens || r.Kind == RelAddressed {
		sub, sup = sup, sub
	}
	if r.Kind == RelWithin {
		sup = wholeKey
	}
	var out []string
	for _, row := range got[sub].Rows {
		if !slices.Contains(got[sup].Rows, row) {
			out = append(out, fmt.Sprintf("%s: %s row %q is no row of %s", at, sub, row, sup))
		}
	}
	return out
}

// holdReason: every row of r.Key's asks the caller is not asked in asked is one MayOf refuses them; not judged when
// the asks are unknown. Asks reads no row for a caller nobody identified (known false), so the caller below is always one.
func holdReason(in Input, s Scope, r Relation, at string, asked Fact) ([]string, bool, error) {
	all, _, known, err := defs[r.Parts[0]].Asks(in, s)
	if err != nil || !known {
		return nil, false, err
	}
	var out []string
	for _, a := range all {
		if !slices.Contains(asked.Rows, a.Row) && MayOfObject(*in.Live.Caller, a.Owner, a.Verb).Allowed {
			out = append(out, fmt.Sprintf("%s: %q is an open problem the caller may fix, and no row of %s", at, a.Row, r.Parts[0]))
		}
	}
	return out, true, nil
}

// holdNames: every "<version>\trunning\t<env,...>" row of versions is a "<env>: version=<version> ..." row of status.
func holdNames(versions, status Fact, at string) []string {
	named := map[string]string{}
	for _, row := range status.Rows {
		env, rest, _ := strings.Cut(row, ": ")
		for _, f := range strings.Fields(rest) {
			if v, ok := strings.CutPrefix(f, "version="); ok {
				named[env] = v
			}
		}
	}
	var out []string
	for _, row := range versions.Rows {
		parts := strings.Split(row, "\t")
		if len(parts) != 3 || parts[1] == "older" || parts[1] == "next" || parts[2] == "" {
			continue
		}
		for _, env := range strings.Split(parts[2], ",") {
			if !slices.Contains(strings.Split(named[env], ","), parts[0]) {
				out = append(out, fmt.Sprintf("%s: version %s runs in %s, its status there names %q", at, parts[0], env, named[env]))
			}
		}
	}
	return out
}

// holdOneWord: no object (a row's first tab-separated field) of f reads two words (its last field).
func holdOneWord(f Fact, at string) []string {
	said := map[string]string{}
	var out []string
	for _, row := range f.Rows {
		parts := strings.Split(row, "\t")
		obj, word := parts[0], parts[len(parts)-1]
		if was, ok := said[obj]; ok && was != word {
			out = append(out, fmt.Sprintf("%s: %s reads %q and %q", at, obj, was, word))
		}
		said[obj] = word
	}
	return out
}
