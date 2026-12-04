package cli

import (
	"testing"

	"github.com/spf13/cobra"
)

// TestDay2ParamsReadTheFlags: no day-2 flag is no parameters; replicas,
// even 0, and the rest are the request's parameters.
func TestDay2ParamsReadTheFlags(t *testing.T) {
	cmd := &cobra.Command{}
	addRequestFlags(cmd)
	if p := day2Params(cmd); p != nil {
		t.Fatalf("no flag: %+v", p)
	}
	_ = cmd.Flags().Set("replicas", "0")
	_ = cmd.Flags().Set("expires-at", "2026-12-02T12:00:00Z")
	if p := day2Params(cmd); p == nil || p.Replicas == nil || *p.Replicas != 0 || p.ExpiresAt != "2026-12-02T12:00:00Z" {
		t.Fatalf("scale to zero: %+v", p)
	}
}
