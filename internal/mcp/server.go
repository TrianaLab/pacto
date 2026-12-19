// Package mcp provides an MCP (Model Context Protocol) server that exposes
// Pacto contract operations as tools for AI agents.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// contractIntro opens every server's instructions: what Pacto and a contract are.
const contractIntro = "Pacto is the control plane for what agents and people change in your platform: every change goes through a contract and is planned and checked against who it affects before it applies. " +
	"It knows who owns what, who calls whom, what runs where and what a change breaks, and that operational context is what makes the checks possible. " +
	"See what runs: people and agents ask who owns a service, what it calls and what runs where, every answer says what is declared, observed or inferred, and what Pacto cannot observe is Unknown, never counted as fine. " +
	"Gate every change: each dependency records the version range it accepts, so pacto diff says whether a change is breaking and pacto impact names the consumers it breaks before it ships. " +
	"Deliver through Stages: opt-in promotion on top of the platform you run, or platform mode with Crossplane and Flux when you have none. " +
	"A contract (pacto.yaml) describes one cloud-native service: who owns it, what it offers, " +
	"which services it calls and which of their versions it accepts, its configuration, workload and state. " +
	"Delivery (a publish section, signing and Stages) is opt-in: a contract that only describes a service needs none of it. " +
	"When it is on, delivery promotes the versions the contract graph clears and gates each promotion within the approvals the team set. "

// schemaSentence describes pacto_schema, the one contract tool every server offers.
const schemaSentence = "Call pacto_schema for the JSON Schema, one part at a time by path, " +
	"and for how to describe an AI agent as a service. "

// stdioInstructions describe the contract-file and building-block tools a
// stdio server offers.
const stdioInstructions = contractIntro +
	"Use the contract-file tools on a local pacto.yaml: pacto_edit to change it and pacto_check to validate it and get suggestions. " +
	schemaSentence

// blockReadsSentence names the building-block reads every block mode serves.
const blockReadsSentence = "Use pacto_block_list, pacto_block_get, pacto_block_check and pacto_block_test to find, read, check and test building blocks. "

// blockSentence is what a server says of the block tools it serves: every
// block an agent writes, a new contract included, goes through them.
func blockSentence(b *BlockMode) string {
	switch {
	case b.Writes:
		return blockReadsSentence + "Use pacto_block_plan before any block write and pacto_block_publish to write the plan's draft: with kind service, " +
			"start scratch drafts a new contract (with a dir, read from an existing service folder as pacto init reads it), start workload " +
			"declares a running workload and accept takes the ranges a service accepts; with kind golden-path, start golden_path creates a " +
			"service from a golden path pacto fleet entities --template lists. " + plannedKinds(b)
	case b.Drafts:
		return blockReadsSentence + "pacto_block_plan plans every kind here as a draft a person publishes: with kind service, start scratch drafts a new " +
			"contract from a name and an owner, and edit set to contract fields (add_environments, add_configuration_refs and the rest the tool lists) " +
			"changes a published service; pacto_block_publish runs beside you, from pacto mcp --transport stdio. " + plannedKinds(b)
	case b.Plans:
		return blockReadsSentence + "pacto_block_plan with kind service and start scratch drafts a new contract from a name and an owner here; " +
			"every other plan and pacto_block_publish run beside you, from pacto mcp --transport stdio."
	}
	return blockReadsSentence + "Plan and publish blocks beside you with pacto_block_plan and pacto_block_publish, from pacto mcp --transport stdio."
}

// plannedKinds names every kind b's pacto_block_plan plans with its
// purpose, from the kind registry, so the instructions never drift from it.
func plannedKinds(b *BlockMode) string {
	return "The kinds it plans: " + kindsDoc(b) + "."
}

// remoteInstructions describe the contract tools an HTTP server offers: only
// pacto_schema (see Authoring.Remote).
const remoteInstructions = contractIntro + schemaSentence + remoteAuthoringSentence

// remoteAuthoringSentence says where the file tools run when this server does
// not offer them.
const remoteAuthoringSentence = "Over this HTTP server only pacto_schema is offered from the contract-file tools; " +
	"pacto_edit and pacto_check run beside the agent over stdio, from pacto mcp --transport stdio."

// baseFor is the instructions for the contract tools a server registers.
func baseFor(a Authoring) string {
	if a.Remote {
		return remoteInstructions
	}
	return stdioInstructions
}

// Validator runs the `pacto validate` path for the bundle in dir: lockfile
// verification, recursive policies[].ref resolution relative to dir, and every
// layer the CLI runs. The command layer supplies it (app.Service.ValidationReport)
// so this package depends on the validation result shape and never on OCI,
// Kubernetes or the app service.
//
// It is the whole validation path rather than a policy resolver because an
// agent looping until pacto_check says valid must stop on a contract `pacto
// validate` and CI also accept. A resolver alone left the lockfile unverified,
// so a drifted pacto.lock passed pacto_check and then failed CI.
type Validator func(ctx context.Context, dir string) (validation.Report, error)

// Authoring is what the authoring tools need from the command layer.
//
// A nil Validate is not a downgrade: Check falls back to local validation with
// no policy resolver, which fails a ref-based policy closed with
// POLICY_REF_UNRESOLVED, so the agent is told the contract cannot be confirmed
// valid rather than told it is.
//
// Remote is set when the server answers over HTTP. Then only pacto_schema
// registers: pacto_edit and pacto_check read and write this process's
// folders and follow refs with its registry credentials, which every
// remote caller would borrow.
type Authoring struct {
	Validate Validator
	Remote   bool
}

// newBareServer builds a server with no tools registered at all. A mode whose
// surface must stay read-only cannot go through newServer, because two of the
// authoring tools write to the filesystem; it still comes through here so every
// mode shares one implementation identity and one place options are set.
func newBareServer(version string, opts mcpsdk.ServerOptions) *mcpsdk.Server {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "pacto", Version: version}, &opts)
	server.AddReceivingMiddleware(argumentRefusals)
	registerRefusals(server)
	return server
}

// newServer builds a server with the given instructions and the authoring tools.
func newServer(version, instructions string, a Authoring, opts EditOptions) *mcpsdk.Server {
	server := newBareServer(version, mcpsdk.ServerOptions{Instructions: instructions})
	registerTools(server, a, opts)
	return server
}

// registerTools adds all Pacto tools to the MCP server.
//
// Every tool goes through addTool, the generic mcpsdk.AddTool rather than the
// raw Server.AddTool: the generic form validates the incoming arguments against the
// tool's declared schema before the handler runs and unmarshals them into a
// typed struct. The raw form does neither, so `{"max_depth":"3"}` used to decode
// to nothing and be read as the 0 that means "unlimited" — the caller asked to
// bound a traversal and got an unbounded one.
//
// opts is what the edit adds about who it affects and the steps after it.
func registerTools(server *mcpsdk.Server, a Authoring, opts EditOptions) {
	if !a.Remote {
		addTool(server, editTool(), editHandler(a.Validate, opts))
		addTool(server, checkTool(), checkHandler(a.Validate))
	}
	addTool(server, schemaTool(), budgeted("pacto_schema", schemaHandler(a.Remote), budgetSpec[schemaArgs]{}))
}

// jsonResult marshals v to JSON and returns it as a CallToolResult with text
// content and the same value as structured content: an object as it is,
// anything else as {"result": v}, as the tool's output schema declares.
func jsonResult(v any) (*mcpsdk.CallToolResult, error) {
	r, err := jsonText(v)
	if err != nil {
		return nil, err
	}
	data := json.RawMessage(r.Content[0].(*mcpsdk.TextContent).Text)
	if data[0] == '{' {
		r.StructuredContent = data
	} else {
		r.StructuredContent = map[string]any{"result": data}
	}
	return r, nil
}

// jsonText is v as compact JSON text content and nothing else: compact JSON
// costs an agent about a quarter fewer tokens than indented JSON.
func jsonText(v any) (*mcpsdk.CallToolResult, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshaling result: %w", err)
	}
	return textResult(string(data)), nil
}

// textResult returns a CallToolResult with plain text content.
func textResult(text string) *mcpsdk.CallToolResult {
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{
			&mcpsdk.TextContent{Text: text},
		},
	}
}

// refusalResult is a Pacto tool's answer to a refusal: an error result whose
// structured content is {"refusal": r} beside extra (the plan or result the
// tool still answers), whose first text block is r.Text() and whose further
// blocks are the text the tool answered before refusals were structured.
func refusalResult(r *refusal.Refusal, extra map[string]any, text ...string) *mcpsdk.CallToolResult {
	sc := maps.Clone(extra)
	if sc == nil {
		sc = map[string]any{}
	}
	sc["refusal"] = r
	res := textResult(r.Text())
	for _, t := range text {
		res.Content = append(res.Content, &mcpsdk.TextContent{Text: t})
	}
	res.IsError = true
	res.StructuredContent = sc
	return res
}

// refusedWith is r with v beside it as key, and before as the second text
// block: the JSON the tool answered before refusals were structured.
func refusedWith(r *refusal.Refusal, key string, v, before any) (*mcpsdk.CallToolResult, any, error) {
	text, err := jsonText(before)
	if err != nil {
		return nil, nil, err
	}
	return refusalResult(r, map[string]any{key: v}, contentText(text)), nil, nil
}

// hasRefusal reports whether a result's structured content carries a
// refusal, as refusalResult builds it.
// serveRemote serves every refusal of an HTTP server (servedRefusals) and,
// inside that, narrows a governed caller to the tools its grant lists.
func serveRemote(server *mcpsdk.Server, transport string, grant ToolGrant) {
	if transport == "http" {
		server.AddReceivingMiddleware(servedRefusals)
	}
	if grant != nil {
		server.AddReceivingMiddleware(grantedTools(grant))
	}
}

// servedRefusals answers every tool's refusal over HTTP served
// (refusal.Refusal.Served): a registry or cluster call's failure reads in
// fixed words, so a remote caller never learns what answered at an address
// this server dialed with its own credentials (sec-c p12 F4). Every handler
// runs on a remote context, so a reason or note it builds from such an
// error reads fixed words too (refusal.Cause). Over stdio the person beside
// the server reads the cause.
func servedRefusals(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
	return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
		res, err := next(refusal.Remote(ctx), method, req)
		out, ok := res.(*mcpsdk.CallToolResult)
		if !ok || out == nil {
			return res, err
		}
		if !hasRefusal(out) {
			return servedCauses(out), err
		}
		sc := out.StructuredContent.(map[string]any)
		if rs, ok := sc["refusals"].([]refusal.Refusal); ok {
			served := make([]refusal.Refusal, len(rs))
			for i, r := range rs {
				served[i] = r.Served()
			}
			sc["refusals"] = served
		}
		r, ok := sc["refusal"].(*refusal.Refusal)
		if !ok {
			return res, err
		}
		served := r.Served()
		was, now := r.Text(), served.Text()
		sc["refusal"] = &served
		for _, c := range out.Content {
			if t, ok := c.(*mcpsdk.TextContent); ok && t.Text == was {
				t.Text = now
			}
		}
		return out, err
	}
}

// servedCauses is a JSON tool answer with every gate verdict's cause in
// fixed words (refusal.HideCauses): the promoter persists a failed call's
// error there, in Stage and Operation status (sec-c p12 fixI).
func servedCauses(out *mcpsdk.CallToolResult) *mcpsdk.CallToolResult {
	if len(out.Content) != 1 {
		return out
	}
	t, ok := out.Content[0].(*mcpsdk.TextContent)
	if !ok || !json.Valid([]byte(t.Text)) {
		return out
	}
	hid := refusal.HideCauses(json.RawMessage(t.Text))
	if _, same := hid.(json.RawMessage); same {
		return out
	}
	hidden, _ := jsonResult(hid) // HideCauses decoded it from JSON
	// A copy keeps IsError and Meta as the handler set them.
	served := *out
	served.Content, served.StructuredContent = hidden.Content, hidden.StructuredContent
	return &served
}

func hasRefusal(res *mcpsdk.CallToolResult) bool {
	m, ok := res.StructuredContent.(map[string]any)
	_, has := m["refusal"]
	return ok && has
}

// contentText is the text of a result's content, its blocks on separate
// lines.
func contentText(res *mcpsdk.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if t, ok := c.(*mcpsdk.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// refusalsURI is the resource serving every refusal code's meaning.
const refusalsURI = "pacto://refusals"

// registerRefusals serves the refusal catalog's meanings once, as the
// resource every tool's output schema points at.
func registerRefusals(server *mcpsdk.Server) {
	server.AddResource(&mcpsdk.Resource{
		URI:      refusalsURI,
		Name:     "pacto_refusals",
		Title:    "Pacto refusal codes",
		MIMEType: catalogMIMEType,
		Description: "Every refusal code a Pacto tool answers (" + refusal.CatalogVersion + "): the check Pacto ran, " +
			"the next CLI step, the MCP tool to call and whether only a person clears it. Read-only.",
	}, func(_ context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, refusal.MeaningsDocument())
	})
}

// jsonField is one tool argument declared as a string holding JSON, paired with
// the typed destination it decodes into.
type jsonField struct {
	name string
	raw  string
	dst  any
}

// unmarshalFields decodes the supplied JSON-string arguments, skipping the ones
// that were not sent.
func unmarshalFields(fields []jsonField) error {
	for _, f := range fields {
		if f.raw == "" {
			continue
		}
		if err := json.Unmarshal([]byte(f.raw), f.dst); err != nil {
			return refusal.New(refusal.ArgumentInvalid, f.name, fmt.Sprintf("invalid %s JSON: %v", f.name, err))
		}
	}
	return nil
}
