package main

import (
	"bytes"
	"io/fs"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestImpactContractIsTheRevision (B7, #706 4.1): the Changes tab's pasted
// contract is a revision too. Over every pair of the demo's revisions of one
// service whose files besides pacto.yaml are the same, posting the newer one's
// pacto.yaml as toContract answers the same gate, classification and
// consumers, each with its verdict, as naming it by toRevisionKey.
func TestImpactContractIsTheRevision(t *testing.T) {
	b := bootFixture(t, demoFixtures()[0])
	snap := b.Folder.cur.Load().SnapshotForSerialization()
	checked := 0
	for _, sk := range slices.Sorted(maps.Keys(snap.Services)) {
		var revs []*fleet.ContractRevision
		for _, k := range snap.Services[sk].Revisions {
			if r := snap.Revisions[k]; r != nil && r.Version != "" && b.Folder.byRef[r.ResolvedRef] != nil {
				revs = append(revs, r)
			}
		}
		slices.SortFunc(revs, func(a, c *fleet.ContractRevision) int { return b2i(fleet.LessRevisionChrono(c, a)) - b2i(fleet.LessRevisionChrono(a, c)) })
		for i := 1; i < len(revs); i++ {
			from, to := revs[i-1], revs[i]
			fb, tb := b.Folder.byRef[from.ResolvedRef], b.Folder.byRef[to.ResolvedRef]
			if !sameFilesButDocument(fb, tb) {
				continue
			}
			raw, err := tb.Raw()
			if err != nil {
				t.Fatal(err)
			}
			var byKey, byText map[string]any
			base := map[string]any{"serviceKey": string(sk), "fromRevisionKey": string(from.Key), "limit": 500}
			withTo := func(k, v string) map[string]any { m := maps.Clone(base); m[k] = v; return m }
			if code := postAnswer(t, b.Handler, "/api/fleet/impact", withTo("toRevisionKey", string(to.Key)), &byKey); code != http.StatusOK {
				t.Fatalf("%s %s→%s by key: %d %v", sk, from.Version, to.Version, code, byKey)
			}
			if code := postAnswer(t, b.Handler, "/api/fleet/impact", withTo("toContract", string(raw)), &byText); code != http.StatusOK {
				t.Fatalf("%s %s→%s by text: %d %v", sk, from.Version, to.Version, code, byText)
			}
			for _, k := range []string{"gate", "classification"} {
				if byKey[k] != byText[k] {
					t.Errorf("%s %s→%s: %s %v by key, %v by text", sk, from.Version, to.Version, k, byKey[k], byText[k])
				}
			}
			if a, c := verdicts(byKey), verdicts(byText); !maps.Equal(a, c) {
				t.Errorf("%s %s→%s: consumers %v by key, %v by text", sk, from.Version, to.Version, a, c)
			}
			if nr, _ := byText["newRevision"].(map[string]any); nr == nil || nr["version"] != to.Version {
				t.Errorf("%s: the pasted contract names version %v, want %s", sk, byText["newRevision"], to.Version)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no revision pair shares its files but pacto.yaml")
	}
}

// verdicts is each consumer of an impact answer with its verdict.
func verdicts(imp map[string]any) map[string]string {
	out := map[string]string{}
	cs, _ := imp["consumers"].(map[string]any)
	items, _ := cs["items"].([]any)
	for _, it := range items {
		c, _ := it.(map[string]any)
		s, _ := c["service"].(map[string]any)
		key, _ := s["key"].(string)
		v, _ := c["compatibilityVerdict"].(string)
		out[key] = v
	}
	return out
}

// sameFilesButDocument reports whether a and b hold the same files, byte for byte, besides pacto.yaml.
func sameFilesButDocument(a, b *contract.Bundle) bool {
	files := func(x *contract.Bundle) map[string][]byte {
		m := map[string][]byte{}
		if x.FS == nil {
			return m
		}
		_ = fs.WalkDir(x.FS, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && p != "pacto.yaml" {
				m[p], _ = fs.ReadFile(x.FS, p)
			}
			return nil
		})
		return m
	}
	return maps.EqualFunc(files(a), files(b), bytes.Equal)
}
