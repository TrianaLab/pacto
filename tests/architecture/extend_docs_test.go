package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// seamsHeading opens the extension seam table in docs/any-platform.md.
const seamsHeading = "### Extend Pacto"

var backticked = regexp.MustCompile("`([^`]+)`")

// seamVersionProblems reads the first Markdown table after seamsHeading and
// returns one problem per row whose Version cell names no backticked version,
// or names one that found reports missing from the sources.
func seamVersionProblems(page string, found func(string) bool) []string {
	_, after, ok := strings.Cut(page, seamsHeading)
	if !ok {
		return []string{"no " + seamsHeading + " heading"}
	}
	rows := firstTable(after)
	if len(rows) < 3 {
		return []string{"the seam table has no rows"}
	}
	seam, version := -1, -1
	for i, h := range rows[0] {
		switch strings.TrimSpace(h) {
		case "Seam":
			seam = i
		case "Version":
			version = i
		}
	}
	if seam < 0 || version < 0 {
		return []string{"the seam table has no Seam or Version column"}
	}
	var out []string
	for _, row := range rows[2:] {
		if len(row) <= version || len(row) <= seam {
			out = append(out, "a seam row has too few cells: "+strings.Join(row, "|"))
			continue
		}
		name := strings.TrimSpace(row[seam])
		tokens := backticked.FindAllStringSubmatch(row[version], -1)
		if len(tokens) == 0 {
			out = append(out, name+": the Version cell names no version")
		}
		for _, tok := range tokens {
			if !found(tok[1]) {
				out = append(out, name+": version "+tok[1]+" appears in no Go or schema source")
			}
		}
	}
	return out
}

// firstTable returns the cells of the first Markdown table in text, header and
// separator rows included.
func firstTable(text string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "|") {
			rows = append(rows, strings.Split(strings.Trim(line, "|"), "|"))
		} else if len(rows) > 0 {
			break
		}
	}
	return rows
}

func TestSeamVersionProblemsBites(t *testing.T) {
	page := seamsHeading + "\n\n| Seam | Version |\n|---|---|\n| [Plugin](x) | `\"1\"` |\n| Empty | |\n| Gone | `v9` |\n"
	got := seamVersionProblems(page, func(s string) bool { return s == `"1"` })
	want := []string{"Empty: the Version cell names no version", "Gone: version v9 appears in no Go or schema source"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("seamVersionProblems = %q, want %q", got, want)
	}
}

// TestEverySeamDeclaresAVersion holds the Extend Pacto table to the code: every
// seam names the version a tool builds against, and that version string exists
// in the Go or contract schema sources outside docs/.
func TestEverySeamDeclaresAVersion(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "docs", "any-platform.md"))
	if err != nil {
		t.Fatal(err)
	}
	found := func(s string) bool {
		cmd := exec.Command("git", "-C", root, "grep", "-q", "-F", "-e", s, "--",
			":(glob)**/*.go", ":(exclude,glob)**/*_test.go", ":(glob)pkg/validation/schema/*.json", ":(exclude)docs")
		return cmd.Run() == nil
	}
	for _, p := range seamVersionProblems(string(raw), found) {
		t.Errorf("docs/any-platform.md: %s", p)
	}
}
