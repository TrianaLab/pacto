package cli

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func newTestService(t *testing.T) *app.Service {
	t.Helper()
	return app.NewService(nil, nil)
}

func TestFleetOptionsIgnoresUndeclaredFlags(t *testing.T) {
	// A command that declares none of the shared source flags must still get a
	// usable zero-value FleetOptions rather than panicking or hanging.
	cmd := &cobra.Command{Use: "bare"}
	got := fleetOptions(cmd)
	if len(got.LocalRoots) != 0 || got.IncludeK8s || got.FreshnessWindow != 0 {
		t.Fatalf("want zero-value options, got %+v", got)
	}
	if got.Provenance == nil {
		t.Fatal("fleet options carry no provenance checker")
	}
}

func TestFleetFlagNamesMatchDeclaredFlags(t *testing.T) {
	root := newFleetCommand(newTestService(t), viper.New(), deps{}, &runRecorder{})
	for _, name := range fleetFlagNames() {
		if root.PersistentFlags().Lookup(name) == nil {
			t.Errorf("fleetFlagNames lists %q but newFleetCommand does not declare it", name)
		}
	}
	n := 0
	root.PersistentFlags().VisitAll(func(f *pflag.Flag) {
		if f.Name != "registry" { // pacto fleet's own: it names the index, not a source flag other commands share
			n++
		}
	})
	if n != len(fleetFlagNames()) {
		t.Errorf("newFleetCommand declares %d persistent flags, fleetFlagNames lists %d", n, len(fleetFlagNames()))
	}
}

// TestFleetOptionsCarriesTheCatalogRoots pins the flag that makes a fleet
// follow declarations instead of stopping at what someone listed. It is the
// same --root `pacto mcp` discovers a catalog from, so a reader who learned it
// there does not have to learn a second spelling here.
func TestFleetOptionsCarriesTheCatalogRoots(t *testing.T) {
	cmd := &cobra.Command{Use: "x"}
	addFleetSourceFlags(cmd.Flags())
	// A flag that is no source flag stays off the printed next step.
	cmd.Flags().Bool("read-only", false, "")
	if err := cmd.Flags().Parse([]string{"--read-only", "--root=./svc", "--root=oci://ghcr.io/acme/platform:1.4.0"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []string{"./svc", "oci://ghcr.io/acme/platform:1.4.0"}
	if got := fleetOptions(cmd).CatalogRoots; !slices.Equal(got, want) {
		t.Errorf("CatalogRoots = %v, want %v", got, want)
	}
	// And it survives the round trip back to argv, so the next-step command the
	// overview prints resolves the same closure.
	wantArgs := []string{"--root=./svc", "--root=oci://ghcr.io/acme/platform:1.4.0"}
	if got := fleetSourceArgs(cmd); !slices.Equal(got, wantArgs) {
		t.Errorf("fleetSourceArgs = %v, want %v", got, wantArgs)
	}
}

// TestFleetOptionsReadersDeclareEverySharedFlag: fleetOptions reads all ten
// source flags by name off whatever command it is handed, so a command that
// builds a snapshot but forgets one silently drops that whole source — the
// reader gets an answer, just not over the fleet they asked for. --root is the
// sharpest of them (blast radius is the answer a dependency closure matters most
// for, because a consumer nobody listed is exactly the one a breaking change
// surprises), but every one of them is a source.
func TestFleetOptionsReadersDeclareEverySharedFlag(t *testing.T) {
	for _, cmd := range []*cobra.Command{
		newImpactCommand(newTestService(t), viper.New(), defaultDeps(), newRunRecorder("dev", defaultDeps())),
		newMCPCommand(newTestService(t), "test", defaultDeps()),
	} {
		for _, name := range fleetFlagNames() {
			if cmd.Flags().Lookup(name) == nil {
				t.Errorf("pacto %s does not declare --%s, so fleetOptions reads nothing for it", cmd.Name(), name)
			}
		}
	}
}

// divergentFleetFlagTypes records every command that declares a shared fleet
// source flag under a different type, keyed by "<command path> --<flag>". Each
// entry is a deliberate narrowing whose value the command reads itself, so
// fleetOptions contributing nothing for it is correct rather than lossy.
var divergentFleetFlagTypes = map[string]string{
	// One trace document, read as bytes and handed to impact.Analyze as ad-hoc
	// observed edges. That path names every observed endpoint it cannot map to a
	// unique fleet service as a limitation; folding the same file in as a
	// repeatable observation source instead would resolve them silently.
	"pacto impact --traces": "string",
	// Reconciliation compares the snapshot's declared edges against exactly one
	// observed trace document, which it reads itself.
	"pacto fleet reconcile --traces": "string",
	// Not a source: the one Evidence Server the host agent sends its signed
	// evidence to.
	"pacto agent --evidence-url": "string",
	// The same for `pacto run`: where its rounds are sent, not a source.
	"pacto run --evidence-url": "string",
	// Not a source: the namespaces `pacto init --cluster` drafts workloads
	// from, repeatable, read by init itself and never by fleetOptions.
	"pacto init --namespace": "stringSlice",
}

// TestSharedFleetFlagTypesAreConsistent walks the command tree and fails any
// command declaring a shared fleet source flag under a type addFleetSourceFlags
// does not use. Nothing else catches this: the flag parses, the user sees it
// accepted, and fleetOptions' typed lookup then returns the zero value with an
// error it discards — so the value simply never reaches the snapshot. The two
// commands that diverge on purpose carry their reason in
// divergentFleetFlagTypes.
func TestSharedFleetFlagTypesAreConsistent(t *testing.T) {
	shared := pflag.NewFlagSet("shared", pflag.ContinueOnError)
	addFleetSourceFlags(shared)

	seen := map[string]bool{}
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			want := shared.Lookup(f.Name)
			if want == nil || f.Value.Type() == want.Value.Type() {
				return
			}
			key := cmd.CommandPath() + " --" + f.Name
			seen[key] = true
			if divergentFleetFlagTypes[key] != f.Value.Type() {
				t.Errorf("%s is declared %s where the shared fleet flag is %s; fleetOptions reads the zero value for it",
					key, f.Value.Type(), want.Value.Type())
			}
		})
		for _, c := range cmd.Commands() {
			walk(c)
		}
	}
	walk(NewRootCommand(newTestService(t), VersionInfo{Version: "test"}))

	// A stale exception is as misleading as a missing one: it documents a
	// divergence that no longer exists and would silently bless the next.
	for key := range divergentFleetFlagTypes {
		if !seen[key] {
			t.Errorf("divergentFleetFlagTypes lists %q, which no longer diverges", key)
		}
	}
}

// TestMiraSourceFlagReachesFleetOptions pins --service-map-source on every surface that
// shares the fleet source flags: fleet, mcp and impact declare it, and
// fleetOptions hands each value to the Mira source.
func TestMiraSourceFlagReachesFleetOptions(t *testing.T) {
	root := NewRootCommand(newTestService(t), VersionInfo{Version: "test"})
	for _, path := range [][]string{{"fleet", "search"}, {"mcp"}, {"impact"}} {
		cmd, _, err := root.Find(path)
		if err != nil {
			t.Fatalf("find %v: %v", path, err)
		}
		if cmd.Flag("service-map-source") == nil {
			t.Errorf("pacto %v does not declare --service-map-source", path)
		}
	}
	search, _, _ := root.Find([]string{"fleet", "search"})
	if err := search.ParseFlags([]string{"--service-map-source", "http://a:4318", "--service-map-source", "http://b:4318"}); err != nil {
		t.Fatal(err)
	}
	if got := fleetOptions(search).MiraURLs; !slices.Equal(got, []string{"http://a:4318", "http://b:4318"}) {
		t.Errorf("MiraURLs = %v", got)
	}
}

// TestContextFlagReachesFleetOptions pins --context on every surface that
// shares the fleet source flags, trimmed, deduplicated by name and in order.
func TestContextFlagReachesFleetOptions(t *testing.T) {
	root := NewRootCommand(newTestService(t), VersionInfo{Version: "test"})
	for _, path := range [][]string{{"fleet", "search"}, {"mcp"}, {"impact"}, {"stats"}} {
		if cmd, _, err := root.Find(path); err != nil || cmd.Flag("context") == nil {
			t.Errorf("pacto %v does not declare --context (%v)", path, err)
		}
	}
	search, _, _ := root.Find([]string{"fleet", "search"})
	if err := search.ParseFlags([]string{"--context", " us-prod ", "--context", "eu-prod", "--context", "", "--context", "us-prod"}); err != nil {
		t.Fatal(err)
	}
	if got := fleetOptions(search).K8sContexts; !slices.Equal(got, []string{"us-prod", "eu-prod"}) {
		t.Errorf("K8sContexts = %v", got)
	}
	if got := fleetSourceArgs(search); !slices.Contains(got, "--context=eu-prod") {
		t.Errorf("fleetSourceArgs = %v", got)
	}
}

// TestPrintFleetNeighborhoodTruncatedEdges: the edge budget cutting the answer
// is said in text, since the services it shows may all be there.
func TestPrintFleetNeighborhoodTruncatedEdges(t *testing.T) {
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := printFleetNeighborhood(cmd, &fleet.Neighborhood{TruncatedEdges: true}, "text"); err != nil ||
		!strings.Contains(out.String(), "truncated: some edges are not shown; raise --max-edges to see more\n") {
		t.Fatalf("text = %v:\n%s", err, out.String())
	}
}

func TestFleetFlagNamesIncludeExternalCatalog(t *testing.T) {
	if !slices.Contains(fleetFlagNames(), "external-catalog") {
		t.Fatal("fleetFlagNames lacks external-catalog")
	}
	cmd := &cobra.Command{Use: "x"}
	addFleetSourceFlags(cmd.Flags())
	ref := "oci://r.example/c@sha256:" + strings.Repeat("a", 64)
	if err := cmd.Flags().Parse([]string{"--external-catalog=" + ref}); err != nil {
		t.Fatal(err)
	}
	if got := fleetOptions(cmd).ExternalCatalogRef; got != ref {
		t.Fatalf("ExternalCatalogRef = %q", got)
	}
}

// TestDetectedFlagShared: --detected is one of the shared fleet source flags
// and reaches app.FleetOptions.
func TestDetectedFlagShared(t *testing.T) {
	cmd := &cobra.Command{Use: "bare"}
	addFleetSourceFlags(cmd.Flags())
	if err := cmd.Flags().Set("detected", "k8s:pacto-system/pacto-operator-detected"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(fleetFlagNames(), "detected") || fleetOptions(cmd).Detected != "k8s:pacto-system/pacto-operator-detected" {
		t.Error("--detected is not a shared fleet flag read into FleetOptions")
	}
}

// TestCheckBudgetFlagShared: --check-budget is a shared fleet source flag
// and bounds the provenance checker's refresh.
func TestCheckBudgetFlagShared(t *testing.T) {
	cmd := &cobra.Command{Use: "bare"}
	addFleetSourceFlags(cmd.Flags())
	if err := cmd.Flags().Set("check-budget", "2m"); err != nil {
		t.Fatal(err)
	}
	if got := fleetOptions(cmd).Provenance.Budget; !slices.Contains(fleetFlagNames(), "check-budget") || got != 2*time.Minute {
		t.Errorf("--check-budget read as %s", got)
	}
}

// TestAdapterSilenceFlagShared: --adapter-silence is a shared fleet source
// flag, defaults to fleet.DefaultAdapterSilence, reaches the snapshot build
// and refuses a duration that is not positive.
func TestAdapterSilenceFlagShared(t *testing.T) {
	cmd := &cobra.Command{Use: "bare"}
	addFleetSourceFlags(cmd.Flags())
	if got := fleetOptions(cmd).AdapterSilence; !slices.Contains(fleetFlagNames(), "adapter-silence") || got != fleet.DefaultAdapterSilence {
		t.Errorf("--adapter-silence defaults to %s", got)
	}
	if err := cmd.Flags().Set("adapter-silence", "6h"); err != nil {
		t.Fatal(err)
	}
	if got := fleetOptions(cmd).AdapterSilence; got != 6*time.Hour {
		t.Errorf("--adapter-silence read as %s", got)
	}
	if err := cmd.Flags().Set("adapter-silence", "0s"); err == nil || !strings.Contains(err.Error(), "must be positive") {
		t.Errorf("--adapter-silence 0s: %v", err)
	}
}

// TestFingerprintsFlagShared: --fingerprints is a shared fleet source flag
// and reaches app.FleetOptions, as the dashboard's own --fingerprints does.
func TestFingerprintsFlagShared(t *testing.T) {
	cmd := &cobra.Command{Use: "bare"}
	addFleetSourceFlags(cmd.Flags())
	if err := cmd.Flags().Set("fingerprints", "/etc/pacto/fingerprints.yaml"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(fleetFlagNames(), "fingerprints") || fleetOptions(cmd).Fingerprints != "/etc/pacto/fingerprints.yaml" {
		t.Error("--fingerprints is not a shared fleet flag read into FleetOptions")
	}
	if got := dashboardFleetOptions("", nil, nil, nil, dashboardSources{fingerprints: "f.yaml"}).Fingerprints; got != "f.yaml" {
		t.Errorf("dashboard Fingerprints = %q", got)
	}
}

// TestEntryPointCommandOnlyForListViews: only the attention and sources entry
// points name a CLI command; a services entry point names none.
func TestEntryPointCommandOnlyForListViews(t *testing.T) {
	if got := entryPointCommand(fleet.EntryPoint{View: fleet.EntryPointServices}); got != "" {
		t.Fatalf("services entry point: %q", got)
	}
}

// TestFleetOptionsReadIndex: --index names the repository every fleet reader
// reads every listed service from; none and unset read none, and Index
// keeps the value impact reads.
func TestFleetOptionsReadIndex(t *testing.T) {
	const repo = "oci://r.example/acme/pacto-index"
	commands := map[string]func() *cobra.Command{
		"fleet": func() *cobra.Command { return newFleetCommand(newTestService(t), viper.New(), deps{}, &runRecorder{}) },
		"mcp":   func() *cobra.Command { return newMCPCommand(newTestService(t), "v", defaultDeps()) },
	}
	for name, newCmd := range commands {
		for value, want := range map[string]string{"": "", "none": "", repo: repo} {
			cmd := newCmd()
			var args []string
			if value != "" {
				args = []string{"--index", value}
			}
			if err := cmd.ParseFlags(args); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if o := fleetOptions(cmd); o.ReadIndex != want || o.Index != value {
				t.Errorf("%s --index %q: ReadIndex %q, Index %q", name, value, o.ReadIndex, o.Index)
			}
		}
	}
}

// TestFleetRegistryReadsItsIndex (cold test r15 M20): pacto fleet
// --registry reads <registry>/pacto-index, as pacto mcp --registry does,
// unless --index names another; pacto ci's own --registry means something
// else and reads no index from it.
func TestFleetRegistryReadsItsIndex(t *testing.T) {
	for args, want := range map[string]string{"--registry r.example/acme": "r.example/acme/pacto-index",
		"--registry r.example/acme --index r.example/other/pacto-index": "r.example/other/pacto-index", "": ""} {
		cmd := newFleetCommand(newTestService(t), viper.New(), deps{}, &runRecorder{})
		if err := cmd.ParseFlags(strings.Fields(args)); err != nil {
			t.Fatal(err)
		}
		if o := fleetOptions(cmd); o.Index != want {
			t.Errorf("%q: Index %q, want %q", args, o.Index, want)
		}
	}
	ci, _, _ := NewRootCommand(newTestService(t), VersionInfo{Version: "test"}).Find([]string{"ci"})
	if err := ci.ParseFlags([]string{"--registry", "r.example/acme"}); err != nil {
		t.Fatal(err)
	}
	if o := fleetOptions(ci); o.Index != "" {
		t.Errorf("pacto ci --registry read an index: %q", o.Index)
	}
}

// TestDiscoverFlagReachesFleetOptions pins --discover on every surface that
// shares the fleet source flags, and fleetOptions hands each value to
// Discover; pacto impact and pacto ci declare it and say they ignore it.
func TestDiscoverFlagReachesFleetOptions(t *testing.T) {
	root := NewRootCommand(newTestService(t), VersionInfo{Version: "test"})
	for _, path := range [][]string{{"fleet", "entities"}, {"mcp"}, {"stats"}, {"export", "backstage"}, {"impact"}, {"ci"}} {
		cmd, _, err := root.Find(path)
		if err != nil || cmd.Flag("discover") == nil {
			t.Errorf("pacto %v does not declare --discover (%v)", path, err)
			continue
		}
		if !strings.Contains(cmd.Flag("discover").Usage, "pacto impact and pacto ci ignore it") {
			t.Errorf("pacto %v --discover help = %q", path, cmd.Flag("discover").Usage)
		}
	}
	search, _, _ := root.Find([]string{"fleet", "search"})
	if err := search.ParseFlags([]string{"--discover", "ghcr.io/acme", "--discover", "oci://r.example"}); err != nil {
		t.Fatal(err)
	}
	if got := fleetOptions(search).Discover; !slices.Equal(got, []string{"ghcr.io/acme", "oci://r.example"}) {
		t.Errorf("Discover = %v", got)
	}
	stats, _, _ := root.Find([]string{"stats"})
	if u := stats.Flag("registry").Usage; !strings.Contains(u, "stats repository") {
		t.Errorf("pacto stats --registry = %q, want the stats repository", u)
	}
}

// TestFleetSourceArgsRoundTripsDiscover: two --discover values come back as
// two --discover= arguments.
func TestFleetSourceArgsRoundTripsDiscover(t *testing.T) {
	cmd := &cobra.Command{Use: "x"}
	addFleetSourceFlags(cmd.Flags())
	if err := cmd.ParseFlags([]string{"--discover", "ghcr.io/acme", "--discover", "r.example/p"}); err != nil {
		t.Fatal(err)
	}
	if got := fleetSourceArgs(cmd); !slices.Equal(got, []string{"--discover=ghcr.io/acme", "--discover=r.example/p"}) {
		t.Errorf("fleetSourceArgs = %v", got)
	}
}

// TestOfferingFromIsReadable (cold test r14 M25): the FROM column prints a
// registry domain's "/" as it is, never the key's %2F.
func TestOfferingFromIsReadable(t *testing.T) {
	if got, _ := newestVersion(&fleet.FleetSnapshot{}, &fleet.ServiceRecord{Key: "reg.io%2Facme/pay"}); got != "reg.io/acme/pay" {
		t.Fatal(got)
	}
}
