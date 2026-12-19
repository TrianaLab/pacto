package fleet

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/finding"
)

// Provisioning attention codes.
const (
	codeProvisioningFailed        = "PROVISIONING_FAILED"
	codeProvisioningStale         = "PROVISIONING_STALE"
	codeProvisioningNonconformant = "PROVISIONING_NONCONFORMANT"
	codeProvisioningExpiring      = "PROVISIONING_EXPIRING"
	codeProvisioningNotReady      = "PROVISIONING_NOT_READY"
)

// provisionFixes reports whether a provision Operation fixes the item code
// raised for st where the provider's adapter runs: it re-provisions a failed
// resource, renews an expiring one and re-applies one that differs from its
// request. A stale or not-ready report waits on the provider, an unwired
// Secret is a workload edit and a wrapped workload stays observe-only.
func provisionFixes(code string, st ProvisioningStatus) bool {
	switch code {
	case codeProvisioningFailed, codeProvisioningExpiring:
		return true
	case codeProvisioningNonconformant:
		return st.Conformance == conformanceMismatch && st.Wrap == ""
	}
	return false
}

// expiringWindow is how long before its expiry a resource raises
// PROVISIONING_EXPIRING as a warning. ponytail: one fixed window; a
// per-offering window if an offering ever needs another.
const expiringWindow = 14 * 24 * time.Hour

// provisioningUseKey is one use a provider may report on: a consumer, the
// provider (its hidden key when the viewer may not see it) and the kind of use.
type provisioningUseKey struct {
	from, to ServiceKey
	via      string
	hidden   bool
}

// provisioningAttention reports each resource whose effective phase is Failed,
// each whose current signed report lists mismatches, each whose last report
// is stale and about the use's current consumer revision and each whose
// provider says it expires within expiringWindow or expired, and each that a
// current report says is Requested or Provisioning with the provider's reason,
// such as a composition's Composed False reason. A never-reported resource raises nothing: Unknown is every use's
// default. It reads the (possibly restricted) view: a hidden consumer's
// reports are gone, and a visible consumer's report about a provider the
// viewer may not see still raises its item, with the provider, adapter and
// external reference left out. Resource phase never feeds compliance.
func (q *Query) provisioningAttention() []AttentionItem {
	rels := map[provisioningUseKey][]*Relationship{}
	current := map[provisioningUseKey]*ContractRevision{}
	for i := range q.snap.Relationships {
		rel := &q.snap.Relationships[i]
		k, ok := provisioningAttentionKey(rel)
		if !ok {
			continue
		}
		rels[k] = append(rels[k], rel)
		if r := q.snap.Revisions[rel.FromRevision]; r != nil && (current[k] == nil || LessRevisionChrono(current[k], r)) {
			current[k] = r
		}
	}
	idx := q.provisioningIndex()
	var out []AttentionItem
	for k, rs := range rels {
		// The zero hint: attention never reads detected rows.
		statuses, _ := q.provisioningFor(OfferingUse{Consumer: q.serviceRef(k.from)}, rs, current[k], idx, provisioningHint{})
		for _, st := range statuses {
			if it, ok := q.provisioningItem(k, st, current[k]); ok {
				out = append(out, it)
			}
		}
	}
	slices.SortFunc(out, func(a, b AttentionItem) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

// provisioningAttentionKey is the use rel belongs to, when it is a declared
// dependency or configuration reference to a visible provider or to one
// Restrict hid.
func provisioningAttentionKey(rel *Relationship) (provisioningUseKey, bool) {
	if hiddenProviderEdge(rel, rel.FromService) {
		return provisioningUseKey{rel.FromService, rel.hiddenTo, rel.Type, true}, true
	}
	if offeringRelationship(rel, "") && ConsumesEdge(*rel) {
		return provisioningUseKey{rel.FromService, rel.ToService, rel.Type, false}, true
	}
	return provisioningUseKey{}, false
}

// provisioningItem is the attention item for one status, if it needs one.
func (q *Query) provisioningItem(k provisioningUseKey, st ProvisioningStatus, current *ContractRevision) (AttentionItem, bool) {
	consumer := q.snap.Services[k.from]
	it := AttentionItem{Entity: serviceEntityRef(consumer), Service: string(k.from), Category: categoryProvisioning, Source: st.Source}
	var state string
	it.Severity, it.Code, it.Summary, state = provisioningItemKind(st, current, consumer.Name, q.snap.GeneratedAt)
	if it.Code == "" {
		return AttentionItem{}, false
	}
	where := " in " + cmp.Or(st.Environment, "default")
	if st.Entry != "" {
		where += " for " + st.Entry
	}
	providerName := "a hidden provider"
	if !k.hidden {
		providerName = q.snap.Services[k.to].Name
	}
	it.Label = consumer.Name + ": " + providerName + where + state
	it.Reason, it.NextStep = provisioningAttentionReason(st, k.hidden, where), provisioningNextStep(st, k.hidden)
	if w, ok := finding.CaseWords(it.Code, it.Summary, consumer.Name); ok && !k.hidden {
		// the finding catalog's sentence and fix, which every surface reads (the label keeps the provider's state)
		it.Reason, it.NextStep = w.Say, w.Fix
	}
	switch {
	case k.hidden:
	case provisionFixes(it.Code, st):
		it.NextAction = provisionAction(consumer.Name, st.Environment)
	case it.Code == codeProvisioningNonconformant:
		// an unwired Secret is fixed in the contract: the version that reads it, or its keys mapped
		it.NextAction = editContract()
	}
	return it, true
}

// provisioningItemKind is the severity, code, summary and label state of the
// attention item st of consumer's resource needs; an empty code when it
// needs none.
func provisioningItemKind(st ProvisioningStatus, current *ContractRevision, consumer string, now time.Time) (severity, code, summary, state string) {
	switch {
	case st.Phase == "Failed":
		return severityError, codeProvisioningFailed, "Resource failed to provision", " is Failed"
	case st.Conformance == conformanceMismatch:
		return mismatchItemKind(st)
	case st.Wrap == evidence.WrapValuesUnobservable && len(st.Mismatches) > 0:
		return severityWarning, string(finding.CodeWrapValuesUnobservable), "Wrapped release's values cannot be read",
			" stays observe-only: its render differs from the values captured at draft at " + strings.Join(st.Mismatches, ", ") +
				" (evidence captured when the draft was made, not a verdict); re-capture the draft from what runs now, " +
				"or edit the wrap's values to match, and the switch is offered for a person"
	case st.Stale && reportsRevision(st, current):
		return severityWarning, codeProvisioningStale, "Resource status is stale", " has a stale report"
	case st.ExpiresAt != nil && !st.ExpiresAt.After(now):
		return severityError, codeProvisioningExpiring, "Resource expired", " expired " + st.ExpiresAt.UTC().Format(time.RFC3339)
	case st.ExpiresAt != nil && st.ExpiresAt.Sub(now) <= expiringWindow:
		return severityWarning, codeProvisioningExpiring, "Resource expires soon", " expires " + st.ExpiresAt.UTC().Format(time.RFC3339)
	case (st.Phase == "Requested" || st.Phase == "Provisioning") && st.Reason != "":
		// The effective phase is the reported one only for a current report,
		// so Reason is the provider's own words here, never Pacto's.
		// A hidden provider's reason is dropped by Restrict, so this never
		// names it.
		return severityWarning, codeProvisioningNotReady, "Resource is not ready", " is not ready: " + st.Reason
	case st.Wired == wiredNo:
		// No new code: an unwired Secret is the provisioning family's
		// nonconformance, with its own reason line. Last, so it never hides
		// an expiry or a stale or not-ready report about the same resource.
		return severityWarning, codeProvisioningNonconformant, "Workload does not read its connection Secret",
			" is Ready, and no workload of " + consumer + " references its connection Secret"
	}
	return "", "", "", ""
}

// reportsRevision reports whether st reports on current, the consumer's
// current revision; false when either is unknown.
func reportsRevision(st ProvisioningStatus, current *ContractRevision) bool {
	return current != nil && st.Revision != nil && st.Revision.Key == string(current.Key)
}

// mismatchItemKind is provisioningItemKind for a resource that differs from
// its request: a wrapped workload stays observe-only.
func mismatchItemKind(st ProvisioningStatus) (severity, code, summary, state string) {
	if st.Wrap != "" {
		return severityWarning, string(finding.CodeWrapWouldChangeWorkload), "Wrapped workload would change",
			" stays observe-only: managing it would change " + strings.Join(st.Mismatches, ", ")
	}
	return severityWarning, codeProvisioningNonconformant, "Resource differs from its request",
		" differs from its request at " + strings.Join(st.Mismatches, ", ")
}

// provisioningAttentionReason names who reported what, signed or unsigned, and when.
// A hidden provider's adapter and external reference stay out.
func provisioningAttentionReason(st ProvisioningStatus, hidden bool, where string) string {
	who := "a provider"
	if !hidden {
		who = st.Provider
		if st.ExternalRef != "" {
			who += " (" + st.ExternalRef + ")"
		}
	}
	signed := "signed"
	if !st.Verified {
		signed = "unsigned"
	}
	reason := who + " reported " + st.ReportedPhase + where + ", " + signed + ", as of " + st.AsOf.UTC().Format(time.RFC3339)
	if st.ExpiresAt != nil {
		reason += ", expires " + st.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if st.Reason != "" {
		reason += "; " + st.Reason
	}
	if hidden {
		reason += "; " + hiddenMessage
	}
	return reason
}

// provisioningNextStep points at the provider's tools, where the resource is
// fixed, and at the provision Operation a resize or delete follows where the
// provider's adapter runs.
func provisioningNextStep(st ProvisioningStatus, hidden bool) string {
	const tools = "; resize or delete follows a provision Operation where the provider's adapter runs, else the provider's tools"
	if hidden {
		return "Ask the provider's owner to check this resource" + tools
	}
	ref := "this resource"
	if st.ExternalRef != "" {
		ref = st.ExternalRef
	}
	return "Check the status " + st.Provider + " reports for " + ref + tools
}
