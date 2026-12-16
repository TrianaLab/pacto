package scenario

import (
	"strings"
	"testing"
)

// TestComposeOrgTravels: every file of every generated service travels in
// the organization file the Compose seed reads, so the browser leg never
// stops at projecting it.
func TestComposeOrgTravels(t *testing.T) {
	org, err := composeOrg()
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(org, "\n"+composeOrgMarker) + 1; n < ComposeOrgRevisions() {
		t.Fatalf("%d records for %d revisions", n, ComposeOrgRevisions())
	}
}
