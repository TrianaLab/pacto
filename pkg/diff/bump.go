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
// published as baseline: baseline raised by the bump the change since base
// requires, "" when baseline is not semver. It is the one version rule:
// publish.DeriveVersion and a claim that continues the contract standing for
// an outside system (fleet.ContinueClaim) both read it.
func NextVersion(ctx context.Context, base, local *contract.Bundle, baseline string) (string, Classification, Bump) {
	class := Compare(ctx, base.Contract, local.Contract, base.FS, local.FS).Classification
	bump := RequiredBump(class, baseline)
	version, _ := Floor(baseline, bump)
	return version, class, bump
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

// SuggestedBump is the bump a version Pacto derives for change r takes over
// base: RequiredBump, raised to a minor when a non-breaking change adds
// something, as semver numbers new function (cold test r11 M14). A version
// a person sets is still checked against RequiredBump only.
func SuggestedBump(r *Result, base string) Bump {
	need := RequiredBump(r.Classification, base)
	if need == BumpPatch && slices.ContainsFunc(r.Changes, func(c Change) bool { return c.Type == Added && addsFunction(c.Path) }) {
		return BumpMinor
	}
	return need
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
	floor := floorOf(b, need)
	// A prerelease of the floor (2.0.0-rc.1) is the same bump as the floor.
	if n.Major() > floor.Major() || n.Major() == floor.Major() && (n.Minor() > floor.Minor() ||
		n.Minor() == floor.Minor() && n.Patch() >= floor.Patch() && n.GreaterThan(b)) {
		return nil
	}
	return fmt.Errorf("%s needs a %s bump over %s: publish %s or higher", next, need, base, floor.String())
}

// Floor is the smallest version need allows above the published version
// base: the version the version rule derives for an undeclared one.
func Floor(base string, need Bump) (string, error) {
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
