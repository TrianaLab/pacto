package contract

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/trianalab/pacto/v5/pkg/semver"
)

// Range represents a parsed semver constraint range.
type Range struct {
	constraint *semver.Constraints
	raw        string
}

// ParseRange parses a semver range string (npm-style: ^, ~, exact, range).
// A range parsed once is kept: a fleet's build checks the same few ranges against every revision of every provider,
// and parsing one (regular expressions) was most of that check in the WASM demo. The constraint never leaves Range, so
// the kept one is never changed.
// ponytail: up to rangeMemoMax ranges, the rest parsed each time; an LRU if a host ever sees more distinct ranges.
func ParseRange(s string) (Range, error) {
	if c, ok := rangeMemo.Load(s); ok {
		return Range{constraint: c.(*semver.Constraints), raw: s}, nil
	}
	c, err := semver.NewConstraint(s)
	if err != nil {
		return Range{}, fmt.Errorf("invalid semver range %q: %w", s, err)
	}
	if rangeMemoN.Add(1) <= rangeMemoMax {
		rangeMemo.Store(s, c)
	}
	return Range{constraint: c, raw: s}, nil
}

const rangeMemoMax = 4096

var (
	rangeMemo  sync.Map
	rangeMemoN atomic.Int64
)

// Contains returns true if the given version string satisfies this range.
func (r Range) Contains(version string) bool {
	ok, _ := r.Check(version)
	return ok
}

// Check reports whether version satisfies this range, with an error when version is not semver, so a
// caller can tell "outside the range" from "no usable version".
func (r Range) Check(version string) (bool, error) {
	v, err := semver.Parse(version, semver.Lenient)
	if err != nil {
		return false, fmt.Errorf("invalid semver version %q: %w", version, err)
	}
	return r.constraint.Check(v), nil
}

// String returns the original range string.
func (r Range) String() string {
	return r.raw
}

// RangeLabel is how a compatibility value reads to a person: range not
// declared for unknown.
func RangeLabel(compatibility string) string {
	if compatibility == "" || IsRange(compatibility) {
		return compatibility
	}
	return "range not declared"
}
