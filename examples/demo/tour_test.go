package main

import (
	"net/url"
	"os"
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
	consts := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^\s+var ([A-Z_]+) = '([^']+)';$`).FindAllStringSubmatch(src, -1) {
		consts[m[1]] = m[2]
	}
	start := strings.Index(src, "var "+name+" = [{")
	if start < 0 {
		t.Fatalf("no %s in tours.js", name)
	}
	body := src[start:]
	body = body[:strings.Index(body, "\n  }];")]
	titleRe := regexp.MustCompile(`title: "([^"]+)"`)
	textRe := regexp.MustCompile(`text: (?:NOTICE \+ )?"([^"]+)"`)
	targetRe := regexp.MustCompile(`(?m)^\s+target: (.+?),?$`)
	hashRe := regexp.MustCompile(`(?m)^\s+hash: "([^"]+)"`)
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
			s.hash = m[1]
		}
		if m := targetRe.FindStringSubmatch(chunk); m != nil {
			s.target = m[1]
			for k, v := range consts {
				s.target = regexp.MustCompile(`\b`+k+`\b`).ReplaceAllLiteralString(s.target, v)
			}
		}
		out = append(out, s)
	}
	return out
}

// TestTourLightsTheControlEachStepNames: every step that asks for an action
// spotlights the control that action uses. The report: a step said "press
// Switch person" while the light sat on the decision card.
func TestTourLightsTheControlEachStepNames(t *testing.T) {
	promote := regexp.MustCompile(`press Promote on (\w+) ([\d.]+) in prod`)
	rules := []struct{ says, lights string }{
		{"open the person menu", "identity-trigger"},
		{"Press Switch person", `"sign-out"`},
		{"Pick Carol", "demo-persona-carol"},
		{"Write in the note", `decision-panel"] textarea`},
		{"Press Approve", "decide-approve"},
		{"Press Accept the unknown", "decide-approve"},
		{"Propose promote", `propose-panel"] button[type=submit]`},
		{"Propose roll back", `propose-panel"] button[type=submit]`},
		{"press Propose on fraud", "Propose Advise for fraud in test"},
		{"press Roll back this change", "change-rollback"},
		{"press Plan undo", "service-delivery-offer"},
		{"Press Plan this roll back", "undo-panel"},
		{"press Compare revisions", "#sec-revisions button[type=submit]"},
		{"press Ask", "#sec-revisions button[type=submit]"},
		{"set Earlier revision", "#impact-old-rev"},
		{"typing orders", "fleet-map-search"},
		{"Open orders-service", "fleet-map-focus"},
		{"type payments in the search box", "svc-search"},
		{"open payments-service from the list", "/fleet/services/payments-service"},
		{"Press What if it becomes unavailable?", "page-hd-actions"},
		{"the Changes section lists an owner change", "#sec-changes"},
		{"each change says when its revision reached a Stage", "service-change-reached"},
		{"open legacy-billing from the list", "legacy-billing"},
		{"Open Declare this service", "declare-panel"},
		{"press Save draft", "declare-save-draft"},
	}
	for _, tour := range []string{"FLEET_TOUR", "DELIVERY_TOUR"} {
		for i, s := range tourSteps(t, tour) {
			for _, r := range rules {
				if strings.Contains(s.text, r.says) && !strings.Contains(s.target, r.lights) {
					t.Errorf("%s step %d says %q but lights %s, not %s", tour, i+1, r.says, s.target, r.lights)
				}
			}
			if m := promote.FindStringSubmatch(s.text); m != nil && !strings.Contains(s.target, "Promote "+m[1]+" in prod to "+m[2]) {
				t.Errorf("%s step %d asks to promote %s %s but lights %s", tour, i+1, m[1], m[2], s.target)
			}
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

// TestTourPlansUndoOfTheChangeUnderInvestigation: Plan undo on a target page
// reverses the change its Stage runs. Played after Carol's rollback it would
// re-ship the 3.0.0 she rolled back, under the 2.4.0 incident's ticket, so the
// beat comes while 3.0.0 runs and names its own ticket.
func TestTourPlansUndoOfTheChangeUnderInvestigation(t *testing.T) {
	act, undo := -1, -1
	for i, s := range tourSteps(t, "DELIVERY_TOUR") {
		if s.title == "Act from what you found" && act < 0 {
			act = i
			if strings.Contains(s.text, "CHG-2041") {
				t.Errorf("step %d plans under the 2.4.0 incident's ticket: %s", i+1, s.text)
			}
		}
		if s.title == "Undo it" && undo < 0 {
			undo = i
		}
	}
	if act < 0 || undo < 0 || act > undo {
		t.Fatalf("Act from what you found at %d, Undo it at %d: plan the undo before the rollback", act, undo)
	}
}

// TestTourDeclaresLegacyBilling: the fleet tour opens legacy-billing from the
// inferred services, opens its Declare panel and saves a draft, in that
// order, and the page it names is the one the services list links.
func TestTourDeclaresLegacyBilling(t *testing.T) {
	var order []string
	for _, s := range tourSteps(t, "FLEET_TOUR") {
		for _, says := range []string{"open legacy-billing", "Open Declare this service", "press Save draft"} {
			if strings.Contains(s.text, says) {
				order = append(order, says)
			}
		}
	}
	if strings.Join(order, ",") != "open legacy-billing,Open Declare this service,press Save draft" {
		t.Fatalf("declare steps in order %v", order)
	}
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	key := fleet.NewServiceKey(fleet.K8sCaller(prodClusterID, "shop", "Deployment", "legacy-billing"))
	if want := `var BILLING = "#/fleet/services/` + strings.ReplaceAll(url.QueryEscape(string(key)), "%3A", ":") + `";`; !strings.Contains(string(js), want) {
		t.Errorf("tours.js lacks %s", want)
	}
}

// TestDemoTourClaimStep: after declaring legacy-billing the fleet tour opens
// stripe's page and lights its Owner block, where a person claims it; the
// page it names is the one the external list links.
func TestDemoTourClaimStep(t *testing.T) {
	steps := tourSteps(t, "FLEET_TOUR")
	draft, claim := -1, -1
	for i, s := range steps {
		if strings.Contains(s.text, "press Save draft") {
			draft = i
		}
		if strings.Contains(s.text, "stripe") && strings.Contains(s.target, `[data-testid="external-owner"]`) {
			claim = i
		}
	}
	if claim < 0 || claim < draft || steps[claim].gated {
		t.Fatalf("claim step at %d after the draft at %d: %+v", claim, draft, steps)
	}
	if !strings.Contains(steps[claim].text, "Claim") || !strings.Contains(steps[claim].text, "default approvers") {
		t.Errorf("the claim step names neither Claim nor the routing: %s", steps[claim].text)
	}
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	if want := `var STRIPE = "#/fleet/externals/stripe";`; !strings.Contains(string(js), want) {
		t.Errorf("tours.js lacks %s", want)
	}
}

// TestDemoTourProvisionStep: the delivery tour reads gift-cards' held
// provision plan after the agent beat, as a reading step lighting its
// Provisioning fold, on the page of the operation the demo raises.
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
	if at < 0 || at != agent+1 || steps[at].gated || steps[at].target != `'[data-testid="provision-changes"]'` {
		t.Fatalf("provision step at %d after the agent beat at %d: %+v", at, agent, steps)
	}
	if !strings.Contains(steps[at].text, "gift-cards") || !strings.Contains(steps[at].text, "a person") {
		t.Errorf("the provision step names neither gift-cards nor who decides: %s", steps[at].text)
	}
	_, o := heldProvision(t)
	js, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	if want := `var PROVISION = "#/delivery/changes/` + demoProvisionEnv + `/` + o.Metadata.Name + `";`; !strings.Contains(string(js), want) {
		t.Errorf("tours.js lacks %s", want)
	}
}
