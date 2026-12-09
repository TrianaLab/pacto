package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestTourStepsAreOneSentence keeps every tour step to one plain sentence. The
// fleet tour's first step is the data label itself and is left out.
func TestTourStepsAreOneSentence(t *testing.T) {
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	steps := regexp.MustCompile(`(?m)^\s+text: "([^"]+)",$`).FindAllSubmatch(js, -1)
	if len(steps) < 15 {
		t.Fatalf("found %d tour steps", len(steps))
	}
	for _, s := range steps {
		if text := string(s[1]); strings.Contains(text, ". ") {
			t.Errorf("more than one sentence: %s", text)
		}
	}
}

// tourStep is one step of a tour in tours.js: its title and text, its spotlight target with
// the selector constants expanded, and whether it waits for the reader to act.
type tourStep struct {
	title, text, target, hash string
	gated                     bool
}

func tourSteps(t *testing.T, name string) []tourStep {
	t.Helper()
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	consts := tourConsts(src)
	start := strings.Index(src, "var "+name+" = [{")
	if start < 0 {
		t.Fatalf("no %s in tours.js", name)
	}
	body := src[start:]
	body = body[:strings.Index(body, "\n  }];")]
	titleRe := regexp.MustCompile(`title: "([^"]+)"`)
	textRe := regexp.MustCompile(`text: (?:NOTICE \+ )?"([^"]+)"`)
	targetRe := regexp.MustCompile(`(?m)^\s+target: (.+?),?$`)
	hashRe := regexp.MustCompile(`(?m)^\s+hash: (?:"([^"]+)"|([A-Z_]+)(?: \+ "([^"]+)")?),$`)
	var out []tourStep
	for _, chunk := range strings.Split(body, "\n  }, {\n") {
		// A step that waits on the system (observe) asks the reader for nothing.
		s := tourStep{gated: strings.Contains(chunk, "gate: function") && !strings.Contains(chunk, "observe: true")}
		if m := titleRe.FindStringSubmatch(chunk); m != nil {
			s.title = m[1]
		}
		if m := textRe.FindStringSubmatch(chunk); m != nil {
			s.text = m[1]
		}
		if m := hashRe.FindStringSubmatch(chunk); m != nil {
			s.hash = m[1] + consts[m[2]] + m[3]
		}
		if m := targetRe.FindStringSubmatch(chunk); m != nil {
			s.target = m[1]
			for k, v := range consts {
				s.target = regexp.MustCompile(`\b`+k+`\b`).ReplaceAllLiteralString(s.target, "'"+v+"'")
			}
			s.target = strings.ReplaceAll(s.target, "' + '", "")
		}
		out = append(out, s)
	}
	return out
}

// tourConsts are the string constants of tours.js (var NAME = a literal, or a chain of literals and constants
// joined by +), each with its value.
func tourConsts(src string) map[string]string {
	consts := map[string]string{}
	part := regexp.MustCompile(`'([^']*)'|"([^"]*)"|([A-Z_]+)`)
	for _, m := range regexp.MustCompile(`(?m)^\s+var ([A-Z_]+) = ((?:'[^']*'|"[^"]*"|[A-Z_]+)(?: \+ (?:'[^']*'|"[^"]*"|[A-Z_]+))*);$`).FindAllStringSubmatch(src, -1) {
		var v strings.Builder
		for _, p := range part.FindAllStringSubmatch(m[2], -1) {
			v.WriteString(p[1] + p[2] + consts[p[3]])
		}
		consts[m[1]] = v.String()
	}
	return consts
}

// TestTourLightsTheControlEachStepNames: every step that asks for an action
// spotlights the control that action uses. The report: a step said "press
// Switch person" while the light sat on the decision card.
func TestTourLightsTheControlEachStepNames(t *testing.T) {
	rules := []struct{ says, lights string }{
		{"type payments in its search box", `[data-tour="svc-list"] input`},
		{"Open payments-service from the list", `a[href="#/services/payments-service"]`},
		{"type payments-service in the box", `[data-tour="change-pick"] input`},
		{"set From", `[aria-label="From"]`},
		{"choose If it becomes unavailable", `[aria-label="Mode"]`},
		{"type orders in its Search box", `[data-tour="map-find"] input`},
		{"Press What if it becomes unavailable?", `[data-tour="offering-whatif"]`},
		{"open legacy-billing", `legacy-billing`},
		{"Press Declare it", `[data-tour="declare-it"]`},
		{"press Save draft", `[data-tour="declare-draft"]`},
		{"press Promote under Operations", `[data-op^="promote|"]`},
		{"type dana@example.com", `[data-tour="promote-behalf"]`},
		{"Type dana@example.com", `[data-tour="promote-behalf"]`},
		{"Press Request approval", `[data-tour="op-confirm"]`},
		{"press Switch person", `[data-tour="switch-person"]`},
		{"Pick Carol", `[data-tour="persona-carol"]`},
		{"so press Confirm placement", `[data-act^="approve:"]`},
		{"Press Accept the unknown.", `[data-act^="accept:"]`},
		{"in the dialog", `[data-tour="act-confirm"]`},
		{"press Roll back under Operations", `[data-op^="rollback|"]`},
		{"press Raise to advise", `[data-act^="raise:"]`},
	}
	for _, tour := range []string{"FLEET_TOUR", "DELIVERY_TOUR"} {
		for i, s := range tourSteps(t, tour) {
			for _, r := range rules {
				if strings.Contains(s.text, r.says) && !strings.Contains(s.target, r.lights) {
					t.Errorf("%s step %d says %q but lights %s, not %s", tour, i+1, r.says, s.target, r.lights)
				}
			}
		}
	}
}

// TestTourTargetsAreAnchors: every spotlight names a data-tour anchor a dashboard
// component carries, never a class name or a position, and every anchor it names
// is in the dashboard's source, so a restyle cannot move the light off its subject.
func TestTourTargetsAreAnchors(t *testing.T) {
	var src strings.Builder
	err := filepath.WalkDir("../../pkg/dashboard/frontend/src/app", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".svelte") {
			return err
		}
		b, err := os.ReadFile(p)
		src.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	boot, err := os.ReadFile("boot.js")
	if err != nil {
		t.Fatal(err)
	}
	anchor := regexp.MustCompile(`\[data-tour="([^"]+)"\]`)
	for _, tour := range []string{"FLEET_TOUR", "DELIVERY_TOUR"} {
		for i, s := range tourSteps(t, tour) {
			if s.target == "" {
				continue
			}
			names := anchor.FindAllStringSubmatch(s.target, -1)
			if len(names) == 0 {
				t.Errorf("%s step %d lights %s, which names no data-tour anchor", tour, i+1, s.target)
			}
			for _, n := range names {
				// sources-{gid} and tour={...} are written with the group in the template
				name := n[1]
				if strings.HasPrefix(name, "sources-") {
					name = "sources-{gid}"
				}
				// boot.js's Switch person dialog marks each person of the demo persona-<name>
				if who, ok := strings.CutPrefix(name, "persona-"); ok {
					if !strings.Contains(string(boot), `"data-tour", "persona-"`) || !strings.Contains(string(boot), `["`+who+`", `) {
						t.Errorf("%s step %d lights %s, which boot.js's Switch person dialog does not draw", tour, i+1, name)
					}
					continue
				}
				if !strings.Contains(src.String(), `data-tour="`+name+`"`) && !strings.Contains(src.String(), `tour="`+name+`"`) {
					t.Errorf("%s step %d lights data-tour=%q, which no component carries", tour, i+1, n[1])
				}
			}
		}
	}
}

// TestDemoIndexLoadsTheTours: the demo build's inject step puts tour.js, tours.js
// and boot.js, cache-busted and in that order, before the dashboard's module script
// of index.html and its 404.html copy. The redesigned dashboard once shipped the
// two tour files in dist with no script tag, so the demo had no guided tour.
func TestDemoIndexLoadsTheTours(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	dist := t.TempDir()
	page := "<html><head>\n  <meta name=\"viewport\" content=\"width=device-width\" />\n  <script type=\"module\" src=\"./assets/index.js\"></script>\n</head><body>\n</body></html>\n"
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "app.wasm"), []byte("wasm"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("make", "inject", "DIST="+dist).CombinedOutput(); err != nil {
		t.Fatalf("make inject: %v\n%s", err, out)
	}
	order := regexp.MustCompile(`(?s)<script src="\./tour\.js\?v=\w+"></script>\s*<script src="\./tours\.js\?v=\w+"></script>\s*<script src="\./boot\.js\?v=\w+"></script>\s*<script type="module"`)
	for _, f := range []string{"index.html", "404.html"} {
		b, err := os.ReadFile(filepath.Join(dist, f))
		if err != nil {
			t.Fatal(err)
		}
		if !order.Match(b) {
			t.Errorf("%s does not load tour.js, tours.js and boot.js before the app:\n%s", f, b)
		}
	}
	for _, f := range []string{"tour.js", "tours.js"} {
		if _, err := os.Stat(filepath.Join(dist, f)); err != nil {
			t.Errorf("inject did not copy %s: %v", f, err)
		}
	}
}

// TestTourStepsAskOneThing: a step that waits for an action asks for exactly
// one, so the light can sit on it; switch person, pick Carol, write the note
// and approve are four steps, never one.
func TestTourStepsAskOneThing(t *testing.T) {
	verbs := regexp.MustCompile(`(?i)\b(press|pick|write|type|typing|set|open|sign in|choose)\b`)
	for _, tour := range []string{"FLEET_TOUR", "DELIVERY_TOUR"} {
		steps := tourSteps(t, tour)
		if len(steps) < 8 {
			t.Fatalf("%s has %d steps", tour, len(steps))
		}
		for i, s := range steps {
			if !s.gated {
				continue
			}
			if n := len(verbs.FindAllString(strings.ReplaceAll(s.text, "press Enter", ""), -1)); n != 1 {
				t.Errorf("%s step %d asks for %d actions: %s", tour, i+1, n, s.text)
			}
			if s.target == "" {
				t.Errorf("%s step %d waits for an action but lights nothing", tour, i+1)
			}
		}
	}
}

// TestTourStepsHaveTitles: every step carries a short heading saying what it
// shows, so a reader can tell where they are without parsing the sentence.
func TestTourStepsHaveTitles(t *testing.T) {
	for _, tour := range []string{"FLEET_TOUR", "DELIVERY_TOUR"} {
		for i, s := range tourSteps(t, tour) {
			if s.title == "" || len(s.title) > 40 {
				t.Errorf("%s step %d needs a title of at most 40 characters, has %q", tour, i+1, s.title)
			}
		}
	}
}

// TestTourPlansUndoOfTheChangeUnderInvestigation: Roll back on the Stage page
// reverses the change its Stage runs. Played after the rollback it would re-ship
// the 3.0.0 just rolled back, so the beat comes while 3.0.0 runs, and the
// rollback itself is the next step, proposed from the same dialog.
func TestTourPlansUndoOfTheChangeUnderInvestigation(t *testing.T) {
	act, undo := -1, -1
	for i, s := range tourSteps(t, "DELIVERY_TOUR") {
		if s.title == "Act from what you found" && act < 0 {
			act = i
			if strings.Contains(s.text, "CHG-2041") || !strings.Contains(s.text, "3.0.0 runs") {
				t.Errorf("step %d plans the undo of something other than the running 3.0.0: %s", i+1, s.text)
			}
		}
		if s.title == "Undo it" && undo < 0 {
			undo = i
		}
	}
	if act < 0 || undo != act+1 {
		t.Fatalf("Act from what you found at %d, Undo it at %d: plan the undo right before the rollback", act, undo)
	}
}

// TestTourDeclaresLegacyBilling: the fleet tour opens legacy-billing from the
// inferred services, presses Declare it and saves a draft, in that order, on
// the page the dashboard opens by the workload's name, which names one service.
func TestTourDeclaresLegacyBilling(t *testing.T) {
	var order []string
	for _, s := range tourSteps(t, "FLEET_TOUR") {
		for _, says := range []string{"open legacy-billing", "Press Declare it", "press Save draft"} {
			if strings.Contains(s.text, says) {
				order = append(order, says)
			}
		}
	}
	if strings.Join(order, ",") != "open legacy-billing,Press Declare it,press Save draft" {
		t.Fatalf("declare steps in order %v", order)
	}
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `var BILLING = "#/services/legacy-billing";`) {
		t.Error("tours.js does not open legacy-billing by its name")
	}
	res, err := fleet.NewQuery(demoFleet(t)).Entities(fleet.EntityFilter{Name: "legacy-billing", Kinds: []fleet.EntityKind{fleet.KindService}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Entities); n != 1 {
		t.Errorf("%d services are named legacy-billing; the page by name opens a list instead", n)
	}
}

// TestDemoTourClaimStep: after declaring legacy-billing the fleet tour opens
// stripe's page and lights Take ownership, where a person claims it.
func TestDemoTourClaimStep(t *testing.T) {
	steps := tourSteps(t, "FLEET_TOUR")
	draft, claim := -1, -1
	for i, s := range steps {
		if strings.Contains(s.text, "press Save draft") {
			draft = i
		}
		if s.hash == "#/externals/stripe" {
			claim = i
		}
	}
	if claim < 0 || claim < draft || steps[claim].gated || !strings.Contains(steps[claim].target, `[data-tour="external-claim"]`) {
		t.Fatalf("claim step at %d after the draft at %d: %+v", claim, draft, steps)
	}
	if !strings.Contains(steps[claim].text, "Take ownership") || !strings.Contains(steps[claim].text, "default approvers") {
		t.Errorf("the claim step names neither Take ownership nor the routing: %s", steps[claim].text)
	}
}

// TestDemoTourProvisionStep: the delivery tour reads gift-cards' held
// provision plan after the agent beat, as a reading step on the page of the
// operation the demo raises.
func TestDemoTourProvisionStep(t *testing.T) {
	steps := tourSteps(t, "DELIVERY_TOUR")
	agent, at := -1, -1
	for i, s := range steps {
		if s.title == "An AI agent ships like a service" {
			agent = i
		}
		if s.title == "What will provisioning do?" {
			at = i
		}
	}
	if at < 0 || at != agent+1 || steps[at].gated || !strings.Contains(steps[at].target, `[data-tour="decision-act"]`) {
		t.Fatalf("provision step at %d after the agent beat at %d: %+v", at, agent, steps)
	}
	if !strings.Contains(steps[at].text, "gift-cards") || !strings.Contains(steps[at].text, "a person") {
		t.Errorf("the provision step names neither gift-cards nor who decides: %s", steps[at].text)
	}
	_, o := heldProvision(t)
	if want := "#/delivery/decisions/" + o.Metadata.Name; steps[at].hash != want {
		t.Errorf("the provision step opens %s, not %s", steps[at].hash, want)
	}
}

// TestDemoTourShowsThePactifyPlan: the delivery story shows what pacto init
// planned for the plain fraud service, from the plan the wasm publishes as
// __pactoPactifyPlan (pactify_plan_test.go keeps it current).
func TestDemoTourShowsThePactifyPlan(t *testing.T) {
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`title: "A contract, written for you",[^}]*pre: pactifyText`).Match(js) || !strings.Contains(string(js), "window.__pactoPactifyPlan") {
		t.Error("the delivery story does not show the pacto init plan")
	}
}
