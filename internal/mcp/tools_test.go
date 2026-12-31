package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// callTool calls the named authoring tool with no policy resolver wired.
func callTool(t *testing.T, toolName string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	return callToolOn(t, mustNew("test", Authoring{}, Modes{}), toolName, args)
}

// callToolOn connects an MCP client to server and calls the named tool. Going
// through a real session is what puts the SDK's schema validation in the path,
// so a test can observe the error a wrong-typed argument produces.
//
// Every refusal it answers is replayed when the test ends (replayNext):
// every test that raises a refusal is a live trigger of its next step.
func callToolOn(t *testing.T, server *mcpsdk.Server, toolName string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	res := callToolOnce(t, context.Background(), server, toolName, args)
	if r := structuredRefusal(t, res); r != nil {
		t.Cleanup(func() { replayNext(t, server, toolName, args, r) })
	}
	return res
}

// callToolOnce is callToolOn without the replay of its refusal.
func callToolOnce(t *testing.T, ctx context.Context, server *mcpsdk.Server, toolName string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0"}, nil)

	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, t1, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	session, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	name, args := asMerged(toolName, args)
	result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("CallTool(%s) error: %v", toolName, err)
	}
	return result
}

// enumStrings reads a declared property's enum values, skipping the null that an
// optional argument carries so a caller may send an explicit null.
func enumStrings(t *testing.T, prop map[string]any) []string {
	t.Helper()
	vals, ok := prop["enum"].([]any)
	if !ok {
		t.Fatalf("expected an enum slice, got %T", prop["enum"])
	}
	var out []string
	for _, v := range vals {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// resultText extracts the text content from a CallToolResult.
func resultText(t *testing.T, result *mcpsdk.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("expected at least 1 content item")
	}
	tc, ok := result.Content[0].(*mcpsdk.TextContent)
	if !ok {
		t.Fatal("expected TextContent")
	}
	return tc.Text
}

func TestEditTool(t *testing.T) {

	t.Run("change version", func(t *testing.T) {
		dir := testutil.WriteTestBundle(t)
		result := callTool(t, "pacto_edit", map[string]any{
			"path":    dir,
			"version": "2.0.0",
		})
		text := resultText(t, result)
		if !strings.Contains(text, "2.0.0") {
			t.Errorf("expected version 2.0.0, got: %s", text)
		}
		var parsed EditResult
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("expected valid JSON: %v", err)
		}
		if len(parsed.Changes) == 0 {
			t.Error("expected at least one change")
		}
	})

	t.Run("dry run", func(t *testing.T) {
		dir := testutil.WriteTestBundle(t)
		// Read original content
		original, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))

		result := callTool(t, "pacto_edit", map[string]any{
			"path":    dir,
			"version": "9.9.9",
			"dry_run": true,
		})
		if result.IsError {
			t.Fatalf("unexpected error: %s", resultText(t, result))
		}

		// Verify file wasn't changed
		current, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
		if string(current) != string(original) {
			t.Error("dry run should not modify the file")
		}
	})

	t.Run("add interface", func(t *testing.T) {
		dir := testutil.WriteTestBundle(t)
		result := callTool(t, "pacto_edit", map[string]any{
			"path":           dir,
			"add_interfaces": `[{"name":"events","type":"asyncapi"}]`,
		})
		text := resultText(t, result)
		if !strings.Contains(text, "events") {
			t.Errorf("expected events interface, got: %s", text)
		}
	})

	t.Run("invalid path", func(t *testing.T) {
		result := callTool(t, "pacto_edit", map[string]any{
			"path":    "/nonexistent-test-path",
			"version": "1.0.0",
		})
		if !result.IsError {
			t.Error("expected IsError for invalid path")
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		result := callTool(t, "pacto_edit", map[string]any{
			"add_interfaces": "not-json",
		})
		if !result.IsError {
			t.Error("expected IsError for invalid JSON")
		}
	})
}

func TestCheckTool(t *testing.T) {

	t.Run("valid contract", func(t *testing.T) {
		dir := testutil.WriteTestBundle(t)
		result := callTool(t, "pacto_check", map[string]any{"path": dir})
		text := resultText(t, result)
		var parsed CheckResult
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("expected valid JSON: %v", err)
		}
		if !parsed.Valid {
			t.Errorf("expected valid=true, got errors: %v", parsed.Errors)
		}
		if parsed.Summary.Name != "test-svc" {
			t.Errorf("expected name=test-svc, got %q", parsed.Summary.Name)
		}
	})

	t.Run("invalid path", func(t *testing.T) {
		result := callTool(t, "pacto_check", map[string]any{"path": "/nonexistent"})
		if !result.IsError {
			t.Error("expected IsError for invalid path")
		}
	})
}

// TestInputSchemaWithNoPropertiesStaysOpen scopes additionalProperties:false
// to tools that actually declare properties: a tool that declares none has no
// argument name to misremember, while real MCP clients send a dummy argument
// to zero-argument tools, which closing the schema turned into a hard error on
// every single call.
func TestInputSchemaWithNoPropertiesStaysOpen(t *testing.T) {
	if _, closed := inputSchema(map[string]property{}, nil)["additionalProperties"]; closed {
		t.Fatal("a schema with no properties is closed")
	}
	if inputSchema(map[string]property{"a": {Type: "string"}}, nil)["additionalProperties"] != false {
		t.Fatal("a schema with properties is open")
	}
}

// TestOptionalArgument_ExplicitNullMeansAbsent covers the null an LLM caller
// routinely emits for an optional field it is not using. Declared as a bare
// "string" the null was a type error that failed the whole call, so the version
// bump the caller did ask for was never applied.
func TestOptionalArgument_ExplicitNullMeansAbsent(t *testing.T) {
	dir := testutil.WriteTestBundle(t)
	result := callTool(t, "pacto_edit", map[string]any{
		"path": dir, "name": nil, "version": "3.0.0",
	})
	if result.IsError {
		t.Fatalf("an explicit null for an optional argument failed the call: %s", resultText(t, result))
	}
	if data, err := os.ReadFile(filepath.Join(dir, "pacto.yaml")); err != nil {
		t.Fatalf("read contract: %v", err)
	} else if !strings.Contains(string(data), "3.0.0") {
		t.Errorf("the edit the caller asked for was not applied:\n%s", data)
	}
}

// TestOptionalEnumArgument_ExplicitNullMeansAbsent is the same case for an
// optional argument with an enum: allowing null in the type but not in the enum
// leaves the exact bug in place.
func TestOptionalEnumArgument_ExplicitNullMeansAbsent(t *testing.T) {
	dir := testutil.WriteTestBundle(t)
	result := callTool(t, "pacto_edit", map[string]any{
		"path": dir, "workload": nil, "version": "3.1.0",
	})
	if result.IsError {
		t.Fatalf("an explicit null for an optional enum argument failed the call: %s", resultText(t, result))
	}
	if data, err := os.ReadFile(filepath.Join(dir, "pacto.yaml")); err != nil {
		t.Fatalf("read contract: %v", err)
	} else if !strings.Contains(string(data), "3.1.0") {
		t.Errorf("the edit the caller asked for was not applied:\n%s", data)
	}
}

// TestRequiredArgument_ExplicitNullIsRejected is the other half of the ruling:
// for a required argument "not provided" is the error, so null stays one.
func TestRequiredArgument_ExplicitNullIsRejected(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{})}})
	result := callToolOn(t, server, "pacto_block_get", map[string]any{"ref": nil})
	if !result.IsError {
		t.Errorf("null for a required argument was accepted: %s", resultText(t, result))
	}
}

func TestSchemaTool(t *testing.T) {

	result := callTool(t, "pacto_schema", map[string]any{})
	if result.IsError {
		t.Fatal("expected no error from pacto_schema")
	}

	text := resultText(t, result)

	var parsed schemaResult
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("expected valid JSON: %v", err)
	}
	if !strings.HasPrefix(parsed.Description, positioning.Tagline) || !strings.Contains(parsed.Description, "a bare team name") {
		t.Errorf("expected description to mention Pacto, got: %s", parsed.Description)
	}
	if !strings.Contains(parsed.Agents, "An AI agent is a service") || !strings.HasSuffix(parsed.Agents, "contract-reference/#an-agent-is-a-service") {
		t.Errorf("expected agent guidance and its link, got: %s", parsed.Agents)
	}
	if parsed.Docs == "" {
		t.Error("expected non-empty docs URL")
	}
	if parsed.Parts["/properties/pactoVersion"] == 0 || parsed.Parts["/allOf"] == 0 || parsed.Schema != nil || !strings.Contains(parsed.Select, "path") {
		t.Errorf("expected the parts and how to select one, got: %+v", parsed)
	}
	if n := answerBytes(result); n > fleet.Budgets().Defaults.AnswerBytes {
		t.Errorf("the default answer is %d bytes, over the budget", n)
	}
}

// TestSchemaToolSelectsAPart: path reads one part of the schema by JSON
// pointer; a part over the budget is capped with the call that returns it
// whole, and a path that names nothing is refused with what is there.
func TestSchemaToolSelectsAPart(t *testing.T) {
	read := func(args map[string]any) schemaResult {
		t.Helper()
		var parsed schemaResult
		if err := json.Unmarshal([]byte(resultText(t, callTool(t, "pacto_schema", args))), &parsed); err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	got := read(map[string]any{"path": "/properties/pactoVersion"})
	if got.Path != "/properties/pactoVersion" || got.Parts != nil || got.Schema.(map[string]any)["type"] != "string" {
		t.Fatalf("pactoVersion: %+v", got)
	}
	if got := read(map[string]any{"path": "/allOf/0"}); got.Schema == nil {
		t.Fatalf("a list item: %+v", got)
	}
	res := callTool(t, "pacto_schema", map[string]any{"path": "/properties/service"})
	if _, c := cappedOf(t, res); c.Rest == nil || c.Rest.Arguments["detail"] != detailFull || c.Rest.Arguments["path"] != "/properties/service" {
		t.Fatalf("a part over the budget: %+v", c)
	}
	if got := read(map[string]any{"path": "/properties/service", "detail": "full"}); got.Schema.(map[string]any)["properties"] == nil {
		t.Fatalf("the part whole: %+v", got)
	}
	for path, closest := range map[string]string{
		"properties":                       "",
		"/properties/nope":                 "pactoVersion",
		"/allOf/x":                         "0 to",
		"/allOf/99":                        "0 to",
		"/properties/pactoVersion/type/no": "none",
	} {
		r := structuredRefusal(t, callTool(t, "pacto_schema", map[string]any{"path": path}))
		if r.Code != refusal.ArgumentInvalid || r.Path != "path" || !strings.Contains(r.Closest, closest) {
			t.Errorf("%s: %+v", path, r)
		}
	}
	if pointerToken("a/b~c") != "a~1b~0c" {
		t.Error("pointer token escaping")
	}
}

func TestToolDefinitions(t *testing.T) {
	tools := []struct {
		name string
		fn   func() *mcpsdk.Tool
	}{
		{"pacto_edit", editTool},
		{"pacto_check", checkTool},
		{"pacto_schema", schemaTool},
	}

	for _, tt := range tools {
		t.Run(tt.name, func(t *testing.T) {
			tool := tt.fn()
			if tool.Name != tt.name {
				t.Errorf("expected name=%s, got %s", tt.name, tool.Name)
			}
			if tool.Description == "" {
				t.Error("expected non-empty description")
			}
			if tool.InputSchema == nil {
				t.Error("expected non-nil InputSchema")
			}
		})
	}
}

func TestInputSchema(t *testing.T) {
	schema := inputSchema(map[string]property{
		"path": {Type: "string", Description: "a path"},
	}, []string{"path"})

	if schema["type"] != "object" {
		t.Errorf("expected type=object, got %v", schema["type"])
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("expected properties map")
	}
	pathProp, ok := props["path"].(map[string]any)
	if !ok {
		t.Fatal("expected path property")
	}
	if pathProp["type"] != "string" {
		t.Errorf("expected type=string, got %v", pathProp["type"])
	}
	if pathProp["description"] != "a path" {
		t.Errorf("expected description, got %v", pathProp["description"])
	}
	required, ok := schema["required"].([]string)
	if !ok {
		t.Fatal("expected required slice")
	}
	if len(required) != 1 || required[0] != "path" {
		t.Errorf("expected required=[path], got %v", required)
	}
}

func TestInputSchemaNoRequired(t *testing.T) {
	schema := inputSchema(map[string]property{
		"path": {Type: "string", Description: "a path"},
	}, nil)
	if _, ok := schema["required"]; ok {
		t.Error("expected no required field when nil")
	}
}

// TestServerInstructionsPosition: the instructions every stdio server
// starts from name the file tools and how to describe an AI agent.
func TestServerInstructionsPosition(t *testing.T) {
	for _, want := range []string{"pacto_edit", "AI agent"} {
		if !strings.Contains(stdioInstructions, want) {
			t.Errorf("stdioInstructions lacks %q", want)
		}
	}
}

// TestEditToolEnvironmentDescriptions: add_environments names the declared
// fields and the version they need, and remove_environments is offered.
func TestEditToolEnvironmentDescriptions(t *testing.T) {
	props := editTool().InputSchema.(map[string]any)["properties"].(map[string]any)
	desc := func(name string) string {
		p, ok := props[name].(map[string]any)
		if !ok {
			t.Fatalf("no %s property", name)
		}
		return p["description"].(string)
	}
	add := desc("add_environments")
	for _, want := range []string{"lifetime?", "expires?", "owner?", "Needs pactoVersion 2.3, or 2.4 with lifetime, expires or owner"} {
		if !strings.Contains(add, want) {
			t.Errorf("add_environments does not say %q: %s", want, add)
		}
	}
	if rm := desc("remove_environments"); !strings.Contains(rm, `["pr-482"]`) || !strings.Contains(rm, "nothing in a cluster changes") {
		t.Errorf("remove_environments: %s", rm)
	}
}

func TestSchemaDescribesMinimalContract(t *testing.T) {
	var parsed schemaResult
	if err := json.Unmarshal([]byte(resultText(t, callTool(t, "pacto_schema", map[string]any{}))), &parsed); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"an empty pacto.yaml is valid", "names the service from its folder", "compatibility: unknown is never counted as compatible"} {
		if !strings.Contains(parsed.Description, want) {
			t.Errorf("description lacks %q: %s", want, parsed.Description)
		}
	}
	if !strings.HasSuffix(parsed.ID, "v2.6") {
		t.Errorf("schema $id = %q", parsed.ID)
	}
}

// A raise can be refused, so no description promises one and the tool says
// when it fails.
func TestEditToolDescribesRefusedRaises(t *testing.T) {
	tool := editTool()
	if !strings.Contains(tool.Description, "otherwise the edit fails naming the finding the raise would add") {
		t.Errorf("description: %s", tool.Description)
	}
	for name, p := range tool.InputSchema.(map[string]any)["properties"].(map[string]any) {
		if d := p.(map[string]any)["description"].(string); strings.Contains(d, "raise") {
			t.Errorf("%s promises a raise: %s", name, d)
		}
	}
}

// TestSchemaToolServesNoDeliverySection: delivery left pactoVersion 2.5 before
// its release, so the newest schema has no top-level delivery property.
func TestSchemaToolServesNoDeliverySection(t *testing.T) {
	var parsed schemaResult
	if err := json.Unmarshal([]byte(resultText(t, callTool(t, "pacto_schema", map[string]any{}))), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Parts) == 0 {
		t.Fatal("no schema parts")
	}
	if _, ok := parsed.Parts["/properties/delivery"]; ok {
		t.Error("schema still serves a top-level delivery section")
	}
}

// TestEditRefusesApplierArgument: an agent that still sends applier is
// refused by the tool schema and nothing is written.
func TestEditRefusesApplierArgument(t *testing.T) {
	dir := t.TempDir()
	before := []byte("pactoVersion: \"2.5\"\nservice:\n  name: svc\n  version: 1.0.0\n")
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), before, 0o644); err != nil {
		t.Fatal(err)
	}
	result := callTool(t, "pacto_edit", map[string]any{"path": dir, "applier": "argocd"})
	if !result.IsError || !strings.Contains(resultText(t, result), "applier") {
		t.Errorf("result = %+v, want an error naming applier", result)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); !bytes.Equal(raw, before) {
		t.Errorf("contract was written:\n%s", raw)
	}
}

// lastText is the text of a result's last content block: the JSON answer,
// which a refusal carries after its text.
func lastText(t *testing.T, result *mcpsdk.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("expected at least 1 content item")
	}
	return result.Content[len(result.Content)-1].(*mcpsdk.TextContent).Text
}
