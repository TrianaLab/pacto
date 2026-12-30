package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// rulesHome are the files that may state the attachment, certificate and
// gateway rules: pkg/block defines them, the agent context states them
// (pacto_block_get answers them through block.Kernel.RulesFor) and
// docs/llms*.txt is the agent context's committed output.
func rulesHome(file string) bool {
	return strings.HasPrefix(file, "pkg/block/") || file == "internal/mcp/agentcontext.go" ||
		strings.HasPrefix(file, "docs/llms") || strings.HasPrefix(file, ".changeset/") || strings.Contains(file, "CHANGELOG")
}

// ruleRefRE is a Go reference to one of the rules.
var ruleRefRE = regexp.MustCompile(`block\.(RuleAttach|RuleBackup|RuleGateway|RuleRouteTLS|RuleSharedTLS|AttachmentRules|TLSCaveatMCP)\b`)

// TestRulesLiveOnce (product review #706, W7a): the attachment,
// certificate and gateway rules live in the agent context and in
// pacto_block_get only. No other source file references them (pkg/tasks
// reads the certificate task's caveat beside them), and no file,
// docs included, restates their text: every other text says where they
// are (block.RulesWhereMCP, block.RulesWhereCLI).
func TestRulesLiveOnce(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	// block.TLSCaveat and TLSCaveatMCP are the certificate task's caveat:
	// pkg/tasks renders them wherever it renders that task, from one copy.
	for _, r := range append(append([]string{}, block.AttachmentRules...), block.RuleRouteTLS) {
		texts = append(texts, strings.Join(strings.Fields(r), " ")[:40])
	}
	space := regexp.MustCompile(`\s+`)
	for _, file := range nulFields(out) {
		if rulesHome(file) || strings.HasSuffix(file, "_test.go") || strings.HasPrefix(file, "pkg/dashboard/ui/") {
			continue
		}
		ext := filepath.Ext(file)
		if ext != ".go" && ext != ".md" && ext != ".txt" && ext != ".ts" && ext != ".svelte" && ext != ".yaml" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil {
			continue
		}
		if ext == ".go" && ruleRefRE.Match(raw) && !strings.HasPrefix(file, "pkg/tasks/") {
			t.Errorf("%s references %s: only the agent context and pacto_block_get state the rules; point to them with block.RulesWhereMCP or block.RulesWhereCLI", file, ruleRefRE.Find(raw))
		}
		var all []string
		if ext == ".go" {
			for _, x := range goTexts(file, raw) {
				all = append(all, x.text)
			}
		} else {
			all = []string{string(raw)}
		}
		for _, s := range all {
			s = space.ReplaceAllString(s, " ")
			for _, want := range texts {
				if strings.Contains(s, want) {
					t.Errorf("%s restates the rule %q: point to where it lives instead", file, want)
				}
			}
		}
	}
}
