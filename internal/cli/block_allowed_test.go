package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/detect"
)

// TestBlockCallerGoldenPathReadsDetectedLists: a create planned on the CLI
// checks its values against the allowed lists of the installation
// --detected names, and reads none from a detection it cannot read.
func TestBlockCallerGoldenPathReadsDetectedLists(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	cmd.SetErr(&strings.Builder{})
	svc := app.NewService(nil, nil)
	data, err := detect.Encode(detect.Result{AsOf: time.Now().UTC(), Installation: &detect.Installation{Allowed: &detect.AllowedAd{Domains: []string{"apps.acme.io"}}}})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "detected.json")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	gp := block.Change{Kind: block.KindGoldenPath, Start: &block.Start{GoldenPath: &block.Ref{Repo: "r/paths/http", Version: "1.0.0"}}}
	a := &blockArgs{req: app.DeclareRequest{Detected: file}}
	bc, err := a.caller(cmd, svc, defaultDeps(), gp)
	if err != nil || bc.Declare.Create == nil {
		t.Fatal(err)
	}
	if l := bc.Declare.Create.AllowedFor("prod"); l == nil || !slices.Equal(l.Domains, []string{"apps.acme.io"}) {
		t.Fatalf("lists = %+v", l)
	}
	a.req.Detected = filepath.Join(t.TempDir(), "missing.json")
	if bc, err = a.caller(cmd, svc, defaultDeps(), gp); err != nil || bc.Declare.Create.AllowedFor("prod") != nil {
		t.Fatalf("an unread detection gave lists: %v", err)
	}
	a.req.Detected = ""
	if bc, err = a.caller(cmd, svc, defaultDeps(), gp); err != nil || bc.Declare.Create != nil {
		t.Fatalf("no --detected set a create: %v", err)
	}
}
