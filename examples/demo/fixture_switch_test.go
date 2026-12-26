package main

import (
	"net/url"
	"os"
	"regexp"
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
