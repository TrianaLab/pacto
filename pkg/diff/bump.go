package diff

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// NextVersion is the version local publishes as over base, which was
// published as baseline: see [Next]. It also returns the change's
// classification and the bump it took.
func NextVersion(ctx context.Context, base, local *contract.Bundle, baseline string) (string, Classification, Bump) {
	r := Compare(ctx, base.Contract, local.Contract, base.FS, local.FS)
	version, bump := Next(r, baseline)
	return version, r.Classification, bump
}

// Next is the version change r derives over the published version
// baseline, and the bump it takes: baseline raised by the suggested bump (a
// minor when a non-breaking change adds function, cold test r11 M14), ""
// when baseline is not semver. It is the one version rule: publish, a
// claim that continues a contract (fleet.ContinueClaim), an edit of a
// published revision, pacto ci and pacto impact all read it. A version a
// person declares is checked with [CheckBump] instead.
func Next(r *Result, baseline string) (string, Bump) {
	bump := suggestedBump(r, baseline)
	version, _ := floor(baseline, bump)
	return version, bump
}

// Follows reports whether tag is the version change r derives over
// baseline, kept above skipped ([Above]): [Next], or the floor of
// [RequiredBump] the rule derived before it took the suggested bump, so a
// declaration published then still follows.
func Follows(r *Result, baseline, skipped, tag string) bool {
	next, _ := Next(r, baseline)
	old, _ := floor(baseline, RequiredBump(r.Classification, baseline))
	return Above(next, skipped) == tag || Above(old, skipped) == tag
}

// Above is version, raised to the patch after skipped when it is not above
// it; version itself when skipped is "".
func Above(version, skipped string) string {
	if skipped == "" || semver.Compare(version, skipped) > 0 {
		return version
	}
	v, _ := floor(skipped, BumpPatch)
	return v
}

// Bump is the smallest version change a classification needs.
type Bump string

// The bumps, smallest first.
const (
	BumpPatch Bump = "patch"
	BumpMinor Bump = "minor"
	BumpMajor Bump = "major"
)

// RequiredBump is the smallest bump a change of classification c needs over
// the published version base. Breaking needs a major bump (a minor below 1.0),
// PotentialBreaking at least a minor (never a major: Pacto could not tell) and
// NonBreaking any bump. An unparseable base is treated as 1.0 or later.
func RequiredBump(c Classification, base string) Bump {
	switch c {
	case Breaking:
		if v, err := semver.Parse(base, semver.Lenient); err == nil && v.Major() == 0 {
			return BumpMinor
		}
		return BumpMajor
	case PotentialBreaking:
		return BumpMinor
	}
	return BumpPatch
}

// suggestedBump is the bump a version Pacto derives for change r takes over
// base: RequiredBump, raised to a minor when a non-breaking change adds
// something, as semver numbers new function (cold test r11 M14). A version
// a person sets is still checked against RequiredBump only.
func suggestedBump(r *Result, base string) Bump {
	need := RequiredBump(r.Classification, base)
	if need == BumpPatch && slices.ContainsFunc(r.Changes, func(c Change) bool { return c.Type == Added && addsFunction(c.Path) }) {
		return BumpMinor
	}
	return need
}

// CheckDeclared is the version rule on a version a person declares: the
// bump a change of classification c needs over base ([RequiredBump]), and
// nil when next takes it, else the error [CheckBump] returns. Publish, pacto
// ci, pacto impact, an edit of a published revision and the promoter all
// check a declared version with it.
func CheckDeclared(c Classification, base, next string) (Bump, error) {
	need := RequiredBump(c, base)
	return need, CheckBump(base, next, need)
}

// ParseClassification is the classification its [Classification.String]
// names, false for any other name ("UNKNOWN" and "" included).
func ParseClassification(s string) (Classification, bool) {
	for _, c := range []Classification{NonBreaking, PotentialBreaking, Breaking} {
		if c.String() == s {
			return c, true
		}
	}
	return NonBreaking, false
}

// CheckBump returns nil when next is at least the bump need above base, and an
// error that names the smallest acceptable version otherwise. Both must be
// semver; next must be higher than base.
func CheckBump(base, next string, need Bump) error {
	b, err := semver.Parse(base, semver.Lenient)
	if err != nil {
		return fmt.Errorf("the published version %q is not semver", base)
	}
	n, err := semver.Parse(next, semver.Lenient)
	if err != nil {
		return fmt.Errorf("version %q is not semver", next)
	}
	// A release candidate's fixes ship as the version it was a candidate for:
	// the same major.minor.patch, or a later prerelease of it, satisfies any bump.
	// The caller still checks the change since the last final release, which
	// the candidate line's own bump must satisfy.
	if b.Prerelease() != "" && n.Major() == b.Major() && n.Minor() == b.Minor() && n.Patch() == b.Patch() && n.GreaterThan(b) {
		return nil
	}
	f := floorOf(b, need)
	// A prerelease of the floor (2.0.0-rc.1) is the same bump as the floor.
	if n.Major() > f.Major() || n.Major() == f.Major() && (n.Minor() > f.Minor() ||
		n.Minor() == f.Minor() && n.Patch() >= f.Patch() && n.GreaterThan(b)) {
		return nil
	}
	return &BumpError{Next: next, Base: base, Need: need, Floor: f.String()}
}

// BumpError is a declared version below the bump its change needs: Floor
// is the smallest version CheckBump accepts.
type BumpError struct {
	Next, Base, Floor string
	Need              Bump
}

func (e *BumpError) Error() string {
	return fmt.Sprintf("%s needs a %s bump over %s: publish %s or higher", e.Next, e.Need, e.Base, e.Floor)
}

// floor is the smallest version need allows above the published version
// base.
func floor(base string, need Bump) (string, error) {
	b, err := semver.Parse(base, semver.Lenient)
	if err != nil {
		return "", fmt.Errorf("the published version %q is not semver", base)
	}
	f := floorOf(b, need)
	return f.String(), nil
}

// floorOf is the smallest version need allows above b.
func floorOf(b *semver.Version, need Bump) semver.Version {
	switch need {
	case BumpMajor:
		return b.IncMajor()
	case BumpMinor:
		return b.IncMinor()
	}
	return b.IncPatch()
}

// addsFunction says a change at path adds to what the service offers or
// uses: a configuration, an interface or a dependency.
func addsFunction(path string) bool {
	for _, p := range []string{"configurations", "interfaces", "dependencies"} {
		if path == p || strings.HasPrefix(path, p+"[") || strings.HasPrefix(path, p+".") {
			return true
		}
	}
	return false
}
