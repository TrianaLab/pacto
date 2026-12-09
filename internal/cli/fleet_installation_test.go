package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestFleetInstallationFlag (A5, E77): fleet search, get, graph and explain
// with --installation read one child's services by domain; JSON pages with
// the cursor, text lists installation > domain > service, a graph or an
// explain notes the child answers its own detail, and an unread child
// prints its error.
func TestFleetInstallationFlag(t *testing.T) {
	answer := &fleet.FederationAnswer{Installation: "key-eu", Completeness: fleet.CompletenessComplete, Total: 2,
		Services: []fleet.FederatedService{{Name: "orders"}, {Domain: "pay", Name: "api", Status: "Compliant"}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return time.Unix(0, 0) }},
		fleet.NewMemorySource("pacto-installation:eu", fleet.SourceKindInstallation, &fleet.Collection{Installation: answer}),
		fleet.NewMemorySource("pacto-installation:us", fleet.SourceKindInstallation, &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceUnavailable,
			Error: &fleet.SourceError{Code: fleet.InstallationUnread, Message: "us did not answer"}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	run := func(iq fleet.InstallationQuery, detail bool, format string) (string, string, error) {
		cmd := &cobra.Command{}
		addPageFlags(cmd)
		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		_ = cmd.Flags().Set("page-size", "1")
		err := fleetInstallation(cmd, q, iq, detail, format)
		return out.String(), errOut.String(), err
	}
	js, _, err := run(fleet.InstallationQuery{Installation: "eu"}, false, "json")
	var page struct{ NextCursor string }
	if err != nil || json.Unmarshal([]byte(js), &page) != nil || page.NextCursor == "" {
		t.Fatalf("json pages with the cursor: %s %v", js, err)
	}
	text, note, err := run(fleet.InstallationQuery{Installation: "eu", Service: "pay/api"}, true, "text")
	if err != nil || !strings.Contains(text, "installation eu: complete, 2 service(s), as of") || !strings.Contains(text, "  pay\n    api Compliant") || !strings.Contains(note, "note: the parent reads") {
		t.Fatalf("text %q note %q %v", text, note, err)
	}
	if text, _, _ = run(fleet.InstallationQuery{Installation: "eu", Text: "orders"}, false, "text"); !strings.Contains(text, "(no domain)\n    orders Unknown") {
		t.Fatalf("no domain, no status %q", text)
	}
	if text, _, _ = run(fleet.InstallationQuery{Installation: "us"}, false, "text"); !strings.Contains(text, "INSTALLATION_UNREAD us did not answer") {
		t.Fatalf("unread %q", text)
	}
	if _, _, err = run(fleet.InstallationQuery{Installation: "eu", Service: "nope"}, true, "text"); err == nil {
		t.Fatal("an absent child service is an error")
	}
	if _, _, err = run(fleet.InstallationQuery{Installation: "eu", Offset: 1}, false, "json"); err != nil {
		t.Fatal(err)
	}
	cmd := &cobra.Command{}
	addPageFlags(cmd)
	_ = cmd.Flags().Set("cursor", "x")
	if err := fleetInstallation(cmd, q, fleet.InstallationQuery{Installation: "eu", Offset: 1}, false, "json"); err == nil {
		t.Fatal("a cursor and an offset together are refused")
	}
}
