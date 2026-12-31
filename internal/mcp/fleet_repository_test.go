package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// repoFleet: pay (namespace pay) is published from github.com/acme/pay by
// the pacto-actions workflow; shop (namespace shop) is unsigned and its
// pacto.inferred.yaml names github.com/acme/shop, an adoption gap.
func repoFleet(t *testing.T) *fleet.Query {
	t.Helper()
	return repoFleetWith(t)
}

// repoFleetWith is repoFleet plus bare services no repository names.
func repoFleetWith(t *testing.T, bare ...string) *fleet.Query {
	t.Helper()
	signer := "https://github.com/" + fleet.PactoActionsWorkflow + "@v2"
	signed := &fleet.BundleProvenance{
		Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Signer: signer, Issuer: "https://token.actions.githubusercontent.com", SignerRepository: "https://github.com/acme/pay", SignerWorkflow: "https://github.com/acme/pay/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "2825190958", SignerRepositoryOwnerID: "1001"},
		Signers:   []fleet.VerifiedSigner{{Subject: signer, Issuer: "https://token.actions.githubusercontent.com", Class: "ci"}},
	}
	unsigned := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned}}
	col := &fleet.Collection{}
	type svc struct {
		name string
		prov *fleet.BundleProvenance
	}
	all := []svc{{"pay", signed}, {"shop", unsigned}}
	for _, b := range bare {
		all = append(all, svc{b, nil})
	}
	for _, s := range all {
		c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: s.name, Version: "1.0.0", Owner: contract.Owner{Team: "team-" + s.name}}}
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c}, Digest: "sha256:" + s.name, Provenance: s.prov})
		col.Targets = append(col.Targets, fleet.RawTarget{Scope: s.name, Kind: fleet.SourceKindKubernetes, Name: s.name, Service: s.name, Digest: "sha256:" + s.name, Compliance: fleet.StatusCompliant})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	for _, rev := range snap.Revisions {
		if rev.ServiceKey == fleet.NewServiceKey("shop") {
			rev.Record = &contract.InferredRecord{Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Repository: &contract.InferredSourceRepository{
				URL: "https://github.com/acme/shop", Rung: contract.RepositoryRungGiven, Folder: ".", FolderRung: contract.FolderRungDefault}}}
		}
	}
	return fleet.NewQuery(snap)
}

// repoSession is a fleet server over q with opts.
func repoSession(t *testing.T, q *fleet.Query, opts FleetOptions) *mcpsdk.ClientSession {
	t.Helper()
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(q), Opts: opts}})
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// entitiesCall calls pacto_fleet_entities with args and returns its answer,
// or the error text.
func entitiesCall(t *testing.T, s *mcpsdk.ClientSession, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_entities", Arguments: args})
	if err != nil {
		return nil, err.Error()
	}
	if res.IsError {
		return nil, contentText(res)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(contentText(res)), &m); err != nil {
		t.Fatal(err)
	}
	return m, ""
}

// repoKeys are the keys of an entities answer.
func repoKeys(m map[string]any) []string {
	var out []string
	for _, e := range m["entities"].([]any) {
		out = append(out, e.(map[string]any)["key"].(string))
	}
	return out
}

func TestMCPEntitiesRepositoryArgs(t *testing.T) {
	s := repoSession(t, repoFleet(t), FleetOptions{})
	m, errText := entitiesCall(t, s, map[string]any{"caller": "old"})
	if errText != "" || !slices.Equal(repoKeys(m), []string{"github.com/acme/pay"}) {
		t.Fatalf("caller old: %s %v", errText, m)
	}
	if sum, _ := m["summary"].(string); sum != "no CI connected: 1 of the repositories in view (fact todo.repositories), each named by a declared service as its source with no verified CI publish; this list matched 1" {
		t.Errorf("summary = %q", sum)
	}
	m, _ = entitiesCall(t, s, map[string]any{"no_ci": true})
	if !slices.Equal(repoKeys(m), []string{"github.com/acme/shop"}) || !strings.HasPrefix(m["summary"].(string), "no CI connected: 1 of") {
		t.Errorf("no_ci: %v", m)
	}
	m, _ = entitiesCall(t, s, map[string]any{"kind": "service", "repository": "github.com/acme/pay"})
	if !slices.Equal(repoKeys(m), []string{"pay"}) || m["summary"] != nil {
		t.Errorf("repository: %v", m)
	}
	m, _ = entitiesCall(t, s, map[string]any{"kind": "repository", "plan": "unknown"})
	if len(repoKeys(m)) != 2 {
		t.Errorf("plan unknown without run records: %v", m)
	}
	if _, errText = entitiesCall(t, s, map[string]any{"plan": "green"}); errText == "" {
		t.Error("a bad plan was accepted")
	}
}

func TestMCPRunsHookScopedPerCaller(t *testing.T) {
	q := repoFleet(t)
	at := fixedNow.Add(-time.Hour)
	type call struct{ full, view *fleet.Query }
	var calls []call
	runs := func(_ context.Context, full, view *fleet.Query) (*fleet.CIRuns, error) {
		calls = append(calls, call{full, view})
		return &fleet.CIRuns{Completeness: fleet.CompletenessComplete, Runs: map[string][]fleet.CIRun{
			"pay": {{Kind: "impact", Service: "pay", Repository: "acme/pay", Ref: "refs/heads/main", State: fleet.PlanClear, At: at}}}}, nil
	}
	var shop *fleet.Query
	view := func(_ context.Context, _ *auth.TokenInfo, full *fleet.Query) (*fleet.Query, error) {
		shop = full.Restrict(func(_, ns string) bool { return ns == "shop" }, nil)
		return shop, nil
	}
	open := repoSession(t, q, FleetOptions{Runs: runs})
	m, _ := entitiesCall(t, open, map[string]any{"kind": "repository", "plan": "clear"})
	if !slices.Equal(repoKeys(m), []string{"github.com/acme/pay"}) || len(calls) != 1 || calls[0].full != q || calls[0].view != nil {
		t.Fatalf("unrestricted: %v %+v", m, calls)
	}
	entitiesCall(t, open, map[string]any{"kind": "service"})
	if len(calls) != 1 {
		t.Errorf("a service listing read run records")
	}
	restricted := repoSession(t, q, FleetOptions{Runs: runs, View: view})
	m, _ = entitiesCall(t, restricted, map[string]any{"kind": "repository"})
	if !slices.Equal(repoKeys(m), []string{"github.com/acme/shop"}) || len(calls) != 2 || calls[1].full != q || calls[1].view != shop {
		t.Fatalf("restricted: %v %+v", m, calls)
	}
	failing := repoSession(t, q, FleetOptions{Runs: func(context.Context, *fleet.Query, *fleet.Query) (*fleet.CIRuns, error) {
		return nil, errors.New("reading run records failed")
	}})
	if _, errText := entitiesCall(t, failing, map[string]any{"kind": "repository"}); !strings.Contains(errText, "reading run records failed") {
		t.Errorf("error = %q", errText)
	}
}

func TestExplainRepository(t *testing.T) {
	m := explainCall(t, repoSession(t, repoFleet(t), FleetOptions{}), map[string]any{"subject": "github.com/acme/shop", "kind": "repository"})
	if m["kind"] != "repository" || m["status"] != fleet.PlanUnknown {
		t.Fatalf("explain = %v", m)
	}
	for _, name := range fleet.RelatedLists(fleet.KindRepository) {
		relatedList(t, m, name)
	}
	gaps := listItems(relatedList(t, m, fleet.RelatedAttention))
	if len(gaps) != 1 || gaps[0]["code"] != fleet.CodeRepositoryNoCI || gaps[0]["drill"] == nil {
		t.Errorf("attention = %v", gaps)
	}
	if !slices.Contains(explainKinds(), "repository") || !slices.Contains(relatedListNames(), fleet.RelatedOwners) {
		t.Error("the explain schema does not name the repository kind and its lists")
	}
}

func TestRepositorySummaryNamesServicesWithoutRepository(t *testing.T) {
	res := &fleet.EntityList{Total: 3}
	got := repositorySummary(repoFleetWith(t, "ledger", "reports"), res)
	if !strings.HasPrefix(got, "no CI connected: 1 of the repositories in view (fact todo.repositories)") || !strings.Contains(got, "this list matched 3") || !strings.HasSuffix(got, "; 2 declared services have no known repository (fact services.noRepository), so whether they have CI is unknown") {
		t.Errorf("summary = %q", got)
	}
	if got := repositorySummary(repoFleet(t), res); strings.Contains(got, "no known repository") {
		t.Errorf("every service has a repository, yet the summary says %q", got)
	}
}
