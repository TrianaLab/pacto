package mcp

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/capability"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// listTools is the tools server serves: tools/list without the stubs of
// the tools another server serves (TestEveryFamilyToolIsListed).
func listTools(t *testing.T, server *mcpsdk.Server) map[string]*mcpsdk.Tool {
	t.Helper()
	res, err := catalogSession(t, server).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	tools := map[string]*mcpsdk.Tool{}
	for _, tl := range res.Tools {
		if !IsStub(tl) {
			tools[tl.Name] = tl
		}
	}
	return tools
}

// readOnlyPactoTools are the Pacto tools that change nothing.
var readOnlyPactoTools = map[string]bool{
	"pacto_schema": true, "pacto_check": true, "pacto_bundle_notes": true, "pacto_impact": true,
	"pacto_catalog_revision": true, "pacto_publish_plan": true, "pacto_capabilities": true,
	"pacto_stats": true, "pacto_fleet_clusters": true, "pacto_cluster_list": true, "pacto_export": true,
}

func wantReadOnly(name string) bool {
	if ro, ok := readOnlyPactoTools[name]; ok {
		return ro
	}
	if strings.HasPrefix(name, "pacto_fleet_") {
		return true
	}
	return strings.HasPrefix(name, "pacto_delivery_") && name != "pacto_delivery_operation_propose" && name != "pacto_delivery_cancel"
}

func TestEveryToolAnnotated(t *testing.T) {
	variants := serverVariants(t)
	variants["capability"] = func() *mcpsdk.Server {
		s, err := New("test", Authoring{}, Modes{Bundle: &BundleMode{Bundle: shadowBundle(), Opts: CapabilityOptions{BaseURL: "http://x", AllowWrites: true}, Stderr: io.Discard}})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		return s
	}
	variants["composed"] = func() *mcpsdk.Server { return mustNew("test", Authoring{}, composedModes(t, true)) }
	for name, build := range variants {
		t.Run(name, func(t *testing.T) {
			for tn, tl := range listTools(t, build()) {
				if tl.Annotations == nil {
					t.Errorf("tool %s has no annotations", tn)
					continue
				}
				if wantReadOnly(tn) && !tl.Annotations.ReadOnlyHint {
					t.Errorf("tool %s changes nothing but readOnlyHint is false", tn)
				}
			}
		})
	}
}

func TestGeneratedToolHintsFromMethod(t *testing.T) {
	spec := `{"openapi":"3.1.0","paths":{"/r":{
	  "get":{"operationId":"g"},"head":{"operationId":"h"},"post":{"operationId":"po"},
	  "put":{"operationId":"pu"},"patch":{"operationId":"pa"},"delete":{"operationId":"d"}}}}`
	bundle := capBundle(fstest.MapFS{"o.json": {Data: []byte(spec)}}, httpIface("http", "o.json"))
	server, err := New("test", Authoring{}, Modes{Bundle: &BundleMode{Bundle: bundle, Opts: CapabilityOptions{BaseURL: "http://x", AllowWrites: true}, Stderr: io.Discard}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	tools := listTools(t, server)
	cases := []struct {
		name                            string
		readOnly, idempotent, noDestroy bool
		destructive                     *bool
	}{
		{name: "g", readOnly: true, noDestroy: true},
		{name: "h", readOnly: true, noDestroy: true},
		{name: "po", noDestroy: true},
		{name: "pu", idempotent: true, noDestroy: true},
		{name: "pa", noDestroy: true},
		{name: "d", destructive: ptr(true)},
	}
	for _, c := range cases {
		a := tools[c.name].Annotations
		if a == nil {
			t.Fatalf("%s: no annotations", c.name)
		}
		if a.ReadOnlyHint != c.readOnly || a.IdempotentHint != c.idempotent {
			t.Errorf("%s: readOnly=%v idempotent=%v, want %v %v", c.name, a.ReadOnlyHint, a.IdempotentHint, c.readOnly, c.idempotent)
		}
		if a.OpenWorldHint == nil || !*a.OpenWorldHint {
			t.Errorf("%s: every generated tool reaches a service: openWorldHint must be true", c.name)
		}
		raw, _ := json.Marshal(a)
		if has := strings.Contains(string(raw), "destructiveHint"); has == c.noDestroy {
			t.Errorf("%s: destructiveHint present=%v in %s", c.name, has, raw)
		}
		if c.destructive != nil && (a.DestructiveHint == nil || *a.DestructiveHint != *c.destructive) {
			t.Errorf("%s: destructiveHint %v, want %v", c.name, a.DestructiveHint, *c.destructive)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestAuthoringToolHints(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, Modes{}))
	edit := tools["pacto_edit"].Annotations
	if edit.DestructiveHint == nil || !*edit.DestructiveHint {
		t.Errorf("pacto_edit removes entries in place: destructiveHint must be true, got %v", edit.DestructiveHint)
	}
	for name, a := range map[string]*mcpsdk.ToolAnnotations{"pacto_edit": edit, "pacto_check": tools["pacto_check"].Annotations} {
		if a.OpenWorldHint == nil || !*a.OpenWorldHint {
			t.Errorf("%s follows references: openWorldHint must be true", name)
		}
	}
	if s := tools["pacto_schema"].Annotations; s.OpenWorldHint == nil || *s.OpenWorldHint {
		t.Errorf("pacto_schema reads nothing outside Pacto: openWorldHint must be false")
	}
}

func TestAddToolPanicsWithoutAnnotations(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "tool bare has no annotations") {
			t.Errorf("addTool must refuse a tool without annotations, recovered %v", r)
		}
	}()
	addTool(newBareServer("test", mcpsdk.ServerOptions{}), &mcpsdk.Tool{Name: "bare", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
			return nil, nil, nil
		})
}

func TestUnavailableStandInIsReadOnly(t *testing.T) {
	spec := `{"openapi":"3.1.0","paths":{"/broken":{"post":{"operationId":"broken","parameters":[
	  {"name":"q","in":"query","schema":{"$ref":"#/components/schemas/Nope"}}]}}}}`
	bundle := capBundle(fstest.MapFS{"o.json": {Data: []byte(spec)}}, httpIface("http", "o.json"))
	server, err := New("test", Authoring{}, Modes{Bundle: &BundleMode{Bundle: bundle, Opts: CapabilityOptions{BaseURL: "http://x", AllowWrites: true}, Stderr: io.Discard}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	broken := listTools(t, server)["broken"]
	if !strings.Contains(broken.Description, "UNAVAILABLE") {
		t.Fatalf("fixture must produce the stand-in, got %q", broken.Description)
	}
	if a := broken.Annotations; a == nil || !a.ReadOnlyHint {
		t.Errorf("the stand-in never reaches the service: readOnlyHint must be true, got %+v", a)
	}
}

func TestDeliveryWriteToolsAreNotReadOnly(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Writes: true}}))
	for _, name := range []string{"pacto_delivery_operation_propose", "pacto_delivery_cancel"} {
		a := tools[name].Annotations
		if a == nil || a.ReadOnlyHint {
			t.Errorf("%s asks for a change: readOnlyHint must be false, got %+v", name, a)
			continue
		}
		if a.DestructiveHint == nil || *a.DestructiveHint {
			t.Errorf("%s only asks; people and Pacto decide: destructiveHint must be false", name)
		}
	}
}

// A method outside GET, HEAD, PUT and DELETE gets POST's hints: not read-only
// and destructiveHint unset, which clients read as destructive.
func TestGeneratedHintsOtherMethodsLikePost(t *testing.T) {
	for _, m := range []string{"OPTIONS", "TRACE", "post"} {
		h := generatedHints(capability.Tool{Method: m})
		if h.ReadOnlyHint || h.IdempotentHint || h.DestructiveHint != nil || h.OpenWorldHint == nil || !*h.OpenWorldHint {
			t.Errorf("%s: %+v", m, h)
		}
	}
}

// TestServedNext: a refusal whose next step names a tool this server does
// not serve says where it is served (flow audit B16).
func TestServedNext(t *testing.T) {
	server := newBareServer("test", mcpsdk.ServerOptions{})
	addTool(server, &mcpsdk.Tool{Name: "pacto_probe", Annotations: readOnly(true), InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, _ *mcpsdk.CallToolRequest, a map[string]any) (*mcpsdk.CallToolResult, any, error) {
			if a["odd"] == true { // a refusal that is no *refusal.Refusal is left alone
				return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "odd"}},
					StructuredContent: map[string]any{"refusal": "odd"}}, nil, nil
			}
			if a["served"] == true {
				return nil, nil, refusal.New(refusal.ArgumentInvalid, "x", "bad").WithMCP("pacto_probe {}")
			}
			return nil, nil, refusal.New(refusal.ExternalUnknown, "x", "no such system")
		})
	s := catalogSession(t, server)
	res, err := s.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_probe", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	r := structuredRefusal(t, res)
	if !strings.HasPrefix(r.MCP, "pacto_fleet_search") || !strings.Contains(r.Message, "pacto_fleet_search is not served here: ") || !strings.Contains(r.Message, "pacto mcp --fleet") ||
		!strings.Contains(contentText(res), "is not served here") {
		t.Fatalf("%+v %s", r, contentText(res))
	}
	res, err = s.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_probe", Arguments: map[string]any{"served": true}})
	if err != nil {
		t.Fatal(err)
	}
	if r := structuredRefusal(t, res); r.MCP != "pacto_probe {}" {
		t.Fatalf("%+v", r)
	}
	if res, err = s.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_probe", Arguments: map[string]any{"odd": true}}); err != nil || contentText(res) != "odd" {
		t.Fatalf("%v %s", err, contentText(res))
	}
	for name, want := range map[string]string{"pacto_block_plan": "--transport stdio", "pacto_publish": "--publish", "pacto_block_drafts": "--drafts-registry"} {
		if !strings.Contains(whereServed(name), want) {
			t.Errorf("%s: %s", name, whereServed(name))
		}
	}
}

// TestAlternativeNext: a next step naming a tool this server does not serve
// names its served alternative; one with no served alternative keeps it.
func TestAlternativeNext(t *testing.T) {
	served := func(name string) bool { return name != "pacto_check" }
	res := &mcpsdk.CallToolResult{StructuredContent: map[string]any{"refusal": refusal.New(refusal.ContractInvalid, "x", "bad").WithMCP("pacto_check {path}")}}
	alternativeNext(res, served)
	if r := res.StructuredContent.(map[string]any)["refusal"].(*refusal.Refusal); r.MCP != "pacto_block_check {path}" {
		t.Fatalf("%+v", r)
	}
	res = &mcpsdk.CallToolResult{StructuredContent: map[string]any{"refusal": refusal.New(refusal.ContractInvalid, "x", "bad").WithMCP("pacto_check {path}")}}
	alternativeNext(res, func(string) bool { return false })
	if r := res.StructuredContent.(map[string]any)["refusal"].(*refusal.Refusal); r.MCP != "pacto_check {path}" {
		t.Fatalf("no served alternative: %+v", r)
	}
	alternativeNext(nil, served)
}
