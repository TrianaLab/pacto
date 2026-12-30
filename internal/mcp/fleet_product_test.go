package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// buildProductQuery: orders (team commerce, domain shop) depends on payments
// (team billing, domain money, offering payments-api); lonely declares no owner.
func buildProductQuery(t *testing.T) *fleet.Query {
	t.Helper()
	mk := func(name, team, domain, offering string, deps ...string) *contract.Contract {
		var d []contract.Dependency
		for _, dep := range deps {
			d = append(d, contract.Dependency{Name: dep, Ref: "oci://x/" + dep, Required: true})
		}
		return &contract.Contract{PactoVersion: "2.4", Dependencies: d, Workload: contract.WorkloadService,
			Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: team}, Domain: domain, Offering: offering}}
	}
	src := fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: mk("orders", "commerce", "shop", "", "payments")}, Digest: "sha256:o"},
		{Bundle: &contract.Bundle{Contract: mk("payments", "billing", "money", "payments-api")}, Digest: "sha256:p"},
		{Bundle: &contract.Bundle{Contract: mk("lonely", "", "shop", "")}, Digest: "sha256:l"},
	}})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func entityKeys(l fleet.EntityList) []string {
	var out []string
	for _, e := range l.Entities {
		out = append(out, string(e.Kind)+"/"+e.Key)
	}
	return out
}

func TestFleetEntitiesTool(t *testing.T) {
	q := buildProductQuery(t)
	list := func(args map[string]any) fleet.EntityList {
		var out fleet.EntityList
		decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), args), &out)
		return out
	}
	if got := entityKeys(list(map[string]any{"kind": "owner"})); !slices.Equal(got, []string{"owner/team:billing", "owner/team:commerce"}) {
		t.Errorf("kind=owner = %v", got)
	}
	if got := entityKeys(list(map[string]any{"ownership": "unowned"})); !slices.Equal(got, []string{"service/lonely"}) {
		t.Errorf("ownership=unowned = %v", got)
	}
	all := list(map[string]any{})
	for _, e := range all.Entities {
		if e.Kind != fleet.KindService && e.Kind != fleet.KindOwner && e.Kind != fleet.KindDomain && e.Kind != fleet.KindOffering {
			t.Errorf("empty kind returned %s/%s", e.Kind, e.Key)
		}
	}
	if !slices.Contains(entityKeys(all), "domain/shop") || !slices.Contains(entityKeys(all), "offering/payments-api") {
		t.Errorf("empty kind misses domains or offerings: %v", entityKeys(all))
	}
	var search fleet.SearchResult
	decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{}), &search)
	if all.Meta.SnapshotID == "" || all.Meta.SnapshotID != search.Meta.SnapshotID {
		t.Errorf("snapshotId %q, search %q", all.Meta.SnapshotID, search.Meta.SnapshotID)
	}
}

func TestFleetEntitiesToolPagingAndErrors(t *testing.T) {
	q := buildProductQuery(t)
	var page fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "service", "limit": 1, "offset": 1, "sort": "name"}), &page)
	if page.Total != 3 || !page.Truncated || entityKeys(page)[0] != "service/orders" {
		t.Errorf("paged = %+v", page)
	}
	if res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "planet"}); !res.IsError {
		t.Error("kind=planet is outside the enum")
	}
	// Every kind the dashboard lists, and a filter of one kind with no kind.
	var revs, sources fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "revision", "service": "orders"}), &revs)
	if revs.Total == 0 || slices.ContainsFunc(revs.Entities, func(e fleet.EntityRef) bool { return e.Kind != fleet.KindRevision }) {
		t.Errorf("kind=revision service=orders = %+v", revs.Entities)
	}
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"source_health": "available"}), &sources)
	if slices.ContainsFunc(sources.Entities, func(e fleet.EntityRef) bool { return e.Kind != fleet.KindSource }) {
		t.Errorf("source_health = %+v, want sources only", sources.Entities)
	}
	if res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"offset": -1}); !res.IsError {
		t.Error("a negative offset is an invalid query")
	}
	sort := fleetEntitiesTool().InputSchema.(map[string]any)["properties"].(map[string]any)["sort"].(map[string]any)
	if got := enumStrings(t, sort); !slices.Contains(got, fleet.SortFailed) || !slices.Contains(got, fleet.SortConsumers) || !slices.Contains(got, fleet.SortGaps) {
		t.Errorf("sort enum = %v", got)
	}
	for _, order := range []string{fleet.SortFailed, fleet.SortConsumers} {
		if res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "offering", "sort": order}); res.IsError {
			t.Errorf("sort=%s is refused", order)
		}
	}
}

func TestFleetEntityTool(t *testing.T) {
	q := buildProductQuery(t)
	detail := func(kind, key string) fleet.EntityDetail {
		var out fleet.EntityDetail
		decode(t, callHandler(t, fleetEntityTool(), fleetEntityHandler(q, false, nil, fleet.NoTools), map[string]any{"kind": kind, "key": key}), &out)
		return out
	}
	if d := detail("domain", "shop"); d.Domain == nil || d.Entity.Kind != fleet.KindDomain {
		t.Errorf("domain detail = %+v", d)
	}
	if d := detail("offering", "payments-api"); d.Offering == nil {
		t.Errorf("offering detail = %+v", d)
	}
	// The fixture declares pactoVersion 2.4, older than this Pacto's latest.
	var revs fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "revision", "service": "orders"}), &revs)
	if d := detail("revision", revs.Entities[0].Key); d.Revision == nil || d.Revision.PactoVersionCurrent != contract.Current() || d.Revision.PactoVersionUnknown {
		t.Errorf("revision detail does not say pactoVersion 2.4 is behind %s: %+v", contract.Current(), d.Revision)
	}
	var raw struct {
		Offering map[string]json.RawMessage `json:"offering"`
	}
	decode(t, callHandler(t, fleetEntityTool(), fleetEntityHandler(q, false, nil, fleet.NoTools), map[string]any{"kind": "offering", "key": "payments-api"}), &raw)
	if raw.Offering["adapters"] == nil || raw.Offering["unresolvedUses"] == nil || !strings.Contains(string(raw.Offering["consumers"]), `"readyUnsigned"`) {
		t.Errorf("offering answer lacks adapters, unresolvedUses or readyUnsigned: %v", raw.Offering)
	}
	for _, want := range []string{"'adapters'", "'unresolvedUses'", "'phases.readyUnsigned'", "'phaseConsumers.readyUnsigned'", "'conflicting'", "'unattributed'"} {
		if !strings.Contains(fleetEntityTool().Description, want) {
			t.Errorf("description does not name %s", want)
		}
	}
	if res := callHandler(t, fleetEntityTool(), fleetEntityHandler(q, false, nil, fleet.NoTools), map[string]any{"kind": "planet", "key": "x"}); !res.IsError {
		t.Error("an unknown kind is rejected by the schema")
	}
	if res := callHandler(t, fleetEntityTool(), fleetEntityHandler(q, false, nil, fleet.NoTools), map[string]any{"kind": "service"}); !res.IsError {
		t.Error("a missing key is an error result")
	}
	if res := callHandler(t, fleetEntityTool(), fleetEntityHandler(q, false, nil, fleet.NoTools), map[string]any{"kind": "service", "key": "ghost"}); !res.IsError {
		t.Error("an unknown key is an error result")
	}
}

func TestFleetAttentionTool(t *testing.T) {
	q := buildProductQuery(t)
	var out fleet.AttentionList
	decode(t, callHandler(t, fleetAttentionTool(), fleetAttentionHandler(q, false, fleet.NoTools, nil), map[string]any{"category": "unowned"}), &out)
	if out.Total != 1 || out.Items[0].Code != "UNOWNED_SERVICE" || out.Items[0].NextStep == "" {
		t.Errorf("category=unowned = %+v", out)
	}
	var page fleet.AttentionList
	decode(t, callHandler(t, fleetAttentionTool(), fleetAttentionHandler(q, false, fleet.NoTools, nil), map[string]any{"limit": 1}), &page)
	if page.Total < 2 || !page.Truncated || page.NextOffset == nil || *page.NextOffset != 1 || page.Count != 1 {
		t.Errorf("limit=1 = %+v", page)
	}
	var one fleet.AttentionList
	decode(t, callHandler(t, fleetAttentionTool(), fleetAttentionHandler(q, false, fleet.NoTools, nil), map[string]any{"kind": "service", "key": "lonely", "stale_only": false}), &one)
	if one.Total == 0 || slices.ContainsFunc(one.Items, func(it fleet.AttentionItem) bool { return it.Entity.Key != "lonely" }) {
		t.Errorf("kind=service key=lonely = %+v", one.Items)
	}
	decode(t, callHandler(t, fleetAttentionTool(), fleetAttentionHandler(q, false, fleet.NoTools, nil), map[string]any{"stale_only": true}), &one)
	if slices.ContainsFunc(one.Items, func(it fleet.AttentionItem) bool { return it.Code != "STALE_EVIDENCE" }) {
		t.Errorf("stale_only = %+v", one.Items)
	}
	if res := callHandler(t, fleetAttentionTool(), fleetAttentionHandler(q, false, fleet.NoTools, nil), map[string]any{"category": "bogus"}); !res.IsError {
		t.Error("an unknown category is rejected by the schema")
	}
	if res := callHandler(t, fleetAttentionTool(), fleetAttentionHandler(q, false, fleet.NoTools, nil), map[string]any{"offset": -1}); !res.IsError {
		t.Error("a negative offset is an invalid query")
	}
}

func TestFleetSearchOffset(t *testing.T) {
	q := buildProductQuery(t)
	var all, skipped fleet.SearchResult
	decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{}), &all)
	decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"offset": 1}), &skipped)
	if len(skipped.Services) != len(all.Services)-1 || skipped.Services[0].Key != all.Services[1].Key {
		t.Errorf("offset 1 = %+v, all %+v", skipped.Services, all.Services)
	}
	var labelled fleet.SearchResult
	decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"label": []string{"no-such=label"}}), &labelled)
	if labelled.Total != 0 {
		t.Errorf("label no-such=label = %+v, want no service", labelled.Services)
	}
}

func TestFleetStatusUnownedFlag(t *testing.T) {
	q := buildProductQuery(t)
	var out fleet.StatusResult
	decode(t, callHandler(t, fleetStatusTool(), fleetStatusHandler(q), map[string]any{"unowned": true}), &out)
	if out.Total != 1 || out.Items[0].Code != "UNOWNED_SERVICE" {
		t.Errorf("unowned = %+v", out)
	}
	var und fleet.StatusResult
	decode(t, callHandler(t, fleetStatusTool(), fleetStatusHandler(q), map[string]any{"undeclared": true}), &und)
	if und.Total != 0 {
		t.Errorf("undeclared on a fleet with no observation = %+v", und)
	}
	var gp fleet.StatusResult
	decode(t, callHandler(t, fleetStatusTool(), fleetStatusHandler(q), map[string]any{"golden_path_deployed": true}), &gp)
	if gp.Total != 0 {
		t.Errorf("golden_path_deployed on a fleet with no deployed golden path = %+v", gp)
	}
}

func TestFleetInstructionsGroundAnswers(t *testing.T) {
	for _, want := range []string{
		"cite asOf, snapshotId and sources",
		"declared in a contract, observed at runtime or inferred",
		"Use pacto_fleet_entities to list owners, business domains and offerings",
	} {
		if !strings.Contains(fleetInstructions, want) {
			t.Errorf("fleetInstructions lack %q", want)
		}
	}
	// The neighbourhood, Mira and overview sentences come after the existing
	// text, which stays unchanged.
	const appended = "pacto_fleet_attention for what needs attention, most severe first. " +
		"An attention item's nextAction names the operation, the CLI command and, when this server registers it, the tool that fixes it; " +
		"Pacto infers it from the item's code, and it grants nothing. " +
		"pacto_fleet_neighborhood lists the services around one service with their owners, for the consumers a problem affects. " +
		"Observed edges from a service-map source come from its sampled service map: an edge it did not see may still exist. " +
		"For when a problem started and which signals degrade, ask the service-map source's own MCP tools (list_alerts, query_metric, service_map, " +
		"correlate, get_trace and render_rca) with the service names Pacto reports, and cite them; ask query_metric about a " +
		"resource's utilization and cost too, unless a resource carries reported consumption. " +
		"A service-map read with no spans is unknown, never healthy. " + overviewInstructions
	if !strings.HasPrefix(fleetInstructions, "Pacto also exposes READ-ONLY fleet tools over the operational graph: ") || !strings.HasSuffix(fleetInstructions, appended) {
		t.Errorf("fleetInstructions must keep their text and end with the neighbourhood sentences:\n%s", fleetInstructions)
	}
}

// pacto_fleet_get says a revision pacto ci migrated was written at an older
// pactoVersion, read from the bundle's inferred record.
func TestFleetGetRevisionMigratedFrom(t *testing.T) {
	cur, prev := contract.Current(), contract.SupportedVersions[len(contract.SupportedVersions)-2]
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0", Discovery: "1"},
		Migrations: []contract.InferredMigration{{From: prev, To: cur, Source: "pacto.yaml", By: "pacto ci 4.6.0"}}}
	fsys := fstest.MapFS{
		"pacto.yaml":                {Data: []byte("pactoVersion: \"" + cur + "\"\n")},
		contract.InferredRecordFile: {Data: rec.Marshal()},
	}
	c := &contract.Contract{PactoVersion: cur, Service: contract.Service{Name: "orders", Version: "1.0.0", Owner: contract.Owner{Team: "t"}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }},
		fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: &contract.Bundle{Contract: c, FS: fsys}, Digest: "sha256:o"}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	var revs fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "revision", "service": "orders"}), &revs)
	var raw struct {
		Revision map[string]json.RawMessage `json:"revision"`
	}
	decode(t, callHandler(t, fleetEntityTool(), fleetEntityHandler(q, false, nil, fleet.NoTools), map[string]any{"kind": "revision", "key": revs.Entities[0].Key}), &raw)
	if got := string(raw.Revision["migratedFrom"]); got != `"`+prev+`"` {
		t.Errorf("revision.migratedFrom = %s, want %q", got, prev)
	}
}
