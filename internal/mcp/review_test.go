package mcp

import (
	"context"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/publish"
)

const toolReviewPath = "../../docs/maintainers/mcp-tool-review.md"

// widestTools are the Pacto tools of every server mode: a stdio server with
// fleet, delivery, blocks, stats and clusters, a server over HTTP, the
// publish server and the catalog server, and an HTTP server that stores
// drafts. A bundle's generated tools are
// the service's own and are left out.
func widestTools(t *testing.T) map[string]*mcpsdk.Tool {
	t.Helper()
	cat, _ := platformCatalog(t)
	out := map[string]*mcpsdk.Tool{}
	for _, s := range []*mcpsdk.Server{
		mustNew("test", Authoring{}, composedModes(t, true)),
		mustNew("test", Authoring{Remote: true}, Modes{}),
		mustNew("test", Authoring{Remote: true}, Modes{Transport: "http", Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Plans: true, Drafts: true, Pending: unreachableDrafts(t)}}),
		NewPublishServer("test", func(context.Context, PublishArgs, bool) (*publish.Result, error) { return nil, nil }, Authoring{}),
		NewCatalogServer("test", cat),
	} {
		for name, tl := range listTools(t, s) {
			if strings.HasPrefix(name, "pacto_") {
				out[name] = tl
			}
		}
	}
	return out
}

// isAlias says whether a tool is a deprecated alias addAlias registered.
func isAlias(tl *mcpsdk.Tool) bool { return strings.HasPrefix(tl.Description, "Deprecated alias of ") }

// reviewSection is the text of the review page's "## heading" section, or
// the whole page for "".
func reviewSection(t *testing.T, heading string) string {
	t.Helper()
	b, err := os.ReadFile(toolReviewPath)
	if err != nil {
		t.Fatal(err)
	}
	if heading == "" {
		return string(b)
	}
	_, rest, ok := strings.Cut(string(b), "\n## "+heading+"\n")
	if !ok {
		t.Fatalf("the review has no %q section", heading)
	}
	body, _, _ := strings.Cut(rest, "\n## ")
	return body
}

var (
	reviewRowRe  = regexp.MustCompile("(?m)^\\| `(pacto_[a-z_]+)` \\| ([^|]+) \\|")
	reviewItemRe = regexp.MustCompile("(?m)^- `(pacto_[a-z_]+)`: ")
)

// reviewNames are the first-column tool names of a review table section,
// each with its second column.
func reviewNames(t *testing.T, heading string, re *regexp.Regexp) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, m := range re.FindAllStringSubmatch(reviewSection(t, heading), -1) {
		if len(m) > 2 {
			out[m[1]] = strings.TrimSpace(m[2])
		} else {
			out[m[1]] = ""
		}
	}
	if len(out) == 0 {
		t.Fatalf("the review's %q section names no tool", heading)
	}
	return out
}

// TestToolReviewListsEveryTool: every tool and alias any server registers
// has a decision in the review, every decision names a registered tool, and
// the counts after the review are what tools/list holds.
func TestToolReviewListsEveryTool(t *testing.T) {
	tools := widestTools(t)
	decided := reviewNames(t, "Decisions", reviewRowRe)
	aliases := reviewNames(t, "Aliases", reviewRowRe)
	nTools, nAliases := 0, 0
	for name, tl := range tools {
		if decided[name] == "" {
			t.Errorf("%s is registered and has no decision in the review", name)
		}
		if isAlias(tl) {
			nAliases++
			if aliases[name] == "" {
				t.Errorf("alias %s is not in the review's aliases", name)
			}
		} else {
			nTools++
		}
	}
	for name := range decided {
		if tools[name] == nil {
			t.Errorf("the review decides on %s, which no server registers", name)
		}
	}
	counts := reviewSection(t, "")
	if want := "| After the review | " + strconv.Itoa(nTools) + " | " + strconv.Itoa(nAliases) + " |"; !strings.Contains(counts, want) {
		t.Errorf("the review's counts miss %q", want)
	}
	for name := range pageExempt {
		if !strings.Contains(reviewSection(t, "Paging exemptions"), "`"+name+"`") {
			t.Errorf("paging exemption %s is not in the review", name)
		}
	}
}

// toolNameRe is the naming pattern: an area, then an optional object and
// verb, or a contract-file verb.
var toolNameRe = regexp.MustCompile(`^pacto_((fleet|delivery|catalog|cluster|publish|stats|feedback)(_[a-z]+)*|edit|check|schema|block_(list|get|check|plan|publish|test|drafts|withdraw))$`)

// TestToolNamesFollowPattern: every registered name follows the pattern or
// is one of the review's exceptions, and every exception is registered.
func TestToolNamesFollowPattern(t *testing.T) {
	tools := widestTools(t)
	exceptions := reviewNames(t, "Naming exceptions", reviewItemRe)
	for name := range tools {
		if _, ok := exceptions[name]; !ok && !toolNameRe.MatchString(name) {
			t.Errorf("%s follows no naming pattern and is no exception", name)
		}
	}
	for name := range exceptions {
		if tools[name] == nil {
			t.Errorf("naming exception %s is no registered tool", name)
		}
		if toolNameRe.MatchString(name) {
			t.Errorf("naming exception %s already follows the pattern", name)
		}
	}
}

// whenInsteadRe is the end of every description.
var whenInsteadRe = regexp.MustCompile(`(?s) Use it (when|before) .+?\. Use (pacto_[a-z_]+)(?: \(not served here\))? instead when [^\n]+\.$`)

// TestToolDescriptionsSayWhenAndInstead: every description ends with when to
// use the tool and the registered tool to use instead; an alias says only
// which tool it aliases.
func TestToolDescriptionsSayWhenAndInstead(t *testing.T) {
	tools := widestTools(t)
	for name, tl := range tools {
		if isAlias(tl) {
			continue
		}
		m := whenInsteadRe.FindStringSubmatch(tl.Description)
		switch {
		case m == nil:
			t.Errorf("%s: the description does not end with when to use it and what instead", name)
		case m[2] == name || tools[m[2]] == nil || isAlias(tools[m[2]]):
			t.Errorf("%s: use %s instead names no other registered tool", name, m[2])
		}
	}
	for name := range toolUse {
		if tools[name] == nil {
			t.Errorf("toolUse holds %s, which no server registers", name)
		}
	}
}

// TestDeprecatedAliasesAnswer: every alias in the review answers as its tool
// does, says it is a deprecated alias of it and keeps its annotations and
// input schema.
func TestDeprecatedAliasesAnswer(t *testing.T) {
	server := mustNew("test", Authoring{}, composedModes(t, true))
	tools := listTools(t, server)
	for alias, target := range reviewNames(t, "Aliases", reviewRowRe) {
		target = strings.Trim(target, "`")
		a, tl := tools[alias], tools[target]
		if a == nil || tl == nil {
			t.Fatalf("%s or %s is not registered", alias, target)
		}
		if a.Description != "Deprecated alias of "+target+"; removed in the next minor release." {
			t.Errorf("%s: %q", alias, a.Description)
		}
		if !reflect.DeepEqual(a.Annotations, tl.Annotations) || !reflect.DeepEqual(a.InputSchema, tl.InputSchema) {
			t.Errorf("%s does not keep %s's annotations and input schema", alias, target)
		}
		got, want := callToolOn(t, server, alias, map[string]any{}), callToolOn(t, server, target, map[string]any{})
		if got.IsError || !reflect.DeepEqual(got.StructuredContent, want.StructuredContent) {
			t.Errorf("%s answers %s, %s answers %s", alias, resultText(t, got), target, resultText(t, want))
		}
	}
}

// removedTools are the per-kind write tools the block family replaced in
// the core major, with no alias.
var removedTools = []string{"pacto_declare", "pacto_accept", "pacto_create", "pacto_create_service"}

// TestRemovedToolsAreGone: no server lists a removed tool, and calling one
// answers the SDK's unknown-tool error.
func TestRemovedToolsAreGone(t *testing.T) {
	tools := widestTools(t)
	server := mustNew("test", Authoring{}, composedModes(t, true))
	for _, name := range removedTools {
		if tools[name] != nil {
			t.Errorf("%s is still registered", name)
		}
		_, err := catalogSession(t, server).CallTool(t.Context(), &mcpsdk.CallToolParams{Name: name, Arguments: map[string]any{}})
		if err == nil || !strings.Contains(err.Error(), "unknown tool") {
			t.Errorf("calling %s: %v", name, err)
		}
	}
}
