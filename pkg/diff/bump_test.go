package diff

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

func TestRequiredBump(t *testing.T) {
	cases := []struct {
		c    Classification
		base string
		want Bump
	}{
		{Breaking, "1.4.0", BumpMajor},
		{Breaking, "0.4.0", BumpMinor},
		{Breaking, "not-semver", BumpMajor},
		{PotentialBreaking, "1.4.0", BumpMinor},
		{PotentialBreaking, "0.4.0", BumpMinor},
		{NonBreaking, "1.4.0", BumpPatch},
	}
	for _, c := range cases {
		if got := RequiredBump(c.c, c.base); got != c.want {
			t.Errorf("%s over %s: got %s, want %s", c.c, c.base, got, c.want)
		}
	}
}

func TestCheckBump(t *testing.T) {
	ok := []struct {
		base, next string
		need       Bump
	}{
		{"2.4.0", "3.0.0", BumpMajor},
		{"2.4.0", "3.0.0-rc.1", BumpMajor},
		{"2.4.0", "2.5.0", BumpMinor},
		{"2.4.0", "3.1.0", BumpMinor},
		{"2.4.0", "2.4.1", BumpPatch},
		{"0.4.0", "0.5.0", BumpMinor},
		{"2.4.1", "2.5.0", BumpPatch},
		// A release candidate's fixes ship as its release, whatever they are.
		{"2.0.0-rc.1", "2.0.0", BumpMajor},
		{"2.0.0-rc.1", "2.0.0-rc.2", BumpMajor},
		{"2.0.0-rc.1", "2.0.0", BumpMinor},
	}
	for _, c := range ok {
		if err := CheckBump(c.base, c.next, c.need); err != nil {
			t.Errorf("%s -> %s (%s): %v", c.base, c.next, c.need, err)
		}
	}
	bad := []struct {
		base, next string
		need       Bump
		msg        string
	}{
		{"2.4.0", "2.5.0", BumpMajor, "publish 3.0.0 or higher"},
		{"2.4.0", "2.4.1", BumpMinor, "publish 2.5.0 or higher"},
		{"2.4.0", "2.4.0", BumpPatch, "publish 2.4.1 or higher"},
		{"2.4.0-rc.1", "2.4.0-rc.0", BumpPatch, "patch bump"},
		{"2.0.0-rc.1", "2.0.1", BumpMajor, "publish 3.0.0 or higher"},
		{"x", "1.0.0", BumpPatch, "published version"},
		{"1.0.0", "x", BumpPatch, `version "x" is not semver`},
	}
	for _, c := range bad {
		if err := CheckBump(c.base, c.next, c.need); err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s -> %s (%s): %v, want %q", c.base, c.next, c.need, err, c.msg)
		}
	}
}

func TestFloorOfBump(t *testing.T) {
	for _, tc := range []struct {
		base string
		need Bump
		want string
	}{
		{"1.4.2", BumpPatch, "1.4.3"},
		{"1.4.2", BumpMinor, "1.5.0"},
		{"1.4.2", BumpMajor, "2.0.0"},
		{"0.3.1", RequiredBump(Breaking, "0.3.1"), "0.4.0"},
		{"2.0.0-rc.1", BumpPatch, "2.0.0"},
	} {
		if got, err := floor(tc.base, tc.need); err != nil || got != tc.want {
			t.Errorf("floor(%s, %s) = %q, %v; want %s", tc.base, tc.need, got, err, tc.want)
		}
	}
	if _, err := floor("latest", BumpPatch); err == nil {
		t.Error("a non-semver base must fail")
	}
}

// TestSuggestedBump: an addition of function that breaks nothing derives a
// minor; a non-breaking change that adds none, or adds a description or
// an environment, a patch; and a breaking one keeps
// the bump it needs.
func TestSuggestedBumpRule(t *testing.T) {
	for _, tc := range []struct {
		r    Result
		want Bump
	}{
		{Result{Classification: NonBreaking, Changes: []Change{{Type: Added, Path: "configurations[db]"}}}, BumpMinor},
		{Result{Classification: NonBreaking, Changes: []Change{{Type: Added, Path: "service.summary"}}}, BumpPatch},
		{Result{Classification: NonBreaking, Changes: []Change{{Type: Added, Path: "environments[pr-1]"}}}, BumpPatch},
		{Result{Classification: NonBreaking, Changes: []Change{{Type: Added, Path: "interfaces"}}}, BumpMinor},
		{Result{Classification: NonBreaking, Changes: []Change{{Type: Modified}}}, BumpPatch},
		{Result{Classification: Breaking, Changes: []Change{{Type: Added}}}, BumpMajor},
	} {
		if got := suggestedBump(&tc.r, "1.2.3"); got != tc.want {
			t.Errorf("%+v: %s, want %s", tc.r, got, tc.want)
		}
	}
}

// TestNextVersion: the one version rule raises the baseline by the bump
// the change since it needs, and names no version over a non-semver one.
func TestNextVersion(t *testing.T) {
	ctx := context.Background()
	base := &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "a", Version: "1.2.0"}}}
	local := &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "a", Version: "1.2.0", Summary: "x"}}}
	if v, c, b := NextVersion(ctx, base, local, "1.2.0"); v != "1.2.1" || c != NonBreaking || b != BumpPatch {
		t.Fatalf("%s %s %s", v, c, b)
	}
	if v, _, _ := NextVersion(ctx, base, local, "latest"); v != "" {
		t.Fatalf("over a non-semver baseline: %q", v)
	}
}

// TestNextTakesTheSuggestedBump: the one version rule derives a minor for an
// addition of function, and Follows still accepts the patch the rule
// derived before, above a skipped release.
func TestNextTakesTheSuggestedBump(t *testing.T) {
	r := &Result{Classification: NonBreaking, Changes: []Change{{Type: Added, Path: "configurations[db]"}}}
	if v, b := Next(r, "1.2.3"); v != "1.3.0" || b != BumpMinor {
		t.Fatalf("Next = %s %s", v, b)
	}
	for tag, want := range map[string]bool{"1.3.0": true, "1.2.4": true, "1.2.5": false, "2.0.0": false} {
		if got := Follows(r, "1.2.3", "", tag); got != want {
			t.Errorf("Follows(%s) = %v, want %v", tag, got, want)
		}
	}
	if !Follows(r, "1.2.3", "1.2.9", "1.2.10") || !Follows(r, "1.2.3", "1.2.9", "1.3.0") {
		t.Error("a skipped release raises both rules above it")
	}
	if got := Above("1.2.4", ""); got != "1.2.4" {
		t.Errorf("Above with no skipped = %s", got)
	}
}

// TestCheckBumpNamesTheFloor: a refused declaration carries the smallest
// version CheckBump accepts.
func TestCheckBumpNamesTheFloor(t *testing.T) {
	var be *BumpError
	if err := CheckBump("1.4.2", "1.4.3", BumpMajor); !errors.As(err, &be) || be.Floor != "2.0.0" {
		t.Fatalf("err = %v", err)
	}
}
