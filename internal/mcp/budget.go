package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// detailFull is the detail value that raises a read's cap.
const detailFull = "full"

// detailProp is the schema property of a budgeted read's detail argument.
func detailProp() property {
	d := fleet.Budgets().Defaults
	return property{Type: "string", Enum: []string{"summary", detailFull}, Description: fmt.Sprintf(
		"summary (the default) answers within %s; full raises the cap to %s and a list still pages. "+
			"An answer over its cap says so in capped: omitted counts what it left out and rest is the call that returns more", words.Count(d.AnswerBytes, "byte", "bytes"), words.Count(d.FullAnswerBytes, "byte", "bytes"))}
}

// withDetail adds the detail property to a tool's input schema built by
// inputSchema.
func withDetail(t *mcpsdk.Tool) {
	props := t.InputSchema.(map[string]any)["properties"].(map[string]any)
	maps.Copy(props, inputSchema(map[string]property{"detail": detailProp()}, nil)["properties"].(map[string]any))
}

// budgetSpec says how budgeted pages one list tool: page is the same call
// at page size n; detail, when set, is the call that answers one item of
// the page whole. The zero spec is a tool that answers no list.
type budgetSpec[A any] struct {
	page   func(a A, n int) A
	detail func(item map[string]any) *restCall
}

// pagedSpec is the spec of a list tool whose arguments embed pageArgs.
func pagedSpec[A any, P interface {
	*A
	paging() *pageArgs
}]() budgetSpec[A] {
	return budgetSpec[A]{page: func(a A, n int) A {
		P(&a).paging().PageSize = n
		return a
	}}
}

// capped is what an answer over its cap says: its full size, the cap, what
// it left out (each path with the items or keys it held) and, when one
// exists, the call that returns more.
type capped struct {
	Bytes   int            `json:"bytes"`
	Cap     int            `json:"cap"`
	Omitted map[string]int `json:"omitted,omitempty"`
	Rest    *restCall      `json:"rest,omitempty"`
}

// MarshalJSON is c with next, the plain sentence every capped answer that
// has a rest call carries, so a reader never has to infer that more exists
// or how to get it (cold test r11 M14).
func (c capped) MarshalJSON() ([]byte, error) {
	type plain capped
	v := struct {
		plain
		Next string `json:"next,omitempty"`
	}{plain: plain(c)}
	if c.Rest != nil {
		v.Next = fmt.Sprintf("this answer stopped at %s: call rest for the next page", words.Count(c.Cap, "byte", "bytes"))
		if c.Rest.Arguments["detail"] == detailFull {
			v.Next = fmt.Sprintf("this answer stopped at %s and left out what omitted lists: call rest, with detail full, for all of it", words.Count(c.Cap, "byte", "bytes"))
		}
	}
	return json.Marshal(v)
}

// restCall is the call that returns what a capped answer left out.
type restCall struct {
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
}

// sdkWire is what the SDK adds to a result a handler returns before it
// sends it: _meta naming the server (its version taken at 32 bytes) and the
// result type.
var sdkWire = len(`"_meta":{"io.modelcontextprotocol/serverInfo":{"name":"pacto","version":""}},`) + 32 + len(`,"resultType":"complete"`)

// answerBytes is the size of res on the wire: the encoded CallToolResult,
// text plus structured content, with what the SDK adds to a result a
// handler returns (one a client received carries it already).
func answerBytes(res *mcpsdk.CallToolResult) int {
	b, _ := json.Marshal(res) //nolint:errchkjson // a result a handler built always encodes
	if res.Meta == nil {
		return len(b) + sdkWire
	}
	return len(b)
}

// callArgs are the arguments a call was made with, as JSON values: none
// (absent or null) is an empty map.
func callArgs(req *mcpsdk.CallToolRequest) map[string]any {
	var args map[string]any
	if req != nil && req.Params != nil {
		_ = json.Unmarshal(req.Params.Arguments, &args)
	}
	if args == nil {
		args = map[string]any{}
	}
	return args
}

// budgeted is h answering within the read's cap from the budget table:
// 8192 bytes, or 65536 with detail full, measured on the encoded result
// (text plus structured content). An answer over the cap leaves out its
// largest parts first (fitAnswer; meta's own fields and a list's page are
// kept) and a list is read again at a page size that fits; capped then says
// how large the answer was, what it left out and the call that returns
// more: a list's next page by cursor, else the detail tool of the one item
// it trimmed, else detail full. No answer is cut without capped saying so;
// an answer that cannot fit says so too.
func budgeted[A any](name string, h mcpsdk.ToolHandlerFor[A, any], spec budgetSpec[A]) mcpsdk.ToolHandlerFor[A, any] {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest, a A) (*mcpsdk.CallToolResult, any, error) {
		res, out, err := h(ctx, req, a)
		if err != nil || res == nil || res.IsError {
			return res, out, err
		}
		if res.StructuredContent == nil {
			res.StructuredContent = structuredOf(contentText(res))
		}
		args := callArgs(req)
		limit := fleet.Budgets().Defaults.AnswerBytes
		if args["detail"] == detailFull {
			limit = fleet.Budgets().Defaults.FullAnswerBytes
		}
		size := answerBytes(res)
		if size <= limit {
			return res, out, nil
		}
		c := capped{Bytes: size, Cap: limit}
		page := ""
		if spec.page != nil {
			page, _, _ = pageOf(res)
		}
		res, c.Omitted = fitAnswer(res, limit, page)
		if page != "" {
			res, c.Omitted, c.Rest = fitPage(ctx, req, a, h, spec, limit, res, c.Omitted)
		}
		if c.Rest == nil {
			c.Rest = restAfter(spec, args, res, page, c.Omitted)
		}
		if c.Rest != nil && c.Rest.Tool == "" {
			c.Rest.Tool = name
		}
		return withKey(res, "capped", c), out, nil
	}
}

// restAfter is the call that returns what an answer with no next page left
// out: the detail tool of the one list item it trimmed inside, else the same
// call with detail full; none once the call is full.
func restAfter[A any](spec budgetSpec[A], args map[string]any, res *mcpsdk.CallToolResult, page string, omitted map[string]int) *restCall {
	if spec.detail != nil {
		if item := trimmedItem(res, page, omitted); item != nil {
			if r := spec.detail(item); r != nil {
				return r
			}
		}
	}
	if args["detail"] != detailFull {
		return rest(args, map[string]any{"detail": detailFull})
	}
	return nil
}

// fitPage reads a list again at the page size its fitted answer says fits
// within limit, smaller on each read, until it fits or holds one item (a
// read that holds none is never kept), and
// returns it with what it left out and the call that continues the list
// from its nextCursor. A read the smaller page refuses keeps the answer it
// has, still with the call that continues it.
func fitPage[A any](ctx context.Context, req *mcpsdk.CallToolRequest, a A, h mcpsdk.ToolHandlerFor[A, any], spec budgetSpec[A], limit int, res *mcpsdk.CallToolResult, omitted map[string]int) (*mcpsdk.CallToolResult, map[string]int, *restCall) {
	target := limit - cappedReserve(omitted)
	for answerBytes(res) > target {
		page, items, perItem := pageOf(res)
		if items <= 1 {
			break
		}
		n := min(items-1, max(1, items-(answerBytes(res)-target+perItem-1)/perItem))
		again, _, err := h(ctx, req, spec.page(a, n))
		if err != nil || again == nil || again.IsError {
			break
		}
		if _, got, _ := pageOf(again); got >= items || got == 0 {
			// The page did not shrink, so reading it again never fits; or
			// it lost every item (a page of hidden blocks): the answer keeps
			// the items it has, and its cursor still continues the list.
			break
		}
		res, omitted = fitAnswer(again, limit, page)
	}
	var next struct {
		NextCursor string `json:"nextCursor"`
	}
	_ = json.Unmarshal([]byte(contentText(res)), &next)
	if next.NextCursor == "" {
		return res, omitted, nil
	}
	args := callArgs(req)
	delete(args, "offset")
	delete(args, "limit")
	set := map[string]any{"cursor": next.NextCursor}
	if _, items, _ := pageOf(res); items > 0 {
		set["page_size"] = items
	}
	return res, omitted, rest(args, set)
}

// pageOf is a list answer's page: the key of the top-level array that
// holds its count items (the largest top-level array when it says no
// count), how many items it holds and the bytes each costs on the wire, in
// its text and its structured content. An answer that says no total (nor
// totalKnown), at the top or in its page, is no list page: key "".
func pageOf(res *mcpsdk.CallToolResult) (key string, items, perItem int) {
	var m map[string]json.RawMessage
	_ = json.Unmarshal([]byte(contentText(res)), &m)
	var page struct {
		Total *int `json:"total"`
	}
	_ = json.Unmarshal(m["page"], &page) // a delivery list says its total in page
	_, total := m["total"]
	_, known := m["totalKnown"] // a live list says whether it knows a total, never a null one
	if !total && !known && page.Total == nil {
		return "", 0, 0
	}
	count := -1
	_ = json.Unmarshal(m["count"], &count)
	keys := slices.Sorted(maps.Keys(m))
	if _, ok := m["items"]; ok && count < 0 {
		// A list that says no count pages its items: a larger array beside
		// them (pacto_fleet_status's providers) is no page.
		keys = []string{"items"}
	}
	size := 0
	for _, k := range keys {
		var arr []json.RawMessage
		if json.Unmarshal(m[k], &arr) != nil || (count >= 0 && len(arr) != count) || len(m[k]) <= size {
			continue
		}
		key, items, size = k, len(arr), len(m[k])
	}
	if items == 0 {
		return key, 0, 0
	}
	// The page's share of the wire: the text is escaped once more as a
	// string, so each item costs more than twice its JSON.
	return key, items, answerBytes(res) * size / len(contentText(res)) / items
}

// rest is the call with args and the values of set.
func rest(args, set map[string]any) *restCall {
	maps.Copy(args, set)
	return &restCall{Arguments: args}
}

// withKey is res with key set to v in its JSON object answer, as text and
// structured content. An answer that is no JSON object stays as it is.
func withKey(res *mcpsdk.CallToolResult, key string, v any) *mcpsdk.CallToolResult {
	m, ok := decodeAnswer(res)
	if !ok {
		return res
	}
	m[key] = v
	r, _ := jsonResult(m) //nolint:errcheck // decoded JSON always re-encodes
	return r
}

// decodeAnswer is res's JSON object answer, numbers kept exact.
func decodeAnswer(res *mcpsdk.CallToolResult) (map[string]any, bool) {
	dec := json.NewDecoder(strings.NewReader(contentText(res)))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

// cappedReserve is the room on the wire an answer keeps for capped itself,
// twice (text and structured content): its sizes, a rest call with a cursor
// and each omitted path.
func cappedReserve(omitted map[string]int) int {
	return 2 * (576 + 64*len(omitted))
}

// fitAnswer is res with its largest parts left out, largest first, until it
// fits within limit with room for capped: an object field holding an array
// or an object is dropped, never answered empty, which reads as none (cold
// test r17 C23), and omitted names it with the items or keys it held. A
// plan's impact is never left out: who a change reaches always answers. The
// top-level objects (meta, the entity asked for) keep
// their scalar fields, so asOf, completeness and identity always answer;
// every limitations list is kept whole, so what the view hid or could not
// read always answers too; in a list the page array is kept; an overview's
// firstRisks (at most three items a line) is kept whole, as its tool promises.
func fitAnswer(res *mcpsdk.CallToolResult, limit int, page string) (*mcpsdk.CallToolResult, map[string]int) {
	m, ok := decodeAnswer(res)
	if !ok {
		return res, nil
	}
	var parts []answerPart
	textSize := sizeOf(m, "", &parts)
	envelope := answerBytes(res) - 2*textSize
	parts = slices.DeleteFunc(parts, func(p answerPart) bool { return alwaysKept(p, page) })
	parts = append(keepNotes(parts), declarationsPart(m)...)
	slices.SortFunc(parts, func(x, y answerPart) int {
		return cmp.Or(cmp.Compare(dropRank(x.path), dropRank(y.path)), cmp.Compare(y.size, x.size), strings.Compare(x.path, y.path))
	})
	omitted := map[string]int{}
	// The first pass leaves a part in whose own part holds most of it (a
	// list's items under its total), so the total stays; the second leaves
	// out whatever it still must.
	for pass := range 2 {
		for _, p := range parts {
			if envelope+2*textSize+cappedReserve(omitted) <= limit {
				break
			}
			if _, done := omitted[p.path]; done || emptiedAbove(p.path, omitted) || (pass == 0 && mostlyInside(p, parts)) {
				continue
			}
			omitted[p.path] = p.empty()
			textSize = sizeOf(m, "", nil) // a part may keep some of itself (the warnings of notes)
		}
	}
	fitItem(m, page, page+"[]", limit, omitted)
	if len(omitted) == 0 {
		return res, nil
	}
	pruneEmptied(m, "", omitted)
	r, _ := jsonResult(m) //nolint:errcheck // decoded JSON always re-encodes
	return r, omitted
}

// alwaysKept reports whether fitAnswer never leaves p out: the page array,
// the next steps, a plan's impact, every limitations list, an overview's
// firstRisks, the answer's facts (pkg/facts: the one source of the figures
// it serves, such as an overview's services; their rows may still go) and
// the scalar fields of a top-level object.
func alwaysKept(p answerPart, page string) bool {
	top := !strings.Contains(p.path, ".")
	return p.path == page || p.path == "next" || p.path == "impact" || p.path == "facts" || strings.HasSuffix(p.path, "limitations") || strings.HasPrefix(p.path, "firstRisks.") || (top && !p.isArray)
}

// pruneEmptied drops from m, the object at path, each object that holds
// nothing left once fitAnswer dropped what omitted names under it, so a
// capped answer never reads "set": {} as an empty edit (cold test r17
// C23); the parts omitted names still say what it held.
func pruneEmptied(m map[string]any, path string, omitted map[string]int) {
	for k, child := range m {
		sub, ok := child.(map[string]any)
		if !ok {
			continue
		}
		p := strings.TrimPrefix(path+"."+k, ".")
		pruneEmptied(sub, p, omitted)
		if len(sub) == 0 && slices.ContainsFunc(slices.Collect(maps.Keys(omitted)), func(o string) bool { return strings.HasPrefix(o, p+".") }) {
			delete(m, k)
		}
	}
}

// dropRank is when fitAnswer leaves out the part at path (cold test r14
// C20): the echoed input first, then the declarations and files a person
// reads in full with detail full, then the rest largest first. The notes
// (keepNotes) and the next steps are never left out.
func dropRank(path string) int {
	if strings.HasSuffix(path, ".notes") {
		return 3 // a nested plan's notes go last, as the plan's own never go (keepNotes)
	}
	switch top, _, _ := strings.Cut(path, "."); top {
	case "change":
		return 0
	case "declarations", "files":
		return 1
	case "notes":
		return 3
	}
	return 2
}

// keepNotes is parts without the top-level notes part: a note is the same
// on every surface, so the CLI and pacto_block_plan list the same notes for
// the same plan however large the answer (cold test r18 R18-5); the budget
// leaves out other parts first.
func keepNotes(parts []answerPart) []answerPart {
	return slices.DeleteFunc(parts, func(p answerPart) bool { return p.path == "notes" })
}

// declarationsPart is the top-level declarations string of m as a part
// fitAnswer may leave out, none when m holds no such string.
func declarationsPart(m map[string]any) []answerPart {
	d, ok := m["declarations"].(string)
	if !ok || d == "" {
		return nil
	}
	return []answerPart{{path: "declarations", size: scalarSize(d), empty: func() int { delete(m, "declarations"); return 1 }}}
}

// The order fitItem leaves out the fields of the one item of a list page
// that still does not fit: the fields named in itemFirst wherever they sit in
// the item, in that order; then every other field that holds no other; then
// the fields named in itemLast, in that order; then the rest. Deepest first,
// then largest first, within each. The item's scalars (its kind and key among
// them) and its limitations always answer, and capped.rest names the detail
// tool that answers the item whole.
var (
	itemFirst = []string{"guarantees", "schemaPaths", "allowed", "exposeUI", "enum"}
	itemLast  = []string{"parameters", "classes", "snippet"}
)

// itemRank is where part p of an item stands in the order fitItem leaves
// parts out, among parts.
func itemRank(p answerPart, parts []answerPart) int {
	name := p.path[strings.LastIndex(p.path, ".")+1:]
	if i := slices.Index(itemFirst, name); i >= 0 {
		return i
	}
	if i := slices.Index(itemLast, name); i >= 0 {
		return len(itemFirst) + 1 + i
	}
	if !slices.ContainsFunc(parts, func(q answerPart) bool {
		return strings.HasPrefix(q.path, p.path+".") || strings.HasPrefix(q.path, p.path+"[]")
	}) {
		return len(itemFirst)
	}
	return len(itemFirst) + 1 + len(itemLast)
}

// itemRest stands in for the rest call while fitItem measures an answer:
// as long as any rest budgeted names.
var itemRest = &restCall{Tool: strings.Repeat("x", 32), Arguments: map[string]any{
	"cursor": strings.Repeat("x", 128), "key": strings.Repeat("x", 128), "kind": "offering", "page_size": 500, "detail": detailFull}}

// fitItem leaves out fields inside the one item of m's page, a list's page
// array whose items sit at path, in the order itemRank gives until the
// answer, with its capped, fits within limit, measured on the wire as each
// field goes. omitted names each path (array items as []) with the items or
// keys it held, summed over the items of an array. A page of more items is
// left as it is.
func fitItem(m map[string]any, page, path string, limit int, omitted map[string]int) {
	items, _ := m[page].([]any)
	if len(items) != 1 {
		return
	}
	measure := func() int {
		r, _ := jsonResult(m) //nolint:errcheck // decoded JSON always re-encodes
		return answerBytes(withKey(r, "capped", capped{Bytes: 10 * limit, Cap: limit, Omitted: omitted, Rest: itemRest}))
	}
	size := measure()
	if size <= limit {
		return
	}
	var parts []answerPart
	itemParts(items[0], path, &parts)
	parts = slices.DeleteFunc(parts, func(p answerPart) bool { return strings.HasSuffix(p.path, "limitations") })
	ranks := make(map[string]int, len(parts))
	for _, p := range parts {
		ranks[p.path] = itemRank(p, parts)
	}
	slices.SortStableFunc(parts, func(x, y answerPart) int {
		return cmp.Or(cmp.Compare(ranks[x.path], ranks[y.path]), cmp.Compare(strings.Count(y.path, "."), strings.Count(x.path, ".")),
			cmp.Compare(y.size, x.size), strings.Compare(x.path, y.path))
	})
	// Each JSON byte costs about wire bytes on the wire (twice, escaped in the
	// text): the answer is estimated as fields go and measured again only
	// when the estimate fits, so a large item is not encoded once per field.
	wire := float64(size) / float64(sizeOf(m, "", nil))
	for _, p := range parts {
		if emptiedAbove(strings.ReplaceAll(p.path, "[]", ""), stripItems(omitted)) {
			continue
		}
		cost := sizeOf(p.value, "", nil) - 2
		if _, ok := omitted[p.path]; !ok {
			cost -= len(p.path) + 8 // the omitted entry it adds
		}
		omitted[p.path] += p.empty()
		if size -= int(float64(cost) * wire); size <= limit {
			if size = measure(); size <= limit {
				return
			}
		}
	}
}

// stripItems is omitted with [] taken out of its paths, so emptiedAbove
// reads an array item's fields as inside the array.
func stripItems(omitted map[string]int) map[string]int {
	out := make(map[string]int, len(omitted))
	for p, n := range omitted {
		out[strings.ReplaceAll(p, "[]", "")] = n
	}
	return out
}

// itemParts appends to parts every object field under v, at any depth and
// inside arrays too, that holds an array or an object.
func itemParts(v any, path string, parts *[]answerPart) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			p := path + "." + k
			switch c := child.(type) {
			case map[string]any:
				*parts = append(*parts, answerPart{path: p, size: sizeOf(c, "", nil), value: c, empty: func() int { delete(v, k); return len(c) }})
			case []any:
				*parts = append(*parts, answerPart{path: p, size: sizeOf(c, "", nil), value: c, isArray: true, empty: func() int { delete(v, k); return len(c) }})
			}
			itemParts(child, p, parts)
		}
	case []any:
		for _, c := range v {
			itemParts(c, path+"[]", parts)
		}
	}
}

// trimmedItem is the one item of res's page when fitItem left out fields
// inside it; nil otherwise.
func trimmedItem(res *mcpsdk.CallToolResult, page string, omitted map[string]int) map[string]any {
	trimmed := false
	for p := range omitted {
		trimmed = trimmed || strings.HasPrefix(p, page+"[].")
	}
	m, ok := decodeAnswer(res)
	if !trimmed || !ok {
		return nil
	}
	items, _ := m[page].([]any)
	if len(items) != 1 {
		return nil
	}
	item, _ := items[0].(map[string]any)
	return item
}

// mostlyInside reports whether one part inside p holds more than half of it.
func mostlyInside(p answerPart, parts []answerPart) bool {
	return slices.ContainsFunc(parts, func(q answerPart) bool {
		return strings.HasPrefix(q.path, p.path+".") && 2*q.size > p.size
	})
}

// emptiedAbove reports whether path lies inside a part already left out.
func emptiedAbove(path string, omitted map[string]int) bool {
	for p := range omitted {
		if strings.HasPrefix(path, p+".") {
			return true
		}
	}
	return false
}

// answerPart is one object field of an answer that holds an array or an
// object: its dotted path, its encoded size and how to answer it empty
// (returning the items or keys it held).
type answerPart struct {
	path    string
	size    int
	isArray bool
	value   any
	empty   func() int
}

// sizeOf is v's compact JSON size; it appends to parts every object field
// under path that holds an array or an object. Array items are never parts:
// an array is left out whole.
func sizeOf(v any, path string, parts *[]answerPart) int {
	switch v := v.(type) {
	case map[string]any:
		size := 1 + max(len(v)-1, 0) + 1
		for k, child := range v {
			p := strings.TrimPrefix(path+"."+k, ".")
			cs := sizeOf(child, p, parts)
			size += scalarSize(k) + 1 + cs
			if parts == nil {
				continue
			}
			switch c := child.(type) {
			case map[string]any:
				*parts = append(*parts, answerPart{path: p, size: cs, empty: func() int { delete(v, k); return len(c) }})
			case []any:
				*parts = append(*parts, answerPart{path: p, size: cs, isArray: true, empty: func() int { delete(v, k); return len(c) }})
			}
		}
		return size
	case []any:
		size := 1 + max(len(v)-1, 0) + 1
		for _, child := range v {
			size += sizeOf(child, path+"[]", nil)
		}
		return size
	default:
		return scalarSize(v)
	}
}

// scalarSize is the compact JSON size of a scalar.
func scalarSize(v any) int {
	var b bytes.Buffer
	_ = json.NewEncoder(&b).Encode(v) //nolint:errchkjson // a decoded scalar always encodes
	return b.Len() - 1
}
