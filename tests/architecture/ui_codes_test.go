package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// uiCodeLiteral is a CamelCase code the dashboard shows or matches: the value
// of a code property or comparison, an entry of a codes list, the text of a
// mono span, or a data-code attribute (a literal or any code its expression
// names).
var (
	uiCodeLiteral = regexp.MustCompile(`\bcode\s*(?::|===|!==)\s*['"` + "`" + `]([A-Z]+[a-z0-9]+(?:[A-Z]+[a-z0-9]*)+)['"` + "`" + `]` +
		`|class="mono">([A-Z]+[a-z0-9]+(?:[A-Z]+[a-z0-9]*)+)<`)
	uiCodesList  = regexp.MustCompile(`\bcodes\s*:\s*\[([^\]]*)\]`)
	uiCodeQuoted = regexp.MustCompile(`['"` + "`" + `]([A-Z]+[a-z0-9]+(?:[A-Z]+[a-z0-9]*)+)['"` + "`" + `]`)
	uiDataCode   = regexp.MustCompile(`\bdata-code=(?:"([A-Z]+[a-z0-9]+(?:[A-Z]+[a-z0-9]*)+)"|\{([^}]*)\})`)
)

// uiCodesIn lists every CamelCase code literal of one dashboard source.
func uiCodesIn(text string) []string {
	var out []string
	for _, m := range uiCodeLiteral.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1]+m[2])
	}
	for _, l := range uiCodesList.FindAllStringSubmatch(text, -1) {
		for _, m := range uiCodeQuoted.FindAllStringSubmatch(l[1], -1) {
			out = append(out, m[1])
		}
	}
	for _, l := range uiDataCode.FindAllStringSubmatch(text, -1) {
		if l[1] != "" {
			out = append(out, l[1])
		}
		for _, m := range uiCodeQuoted.FindAllStringSubmatch(l[2], -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// TestUICodesAreCatalogued: every CamelCase code literal the dashboard (its
// app under src/app) shows or matches is one the refusal catalog pins
// in pkg/refusal/testdata/codes.txt, so a person never reads a code that no
// CLI, MCP tool or docs page explains.
func TestUICodesAreCatalogued(t *testing.T) {
	pinned := map[string]bool{}
	for _, c := range strings.Fields(readRepoFile(t, "pkg", "refusal", "testdata", "codes.txt")) {
		pinned[c] = true
	}
	// a delivery progress reason (pkg/delivery ProgressReason, what pacto delivery progress and its MCP tool answer) is
	// the dashboard's to match too: the CLI explains each with its message and fix
	reasons := regexp.MustCompile(`type ProgressReason struct \{\s*Code\s+string\s+` + "`" + `[^` + "`" + `]*enum:"([^"]+)"`).FindStringSubmatch(readRepoFile(t, "pkg", "delivery", "progress.go"))
	if reasons == nil {
		t.Fatal("pkg/delivery/progress.go has no ProgressReason code enum")
	}
	for _, c := range strings.Split(reasons[1], ",") {
		pinned[c] = true
	}
	root := filepath.Join(repoRoot(t), "pkg", "dashboard", "frontend", "src", "app")
	seen := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(d.Name(), ".test.") || !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".svelte") && !strings.HasSuffix(path, ".js") {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // a path under the repository root
		for _, c := range uiCodesIn(string(raw)) {
			seen++
			if !pinned[c] {
				t.Errorf("%s shows the code %s, which pkg/refusal/testdata/codes.txt does not pin", strings.TrimPrefix(path, root+"/"), c)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen == 0 {
		t.Error("the dashboard shows no code: the pattern no longer matches")
	}
}

// TestUICodesInFindsEveryForm keeps the scanner honest on each form it reads.
func TestUICodesInFindsEveryForm(t *testing.T) {
	got := strings.Join(uiCodesIn(`{ code: 'PlanStale' } x.code === "NoRegistry" codes: ['SBOMNotProduced', 'ArgumentInvalid'] <span class="mono">NotHeld</span> 'AgentPrompt' <p data-code="PlanMissing"> <p data-code={why ? 'EntityUnknown' : undefined}> <p data-code={r.code}>`), " ")
	if got != "PlanStale NoRegistry NotHeld SBOMNotProduced ArgumentInvalid PlanMissing EntityUnknown" {
		t.Errorf("uiCodesIn = %q", got)
	}
}
