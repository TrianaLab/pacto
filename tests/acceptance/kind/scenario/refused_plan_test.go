package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestRefusedPlanReadsNoNeedsPerson: a check that reads needsPerson of a
// refused plan fails for that reason, never as a filter that does not hold
// (idp-starter, idp-share-blocks after R13-33); an unrefused plan's
// needsPerson is read as before.
func TestRefusedPlanReadsNoNeedsPerson(t *testing.T) {
	refused := `{"refusal":{"code":"BlockSignatureUnverified"}}`
	refusedList := `{"refusals":[{"code":"BlockPublisherNotTrusted"}]}`
	held := `{"written":true,"needsPerson":["BindingNeedsPerson"]}`
	for _, c := range []struct {
		read, out string
		bad       bool
	}{
		{`.needsPerson | index("X")`, refused, true},
		{`{.needsPerson[*]}`, refusedList, true},
		{`.needsPerson | index("BindingNeedsPerson")`, held, false},
		{`.refusal.code == "X"`, refused, false},
		{`.needsPerson`, `not json`, false},
		{`.needsPerson`, `{"refusal":null}`, false},
	} {
		if err := refusedPlanRead(c.read, c.out); (err != nil) != c.bad {
			t.Errorf("%s over %s: %v", c.read, c.out, err)
		}
	}
	if _, err := expectJSONErr(`{.needsPerson[*]}`, refused); err == nil || !strings.Contains(err.Error(), "R13-33") {
		t.Errorf("expect.json reads needsPerson of a refused plan: %v", err)
	}
}

func expectJSONErr(path, out string) (string, error) {
	return "", expectJSON(JSONExpect{Path: path}, out)
}

// TestScenariosReadNoNeedsPersonBesideARefusal: no scenario filter both
// reads needsPerson and expects a refusal: a refused plan serves none.
func TestScenariosReadNoNeedsPersonBesideARefusal(t *testing.T) {
	files, _ := filepath.Glob("../scenarios/*.yaml")
	sh, _ := filepath.Glob("../*.sh")
	re := regexp.MustCompile(`needsPerson[^\n]*\.refusals?\b|\.refusals?\b[^\n]*needsPerson`)
	for _, f := range append(files, sh...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := re.Find(b); m != nil {
			t.Errorf("%s reads needsPerson beside a refusal: %s", f, m)
		}
	}
	if len(files) < 10 {
		t.Fatalf("found %d scenarios", len(files))
	}
}

// countThenPlural is a pattern that matches a count of one or more, then a
// fixed plural noun: words.Count writes "1 object", so it never matches one.
var countThenPlural = regexp.MustCompile(`(\[1-9\]\[0-9\]\*|\[0-9\]\+|\[0-9\]\*|\\d\+|\\d\*) [a-z]+s[ ')"$\]]`)

// TestScenarioPatternsSpellOneSingular: a count and its noun are one value
// (words.Count, 6415f08377), so a scenario pattern that matches a count
// spells the noun with an optional plural (objects?), as the operator's
// "rewrote 1 object as v1" broke upgrade-v4-v5's "rewrote N objects".
func TestScenarioPatternsSpellOneSingular(t *testing.T) {
	files, _ := filepath.Glob("../scenarios/*.yaml")
	sh, _ := filepath.Glob("../*.sh")
	for _, f := range append(files, sh...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range countThenPlural.FindAll(b, -1) {
			t.Errorf("%s matches a count then a fixed plural, never 1: %s", f, m)
		}
	}
	if !countThenPlural.MatchString(`rewrote [1-9][0-9]* objects as v1`) || countThenPlural.MatchString(`rewrote [1-9][0-9]* objects? as v1`) {
		t.Fatal("the detector misreads the upgrade-v4-v5 pattern")
	}
}
