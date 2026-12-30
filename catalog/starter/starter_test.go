package starter

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEntries: every catalog line is one entry, read with its kind and version.
func TestEntries(t *testing.T) {
	es := Entries()
	if len(es) == 0 {
		t.Fatal("no entry read from catalog.yaml")
	}
	for _, e := range es {
		if e.Name == "" || e.Kind == "" || e.Version == "" {
			t.Errorf("entry %+v", e)
		}
	}
}

var (
	readmeRow = regexp.MustCompile(`(?m)^\| ([a-z0-9-]+) \| ([a-z-]+) \| ([0-9.]+) \|`)
	mdLink    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	heading   = regexp.MustCompile(`(?m)^#+ .+ \{ #([a-z0-9_-]+) \}$`)
)

// TestREADMENamesEveryEntry: README.md has one row, with its kind and
// version, for every entry but a package, and no row for anything else;
// every link it has names a file of the repository, and an anchor that
// file's headings carry.
func TestREADMENamesEveryEntry(t *testing.T) {
	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{} // kind/name to version
	for _, m := range readmeRow.FindAllStringSubmatch(string(raw), -1) {
		key := m[2] + "/" + m[1]
		if _, twice := rows[key]; twice {
			t.Errorf("README.md lists %s twice", key)
		}
		rows[key] = m[3]
	}
	for _, e := range Entries() {
		if e.Kind == "package" {
			continue
		}
		key := e.Kind + "/" + e.Name
		if v, ok := rows[key]; !ok || v != e.Version {
			t.Errorf("README.md lists %s at %q, catalog.yaml at %s", key, v, e.Version)
		}
		delete(rows, key)
	}
	for key := range rows {
		t.Errorf("README.md lists %s, which catalog.yaml does not", key)
	}
	for _, m := range mdLink.FindAllStringSubmatch(string(raw), -1) {
		file, anchor, _ := strings.Cut(m[1], "#")
		target, err := os.ReadFile(filepath.FromSlash(file))
		if err != nil {
			t.Errorf("README.md links %s: %v", m[1], err)
			continue
		}
		if anchor != "" && !hasAnchor(string(target), anchor) {
			t.Errorf("README.md links %s: %s has no heading with that anchor", m[1], file)
		}
	}
}

// hasAnchor says a heading of the Markdown md carries the explicit anchor
// { #anchor }, the form every documentation page names its anchors in.
func hasAnchor(md, anchor string) bool {
	for _, h := range heading.FindAllStringSubmatch(md, -1) {
		if h[1] == anchor {
			return true
		}
	}
	return false
}

// TestEntriesNameTheirAdapterKey: every adapter entry is read with the
// interface it implements and its adapter key, and no other entry is.
func TestEntriesNameTheirAdapterKey(t *testing.T) {
	for _, e := range Entries() {
		if (e.Kind == "adapter") != (e.Interface != "" && e.Adapter != "") {
			t.Errorf("entry %+v", e)
		}
	}
}

// TestFSHoldsEveryEntry: FS holds catalog.yaml and the directory of every
// entry but a package.
func TestFSHoldsEveryEntry(t *testing.T) {
	if _, err := FS.ReadFile("catalog.yaml"); err != nil {
		t.Fatal(err)
	}
	for _, e := range Entries() {
		if _, err := FS.ReadDir(e.Path); err != nil && e.Kind != "package" {
			t.Errorf("%s %s at %s: %v", e.Kind, e.Name, e.Path, err)
		}
	}
}
