package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
		{`[.refusals[]?.code] | join(",") == "ApplierOverlap"`, refused, true},
		{`.refusal.code == "ApplierOverlap"`, refused, false},
		{`[.refusals[]?.code] | join(",") == ""`, `{"intentDigest":"sha256:x"}`, false},
		{`[.refusals[]?.code]`, refusedList, false},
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

// TestDetectedReadsWaitForTheUpgrade: the operator rewrites its detection
// ConfigMap only once the upgraded pod leads (it waits out the old pod's
// lease), so a `--detected k8s:` read after a helm upgrade of what the
// detection advertises (blocks, sources, the allowed lists, or a values
// file) first reads the detection until it advertises the upgrade: a check
// of the detection ConfigMap, the redetect macro, or a retried read
// (idp-share-blocks read the pre-upgrade detection: HostNotAllowed, "it
// allows none yet").
func TestDetectedReadsWaitForTheUpgrade(t *testing.T) {
	files, _ := filepath.Glob("../scenarios/*.yaml")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := detectedAfterUpgrade(string(b)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	read := "- pacto: [block, publish, --detected, \"k8s:${NS}/pacto-operator-detected\"]\n"
	for _, c := range []struct {
		s   string
		bad bool
	}{
		{"- run: [helm, upgrade, x, --set, \"sources.allowedHosts={a}\"]\n" + read, true},
		{"- run: [helm, upgrade, x, -f, v.yaml]\n" + read, true},
		{"- run: [helm, upgrade, x, --reuse-values,\n    --set, \"blocks.publishers[0].identity=a\",\n    --wait]\n" + read, true},
		{"- run: [helm, upgrade, x, --set, delivery.environments.enabled=true]\n" + read, false},
		{"- run: [helm, upgrade, --dry-run=server, x, -f, v.yaml]\n" + read, false},
		{"- run: [helm, upgrade, --install, x, -f, v.yaml]\n" + read, false},
		{"- run: [helm, upgrade, x, -f, v.yaml]\n- wait:\n    check:\n      run: [kubectl, get, configmap, pacto-operator-detected]\n" + read, false},
		{"- run: [helm, upgrade, x, -f, v.yaml]\n- use: redetect\n" + read, false},
		{"- run: [helm, upgrade, x, -f, v.yaml]\n- platformJQ:\n    pacto: [fleet, --detected, \"k8s:${NS}/${DETECTED}\"]\n    filter: .x\n    wait: 120s\n", false},
	} {
		if err := detectedAfterUpgrade(c.s); (err != nil) != c.bad {
			t.Errorf("%q: %v", c.s, err)
		}
	}
}

// upgradesDetection is a helm upgrade line that changes what the detection
// advertises. ponytail: a line scan; a values file counts whatever it holds.
var upgradesDetection = regexp.MustCompile(`helm, upgrade.*(-f,|--set-file|blocks|sources\.|allowed)`)

// retried is a line of the action around a read that retries it.
var retried = regexp.MustCompile(`^\s*(check:|wait: [0-9$])`)

// detectedAfterUpgrade names the first line that reads the detection with
// --detected k8s: after a helm upgrade of what it advertises (an install
// leaves no earlier detection to read) and before the
// detection is read until it advertises the upgrade.
func detectedAfterUpgrade(s string) error {
	lines := strings.Split(s, "\n")
	stale := false
	for i, l := range lines {
		switch {
		case strings.Contains(l, "helm, upgrade"):
			cmd := l // the argv runs to the line that closes it
			for j := i + 1; j < len(lines) && !strings.HasSuffix(strings.TrimSpace(cmd), "]"); j++ {
				cmd += " " + strings.TrimSpace(lines[j])
			}
			stale = stale || upgradesDetection.MatchString(cmd) && !strings.Contains(cmd, "--dry-run") && !strings.Contains(cmd, "--install")
		case strings.Contains(l, "configmap") && strings.Contains(strings.ToLower(l), "detected"), strings.Contains(l, "use: redetect"):
			stale = false
		case stale && strings.Contains(l, `--detected, "k8s:`):
			if slices.ContainsFunc(lines[max(0, i-2):min(len(lines), i+6)], retried.MatchString) {
				stale = false
				continue
			}
			return fmt.Errorf("line %d reads the detection before it advertises the upgrade above it", i+1)
		}
	}
	return nil
}
