package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

const repoTestSigner = "https://github.com/" + fleet.PactoActionsWorkflow + "@0123abcd"

// repoTestFleet is a fleet of three services: invoices (team billing,
// namespace shop), unsigned, whose pacto.inferred.yaml names
// github.com/acme/invoices (a gap); payments (team pay, namespace pay),
// published from github.com/acme/payments by the pacto-actions workflow;
// and orders (team billing, namespace shop), unsigned, named by no
// repository.
func repoTestFleet(t *testing.T) *fleet.Query {
	t.Helper()
	unsigned := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned}}
	signed := &fleet.BundleProvenance{
		Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: repoTestSigner,
			Issuer: "https://token.actions.githubusercontent.com", SignerRepository: "https://github.com/acme/payments", SignerWorkflow: "https://github.com/acme/payments/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "3742112711", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"},
		Signers: []fleet.VerifiedSigner{{Subject: repoTestSigner, Issuer: "https://token.actions.githubusercontent.com", Class: "ci"}},
	}
	col := &fleet.Collection{}
	for _, s := range []struct {
		name, team, ns string
		prov           *fleet.BundleProvenance
	}{{"invoices", "billing", "shop", unsigned}, {"payments", "pay", "pay", signed}, {"orders", "billing", "shop", unsigned}} {
		c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: s.name, Version: "1.0.0", Owner: contract.Owner{Team: s.team}}}
		digest := "sha256:" + s.name
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c}, Digest: digest, Provenance: s.prov})
		col.Targets = append(col.Targets, fleet.RawTarget{Scope: s.ns, Kind: fleet.SourceKindKubernetes, Name: s.name, Service: s.name, Digest: digest, Compliance: fleet.StatusCompliant})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return statsTestClock }}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	for _, rev := range snap.Revisions {
		if rev.ServiceKey == fleet.NewServiceKey("invoices") {
			rev.Record = &contract.InferredRecord{Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Repository: &contract.InferredSourceRepository{
				URL: "https://github.com/acme/invoices", Rung: contract.RepositoryRungImageLabel, Folder: ".", FolderRung: contract.FolderRungDefault}}}
		}
	}
	return fleet.NewQuery(snap)
}

// withRepoTestFleet makes every fleet command answer from q.
func withRepoTestFleet(t *testing.T, q *fleet.Query) {
	t.Helper()
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) { return q, nil }
}

// paymentsRun is a clear impact run of payments on main from acme/payments.
func paymentsRun() runrecord.Record {
	return runrecord.Record{
		Version: runrecord.Version, ID: runrecord.ID(runrecord.KindImpact, "payments", "a", "b"),
		Kind: runrecord.KindImpact, Service: "payments", OldRevision: "a", NewRevision: "b",
		Gate: &runrecord.Gate{Verdict: runrecord.VerdictClear}, Outcome: runrecord.OutcomePassed, PactoVersion: "dev",
		RecordedAt: statsTestClock.Add(-time.Hour), Repository: "acme/payments", Ref: "refs/heads/main", CIRunURL: "https://ci/1",
	}
}

func decodeEntityList(t *testing.T, out string) fleet.EntityList {
	t.Helper()
	var l fleet.EntityList
	if err := json.Unmarshal([]byte(out), &l); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return l
}

func TestFleetRepositoriesText(t *testing.T) {
	at := time.Date(2026, 11, 23, 9, 12, 0, 0, time.UTC)
	res := &fleet.EntityList{
		Meta: fleet.ProductMeta{AsOf: time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC), Completeness: fleet.CompletenessPartial},
		Entities: []fleet.EntityRef{
			{Kind: fleet.KindRepository, Key: "github.com/acme/invoices", RepositoryFacts: &fleet.RepositoryFacts{Caller: fleet.CallerOld,
				Plan: fleet.CIPlan{State: fleet.PlanClear, Ref: "refs/heads/main", At: &at}, Services: []fleet.ServiceKey{"invoices"}, ServicesTotal: 1}},
			{Kind: fleet.KindRepository, Key: "github.com/acme/payments", RepositoryFacts: &fleet.RepositoryFacts{Caller: fleet.CallerWorkflow,
				Plan: fleet.CIPlan{State: fleet.PlanNone}, Services: []fleet.ServiceKey{"payments", "refunds"}, ServicesTotal: 7}},
			{Kind: fleet.KindRepository, Key: "github.com/acme/reports", RepositoryFacts: &fleet.RepositoryFacts{Caller: fleet.CallerNone,
				Plan: fleet.CIPlan{State: fleet.PlanUnknown}, Gap: true}},
			{Kind: fleet.KindService, Key: "not-a-repository"},
		},
	}
	var b bytes.Buffer
	printRepositories(&b, res, map[string]string{"github.com/acme/reports": "github.com/acme/reports is named as the source of reports (from image-label) and no CI publish from it was verified"}, 2)
	want := `repository                caller    last plan  ref              when              services
github.com/acme/invoices  old       clear      refs/heads/main  2026-11-23 09:12  invoices
github.com/acme/payments  workflow  none       -                -                 payments, refunds, +5
github.com/acme/reports   none      -          -                -                 -
asOf 2026-11-23T10:00Z  completeness partial  (2 services with no known repository)
attention  1: github.com/acme/reports is named as the source of reports (from image-label) and no CI publish from it was verified (next: pacto ci init)
`
	if b.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", b.String(), want)
	}
}

func TestFleetRepositoriesJSONIsEntityList(t *testing.T) {
	statsOff(t)
	withRepoTestFleet(t, repoTestFleet(t))
	out, _, err := runRoot(t, defaultDeps(), nil, "fleet", "repositories", "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	l := decodeEntityList(t, out)
	var keys []string
	for _, e := range l.Entities {
		if e.Kind != fleet.KindRepository || e.RepositoryFacts == nil {
			t.Errorf("row %+v", e)
		}
		keys = append(keys, e.Key)
	}
	if !slices.Equal(keys, []string{"github.com/acme/invoices", "github.com/acme/payments"}) || l.Total != 2 || l.Aggregate.Repositories == nil {
		t.Fatalf("list %+v", l)
	}
	out, _, err = runRoot(t, defaultDeps(), nil, "fleet", "repositories", "--no-ci", "--owner-key", "team:billing", "--output-format", "json")
	if l = decodeEntityList(t, out); err != nil || len(l.Entities) != 1 || l.Entities[0].Key != "github.com/acme/invoices" {
		t.Fatalf("no-ci: %v %+v", err, l)
	}
}

func TestFleetRepositoriesWithoutStatsSaysUnknown(t *testing.T) {
	statsOff(t)
	withRepoTestFleet(t, repoTestFleet(t))
	out, stderr, err := runRoot(t, defaultDeps(), nil, "fleet", "repositories")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"github.com/acme/payments  old     -          -    -     payments",
		"completeness partial  (1 service with no known repository)",
		"attention  1: github.com/acme/invoices is named as the source of invoices (from image-label) and no CI publish from it was verified (next: pacto ci init)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(stderr, fleet.LimitationRunRecordsNotConfigured) {
		t.Errorf("stderr does not say why plans are unknown:\n%s", stderr)
	}
	out, _, _ = runRoot(t, defaultDeps(), nil, "fleet", "repositories", "--output-format", "json")
	for _, e := range decodeEntityList(t, out).Entities {
		if e.RepositoryFacts.Plan.State != fleet.PlanUnknown {
			t.Errorf("%s plan %s without run records", e.Key, e.RepositoryFacts.Plan.State)
		}
	}
}

func TestFleetRepositoriesReadFlagName(t *testing.T) {
	withRepoTestFleet(t, repoTestFleet(t))
	path := statsRegistryOf(t, true, paymentsRun())
	if _, _, err := runRoot(t, defaultDeps(), nil, "fleet", "repositories", "--stats-registry", path); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("--stats-registry: %v", err)
	}
	out, _, err := runRoot(t, defaultDeps(), nil, "fleet", "repositories", "--stats-read-registry", path)
	if err != nil || !strings.Contains(out, "github.com/acme/payments  old     clear      refs/heads/main  2026-11-13 23:00  payments") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// One question, two surfaces: which repositories of team billing have no
// CI connected, over one fixture and one set of run records.
func TestRepositoriesCLIAndMCPSameAnswer(t *testing.T) {
	q := repoTestFleet(t)
	withRepoTestFleet(t, q)
	path := statsRegistryOf(t, true, paymentsRun())
	svc := app.NewService(nil, nil)
	for _, c := range []struct {
		cli []string
		mcp map[string]any
	}{
		{[]string{"--owner-key", "team:billing", "--caller", "none"}, map[string]any{"kind": "repository", "owner_key": "team:billing", "caller": "none"}},
		{[]string{"--plan", "clear"}, map[string]any{"plan": "clear"}},
		{[]string{"--text", "payments"}, map[string]any{"kind": "repository", "text": "payments"}},
	} {
		out, _, err := runRoot(t, defaultDeps(), nil, append([]string{"fleet", "repositories", "--stats-read-registry", path, "--output-format", "json"}, c.cli...)...)
		if err != nil {
			t.Fatal(err)
		}
		cmd := newMCPCommand(svc, "v", defaultDeps())
		if err := cmd.Flags().Set("stats-read-registry", path); err != nil {
			t.Fatal(err)
		}
		server, err := pactomcp.New("v", pactomcp.Authoring{Remote: true}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{
			Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: pactomcp.FleetOptions{Runs: mcpRepositoryRuns(cmd, svc, true)}}})
		if err != nil {
			t.Fatal(err)
		}
		text, _ := callText(t, sessionOn(t, server), "pacto_fleet_entities", c.mcp)
		cliList, mcpList := decodeEntityList(t, out), decodeEntityList(t, text)
		if len(cliList.Entities) == 0 || !reflect.DeepEqual(cliList, mcpList) {
			t.Errorf("%v: CLI and MCP differ:\n%+v\n%+v", c.cli, cliList, mcpList)
		}
	}
}

// The MCP stats repository: --stats-read-registry, else over stdio only
// $PACTO_STATS_REGISTRY; none reads nothing.
func TestMCPRepositoryRunsRegistry(t *testing.T) {
	svc := app.NewService(nil, nil)
	t.Setenv("PACTO_STATS_REGISTRY", "")
	if mcpRepositoryRuns(newMCPCommand(svc, "v", defaultDeps()), svc, true) != nil {
		t.Error("no registry reads runs")
	}
	t.Setenv("PACTO_STATS_REGISTRY", "example.com/stats")
	if mcpRepositoryRuns(newMCPCommand(svc, "v", defaultDeps()), svc, false) != nil {
		t.Error("an HTTP server read the environment")
	}
	if mcpRepositoryRuns(newMCPCommand(svc, "v", defaultDeps()), svc, true) == nil {
		t.Error("a stdio server ignored the environment")
	}
}

// The dashboard's /mcp reads, through the dashboard's own reader, only the
// records of the services the caller's view places, and nothing when it
// places none; a read error names no registry.
func TestCIRunsReadOnlyVisibleNames(t *testing.T) {
	full := repoTestFleet(t)
	var reads [][]string
	read := func(_ context.Context, names []string) (stats.RecordSet, error) {
		reads = append(reads, names)
		return stats.RecordSet{}, nil
	}
	runs := dashboardRuns(read)
	shop := full.Restrict(func(_, ns string) bool { return ns == "shop" }, nil)
	if _, err := runs(t.Context(), full, shop); err != nil {
		t.Fatal(err)
	}
	if _, err := runs(t.Context(), full, full.Restrict(func(string, string) bool { return false }, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := runs(t.Context(), full, nil); err != nil {
		t.Fatal(err)
	}
	if len(reads) != 2 || !slices.Equal(reads[0], []string{"invoices", "orders"}) || reads[1] != nil {
		t.Fatalf("reads = %q", reads)
	}
	if dashboardRuns(nil) != nil {
		t.Error("no reader reads runs")
	}
	failing := dashboardRuns(func(context.Context, []string) (stats.RecordSet, error) {
		return stats.RecordSet{}, errors.New("dial tcp registry.internal: refused")
	})
	if _, err := failing(t.Context(), full, nil); !errors.Is(err, errRunRecordsRead) {
		t.Errorf("err = %v", err)
	}
}

// Every failure is the command's error, never a smaller list.
func TestFleetRepositoriesErrors(t *testing.T) {
	statsOff(t)
	withRepoTestFleet(t, repoTestFleet(t))
	for _, args := range [][]string{
		{"--plan", "green"},
		{"--cursor", "x", "--offset", "1"},
		{"--stats-read-registry", "127.0.0.1:1/nowhere"},
	} {
		if _, _, err := runRoot(t, defaultDeps(), nil, append([]string{"fleet", "repositories"}, args...)...); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) { return nil, errors.New("no fleet") }
	if _, _, err := runRoot(t, defaultDeps(), nil, "fleet", "repositories"); err == nil || err.Error() != "no fleet" {
		t.Errorf("err = %v", err)
	}
}
