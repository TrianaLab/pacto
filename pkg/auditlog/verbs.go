package auditlog

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// Verb is what a person asks the Audit log about who did ("who approved
// payments", the dashboard palette's question): the events whose action
// (io.pacto.action) is one of Actions, as the writers spell it (a delivery
// record's operation type, an approval's decision, the browser demo's past
// tense), and, for an event that names no action, the events whose kind
// starts with one of Kinds (a pushed bundle names none).
type Verb struct {
	Actions []string
	Kinds   []string
}

// Verbs is every verb the Audit log answers, the one vocabulary of them:
// the did filter reads it (Filter.Verbs), the dashboard serves its names as
// that filter's values, and verbs_test.go holds each to the records the live
// writers make. A verb that names any change (changed, edited) is no verb:
// it leaves the log open.
var Verbs = map[string]Verb{
	"approved":  {Actions: []string{"approve", "approved", "exception approved", "break-glass approved"}},
	"rejected":  {Actions: []string{"reject", "rejected", "refused"}},
	"promoted":  {Actions: []string{"promote", "promoted"}},
	"deployed":  {Actions: []string{"promote", "promoted"}},
	"froze":     {Actions: []string{"freeze", "froze"}},
	"unfroze":   {Actions: []string{"unfreeze", "unfroze"}},
	"deleted":   {Actions: []string{"delete-data", "deleted"}},
	"published": {Actions: []string{"published", "proposed", "imported"}, Kinds: []string{"application/vnd.pacto.bundle.", "application/vnd.pacto.block."}},
	"signed":    {Actions: []string{"signed"}, Kinds: []string{"application/vnd.dev.sigstore."}},
}

// Did reports whether e is one of the events verb names; an unknown verb
// names none.
func Did(verb string, e *ociindex.Entry) bool {
	v, ok := Verbs[verb]
	if !ok {
		return false
	}
	if e.Action != "" {
		return slices.Contains(v.Actions, e.Action)
	}
	return slices.ContainsFunc(v.Kinds, func(k string) bool { return strings.HasPrefix(e.Kind, k) })
}

// CheckVerbs refuses a verb the Audit log does not answer, naming the ones it
// does: every surface that takes verbs (the dashboard's did, pacto fleet audit
// --did, pacto_fleet_audit did) asks it.
func CheckVerbs(verbs []string) error {
	for _, v := range verbs {
		if _, ok := Verbs[v]; !ok {
			return fmt.Errorf("the Audit log answers no verb %q: use %s", v, VerbNames())
		}
	}
	return nil
}

// VerbNames is every verb the Audit log answers, sorted and comma-joined, as
// the surfaces that take them name them.
func VerbNames() string { return strings.Join(slices.Sorted(maps.Keys(Verbs)), ", ") }
