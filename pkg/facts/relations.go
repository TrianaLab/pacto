package facts

import (
	"errors"
	"fmt"
	"slices"
	"strings"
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
//   - unmoved  Key over every live scope reads the same whether a temporary environment (a preview of a draft) runs or not:
//     a preview never changes live facts. It compares two moments, so Hold has nothing to hold over one; the demo's
//     TestPreviewNeverMovesLiveFacts starts a preview and holds every unmoved relation across it
//   - oneword  each object Key's rows name has one state word, so every page that draws a state for it (the Requests list,
//     the request page, the service's data) draws that one word; the detector holds every page's data-state-of words
//     across pages to one per object
//   - names    every environment service.versionStates names a running version in is one status.perEnv's record of
//     names that version in: no surface says "a version Pacto cannot name" for a version the ladder names
type Relation struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Key   string   `json:"key"`
	Parts []string `json:"parts"`
	// On is the scope the relation holds over: view (a team, a domain, an environment, a cluster, one service's
	// slice), person (the caller's own), service (object: one service's name), advisory (object: an advisory id),
	// audit (object: the Audit log's filters) or environment (object: an environment's name; Parts are read over it as env).
	On   string `json:"on"`
	Says string `json:"says"`
}

// The relation kinds.
const (
	RelSum     = "sum"
	RelSubset  = "subset"
	RelShare   = "share"
	RelReason  = "reason"
	RelNames   = "names"
	RelOpens   = "opens"
	RelUnmoved = "unmoved"
	RelOneWord = "oneword"
)

var relations = []Relation{
	{ID: "todo.view=sum", Kind: RelSum, Key: "todo.view", Parts: []string{"todo.decide", "todo.fix", "todo.review"}, On: "view", Says: "the To do is its Decide, Fix and Review"},
	{ID: "todo.own=sum", Kind: RelSum, Key: "todo.own", Parts: []string{"todo.own.decide", "todo.own.fix", "todo.own.review"}, On: "person", Says: "your To do is its Decide, Fix and Review"},
	{ID: "services=sum", Kind: RelSum, Key: "services", Parts: []string{"services.declared", "services.inferred"}, On: "view", Says: "the services are the declared and the inferred ones"},
	{ID: "services.problem=sum", Kind: RelSum, Key: "services.problem", Parts: []string{"services.error", "services.warning"}, On: "view", Says: "a service with a problem has an error or a warning at worst, never both"},
	{ID: "offerings.declared=sum", Kind: RelSum, Key: "offerings.declared", Parts: []string{"offerings.requestable", "offerings.unavailable"}, On: "person", Says: "the declared offerings are the ones you can add and the ones you cannot"},
	{ID: "offerings.notAvailable=sum", Kind: RelSum, Key: "offerings.notAvailable", Parts: []string{"offerings.unavailable", "offerings.found"}, On: "person", Says: "Not available to you is the declared ones you cannot add and what Pacto found running"},
	{ID: "offerings.all=sum", Kind: RelSum, Key: "offerings.all", Parts: []string{"offerings.requestable", "offerings.notAvailable"}, On: "person", Says: "the catalog is what you can add and what you cannot"},
	{ID: "audit.events=sum", Kind: RelSum, Key: "audit.events", Parts: []string{"audit.events.pub", "audit.events.ok", "audit.events.warn", "audit.events.err", "audit.events.neutral"}, On: "audit", Says: "the Audit log's legend adds up to its heading"},
	// R17-01: the advisory's legend omitted the services running outside production, so it added up to 2 of 3 affected
	{ID: "cve.affected=sum", Kind: RelSum, Key: "cve.affected", Parts: []string{"cve.production", "cve.runningElsewhere", "cve.idle"}, On: "advisory", Says: "the services an advisory affects run in production, run elsewhere or run nowhere"},
	{ID: "todo.fix<problems.open", Kind: RelSubset, Key: "problems.open", Parts: []string{"todo.fix"}, On: "view", Says: "every problem you are asked to fix is an open problem"},
	{ID: "todo.own<todo.view", Kind: RelSubset, Key: "todo.view", Parts: []string{"todo.own"}, On: "person", Says: "your own To do is part of the To do of every team"},
	// R17-13: "over 80 promotions" beside "Promotions 114": the lead time is taken over the promotions that measured one
	{ID: "metric.leadTime<metric.promotions", Kind: RelShare, Key: "metric.promotions", Parts: []string{"metric.leadTime"}, On: "view", Says: "the lead time is taken over the promotions that measured one, said as a share of all of them"},
	// R17-02: orders-service had two Problem cards and a To do that said "Nothing to do on orders-service"
	{ID: "problems.open=>todo.fix", Kind: RelReason, Key: "problems.open", Parts: []string{"todo.fix"}, On: "view", Says: "a problem in Problems is a To do of its reader, or one its owners fix, said with who they are"},
	// R17-02, R17-03: the orders-service prod Stage said "a version Pacto cannot name" beside a ladder naming v1.2.0
	{ID: "service.versionStates=>status.perEnv", Kind: RelNames, Key: "service.versionStates", Parts: []string{"status.perEnv"}, On: "service", Says: "the version a service runs in an environment is the one its status there names"},
	// R17-01: Delivery's prod box said "13 to look at" over 5 chips, with no way to the rest
	{ID: "environment.attention=>opens", Kind: RelOpens, Key: "environment.attention", Parts: []string{"delivery.stages"}, On: "environment", Says: "the Stages to look at in an environment are Stages there, and a link to every one of them"},
	// R17-02: a draft running in a preview turned payments-webhooks' live Runtime conforms to Problem and raised the To do
	{ID: "findings.open~preview", Kind: RelUnmoved, Key: "findings.open", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never changes the open findings of what runs live"},
	{ID: "problems.open~preview", Kind: RelUnmoved, Key: "problems.open", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never changes the open problems of what runs live"},
	{ID: "services.problem~preview", Kind: RelUnmoved, Key: "services.problem", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never changes which live services have a problem"},
	{ID: "todo.fix~preview", Kind: RelUnmoved, Key: "todo.fix", Parts: []string{"delivery.temporary"}, On: "view", Says: "a preview never adds a live problem to fix"},
	{ID: "status.perEnv~preview", Kind: RelUnmoved, Key: "status.perEnv", Parts: []string{"delivery.temporary"}, On: "service", Says: "a preview never changes the status of a live environment"},
	{ID: "service.versionStates~preview", Kind: RelUnmoved, Key: "service.versionStates", Parts: []string{"delivery.temporary"}, On: "service", Says: "a preview never changes what runs in a live environment"},
	// R17-02: the Requests list said "Creating, step 3 of 4" for a request its service page called "Claimed, not created"
	{ID: "service.claims=oneword", Kind: RelOneWord, Key: "service.claims", Parts: []string{"service.claims"}, On: "service", Says: "a request reads one state word on the Requests list, its page and its service's page"},
}

// Relations is every declared relation, in declaration order.
func Relations() []Relation {
	return slices.Clone(relations)
}

// Hold is every way r fails over in at s, each a sentence; none when it
// holds or does not apply (a key s does not scope). An error is a read that
// failed.
func (r Relation) Hold(in Input, s Scope) ([]string, error) {
	keys := append([]string{r.Key}, r.Parts...)
	got := map[string]Fact{}
	for i, k := range keys {
		ks := s
		if r.Kind == RelOpens && i > 0 {
			ks = Scope{Env: s.Object}
		}
		if err := checkScope(defs[k], ks); err != nil {
			return nil, nil
		}
		f, err := Compute(in, k, ks)
		var refused *Error
		if errors.As(err, &refused) {
			return nil, nil // a request the fact refuses (an object the caller cannot see) is no scope it holds over
		}
		if err != nil {
			return nil, err
		}
		if !f.Known {
			return nil, nil // unknown is never a disagreement: a surface says unknown for it
		}
		got[k] = f
	}
	at := fmt.Sprintf("%s over %+v", r.ID, s)
	whole := got[r.Key]
	switch r.Kind {
	case RelSum:
		n := 0
		for _, p := range r.Parts {
			n += got[p].Total
		}
		if n != whole.Total {
			return []string{fmt.Sprintf("%s: %s is %d, its parts add up to %d", at, r.Key, whole.Total, n)}, nil
		}
	case RelSubset, RelShare, RelOpens:
		sub, sup := r.Parts[0], r.Key
		if r.Kind == RelOpens {
			sub, sup = sup, sub
		}
		var out []string
		for _, row := range got[sub].Rows {
			if !slices.Contains(got[sup].Rows, row) {
				out = append(out, fmt.Sprintf("%s: %s row %q is no row of %s", at, sub, row, sup))
			}
		}
		return out, nil
	case RelOneWord:
		return holdOneWord(whole, at), nil
	case RelReason:
		return holdReason(in, s, r, at, got[r.Parts[0]])
	case RelNames:
		return holdNames(got[r.Key], got[r.Parts[0]], at), nil
	}
	return nil, nil
}

// holdReason: every row of r.Key's asks the caller is not asked in asked is one MayOf refuses them.
// Asks reads no row for a caller nobody identified (known false), so the caller below is always one.
func holdReason(in Input, s Scope, r Relation, at string, asked Fact) ([]string, error) {
	all, _, known, err := defs[r.Parts[0]].Asks(in, s)
	if err != nil || !known {
		return nil, err
	}
	var out []string
	for _, a := range all {
		if !slices.Contains(asked.Rows, a.Row) && MayOfObject(*in.Live.Caller, a.Owner, a.Verb).Allowed {
			out = append(out, fmt.Sprintf("%s: %q is an open problem the caller may fix, and no row of %s", at, a.Row, r.Parts[0]))
		}
	}
	return out, nil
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
