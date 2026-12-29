package fleet

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestATryIsNoLiveService (R17-02, rule 7 unmoved): for every mix of tries (a preview of a published service in its own
// repository, one published beside it in another repository under the same name, a new service previewed before its
// first publish), the fleet reads exactly as it does without them: the same entities of every kind a reader lists, the
// same attention, the same overview; a name resolves to its live service; the live service's revisions hold no try, which its preview still reads.
func TestATryIsNoLiveService(t *testing.T) {
	digest := func(s string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(s))) }
	rev := func(domain, repo, name, version string) RawRevision {
		c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: name, Version: version}}
		return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: domain,
			RequestedRef: "oci://" + repo + ":" + version, ResolvedRef: "oci://" + repo + "@" + digest(repo+version), Digest: digest(repo + version)}
	}
	live := []RawRevision{rev("story", "reg.io/story/shop", "shop", "1.0.0"), rev("", "reg.io/acme/ledger", "ledger", "2.0.0")}
	tries := map[string]RawRevision{
		"own repository":  rev("story", "reg.io/story/shop", "shop", "1.1.0-preview.ab12"),
		"beside it":       rev("", "reg.io/acme/shop", "shop", "1.1.0-preview.cd34"),
		"a new service":   rev("", "reg.io/acme/trial", "trial", "0.1.0-preview.ef56"),
		"an extended try": rev("", "reg.io/acme/trial", "trial", "0.1.0-preview.ef56.1"),
		"a discarded try": rev("story", "reg.io/story/shop", "shop", "1.1.0-preview.ab12.discarded"),
	}
	build := func(revs []RawRevision) *Query {
		snap, err := Build(t.Context(), BuildOptions{}, NewMemorySource("oci", "oci", &Collection{Revisions: revs}))
		if err != nil {
			t.Fatal(err)
		}
		return NewQuery(snap)
	}
	read := func(q *Query) map[string]any {
		keys := map[EntityKind][]string{}
		for _, k := range []EntityKind{KindService, KindRevision, KindOwner, KindSource, KindDomain, KindOffering, KindExternal, KindRepository} {
			ks, err := q.EntityKeys(EntityFilter{Kinds: []EntityKind{k}})
			if err != nil {
				t.Fatal(err)
			}
			keys[k] = ks
		}
		var att []string
		for _, it := range q.collectAttention() {
			att = append(att, it.Code+" "+it.Service)
		}
		slices.Sort(att)
		s, err := q.LookupService("shop")
		if err != nil {
			t.Fatal(err)
		}
		return map[string]any{"services": keys, "attention": att, "summary": q.Overview().Summary, "evidence": q.Overview().Evidence, "shop": s.Key, "shop revisions": len(s.Revisions)}
	}
	want := read(build(live))
	names := slices.Sorted(func(yield func(string) bool) {
		for k := range tries {
			if !yield(k) {
				return
			}
		}
	})
	for mask := 1; mask < 1<<len(names); mask++ {
		revs, picked := slices.Clone(live), []string{}
		for i, n := range names {
			if mask&(1<<i) != 0 {
				revs, picked = append(revs, tries[n]), append(picked, n)
			}
		}
		q := build(revs)
		if got := read(q); !reflect.DeepEqual(got, want) {
			g, _ := json.Marshal(got)
			w, _ := json.Marshal(want)
			t.Errorf("with %v:\n%s\nwithout them:\n%s", picked, g, w)
		}
		if k, ok := q.ServiceOfRepository("oci://reg.io/story/shop"); !ok || k != NewServiceKeyDomain("story", "shop") {
			t.Errorf("with %v: reg.io/story/shop is %q %t", picked, k, ok)
		}
		if _, ok := q.ServiceOfRepository("reg.io/acme/trial"); ok {
			t.Errorf("with %v: a try's repository names a service", picked)
		}
		if s := q.snap.Services[NewServiceKeyDomain("story", "shop")]; slices.Contains(picked, "own repository") && len(q.triesOf(s)) == 0 {
			t.Errorf("with %v: the preview reads no try of shop", picked)
		}
	}
}
