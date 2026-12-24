package dashboard

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestEveryRegistryFactHasOneServerRead is round 11 S5 (RC12, RC13): every fact of the count registry
// (frontend/src/app/data/facts.registry.ts) names the one server read it is computed from, and exactly one GET operation
// of this API answers that read. A fact added with a read no handler serves, or a read two handlers answer (two predicates
// for one count), fails here, so the dashboard, the CLI and MCP keep reading each figure from one function.
func TestEveryRegistryFactHasOneServerRead(t *testing.T) {
	src, err := os.ReadFile("frontend/src/app/data/facts.registry.ts")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	body = body[strings.Index(body, "export const REGISTRY = {"):]
	body = body[:strings.Index(body, "} as const satisfies")]
	facts := regexp.MustCompile(`(?m)^\s*'?([\w.]+)'?: \{[^\n]*?\bread: '([^']+)'`).FindAllStringSubmatch(body, -1)
	if len(facts) < 40 {
		t.Fatalf("read %d registry facts, want the whole registry", len(facts))
	}
	raw, err := ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var gets []string
	for p, ops := range doc.Paths {
		if _, ok := ops["get"]; ok {
			gets = append(gets, p)
		}
	}
	slices.Sort(gets)
	param := regexp.MustCompile(`\{[^}]+\}`)
	answers := func(read string) []string {
		read, _, _ = strings.Cut(read, "?") // a read's query narrows the one operation, it names no other
		var out []string
		for _, p := range gets {
			if p == "/api/"+read {
				return []string{p} // the exact path answers it, whatever template also matches
			}
			parts := param.Split(p, -1)
			for i := range parts {
				parts[i] = regexp.QuoteMeta(parts[i])
			}
			if regexp.MustCompile("^" + strings.Join(parts, `[^/]+`) + "$").MatchString("/api/" + read) {
				out = append(out, p)
			}
		}
		return out
	}
	for _, f := range facts {
		if got := answers(f[2]); len(got) != 1 {
			t.Errorf("fact %s reads %q: %d GET operations answer it %v, want exactly one", f[1], f[2], len(got), got)
		}
	}
}

// TestServedFactsAreTheGoKeys is round 12 (lane facts, RC12): the keys the dashboard's registry marks served
// (data/facts.registry.ts, data/shell/facts.ts, data/builder/facts.ts) are exactly the keys pkg/facts computes, so every
// figure the client reads with fact(key, scope) has one Go function behind it, and no Go key goes unread.
func TestServedFactsAreTheGoKeys(t *testing.T) {
	var src string
	for _, f := range []string{"frontend/src/app/data/facts.registry.ts", "frontend/src/app/data/shell/facts.ts", "frontend/src/app/data/builder/facts.ts"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src += string(b)
	}
	var served []string
	for _, m := range regexp.MustCompile(`(?m)^\s*'?([\w.]+)'?: \{ served: true,[^\n]*?\bread: '([^']+)'`).FindAllStringSubmatch(src, -1) {
		served = append(served, m[1])
		if m[2] != "facts" {
			t.Errorf("served fact %s reads %q, want facts (GET /api/facts)", m[1], m[2])
		}
	}
	slices.Sort(served)
	if want := facts.Keys(); !slices.Equal(served, want) {
		t.Errorf("the registry serves %v, pkg/facts computes %v", served, want)
	}
}
