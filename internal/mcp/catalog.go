package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/catalog"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Resource URIs for the catalog discovery surface. They are fixed, so a client
// discovers them by listing rather than by constructing one, and no part of a
// revision identity is ever encoded into a path segment.
const (
	catalogURI        = "pacto://catalog"
	catalogClosureURI = "pacto://catalog/closure"
	catalogMIMEType   = "application/json"
)

// catalogInstructions describe the read-only catalog discovery surface and,
// just as importantly, what it is not: it is not the operational fleet, it is
// not an authorization decision and it is not a way to run anything.
//
// They stand alone rather than extending the authoring instructions, because
// this server registers no authoring tools. Instructions that named a tool the
// server does not have would be an invitation to a call that cannot succeed.
const catalogInstructions = "This Pacto server exposes a READ-ONLY contract catalog: the " +
	"explicit contract roots it was started with, plus their dependency closure, resolved once at " +
	"startup and frozen. It registers only catalog tools and resources, and none of them creates, edits " +
	"or writes anything. " +
	"Read the resource pacto://catalog for the schema version, catalog id, generation " +
	"time, the bounds that applied, the completeness of the whole answer and every requested root, " +
	"including roots that did not resolve and why. Read pacto://catalog/closure for the revisions, " +
	"resolved dependency edges, unresolved dependencies, conflicts and cycles. pacto://catalog is the " +
	"cheaper read, and both resources carry the same catalog metadata, so you can read either one " +
	"on its own. Call " +
	"pacto_catalog_revision to look one revision up by its full identity (service name, domain, " +
	"content scheme and content digest) without reading the whole closure. " +
	"The catalog describes contracts discovered from the roots you supplied. For runtime targets, " +
	"deployments or observed state, use the fleet tools. " +
	"Distinguish a requested reference from the immutable reference it resolved to from the content " +
	"identity; only the last is identity. Treat 'partial' as incomplete knowledge: a revision the " +
	"catalog does not hold is unknown. The catalog grants no authorization and executes nothing: " +
	"finding a revision here gives you no permission to read, deploy or call it."

// NewCatalogServer builds a server whose entire surface is the read-only
// contract catalog discovery surface over cat: two resources and one lookup
// tool, and nothing else.
//
// It deliberately does not go through newServer. Catalog mode is a read-only
// knowledge surface, and the authoring tools are not read-only — pacto_edit
// writes contract files to disk. Registering them here would hand
// a client that asked for discovery a way to modify the filesystem, so this
// mode starts from a bare server and adds only what discovery needs.
//
// cat is a frozen session: it was resolved once, before this server existed,
// and nothing below can resolve, refresh or rebuild it. Every handler is a pure
// read of a deep copy, so a registry tag that moves while this server runs does
// not move any answer it gives.
func NewCatalogServer(version string, cat *catalog.Catalog) *mcpsdk.Server {
	server := newBareServer(version, mcpsdk.ServerOptions{})
	registerCatalogSurface(server, cat)
	registerAgentContext(server, "")
	// a server of its own that serves discovery and nothing else
	// (tasks.OwnServers): every other tool is a stub that only answers
	// which pacto mcp serves it
	finishServer(server, withheldFrom(Authoring{}, Modes{}))
	return server
}

// registerCatalogSurface adds the two discovery resources and the one identity
// query.
//
// The split is by question, not by convenience: pacto://catalog answers "what
// is this catalog, what was asked for and how much of it is known", which is
// small and the cheaper first read; pacto://catalog/closure answers "what is in
// it", which is bounded but far larger. Serving the completeness only as part
// of the large half would make it expensive to check, and it is the part an
// agent must never skip.
//
// Both therefore carry the same catalog.Meta. The repetition is deliberate: a
// resource can be read on its own, in any order, so a payload that carried only
// data would be indistinguishable from an authoritative answer whenever the
// data happened to be empty. Every independently readable payload states its
// own epistemic standing instead of borrowing it from a read that may never
// happen.
//
// Everything else is a resource read, so the single tool has to earn its place:
// a revision's identity is four structured fields the catalog core deliberately
// never joins into a string, and a domain or service name may contain "/", ":",
// "%" or arbitrary UTF-8. A resource template would force exactly the ambiguous
// encoding and ad hoc re-parsing that identity discipline exists to prevent, so
// the identity-keyed lookup takes structured tool inputs instead.
func registerCatalogSurface(server *mcpsdk.Server, cat *catalog.Catalog) {
	server.AddResource(&mcpsdk.Resource{
		URI:      catalogURI,
		Name:     "pacto_catalog",
		Title:    "Pacto contract catalog",
		MIMEType: catalogMIMEType,
		Description: "Catalog metadata and every requested contract root. Carries the schema version, " +
			"catalog id, generation time, the bounds that applied, the completeness of the whole answer, " +
			"and each root with the reference requested, the immutable reference it resolved to, the " +
			"revision identity it became, or the structured reason it did not resolve. Read-only.",
	}, catalogOverviewHandler(cat))

	server.AddResource(&mcpsdk.Resource{
		URI:      catalogClosureURI,
		Name:     "pacto_catalog_closure",
		Title:    "Pacto contract catalog closure",
		MIMEType: catalogMIMEType,
		Description: "The dependency closure of the requested roots: every deduplicated revision with " +
			"its content identity, rank and every retained root-to-revision path, every resolved " +
			"dependency edge, every dependency that did not resolve, and every conflict and cycle, " +
			"reported as found. Read-only.",
	}, catalogClosureHandler(cat))

	addTool(server, catalogRevisionTool(), catalogRevisionHandler(cat))
}

// catalogOverview is the cheap half of the catalog: what it is and what was
// asked for. It is an envelope over the accepted catalog model, not a second
// weaker model of it.
type catalogOverview struct {
	Meta  catalog.Meta   `json:"meta"`
	Roots []catalog.Root `json:"roots"`
}

// catalogClosure is the bounded half: what the roots turned out to contain,
// including everything that is known to be missing or contradictory. Meta is
// the same metadata the overview carries, so an empty closure can be told apart
// from a complete one without a second read.
type catalogClosure struct {
	Meta       catalog.Meta         `json:"meta"`
	Revisions  []catalog.Revision   `json:"revisions"`
	Edges      []catalog.Edge       `json:"edges"`
	Unresolved []catalog.Unresolved `json:"unresolved"`
	Conflicts  []catalog.Conflict   `json:"conflicts"`
	Cycles     []catalog.Cycle      `json:"cycles"`
}

// catalogRevisionAnswer is one identity lookup. Found and Completeness are both
// present on every answer because a miss means two different things: in a
// complete catalog the revision is not there, and in a partial one it is
// unknown. Reporting only the miss would let a caller read the first meaning
// into the second.
type catalogRevisionAnswer struct {
	Found        bool                 `json:"found"`
	Completeness catalog.Completeness `json:"completeness"`
	Requested    catalog.RevisionID   `json:"requested"`
	Revision     *catalog.Revision    `json:"revision,omitempty"`
}

func catalogOverviewHandler(cat *catalog.Catalog) mcpsdk.ResourceHandler {
	return func(_ context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, catalogOverview{
			Meta:  cat.Meta(),
			Roots: orEmpty(cat.Roots()),
		})
	}
}

func catalogClosureHandler(cat *catalog.Catalog) mcpsdk.ResourceHandler {
	return func(_ context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, catalogClosure{
			Meta:       cat.Meta(),
			Revisions:  orEmpty(cat.Revisions()),
			Edges:      orEmpty(cat.Edges()),
			Unresolved: orEmpty(cat.Unresolved()),
			Conflicts:  orEmpty(cat.Conflicts()),
			Cycles:     orEmpty(cat.Cycles()),
		})
	}
}

func catalogRevisionTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_catalog_revision",
		Annotations: readOnly(false),
		Description: "Look up one contract revision in the catalog by its full identity: the " +
			"domain-qualified service it belongs to and its immutable content identity. Returns the " +
			"revision with every requested and resolved reference, its rank and every retained path, " +
			"or a miss qualified by the catalog's completeness. Read-only; resolves nothing.",
		InputSchema: inputSchema(map[string]property{
			"name":   {Type: "string", Description: "Service name exactly as the revision reports it"},
			"domain": {Type: "string", Description: "Domain qualifying the service name; omit for a local revision, which has none"},
			"scheme": {Type: "string", Description: "Content identity scheme", Enum: []string{string(catalog.SchemeOCI), string(catalog.SchemeLocal)}},
			"digest": {Type: "string", Description: "Content digest as <algorithm>:<hex>; a tag or a version is not a content identity"},
		}, []string{"name", "scheme", "digest"}),
	}
}

// catalogRevisionArgs is the full identity the lookup is keyed by. name, scheme
// and digest are declared required and the schema is enforced before this
// struct is filled, so a call that omits one is an error the agent sees rather
// than a lookup of the empty identity answered `{"found": false}` — which in a
// complete catalog reads as an authoritative "that revision does not exist".
type catalogRevisionArgs struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
	Scheme string `json:"scheme"`
	Digest string `json:"digest"`
}

func catalogRevisionHandler(cat *catalog.Catalog) mcpsdk.ToolHandlerFor[catalogRevisionArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a catalogRevisionArgs) (*mcpsdk.CallToolResult, any, error) {
		// The content identity is validated rather than trusted, so a tag or a
		// version arriving here is refused instead of quietly missing.
		content, err := catalog.NewContentID(catalog.ContentScheme(a.Scheme), a.Digest)
		if err != nil {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, "digest", err.Error())
		}
		id := catalog.RevisionID{
			Service: catalog.ServiceID{Domain: a.Domain, Name: a.Name},
			Content: content,
		}
		answer := catalogRevisionAnswer{Completeness: cat.Meta().Completeness, Requested: id}
		if rev, ok := cat.Revision(id); ok {
			answer.Found, answer.Revision = true, &rev
		}
		r, err := jsonResult(answer)
		return r, nil, err
	}
}

// jsonResource marshals v as the JSON body of one resource read.
func jsonResource(uri string, v any) (*mcpsdk.ReadResourceResult, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshaling resource %s: %w", uri, err)
	}
	return &mcpsdk.ReadResourceResult{
		Contents: []*mcpsdk.ResourceContents{
			{URI: uri, MIMEType: catalogMIMEType, Text: string(data)},
		},
	}, nil
}

// orEmpty renders an absent collection as [] rather than null, so "the catalog
// holds none of these" reads the same as any other list to a client iterating
// it. Absence inside the catalog model keeps that model's own encoding.
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
