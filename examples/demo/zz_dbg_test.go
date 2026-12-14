package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func init() {
	dbgHook = func(t *testing.T, q *fleet.Query) {
		snap := q.SnapshotForSerialization()
		for _, r := range snap.Revisions {
			if r.Service == previewService {
				t.Logf("%s valid=%v %v", r.Version, r.Valid, r.Validation)
			}
		}
	}
}
