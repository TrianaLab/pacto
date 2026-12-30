package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// canonicalSurfaces serves the canonical fleet to the CLI (through
// buildQuery), an MCP session and the dashboard API.
func canonicalSurfaces(t *testing.T) (cli func(args ...string) string, mcp func(tool string, args map[string]any) string, dash func(path string) string) {
	t.Helper()
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) { return q, nil }
	src := func(context.Context) (*fleet.Query, error) { return q, nil }
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: src}})
	expect(t, err == nil, "server: %v", err)
	session := sessionOn(t, server)
	h := dashboard.NewServer(dashboard.Options{Fleet: src}).APIHandler()
	cli = func(args ...string) string {
		t.Helper()
		root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
		root.SetArgs(append(args, "--output-format", "json"))
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&bytes.Buffer{})
		expect(t, root.Execute() == nil, "pacto %v: %s", args, out.String())
		return out.String()
	}
	mcp = func(tool string, args map[string]any) string {
		t.Helper()
		text, isErr := callText(t, session, tool, full(args)) // past an agent's summary cap, as every parity test compares
		expect(t, !isErr, "%s: %s", tool, text)
		return text
	}
	return cli, mcp, func(path string) string { return routeBody(t, h, context.Background(), path) }
}

// rowFacts is what the three surfaces must agree on for one entity: its
// key, category, family, canonical facts and implementation.
type rowFacts struct {
	Key            string                        `json:"key"`
	Category       string                        `json:"category"`
	Family         string                        `json:"family"`
	Canonical      *fleet.CanonicalFacts         `json:"canonical"`
	Implementation *fleet.OfferingImplementation `json:"implementation"`
}

func decodeAs[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	expect(t, json.Unmarshal([]byte(body), &v) == nil, "decode %s", body)
	return v
}

// TestCanonicalOfferingParity: pacto fleet offerings -o json, pacto_fleet_get
// and /api/fleet/entities/offering answer one offering's interface, adapters
// with their conformance, joined resources and consumer portability alike.
func TestCanonicalOfferingParity(t *testing.T) {
	cli, mcp, dash := canonicalSurfaces(t)
	rows := decodeAs[struct {
		Offerings []rowFacts `json:"offerings"`
	}](t, cli("fleet", "offerings")).Offerings
	i := slices.IndexFunc(rows, func(r rowFacts) bool { return r.Key == "postgresql" })
	expect(t, i >= 0, "no postgresql row: %+v", rows)
	fromCLI := rows[i]
	fromMCP := decodeAs[struct {
		Entity rowFacts `json:"entity"`
	}](t, mcp("pacto_fleet_get", map[string]any{"offering": "postgresql"})).Entity
	fromDash := decodeAs[struct {
		Entity rowFacts `json:"entity"`
	}](t, dash("/api/fleet/entities/offering?key=postgresql")).Entity
	expect(t, fromCLI.Implementation != nil && len(fromCLI.Implementation.Adapters) == 5 && fromCLI.Implementation.Portability.NonPortable == 1,
		"the CLI row carries no implementation: %+v", fromCLI)
	asJSON := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	expect(t, reflect.DeepEqual(fromCLI, fromMCP), "CLI and MCP differ:\n%s\n%s", asJSON(fromCLI), asJSON(fromMCP))
	expect(t, reflect.DeepEqual(fromCLI, fromDash), "CLI and dashboard differ:\n%s\n%s", asJSON(fromCLI), asJSON(fromDash))
}

// TestCanonicalKindsAndTaxonomyParity: one filter answers the same rows on
// every surface: the adapters as their own kind, and the interfaces,
// adapters and offerings of family relational.
func TestCanonicalKindsAndTaxonomyParity(t *testing.T) {
	cli, mcp, dash := canonicalSurfaces(t)
	type list struct {
		Entities []rowFacts `json:"entities"`
	}
	for _, c := range []struct {
		name  string
		cli   []string
		args  map[string]any
		route string
		want  int
	}{
		{"adapters", []string{"fleet", "entities", "--kind", "adapter"}, map[string]any{"kind": "adapter"}, "/api/fleet/entities?kinds=adapter", 2},
		{"family relational", []string{"fleet", "entities", "--family", "relational"}, map[string]any{"family": "relational"}, "/api/fleet/entities?family=relational", 4},
		{"interfaces of category database", []string{"fleet", "entities", "--kind", "interface", "--category", "database"}, map[string]any{"kind": "interface", "category": "database"},
			"/api/fleet/entities?kinds=interface&category=database", 1},
	} {
		fromCLI := decodeAs[list](t, cli(c.cli...)).Entities
		fromMCP := decodeAs[list](t, mcp("pacto_fleet_entities", c.args)).Entities
		fromDash := decodeAs[list](t, dash(c.route)).Entities
		expect(t, len(fromCLI) == c.want, "%s: CLI answered %+v", c.name, fromCLI)
		expect(t, reflect.DeepEqual(fromCLI, fromMCP) && reflect.DeepEqual(fromCLI, fromDash), "%s differs:\ncli %+v\nmcp %+v\ndashboard %+v", c.name, fromCLI, fromMCP, fromDash)
	}
	offerings := decodeAs[struct {
		Offerings []rowFacts `json:"offerings"`
	}](t, cli("fleet", "offerings", "--category", "database")).Offerings
	expect(t, len(offerings) == 1 && offerings[0].Key == "postgresql", "offerings of category database: %+v", offerings)
}

// TestFleetOfferingsPrintsImplementation: the offering table names the
// interface with its category and family, each adapter with where it is
// bound and its conformance, the joined resources and the portability of
// the consumers, a non-portable one with its first reason.
func TestFleetOfferingsPrintsImplementation(t *testing.T) {
	canonicalSurfaces(t)
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	root.SetArgs([]string{"fleet", "offerings"})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	expect(t, root.Execute() == nil, "pacto fleet offerings")
	for _, want := range []string{"implements postgresql 1.0.0 (database/relational)", "adapter awsRds (every environment) conformant",
		"adapter awsRds (production, class small) conformant", "(dev) unknown: this view holds no revision", "1 existing resources joined, portable",
		"portability: 2 consumer configurations portable, 1 not portable", "orders db: OFFERING_NOT_PORTABLE"} {
		expect(t, strings.Contains(out.String(), want), "no %q in\n%s", want, out.String())
	}
	lines := implementationLines(&fleet.OfferingImplementation{Interface: fleet.ImplementedInterface{Name: "queue"}, Unread: "the producers file does not read: bad"})
	expect(t, slices.Equal(lines[:2], []string{"implements queue, interface not read", "adapters unknown: the producers file does not read: bad"}), "%v", lines)
	expect(t, implementationLines(nil) == nil, "an offering with no interface prints lines")
}

// TestCanonicalNeverServiceOnSurfaces walks every listing of the CLI, MCP
// and the dashboard: each entity kind, search, the overview, attention and
// the map. None names an interface or adapter, which list as their own
// kinds alone.
func TestCanonicalNeverServiceOnSurfaces(t *testing.T) {
	cli, mcp, dash := canonicalSurfaces(t)
	type list struct {
		Entities []rowFacts `json:"entities"`
	}
	var keys []string
	for _, r := range decodeAs[list](t, cli("fleet", "entities", "--kind", "interface")).Entities {
		keys = append(keys, r.Key)
	}
	for _, r := range decodeAs[list](t, cli("fleet", "entities", "--kind", "adapter")).Entities {
		keys = append(keys, r.Key)
	}
	expect(t, len(keys) == 3, "canonical keys %v", keys)
	answers := map[string]string{
		"cli search": cli("fleet", "search"), "mcp search": mcp("pacto_fleet_search", map[string]any{}), "dashboard search": dash("/api/fleet/services"),
		"cli overview": cli("fleet", "overview"), "mcp overview": mcp("pacto_fleet_attention", map[string]any{"summary": true}), "dashboard overview": dash("/api/fleet/overview"),
		"cli attention": cli("fleet", "attention"), "mcp attention": mcp("pacto_fleet_attention", map[string]any{}), "dashboard attention": dash("/api/fleet/attention"),
		"cli map": cli("fleet", "map"), "mcp map": mcp("pacto_fleet_map", map[string]any{}), "dashboard map": dash("/api/fleet/map"),
		"cli entities": cli("fleet", "entities"), "mcp entities": mcp("pacto_fleet_entities", map[string]any{}), "dashboard entities": dash("/api/fleet/entities"),
	}
	for _, k := range fleet.EntityKinds() {
		if k == string(fleet.KindInterface) || k == string(fleet.KindAdapter) {
			continue
		}
		answers["cli "+k] = cli("fleet", "entities", "--kind", k)
		answers["mcp "+k] = mcp("pacto_fleet_entities", map[string]any{"kind": k})
		answers["dashboard "+k] = dash("/api/fleet/entities?kinds=" + k)
	}
	for _, name := range []string{"cli search", "mcp search", "dashboard search", "cli service", "mcp service", "dashboard service"} {
		expect(t, strings.Contains(answers[name], "registry.acme.io/orders"), "%s lists no service at all: %s", name, answers[name])
	}
	for name, body := range answers {
		for _, k := range keys {
			expect(t, !strings.Contains(body, `"`+k+`"`), "%s names %s", name, k)
		}
	}
}
