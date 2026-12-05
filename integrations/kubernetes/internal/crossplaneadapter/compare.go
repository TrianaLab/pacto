/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"bytes"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// pathInvalid is every character a mismatch path may not hold.
var pathInvalid = regexp.MustCompile(`[^A-Za-z0-9_.\[\]-]`)

// maxPath is the longest mismatch path the evidence format takes.
const maxPath = 253

// Mismatches are the dot paths, sorted and at most
// evidence.MaxProvisionMismatches, where the observed object's spec differs
// from the declared values as specOf lands them for the adapter ad (nil for a
// standalone offering: a renamed field is compared where it lands, a
// formatted one formatted): a value missing or unequal (numbers compare by
// value). Only paths, never values. A path sensitive marks (writeOnly or
// format password in the offering or adapter schema, by its source path),
// and everything under it, is skipped wherever it lands, and so is the
// class, which selects the Composition and is no spec value.
func Mismatches(declared map[string]any, ad *producer.Binding, observed *unstructured.Unstructured, sensitive map[string]bool) []string {
	spec, _, _ := unstructured.NestedMap(observed.Object, "spec")
	values, _ := specOf(declared, ad) // a field mapped under a non-object compares as what it could place
	landed := make(map[string]bool, len(sensitive))
	for p := range sensitive {
		landed[landing(p, ad)] = true
	}
	var out []string
	diff("", values, spec, landed, &out)
	slices.Sort(out)
	return out[:min(len(out), evidence.MaxProvisionMismatches)]
}

// diff appends to out the paths under prefix where observed differs from
// declared.
func diff(prefix string, declared, observed map[string]any, sensitive map[string]bool, out *[]string) {
	for k, v := range declared {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		if sensitive[path] {
			continue
		}
		if m, ok := v.(map[string]any); ok {
			o, _ := observed[k].(map[string]any)
			diff(path, m, o, sensitive, out)
			continue
		}
		if l, ok := v.([]any); ok && allMaps(l) {
			diffList(path, l, observed[k], sensitive, out)
			continue
		}
		if o, ok := observed[k]; !ok || !jsonEqual(v, o) {
			*out = append(*out, cleanPath(path))
		}
	}
}

// allMaps reports whether l is a non-empty list of objects, such as a
// container list, compared element by element.
func allMaps(l []any) bool {
	for _, e := range l {
		if _, ok := e.(map[string]any); !ok {
			return false
		}
	}
	return len(l) > 0
}

// diffList appends the paths where observed, a list of the same length,
// differs from each object of declared; a list of another length differs
// as a whole.
func diffList(path string, declared []any, observed any, sensitive map[string]bool, out *[]string) {
	o, _ := observed.([]any)
	if len(o) != len(declared) {
		*out = append(*out, cleanPath(path))
		return
	}
	for i, e := range declared {
		om, _ := o[i].(map[string]any)
		diff(path+"["+strconv.Itoa(i)+"]", e.(map[string]any), om, sensitive, out)
	}
}

// WrapDiff is the dot paths, sorted and at most
// evidence.MaxProvisionMismatches, where running, what a wrapped workload
// runs as, differs from rendered, what the wrap would apply: every value
// rendered sets that running lacks or holds unequal (a field the cluster
// defaults is no difference). Only paths, never values; a path sensitive
// marks, and everything under it, is skipped, the same rule as Mismatches.
func WrapDiff(rendered, running map[string]any, sensitive map[string]bool) []string {
	var out []string
	diff("", rendered, running, sensitive, &out)
	slices.Sort(out)
	return out[:min(len(out), evidence.MaxProvisionMismatches)]
}

// jsonEqual reports whether a and b encode to the same JSON, so 3, int64(3)
// and 3.0 are equal. JSON-decoded values always encode.
func jsonEqual(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

// cleanPath is path in the evidence path grammar.
// ponytail: a key outside the grammar is reported with '_' in place of the
// characters it refuses; quote keys if a schema ever needs them told apart.
func cleanPath(path string) string {
	path = pathInvalid.ReplaceAllString(path, "_")
	return path[:min(len(path), maxPath)]
}

// Phase is the provisioning phase of observed: Deleting once it is being
// deleted, Failed when its Synced condition is False, Ready when its Ready
// condition is True for its current generation, Requested before it
// reports either and Provisioning otherwise. A condition whose
// observedGeneration is behind metadata.generation speaks of an earlier
// spec, so it never reads Ready.
func Phase(observed *unstructured.Unstructured) evidence.ProvisionPhase {
	if observed.GetDeletionTimestamp() != nil {
		return evidence.PhaseDeleting
	}
	conds := conditions(observed)
	ready, hasReady := conds["Ready"]
	synced, hasSynced := conds["Synced"]
	switch {
	case synced.status == conditionFalse && synced.current:
		return evidence.PhaseFailed
	case ready.status == "True" && ready.current && (!hasSynced || synced.current):
		return evidence.PhaseReady
	case !hasReady && !hasSynced:
		return evidence.PhaseRequested
	}
	return evidence.PhaseProvisioning
}

// statusExpiry is observed's status.expiresAt, the generic convention a
// composition uses to say when the resource stops being usable unless
// renewed; nil when it is absent or not RFC 3339. A value that is set but
// not RFC 3339 is said in unread, so a report never reads an expiry it
// could not read as none stated.
func statusExpiry(observed *unstructured.Unstructured) (at *time.Time, unread string) {
	s, found, _ := unstructured.NestedString(observed.Object, "status", "expiresAt")
	t, err := time.Parse(time.RFC3339, s)
	switch {
	case !found || s == "":
		return nil, ""
	case err != nil:
		return nil, "status.expiresAt is not RFC 3339: " + s
	}
	return &t, ""
}

// reportReason is the report's reason: why observed is not Ready, then an
// expiry it states but could not be read, made a valid report reason.
func reportReason(observed *unstructured.Unstructured, unreadExpiry string) string {
	return evidence.BoundProvisionReason(strings.Join(slices.DeleteFunc([]string{readyReason(observed), unreadExpiry}, func(s string) bool { return s == "" }), "; "))
}

// readyReason is why observed is not Ready, made a valid report reason:
// when its Ready condition is False, the first other False condition by
// type (Synced aside) that has a message, which is where a composition says
// why (Crossplane's own Ready message only names the unready resources),
// as "<its reason>: <its message>" when it names a reason, such as a
// Composed False SecurityPolicyNotServed. With none, the Ready message only
// when Synced is False too (a Failed resource); else empty, so a resource
// that is merely being created carries no reason the fleet would raise as
// PROVISIONING_NOT_READY.
func readyReason(observed *unstructured.Unstructured) string {
	conds := conditions(observed)
	ready := conds["Ready"]
	if ready.status != conditionFalse {
		return ""
	}
	for _, t := range slices.Sorted(maps.Keys(conds)) {
		if c := conds[t]; t != "Ready" && t != "Synced" && c.status == conditionFalse && c.message != "" {
			if c.reason != "" {
				return evidence.BoundProvisionReason(c.reason + ": " + c.message)
			}
			return evidence.BoundProvisionReason(c.message)
		}
	}
	if conds["Synced"].status != conditionFalse {
		return ""
	}
	return evidence.BoundProvisionReason(ready.message)
}

// conditionFalse is the status of a condition that does not hold.
const conditionFalse = "False"

// condition is one status condition: its status and message, and whether it
// speaks of the object's current generation (it names none, or one not
// behind).
type condition struct {
	status, reason, message string
	current                 bool
}

// conditions are observed's status conditions by type.
func conditions(observed *unstructured.Unstructured) map[string]condition {
	list, _, _ := unstructured.NestedSlice(observed.Object, "status", "conditions")
	out := map[string]condition{}
	for _, c := range list {
		m, _ := c.(map[string]any)
		t, _ := m["type"].(string)
		s, _ := m["status"].(string)
		msg, _ := m["message"].(string)
		why, _ := m["reason"].(string)
		gen, has, _ := unstructured.NestedInt64(m, "observedGeneration")
		out[t] = condition{status: s, reason: why, message: msg, current: !has || gen >= observed.GetGeneration()}
	}
	return out
}
