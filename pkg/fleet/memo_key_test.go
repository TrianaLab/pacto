package fleet

import (
	"github.com/trianalab/pacto/v5/pkg/contract"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A Memo key is what a filter holds, never where it lives: one Audience reused for another team is another key, and
// two Audiences naming one team are one key (the address-keyed population once answered a team with another's).
func TestMemoKeyIsTheValueNotTheAddress(t *testing.T) {
	a := &Audience{OwnerKeys: []string{"team:identity-team"}}
	first := memoKey("p", EntityFilter{Audience: a})
	a.OwnerKeys = []string{"team:ledger-team"} // the same address, as a collected Audience's slot is handed to the next
	if memoKey("p", EntityFilter{Audience: a}) == first {
		t.Fatal("two teams' filters at one address share a memo key")
	}
	b := &Audience{OwnerKeys: []string{"team:identity-team"}, Person: &Person{Login: "alice"}}
	c := &Audience{OwnerKeys: []string{"team:identity-team"}, Person: &Person{Login: "alice"}}
	if memoKey("p", EntityFilter{Audience: b}) != memoKey("p", EntityFilter{Audience: c}) {
		t.Fatal("one team's filter at two addresses is two memo keys")
	}
	if memoKey("p", EntityFilter{Audience: b}) == memoKey("p", EntityFilter{Audience: &Audience{OwnerKeys: b.OwnerKeys, Person: &Person{Login: "bob"}}}) {
		t.Fatal("two people's filters share a memo key")
	}
}

// TestMemoKeysNeverFormatAValue holds every Memo key in the module to a string built from strings (or memoKey): a key
// formatted with fmt names a pointer field by its address, which a collected value hands to the next one.
func TestMemoKeysNeverFormatAValue(t *testing.T) {
	bad := regexp.MustCompile(`\.Memo\(\s*fmt\.Sprint`)
	root := "../.."
	found := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".")) && p != root {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		found += strings.Count(string(src), ".Memo(")
		if bad.Match(src) {
			t.Errorf("%s: a Memo key formatted with fmt: build it with memoKey or from strings", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found < 10 {
		t.Fatalf("the scan read %d Memo calls: it reads the wrong tree", found)
	}
}

// TestMemoKeyRefusesWhatIsNoData: a key of a value JSON cannot hold (a func)
// is a bug, never a key every such value shares.
func TestMemoKeyRefusesWhatIsNoData(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a func value was keyed")
		}
	}()
	memoKey("x", func() {})
}

// TestServedOwnersAreTheOwnerKeysByName: each service the snapshot holds
// with an owner answers its owner key by name; an ownerless one and a nil
// snapshot answer none.
func TestServedOwnersAreTheOwnerKeysByName(t *testing.T) {
	s := &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{"a": {Name: "payments", Owner: contract.Owner{Team: "payments"}}, "b": {Name: "orphan"}}}
	got := s.ServedOwners()
	if len(got) != 1 || got["payments"] != "team:payments" || len((*FleetSnapshot)(nil).ServedOwners()) != 0 {
		t.Fatalf("served owners %v", got)
	}
}
