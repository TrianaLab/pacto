package cli

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
)

// TestOwnerPolicyReaderReadsTheFlagsTrust (owner-policy-reader-not-one-per-process):
// pacto fleet --delivery-trust, pacto mcp --delivery-trust and pacto
// delivery plan --trust each make the trust config the flag names the
// process's own: the owner-policy reader the fleet list, the binding base
// and the provision plan share verifies the target snapshots with it, not
// with $PACTO_DELIVERY_TRUST alone. A trust file that cannot be read says
// so; one never consulted would read "trust missing".
func TestOwnerPolicyReaderReadsTheFlagsTrust(t *testing.T) {
	t.Setenv(app.TrustEnv, "")
	trust := filepath.Join(t.TempDir(), "absent-trust.yaml")
	for _, c := range []struct{ path, flag string }{{"fleet", "delivery-trust"}, {"mcp", "delivery-trust"}, {"delivery plan", "trust"}} {
		svc := app.NewService(nil, nil)
		root := newRootCommand(svc, VersionInfo{Version: "dev"}, defaultDeps())
		cmd, _, err := root.Find(strings.Fields(c.path))
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.ParseFlags([]string{"--" + c.flag + "=" + trust}); err != nil { // as cobra parses it, inherited flags included
			t.Fatalf("%s: %v", c.path, err)
		}
		cmd.SetContext(context.Background())
		if err := root.PersistentPreRunE(cmd, nil); err != nil {
			t.Fatal(err)
		}
		readers := map[string]app.OwnerPolicyFunc{"the process's reader": svc.OwnerPolicyReader()}
		if c.path == "delivery plan" {
			readers["the provision plan's reader"] = ownerPolicyReader(cmd)
		}
		for name, read := range readers {
			if p, why := read(context.Background(), "reg.example/payments/pg"); p != nil || !strings.Contains(why, "trust unreadable") {
				t.Errorf("%s, %s: %+v %q", c.path, name, p, why)
			}
		}
	}
}
