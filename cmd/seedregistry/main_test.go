package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
	checkWorkedExample(t, m[1], out.String())
}

// checkWorkedExample (cold test r13 B5): the services the help names are
// listed, and the help's worked example, its placeholders filled from the
// listing, plans against the seed with no refusal; the same route through
// a gateway the seed does not hold is refused by the plan and by pacto
// validate alike, both naming the pinned golden path.
func checkWorkedExample(t *testing.T, registry, offerings string) {
	t.Helper()
	var svcs bytes.Buffer
	if err := pacto(t.Context(), &svcs, "block", "list", "--registry", registry, "--kind", "service"); err != nil ||
		!strings.Contains(svcs.String(), "\t"+ExampleService+"\t") || !strings.Contains(svcs.String(), "\t"+ExampleGateway+"\t") {
		t.Fatalf("services: %v\n%s", err, svcs.String())
	}
	refOf := func(name string) string {
		m := regexp.MustCompile(`\t` + name + `\t(\S+)`).FindStringSubmatch(offerings)
		if m == nil {
			t.Fatalf("no offering %s", name)
		}
		return "oci://" + m[1]
	}
	example := strings.NewReplacer("<registry>", registry, "<postgresql>", refOf("postgresql"), "<backup>", refOf("backup"),
		"<http-route>", refOf("http-route"), "<location>", "acme-backups", "<host>", "pay.apps.example.io").Replace(block.ServiceEditCLIExample)
	args := shellWords(strings.TrimPrefix(example, "pacto "))
	var out bytes.Buffer
	if err := pacto(t.Context(), &out, args...); err != nil || !strings.Contains(out.String(), "intent: sha256:") ||
		!strings.Contains(out.String(), "configurations.web.values.host: no installation list was read here") || !strings.Contains(out.String(), "  because ") {
		t.Fatalf("the help's worked example: %v\n%s", err, out.String())
	}
	checkMissingGateway(t, registry, example, refOf("http-route"))
}

// checkMissingGateway: the worked example's route through a gateway the
// seed does not hold is refused by pacto validate on a checkout and by the
// plan alike, both naming the pinned golden path.
func checkMissingGateway(t *testing.T, registry, example, route string) {
	t.Helper()
	var out bytes.Buffer
	dir := t.TempDir()
	routed := strings.Replace(exampleServiceYAML, "workload: service", "configurations:\n  - name: web\n    ref: "+route+
		"\n    configuration: provisioning\n    required: true\n    values: {host: pay.apps.example.io, visibility: internal, gateway: no-such-gateway, interface: api}\nworkload: service", 1)
	if err := errors.Join(os.MkdirAll(dir+"/interfaces", 0o700), os.WriteFile(dir+"/pacto.yaml", []byte(routed), 0o600),
		os.WriteFile(dir+"/interfaces/openapi.yaml", []byte(exampleOpenAPI), 0o600)); err != nil {
		t.Fatal(err)
	}
	if err := pacto(t.Context(), &out, "validate", dir); err == nil || !strings.Contains(out.String(), "[ParameterOutOfRange] configurations.web.values.gateway") ||
		!strings.Contains(out.String(), "--start golden-path:"+registry+"/shared-gateway@sha256:") {
		t.Errorf("validate did not flag the missing gateway: %v\n%s", err, out.String())
	}
	planned := strings.Replace(example, "edge-gateway", "no-such-gateway", 1)
	out.Reset()
	err := pacto(t.Context(), &out, shellWords(strings.TrimPrefix(planned, "pacto "))...)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterOutOfRange || !strings.Contains(r.CLI, "--start golden-path:"+registry+"/shared-gateway@sha256:") {
		t.Errorf("plan and validate disagree on the missing gateway: %v\n%s", err, out.String())
	}
}

// shellWords splits s as a POSIX shell does for the help's examples:
// fields apart by blanks, a single-quoted run kept whole, a backslash at a
// line's end joining lines.
func shellWords(s string) []string {
	var out []string
	var b strings.Builder
	in, quoted := false, false
	for _, r := range strings.ReplaceAll(s, "\\\n", " ") {
		switch {
		case r == '\'':
			quoted, in = !quoted, true
		case !quoted && (r == ' ' || r == '\n'):
			if in {
				out, in = append(out, b.String()), false
				b.Reset()
			}
		default:
			b.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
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

// TestPushServicesNeedsTheRegistry: with no registry to read, no service
// is published.
func TestPushServicesNeedsTheRegistry(t *testing.T) {
	if err := pushServices(t.Context(), "127.0.0.1:1/acme", t.TempDir()+"/k", t.TempDir()); err == nil {
		t.Fatal("published to no registry")
	}
}
