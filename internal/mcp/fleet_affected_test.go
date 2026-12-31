package mcp

import (
	"context"
	"fmt"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

func TestAffectedToolSchema(t *testing.T) {
	tl := listTools(t, mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t))}}))["pacto_fleet_affected"]
	if tl == nil {
		t.Fatal("pacto_fleet_affected is not registered")
	}
	props := schemaProps(tl)
	for _, p := range []string{"query", "status", "running", "max_scan_age", "cursor", "page_size", "detail"} {
		if props[p] == nil {
			t.Errorf("no %s property", p)
		}
	}
	if req := fmt.Sprint(tl.InputSchema.(map[string]any)["required"]); req != "[query]" {
		t.Errorf("required = %s", req)
	}
	if tl.Annotations == nil || !tl.Annotations.ReadOnlyHint {
		t.Error("the tool must be read-only")
	}
}

// TestAffectedTool: a page at a time with nextCursor, the summary of the
// whole answer on every page; a malformed query or scan age is refused.
func TestAffectedTool(t *testing.T) {
	session := connectFleetServer(t, buildFleetQuery(t), nil)
	call := func(args map[string]any) (*mcpsdk.CallToolResult, string) {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_affected", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return res, contentText(res)
	}
	var first struct {
		fleet.AffectedAnswer
		NextCursor string `json:"nextCursor"`
	}
	res, _ := call(map[string]any{"query": "openssl@*", "page_size": 1})
	decode(t, res, &first)
	if len(first.Items) != 1 || first.Total != 2 || first.NextCursor == "" || first.Summary.UnknownByReason[vuln.ReasonNoSbom] != 2 {
		t.Fatalf("first page = %+v", first)
	}
	var second struct {
		fleet.AffectedAnswer
		NextCursor string `json:"nextCursor"`
	}
	res, _ = call(map[string]any{"query": "openssl@*", "page_size": 1, "cursor": first.NextCursor})
	decode(t, res, &second)
	if len(second.Items) != 1 || second.NextCursor != "" || second.Items[0].Service == first.Items[0].Service {
		t.Errorf("second page = %+v", second)
	}
	res, _ = call(map[string]any{"query": "openssl@*", "status": []string{"unknown"}, "running": true, "max_scan_age": "72h"})
	if res.IsError {
		t.Errorf("filters refused: %s", contentText(res))
	}
	for _, args := range []map[string]any{
		{"query": "openssl@*", "max_scan_age": "soon"},
		{"query": "openssl@not a range"},
		{"query": "openssl@*", "cursor": "garbage"},
		{"query": "openssl@*", "page_size": 501},
	} {
		if res, text := call(args); !res.IsError {
			t.Errorf("%v: want an error, got %s", args, text)
		}
	}
}

// TestAffectedToolInstallationScanAge: a call that names no scan age gets
// the installation's vulnerabilities.scanMaxAge, and one that names it wins.
func TestAffectedToolInstallationScanAge(t *testing.T) {
	cfg := func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		return &fleet.InstallationDeclared{ScanMaxAge: 72 * time.Hour}, fleet.SourceState{}
	}
	h := fleetAffectedHandler(buildFleetQuery(t), cfg, nil)
	for args, want := range map[string]string{"": "72h", "24h": "24h"} {
		res, _, err := h(t.Context(), nil, fleetAffectedArgs{Query: "openssl@*", MaxScanAge: args})
		if err != nil {
			t.Fatal(err)
		}
		var got fleet.AffectedAnswer
		if decode(t, res, &got); got.MaxScanAge != want {
			t.Errorf("max_scan_age %q: the answer applied %q, want %s", args, got.MaxScanAge, want)
		}
	}
}

// TestAffectedToolReadsWiredGates: with a gates reader wired, the answer is
// judged by what it read (here, a reason it read none), never by the default
// unread verdict.
func TestAffectedToolReadsWiredGates(t *testing.T) {
	const reason = "the cluster refused the Stage list"
	h := fleetAffectedHandler(buildFleetQuery(t), nil, func(context.Context) delivery.AffectedGates {
		return delivery.AffectedGates{Unread: reason}
	})
	res, _, err := h(t.Context(), nil, fleetAffectedArgs{Query: "openssl@*"})
	if err != nil {
		t.Fatal(err)
	}
	var got fleet.AffectedAnswer
	if decode(t, res, &got); got.GatesUnread != reason {
		t.Errorf("gatesUnread = %q, want the wired reader's %q", got.GatesUnread, reason)
	}
}
