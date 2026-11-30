package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const trustYAML = "publishers:\n  - {identity: ana@acme.com, issuer: https://accounts.google.com}\n" +
	"catalogs:\n  - {name: platform, ref: ghcr.io/acme/catalogs/platform:1.0.0, identity: ana@acme.com, issuer: https://accounts.google.com}\n"

// TestTrustFileFlag: --trust-file gives the kernel the trust list read
// whole, over the --detected advertisement; a file that is missing or does
// not validate is refused before anything is read; with neither, nothing is
// read, so nothing reads as trusted.
func TestTrustFileFlag(t *testing.T) {
	svc := app.NewService(nil, nil)
	good := writeFile(t, "trust.yaml", trustYAML)
	data, err := detect.Encode(detect.Result{AsOf: time.Now().UTC(), Installation: &detect.Installation{
		Blocks: &block.Trust{Publishers: []block.Publisher{{Identity: "bob@acme.com", Issuer: "https://accounts.google.com"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	detected := filepath.Join(t.TempDir(), "detected.json")
	if err := os.WriteFile(detected, data, 0o600); err != nil {
		t.Fatal(err)
	}
	a := &blockArgs{trustFile: good, req: app.DeclareRequest{Detected: detected}}
	f, err := a.facts(t.Context(), svc)
	if err != nil || !f.Read || f.Trust.Publishers[0].Identity != "ana@acme.com" || f.Trust.Catalogs[0].Name != "platform" {
		t.Fatalf("trust file: %+v %v", f, err)
	}
	a.trustFile = ""
	if f, err = a.facts(t.Context(), svc); err != nil || !f.Read || f.Trust.Publishers[0].Identity != "bob@acme.com" {
		t.Fatalf("detected: %+v %v", f, err)
	}
	a.req.Detected = filepath.Join(t.TempDir(), "missing.json")
	if f, err = a.facts(t.Context(), svc); err != nil || f.Read || f.Trust != nil {
		t.Fatalf("unread detection: %+v %v", f, err)
	}
	a.req.Detected = ""
	if f, err = a.facts(t.Context(), svc); err != nil || f.Read || f.Trust != nil {
		t.Fatalf("nothing named: %+v %v", f, err)
	}
	bad := writeFile(t, "bad.yaml", "publishers:\n  - {issuer: x}\n")
	for _, p := range []string{bad, filepath.Join(t.TempDir(), "missing.yaml")} {
		if _, err := trustFacts(p); !isCode(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s: %v", p, err)
		}
		cmd := &cobra.Command{}
		cmd.SetContext(t.Context())
		if _, err := (&blockArgs{trustFile: p}).caller(cmd, svc, defaultDeps(), block.Change{Kind: block.KindService}); !isCode(err, refusal.ArgumentInvalid) {
			t.Fatalf("caller with %s: %v", p, err)
		}
	}
	w := &blockWorld{}
	for _, args := range [][]string{{"list", "--registry", "r/acme"}, {"test", fakeRef}} {
		if _, _, err := w.run(t, append(args, "--trust-file", bad)...); !isCode(err, refusal.ArgumentInvalid) {
			t.Fatalf("%v: %v", args, err)
		}
		if _, _, err := w.run(t, append(args, "--trust-file", good)...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}
