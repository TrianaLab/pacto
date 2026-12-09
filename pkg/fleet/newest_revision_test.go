package fleet

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// TestNewestRevision pins the one newest every surface picks (X1): semver
// precedence, a non-semver version after every semver one (D2), equal
// versions by key, and keep filtering before the order is read.
func TestNewestRevision(t *testing.T) {
	revs := map[RevisionKey]*ContractRevision{
		"a": {Key: "a", Version: "1.10.0", Contract: &contract.Contract{}},
		"b": {Key: "b", Version: "1.9.0", Contract: &contract.Contract{}},
		"c": {Key: "c", Version: "1.10.0"},
		"d": {Key: "d", Version: "latest"},
	}
	snap := &FleetSnapshot{Revisions: revs}
	svc := &ServiceRecord{Revisions: []RevisionKey{"b", "a", "c", "d", "gone"}}
	withContract := func(r *ContractRevision) bool { return r.Contract != nil }
	semverOnly := func(r *ContractRevision) bool { return r.Version != "latest" }
	for name, tc := range map[string]struct {
		keep func(*ContractRevision) bool
		want RevisionKey
	}{
		"non-semver last":       {nil, "d"},
		"equal versions by key": {semverOnly, "c"},
		"keep filters first":    {withContract, "a"},
		"nothing kept":          {func(*ContractRevision) bool { return false }, ""},
	} {
		got := NewestRevision(snap, svc, tc.keep)
		if (got == nil && tc.want != "") || (got != nil && got.Key != tc.want) {
			t.Errorf("%s: got %+v, want %q", name, got, tc.want)
		}
	}
}
