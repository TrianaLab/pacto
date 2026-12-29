package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/positioning"
)

// promiseBlock is one marker block an entry point holds, rendered from
// pkg/positioning.
type promiseBlock struct {
	file, marker, want string
}

// promiseBlocks are the Markdown entry points (product review #706, section
// 2). The chart README and the docs home state the Tagline and the Lead
// another way (Chart.yaml, overrides/home.html), so they hold only Next.
var promiseBlocks = []promiseBlock{
	{"README.md", "pacto:promise", promiseMarkdown(positioning.DocsBase)},
	{"docs/quickstart.md", "pacto:promise", promiseMarkdown("")},
	{"docs/index.md", "pacto:promise-next", promiseNext("")},
	{"integrations/kubernetes/charts/pacto-operator/README.md", "pacto:promise-next", promiseNext(positioning.DocsBase)},
	{"integrations/kubernetes/charts/pacto-operator/README.md.gotmpl", "pacto:promise-next", promiseNext(positioning.DocsBase)},
}

// promiseLine is one YAML line an entry point holds whole: YAML has no
// marker block.
type promiseLine struct {
	file, key, want string
}

const chartTail = " This chart installs the operator that checks running workloads, with an opt-in delivery component."

var promiseLines = []promiseLine{
	{"integrations/kubernetes/charts/pacto-operator/Chart.yaml", "description: ", positioning.Tagline + " " + positioning.Lead + chartTail},
	{"action.yml", "description: ", positioning.Tagline + " Plan every Pacto contract in a pull request, show who a change breaks and publish on merge."},
	{"mkdocs.yml", "site_description: ", `"` + positioning.Lead + `"`},
}

// TestPromiseOpensEveryFileEntryPoint holds every file entry point to
// pkg/positioning. UPDATE_POSITIONING=1 rewrites the marker blocks and the
// YAML lines; overrides/home.html, whose markup stays its own, is compared
// with its tags stripped and only fails.
func TestPromiseOpensEveryFileEntryPoint(t *testing.T) {
	root := repoRoot(t)
	update := os.Getenv("UPDATE_POSITIONING") == "1"
	for _, b := range promiseBlocks {
		path := filepath.Join(root, b.file)
		raw, err := os.ReadFile(path) //nolint:gosec // a fixed repository path
		if err != nil {
			t.Fatal(err)
		}
		block := regexp.MustCompile(`(?s)(<!-- ` + b.marker + ` -->\n).*?(\n<!-- /` + b.marker + ` -->)`)
		if !block.Match(raw) {
			t.Errorf("%s holds no %s marker block", b.file, b.marker)
			continue
		}
		want := block.ReplaceAllFunc(raw, func(m []byte) []byte {
			sub := block.FindSubmatch(m)
			return []byte(string(sub[1]) + b.want + string(sub[2]))
		})
		if string(want) == string(raw) {
			continue
		}
		if update {
			if err := os.WriteFile(path, want, 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		t.Errorf("%s: the %s block drifted from pkg/positioning: run UPDATE_POSITIONING=1 go test ./tests/architecture -run Promise", b.file, b.marker)
	}
	for _, l := range promiseLines {
		path := filepath.Join(root, l.file)
		raw, err := os.ReadFile(path) //nolint:gosec // a fixed repository path
		if err != nil {
			t.Fatal(err)
		}
		line := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(l.key) + `.*$`)
		want := line.ReplaceAllLiteral(raw, []byte(l.key+l.want))
		if !line.Match(raw) {
			t.Errorf("%s has no %q line", l.file, l.key)
		} else if string(want) != string(raw) {
			if update {
				if err := os.WriteFile(path, want, 0o600); err != nil {
					t.Fatal(err)
				}
				continue
			}
			t.Errorf("%s: %s drifted from pkg/positioning: run UPDATE_POSITIONING=1 go test ./tests/architecture -run Promise", l.file, strings.TrimSpace(l.key))
		}
	}
	// helm-docs writes the chart README's description from Chart.yaml (CI's
	// chart-docs check); this catches the drift locally.
	readme, _ := os.ReadFile(filepath.Join(root, "integrations/kubernetes/charts/pacto-operator/README.md"))
	if !strings.Contains(string(readme), "\n"+positioning.Tagline+" "+positioning.Lead+chartTail+"\n") {
		t.Error("the chart README's description is not Chart.yaml's")
	}
	index, _ := os.ReadFile(filepath.Join(root, "docs/index.md"))
	if !strings.Contains(string(index), "<h1 hidden>"+positioning.Tagline+"</h1>") {
		t.Error("docs/index.md: the hidden <h1> is not the Tagline")
	}
	home, err := os.ReadFile(filepath.Join(root, "overrides/home.html"))
	if err != nil {
		t.Fatal(err)
	}
	hero := heroTexts(string(home))
	want := []string{positioning.Tagline, positioning.Lead, positioning.SeeGateDeliverTitle + " " + positioning.SeeGateDeliver}
	if strings.Join(hero, "\n") != strings.Join(want, "\n") {
		t.Errorf("overrides/home.html: the hero's headline and taglines are\n%q\nwant\n%q", hero, want)
	}
}

var (
	heroElem = regexp.MustCompile(`(?s)<(?:h1|p) class="pacto-hero__(?:title|tagline)">(.*?)</(?:h1|p)>`)
	htmlTag  = regexp.MustCompile(`<[^>]+>`)
)

// heroTexts are the hero's headline and taglines, tags stripped and
// whitespace folded.
func heroTexts(html string) []string {
	var out []string
	for _, m := range heroElem.FindAllStringSubmatch(html, -1) {
		out = append(out, strings.Join(strings.Fields(htmlTag.ReplaceAllString(m[1], "")), " "))
	}
	return out
}

// TestDoorsResolve: every door names a docs page that exists, and the
// quickstart door's anchor is a heading there.
func TestDoorsResolve(t *testing.T) {
	root := repoRoot(t)
	for _, d := range positioning.Doors {
		raw, err := os.ReadFile(filepath.Join(root, "docs", d.Page)) //nolint:gosec // a fixed docs path
		if err != nil {
			t.Errorf("door %q: %v", d.Label, err)
			continue
		}
		if d.Anchor != "" && !hasAnchor(string(raw), d.Anchor) {
			t.Errorf("door %q: %s has no heading #%s", d.Label, d.Page, d.Anchor)
		}
	}
}

var headingLine = regexp.MustCompile(`(?m)^#{1,6} (.*?)(?: \{ #([\w-]+) \})?$`)

// hasAnchor: a heading of md slugs to anchor the way MkDocs slugs it
// (lower case, punctuation dropped, spaces to hyphens), or names it
// explicitly.
func hasAnchor(md, anchor string) bool {
	for _, m := range headingLine.FindAllStringSubmatch(md, -1) {
		if m[2] == anchor {
			return true
		}
		slug := strings.ReplaceAll(regexp.MustCompile(`[^\w\s-]`).ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-")
		if slug == anchor {
			return true
		}
	}
	return false
}

// promiseMarkdown is the block as Markdown: the bold Tagline, the Lead, the
// bold See · Gate · Deliver line, then promiseNext. base is "" for links
// relative to docs/, else positioning.DocsBase.
func promiseMarkdown(base string) string {
	return "**" + positioning.Tagline + "**\n\n" + positioning.Lead + "\n\n**" + positioning.SeeGateDeliverTitle + "** " +
		positioning.SeeGateDeliver + "\n\n" + promiseNext(base)
}

// promiseNext is what follows the promise on a page that states it another
// way (the chart README, the docs home): the who-breaks line and the doors
// as one link line.
func promiseNext(base string) string {
	links := make([]string, len(positioning.Doors))
	for i, d := range positioning.Doors {
		links[i] = "**[" + d.Label + "](" + d.URL(base) + ")**"
	}
	return strings.Replace(positioning.WhoBreaks, "pacto impact", "`pacto impact`", 1) + "\n\n" + strings.Join(links, " · ")
}
