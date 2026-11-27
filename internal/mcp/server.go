// Package mcp provides an MCP (Model Context Protocol) server that exposes
// Pacto contract operations as tools for AI agents.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trianalab/pacto/v4/internal/pactify"
	"github.com/trianalab/pacto/v4/pkg/externalcatalog"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// contractIntro opens every server's instructions: what Pacto and a contract are.
const contractIntro = "Pacto tells you which services a change breaks before it ships, and checks what is actually running. " +
	"A contract (pacto.yaml) describes one cloud-native service: who owns it, what it offers, " +
	"which services it calls and which of their versions it accepts, its configuration, workload and state. " +
	"Delivery (a publish section, signing and Stages) is opt-in: a contract that only describes a service needs none of it. " +
	"When it is on, delivery promotes the versions the contract graph clears and gates each promotion within the approvals the team set. "

// schemaSentence describes pacto_schema, the one contract tool every server offers.
const schemaSentence = "Call pacto_schema for the full JSON Schema and for how to describe an AI agent as a service. "

// stdioInstructions describe the four contract-authoring tools a stdio server offers.
const stdioInstructions = contractIntro +
	"Use pacto_create to write a new contract, or with pactify to read one from an existing service folder " +
	"(add describe_only when you are asked to describe or document a service). " +
	"Use pacto_edit to change a contract and pacto_check to validate it and get suggestions. " +
	schemaSentence +
	"To create a service from a golden path, pass from to pacto_create (over stdio only); " +
	"golden paths are listed by pacto mcp --fleet (pacto_fleet_entities template=only) or pacto fleet entities --template."

// remoteInstructions describe the contract tools an HTTP server offers: only
// pacto_schema (see Authoring.Remote).
const remoteInstructions = contractIntro + schemaSentence + remoteAuthoringSentence

// remoteAuthoringSentence says where the file tools run when this server does
// not offer them.
const remoteAuthoringSentence = "Over this HTTP server only pacto_schema is offered from the contract tools; " +
	"pacto_create, pacto_edit and pacto_check run beside the agent over stdio, from pacto mcp --transport stdio."

// baseFor is the instructions for the contract tools a server registers,
// with pacto_declare named only when it registers.
func baseFor(a Authoring) string {
	switch {
	case a.Remote:
		out := remoteInstructions + writeSentences(Authoring{Declare: a.Declare}, remoteDeclareSentence, "")
		if a.CreateService != nil {
			out += " " + createServiceSentence
		}
		return out
	}
	return stdioInstructions + writeSentences(a, declareSentence, acceptSentence)
}

// writeSentences names the registry write tools a registers.
func writeSentences(a Authoring, declare, accept string) string {
	out := ""
	if a.Declare != nil {
		out += " " + declare
	}
	if a.Accept != nil {
		out += " " + accept
	}
	return out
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

// Initializer creates a service from a golden path: `pacto init --from` for an
// agent. The command layer supplies it (app.Service.InitFrom), so this package
// never pulls a bundle or reads a trust config itself.
type Initializer func(ctx context.Context, opts pactify.Options, from FromRequest) (*pactify.Result, error)

// FromRequest is the golden path pacto_create creates from and what the caller
// gives it on top of the planner options.
type FromRequest struct {
	// Ref is an oci:// reference or a directory.
	Ref string
	// Values are merged over the path's contract, then Set is applied.
	Values map[string]any
	Set    []string
	// RunPlugins are the plugins the path names that the caller asked to run.
	RunPlugins []string
}

// Authoring is what the authoring tools need from the command layer.
//
// A nil Validate is not a downgrade: Check falls back to local validation with
// no policy resolver, which fails a ref-based policy closed with
// POLICY_REF_UNRESOLVED, so the agent is told the contract cannot be confirmed
// valid rather than told it is. A nil Init refuses pacto_create from: the
// command layer leaves it nil over HTTP, where every caller would pull with this
// process's registry credentials.
//
// Remote is set when the server answers over HTTP. Then only pacto_schema
// registers: pacto_create, pacto_edit and pacto_check read and write this
// process's folders, read its kubeconfig and follow refs with its registry
// credentials, which every remote caller would borrow.
//
// Catalog is the external catalog pacto_create with pactify classifies with:
// the one the server was started with, never one a caller names, so folder
// content cannot steer an agent into picking the classifier. Nil is the
// default catalog. CatalogUnavailable says why the organization catalog the
// server names could not be read.
//
// Declare, when set, registers pacto_declare: over stdio it plans and writes
// drafts, over HTTP it plans with the caller's own credentials only. Accept,
// when set, registers pacto_accept the same way. CreateService, when set,
// registers pacto_create_service over HTTP only: the command layer sets it
// only when the server has a registry.
type Authoring struct {
	Validate           Validator
	Init               Initializer
	Remote             bool
	Catalog            *externalcatalog.Catalog
	CatalogUnavailable string
	Declare            Declarer
	Accept             Acceptor
	CreateService      CreateServicer
}

// newBareServer builds a server with no tools registered at all. A mode whose
// surface must stay read-only cannot go through newServer, because two of the
// authoring tools write to the filesystem; it still comes through here so every
// mode shares one implementation identity and one place options are set.
func newBareServer(version, instructions string) *mcpsdk.Server {
	return mcpsdk.NewServer(
		&mcpsdk.Implementation{Name: "pacto", Version: version},
		&mcpsdk.ServerOptions{Instructions: instructions},
	)
}

// newServer builds a server with the given instructions and the authoring tools.
func newServer(version, instructions string, a Authoring, opts EditOptions) *mcpsdk.Server {
	server := newBareServer(version, instructions)
	registerTools(server, version, a, opts)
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
// opts is what the edit adds about who it affects and the steps after it;
// pacto_create shares its Served. version is the Pacto an inferred record
// pacto_create completes names.
func registerTools(server *mcpsdk.Server, version string, a Authoring, opts EditOptions) {
	if !a.Remote {
		addTool(server, createTool(), createHandler(a, opts.Served, version))
		addTool(server, editTool(), editHandler(a.Validate, opts))
		addTool(server, checkTool(), checkHandler(a.Validate))
	}
	addTool(server, schemaTool(), schemaHandler(a.Remote))
	if a.Declare != nil {
		registerDeclare(server, a.Declare, a.Remote)
	}
	if a.Accept != nil && !a.Remote {
		registerAccept(server, a.Accept)
	}
	if a.CreateService != nil && a.Remote {
		registerCreateService(server, a.CreateService)
	}
}

// jsonResult marshals v to JSON and returns it as a CallToolResult with text content.
func jsonResult(v any) (*mcpsdk.CallToolResult, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshaling result: %w", err)
	}
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{
			&mcpsdk.TextContent{Text: string(data)},
		},
	}, nil
}

// textResult returns a CallToolResult with plain text content.
func textResult(text string) *mcpsdk.CallToolResult {
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{
			&mcpsdk.TextContent{Text: text},
		},
	}
}

// errorResult returns a CallToolResult indicating an error.
func errorResult(err error) *mcpsdk.CallToolResult {
	r := textResult(err.Error())
	r.IsError = true
	return r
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
			return fmt.Errorf("invalid %s JSON: %w", f.name, err)
		}
	}
	return nil
}
