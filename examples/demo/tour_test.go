package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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
	rules := []struct{ says, lights string }{
		{"type payments-service in the box", `[data-tour="change-pick"] input`},
		{"Open the first change in Needs you", `[data-tour="decision-link"]`},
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
