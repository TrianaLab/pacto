package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trianalab/pacto/v4/internal/testutil"
)

// callTool calls the named authoring tool with no policy resolver wired.
func callTool(t *testing.T, toolName string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	return callToolOn(t, mustNew("test", Authoring{}, Modes{}), toolName, args)
}

// callToolOn connects an MCP client to server and calls the named tool. Going
// through a real session is what puts the SDK's schema validation in the path,
// so a test can observe the error a wrong-typed argument produces.
func callToolOn(t *testing.T, server *mcpsdk.Server, toolName string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	ctx := context.Background()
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

	result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      toolName,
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

func TestCreateTool(t *testing.T) {

	t.Run("minimal dry run", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":    "payments",
			"dry_run": true,
		})
		text := resultText(t, result)
		if !strings.Contains(text, "payments") {
			t.Errorf("expected service name, got: %s", text)
		}
		var parsed CreateResult
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("expected valid JSON: %v", err)
		}
		if parsed.FileCount != 0 {
			t.Errorf("expected fileCount=0 for dry run, got %d", parsed.FileCount)
		}
	})

	t.Run("with description inference", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":        "order-api",
			"description": "REST API backed by postgres",
			"dry_run":     true,
		})
		text := resultText(t, result)
		if !strings.Contains(text, "http") {
			t.Errorf("expected HTTP interface inferred, got: %s", text)
		}
		if !strings.Contains(text, "inferred") {
			t.Errorf("expected 'inferred' in derived, got: %s", text)
		}
	})

	t.Run("with explicit interfaces", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":       "grpc-svc",
			"interfaces": `[{"name":"grpc-api","type":"grpc"}]`,
			"dry_run":    true,
		})
		text := resultText(t, result)
		if !strings.Contains(text, "grpc-api") {
			t.Errorf("expected gRPC interface, got: %s", text)
		}
	})

	t.Run("with stateful runtime", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":                  "db-svc",
			"stores_data":           true,
			"data_survives_restart": true,
			"dry_run":               true,
		})
		text := resultText(t, result)
		if !strings.Contains(text, "stateful") {
			t.Errorf("expected stateful state, got: %s", text)
		}
	})

	t.Run("writes files when not dry run", func(t *testing.T) {
		dir := t.TempDir()
		outPath := filepath.Join(dir, "my-svc")
		result := callTool(t, "pacto_create", map[string]any{
			"name":       "my-svc",
			"path":       outPath,
			"interfaces": `[{"name":"http-api","type":"openapi"}]`,
		})
		if result.IsError {
			t.Fatalf("expected no error: %s", resultText(t, result))
		}
		text := resultText(t, result)
		var parsed CreateResult
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("expected valid JSON: %v", err)
		}
		if parsed.FileCount < 1 {
			t.Errorf("expected at least 1 file, got %d", parsed.FileCount)
		}
		if _, err := os.Stat(filepath.Join(outPath, "pacto.yaml")); err != nil {
			t.Errorf("expected pacto.yaml to exist: %v", err)
		}
	})

	t.Run("missing name", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{})
		if !result.IsError {
			t.Error("expected IsError for missing name")
		}
	})
}

func TestCreateToolErrors(t *testing.T) {

	t.Run("invalid interfaces JSON", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":       "bad",
			"interfaces": "not-json",
		})
		if !result.IsError {
			t.Error("expected IsError for invalid JSON")
		}
	})

	t.Run("invalid dependencies JSON", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":         "bad",
			"dependencies": "not-json",
		})
		if !result.IsError {
			t.Error("expected IsError for invalid dependencies JSON")
		}
	})

	t.Run("invalid config_properties JSON", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":              "bad",
			"config_properties": "not-json",
		})
		if !result.IsError {
			t.Error("expected IsError for invalid config_properties JSON")
		}
	})

	t.Run("invalid metadata JSON", func(t *testing.T) {
		result := callTool(t, "pacto_create", map[string]any{
			"name":     "bad",
			"metadata": "not-json",
		})
		if !result.IsError {
			t.Error("expected IsError for invalid metadata JSON")
		}
	})

	t.Run("create internal error", func(t *testing.T) {
		// A path under a regular file cannot be created.
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		result := callTool(t, "pacto_create", map[string]any{
			"name": "test",
			"path": filepath.Join(file, "svc"),
		})
		if !result.IsError {
			t.Error("expected IsError for create internal error")
		}
	})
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

// TestSchemaTool_AcceptsAnUndeclaredArgument scopes additionalProperties:false to
// tools that actually declare properties. pacto_schema declares none, so there is
// no argument name to misremember and nothing to catch — while real MCP clients
// send a dummy argument to zero-argument tools, which closing the schema turned
// into a hard error on every single call.
func TestSchemaTool_AcceptsAnUndeclaredArgument(t *testing.T) {
	result := callTool(t, "pacto_schema", map[string]any{"random_string": "x"})
	if result.IsError {
		t.Fatalf("a zero-argument tool rejected a dummy argument: %s", resultText(t, result))
	}
	if !strings.Contains(resultText(t, result), "pactoVersion") {
		t.Errorf("expected the schema back, got: %.200s", resultText(t, result))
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
	result := callTool(t, "pacto_create", map[string]any{"name": nil, "dry_run": true})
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
	if !strings.Contains(parsed.Description, "the control plane for what agents and people change in your platform") || !strings.Contains(parsed.Description, "a bare team name") {
		t.Errorf("expected description to mention Pacto, got: %s", parsed.Description)
	}
	if !strings.Contains(parsed.Agents, "An AI agent is a service") || !strings.HasSuffix(parsed.Agents, "contract-reference/checks/#an-agent-is-a-service") {
		t.Errorf("expected agent guidance and its link, got: %s", parsed.Agents)
	}
	if parsed.Docs == "" {
		t.Error("expected non-empty docs URL")
	}
	if !strings.Contains(parsed.JSONSchema, `"pactoVersion"`) {
		t.Errorf("expected pactoVersion in JSON schema, got: %.100s...", parsed.JSONSchema)
	}
}

func TestToolDefinitions(t *testing.T) {
	tools := []struct {
		name string
		fn   func() *mcpsdk.Tool
	}{
		{"pacto_create", createTool},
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

// TestCreateTool_Pactify: pacto_create with pactify is pacto init for an
// agent: dry_run plans the contract read from the folder and the Pacto
// resource and writes nothing; without it the files are written; bad JSON and a
// bad folder are errors.
func TestCreateTool_Pactify(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fraud")
	if err := os.MkdirAll(filepath.Join(dir, "k8s"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "k8s", "d.yaml"), []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: fraud}\nspec: {template: {spec: {containers: [{name: fraud, image: 'registry.example/story/images/fraud:1.0.0'}]}}}\n"), 0o644)
	args := map[string]any{"name": "fraud", "path": dir, "owner": "risk", "pactify": true, "delivery": true,
		"fleet_roots": `[]`, "registry": "registry.example/story", "dry_run": true,
		"insecure_registry": true, "registry_secret": "registry-creds"}

	res := callTool(t, "pacto_create", args)
	var plan struct {
		Mode, Service string
		Applied       bool
		Files         []struct{ Path, Action string }
	}
	if res.IsError || json.Unmarshal([]byte(resultText(t, res)), &plan) != nil || plan.Mode != "pactify" || plan.Applied || len(plan.Files) != 3 || // pacto.yaml, delivery/pacto.yaml and .pactoignore: no Stage
		!strings.Contains(resultText(t, res), "insecureRegistries") {
		t.Fatalf("plan: %s", resultText(t, res))
	}
	if _, err := os.Stat(filepath.Join(dir, "pacto.yaml")); err == nil {
		t.Fatal("dry_run wrote pacto.yaml")
	}

	args["dry_run"] = false
	if res := callTool(t, "pacto_create", args); res.IsError {
		t.Fatalf("apply: %s", resultText(t, res))
	}
	resource, _ := os.ReadFile(filepath.Join(dir, "delivery", "pacto.yaml"))
	contract, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if !strings.Contains(string(resource), "pullSecretRef: registry-creds\n") || strings.Contains(string(contract), "publish:") || strings.Contains(string(contract), "environments:") {
		t.Fatalf("insecure_registry and registry_secret were not honoured:\n%s\n%s", contract, resource)
	}

	args["fleet_roots"] = "not json"
	if res := callTool(t, "pacto_create", args); !res.IsError {
		t.Fatal("bad fleet_roots JSON was accepted")
	}
	if res := callTool(t, "pacto_create", map[string]any{"name": "Bad_Name", "path": dir, "pactify": true}); !res.IsError {
		t.Fatal("a bad name was accepted")
	}
}

// TestCreateTool_PactifyNoTransparencyLog: no_transparency_log goes under a
// golden path's publish.sign, so pactify refuses it.
func TestCreateTool_PactifyNoTransparencyLog(t *testing.T) {
	res := callTool(t, "pacto_create", map[string]any{"name": "fraud", "path": t.TempDir(), "pactify": true, "no_transparency_log": true, "dry_run": true})
	if !res.IsError || !strings.Contains(resultText(t, res), "transparencyLog goes under a golden path's publish.sign") {
		t.Fatalf("no_transparency_log without from: %s", resultText(t, res))
	}
}

// TestCreateTool_PactifyDescribeOnly: describe_only plans a contract with no
// publish section, says nothing about publishing, and refuses delivery.
func TestCreateTool_PactifyDescribeOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fraud")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "d.yaml"), []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: fraud, labels: {team: risk}}\nspec: {template: {spec: {containers: [{name: fraud, image: 'reg.example/fraud:1.0.0'}]}}}\n"), 0o644)
	res := callTool(t, "pacto_create", map[string]any{"name": "fraud", "path": dir, "pactify": true, "describe_only": true, "dry_run": true})
	var plan struct {
		Next  []string
		Files []struct{ Path, Content string }
	}
	if res.IsError || json.Unmarshal([]byte(resultText(t, res)), &plan) != nil || len(plan.Files) != 1 || strings.Contains(plan.Files[0].Content, "publish:") ||
		slices.ContainsFunc(plan.Next, func(n string) bool { return strings.Contains(n, "publish") }) {
		t.Fatalf("plan: %s", resultText(t, res))
	}
	if res := callTool(t, "pacto_create", map[string]any{"name": "fraud", "path": dir, "pactify": true, "describe_only": true, "delivery": true}); !res.IsError {
		t.Fatal("describe_only with delivery was accepted")
	}
}

// TestServerInstructionsPosition: the instructions every server starts
// from say what Pacto is and steer a documentation request to describe_only.
func TestServerInstructionsPosition(t *testing.T) {
	for _, want := range []string{"Pacto is the control plane for what agents and people change in your platform: every change goes through a contract and is planned and checked against who it affects before it applies.", "describe_only", "AI agent"} {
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
	var schema struct {
		ID string `json:"$id"`
	}
	if err := json.Unmarshal([]byte(parsed.JSONSchema), &schema); err != nil || !strings.HasSuffix(schema.ID, "v2.6") {
		t.Errorf("schema $id = %q, %v", schema.ID, err)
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
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal([]byte(parsed.JSONSchema), &schema); err != nil || len(schema.Properties) == 0 {
		t.Fatalf("schema properties: %v", err)
	}
	if _, ok := schema.Properties["delivery"]; ok {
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
