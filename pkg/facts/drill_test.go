package facts_test

import (
	"cmp"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDrillTally: a drill's four parts split the distinct findings its subject
// holds in the attention list, read here through the service filter the
// drill's own read uses (fleet-attention?service=), each finding counted once
// at its worst severity; an entity drill counts the entity's own; a key that
// names no subject is a refusal in words.
func TestDrillTally(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	tally := drillTallyOf(t, in)
	checked := 0
	for _, sv := range in.Q.SnapshotForSerialization().Services {
		if sv.Template || sv.Inferred() {
			continue
		}
		items, err := in.Q.AttentionItems(fleet.AttentionFilter{Service: string(sv.Key)})
		if err != nil {
			t.Fatal(err)
		}
		worst := worstOf(items)
		if len(worst) == 0 {
			continue
		}
		checkDrillDims(t, tally, sv.Name, items, worst)
		if checkOneDrillDim(t, tally, sv.Name, items, worst) {
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no service with a finding of a single dimension: the fixture is too thin")
	}
	checkEntityDrill(t, in, tally)
	// a range drill keeps the out-of-range findings alone
	if _, n := tally("range:nobody-has-this-name"); n != 0 {
		t.Errorf("a drill of no service counts %d", n)
	}
	var fe *facts.Error
	for _, bad := range []string{"", "range", "nope:x:y", "ent:service", "ent:x:%zz"} {
		if _, err := facts.Compute(in, "drill.error", facts.Scope{Object: bad}); !errors.As(err, &fe) {
			t.Errorf("%q: %v is no refusal", bad, err)
		}
	}
}

// drillParts is a drill's four parts.
var drillParts = []string{"drill.error", "drill.warning", "drill.unknown", "drill.ok"}

// drillTally is a drill's count per part, and their sum.
type drillTally func(key string) (map[string]int, int)

// drillTallyOf counts each drill part of a key over in, failing the test on a part it cannot tell.
func drillTallyOf(t *testing.T, in facts.Input) drillTally {
	return func(key string) (map[string]int, int) {
		t.Helper()
		got, sum := map[string]int{}, 0
		for _, k := range drillParts {
			f, err := facts.Compute(in, k, facts.Scope{Object: key})
			if err != nil || !f.Known {
				t.Fatalf("%s %s: %+v %v", k, key, f, err)
			}
			got[k], sum = f.Total, sum+f.Total
		}
		return got, sum
	}
}

// checkEntityDrill: an entity drill reads the entity's own findings, by kind and escaped key.
func checkEntityDrill(t *testing.T, in facts.Input, tally drillTally) {
	t.Helper()
	all, _ := in.Q.AttentionItems(fleet.AttentionFilter{})
	for _, it := range all {
		if it.Service != "" || it.Entity.Kind == "" || it.Entity.Kind == fleet.KindService {
			continue
		}
		key := "ent:" + string(it.Entity.Kind) + ":" + strings.ReplaceAll(url.QueryEscape(it.Entity.Key), "+", "%20")
		if _, n := tally(key); n == 0 {
			t.Errorf("%s: no finding in its drill", key)
		}
		break
	}
}

// worstOf is each distinct finding of items (by summary, else label) at its worst severity.
func worstOf(items []fleet.AttentionItem) map[string]string {
	worst := map[string]string{}
	for _, it := range items {
		k := cmp.Or(it.Summary, it.Label)
		if w, ok := worst[k]; !ok || rank(it.Severity) < rank(w) {
			worst[k] = it.Severity
		}
	}
	return worst
}

// checkDrillDims: a whole-service drill: the strip dimension that folds no other is a key per category; the sum over
// every category's dimension key is every distinct finding of the service (a summary in two dimensions counts in each).
func checkDrillDims(t *testing.T, tally drillTally, svc string, items []fleet.AttentionItem, worst map[string]string) {
	t.Helper()
	dims := map[string]bool{}
	for _, it := range items {
		dims[drillDimOf(it.Category)] = true
	}
	total := 0
	for d := range dims {
		_, n := tally("checks:" + svc + ":" + d)
		total += n
	}
	if total < len(worst) {
		t.Errorf("%s: the drills of its dimensions count %d of its %d distinct findings", svc, total, len(worst))
	}
}

// checkOneDrillDim checks one dimension against the items of its categories, by hand; false when every item's
// dimension folds several.
func checkOneDrillDim(t *testing.T, tally drillTally, svc string, items []fleet.AttentionItem, worst map[string]string) bool {
	t.Helper()
	for _, it := range items {
		d := drillDimOf(it.Category)
		if d == "deps" || d == "contract" || d == "runtime" { // a strip dimension folds several; checked by the sum above
			continue
		}
		want := drillWant(items, worst, d)
		got, _ := tally("checks:" + svc + ":" + d)
		for _, k := range drillParts {
			if got[k] != want[k] {
				t.Errorf("%s %s %s: %d, the attention list holds %d", svc, d, k, got[k], want[k])
			}
		}
		return true
	}
	return false
}

// drillWant is the count per part of the distinct findings of dimension d in items.
func drillWant(items []fleet.AttentionItem, worst map[string]string, d string) map[string]int {
	want := map[string]int{}
	seen := map[string]bool{}
	for _, x := range items {
		k := cmp.Or(x.Summary, x.Label)
		if drillDimOf(x.Category) != d || seen[k] {
			continue
		}
		seen[k] = true
		want[classOf(x, worst[k])]++
	}
	return want
}

func rank(sev string) int {
	switch sev {
	case "error":
		return 0
	case "warning":
		return 1
	case "info":
		return 2
	}
	return 3
}

// drillDimOf and classOf restate the dashboard's finding catalog (data/api/findings.ts DIM, verdict.ts findingTri) by hand.
func drillDimOf(cat string) string {
	switch cat {
	case "non-compliant":
		return "runtime"
	case "invalid":
		return "contract"
	case "out-of-range", "undeclared", "unresolved":
		return "deps"
	case "stale", "unknown":
		return "evidence"
	case "unowned":
		return "owner"
	case "golden-path":
		return "template"
	case "cross-environment":
		return "environments"
	case "vulnerability":
		return "security"
	}
	return cat
}

func classOf(it fleet.AttentionItem, worst string) string {
	switch {
	case worst == "info":
		return "drill.ok"
	case it.Category == "stale" || it.Category == "unknown":
		return "drill.unknown"
	case worst == "error":
		return "drill.error"
	}
	return "drill.warning"
}
