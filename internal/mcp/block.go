package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// BlockMode serves the building-block tools over one kernel: the kind is
// data the kernel reads, so no tool here knows one kind from another.
type BlockMode struct {
	Kernel *block.Kernel
	// Writes registers pacto_block_plan and pacto_block_publish.
	Writes bool
	// Caller, when set, is ctx carrying what the kernel's planners read of
	// the caller for change c (its cluster client and signer); nil passes
	// ctx as it is.
	Caller func(ctx context.Context, c block.Change, a block.Approval) (context.Context, error)
}

// blockToolNames are the block tools a server with mode b registers.
func blockToolNames(b *BlockMode) []string {
	if b == nil {
		return nil
	}
	names := []string{"pacto_block_list", "pacto_block_get", "pacto_block_check", "pacto_block_test"}
	if b.Writes {
		names = append(names, "pacto_block_plan", "pacto_block_publish")
	}
	return names
}

// blockGetDetails are the views pacto_block_get answers besides its summary.
var blockGetDetails = []string{"schema", "input_schema", "setup", "code", "graph", "suite"}

// blockView is a block as the block tools answer it, the shape pacto block
// list and pacto block get print with -o json.
type blockView struct {
	Kind     block.Kind          `json:"kind"`
	Name     string              `json:"name"`
	Ref      string              `json:"ref"`
	Origin   block.Origin        `json:"origin,omitempty"`
	Signer   string              `json:"signer,omitempty"`
	Produces []block.Output      `json:"produces,omitempty"`
	Requires []block.Requirement `json:"requires,omitempty"`
	Setup    []string            `json:"setup,omitempty"`
}

func viewOfBlock(b block.Block) blockView {
	return blockView{Kind: b.Kind, Name: b.Name, Ref: b.Ref.String(), Origin: b.Provenance.Origin, Signer: b.Provenance.Signer,
		Produces: b.Produces, Requires: b.Requires}
}

type blockListArgs struct {
	Kind     string `json:"kind"`
	Registry string `json:"registry"`
	pageArgs
}

type blockGetArgs struct {
	Ref      string `json:"ref"`
	Detail   string `json:"detail"`
	Provider string `json:"provider"`
}

type blockCheckArgs struct {
	Ref          string                    `json:"ref"`
	Values       map[string]any            `json:"values"`
	Environments map[string]map[string]any `json:"environments"`
}

type blockRefArgs struct {
	Ref string `json:"ref"`
}

type blockAcceptArg struct {
	Field string `json:"field"`
	Range string `json:"range"`
}

type blockPlanArgs struct {
	Kind         string                    `json:"kind"`
	Name         string                    `json:"name"`
	Action       string                    `json:"action"`
	Registry     string                    `json:"registry"`
	Version      string                    `json:"version"`
	Owner        string                    `json:"owner"`
	Start        json.RawMessage           `json:"start"`
	Block        string                    `json:"block"`
	Values       map[string]any            `json:"values"`
	Environments map[string]map[string]any `json:"environments"`
	Accept       []blockAcceptArg          `json:"accept"`
	Overlay      map[string]any            `json:"overlay"`
	OnBehalfOf   string                    `json:"on_behalf_of"`
}

type blockPublishArgs struct {
	IntentDigest string `json:"intent_digest"`
	OnBehalfOf   string `json:"on_behalf_of"`
}

// blockStartArgs is pacto_block_plan's start: exactly one key, each the
// kernel's start of the same name.
type blockStartArgs struct {
	Scratch *struct {
		Dir string `json:"dir"`
	} `json:"scratch"`
	Workload   *string           `json:"workload"`
	Inferred   *string           `json:"inferred"`
	Wrap       *block.WrapSource `json:"wrap"`
	GoldenPath *string           `json:"golden_path"`
	Catalog    *string           `json:"catalog"`
	Import     *string           `json:"import"`
	External   *struct {
		Identity string `json:"identity"`
		Offering string `json:"offering"`
	} `json:"external"`
	UpgradeOrigin *struct {
		To string `json:"to"`
	} `json:"upgrade_origin"`
	Revision *struct {
		Digest string `json:"digest"`
	} `json:"revision"`
}

// blockStarts are the keys a start takes, as the tool documents them.
const blockStarts = "scratch {dir}, workload, inferred, wrap, golden_path, catalog, import, external {identity, offering}, upgrade_origin {to} or revision {digest}"

// startOf is the kernel start raw names: nil for none, a refusal for an
// unknown key or more than one start.
func startOf(raw json.RawMessage) (*block.Start, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var a blockStartArgs
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "start takes one of "+blockStarts+": "+err.Error())
	}
	ref := func(s *string) *block.Ref {
		if s == nil {
			return nil
		}
		r := block.ParseRef(*s)
		return &r
	}
	s := &block.Start{Workload: a.Workload, Wrap: a.Wrap, Inferred: ref(a.Inferred), GoldenPath: ref(a.GoldenPath), Catalog: ref(a.Catalog), Import: ref(a.Import)}
	if a.Scratch != nil {
		s.Scratch = &block.Scratch{Dir: a.Scratch.Dir}
	}
	if a.External != nil {
		s.External = &block.ExternalRef{Identity: a.External.Identity, Offering: a.External.Offering}
	}
	if a.UpgradeOrigin != nil {
		s.UpgradeOrigin = ref(&a.UpgradeOrigin.To)
	}
	if a.Revision != nil {
		s.Revision = &block.Ref{Digest: a.Revision.Digest}
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(raw, &keys) // it decoded above
	if len(keys) != 1 {
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "start names exactly one of "+blockStarts)
	}
	return s, nil
}

// change is the kernel change a names.
func (a blockPlanArgs) change() (block.Change, error) {
	c := block.Change{Kind: block.Kind(a.Kind), Name: a.Name, Registry: a.Registry, Version: a.Version, Owner: a.Owner,
		Action: block.Action(a.Action), OnBehalfOf: a.OnBehalfOf}
	start, err := startOf(a.Start)
	if err != nil {
		return c, err
	}
	c.Start = start
	if a.Values == nil && a.Environments == nil && a.Accept == nil && a.Overlay == nil && a.Block == "" {
		return c, nil
	}
	e := &block.Edit{Values: a.Values, Environments: a.Environments}
	for _, r := range a.Accept {
		e.Accept = append(e.Accept, block.AcceptRange{Field: r.Field, Range: r.Range})
	}
	if a.Overlay != nil {
		e.Overlay, _ = json.Marshal(a.Overlay) // a decoded JSON object always marshals
	}
	if a.Block != "" {
		r := block.ParseRef(a.Block)
		e.Block = &r
	}
	c.Edit = e
	return c, nil
}

// blockPlanView is a plan as pacto_block_plan answers it, the shape pacto
// block plan prints with -o json.
type blockPlanView struct {
	Kind         block.Kind        `json:"kind"`
	Name         string            `json:"name,omitempty"`
	Declarations string            `json:"declarations,omitempty"`
	Files        map[string]string `json:"files,omitempty"`
	NeedsPerson  []refusal.Code    `json:"needsPerson,omitempty"`
	IntentDigest string            `json:"intentDigest,omitempty"`
	Refusals     []refusal.Refusal `json:"refusals,omitempty"`
}

func viewOfPlan(p block.Plan) blockPlanView {
	v := blockPlanView{Kind: p.Kind, Name: p.Name, Declarations: string(p.Declarations), NeedsPerson: p.NeedsPerson, IntentDigest: p.IntentDigest, Refusals: p.Refusals}
	for name, data := range p.Files {
		if v.Files == nil {
			v.Files = map[string]string{}
		}
		v.Files[name] = string(data)
	}
	return v
}

// blockPlans are the plans pacto_block_plan answered, by caller and intent
// digest, so pacto_block_publish takes the digest alone.
// ponytail: the last maxBlockPlans plans in memory; a plan older than that,
// or from before a restart, is planned again.
type blockPlans struct {
	mu    sync.Mutex
	keys  []string
	plans map[string]block.Plan
}

const maxBlockPlans = 64

func (s *blockPlans) put(caller string, p block.Plan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := caller + "\x00" + p.IntentDigest
	if _, ok := s.plans[k]; !ok {
		s.keys = append(s.keys, k)
	}
	s.plans[k] = p
	if len(s.keys) > maxBlockPlans {
		delete(s.plans, s.keys[0])
		s.keys = s.keys[1:]
	}
}

func (s *blockPlans) get(caller, digest string) (block.Plan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[caller+"\x00"+digest]
	return p, ok
}

// registerBlockTools adds the block tools: the reads always, plan and
// publish when b writes.
func registerBlockTools(server *mcpsdk.Server, b *BlockMode, plans *blockPlans) {
	k := b.Kernel
	listTool := &mcpsdk.Tool{
		Name:        "pacto_block_list",
		Annotations: readOnly(true),
		Description: "List the building blocks a registry's organization index holds (services, offerings, golden paths and every kind " +
			"a story registers), one page at a time, in the index's order: pass a page's nextCursor as cursor with the same arguments for the next. A page reads the registry live, so it is never pinned: " +
			"pinned is false and a page can shift when the index changes. partial says why a page may miss blocks.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"kind":     {Type: "string", Description: "List only blocks of this kind"},
			"registry": {Type: "string", Description: "The registry whose organization index is listed, as host/path"},
		}), nil),
	}
	addTool(server, listTool, budgeted(listTool.Name, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a blockListArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockList(ctx, k, a)
	}, pagedSpec[blockListArgs]()))
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_get",
		Annotations: readOnly(true),
		Description: "Read one published block by its pinned reference: its kind, outputs, requirements and setup providers. " +
			"detail answers one view instead: schema (its closed parameters), input_schema (the JSON Schema of the values a consumer " +
			"sends, every sensitive value a Secret reference), setup (the providers, or with provider that provider's steps), " +
			"code (its declarations as published), graph (what it produces and requires) or suite (its own checks).",
		InputSchema: inputSchema(map[string]property{
			"ref":      {Type: "string", Description: "The block's reference, oci://repo:version@digest"},
			"detail":   {Type: "string", Enum: blockGetDetails, Description: "The one view to answer; the summary when absent"},
			"provider": {Type: "string", Description: "With detail setup: the provider whose setup steps to answer"},
		}, []string{"ref"}),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a blockGetArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockGet(ctx, k, a)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_check",
		Annotations: readOnly(true),
		Description: "Check the values a consumer gives a published block, once and per environment, against its closed parameters: " +
			"each mistake answers its own code at its field (values.<key> or environments[<env>].values.<key>) and the closest value " +
			"the block accepts. Writes nothing.",
		InputSchema: inputSchema(map[string]property{
			"ref":          {Type: "string", Description: "The block's reference, oci://repo:version@digest"},
			"values":       {Type: "object", Description: "The values set once, as one JSON object"},
			"environments": {Type: "object", Description: "Per environment, the values set there: {<environment>: {<key>: <value>}}"},
		}, []string{"ref"}),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a blockCheckArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockCheck(ctx, k, a)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_test",
		Annotations: readOnly(true),
		Description: "Run a published block's conformance suite: identity and signature, a closed and bounded parameter space, tiers, " +
			"defaults, sensitive values, outputs, requirements and composition. A check that does not run keeps the verdict incomplete, " +
			"never passed.",
		InputSchema: inputSchema(map[string]property{
			"ref": {Type: "string", Description: "The block's reference, oci://repo:version@digest"},
		}, []string{"ref"}),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a blockRefArgs) (*mcpsdk.CallToolResult, any, error) {
		rep := k.Test(ctx, block.ParseRef(a.Ref))
		r, err := jsonResult(rep)
		return r, nil, err
	})
	if b.Writes {
		registerBlockWrites(server, b, plans)
	}
}

// registerBlockWrites adds pacto_block_plan and pacto_block_publish.
func registerBlockWrites(server *mcpsdk.Server, b *BlockMode, plans *blockPlans) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_plan",
		Annotations: readOnly(true),
		Description: "Plan one change of a building block and write nothing: the exact declarations it would publish, the codes that need " +
			"a person and the intent digest pacto_block_publish takes. start says where a new draft comes from (" + blockStarts + "); " +
			"values, environments and accept edit a block, checked against the block they fill (block). action is edit (the default), " +
			"delete or retire. Values are typed JSON, never key=value.",
		InputSchema: inputSchema(map[string]property{
			"kind":         {Type: "string", Description: "The block's kind, such as service, offering or golden-path"},
			"name":         {Type: "string", Description: "The block's name"},
			"action":       {Type: "string", Enum: []string{string(block.ActionEdit), string(block.ActionDelete), string(block.ActionRetire)}, Description: "What the change does to the block"},
			"registry":     {Type: "string", Description: "The registry the block is published to, as host/path"},
			"version":      {Type: "string", Description: "The version a person publishes, MAJOR.MINOR.PATCH above the newest"},
			"owner":        {Type: "string", Description: "The team that owns the block"},
			"start":        {Type: "object", Description: "Where the draft starts, exactly one of " + blockStarts},
			"block":        {Type: "string", Description: "The reference of the block the values fill, oci://repo:version@digest"},
			"values":       {Type: "object", Description: "The values set once, as one JSON object"},
			"environments": {Type: "object", Description: "Per environment, the values set there: {<environment>: {<key>: <value>}}"},
			"accept":       {Type: "array", Items: "object", Description: "The dependency ranges accepted: [{field, range}]; an empty field accepts every proposed range"},
			"overlay":      {Type: "object", Description: "An overlay on the block's document"},
			"on_behalf_of": {Type: "string", Description: "The person you act for (asserted, never verified)"},
		}, []string{"kind"}),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockPlanArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockPlan(ctx, req, b, plans, a)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_publish",
		Annotations: writes(false, false, true),
		Description: "Publish the plan pacto_block_plan answered, by its intent digest. Every MCP caller is an agent, so it writes a draft " +
			"a person accepts, on behalf of the person you name. A plan holding codes that need a person writes nothing: the answer is " +
			"the decision to prepare for that person.",
		InputSchema: inputSchema(map[string]property{
			"intent_digest": {Type: "string", Description: "The intentDigest of the plan you reviewed"},
			"on_behalf_of":  {Type: "string", Description: "The person you act for (asserted, never verified)"},
		}, []string{"intent_digest"}),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockPublishArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockPublish(ctx, req, b, plans, a)
	})
}

// blockList is one page of the registry's blocks; its cursor carries the
// kernel's own position in the listing and the digest of the arguments.
// ponytail: the position rides in the cursor's snapshot field, since a live
// listing pins no snapshot.
func blockList(ctx context.Context, k *block.Kernel, a blockListArgs) (*mcpsdk.CallToolResult, any, error) {
	digest := fleet.QueryDigest(a)
	q := block.ListQuery{Kind: block.Kind(a.Kind), Registry: a.Registry}
	var err error
	if q.Limit, err = fleet.PageSize(a.PageSize); err != nil {
		return nil, nil, err
	}
	if a.Cursor != "" {
		if q.Cursor, err = fleet.CursorSnapshot(a.Cursor); err == nil {
			_, err = fleet.DecodeCursor(a.Cursor, q.Cursor, digest)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	page, err := k.List(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	out := struct {
		Blocks     []blockView `json:"blocks"`
		NextCursor string      `json:"nextCursor,omitempty"`
		Partial    string      `json:"partial,omitempty"`
		Pinned     bool        `json:"pinned"`
		// Total is null: a live index says no total. Its presence makes the
		// answer a list page budgeted can shrink.
		Total *int `json:"total"`
	}{Blocks: []blockView{}, Partial: page.Partial}
	for _, b := range page.Blocks {
		out.Blocks = append(out.Blocks, viewOfBlock(b))
	}
	if page.Next != "" {
		out.NextCursor = fleet.EncodeCursor(page.Next, 0, digest)
	}
	r, err := jsonResult(out)
	return r, nil, err
}

// blockGet is the block a.ref pins, as its summary or the one view detail
// names.
func blockGet(ctx context.Context, k *block.Kernel, a blockGetArgs) (*mcpsdk.CallToolResult, any, error) {
	b, idx, err := k.Get(ctx, block.ParseRef(a.Ref))
	if err != nil {
		return nil, nil, err
	}
	ref := b.Ref.String()
	var out any
	switch a.Detail {
	case "schema":
		out = map[string]any{"ref": ref, "schema": b.Params}
	case "input_schema":
		out = map[string]any{"ref": ref, "inputSchema": json.RawMessage(block.InputSchema(b))}
	case "setup":
		out, err = blockSetup(b, idx, a.Provider)
	case "code":
		out = map[string]any{"ref": ref, "declarations": string(b.Files["pacto.yaml"])}
	case "graph":
		out = map[string]any{"ref": ref, "produces": b.Produces, "requires": b.Requires}
	case "suite":
		out = map[string]any{"ref": ref, "suite": b.Suite}
	default:
		v := viewOfBlock(b)
		v.Setup = idx.Providers
		out = v
	}
	if err != nil {
		return nil, nil, err
	}
	r, err := jsonResult(out)
	return r, nil, err
}

// blockSetup is a block's setup providers, or with provider that
// provider's steps.
func blockSetup(b block.Block, idx block.SetupIndex, provider string) (any, error) {
	if provider == "" {
		return map[string]any{"ref": b.Ref.String(), "providers": idx.Providers}, nil
	}
	if !slices.Contains(idx.Providers, provider) {
		return nil, refusal.New(refusal.ArgumentInvalid, "provider", "the block has no setup steps for "+provider+"; it has them for: "+strings.Join(idx.Providers, ", "))
	}
	return map[string]any{"ref": b.Ref.String(), "provider": provider, "steps": string(b.Files["docs/setup/"+provider+".md"])}, nil
}

// blockCheck is block.Check over the values a gives the block a.ref pins.
func blockCheck(ctx context.Context, k *block.Kernel, a blockCheckArgs) (*mcpsdk.CallToolResult, any, error) {
	refused := k.CheckValues(ctx, block.ParseRef(a.Ref), a.Values, a.Environments)
	if len(refused) > 0 {
		return refusalResult(&refused[0], map[string]any{"refusals": refused}), nil, nil
	}
	r, err := jsonResult(map[string]any{"ref": a.Ref, "refusals": []refusal.Refusal{}})
	return r, nil, err
}

// blockPlan plans a's change through the kernel and keeps the plan for
// pacto_block_publish.
func blockPlan(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, plans *blockPlans, a blockPlanArgs) (*mcpsdk.CallToolResult, any, error) {
	c, err := a.change()
	if err != nil {
		return nil, nil, err
	}
	if ctx, err = b.withCaller(ctx, c, block.Approval{}); err != nil {
		return nil, nil, err
	}
	p, err := b.Kernel.PlanChange(ctx, c)
	view := viewOfPlan(p)
	if err != nil {
		r, ok := refusal.As(err)
		if !ok {
			return nil, nil, err
		}
		data, _ := json.Marshal(view) // a plan view always marshals
		var extra map[string]any
		_ = json.Unmarshal(data, &extra)
		return refusalResult(r, extra), nil, nil
	}
	if p.IntentDigest != "" {
		user, _ := callerOf(ctx, req)
		plans.put(user, p)
	}
	res, err := jsonResult(view)
	return res, nil, err
}

// blockPublish writes, as a draft for a.on_behalf_of, the plan the caller
// planned under a.intent_digest; a plan that needs a person writes nothing
// and answers the decision to prepare.
func blockPublish(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, plans *blockPlans, a blockPublishArgs) (*mcpsdk.CallToolResult, any, error) {
	user, _ := callerOf(ctx, req)
	p, ok := plans.get(user, a.IntentDigest)
	switch {
	case !ok:
		return nil, nil, refusal.New(refusal.IntentRequired, "intent_digest", "no plan of yours has this intent digest here: plan the change with pacto_block_plan and pass its intentDigest")
	case len(p.NeedsPerson) > 0:
		r, err := jsonResult(map[string]any{"written": false, "needsPerson": p.NeedsPerson, "prepareDecision": prepareDecision(p)})
		return r, nil, err
	case a.OnBehalfOf == "":
		return refusalResult(onBehalfOfRequired(), nil), nil, nil
	}
	approval := block.Approval{Agent: true, OnBehalfOf: a.OnBehalfOf}
	ctx, err := b.withCaller(ctx, p.Change, approval)
	if err != nil {
		return nil, nil, err
	}
	ref, err := b.Kernel.Publish(ctx, p, approval)
	if err != nil {
		return nil, nil, err
	}
	r, err := jsonResult(map[string]any{"written": true, "draft": true, "ref": "oci://" + ref.String(), "onBehalfOf": a.OnBehalfOf})
	return r, nil, err
}

// prepareDecision is the text an agent hands the person a plan needs: what
// the change is, the codes that need them and the command they run. It
// never performs the step.
func prepareDecision(p block.Plan) string {
	codes := make([]string, len(p.NeedsPerson))
	for i, c := range p.NeedsPerson {
		codes[i] = string(c)
	}
	return "Prepare this decision for a person; do not perform it. The " + string(p.Kind) + " change " + p.Name + " (intent " + p.IntentDigest +
		") needs a person for: " + strings.Join(codes, ", ") + ". Show them the plan's declarations and ask them to run " +
		"pacto block publish " + string(p.Kind) + "/" + p.Name + " with the plan's arguments and --intent " + p.IntentDigest + "."
}

// withCaller is ctx with what the planners read of the caller for c.
func (b *BlockMode) withCaller(ctx context.Context, c block.Change, a block.Approval) (context.Context, error) {
	if b.Caller == nil {
		return ctx, nil
	}
	return b.Caller(ctx, c, a)
}
