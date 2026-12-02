package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestBlockCallerGoldenPathReadsDetectedLists: a create planned on the CLI
// checks its values against the allowed lists of the installation
// --detected names, and reads none from a detection it cannot read.
func TestBlockCallerGoldenPathReadsDetectedLists(t *testing.T) {
	t.Setenv(app.TrustEnv, "")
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
	var stderr strings.Builder
	cmd.SetErr(&stderr)
	if bc, err = a.caller(cmd, svc, defaultDeps(), gp); err != nil || bc.Declare.Create.AllowedFor("prod") != nil {
		t.Fatalf("an unread detection gave lists: %v", err)
	}
	if !strings.Contains(stderr.String(), "--detected "+a.req.Detected+" was not read whole (") {
		t.Fatalf("the unread detection's reason is lost: %q", stderr.String())
	}
	a.req.Detected = ""
	if bc, err = a.caller(cmd, svc, defaultDeps(), gp); err != nil || bc.Declare.Create.AllowedFor != nil {
		t.Fatalf("no --detected read lists: %v", err)
	}
}

// TestBlockCallerGoldenPathReadsTrust: a golden-path start verifies the
// path with the template key --trust-key names, so a path signed by it plans;
// an unreadable --trust-key is refused before anything is read.
func TestBlockCallerGoldenPathReadsTrust(t *testing.T) {
	t.Setenv(app.TrustEnv, "")
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pem, _ := delivery.PublicKeyPEM(pub)
	file := filepath.Join(t.TempDir(), "org.pub")
	if err := os.WriteFile(file, []byte(pem), 0o600); err != nil {
		t.Fatal(err)
	}
	gp := block.Change{Kind: block.KindGoldenPath, Start: &block.Start{GoldenPath: &block.Ref{Repo: "r/paths/http", Version: "1.0.0"}}}
	a := &blockArgs{runTrust: app.RunTrust{Key: file}}
	bc, err := a.caller(cmd, app.NewService(nil, nil), defaultDeps(), gp)
	if err != nil || bc.Declare.Create.Trust == nil || bc.Declare.Create.Trust.Keys[0].Role != delivery.RoleTemplate {
		t.Fatalf("%+v %v", bc.Declare.Create, err)
	}
	a.runTrust.Key = filepath.Join(t.TempDir(), "missing.pub")
	if _, err := a.caller(cmd, app.NewService(nil, nil), defaultDeps(), gp); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}
