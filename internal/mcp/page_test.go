package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// pageExempt are the tools that report a cut list and take no cursor, with
// why. The tool review repeats them.
var pageExempt = map[string]string{
	"pacto_delivery_inbox":     "sectioned paging: one offset per section",
	"pacto_fleet_graph":        "a traversal: its node cap keeps a deterministic breadth-first prefix; narrow it with max_depth or a revision root",
	"pacto_fleet_neighborhood": "a bounded walk: its nodes and edges answer together; raise max_nodes and max_edges",
	"pacto_fleet_versions":     "one offering's versions: bounded per provider, narrowed with provider and range",
}

// schemaProps are the input properties of a listed tool.
func schemaProps(tl *mcpsdk.Tool) map[string]any {
	props, _ := tl.InputSchema.(map[string]any)["properties"].(map[string]any)
	return props
}

// TestEveryListToolTakesCursor: over the widest composition, a tool that
// takes offset or limit takes cursor and page_size too, except the recorded
// exemptions, which take none and are all registered.
func TestEveryListToolTakesCursor(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	paged := 0
	for name, tl := range tools {
		props := schemaProps(tl)
		_, cursor := props["cursor"]
		_, size := props["page_size"]
		if why, ok := pageExempt[name]; ok {
			if cursor || size || why == "" {
				t.Errorf("%s is exempt (%q) but takes a cursor", name, why)
			}
			continue
		}
		_, offset := props["offset"]
		_, limit := props["limit"]
		if (offset || limit) && (!cursor || !size) {
			t.Errorf("%s takes offset or limit and no cursor and page_size", name)
		}
		if cursor {
			paged++
			if !strings.Contains(tl.Description, "nextCursor") {
				t.Errorf("%s: the description must say how to page and in which order", name)
			}
		}
	}
	for name := range pageExempt {
		if tools[name] == nil {
			t.Errorf("exempt tool %s is not registered", name)
		}
	}
	if paged < 9 {
		t.Errorf("%d tools take a cursor; entities, search, status, attention, map and four delivery reads do", paged)
	}
}

// listCall is one list tool, the arguments that pick its list and the key
// that holds its items.
type listCall struct {
	tool  string
	args  map[string]any
	items string
}

func (c listCall) with(more map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range c.args {
		out[k] = v
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// firstMapGroup is the key of the first group of the default map.
func firstMapGroup(t *testing.T, server *mcpsdk.Server) string {
	t.Helper()
	var m fleet.FleetMap
	decode(t, callFull(t, server, "pacto_fleet_map", nil), &m)
	for _, g := range m.Groups {
		if g.Services >= 8 {
			return g.Key
		}
	}
	t.Fatal("the fixture needs a group of 8 services")
	return ""
}

// answerOf decodes a tool answer into its top-level keys.
func answerOf(t *testing.T, res *mcpsdk.CallToolResult) map[string]json.RawMessage {
	t.Helper()
	if res.IsError {
		t.Fatal(resultText(t, res))
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(resultText(t, res)), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestOffsetLimitStillWork: each list tool's deprecated offset and limit
// answer the page a cursor walk reaches: page 2 of three items is offset 3,
// limit 3.
func TestOffsetLimitStillWork(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(genQuery(t, 120))}})
	calls := []listCall{
		{"pacto_fleet_entities", map[string]any{"kind": "service"}, "entities"},
		{"pacto_fleet_search", map[string]any{"owner": "team"}, "services"},
		{"pacto_fleet_attention", map[string]any{}, "items"},
		{"pacto_fleet_map", map[string]any{"group": firstMapGroup(t, server)}, "nodes"},
	}
	for _, c := range calls {
		old := answerOf(t, callFull(t, server, c.tool, c.with(map[string]any{"offset": 3, "limit": 3})))
		p1 := answerOf(t, callFull(t, server, c.tool, c.with(map[string]any{"page_size": 3})))
		var next string
		_ = json.Unmarshal(p1["nextCursor"], &next)
		p2 := answerOf(t, callFull(t, server, c.tool, c.with(map[string]any{"cursor": next, "page_size": 3})))
		if next == "" || string(old[c.items]) != string(p2[c.items]) {
			t.Errorf("%s: offset 3 limit 3 = %s, the cursor's page 2 = %s", c.tool, old[c.items], p2[c.items])
		}
		if _, ok := old["nextCursor"]; !ok {
			t.Errorf("%s: an offset call that does not reach the end also says nextCursor", c.tool)
		}
	}
	// Status takes limit alone: limit 6 holds page 2 of three.
	var old, p2 struct {
		Items []fleet.StatusItem `json:"items"`
	}
	decode(t, callFull(t, server, "pacto_fleet_status", map[string]any{"limit": 6}), &old)
	var p1 struct {
		NextCursor string `json:"nextCursor"`
	}
	decode(t, callFull(t, server, "pacto_fleet_status", map[string]any{"page_size": 3}), &p1)
	decode(t, callFull(t, server, "pacto_fleet_status", map[string]any{"cursor": p1.NextCursor, "page_size": 3}), &p2)
	if len(old.Items) != 6 || len(p2.Items) != 3 || old.Items[3] != p2.Items[0] || old.Items[5] != p2.Items[2] {
		t.Errorf("status: limit 6 = %v, page 2 = %v", old.Items, p2.Items)
	}
}

// TestAttentionCursorKeepsSeverityOrder: a cursor walk of the attention list
// reads it in the fleet's order, most severe first, every item once.
func TestAttentionCursorKeepsSeverityOrder(t *testing.T) {
	q := genQuery(t, 120)
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(q)}})
	var walked []fleet.AttentionItem
	args := map[string]any{"page_size": 200}
	for range 50 {
		var p struct {
			Items      []fleet.AttentionItem `json:"items"`
			Total      int                   `json:"total"`
			NextCursor string                `json:"nextCursor"`
		}
		decode(t, callFull(t, server, "pacto_fleet_attention", args), &p)
		walked = append(walked, p.Items...)
		if p.NextCursor == "" {
			break
		}
		args = map[string]any{"cursor": p.NextCursor}
	}
	all, err := q.Attention(fleet.AttentionFilter{Limit: fleet.MaxAttentionLimit})
	if err != nil || all.Total < 400 || len(walked) != all.Total {
		t.Fatalf("walked %d of %d (%v)", len(walked), all.Total, err)
	}
	rank := map[string]int{"error": 0, "warning": 1, "info": 2}
	for i := 1; i < len(walked); i++ {
		if rank[walked[i-1].Severity] > rank[walked[i].Severity] {
			t.Fatalf("item %d (%s) after %s", i, walked[i].Severity, walked[i-1].Severity)
		}
	}
	for i, it := range all.Items {
		if walked[i].Code != it.Code || walked[i].Entity.Key != it.Entity.Key {
			t.Fatalf("item %d differs from the fleet's order", i)
		}
	}
}

// TestMapCursorNeedsGroup: paging the map reads one group; the groups
// themselves take no page, and a group pages 50 a page by default.
func TestMapCursorNeedsGroup(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(genQuery(t, 400))}})
	for _, args := range []map[string]any{{"page_size": 5}, {"cursor": "x"}} {
		if res := callFull(t, server, "pacto_fleet_map", args); !res.IsError {
			t.Errorf("%v without group must be refused", args)
		}
	}
	var page fleet.MapNodes
	decode(t, callFull(t, server, "pacto_fleet_map", map[string]any{"group": firstMapGroup(t, server)}), &page)
	if page.Limit != 50 {
		t.Errorf("a group page holds %d by default, want 50", page.Limit)
	}
	wantRefusal(t, callFull(t, server, "pacto_fleet_map", map[string]any{"group": page.Group, "page_size": 999}), refusal.ArgumentInvalid)
	if res := callFull(t, server, "pacto_fleet_map", map[string]any{"group": "no-such-group", "page_size": 5}); !res.IsError {
		t.Error("an unknown group is refused")
	}
	if res := callFull(t, server, "pacto_fleet_status", map[string]any{"page_size": 999}); !res.IsError {
		t.Error("a page size past the maximum is refused")
	}
	res := callFull(t, server, "pacto_fleet_attention", map[string]any{"page_size": 999})
	wantRefusal(t, res, refusal.ArgumentInvalid)
	if res := callFull(t, server, "pacto_fleet_attention", map[string]any{"kind": "nonsense"}); !res.IsError {
		t.Error("a malformed attention filter is refused")
	}
}

// pagedBody is a delivery list answer whose page continues at next, or
// ends there with next < 0.
func pagedBody(next int) string {
	if next < 0 {
		return `{"page":{"total":60,"offset":50,"limit":50},"services":[]}`
	}
	return `{"page":{"total":60,"offset":0,"limit":50,"nextOffset":` + jsonInt(next) + `},"services":[]}`
}

func jsonInt(n int) string { b, _ := json.Marshal(n); return string(b) }

// TestDeliveryReadCursorNotPinned: a delivery read pages live: its answer
// says pinned false, its cursor becomes the route's offset and limit, and a
// cursor for other arguments or beside an offset is refused.
func TestDeliveryReadCursorNotPinned(t *testing.T) {
	r := &stubReads{bodies: map[string]string{"environments": pagedBody(50)}}
	server := mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: r.reads}})
	p1 := answerOf(t, callFull(t, server, "pacto_delivery_environments", map[string]any{"tier": "prod", "page_size": 50}))
	var next string
	_ = json.Unmarshal(p1["nextCursor"], &next)
	if string(p1["pinned"]) != "false" || next == "" || r.q.Get("limit") != "50" {
		t.Fatalf("page 1: %v, query %v", p1, r.q)
	}
	r.bodies["environments"] = pagedBody(-1)
	p2 := answerOf(t, callFull(t, server, "pacto_delivery_environments", map[string]any{"tier": "prod", "cursor": next}))
	if _, more := p2["nextCursor"]; more || string(p2["pinned"]) != "false" || r.q.Get("offset") != "50" || r.q.Get("limit") != "50" {
		t.Errorf("page 2: %v, query %v", p2, r.q)
	}
	wantRefusal(t, callFull(t, server, "pacto_delivery_environments", map[string]any{"tier": "dev", "cursor": next}), refusal.CursorInvalid)
	wantRefusal(t, callFull(t, server, "pacto_delivery_environments", map[string]any{"tier": "prod", "cursor": next, "offset": 5}), refusal.ArgumentInvalid)
	wantRefusal(t, callFull(t, server, "pacto_delivery_published", map[string]any{"page_size": 501}), refusal.ArgumentInvalid)
	r.bodies["trust"] = `[]`
	if got := resultText(t, callFull(t, server, "pacto_delivery_trust", map[string]any{"page_size": 5})); got != `[]` {
		t.Errorf("a body that is no object stays as it is: %s", got)
	}
	r.err = errors.New("forbidden")
	if res := callFull(t, server, "pacto_delivery_autonomy", map[string]any{"page_size": 5}); !res.IsError {
		t.Error("the route's refusal is the answer")
	}
}

// TestDeliveryReadWrapperArgsNotForwarded: cursor, page_size and detail
// never reach the route; offset and limit alone reach it as they are.
func TestDeliveryReadWrapperArgsNotForwarded(t *testing.T) {
	r := &stubReads{bodies: map[string]string{"published": pagedBody(50)}}
	server := mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: r.reads}})
	p1 := answerOf(t, callFull(t, server, "pacto_delivery_published", map[string]any{"page_size": 7}))
	var next string
	_ = json.Unmarshal(p1["nextCursor"], &next)
	callFull(t, server, "pacto_delivery_published", map[string]any{"cursor": next})
	for _, k := range []string{"cursor", "page_size", "detail"} {
		if r.q.Has(k) {
			t.Errorf("%s reached the route: %v", k, r.q)
		}
	}
	callFull(t, server, "pacto_delivery_published", map[string]any{"offset": 4, "limit": 2})
	if want := (url.Values{"offset": {"4"}, "limit": {"2"}}); r.q.Encode() != want.Encode() {
		t.Errorf("legacy paging reaches the route unchanged: %v", r.q)
	}
	if !DeliveryReadPaged("published") || DeliveryReadPaged("inbox") || DeliveryReadPaged("refusals") || DeliveryReadPaged("nope") {
		t.Error("published pages one list; the inbox, refusals and unknown routes do not")
	}
}

// callFull calls tool with detail full: these tests read paging, past an
// agent's summary cap (budget_test.go reads the cap).
func callFull(t *testing.T, server *mcpsdk.Server, tool string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	full := map[string]any{"detail": detailFull}
	for k, v := range args {
		full[k] = v
	}
	return callToolOn(t, server, tool, full)
}

// TestStatusPagesProviders (A5): pacto_fleet_status pages its provider rows
// with the cursor, so a walk reads every data source instance once.
func TestStatusPagesProviders(t *testing.T) {
	rows := make([]fleet.Provider, fleet.MaxProviders+7)
	for i := range rows {
		rows[i] = fleet.Provider{ID: "source:i" + strconv.Itoa(1000+i), Name: "flux", Status: fleet.SourceAvailable, Evidence: "e", UsedFor: []string{"data-source"}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return pinNow }},
		fleet.NewMemorySource("sources", "data-sources", &fleet.Collection{Advisory: true, Providers: rows}))
	if err != nil {
		t.Fatal(err)
	}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(fleet.NewQuery(snap))}})
	seen := map[string]bool{}
	args := map[string]any{"page_size": 50}
	for range 20 {
		var p struct {
			Providers  []fleet.Provider `json:"providers"`
			NextCursor string           `json:"nextCursor"`
		}
		decode(t, callFull(t, server, "pacto_fleet_status", args), &p)
		for _, r := range p.Providers {
			seen[r.ID] = true
		}
		if p.NextCursor == "" {
			break
		}
		args = map[string]any{"page_size": 50, "cursor": p.NextCursor}
	}
	if len(seen) != len(rows) {
		t.Fatalf("a cursor walk read %d of %d provider rows", len(seen), len(rows))
	}
}

// TestStatusInstallationFilter (26g, A5): pacto_fleet_status lists each
// child installation, an unreachable one partial and named; installation
// pages one child's services by domain with the cursor; an unknown child is
// ArgumentInvalid.
func TestStatusInstallationFilter(t *testing.T) {
	answer := &fleet.FederationAnswer{Installation: "key-eu", Completeness: fleet.CompletenessComplete, Total: 3,
		Services: []fleet.FederatedService{{Domain: "a", Name: "x"}, {Domain: "a", Name: "y"}, {Domain: "b", Name: "z"}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return pinNow }},
		fleet.NewMemorySource("pacto-installation:eu", fleet.SourceKindInstallation, &fleet.Collection{Installation: answer}),
		fleet.NewMemorySource("pacto-installation:us", fleet.SourceKindInstallation, &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceUnavailable,
			Error: &fleet.SourceError{Code: fleet.InstallationUnread, Message: "installation us is unreachable"}}}))
	if err != nil {
		t.Fatal(err)
	}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(fleet.NewQuery(snap))}})
	var all struct {
		Meta          fleet.Meta                `json:"meta"`
		Installations []fleet.InstallationGroup `json:"installations"`
	}
	decode(t, callFull(t, server, "pacto_fleet_status", map[string]any{}), &all)
	if len(all.Installations) != 2 || all.Installations[1].Error.Code != fleet.InstallationUnread || all.Meta.Completeness != fleet.CompletenessPartial {
		t.Fatalf("%+v", all)
	}
	var p1, p2 struct {
		Installations []fleet.InstallationGroup `json:"installations"`
		NextCursor    string                    `json:"nextCursor"`
	}
	decode(t, callFull(t, server, "pacto_fleet_status", map[string]any{"installation": "eu", "page_size": 2}), &p1)
	decode(t, callFull(t, server, "pacto_fleet_status", map[string]any{"installation": "eu", "page_size": 2, "cursor": p1.NextCursor}), &p2)
	if len(p1.Installations) != 1 || len(p1.Installations[0].Domains) != 1 || p1.NextCursor == "" || p2.Installations[0].Domains[0].Domain != "b" {
		t.Fatalf("%+v %+v", p1, p2)
	}
	if res := callFull(t, server, "pacto_fleet_status", map[string]any{"installation": "nope"}); !res.IsError {
		t.Fatal("an unknown child is refused")
	}
}

// installationServer is a fleet server over child eu, which answers three
// services, and child us, which did not answer.
func installationServer(t *testing.T) *mcpsdk.Server {
	t.Helper()
	answer := &fleet.FederationAnswer{Installation: "key-eu", Completeness: fleet.CompletenessComplete, Total: 3,
		Services: []fleet.FederatedService{{Domain: "a", Name: "x1"}, {Domain: "a", Name: "x2"}, {Domain: "b", Name: "z", Status: "Compliant"}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return pinNow }},
		fleet.NewMemorySource("pacto-installation:eu", fleet.SourceKindInstallation, &fleet.Collection{Installation: answer}),
		fleet.NewMemorySource("pacto-installation:us", fleet.SourceKindInstallation, &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceUnavailable,
			Error: &fleet.SourceError{Code: fleet.InstallationUnread, Message: "installation us is unreachable"}}}))
	if err != nil {
		t.Fatal(err)
	}
	return mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(fleet.NewQuery(snap))}})
}

// TestFleetToolsInstallation (A5, E77): pacto_fleet_search, get, graph and
// explain read one child installation's services by domain; search pages
// by text with the cursor, graph and explain are partial with
// INSTALLATION_SUMMARY_ONLY, an unread child answers its error.
func TestFleetToolsInstallation(t *testing.T) {
	server := installationServer(t)
	type page struct {
		fleet.InstallationsResult
		NextCursor string `json:"nextCursor"`
	}
	var p1, p2 page
	decode(t, callFull(t, server, "pacto_fleet_search", map[string]any{"installation": "eu", "text": "x", "page_size": 1}), &p1)
	decode(t, callFull(t, server, "pacto_fleet_search", map[string]any{"installation": "eu", "text": "x", "page_size": 1, "cursor": p1.NextCursor}), &p2)
	if p1.NextCursor == "" || p1.Items[0].Domains[0].Services[0].Name != "x1" || p2.Items[0].Domains[0].Services[0].Name != "x2" || p2.NextCursor != "" {
		t.Fatalf("search %+v %+v", p1, p2)
	}
	var got page
	decode(t, callFull(t, server, "pacto_fleet_get", map[string]any{"installation": "eu", "service": "b/z"}), &got)
	if got.Completeness != fleet.CompletenessComplete || got.Items[0].Domains[0].Services[0].Status != "Compliant" {
		t.Fatalf("get %+v", got)
	}
	for tool, args := range map[string]map[string]any{"pacto_fleet_graph": {"installation": "eu", "service": "z"}, "pacto_fleet_explain": {"installation": "eu", "subject": "z"}} {
		var d page
		decode(t, callFull(t, server, tool, args), &d)
		if d.Completeness != fleet.CompletenessPartial || !slices.ContainsFunc(d.Meta.Limitations, func(l fleet.Limitation) bool { return l.Code == fleet.LimitationInstallationSummary }) {
			t.Fatalf("%s is partial: %+v", tool, d)
		}
	}
	var unread page
	decode(t, callFull(t, server, "pacto_fleet_get", map[string]any{"installation": "us", "service": "z"}), &unread)
	if unread.Items[0].Error.Code != fleet.InstallationUnread || unread.Completeness != fleet.CompletenessPartial {
		t.Fatalf("an unread child answers its error: %+v", unread)
	}
}

// TestFleetToolsInstallationRefused (E77): an absent child service, an
// unknown child and a get with no service are refused.
func TestFleetToolsInstallationRefused(t *testing.T) {
	server := installationServer(t)
	for tool, args := range map[string]map[string]any{
		"pacto_fleet_get": {"installation": "eu", "service": "nope"}, "pacto_fleet_explain": {"installation": "nope", "subject": "z"},
		"pacto_fleet_search": {"installation": "nope"}, "pacto_fleet_graph": {"installation": "nope", "service": "z"},
	} {
		if res := callFull(t, server, tool, args); !res.IsError {
			t.Errorf("%s %v is refused", tool, args)
		}
	}
	if res := callFull(t, server, "pacto_fleet_get", map[string]any{"installation": "eu"}); !res.IsError || !strings.Contains(contentText(res), "service") {
		t.Fatalf("get with installation names a service: %s", contentText(res))
	}
}

// TestStatusFederationRefusals (conformance rows "federation cycle" and
// "federation too deep"): a child that refused the read is listed in
// pacto_fleet_status with the code it answered, partial, never left out.
func TestStatusFederationRefusals(t *testing.T) {
	for _, code := range []refusal.Code{refusal.FederationCycle, refusal.FederationDepthExceeded} {
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return pinNow }},
			fleet.NewMemorySource("pacto-installation:eu", fleet.SourceKindInstallation, &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceUnavailable,
				Error: &fleet.SourceError{Code: string(code), Message: "installation eu answered 409 " + string(code)}}}))
		if err != nil {
			t.Fatal(err)
		}
		server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(fleet.NewQuery(snap))}})
		var res struct {
			Installations []fleet.InstallationGroup `json:"installations"`
		}
		decode(t, callFull(t, server, "pacto_fleet_status", map[string]any{}), &res)
		if len(res.Installations) != 1 || res.Installations[0].Error.Code != string(code) || res.Installations[0].Completeness != fleet.CompletenessPartial {
			t.Errorf("%s: %+v", code, res.Installations)
		}
	}
}
