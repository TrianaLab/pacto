package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// refusalCase is one refusal path of a Pacto MCP tool: the server, the call
// that takes it and the code and argument it refuses with.
type refusalCase struct {
	server string
	tool   string
	args   map[string]any
	code   refusal.Code
	path   string
}

// nextPage stands for the nextCursor of the tool's first page of one item.
const nextPage = "<next page>"

// refusalCases drive every refusal path a tool handler builds in
// internal/mcp, one call each.
var refusalCases = []refusalCase{
	{"full", "pacto_skill", map[string]any{"name": "missing.md"}, refusal.ArgumentInvalid, "name"},
	{"catalog", "pacto_catalog_revision", map[string]any{"name": "x", "scheme": "oci", "digest": "latest"}, refusal.ArgumentInvalid, "digest"},
	{"full", "pacto_declare", map[string]any{"service": "invoices", "dry_run": false}, refusal.ArgumentInvalid, "on_behalf_of"},
	{"full", "pacto_declare", map[string]any{"service": "invoices", "dry_run": false, "on_behalf_of": "ana"}, refusal.IntentRequired, "intent_digest"},
	{"full", "pacto_declare", map[string]any{"service": "invoices", "dry_run": false, "on_behalf_of": "ana", "intent_digest": "sha256:old"}, refusal.PlanStale, "intent_digest"},
	{"full", "pacto_declare", map[string]any{"service": "invoices", "version": "1.0.0"}, refusal.FieldNotAcceptable, "version"},
	{"full", "pacto_declare", map[string]any{"service": "external:postgres://db.example:5432/app", "namespace": "x"}, refusal.FieldNotAcceptable, "namespace"},
	{"full", "pacto_declare", map[string]any{"service": "external:"}, refusal.ExternalUnknown, "service"},
	{"full", "pacto_declare", map[string]any{"service": "template:platform/http", "namespace": "x"}, refusal.FieldNotAcceptable, "namespace"},
	{"full", "pacto_declare", map[string]any{"service": "invoices", "owner": "payments"}, refusal.FieldNotAcceptable, "owner"},
	{"full", "pacto_declare", map[string]any{"service": "offering:Not_A_Name"}, refusal.FieldNotAcceptable, "service"},
	{"full", "pacto_declare", map[string]any{"service": "offering:postgres", "namespace": "x"}, refusal.FieldNotAcceptable, "namespace"},
	{"full", "pacto_delivery_operation_types", map[string]any{"type": "nope"}, refusal.ArgumentInvalid, "type"},
	{"full", "pacto_delivery_record_get", map[string]any{"namespace": "", "stage": "", "record": ""}, refusal.ArgumentInvalid, "ref"},
	{"refs", "pacto_delivery_record_get", map[string]any{"ref": "oci://r/s@sha256:x", "namespace": "n", "stage": "s", "record": "1"}, refusal.ArgumentInvalid, "ref"},
	{"full", "pacto_delivery_operation_plan", map[string]any{"namespace": "prod", "stage": "s", "to": "sha256:x", "cause_verdict": "{"}, refusal.ArgumentInvalid, "cause_verdict"},
	{"full", "pacto_delivery_history", map[string]any{"cluster": "c"}, refusal.ArgumentInvalid, "cluster"},
	{"full", "pacto_delivery_history", map[string]any{"namespace": "prod", "stage": "s", "service": "x"}, refusal.ArgumentInvalid, "service"},
	{"full", "pacto_delivery_history", map[string]any{"at": "1h", "since": "2h"}, refusal.ArgumentInvalid, "at"},
	{"full", "pacto_delivery_history", map[string]any{"namespace": "prod", "stage": "s", "since": "yesterday-ish"}, refusal.ArgumentInvalid, "since"},
	{"full", "pacto_delivery_published", map[string]any{"cursor": "x", "offset": 1}, refusal.ArgumentInvalid, "offset"},
	{"full", "pacto_fleet_get", map[string]any{}, refusal.ArgumentInvalid, "service"},
	{"full", "pacto_fleet_get", map[string]any{"service": "nope"}, refusal.NotFound, "service"},
	{"full", "pacto_fleet_entities", map[string]any{"cursor": nextPage, "offset": 1}, refusal.ArgumentInvalid, "offset"},
	{"full", "pacto_fleet_entities", map[string]any{"cursor": "garbage"}, refusal.CursorInvalid, "cursor"},
	{"full", "pacto_fleet_entities", map[string]any{"cursor": fleet.EncodeCursor("sha256:gone", 1, "q")}, refusal.CursorExpired, "cursor"},
	{"full", "pacto_fleet_entities", map[string]any{"phase": "ready"}, refusal.ArgumentInvalid, "phase"},
	{"full", "pacto_fleet_entities", map[string]any{"page_size": "x"}, refusal.ArgumentInvalid, "pacto_fleet_entities"},
	{"full", "pacto_edit", map[string]any{"add_interfaces": "not-json"}, refusal.ArgumentInvalid, "add_interfaces"},
	{"full", "pacto_create", map[string]any{"name": "d", "values": "{}"}, refusal.ArgumentInvalid, "from"},
	{"full", "pacto_create", map[string]any{"name": "d", "cluster": true}, refusal.ArgumentInvalid, "pactify"},
	{"full", "pacto_create", map[string]any{"name": "d", "from": "oci://r/p:1.0.0"}, refusal.ExecuteNeedsStdio, "from"},
	{"init", "pacto_create", map[string]any{"name": "d", "from": "oci://r/p:1.0.0", "version": "1.0.0"}, refusal.ArgumentInvalid, "from"},
	{"full", "pacto_fleet_search", map[string]any{"cursor": "garbage"}, refusal.CursorInvalid, "cursor"},
	{"failing", "pacto_fleet_search", map[string]any{}, refusal.CallFailed, "pacto_fleet_search"},
	{"unavailable", "broken", map[string]any{}, refusal.InterfaceUnavailable, "broken"},
	{"full", "pacto_feedback", map[string]any{"tool": "pacto_nope", "outcome": "failed"}, refusal.ArgumentInvalid, "tool"},
	{"full", "pacto_feedback", map[string]any{"tool": "pacto_schema", "outcome": "failed", "code": "Nope"}, refusal.ArgumentInvalid, "code"},
	{"full", "pacto_feedback", map[string]any{"tool": "pacto_schema", "outcome": "failed", "message": strings.Repeat("x", 1025)}, refusal.ArgumentInvalid, "message"},
}

// pactifyCases are pacto_create's cluster argument checks, each over a
// folder it may read.
var pactifyCases = []struct {
	args map[string]any
	path string
}{
	{map[string]any{"namespaces": "a"}, "cluster"},
	{map[string]any{"cluster": true, "max_items": -1}, "max_items"},
	{map[string]any{"cluster": true, "call_window": "x"}, "call_window"},
	{map[string]any{"cluster": true, "call_window": "30s"}, "call_window"},
}

// refusalServers are the servers the cases call.
func refusalServers(t *testing.T) map[string]*mcpsdk.Server {
	t.Helper()
	cat, _ := platformCatalog(t)
	unavailable := newBareServer("test", mcpsdk.ServerOptions{})
	registerUnavailable(unavailable, &mcpsdk.Tool{Name: "broken", Description: "d"}, errDown)
	refs := composedModes(t, true)
	refs.Delivery.Refs = &stubRefs{}
	refs.Bundle = nil
	return map[string]*mcpsdk.Server{
		"full":        mustNew("test", Authoring{Declare: stubDeclarer{}, Accept: stubAcceptor{}}, composedModes(t, true)),
		"refs":        mustNew("test", Authoring{}, refs),
		"init":        mustNew("test", Authoring{Init: (&fakeInit{}).init}, Modes{}),
		"catalog":     NewCatalogServer("test", cat),
		"failing":     failingWorld(t)["fleet"],
		"unavailable": unavailable,
	}
}

// checkNextSteps reports what a refusal misses: a catalog code, the
// argument it is about, a CLI next step and an MCP next step naming a tool.
func checkNextSteps(r *refusal.Refusal) string {
	switch _, ok := refusal.Lookup(r.Code); {
	case !ok:
		return "code " + string(r.Code) + " is not in the catalog"
	case r.Path == "":
		return "no path"
	case r.CLI == "":
		return "no CLI next step"
	case !strings.Contains(r.MCP, "pacto_"):
		return "the MCP next step names no tool: " + r.MCP
	}
	return ""
}

// TestEveryMCPRefusalHasCodeAndNext: every refusal path answers its catalog
// code, the argument it is about and a next step naming a tool and a CLI
// step.
func TestEveryMCPRefusalHasCodeAndNext(t *testing.T) {
	servers := refusalServers(t)
	for _, c := range refusalCases {
		if c.args["cursor"] == nextPage {
			var first struct {
				NextCursor string `json:"nextCursor"`
			}
			decode(t, callToolOn(t, servers[c.server], c.tool, map[string]any{"page_size": 1}), &first)
			c.args = map[string]any{"cursor": first.NextCursor, "offset": c.args["offset"]}
		}
		res := callToolOn(t, servers[c.server], c.tool, c.args)
		r := structuredRefusal(t, res)
		if !res.IsError || r == nil {
			t.Errorf("%s %v: no refusal: %s", c.tool, c.args, resultText(t, res))
			continue
		}
		if r.Code != c.code || r.Path != c.path {
			t.Errorf("%s %v: %s at %s, want %s at %s (%s)", c.tool, c.args, r.Code, r.Path, c.code, c.path, r.Message)
		}
		if miss := checkNextSteps(r); miss != "" {
			t.Errorf("%s %v: %s", c.tool, c.args, miss)
		}
	}
	for _, c := range pactifyCases {
		c.args["name"], c.args["pactify"], c.args["path"] = "d", true, t.TempDir()
		r := structuredRefusal(t, callToolOn(t, servers["full"], "pacto_create", c.args))
		if r == nil || r.Code != refusal.ArgumentInvalid || r.Path != c.path || checkNextSteps(r) != "" {
			t.Errorf("pacto_create %v: %+v", c.args, r)
		}
	}
}

// TestAuditedRefusalPathsHaveNext: the refusals audited builds itself (a
// code newer than this catalog, a plain error, an error result with no
// refusal, a "Code: why" error and a fleet query error) carry a next step.
func TestAuditedRefusalPathsHaveNext(t *testing.T) {
	tool := &mcpsdk.Tool{Name: "pacto_fleet_get", Annotations: readOnly(true)}
	odd := textResult("odd")
	odd.IsError = true
	for name, h := range map[string]func() (*mcpsdk.CallToolResult, error){
		"newer code": func() (*mcpsdk.CallToolResult, error) {
			return nil, &refusal.Refusal{Code: "NewerCode", Path: "p", Message: "m"}
		},
		"plain error":  func() (*mcpsdk.CallToolResult, error) { return nil, errDown },
		"error result": func() (*mcpsdk.CallToolResult, error) { return odd, nil },
		"coded error":  func() (*mcpsdk.CallToolResult, error) { return nil, errors.New("PlanStale: moved") },
		"ambiguous":    func() (*mcpsdk.CallToolResult, error) { return nil, &fleet.AmbiguousError{Kind: "service", ID: "x"} },
		"target":       func() (*mcpsdk.CallToolResult, error) { return nil, &fleet.TargetKeyAmbiguousError{Key: "a/b/c"} },
		"invalid": func() (*mcpsdk.CallToolResult, error) {
			return nil, &fleet.InvalidQueryError{Field: "kind", Value: "x"}
		},
	} {
		res, _, _ := audited(tool, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
			r, err := h()
			return r, nil, err
		})(context.Background(), rawReq(`{}`), nil)
		if r := structuredRefusal(t, res); r == nil || checkNextSteps(r) != "" {
			t.Errorf("%s: %+v (%s)", name, r, checkNextSteps(r))
		}
	}
}
