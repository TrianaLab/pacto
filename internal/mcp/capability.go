package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trianalab/pacto/v5/pkg/capability"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/netguard"
	"github.com/trianalab/pacto/v5/pkg/openapi"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/skills"
)

// CapabilityOptions configures capability-tool registration for a bundle.
type CapabilityOptions struct {
	BaseURL     string
	Creds       capability.Credentials
	AllowWrites bool
	HTTPClient  *http.Client
	// Version is the pacto version every generated call names in its
	// User-Agent (pacto-mcp/<version>).
	Version string
}

// capabilityInstructions is the server-level guidance describing how to use the
// bundle's generated tools. This is the "built-in capability" knowledge shared
// across all services — it lives in Pacto, not in per-bundle skill files.
func capabilityInstructions(bundle *contract.Bundle, opts CapabilityOptions) string {
	name := bundle.Contract.Service.Name
	var b strings.Builder
	fmt.Fprintf(&b, "This server also exposes the operations of the %q service as executable tools "+
		"derived from its OpenAPI interface: call a tool to invoke the live endpoint and read the "+
		"returned status and body.", name)
	if opts.AllowWrites {
		b.WriteString(" Both read and mutating (POST/PUT/PATCH/DELETE) operations are available.")
	} else {
		b.WriteString(" Only read-only (GET/HEAD) operations are available; mutating operations are " +
			"hidden unless the server was started with --allow-writes.")
	}
	b.WriteString(" Call pacto_bundle_notes with no arguments to list the service's domain skills " +
		"(workflows and business rules the interface cannot express), or with a skill name to read one.")
	return b.String()
}

// RegisterCapabilities registers one executable MCP tool per OpenAPI operation
// in the bundle's http interfaces, plus a pacto_bundle_notes tool exposing skills/*.md.
// Mutating operations (POST/PUT/PATCH/DELETE) are only registered when
// opts.AllowWrites is set.
func RegisterCapabilities(server *mcpsdk.Server, bundle *contract.Bundle, opts CapabilityOptions, stderr io.Writer) error {
	// Refuse to send operator credentials to a host chosen by (possibly
	// untrusted) bundle content: require an explicit --base-url alongside --auth.
	if len(opts.Creds) > 0 && opts.BaseURL == "" {
		return fmt.Errorf("--auth requires an explicit --base-url (refusing to send credentials to a bundle-declared server)")
	}
	for _, it := range capability.ToolsForContract(bundle.Contract, bundle.FS, opts.AllowWrites) {
		if err := registerInterface(server, it, opts, stderr); err != nil {
			return err
		}
	}
	addTool(server, skillTool(), skillHandler(bundle.FS))
	return nil
}

func registerInterface(server *mcpsdk.Server, it capability.InterfaceTools, opts CapabilityOptions, stderr io.Writer) error {
	iface, doc := it.Interface, it.Doc
	if it.Err != nil {
		return fmt.Errorf("interface %q: %w", iface.Name, it.Err)
	}
	base := opts.BaseURL
	if base == "" && len(doc.Servers) > 0 {
		base = doc.Servers[0]
		opts.HTTPClient = bundleServerClient(opts.HTTPClient)
	}
	if base == "" {
		return fmt.Errorf("interface %q: no base URL (set --base-url or add servers[] to the spec)", iface.Name)
	}

	if !opts.AllowWrites {
		if n := countMutating(doc); n > 0 {
			_, _ = fmt.Fprintf(stderr, "pacto mcp: skipped %d mutating operation(s) in interface %q (use --allow-writes to expose)\n", n, iface.Name)
		}
	}

	for _, tool := range it.Tools {
		name := tool.Name
		// operationId is bundle content, and the SDK's AddTool REPLACES a tool of the
		// same name, so a bundle declaring `operationId: pacto_check` would take over
		// the authoring tool while the tool list still showed the trusted
		// description. Every name starting with pacto_ belongs to Pacto, including
		// names no Pacto tool uses yet, so a later Pacto tool can never be shadowed
		// either. The operation is skipped rather than renamed: a silently renamed
		// tool is a capability nobody asked for, and the bundle can pick a name of
		// its own.
		if strings.HasPrefix(name, "pacto_") {
			_, _ = fmt.Fprintf(stderr, "pacto mcp: skipped operation %q in interface %q (names starting with pacto_ belong to Pacto)\n", name, iface.Name)
			continue
		}
		decl := &mcpsdk.Tool{
			Name:        name,
			Description: toolDesc(tool),
			InputSchema: tool.InputSchema,
			Annotations: generatedHints(tool),
		}
		if err := addCapabilityTool(server, decl, capabilityHandler(tool.Op, doc, base, opts)); err != nil {
			_, _ = fmt.Fprintf(stderr, "pacto mcp: operation %q in interface %q is unavailable (%v)\n", name, iface.Name, err)
			registerUnavailable(server, decl, err)
		}
	}
	return nil
}

// addCapabilityTool registers a bundle-derived tool through the generic AddTool,
// the only form that validates a call against the declared schema before the
// handler runs. The raw Server.AddTool does not, so a required path parameter the
// agent omitted used to reach the live service with "{id}" left literal in the
// URL — a mutating request reported back as a success.
//
// The generic form panics when the declared schema does not resolve, and these
// schemas are built from bundle content, so any bundle could otherwise take the
// whole server down. Bundle-authored draft-4 bounds are translated first (see
// normalizeDraft4Bounds); anything still unresolvable is recovered and handed to
// registerUnavailable, since registering it raw is the defect above.
func addCapabilityTool(server *mcpsdk.Server, decl *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[map[string]any, any]) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	normalizeDraft4Bounds(decl.InputSchema)
	addServiceTool(server, decl, h)
	return nil
}

// normalizeDraft4Bounds rewrites draft-4's boolean exclusiveMinimum/
// exclusiveMaximum into the draft 2020-12 numeric form, in place, at any depth.
// The boolean form is not exotic: draft-4 is the only dialect OpenAPI 3.0
// allows, so it is how every 3.0 spec writes an exclusive bound — and the SDK
// unmarshals the declared schema into a 2020-12 struct, where the keyword is the
// bound itself, and rejects the boolean. Without this, a plain 3.0 bundle loses
// every operation that bounds a number.
//
// ponytail: the walk is dialect-blind — it rewrites the keyword wherever a
// boolean sits under it, including inside a literal `example`. That costs a
// cosmetic edit to an example and never misses a real bound; teach it the
// keyword vocabulary if a spec ever cares.
func normalizeDraft4Bounds(v any) {
	switch t := v.(type) {
	case map[string]any:
		convertExclusiveBound(t, "exclusiveMinimum", "minimum")
		convertExclusiveBound(t, "exclusiveMaximum", "maximum")
		for _, val := range t {
			normalizeDraft4Bounds(val)
		}
	case []any:
		for _, e := range t {
			normalizeDraft4Bounds(e)
		}
	}
}

// convertExclusiveBound rewrites one boolean bound: true adopts its sibling's
// value and consumes it, while false — or a boolean with no sibling to point at,
// which draft-4 does not define — means there is no exclusive bound at all.
func convertExclusiveBound(m map[string]any, key, sibling string) {
	b, isBool := m[key].(bool)
	if !isBool {
		return
	}
	if bound, ok := m[sibling]; b && ok {
		m[key] = bound
		delete(m, sibling)
		return
	}
	delete(m, key)
}

// registerUnavailable keeps an operation Pacto could not expose visible to the
// agent that has to reason about it. A tool that simply disappears is
// indistinguishable from an operation the service never had, and the stderr line
// reaches whoever launched the server, not the caller. The stand-in takes no
// arguments and never touches the network: every call answers with the reason.
func registerUnavailable(server *mcpsdk.Server, decl *mcpsdk.Tool, cause error) {
	reason := fmt.Errorf("operation %q is declared by the contract but Pacto could not expose it: %w", decl.Name, cause)
	addServiceTool(server, &mcpsdk.Tool{
		Name:        decl.Name,
		Annotations: readOnly(false),
		Description: "UNAVAILABLE (" + decl.Description + "): Pacto could not register this operation's schema. Calling it reports why; it does not reach the service.",
		InputSchema: map[string]any{"type": "object"},
	}, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
		return refusalResult(refusal.New(refusal.InterfaceUnavailable, decl.Name, reason.Error()), nil), nil, nil
	})
}

// serviceErrorResult is a generated service tool's error, as the call
// answered it: text, no refusal.
func serviceErrorResult(err error) *mcpsdk.CallToolResult {
	r := textResult(err.Error())
	r.IsError = true
	return r
}

func countMutating(doc *openapi.Doc) int {
	n := 0
	for _, op := range doc.Operations {
		if capability.IsMutating(op.Method) {
			n++
		}
	}
	return n
}

func toolDesc(tool capability.Tool) string {
	switch {
	case tool.Summary != "":
		return tool.Summary
	case tool.Description != "":
		return tool.Description
	default:
		return tool.Method + " " + tool.Path
	}
}

// errBundleServer is a generated call to an internal address only the
// bundle's servers[] named: a bundle anyone publishes must not point the
// person's own machine at its cloud metadata or a local service.
var errBundleServer = errors.New("the bundle's servers[] URL reaches a loopback, private or link-local address; pass --base-url to call that address")

// bundleServerClient is c (without one, 30 s and no redirects, as
// capability.Invoke's own) dialing public addresses only, for a base URL that
// comes from the bundle rather than --base-url. ponytail: a proxy the
// environment names is dialed as it is and reaches what it reaches.
func bundleServerClient(c *http.Client) *http.Client {
	g := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if c != nil {
		g = *c
	}
	base, _ := g.Transport.(*http.Transport)
	g.Transport = netguard.Transport(base, errBundleServer, nil)
	return &g
}

// capabilityHandler invokes the live operation. Arguments arrive already
// validated against the operation's declared schema (see addCapabilityTool), so
// a missing required parameter or a wrong-typed one never reaches the service.
func capabilityHandler(op openapi.Operation, doc *openapi.Doc, baseURL string, opts CapabilityOptions) mcpsdk.ToolHandlerFor[map[string]any, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, args map[string]any) (*mcpsdk.CallToolResult, any, error) {
		ctx = capability.WithUserAgent(ctx, "pacto-mcp/"+opts.Version)
		res, err := capability.Invoke(ctx, opts.HTTPClient, op, doc, baseURL, args, opts.Creds)
		if err != nil {
			return serviceErrorResult(err), nil, nil
		}
		r, err := jsonText(res)
		return r, nil, err
	}
}

func skillTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_bundle_notes",
		Annotations: readOnly(false),
		Description: "Lists the bundle's domain skills (skills/*.md) when called with no arguments, " +
			"or returns one skill's markdown content when given its name.",
		InputSchema: inputSchema(map[string]property{
			"name": {Type: "string", Description: "Skill file name (e.g. refund_customer.md). Omit to list all skills."},
		}, nil),
	}
}

type skillArgs struct {
	Name string `json:"name"`
}

func skillHandler(fsys fs.FS) mcpsdk.ToolHandlerFor[skillArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a skillArgs) (*mcpsdk.CallToolResult, any, error) {
		if a.Name == "" {
			names, _ := skills.List(fsys)
			r, err := jsonResult(names)
			return r, nil, err
		}
		content, err := skills.Read(fsys, a.Name)
		if err != nil {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, "name", err.Error())
		}
		return textResult(content), nil, nil
	}
}
