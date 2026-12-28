package facts

// Relation is one relation between different facts about the same object or
// flow that every surface holds (unified audit round 17: the repeats were
// relations between facts, not one fact drawn twice). It is declared here
// once and enforced twice: Guard, the test that holds it over the data or the
// component it is about, and Check, the rule 7 check of the behavioural
// detector (pkg/dashboard/frontend/e2e-functional/fact-divergence-lib.mjs,
// "related facts agree") that holds it on every rendered page. A relation the
// detector cannot see on a page it only reads (a draft after its send, the
// Review of a plan) names no Check; its Guard holds it.
type Relation struct {
	ID   string
	Says string
	// Guard is the test that holds the relation: "<package dir>.<TestName>"
	// for Go, "<file>: <test name>" for the dashboard's unit tests.
	Guard string
	// Check is the rule 7 check that holds it on the page, "" for none.
	Check string
}

// Relations are the relations lane flow of round 17 declared: what a person
// in a form or flow reads about their own change.
var Relations = []Relation{
	{ID: "sent-draft", Says: "A sent draft is never offered again until its publish reads back.",
		Guard: "src/app/data/draftStore.sent.property.test.ts: every draft kind has a value here"},
	{ID: "pristine", Says: "A field shows an error only after input or submit; a default passes the server's validator.",
		Guard: "pkg/dashboard.TestAcceptVulnerabilityReasonIsThePlans", Check: "pristine"},
	{ID: "review-from-plan", Says: "The Review states only what the plan does: what it resolves is the plan's own answer.",
		Guard: "pkg/block.TestPlanResolves"},
	{ID: "landing", Says: "Every next step lands on a route at the reader's abstraction level, focused on what it names.",
		Guard: "src/app/views/home/cause.registry.test.ts: every conformance check names its own fix", Check: "landing"},
	{ID: "refresh", Says: "A background refresh never unmounts, resets or re-validates an open drawer or form.",
		Guard: "src/app/RenderView.test.ts: refreshes 20 times", Check: "refresh"},
}
