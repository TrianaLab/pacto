package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestPrintPreviewState: pacto fleet get --environment answers a preview as
// pacto_fleet_get environment does, JSON whole, else one line for the
// environment and one per box (cold test 5, C23: one read path).
func TestPrintPreviewState(t *testing.T) {
	st := &fleet.PreviewState{Environment: "preview-ab12", Ready: true, Expires: "2026-12-16T09:00:00Z",
		Boxes: []fleet.PreviewBox{{Service: "shop", State: fleet.BoxReady}, {Service: "shop", Configuration: "web", State: fleet.BoxReady, URL: "https://shop.example.com"},
			{Service: "shop", Configuration: "db", State: fleet.BoxFailed, Why: "no class"}}, Unread: "evidence stale"}
	run := func(format string) string {
		var b bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetOut(&b)
		if err := printPreviewState(cmd, st, nil, format); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if got, want := run("text"), "preview-ab12: ready, owner unknown, expires 2026-12-16T09:00:00Z\n  shop ready\n  shop/web ready https://shop.example.com\n  shop/db failed no class\npartial: evidence stale\n"; got != want {
		t.Fatalf("text:\n%s\nwant:\n%s", got, want)
	}
	var back fleet.PreviewState
	if err := json.Unmarshal([]byte(run("json")), &back); err != nil || back.Environment != "preview-ab12" || len(back.Boxes) != 3 {
		t.Fatalf("json: %+v %v", back, err)
	}
	st.Ready, st.Owner, st.Expires, st.Boxes, st.Unread = false, "dev@acme.io", "", nil, ""
	if got := run("text"); got != "preview-ab12: not ready, owner dev@acme.io, expires unknown\n" {
		t.Fatalf("not ready: %q", got)
	}
	if err := printPreviewState(&cobra.Command{}, nil, errors.New("not found"), "text"); err == nil {
		t.Fatal("a read that failed printed")
	}
}
