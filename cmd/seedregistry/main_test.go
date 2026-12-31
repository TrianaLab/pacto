package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/tasks"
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
	checkCommandsParse(t, usage)
	checkBootstrapPlans(t, usage)
	// the first line says the registry is ready (unified audit U44), and no
	// line says a key publishes, which only a person's login does (cold test r16 M14)
	if !strings.HasPrefix(usage, "Ready: the registry serves on ") || strings.Contains(usage, "Publish with the installation key") {
		t.Errorf("the usage's ready line or key wording:\n%s", usage)
	}
	// the MCP command names the fleet and the index it reads (cold test r15 M21)
	if !strings.Contains(usage, "pacto mcp --fleet --index "+m[1]+"/pacto-index --registry "+m[1]+" ") || strings.Contains(usage, "--delivery ") {
		t.Errorf("the usage's pacto mcp is not explicit:\n%s", usage)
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
	// The environment the usage exports, as a person who reads it has it
	// before running a task: the trust that verifies golden paths (the
	// golden path start task reads it), and a kubeconfig that names no
	// cluster.
	t.Setenv("PACTO_DELIVERY_TRUST", trust[1])
	t.Setenv("KUBECONFIG", regexp.MustCompile(`KUBECONFIG=(\S+)`).FindStringSubmatch(usage)[1])
	ran := checkTaskExamples(t, m[1])
	checkEveryKindReads(t, m[1])
	agentKey := regexp.MustCompile(`--sign-key (\S+agent\.key)`).FindStringSubmatch(usage)
	if agentKey == nil {
		t.Fatalf("the usage names no agent key:\n%s", usage)
	}
	checkAgentDrafts(t, m[1], agentKey[1])
	cs := mcpSession(t, m[1])
	checkEveryKindReadsOnBothSurfaces(t, m[1], cs)
	checkTasksAgreeOnMCP(t, m[1], cs, ran)
	checkNextStepsRun(t, m[1], cs)
	checkRefusalNextsRun(t, m[1])
	checkEveryNextConverges(t, m[1], cs)
	checkEveryKindSchemaReads(t, cs, m[1])
	checkPlanAndTestShareTheResolver(t, m[1])
	checkOneDraftPerIntent(t, m[1], agentKey[1], cs)
}

// checkCommandsParse: every command the usage prints parses: its flags are
// the command's own.
// checkBootstrapPlans (cold test W14): the bootstrap line the usage prints
// verifies the recipe with the key it names and writes a plan.
func checkBootstrapPlans(t *testing.T, usage string) {
	t.Helper()
	line := regexp.MustCompile(`pacto (bootstrap oracle --recipe .*)`).FindStringSubmatch(usage)
	if line == nil {
		t.Errorf("the usage names no bootstrap:\n%s", usage)
		return
	}
	args := strings.Fields(strings.NewReplacer("<region>", "eu-madrid-1", "<compartment>", "ocid1.compartment.oc1..aaaa",
		"plan.json", filepath.Join(t.TempDir(), "plan.json")).Replace(line[1]))
	var out bytes.Buffer
	if err := pacto(t.Context(), &out, args...); err != nil {
		t.Errorf("%s: %v\n%s", line[0], err, out.String())
	}
}

func checkCommandsParse(t *testing.T, usage string) {
	t.Helper()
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
}

// checkAgentDrafts (cold test r14) walks the agent's path with the key the
// usage prints: a plan that was itself refused carries no intent digest, and
// publishing it writes nothing and names why (round 13 B2); every start kind
// the preview help names (scratch, external, golden path and an edit of a
// published service) previews as a draft-<n> tag, never a version, with
// nothing written to the working tree (round 13 B4).
func checkAgentDrafts(t *testing.T, registry, key string) {
	t.Helper()
	sd := seedCLI{t: t, registry: registry}
	before := sd.services()
	checkRefusedPublish(sd, key, before)
	checkDraftStarts(sd, key)
	if after := sd.services(); after != before {
		t.Fatalf("a draft took a version:\n%s\nwas\n%s", after, before)
	}
	if entries, _ := os.ReadDir("."); slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "pacto.yaml" }) {
		t.Fatal("a preview wrote into the working tree")
	}
}

// seedCLI runs pacto against the seeded registry.
type seedCLI struct {
	t        *testing.T
	registry string
}

// refOf is the reference the registry lists for the block of kind named name.
func (sd seedCLI) refOf(kind, name string) string {
	var out bytes.Buffer
	if err := pacto(sd.t.Context(), &out, "block", "list", "--registry", sd.registry, "--kind", kind); err != nil {
		sd.t.Fatal(err)
	}
	m := regexp.MustCompile(`\t` + name + `\t(\S+)`).FindStringSubmatch(out.String())
	if m == nil {
		sd.t.Fatalf("no %s %s:\n%s", kind, name, out.String())
	}
	return m[1]
}

// planFile plans args as JSON into a file and answers its path and the plan's error.
func (sd seedCLI) planFile(args ...string) (string, error) {
	var out bytes.Buffer
	err := pacto(sd.t.Context(), &out, append(append([]string{"block", "plan"}, args...), "--registry", sd.registry, "-o", "json")...)
	f := sd.t.TempDir() + "/plan.json"
	if werr := os.WriteFile(f, out.Bytes(), 0o600); werr != nil {
		sd.t.Fatal(werr)
	}
	return f, err
}

// services is the registry's service listing.
func (sd seedCLI) services() string {
	var out bytes.Buffer
	_ = pacto(sd.t.Context(), &out, "block", "list", "--registry", sd.registry, "--kind", "service")
	return out.String()
}

// checkRefusedPublish: a refused plan carries no intent digest, and
// publishing it writes nothing and names why.
func checkRefusedPublish(sd seedCLI, key, before string) {
	t := sd.t
	route := "oci://" + sd.refOf("offering", "http-route")
	refused, err := sd.planFile("service/"+ExampleService, "--set", `add_configuration_refs=[{"name":"web","ref":"`+route+`","values":{"host":"pay.apps.example.io","visibility":"internal","gateway":"no-such-gateway"}}]`)
	raw, _ := os.ReadFile(refused)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.GatewayUnknown || strings.Contains(string(raw), `"intentDigest": "sha256`) {
		t.Fatalf("the refused plan: %v\n%s", err, raw)
	}
	var out bytes.Buffer
	err = pacto(t.Context(), &out, "block", "publish", "--plan", refused, "--draft", "--on-behalf-of", "dana", "--sign-key", key, "--rekor-url", "", "--registry", sd.registry)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.GatewayUnknown || sd.services() != before {
		t.Fatalf("publishing a refused plan: %v\n%s", err, out.String())
	}
}

// checkDraftStarts: every start kind previews as a draft, except the
// golden path, whose files change CI or code owners (TemplateFileSensitive):
// only a person publishes it, so a --draft preview writes no step and keeps
// the plan as a pending preview draft for the person (unified audit R9-14,
// as pacto_block_publish holds it).
func checkDraftStarts(sd seedCLI, key string) {
	t := sd.t
	pg := "oci://" + sd.refOf("offering", "postgresql")
	for name, args := range map[string][]string{
		"scratch":     {"service/scratch-svc", "--start", "scratch", "--owner", "payments", "--interface", "api:8080/http"},
		"external":    {"service/stripe", "--start", "external:stripe", "--owner", "payments"},
		"golden path": {"golden-path/from-path", "--start", "golden-path:" + sd.refOf("golden-path", "http-postgres"), "--owner", "payments", "--language", "go"},
		"edit":        {"service/" + ExampleService, "--set", `add_configuration_refs=[{"name":"db","ref":"` + pg + `","values":{"class":"small","version":"17"}}]`},
	} {
		f, err := sd.planFile(args...)
		if err != nil {
			t.Fatalf("%s: plan: %v", name, err)
		}
		var out bytes.Buffer
		err = pacto(t.Context(), &out, "block", "preview", "--plan", f, "--draft", "--on-behalf-of", "dana", "--sign-key", key, "--rekor-url", "", "--registry", sd.registry,
			"--values", `{"class":"vcluster-small"}`)
		if name == "golden path" {
			if err != nil || !strings.HasPrefix(out.String(), "held for a person: nothing is published, only a person publishes this plan (TemplateFileSensitive)") ||
				!strings.Contains(out.String(), "a person runs pacto block preview --pending ") || strings.Contains(out.String(), ":draft-") {
				t.Fatalf("%s: preview: %v\n%s", name, err, out.String())
			}
			continue
		}
		if err != nil || !strings.Contains(out.String(), " drafted ") || !strings.Contains(out.String(), ":draft-") || !strings.Contains(out.String(), "drafted only") {
			t.Fatalf("%s: preview: %v\n%s", name, err, out.String())
		}
	}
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
	args := testutil.ShellWords(strings.TrimPrefix(example, "pacto "))
	var out bytes.Buffer
	if err := pacto(t.Context(), &out, args...); err != nil || !strings.Contains(out.String(), "intent: sha256:") ||
		!strings.Contains(out.String(), "note ALLOWED_LIST_UNCHECKED at configurations.web.values.host: no installation list was read here") || !strings.Contains(out.String(), "  because ") {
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
	if err := pacto(t.Context(), &out, "validate", dir); err == nil || !strings.Contains(out.String(), "[GatewayUnknown] configurations.web.values.gateway") ||
		!strings.Contains(out.String(), "--start golden-path:"+registry+"/shared-gateway@sha256:") {
		t.Errorf("validate did not flag the missing gateway: %v\n%s", err, out.String())
	}
	planned := strings.Replace(example, "edge-gateway", "no-such-gateway", 1)
	out.Reset()
	err := pacto(t.Context(), &out, testutil.ShellWords(strings.TrimPrefix(planned, "pacto "))...)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.GatewayUnknown || !strings.Contains(r.CLI, "--start golden-path:"+registry+"/shared-gateway@sha256:") {
		t.Errorf("plan and validate disagree on the missing gateway: %v\n%s", err, out.String())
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

// TestPushServicesNeedsTheRegistry: with no registry to read, no service
// is published.
func TestPushServicesNeedsTheRegistry(t *testing.T) {
	if err := pushServices(t.Context(), "127.0.0.1:1/acme", t.TempDir()+"/k", t.TempDir()); err == nil {
		t.Fatal("published to no registry")
	}
}

// TestHelpOpensWithTheSeedCommand (cold test r18 R18-9): --help opens with
// the one line that seeds a registry, whose flags are the command's own,
// and exits cleanly.
func TestHelpOpensWithTheSeedCommand(t *testing.T) {
	var out bytes.Buffer
	stdout = &out
	defer func() { stdout = os.Stdout }()
	code := 0
	exit = func(c int) { code = c }
	defer func() { exit = os.Exit }()
	os.Args = []string{"seedregistry", "--help"}
	main()
	lines := strings.Split(out.String(), "\n")
	if code != 0 || len(lines) < 2 || strings.TrimSpace(lines[1]) != SeedCommand {
		t.Fatalf("exit %d, help:\n%s", code, out.String())
	}
	for _, f := range testutil.ShellWords(SeedCommand)[3:] {
		if name, ok := strings.CutPrefix(f, "--"); ok && !strings.Contains(out.String(), "  -"+name+" ") {
			t.Errorf("the seed command's %s is no flag:\n%s", f, out.String())
		}
	}
}

// taskNotRun are the tasks whose command a seeded registry cannot run, each
// with why: they write with a person's login, write a folder or read a cluster. Their
// commands still parse (checkTaskExamples).
var taskNotRun = map[string]string{
	"Create a service": "it writes a contract folder where it runs",
	"Preview a change in a temporary environment":                       "it writes, signed by a person's login",
	"Publish a planned change":                                          "it writes, signed by a person's login",
	"Deliver a version to an environment":                               "it reads the hub's Stages",
	"Install a producer and limit its scope":                            "it resolves the members on the hub",
	"Read a Stage's, a gate's or the path to production's schema first": "",
	"Run a day-2 operation, such as a restart":                          "it proposes on the hub's Stages",
	"Back up a data store now, or restore it from a backup":             "it proposes on the hub's Stages",
	"Emergency access: elevate on a Stage, time-boxed":                  "it proposes on the hub's Stages",
	"Accept a Backstage template as a golden path":                      "it reads a Backstage catalog",
	"Add a gate to a promotion step":                                    "the seed's one step already holds its one gate block",
	"Reinstall from an exported Helm chart":                             "it reads the hub's clusters",
}

// checkTaskExamples (unified audit V20, RC18): every task line pacto --help
// prints, its placeholders filled from the seeded registry, runs as
// written and plans with no refusal; a task taskNotRun names parses.
func checkTaskExamples(t *testing.T, registry string) map[string]string {
	t.Helper()
	ran := map[string]string{}
	sd := seedCLI{t: t, registry: registry}
	ref := func(kind, name string) string { return "oci://" + sd.refOf(kind, name) }
	fill := strings.NewReplacer("<registry>", registry, "<team>", "payments", "<offering>", ref("offering", "postgresql"),
		"<http-route>", ref("offering", "http-route"), "<host>", "pay.apps.example.io", "<gateway service>", ExampleGateway,
		"<certificate>", ref("offering", "certificate"), "<route or empty>", "", "<backup>", ref("offering", "backup"), "<database>", "db",
		"<time>", time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339), "<environment offering>", ref("offering", "vcluster"), "<range>", "^2.0.0",
		"<interface ref>", ref("interface", "postgresql"), "<env>", "staging", "<field>", "maxConnections", "<account>", "123456789012",
		"<offering name>", "postgresql", "<category>", "database", "<family>", "relational", "<key>", "uri", "<api group>", "example.io",
		"<YYYY-MM-DD>", time.Now().UTC().Format(time.DateOnly), "<ladder>", SeedLadder, "<from>", "staging", "<to>", "production", "<gate block>", SeedGate,
		"<golden path ref>", ref("golden-path", block.GatewayGoldenPath))
	names := map[string]string{"Start from a golden path": "fresh-gw", "Add a backup": ExampleDatabaseService, "Offer to teams": "pg2",
		"Make an offering available in an environment, or take it away": SeedLadder, "Define an interface": "kv", "Add a field teams fill to an interface, or change its default": "postgresql",
		"Change a Stage, its gates or its approvals": SeedStage, "Add a gate to a promotion step": SeedLadder, "Compose several offerings in one service": ExampleService}
	values := map[string]string{"Add a database, a cache, a bucket or a queue": `{"class":"small","version":"17"}`, "Compose several offerings in one service": `{"class":"small","version":"17"}`,
		"Add a TLS certificate": `{"host":"pay.apps.example.io","issuer":"letsencrypt"}`, "Add a backup": `{"schedule":"0 2 * * *","storageLocation":"acme-backups"}`}
	for _, task := range tasks.Build() {
		if task.CLI == "" {
			continue // a hole pkg/tasks/testdata/gaps.yaml names
		}
		name := cmp.Or(names[task.Name], ExampleService)
		if task.Level >= 2 && task.Level <= 5 && names[task.Name] == "" {
			name = "postgresql"
		}
		line := fill.Replace(task.CLI)
		if strings.Contains(line, "<platform field>") {
			// aws-rds, whose network fields the platform owns, by default and
			// in staging, there in another region: the seeded postgresql binds
			// cloudnativepg, which owns none, so the run switches it first (the
			// level 4 task) and sets its platform fields (unified audit R12-35)
			rds := ref("adapter", "postgresql-aws-rds")
			line = strings.Replace(line, " --set ", " --set adapter="+rds+" --set adapters.staging.ref="+rds+" --set ", 1)
			line = strings.NewReplacer("--set adapter=<adapter ref>", "--set adapter="+rds,
				"--set adapterValues.<platform field>=<value>", `--set adapterValues.region=eu-west-1 --set adapterValues.subnetGroup=db-subnets --set 'adapterValues.securityGroups=["sg-0123456789abcdef0"]'`,
				"--set adapters.staging.ref=<adapter ref>", "--set adapters.staging.ref="+rds,
				"--set adapters.staging.values.<platform field>=<value>", `--set adapters.staging.values.region=eu-central-1 --set adapters.staging.values.subnetGroup=db-subnets --set 'adapters.staging.values.securityGroups=["sg-0123456789abcdef0"]'`).Replace(line)
		}
		// a task of two steps runs its first as written; the second plans
		// what the published first declares (unified audit R6-38)
		line, _, _ = strings.Cut(line, ", publish it, then ")
		line = strings.NewReplacer("<service>", ExampleService, "<name>", name, "{...}", values[task.Name], "<value>", "100", "<adapter ref>", ref("adapter", "postgresql-cloudnativepg")).Replace(line)
		if why, skip := taskNotRun[task.Name]; skip && why != "" {
			checkCommandsParse(t, line)
			continue
		}
		if strings.Contains(strings.ReplaceAll(line, "<-", ""), "<") {
			t.Errorf("%s: a placeholder is left: %s", task.Name, line)
		}
		var out bytes.Buffer
		if err := pacto(t.Context(), &out, testutil.ShellWords(strings.TrimPrefix(line, "pacto "))...); err != nil {
			t.Errorf("%s: the help's command does not run as written:\n%s\n%v\n%s", task.Name, line, err, out.String())
		}
		ran[task.Name] = line
	}
	return ran
}

// checkEveryKindReads (unified audit W23, W25): every platform-plane block
// the seed declares, and its producer with its install detail, is read by
// pacto block get by kind/name as a person types it, with no refusal.
func checkEveryKindReads(t *testing.T, registry string) {
	t.Helper()
	for _, args := range [][]string{{"ladder/" + SeedLadder}, {"stage/" + SeedStage}, {"policy/" + SeedGate}, {"placement/" + SeedPlacement},
		{"producer/" + SeedProducer}, {"producer/" + SeedProducer, "--detail", "install"}} {
		var out bytes.Buffer
		if err := pacto(t.Context(), &out, append([]string{"block", "get", "--registry", registry}, args...)...); err != nil {
			t.Errorf("pacto block get %v: %v\n%s", args, err, out.String())
		}
	}
}

// TestSeedPlatformAndTrustNeedTheirInputs: no installation key, no registry
// to declare into, or a public key that does not read seeds nothing.
func TestSeedPlatformAndTrustNeedTheirInputs(t *testing.T) {
	dir := t.TempDir()
	if err := seedPlatform(t.Context(), "127.0.0.1:1/acme", dir+"/missing.key"); err == nil {
		t.Fatal("declared with no key")
	}
	if err := writeKey(dir+"/install.key", dir+"/install.pub"); err != nil {
		t.Fatal(err)
	}
	if err := seedPlatform(t.Context(), "127.0.0.1:1/acme", dir+"/install.key"); err == nil || !strings.Contains(err.Error(), "declaring ") {
		t.Fatalf("declared into no registry: %v", err)
	}
	if err := writeBlocksTrust(dir+"/trust.yaml", dir+"/missing.pub", dir+"/install.pub"); err == nil {
		t.Fatal("trusted a missing key")
	}
}

// TestSeedProducerNeedsTheRegistry: a package that cannot be pushed, an
// adapter package the registry does not hold, or a producer the registry
// refuses, seeds no producer and says which step failed.
func TestSeedProducerNeedsTheRegistry(t *testing.T) {
	dir := t.TempDir()
	if err := writeKey(dir+"/install.key", dir+"/install.pub"); err != nil {
		t.Fatal(err)
	}
	kp, err := signing.LoadKey(dir + "/install.key")
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/platform/producers/") {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		reg.ServeHTTP(w, r)
	}))
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	svc := app.NewService(oci.NewCachedStore(oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(host))), &plugin.SubprocessRunner{})
	if err := seedProducer(t.Context(), svc, "127.0.0.1:1/acme", signing.Keyed(kp, "")); err == nil || !strings.Contains(err.Error(), "pushing the package") {
		t.Fatalf("pushed to no registry: %v", err)
	}
	if err := seedProducer(t.Context(), svc, host+"/acme", signing.Keyed(kp, "")); err == nil || !strings.Contains(err.Error(), "reading the package") {
		t.Fatalf("published with no adapter package: %v", err)
	}
	pc := publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), host)
	img, _ := random.Image(64, 1)
	digest, err := pc.Write(t.Context(), host+"/acme/crossplane/"+SeedAdapterPackage, img)
	if err == nil {
		err = pc.Tag(t.Context(), host+"/acme/crossplane/"+SeedAdapterPackage, digest, "1.1.0")
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := seedProducer(t.Context(), svc, host+"/acme", signing.Keyed(kp, "")); err == nil || !strings.Contains(err.Error(), "publishing the producer") {
		t.Fatalf("published a refused producer: %v", err)
	}
}
