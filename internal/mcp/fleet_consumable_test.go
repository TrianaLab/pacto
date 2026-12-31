package mcp

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// consumableFleet is postgresql, a provider accepted under a publisher rule
// with a closed schema that runs in namespace secret, and redis, a provider
// no source checked.
func consumableFleet(t *testing.T) *fleet.Query {
	t.Helper()
	digest := "sha256:" + strings.Repeat("4c", 32)
	rev := func(name, offering string, prov *fleet.BundleProvenance) fleet.RawRevision {
		c := &contract.Contract{PactoVersion: "2.4", Workload: contract.WorkloadService, Service: contract.Service{Name: name, Version: "1.0.0", Offering: offering}}
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: "ghcr.io/acme",
			RequestedRef: "oci://ghcr.io/acme/" + name + ":1.0.0", ResolvedRef: "oci://ghcr.io/acme/" + name + "@" + digest, Digest: digest, Provenance: prov}
	}
	pg := rev("pg", "postgresql", &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: "https://github.com/acme/pg", SignerWorkflow: "https://github.com/acme/pg/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "951199509", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}})
	pg.Bundle.Contract.Configurations = []contract.Configuration{{Name: "db", Schema: "s.json", Required: true}}
	pg.Bundle.FS = fstest.MapFS{"s.json": {Data: []byte(`{"type":"object","additionalProperties":false,"properties":{"size":{"type":"integer"}}}`)}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{DeclarationSigners: ciScope()},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{pg, rev("redis", "redis", nil)}}),
		fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, &fleet.Collection{Targets: []fleet.RawTarget{
			{Scope: "secret", Kind: fleet.SourceKindKubernetes, Name: "pg-0", Service: "pg", Domain: "ghcr.io/acme", Digest: digest, Compliance: fleet.StatusCompliant}}}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestMCPFleetEntitiesConsumable(t *testing.T) {
	q := consumableFleet(t)
	var out fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"consumable": true}), &out)
	want, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Entities) != 1 || out.Entities[0].Consumable == nil || !reflect.DeepEqual(out.Entities[0].Consumable.Providers[0].Digest, want.Entities[0].Consumable.Providers[0].Digest) {
		t.Fatalf("consumable = %+v, want %+v", out.Entities, want.Entities)
	}
	if out.Meta.Completeness != fleet.CompletenessPartial {
		t.Errorf("completeness = %s, want partial: redis was not checked", out.Meta.Completeness)
	}
}

func TestMCPFleetEntitiesConsumableRefusesOtherKind(t *testing.T) {
	q := consumableFleet(t)
	for _, c := range []struct {
		args   map[string]any
		reason string
	}{
		{map[string]any{"consumable": true, "kind": "service"}, "consumable keeps offerings; ask kind offering"},
		{map[string]any{"consumable": true, "kind": "offering", "declaration": "inferred"},
			"consumable lists accepted offerings and declaration inferred lists inferred ones; ask for one"},
	} {
		// The reason names the MCP arguments, never a CLI flag.
		if res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), c.args); !res.IsError || !strings.Contains(resultText(t, res), c.reason) {
			t.Errorf("%v = %s, want %q", c.args, resultText(t, res), c.reason)
		}
	}
}

// TestMCPFleetEntitiesConsumableSignedInRestricted: a signed-in caller's
// answer comes from its view, so a provider it cannot see is never named.
func TestMCPFleetEntitiesConsumableSignedInRestricted(t *testing.T) {
	view := func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, ns string) bool { return ns != "secret" }, nil), nil
	}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(consumableFleet(t)), Opts: FleetOptions{View: view}}})
	text := resultText(t, callToolOn(t, server, "pacto_fleet_entities", map[string]any{"consumable": true}))
	if strings.Contains(text, `"pg`) || strings.Contains(text, "postgresql") || !strings.Contains(text, `"completeness"`) {
		t.Errorf("a hidden provider is named:\n%s", text)
	}
}

// TestFleetEntitiesConsumableCarriesAllowed: a consumable list reads the
// allowed values of the installation the server reads, so an agent picks a
// host the installation allows; without one the list reads unknown.
func TestFleetEntitiesConsumableCarriesAllowed(t *testing.T) {
	pg := fleet.RawRevision{Domain: "ghcr.io/acme", RequestedRef: "oci://ghcr.io/acme/route:1.0.0", ResolvedRef: "oci://ghcr.io/acme/route@sha256:" + strings.Repeat("4c", 32), Digest: "sha256:" + strings.Repeat("4c", 32),
		Provenance: &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: "https://github.com/acme/pg", SignerWorkflow: "https://github.com/acme/pg/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "951199509", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}},
		Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.4", Workload: contract.WorkloadService,
			Service:        contract.Service{Name: "route", Version: "1.0.0", Offering: "http-route"},
			Configurations: []contract.Configuration{{Name: "route", Schema: "s.json", Required: true}}},
			FS: fstest.MapFS{"s.json": {Data: []byte(`{"type":"object","additionalProperties":false,"properties":{"host":{"type":"string","x-pacto-allowed":"domains"}}}`)}}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{DeclarationSigners: ciScope()},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{pg}}),
		fleet.NewMemorySource("detection", fleet.SourceKindDetection, &fleet.Collection{Advisory: true, State: &fleet.SourceState{Status: fleet.SourceAvailable},
			Providers: []fleet.Provider{{ID: "installation", Name: "Installation", Status: fleet.SourceAvailable, Provenance: fleet.ProvenanceDeclared, ClusterID: "uid-1"}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	cfg := func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		return &fleet.InstallationDeclared{ClusterID: "uid-1", Allowed: &validation.AllowedLists{Domains: []string{"apps.acme.io"}}}, fleet.SourceState{Status: fleet.SourceAvailable}
	}
	host := func(cfg func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState)) fleet.OfferingParameter {
		var out fleet.EntityList
		decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, cfg, nil), map[string]any{"consumable": true}), &out)
		if len(out.Entities) != 1 {
			t.Fatalf("entities = %+v", out.Entities)
		}
		return out.Entities[0].Consumable.Providers[0].Parameters[0]
	}
	if h := host(cfg); h.AllowedList != "domains" || !reflect.DeepEqual(h.Allowed, []fleet.AllowedPerInstallation{{Installation: "uid-1", Values: []string{"apps.acme.io"}}}) || h.AllowedUnknown {
		t.Errorf("host = %+v", h)
	}
	if h := host(nil); h.Allowed != nil || !h.AllowedUnknown {
		t.Errorf("host with no installation read = %+v", h)
	}
}

// TestFleetEntitiesOfferingPublishers: an offering row tells an agent who
// signed its providers through the same fleet type the dashboard reads.
func TestFleetEntitiesOfferingPublishers(t *testing.T) {
	var out fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(consumableFleet(t), false, nil, nil), map[string]any{"kind": "offering"}), &out)
	got := map[string][]string{}
	for _, e := range out.Entities {
		got[e.Key] = e.Publishers
	}
	if !reflect.DeepEqual(got, map[string][]string{"postgresql": {"ci"}, "redis": {"not checked"}}) {
		t.Errorf("publishers = %v", got)
	}
}

// TestMCPFleetEntitiesNoneConsumable: an empty consumable list's next is
// the listing that shows the catalog, the call pkg/fleet's NoneConsumable
// names on every surface, and both name a served tool (cold test r16 C23).
func TestMCPFleetEntitiesNoneConsumable(t *testing.T) {
	q := consumableFleet(t)
	res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"consumable": true, "text": "no-such-offering"})
	var out struct {
		fleet.EntityList
		Next string `json:"next"`
	}
	decode(t, res, &out)
	if out.Total != 0 || out.Next != fleet.NoneConsumableNextMCP {
		t.Fatalf("%+v", out)
	}
	for _, b := range checkMCPNext(toolRegistry(t), fleet.NoneConsumable+" "+out.Next) {
		t.Error(b)
	}
}

// ciScope is an installation signer policy whose owner policy gives every
// registry repository to team platform, whose CI publishes from the acme
// source repositories: a CI publish of an offering is accepted only in its
// team's repositories.
func ciScope() *fleet.DeclarationSignerPolicy {
	return &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{},
		TeamRepositories:       map[string][]string{"platform": {"*/*", "*/*/*", "*/*/*/*"}},
		TeamSourceRepositories: map[string][]fleet.SourceRepository{"platform": {{Repository: "https://github.com/acme/pg", ID: "951199509", Ref: "refs/heads/main"}, {Repository: "https://github.com/acme/platform", ID: "491435723", Ref: "refs/heads/main"}}}, SourceOwnerID: "1001"}
}
