// Package semver is the single source of truth for semver tag handling shared by
// the CLI/OCI resolver and the dashboard data sources. Both must filter, sort,
// and pick "latest" identically so a service never appears or vanishes depending
// on which component or source answered.
package semver

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Masterminds/semver/v3"
)

// Filter returns only valid semver tags, sorted descending (latest first).
// Non-semver tags are dropped. Returns nil when no tags are valid semver.
func Filter(tags []string) []string {
	var versions []*semver.Version
	for _, t := range tags {
		if v, err := semver.NewVersion(t); err == nil {
			versions = append(versions, v)
		}
	}
	sort.Sort(sort.Reverse(semver.Collection(versions)))
	var out []string
	for _, v := range versions {
		out = append(out, v.Original())
	}
	return out
}

// Latest returns the highest valid semver tag, or "" if none are valid semver.
func Latest(tags []string) string {
	f := Filter(tags)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// Newest is the highest release tag, else the highest prerelease, "" with
// no version tag: orgindex.Newest's rule.
func Newest(tags []string) string {
	versions := Filter(tags)
	for _, t := range versions {
		if core, _, _ := strings.Cut(t, "+"); !strings.Contains(core, "-") {
			return t
		}
	}
	if len(versions) > 0 {
		return versions[0]
	}
	return ""
}

// Compare orders two version strings for ASCENDING (oldest-first) sorting and
// returns -1, 0 or 1. Two valid semver versions compare by semver precedence
// (so 1.9.0 < 1.10.0 < 2.0.0 and a prerelease sorts before its release); a valid
// semver version sorts before (is "less than") a non-semver one; two non-semver
// versions compare EQUAL (0), leaving any deterministic tie-break to the caller.
// Callers that need a total order get an explicit "equal" signal (e.g. for a
// content-digest tie-break) rather than a bare less-func.
func Compare(a, b string) int {
	va, ea := lenient(a)
	vb, eb := lenient(b)
	switch {
	case ea == nil && eb == nil:
		return va.Compare(vb)
	case ea == nil:
		return -1 // valid semver sorts before non-semver
	case eb == nil:
		return 1
	default:
		return 0 // both non-semver: equal for ordering; caller tie-breaks
	}
}

// lenient is semver.NewVersion, each version parsed once: a sort compares the same few versions over and over, and
// parsing one (a regular expression) was most of a fleet build's sorting in the WASM demo. The parsed version never
// leaves this package, so the kept one is never changed.
// ponytail: up to memoMax versions, the rest parsed each time; an LRU if a host ever compares more distinct versions.
func lenient(s string) (*semver.Version, error) {
	if v, ok := versionMemo.Load(s); ok {
		p := v.(parsed)
		return p.v, p.err
	}
	v, err := semver.NewVersion(s)
	if memoN.Add(1) <= memoMax {
		versionMemo.Store(s, parsed{v, err})
	}
	return v, err
}

type parsed struct {
	v   *semver.Version
	err error
}

const memoMax = 4096

var (
	versionMemo sync.Map
	memoN       atomic.Int64
)

// Version is a parsed semantic version.
type Version = semver.Version

// Mode is how [Parse] reads a version.
type Mode int

const (
	// Lenient accepts what semver tags look like in the wild: "1.2", "v1.0.0".
	Lenient Mode = iota
	// Strict accepts only MAJOR.MINOR.PATCH[-pre][+build], no "v" prefix.
	Strict
)

// Parse reads s as a version in mode m.
func Parse(s string, m Mode) (*Version, error) {
	if m == Strict {
		return semver.StrictNewVersion(s)
	}
	return semver.NewVersion(s)
}

// Constraints is a parsed version range.
type Constraints = semver.Constraints

// NewConstraint parses a version range such as "^1.2.0".
func NewConstraint(c string) (*Constraints, error) { return semver.NewConstraint(c) }

// Widen is the range rng that also accepts version v (R15-fields): rng || the
// caret range of v's major (^17.0.0 for 17.3.0), the caret range alone when rng
// is empty, "" when v is not semver. A 0.x or prerelease v takes the caret of
// v itself, since ^0.0.0 excludes 0.3.0 and a range without a prerelease
// excludes every prerelease. The one rule the dashboard's Fix, the CLI and MCP
// serve on an attention item (fleet.AttentionItem.FixRange).
func Widen(rng, v string) string {
	p, err := lenient(v)
	if err != nil {
		return ""
	}
	r := fmt.Sprintf("^%d.0.0", p.Major())
	if p.Major() == 0 || p.Prerelease() != "" {
		r = fmt.Sprintf("^%d.%d.%d", p.Major(), p.Minor(), p.Patch())
		if p.Prerelease() != "" {
			r += "-" + p.Prerelease()
		}
	}
	if rng == "" {
		return r
	}
	return rng + " || " + r
}
