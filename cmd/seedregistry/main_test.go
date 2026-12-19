package main

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
)

// usageHook runs check on the usage run prints, while the registry still
// serves, then cancels run's context.
type usageHook struct {
	check  func(string)
	cancel context.CancelFunc
}

func (h usageHook) Write(p []byte) (int, error) {
	defer h.cancel()
	h.check(string(p))
	return len(p), nil
}

// TestSeedServesTheStarterCatalog (cold test r12 B6): main seeds a
// registry that lists the starter catalog's offerings, imported under the
// organization, through the command its usage prints, and stops on an
// interrupt.
// checkUsage: the usage seedregistry prints names a registry that lists the
// starter offerings, a trust config with both keys, and commands that parse.
func checkUsage(t *testing.T, usage string) {
	t.Helper()
	m := regexp.MustCompile(`pacto block list --registry (\S+) --kind offering`).FindStringSubmatch(usage)
	trust := regexp.MustCompile(`PACTO_DELIVERY_TRUST=(\S+)`).FindStringSubmatch(usage)
	if m == nil || trust == nil || !strings.Contains(usage, "export PACTO_INSECURE_REGISTRIES=") || !strings.Contains(usage, "--sign-key ") {
		t.Errorf("usage:\n%s", usage)
		return
	}
	var out bytes.Buffer
	if err := pacto(t.Context(), &out, "block", "list", "--registry", m[1], "--kind", "offering"); err != nil {
		t.Errorf("%v\n%s", err, out.String())
	}
	// every command the usage prints parses: its flags are the command's own
	for _, line := range strings.Split(usage, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "pacto" {
			continue
		}
		root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{})
		cmd, rest, err := root.Find(fields[1:])
		if err != nil || cmd.ParseFlags(rest) != nil {
			t.Errorf("the usage prints %q, which does not parse: %v", line, err)
		}
	}
	if raw, err := os.ReadFile(trust[1]); err != nil || strings.Count(string(raw), "role: template") != 2 {
		t.Errorf("trust config: %s %v", raw, err)
	}
	for _, name := range []string{"postgresql", "bucket", "backup", "certificate", "http-route", "gateway"} {
		if !strings.Contains(out.String(), "\t"+name+"\t"+m[1]+"/"+name+":") {
			t.Errorf("no offering %s:\n%s", name, out.String())
		}
	}
}

func TestSeedServesTheStarterCatalog(t *testing.T) {
	checked := false
	check := func(usage string) {
		checked = true
		checkUsage(t, usage)
	}
	interrupt := func() { _ = syscall.Kill(os.Getpid(), syscall.SIGINT) }
	stdout = usageHook{check, interrupt}
	defer func() { stdout = os.Stdout }()
	os.Args = []string{"seedregistry", "-addr", "127.0.0.1:0", "-dir", "../../catalog/starter", "-keys", t.TempDir()}
	main()
	if !checked {
		t.Fatal("main printed no usage")
	}
}

// TestMainExitsOnAnError: a flag main does not know ends it with 1.
func TestMainExitsOnAnError(t *testing.T) {
	code := 0
	exit = func(c int) { code = c }
	defer func() { exit = os.Exit }()
	os.Args = []string{"seedregistry", "-nope"}
	main()
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
}

func TestRunRefusesABusyAddress(t *testing.T) {
	if err := run(t.Context(), opts{addr: "256.0.0.1:1"}, nil); err == nil {
		t.Fatal("listened on no address")
	}
	if err := run(t.Context(), opts{addr: "127.0.0.1:0", dir: t.TempDir()}, nil); err == nil {
		t.Fatal("seeded from an empty tree")
	}
}

// TestSeedRefusesAKeysFile: keys that name a file are refused.
func TestTrustConfigNeedsItsKeys(t *testing.T) {
	if _, err := trustConfig(t.TempDir()+"/missing.pub", ""); err == nil {
		t.Fatal("a trust config from a missing key")
	}
}

func TestSeedRefusesAKeysFile(t *testing.T) {
	f := t.TempDir() + "/file"
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := seed(t.Context(), "127.0.0.1:1", opts{keys: f}); err == nil {
		t.Fatal("seeded into a file")
	}
}
