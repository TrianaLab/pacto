package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// relatedFleet: pay (team-pay, domain payments) runs 1.0.0 in production and
// publishes 2.0.0, running nowhere; shop accepts >=1.0.0, cart ^3.0.0 and
// extra more consumers ^1.0.0.
func relatedFleet(t *testing.T, extra int) *fleet.Query {
	t.Helper()
	pay := func(v string) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "pay", Version: v, Domain: "payments", Owner: contract.Owner{Team: "team-pay"}}}
	}
	consumer := func(name, rng string) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
			Service:      contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "team-" + name}},
			Dependencies: []contract.Dependency{{Name: "pay", Ref: "oci://x/pay", Required: true, Compatibility: rng}}}, FS: fstest.MapFS{}}, Digest: "sha256:" + name}
	}
	at := fixedNow.Add(-time.Hour)
	col := &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: pay("1.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:pay1"},
			{Bundle: &contract.Bundle{Contract: pay("2.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:pay2"},
			consumer("shop", ">=1.0.0"), consumer("cart", "^3.0.0"),
		},
		Targets: []fleet.RawTarget{{Scope: "prod", Kind: "k8s", Name: "pay", Service: "pay", Digest: "sha256:pay1", Compliance: fleet.StatusCompliant,
			EvidenceAt: &at, Labels: map[string]string{fleet.TargetEnvironmentLabel: "production"}}},
	}
	for i := range extra {
		col.Revisions = append(col.Revisions, consumer(fmt.Sprintf("c%02d", i), "^1.0.0"))
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, fleet.NewMemorySource("oci", "oci", col))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// explainCall calls pacto_fleet_explain on session and decodes the answer.
func explainCall(t *testing.T, session *mcpsdk.ClientSession, args map[string]any) map[string]any {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_explain", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("explain %v: %v %s", args, err, contentText(res))
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(contentText(res)), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// relatedList is the named list of an explain answer.
func relatedList(t *testing.T, m map[string]any, name string) map[string]any {
	t.Helper()
	l, ok := m["related"].(map[string]any)["lists"].(map[string]any)[name].(map[string]any)
	if !ok {
		t.Fatalf("no related list %s in %v", name, m["related"])
	}
	return l
}

// listItems are a related list's items.
func listItems(l map[string]any) []map[string]any {
	var out []map[string]any
	for _, it := range l["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func TestExplainRelatedOneCall(t *testing.T) {
	session := connectFleetServer(t, relatedFleet(t, 0), nil)
	m := explainCall(t, session, map[string]any{"subject": "pay"})
	rel := m["related"].(map[string]any)
	if rel["owner"].(map[string]any)["key"] != "team:team-pay" || rel["domain"].(map[string]any)["key"] != "payments" || m["meta"].(map[string]any)["completeness"] != "complete" || rel["meta"] != nil {
		t.Fatalf("related = %v", rel)
	}
	for _, name := range fleet.RelatedLists(fleet.KindService) {
		relatedList(t, m, name)
	}
	// Five items a list do not fit the cap here: the summary carries fewer,
	// and each list still says its total and where it continues.
	cl := relatedList(t, m, fleet.RelatedConsumers)
	consumers := listItems(cl)
	if cl["total"] != 2.0 || cl["truncated"] != true || len(consumers) == 0 || consumers[0]["range"].(map[string]any)["status"] != "unsatisfied" {
		t.Errorf("consumers = %v", cl)
	}
	if m["capped"] != nil {
		t.Errorf("a summary that fits by fewer items is capped: %v", m["capped"])
	}
	pending := listItems(relatedList(t, m, fleet.RelatedPendingChanges))
	if len(pending) != 1 || pending[0]["drill"].(map[string]any)["in"] == nil {
		t.Errorf("pending = %v", pending)
	}
	if m["reasons"] == nil || m["subject"] != "pay" {
		t.Errorf("explain fields = %v", m)
	}
}

func TestExplainKindOwner(t *testing.T) {
	session := connectFleetServer(t, relatedFleet(t, 0), nil)
	m := explainCall(t, session, map[string]any{"subject": "team:team-pay", "kind": "owner"})
	if m["kind"] != "owner" || m["subject"] != "team:team-pay" {
		t.Fatalf("owner = %v", m)
	}
	if s := listItems(relatedList(t, m, fleet.RelatedServices)); len(s) != 1 || s[0]["entity"].(map[string]any)["key"] != "pay" {
		t.Errorf("owner services = %v", s)
	}
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_explain", Arguments: map[string]any{"subject": "pay", "list": "users"}})
	if err != nil || !res.IsError {
		t.Errorf("a list a service does not answer = %v %s", err, contentText(res))
	}
}

func TestExplainListCursor(t *testing.T) {
	session := connectFleetServer(t, relatedFleet(t, 5), nil)
	args := map[string]any{"subject": "pay", "list": fleet.RelatedConsumers, "page_size": 4}
	first := explainCall(t, session, args)
	cur, _ := first["nextCursor"].(string)
	if cur == "" || len(listItems(relatedList(t, first, fleet.RelatedConsumers))) != 4 {
		t.Fatalf("first page = %v", first)
	}
	second := explainCall(t, session, map[string]any{"subject": "pay", "list": fleet.RelatedConsumers, "page_size": 4, "cursor": cur})
	items := listItems(relatedList(t, second, fleet.RelatedConsumers))
	if len(items) != 3 || items[0]["entity"].(map[string]any)["key"] != "c04" || second["nextCursor"] != nil {
		t.Errorf("second page = %v", second)
	}
	// A summary pages nothing: each list says where it continues.
	if s := explainCall(t, session, map[string]any{"subject": "pay"}); s["nextCursor"] != nil || relatedList(t, s, fleet.RelatedConsumers)["nextOffset"] == nil {
		t.Errorf("summary = %v", s)
	}
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_explain", Arguments: map[string]any{"subject": "pay", "list": fleet.RelatedSources, "cursor": cur}})
	if err != nil || !res.IsError || !strings.Contains(contentText(res), "CursorInvalid") {
		t.Errorf("a cursor of another list = %v %s", err, contentText(res))
	}
	full := explainCall(t, session, map[string]any{"subject": "pay", "detail": "full", "page_size": 6})
	if n := len(listItems(relatedList(t, full, fleet.RelatedConsumers))); n != 6 {
		t.Errorf("detail full consumers = %d, want a page of 6", n)
	}
}

func TestDrillCallOnlyWhenServed(t *testing.T) {
	drillOut := func(provide impactProvider) map[string]any {
		m := explainCall(t, connectFleetServer(t, relatedFleet(t, 0), provide), map[string]any{"subject": "pay"})
		return listItems(relatedList(t, m, fleet.RelatedPendingChanges))[0]["drill"].(map[string]any)["out"].(map[string]any)
	}
	served := drillOut(stubImpact(nil, nil, nil))
	call, _ := served["call"].(map[string]any)
	if call["tool"] != "pacto_impact" || call["arguments"].(map[string]any)["old_ref"] != "pay@sha256:pay1" || call["arguments"].(map[string]any)["new_ref"] != "pay@sha256:pay2" {
		t.Errorf("served drill out = %v", served)
	}
	unserved := drillOut(nil)
	if unserved["call"] != nil || unserved["impact"] != impactNotServed {
		t.Errorf("a server with no pacto_impact names it: %v", unserved)
	}
	raw, _ := json.Marshal(unserved)
	if strings.Contains(string(raw), `"pacto_impact"`) {
		t.Errorf("unserved drill names the tool as a call: %s", raw)
	}
}

func TestExplainErrors(t *testing.T) {
	q := relatedFleet(t, 0)
	for _, args := range []map[string]any{
		{"subject": "pay", "page_size": 9999},
		{"subject": "nobody"},
	} {
		if res := callHandler(t, fleetExplainTool(), fleetExplainHandler(q, nil), args); !res.IsError {
			t.Errorf("%v must be refused", args)
		}
	}
	// A drill without both revisions names no call.
	m := explainAnswer(&fleet.ExplainResult{Related: &fleet.Related{Lists: map[string]fleet.RelatedList{"attention": {Items: []fleet.RelatedItem{
		{Drill: &fleet.Drill{Out: fleet.Impact{Event: fleet.ImpactEventUnavailable}}}}}}}}, func(string) bool { return true }, false)
	out := m["related"].(map[string]any)["lists"].(map[string]any)["attention"].(map[string]any)["items"].([]any)[0].(map[string]any)["drill"].(map[string]any)["out"].(map[string]any)
	if out["call"] != nil || out["impact"] != nil {
		t.Errorf("an unavailable event = %v", out)
	}
}
