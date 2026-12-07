package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestFleetGetOffering: pacto_fleet_get on an offering answers its detail,
// the implementation of the interface it implements under entity; with
// none of service, target and offering it refuses.
func TestFleetGetOffering(t *testing.T) {
	s := repoSession(t, fleet.NewQuery(testutil.CanonicalFleet(t)), FleetOptions{})
	res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_get", Arguments: map[string]any{"offering": "postgresql", "detail": detailFull}})
	if err != nil || res.IsError {
		t.Fatalf("%v %s", err, contentText(res))
	}
	var d fleet.EntityDetail
	if err := json.Unmarshal([]byte(contentText(res)), &d); err != nil || d.Entity.Implementation == nil || d.Entity.Implementation.Interface.Name != "postgresql" {
		t.Fatalf("detail = %+v, %v", d.Entity, err)
	}
	res, _ = s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_get", Arguments: map[string]any{}})
	if !res.IsError || !strings.Contains(contentText(res), "'offering'") {
		t.Fatalf("no subject: %s", contentText(res))
	}
}

// TestFleetEntitiesTaxonomy: category and family narrow the list to the
// interfaces, adapters and offerings so classified, every kind of them
// when no kind is named.
func TestFleetEntitiesTaxonomy(t *testing.T) {
	s := repoSession(t, fleet.NewQuery(testutil.CanonicalFleet(t)), FleetOptions{})
	m, errText := entitiesCall(t, s, map[string]any{"category": "database", "family": "relational", "detail": detailFull})
	if errText != "" || m["total"] != float64(4) {
		t.Fatalf("%v %s", m, errText)
	}
	if _, errText := entitiesCall(t, s, map[string]any{"kind": "service", "category": "database"}); !strings.Contains(errText, "does not apply") {
		t.Fatalf("category on services: %s", errText)
	}
}
