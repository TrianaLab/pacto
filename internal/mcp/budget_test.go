package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCompactJSONSameValue: every answer is compact JSON whose value is
// the indented answer's: compact JSON changes whitespace only.
func TestCompactJSONSameValue(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t))}})
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"pacto_fleet_search", map[string]any{}},
		{"pacto_fleet_status", map[string]any{}},
		{"pacto_fleet_overview", map[string]any{"detail": "full"}},
		{"pacto_fleet_entities", map[string]any{}},
	} {
		text := resultText(t, callToolOn(t, server, c.tool, c.args))
		var v any
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			t.Fatal(err)
		}
		indented, _ := json.MarshalIndent(v, "", "  ")
		var compact bytes.Buffer
		_ = json.Compact(&compact, indented)
		var again any
		_ = json.Unmarshal(compact.Bytes(), &again)
		if strings.Contains(text, "\n") || fmt.Sprint(again) != fmt.Sprint(v) {
			t.Errorf("%s is no compact JSON of the same value:\n%s", c.tool, text)
		}
	}
}

// synthArgs page a synthetic list.
type synthArgs struct {
	pageArgs
}

// synthList answers a page of total items of about 200 bytes each, under
// a meta with limitations and a large summary map; refuse refuses any read
// at a page size of its own.
func synthList(total int, refuse bool) mcpsdk.ToolHandlerFor[synthArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a synthArgs) (*mcpsdk.CallToolResult, any, error) {
		if refuse && a.PageSize != 0 {
			return nil, nil, errors.New("no page here")
		}
		n := a.PageSize
		if n == 0 {
			n = 100
		}
		n = min(n, total)
		items := make([]map[string]any, n)
		for i := range items {
			items[i] = map[string]any{"key": fmt.Sprintf("item-%04d", i), "pad": strings.Repeat("x", 180)}
		}
		byOwner := map[string]int{}
		for i := range 100 {
			byOwner[fmt.Sprintf("team-%03d", i)] = i
		}
		v := map[string]any{
			"meta":    map[string]any{"asOf": "2026-11-20T09:40:00Z", "completeness": "partial", "limitations": []string{"HIDDEN_BY_PERMISSIONS"}},
			"total":   total,
			"count":   n,
			"items":   items,
			"summary": map[string]any{"byOwner": byOwner},
		}
		if n < total {
			v["nextCursor"] = fmt.Sprintf("next-%d", n)
		}
		r, err := jsonResult(v)
		return r, nil, err
	}
}

// synthTool is a tool with paging and detail.
func synthTool(name string) *mcpsdk.Tool {
	t := &mcpsdk.Tool{Name: name, InputSchema: inputSchema(withPageProps(map[string]property{
		"offset": {Type: "integer"}, "limit": {Type: "integer"},
	}), nil)}
	withDetail(t)
	return t
}

// cappedOf decodes an answer's capped, failing when it has none.
func cappedOf(t *testing.T, res *mcpsdk.CallToolResult) (map[string]json.RawMessage, capped) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(resultText(t, res)), &m); err != nil {
		t.Fatal(err)
	}
	var c capped
	if err := json.Unmarshal(m["capped"], &c); err != nil || c.Cap == 0 {
		t.Fatalf("no capped in %s", resultText(t, res))
	}
	return m, c
}

// failing names the checks that fail.
func failing(checks map[string]bool) []string {
	var out []string
	for name, ok := range checks {
		if !ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// TestCappedListNamesRest: a list over 8 KiB leaves out its largest parts,
// keeps every limitations list, shrinks its page and names the call with the
// cursor that returns the rest.
func TestCappedListNamesRest(t *testing.T) {
	d := fleet.Budgets().Defaults
	res := callHandler(t, synthTool("synth_list"), budgeted("synth_list", synthList(1000, false), pagedSpec[synthArgs]()), map[string]any{"offset": 3})
	m, c := cappedOf(t, res)
	var items []json.RawMessage
	_ = json.Unmarshal(m["items"], &items)
	if bad := failing(map[string]bool{
		"fits":        answerBytes(res) <= d.AnswerBytes && c.Cap == d.AnswerBytes && c.Bytes > d.AnswerBytes,
		"page":        len(items) >= 2 && len(items) < 100,
		"omitted":     c.Omitted["summary.byOwner"] == 100,
		"rest":        c.Rest != nil && c.Rest.Tool == "synth_list" && c.Rest.Arguments["offset"] == nil,
		"cursor":      c.Rest != nil && c.Rest.Arguments["cursor"] == fmt.Sprintf("next-%d", len(items)) && c.Rest.Arguments["page_size"] == float64(len(items)),
		"limitations": strings.Contains(string(m["meta"]), "HIDDEN_BY_PERMISSIONS"),
	}); bad != nil {
		t.Errorf("list fails %v: %d bytes, %d items, capped %+v", bad, answerBytes(res), len(items), c)
	}
}

// synthEntityTool is a non-list tool with detail.
func synthEntityTool() *mcpsdk.Tool {
	tool := &mcpsdk.Tool{Name: "synth_entity", InputSchema: inputSchema(map[string]property{}, nil)}
	withDetail(tool)
	return tool
}

// TestCappedAnswerNamesRest: a non-list over 8 KiB answers its summary: it
// empties a list inside the entity and keeps its total, the entity's own
// fields and every limitations list, and names the call with detail full.
func TestCappedAnswerNamesRest(t *testing.T) {
	entity := func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		deps := make([]string, 400)
		for i := range deps {
			deps[i] = fmt.Sprintf("dependency-%04d", i)
		}
		r, err := jsonResult(map[string]any{
			"meta":   map[string]any{"asOf": "2026-11-20T09:40:00Z", "clusters": []string{"a", "b"}},
			"entity": map[string]any{"key": "checkout", "dependencies": map[string]any{"total": 400, "items": deps}, "limitations": deps[:3]},
		})
		return r, nil, err
	}
	res := callHandler(t, synthEntityTool(), budgeted("synth_entity", entity, budgetSpec[struct{}]{}), nil) // null arguments
	m, c := cappedOf(t, res)
	e := string(m["entity"])
	if bad := failing(map[string]bool{
		"fits":     answerBytes(res) <= fleet.Budgets().Defaults.AnswerBytes,
		"omitted":  c.Omitted["entity.dependencies.items"] == 400,
		"rest":     c.Rest != nil && c.Rest.Arguments["detail"] == detailFull,
		"identity": strings.Contains(e, `"key":"checkout"`) && strings.Contains(e, `"total":400`),
		"limits":   strings.Contains(e, "dependency-0002"),
	}); bad != nil {
		t.Errorf("entity fails %v: capped %+v: %s", bad, c, e)
	}
}

// TestCappedKeepsFirstRisks: a capped overview keeps its first-risks items,
// however small, and empties its larger parts instead.
func TestCappedKeepsFirstRisks(t *testing.T) {
	ov := func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		byOwner := map[string]int{}
		for i := range 600 {
			byOwner[fmt.Sprintf("team-%03d", i)] = i
		}
		r, err := jsonResult(map[string]any{
			"summary":    map[string]any{"byOwner": byOwner},
			"firstRisks": map[string]any{"unowned": map[string]any{"count": 13, "items": []map[string]any{{"kind": "service", "key": "web"}}}},
		})
		return r, nil, err
	}
	res := callHandler(t, synthEntityTool(), budgeted("synth_entity", ov, budgetSpec[struct{}]{}), nil)
	m, c := cappedOf(t, res)
	if !strings.Contains(string(m["firstRisks"]), `"key":"web"`) || c.Omitted["summary.byOwner"] != 600 {
		t.Errorf("firstRisks not kept: capped %+v: %s", c, m["firstRisks"])
	}
}

// TestCappedFullNamesNoRest: asked in full, a non-list over the full cap
// says so and names no rest.
func TestCappedFullNamesNoRest(t *testing.T) {
	d := fleet.Budgets().Defaults
	big := func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		r, err := jsonResult(map[string]any{"entity": map[string]any{"text": strings.Repeat("y", d.FullAnswerBytes)}})
		return r, nil, err
	}
	res := callHandler(t, synthEntityTool(), budgeted("synth_entity", big, budgetSpec[struct{}]{}), map[string]any{"detail": "full"})
	if _, c := cappedOf(t, res); c.Cap != d.FullAnswerBytes || c.Rest != nil || len(c.Omitted) != 0 {
		t.Errorf("full: capped %+v", c)
	}
}

// TestDetailFullRaisesCapStillPages: detail full answers up to 64 KiB, and
// a list past it still pages with a cursor.
func TestDetailFullRaisesCapStillPages(t *testing.T) {
	d := fleet.Budgets().Defaults
	h := budgeted("synth_list", synthList(1000, false), pagedSpec[synthArgs]())
	res := callHandler(t, synthTool("synth_list"), h, map[string]any{"page_size": 500, "detail": "full"})
	m, c := cappedOf(t, res)
	var items []json.RawMessage
	_ = json.Unmarshal(m["items"], &items)
	if size := answerBytes(res); size > d.FullAnswerBytes || size <= d.AnswerBytes || c.Cap != d.FullAnswerBytes || c.Rest.Arguments["detail"] != detailFull || len(items) < 100 {
		t.Errorf("full: %d bytes, %d items, capped %+v", size, len(items), c)
	}
	// Within the cap nothing changes.
	res = callHandler(t, synthTool("synth_list"), h, map[string]any{"page_size": 3})
	if strings.Contains(resultText(t, res), "capped") {
		t.Errorf("a small page is capped: %s", resultText(t, res))
	}
}

// TestBudgetedKeepsWhatItCannotShrink: an answer budgeted cannot read again
// at a smaller page keeps its page, says so and names the next; one item over
// the cap is the smallest page and names detail full as its rest, which
// names none once it is full.
func TestBudgetedKeepsWhatItCannotShrink(t *testing.T) {
	res := callHandler(t, synthTool("synth_list"), budgeted("synth_list", synthList(1000, true), pagedSpec[synthArgs]()), map[string]any{})
	if m, c := cappedOf(t, res); c.Rest == nil || c.Rest.Arguments["cursor"] != "next-100" || !strings.Contains(string(m["items"]), "item-0099") {
		t.Errorf("refused re-read: capped %+v", c)
	}
	res = callHandler(t, synthTool("synth_list"), budgeted("synth_list", synthList(60, false), pagedSpec[synthArgs]()), map[string]any{"cursor": "", "page_size": 60})
	if _, c := cappedOf(t, res); c.Rest == nil {
		t.Errorf("the first page of 60 names its rest: %+v", c)
	}
	one := func(_ context.Context, _ *mcpsdk.CallToolRequest, a synthArgs) (*mcpsdk.CallToolResult, any, error) {
		r, err := jsonResult(map[string]any{"total": 1, "count": 1, "items": []string{strings.Repeat("z", 9000)}})
		return r, nil, err
	}
	res = callHandler(t, synthTool("synth_list"), budgeted("synth_list", one, pagedSpec[synthArgs]()), map[string]any{})
	if _, c := cappedOf(t, res); c.Rest == nil || c.Rest.Arguments["detail"] != detailFull || c.Bytes <= c.Cap {
		t.Errorf("one item: %+v", c)
	}
	res = callHandler(t, synthTool("synth_list"), budgeted("synth_list", func(ctx context.Context, req *mcpsdk.CallToolRequest, a synthArgs) (*mcpsdk.CallToolResult, any, error) {
		r, err := jsonResult(map[string]any{"total": 1, "count": 1, "items": []string{strings.Repeat("z", 70000)}})
		return r, nil, err
	}, pagedSpec[synthArgs]()), map[string]any{"detail": detailFull})
	if _, c := cappedOf(t, res); c.Rest != nil || c.Bytes <= c.Cap {
		t.Errorf("one full item: %+v", c)
	}
}

// TestBudgetedStatusShapeEnds: a list that says no count (pacto_fleet_status)
// pages its items, never a larger array beside them, so a providers list no
// page size shrinks is left out and the read ends; a re-read whose page did
// not shrink ends it too.
func TestBudgetedStatusShapeEnds(t *testing.T) {
	calls := 0
	status := func(_ context.Context, _ *mcpsdk.CallToolRequest, a synthArgs) (*mcpsdk.CallToolResult, any, error) {
		calls++
		providers := make([]string, 200)
		for i := range providers {
			providers[i] = fmt.Sprintf("provider-%04d-%s", i, strings.Repeat("p", 60))
		}
		r, err := jsonResult(map[string]any{"meta": map[string]any{"asOf": "2026-12-01T00:00:00Z"}, "total": 2,
			"items": []string{"a", "b"}, "providers": providers})
		return r, nil, err
	}
	res := callHandler(t, synthTool("synth_list"), budgeted("synth_list", status, pagedSpec[synthArgs]()), map[string]any{})
	if _, c := cappedOf(t, res); c.Omitted["providers"] != 200 || calls > 2 || answerBytes(res) > fleet.Budgets().Defaults.AnswerBytes {
		t.Errorf("status shape: %d calls, %d bytes, capped %+v", calls, answerBytes(res), c)
	}
	if k, n, _ := pageOf(res); k != "items" || n != 2 {
		t.Errorf("page of a list with no count: %q %d", k, n)
	}
}

// TestBudgetedEndsWhenThePageDoesNotShrink: a list that ignores the smaller
// page it is asked for is read once more and then left as it is, never
// re-read forever.
func TestBudgetedEndsWhenThePageDoesNotShrink(t *testing.T) {
	calls := 0
	stubborn := func(_ context.Context, _ *mcpsdk.CallToolRequest, a synthArgs) (*mcpsdk.CallToolResult, any, error) {
		calls++
		items := make([]string, 200)
		for i := range items {
			items[i] = fmt.Sprintf("item-%04d-%s", i, strings.Repeat("s", 200))
		}
		r, err := jsonResult(map[string]any{"total": 200, "count": 200, "items": items})
		return r, nil, err
	}
	callHandler(t, synthTool("synth_list"), budgeted("synth_list", stubborn, pagedSpec[synthArgs]()), map[string]any{})
	if calls != 2 {
		t.Errorf("a page that does not shrink: %d calls", calls)
	}
}

// TestBudgetedNeverShrinksToAnEmptyPage: a list whose smaller page loses
// every item (a block page whose first entries the caller's view hides)
// keeps the page it has, never answering an empty page with a rest call at
// page size 0.
func TestBudgetedNeverShrinksToAnEmptyPage(t *testing.T) {
	hiding := func(_ context.Context, _ *mcpsdk.CallToolRequest, a synthArgs) (*mcpsdk.CallToolResult, any, error) {
		blocks := []string{}
		if a.PageSize == 0 || a.PageSize > 4 {
			for i := range 6 {
				blocks = append(blocks, fmt.Sprintf("block-%d-%s", i, strings.Repeat("b", 2000)))
			}
		}
		r, err := jsonResult(map[string]any{"blocks": blocks, "hidden": 4, "nextCursor": "c1", "total": nil})
		return r, nil, err
	}
	res := callHandler(t, synthTool("synth_list"), budgeted("synth_list", hiding, pagedSpec[synthArgs]()), map[string]any{})
	m, c := cappedOf(t, res)
	var blocks []string
	_ = json.Unmarshal(m["blocks"], &blocks)
	if len(blocks) == 0 || c.Rest == nil || c.Rest.Arguments["page_size"] != float64(len(blocks)) {
		t.Errorf("a page that lost every item on a re-read: %d blocks, capped %+v", len(blocks), c)
	}
	empty := func(_ context.Context, _ *mcpsdk.CallToolRequest, _ synthArgs) (*mcpsdk.CallToolResult, any, error) {
		r, err := jsonResult(map[string]any{"blocks": []string{}, "partial": strings.Repeat("l", 9000),
			"nextCursor": "c2", "total": nil})
		return r, nil, err
	}
	_, c = cappedOf(t, callHandler(t, synthTool("synth_list"), budgeted("synth_list", empty, pagedSpec[synthArgs]()), map[string]any{}))
	if _, has := c.Rest.Arguments["page_size"]; has || c.Rest.Arguments["cursor"] != "c2" {
		t.Errorf("an empty page names no page size: %+v", c.Rest)
	}
}

// TestBudgetedPassesThrough: an error, a refusal and an answer that is no
// JSON object pass through as they are; an empty delivery page is a page.
func TestBudgetedPassesThrough(t *testing.T) {
	_, _, err := budgeted("synth", func(context.Context, *mcpsdk.CallToolRequest, synthArgs) (*mcpsdk.CallToolResult, any, error) {
		return nil, nil, errors.New("boom")
	}, pagedSpec[synthArgs]())(context.Background(), nil, synthArgs{})
	if err == nil {
		t.Error("the error went")
	}
	res, _, _ := budgeted("synth", func(context.Context, *mcpsdk.CallToolRequest, synthArgs) (*mcpsdk.CallToolResult, any, error) {
		return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "no"}}}, nil, nil
	}, pagedSpec[synthArgs]())(context.Background(), nil, synthArgs{})
	if !res.IsError {
		t.Error("the refusal went")
	}
	text := strings.Repeat("w", 9000)
	res, _, _ = budgeted("synth", func(context.Context, *mcpsdk.CallToolRequest, synthArgs) (*mcpsdk.CallToolResult, any, error) {
		return textResult(text), nil, nil
	}, pagedSpec[synthArgs]())(context.Background(), nil, synthArgs{})
	if contentText(res) != text {
		t.Error("a text answer changed")
	}
	if p, n, _ := pageOf(textResult(`{"page":{"total":5},"rows":[]}`)); p != "rows" || n != 0 {
		t.Errorf("an empty delivery page = %q %d", p, n)
	}
	if r, om := fitAnswer(textResult("[1]"), 1, ""); contentText(r) != "[1]" || om != nil {
		t.Error("an answer that is no object is kept")
	}
}

// TestImpactNeverCapped: an impact answer an agent acts on is never
// shortened, however large.
func TestImpactNeverCapped(t *testing.T) {
	consumers := make([]impact.AffectedConsumer, 300)
	for i := range consumers {
		consumers[i] = impact.AffectedConsumer{Service: fmt.Sprintf("consumer-%04d", i), Domain: "acme"}
	}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{Impact: stubImpact(&impact.Result{Consumers: consumers}, nil, nil)}}})
	res := callToolOn(t, server, "pacto_impact", map[string]any{"old_ref": "a", "new_ref": "b"})
	if text := resultText(t, res); answerBytes(res) <= fleet.Budgets().Defaults.AnswerBytes || strings.Contains(text, `"capped"`) || !strings.Contains(text, "consumer-0299") {
		t.Errorf("impact capped: %d bytes", answerBytes(res))
	}
}

// TestDeliveryReadCapped: a delivery list over the cap is read again with a
// smaller page_size, which reaches the route as its limit, and names the
// live cursor that continues it; detail never reaches the route.
func TestDeliveryReadCapped(t *testing.T) {
	var limits []string
	reads := func(_ context.Context, route string, q url.Values) (json.RawMessage, error) {
		if q.Has("detail") {
			t.Errorf("%s got detail", route)
		}
		limits = append(limits, q.Get("limit"))
		n, _ := strconv.Atoi(q.Get("limit"))
		n = cmp.Or(n, 200)
		rows := make([]map[string]string, n)
		for i := range rows {
			rows[i] = map[string]string{"stage": fmt.Sprintf("stage-%03d", i), "pad": strings.Repeat("s", 180)}
		}
		next := n
		b, _ := json.Marshal(map[string]any{"services": rows, "page": map[string]any{"total": 500, "offset": 0, "limit": n, "nextOffset": next}})
		return b, nil
	}
	server := mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: reads}})
	res := callToolOn(t, server, "pacto_delivery_environments", map[string]any{"detail": "summary"})
	m, c := cappedOf(t, res)
	var rows []json.RawMessage
	_ = json.Unmarshal(m["services"], &rows)
	if answerBytes(res) > fleet.Budgets().Defaults.AnswerBytes || c.Rest == nil || c.Rest.Arguments["cursor"] == nil || c.Rest.Arguments["page_size"] != float64(len(rows)) || len(limits) < 2 {
		t.Errorf("delivery: %d bytes, %d rows, limits %v, capped %+v", answerBytes(res), len(rows), limits, c)
	}
	if res := callToolOn(t, server, "pacto_delivery_caller", map[string]any{"detail": "full"}); res.IsError {
		t.Errorf("caller with detail: %s", resultText(t, res))
	}
}

// TestSingleItemPageTrimmed: a list page whose one item is over the cap
// leaves out fields inside it, itemFirst first and only as many as it must,
// keeps its scalars and limitations, fits, and with no next page names the
// detail tool in rest.
func TestSingleItemPageTrimmed(t *testing.T) {
	provider := func(i int) map[string]any {
		return map[string]any{
			"version":    fmt.Sprintf("1.%d.0", i),
			"guarantees": []any{map[string]any{"text": strings.Repeat("g", 1500)}},
			"parameters": []any{map[string]any{"path": "size", "allowed": []any{strings.Repeat("a", 900)}}},
			"snippet":    map[string]any{"yaml": "configurations: []"},
		}
	}
	h := func(context.Context, *mcpsdk.CallToolRequest, synthArgs) (*mcpsdk.CallToolResult, any, error) {
		r, err := jsonResult(map[string]any{
			"meta":  map[string]any{"asOf": "2026-11-20T09:40:00Z", "completeness": "complete"},
			"total": 1, "count": 1,
			"entities": []any{map[string]any{"kind": "offering", "key": "postgresql", "limitations": []any{strings.Repeat("l", 200)},
				"consumable": map[string]any{"providers": []any{provider(0), provider(1)}}}},
		})
		return r, nil, err
	}
	spec := pagedSpec[synthArgs]()
	spec.detail = func(item map[string]any) *restCall {
		return &restCall{Tool: "detail_tool", Arguments: map[string]any{"key": item["key"]}}
	}
	res, _, _ := budgeted("synth", h, spec)(context.Background(), nil, synthArgs{})
	text := contentText(res)
	var a struct {
		Entities []struct {
			Key         string `json:"key"`
			Limitations []any  `json:"limitations"`
			Consumable  struct {
				Providers []struct {
					Version    string           `json:"version"`
					Guarantees []any            `json:"guarantees"`
					Parameters []map[string]any `json:"parameters"`
					Snippet    map[string]any   `json:"snippet"`
				} `json:"providers"`
			} `json:"consumable"`
		} `json:"entities"`
		Capped capped `json:"capped"`
	}
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		t.Fatal(err)
	}
	if size := answerBytes(res); size > fleet.Budgets().Defaults.AnswerBytes {
		t.Fatalf("a one-item page answered %d bytes:\n%s", size, text)
	}
	e := a.Entities[0]
	p := e.Consumable.Providers
	if e.Key != "postgresql" || len(e.Limitations) != 1 || len(p) != 2 || p[1].Version != "1.1.0" || len(p[0].Guarantees) != 0 || p[0].Snippet["yaml"] == nil ||
		len(p[0].Parameters) != 1 || p[0].Parameters[0]["allowed"] == nil {
		t.Errorf("trimmed item %+v", e)
	}
	if a.Capped.Omitted["entities[].consumable.providers[].guarantees"] != 2 {
		t.Errorf("omitted %v", a.Capped.Omitted)
	}
	if r := a.Capped.Rest; r == nil || r.Tool != "detail_tool" || r.Arguments["key"] != "postgresql" {
		t.Errorf("rest %+v", r)
	}
}

// TestCappedNext: a capped answer with a rest call says in one sentence
// that more exists and how to get it; one with none says nothing (cold
// test r11 M14).
func TestCappedNext(t *testing.T) {
	for _, tc := range []struct {
		c    capped
		want string
	}{
		{capped{Cap: 8192, Rest: &restCall{Tool: "pacto_block_plan", Arguments: map[string]any{"detail": detailFull}}}, "left out what omitted lists: call rest, with detail full, for all of it"},
		{capped{Cap: 8192, Rest: &restCall{Arguments: map[string]any{"cursor": "c"}}}, "call rest for the next page"},
		{capped{Cap: 8192}, ""},
	} {
		c, want := tc.c, tc.want
		b, err := json.Marshal(c)
		var got struct{ Next string }
		if err != nil || json.Unmarshal(b, &got) != nil || !strings.Contains(got.Next, want) || (want == "") != (got.Next == "") {
			t.Errorf("%s: want %q", b, want)
		}
	}
}

// TestFitAnswerKeepsWarningsAndNext (cold test r14 C20, r18 R18-5): a
// capped plan leaves out the echoed change, then the declarations and
// files; every note and next step survives, so the CLI and MCP list the
// same notes.
func TestFitAnswerKeepsWarningsAndNext(t *testing.T) {
	big := strings.Repeat("x", 3000)
	ans := map[string]any{
		"kind": "service", "grade": "NON_BREAKING",
		"change":       map[string]any{"Edit": map[string]any{"Set": map[string]any{"add_configuration_refs": []any{big}}}},
		"declarations": big,
		"files":        []any{big},
		"notes": []any{
			map[string]any{"code": string(refusal.AllowedListUnchecked), "message": strings.Repeat("i", 900)},
			map[string]any{"code": string(refusal.CertificateNeverServed), "message": "the route's certificate is never served"},
		},
		"next": []any{map[string]any{"tool": "pacto_block_publish", "why": strings.Repeat("n", 600)}},
	}
	res, _ := jsonResult(ans)
	got, omitted := fitAnswer(res, 2500, "")
	m, _ := decodeAnswer(got)
	notes, _ := m["notes"].([]any)
	if len(notes) != 2 || notes[1].(map[string]any)["code"] != string(refusal.CertificateNeverServed) {
		t.Errorf("notes = %v", m["notes"])
	}
	if next, _ := m["next"].([]any); len(next) != 1 {
		t.Errorf("next = %v", m["next"])
	}
	for _, k := range []string{"change.Edit.Set.add_configuration_refs", "declarations", "files"} {
		if _, ok := omitted[k]; !ok {
			t.Errorf("omitted lacks %s: %v", k, omitted)
		}
	}
	if _, ok := omitted["notes"]; ok {
		t.Errorf("a note was left out: %v", omitted)
	}
	// A smaller answer gives up the echo alone.
	res, _ = jsonResult(map[string]any{"change": map[string]any{"x": []any{big}}, "declarations": strings.Repeat("d", 500), "notes": ans["notes"]})
	if _, omitted = fitAnswer(res, 5000, ""); len(omitted) != 1 || omitted["change.x"] == 0 {
		t.Errorf("omitted = %v", omitted)
	}
}

func m0(res *mcpsdk.CallToolResult) map[string]any { m, _ := decodeAnswer(res); return m }

// TestFitAnswerDropsNeverEmpties (cold test r17 C23): a capped plan never
// answers a part it left out as empty, which reads as "affects nobody" or
// "changes nothing": the part is absent and omitted names it; its impact is
// never left out.
func TestFitAnswerDropsNeverEmpties(t *testing.T) {
	big := strings.Repeat("x", 3000)
	ans := map[string]any{
		"kind":         "service",
		"impact":       []any{map[string]any{"service": "edge-gateway", "why": big}},
		"changes":      []any{map[string]any{"path": "configurations.web", "after": big}},
		"declarations": big,
		"change":       map[string]any{"kind": "service", "edit": map[string]any{"set": map[string]any{"add_configuration_refs": []any{big}}}},
	}
	res, _ := jsonResult(ans)
	got, omitted := fitAnswer(res, 3500, "")
	// an edit emptied by what was left out is absent too, never "set": {}
	if c, _ := m0(got)["change"].(map[string]any); c["edit"] != nil || c["kind"] != "service" || omitted["change.edit.set.add_configuration_refs"] == 0 {
		t.Fatalf("change = %v, omitted %v", c, omitted)
	}
	m, _ := decodeAnswer(got)
	if impact, _ := m["impact"].([]any); len(impact) != 1 {
		t.Fatalf("impact capped: %v", m["impact"])
	}
	for _, k := range []string{"changes", "declarations"} {
		if _, there := m[k]; there || omitted[k] == 0 {
			t.Errorf("%s answered %v, omitted %v", k, m[k], omitted)
		}
	}
}

// TestDropRank: the echoed change goes first, declarations and files next,
// notes last (a nested plan's too), the rest in between.
func TestDropRank(t *testing.T) {
	for path, want := range map[string]int{"change.set": 0, "declarations": 1, "files.a": 1, "notes": 3, "plans.0.notes": 3, "impact": 2} {
		if got := dropRank(path); got != want {
			t.Errorf("dropRank(%q) = %d, want %d", path, got, want)
		}
	}
}
