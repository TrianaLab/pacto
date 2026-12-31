package app

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestUnattachedNotes (cold test r18 R18-1): an attachment to the service
// itself, which the contract records nowhere, is a warning whose command is
// the caller's own call attached to a route; one to a configuration is none.
func TestUnattachedNotes(t *testing.T) {
	c := block.Change{Kind: block.KindService, Name: "pay", Registry: "reg.io/acme", Edit: &block.Edit{Set: map[string]any{
		block.AttachPath: []any{map[string]any{"attachable": "tls", "target": ""}, map[string]any{"attachable": "nightly", "target": "db"}}}}}
	notes := unattachedNotes(c)
	if len(notes) != 1 || notes[0].Code != refusal.CertificateUnattached || !refusal.Warns(notes[0].Code) ||
		!strings.Contains(notes[0].Command, "--attach 'tls=<route>'") || !strings.Contains(notes[0].Command, "--attach nightly=db") {
		t.Fatalf("%+v", notes)
	}
}
