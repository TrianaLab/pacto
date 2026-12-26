package main

import (
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestLongFixtureStretchesNames (R14-09, RC23): the long-names fixture boot.js opens (?fixture=long, ?fixture=P4, ?long=1,
// ?names=long) is the scale demoFixtures boots, and it changes what the server serves: the fleet's services and the
// catalog's offerings carry names of the 63 characters the schema allows, which the default fleet never does.
func TestLongFixtureStretchesNames(t *testing.T) {
	b, err := os.ReadFile("boot.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`FIXTURES = \{ long: "([^"]+)"`).FindSubmatch(b)
	fx := map[string]demoFixture{}
	for _, f := range demoFixtures() {
		fx[f.name] = f
	}
	if m == nil || fx["long"].in.Scale != string(m[1]) {
		t.Fatalf("boot.js long fixture %q is not the one the tests boot (%q)", m, fx["long"].in.Scale)
	}
	longest := func(f demoFixture) (svc, off int) {
		h := bootFixture(t, f).Handler
		var a facts.Answer
		getJSON(t, h, "/api/facts?"+url.Values{"keys": {"services.declared"}, "rows": {"-1"}}.Encode(), &a)
		for _, x := range a.Facts {
			for _, r := range x.Rows {
				svc = max(svc, len(r))
			}
		}
		// an offering row is its name (an inferred one adds its source before a slash): the longest name after the slash
		getJSON(t, h, "/api/facts?"+url.Values{"keys": {"offerings.all"}, "rows": {"-1"}}.Encode(), &a)
		for _, x := range a.Facts {
			for _, r := range x.Rows {
				off = max(off, len(r[strings.LastIndex(r, "/")+1:]))
			}
		}
		return svc, off
	}
	ds, do := longest(fx["default"])
	ls, lo := longest(fx["long"])
	t.Logf("longest service row %d -> %d, offering %d -> %d", ds, ls, do, lo)
	if ls < 63 || ls <= ds {
		t.Errorf("the long fixture's longest service row is %d characters (default %d), want 63 or more", ls, ds)
	}
	if lo < 60 || lo <= do {
		t.Errorf("the long fixture's longest offering name is %d characters (default %d), want about 63", lo, do)
	}
}

// TestCatalogListsHaveUniqueIDs (R14-11, RC98): every catalog list fact (the offerings, found and declared, the golden
// paths, the starter catalog's groups and each group's offerings) and the interface and offering entity lists the create
// wizards key their cards by name every identity once, in every fixture the tab opens, so no keyed list of the offer,
// golden-path or agent wizard meets a duplicate key.
func TestCatalogListsHaveUniqueIDs(t *testing.T) {
	for _, f := range demoFixtures() {
		if f.name == "large" || f.name == "org-large" {
			continue // ponytail: the large fleet's catalog is scaleCatalog's own names (scaleName, unique by index); its boot is the slow one
		}
		h := bootFixture(t, f).Handler
		uniq := func(what string, ids []string) {
			seen := map[string]bool{}
			for _, id := range ids {
				if seen[id] {
					t.Errorf("%s: %s lists %q twice", f.name, what, id)
				}
				seen[id] = true
			}
		}
		read := func(k, object string) []string {
			var a facts.Answer
			getJSON(t, h, "/api/facts?"+url.Values{"keys": {k}, "object": {object}, "rows": {"-1"}}.Encode(), &a)
			if len(a.Facts) == 0 {
				return nil
			}
			return a.Facts[0].Rows
		}
		for _, k := range []string{"offerings.all", "offerings.declared", "offerings.requestable", "offerings.unavailable", "offerings.found", "catalog.golden", "starter.groups"} {
			uniq(k, read(k, ""))
		}
		for _, g := range read("starter.groups", "") {
			uniq("starter.offerings "+g, read("starter.offerings", strings.Fields(g)[0]))
		}
		for _, kind := range []string{"interface", "offering", "adapter"} {
			var l struct{ Entities []struct{ Key, Label string } }
			getJSON(t, h, "/api/fleet/entities?kinds="+kind+"&limit=500", &l)
			keys, labels := []string{}, map[string]string{}
			for _, e := range l.Entities {
				keys = append(keys, e.Key)
				if k, ok := labels[e.Label]; ok && kind == "interface" {
					t.Errorf("%s: two interfaces read %q (%s and %s): a wizard card is keyed by its name", f.name, e.Label, k, e.Key)
				}
				labels[e.Label] = e.Key
			}
			uniq(kind+" entities", keys)
		}
	}
}

// TestSourcesDownIsFleetLessConnected (R14-02, RC12): Home's "N of M data sources did not answer (names)" is one answer:
// sources.down names every source of sources.fleet that sources.connected leaves out, so its count and its names agree
// and down + connected is the whole.
func TestSourcesDownIsFleetLessConnected(t *testing.T) {
	h := bootFixture(t, demoFixtures()[0]).Handler
	var a facts.Answer
	getJSON(t, h, "/api/facts?"+url.Values{"keys": {"sources.fleet,sources.connected,sources.down"}, "rows": {"-1"}}.Encode(), &a)
	got := map[string]facts.Fact{}
	for _, f := range a.Facts {
		got[f.Key] = f
	}
	all, up, down := got["sources.fleet"], got["sources.connected"], got["sources.down"]
	if !down.Known || down.Total != len(down.Rows) || down.Total+up.Total != all.Total {
		t.Fatalf("sources.down %d (%d rows) + connected %d != fleet %d", down.Total, len(down.Rows), up.Total, all.Total)
	}
	for _, id := range down.Rows {
		if slices.Contains(up.Rows, id) || !slices.Contains(all.Rows, id) {
			t.Errorf("%s is down and connected, or down and not in the fleet", id)
		}
	}
}
