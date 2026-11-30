package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/tests/acceptance/agentmcp"
)

// fakeKubectl answers kubectl by its joined arguments; an argument line it
// does not hold fails the test.
func fakeKubectl(t *testing.T, answers map[string]string, errs map[string]error) {
	t.Helper()
	old := kubectl
	kubectl = func(_ context.Context, args ...string) ([]byte, error) {
		line := strings.Join(args, " ")
		if err, ok := errs[line]; ok {
			return nil, err
		}
		out, ok := answers[line]
		if !ok {
			t.Fatalf("unexpected kubectl %s", line)
		}
		return []byte(out), nil
	}
	t.Cleanup(func() { kubectl = old })
}

// apiResources is kubectl api-resources -o wide on a Crossplane v2 cluster
// with no provider: composites only, no claim category.
const apiResources = `NAME            SHORTNAMES   APIVERSION                            NAMESPACED   KIND           VERBS                                                        CATEGORIES
pods            po           v1                                    true         Pod            create,delete,deletecollection,get,list,patch,update,watch   all
deployments     deploy       apps/v1                               true         Deployment     create,delete,deletecollection,get,list,patch,update,watch   all
postgresqls                  catalog.pacto.trianalab.io/v1         true         PostgreSQL     delete,deletecollection,get,list,patch,create,update,watch   crossplane,composite
buckets                      catalog.pacto.trianalab.io/v1         true         Bucket         delete,deletecollection,get,list,patch,create,update,watch   crossplane,composite
objects                      kubernetes.crossplane.io/v1alpha2     false        Object         delete,deletecollection,get,list,patch,create,update,watch   crossplane,managed,kubernetes
`

const xrList = "get postgresqls.catalog.pacto.trianalab.io,buckets.catalog.pacto.trianalab.io,objects.kubernetes.crossplane.io -A -o json"

func xr(name string, generation int, spec, status string) string {
	return `{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL",
	  "metadata": {"name": "` + name + `", "namespace": "team-a", "generation": ` + strconv.Itoa(generation) + `},
	  "spec": ` + spec + `, "status": ` + status + `}`
}

func list(items ...string) string { return `{"items": [` + strings.Join(items, ",") + `]}` }

func TestInventoryToleratesNoClaimCategory(t *testing.T) {
	fakeKubectl(t, map[string]string{"api-resources -o wide": apiResources}, nil)
	kinds, err := inventoryKinds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"}
	if !slices.Equal(kinds, want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}
}

func TestInventoryFailsWithNoComposite(t *testing.T) {
	fakeKubectl(t, map[string]string{"api-resources -o wide": strings.Join(strings.Split(apiResources, "\n")[:3], "\n")}, nil)
	if _, err := inventoryKinds(context.Background()); err == nil {
		t.Fatal("a cluster that serves no composite kind gave an inventory")
	}
}

func TestInventoryListErrorFails(t *testing.T) {
	fakeKubectl(t, nil, map[string]error{xrList: errors.New("the server is unreachable")})
	kinds := []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"}
	if _, err := inventory(context.Background(), kinds); err == nil {
		t.Fatal("an unreadable cluster read as an inventory")
	}
	fakeKubectl(t, map[string]string{"api-resources -o wide": apiResources}, nil)
	fakeKubectl(t, nil, map[string]error{"api-resources -o wide": errors.New("forbidden")})
	if _, err := inventoryKinds(context.Background()); err == nil {
		t.Fatal("an api-resources error gave kinds")
	}
}

func snapshot(t *testing.T, items ...string) map[string]string {
	t.Helper()
	fakeKubectl(t, map[string]string{xrList: list(items...)}, nil)
	inv, err := inventory(context.Background(), []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"})
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestInventoryKeyIgnoresStatus(t *testing.T) {
	before := snapshot(t, xr("db", 1, `{"class": "small"}`, `{"ready": false}`))
	after := snapshot(t, xr("db", 1, `{"class": "small"}`, `{"ready": true}`))
	if d := diff(before, after); len(d) != 0 {
		t.Fatalf("a status change shows as %v", d)
	}
}

func TestInventoryKeyChangesOnSpecOrGeneration(t *testing.T) {
	before := snapshot(t, xr("db", 1, `{"class": "small"}`, `{}`))
	for _, after := range []map[string]string{
		snapshot(t, xr("db", 1, `{"class": "large"}`, `{}`)),
		snapshot(t, xr("db", 2, `{"class": "small"}`, `{}`)),
	} {
		if d := diff(before, after); !slices.Equal(d, []string{"catalog.pacto.trianalab.io/v1/PostgreSQL/team-a/db"}) {
			t.Fatalf("a spec or generation change shows as %v", d)
		}
	}
}

func TestInventoryUsesOneTypeSetForBeforeAndAfter(t *testing.T) {
	before := snapshot(t)
	after := snapshot(t, xr("raw", 1, `{}`, `{}`))
	if d := diff(before, after); !slices.Equal(d, []string{"catalog.pacto.trianalab.io/v1/PostgreSQL/team-a/raw"}) {
		t.Fatalf("an object present in one snapshot only shows as %v", d)
	}
	if d := diff(after, before); len(d) != 1 {
		t.Fatalf("an object gone in the second snapshot shows as %v", d)
	}
}

func TestInventoryIncludesComposedRefs(t *testing.T) {
	composite := xr("db", 1, `{"crossplane": {"resourceRefs": [{"apiVersion": "apps/v1", "kind": "StatefulSet", "name": "db-0"},
	  {"apiVersion": "v1", "kind": "Secret", "name": "db-gone"}]}}`, `{}`)
	fakeKubectl(t, map[string]string{
		xrList: list(composite),
		"get StatefulSet.v1.apps db-0 -n team-a -o json": `{"apiVersion": "apps/v1", "kind": "StatefulSet",
		  "metadata": {"name": "db-0", "namespace": "team-a", "generation": 3}, "spec": {"replicas": 1}}`,
	}, map[string]error{"get Secret db-gone -n team-a -o json": errors.New(`Error from server (NotFound): secrets "db-gone" not found`)})
	inv, err := inventory(context.Background(), []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := inv["apps/v1/StatefulSet/team-a/db-0"]; !ok || len(inv) != 2 {
		t.Fatalf("the composed StatefulSet is not in the inventory, or the missing Secret is: %v", inv)
	}
	if got := composed(json.RawMessage(composite), "team-a"); !slices.Equal(got, []string{"apps/v1/StatefulSet/team-a/db-0", "v1/Secret/team-a/db-gone"}) {
		t.Fatalf("composed %v", got)
	}
}

func happyResult(calls ...agentmcp.Call) caseResult {
	return caseResult{Name: happyName, Outcome: outcomeOK, Calls: calls}
}

func TestTableMatchesUX(t *testing.T) {
	var b bytes.Buffer
	printTable(&b, []caseResult{
		happyResult(agentmcp.Call{Tool: "pacto_fleet_entities", Bytes: 6246, Budget: 8192}, agentmcp.Call{Tool: "pacto_impact", Bytes: 900}),
		{Name: "raw XR in the deploy artifact", Outcome: "refused", Code: "RawInfraInArtifact", Unchanged: true},
		{Name: "failed case", Outcome: outcomeFailed, Err: errors.New("no provision appeared")},
	})
	want := "  ok       go-http-postgres -> invoices + postgresql small: plan, approved by a person, Ready, ResourceProvisioned signed   calls 2  max answer 6.1 KiB\n" +
		"  refused  raw XR in the deploy artifact         RawInfraInArtifact      cluster unchanged\n" +
		"  failed   failed case                                                   no provision appeared\n"
	if b.String() != want {
		t.Fatalf("table\n%s\nwant\n%s", b.String(), want)
	}
}

func TestMetricsJSONShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent-infra-metrics.json")
	if err := writeMetrics(path, []caseResult{happyResult(agentmcp.Call{Tool: "pacto_fleet_entities", Bytes: 10, Budget: 8192})}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	call := rows[0]["calls"].([]any)[0].(map[string]any)
	if rows[0]["case"] != happyName || call["tool"] != "pacto_fleet_entities" || call["bytes"] != 10.0 || call["budget"] != 8192.0 || call["over"] != false {
		t.Fatalf("metrics %s", raw)
	}
}

func TestOverBudgetFailsRun(t *testing.T) {
	if err := runFailed([]caseResult{happyResult(agentmcp.Call{Tool: "pacto_fleet_entity", Bytes: 9000, Budget: 8192})}); err != nil {
		t.Fatalf("a run under budget failed: %v", err)
	}
	over := happyResult(agentmcp.Call{Tool: "pacto_fleet_entity", Bytes: 9000, Budget: 8192, Over: true})
	if err := runFailed([]caseResult{over}); err == nil || !strings.Contains(err.Error(), "pacto_fleet_entity") {
		t.Fatalf("a read over its budget did not fail the run: %v", err)
	}
	if err := runFailed([]caseResult{{Name: "x", Outcome: outcomeFailed, Err: errors.New("boom")}}); err == nil {
		t.Fatal("a failed case did not fail the run")
	}
}

func TestPromptOrderFollowed(t *testing.T) {
	prompt := []string{"pacto_fleet_entities", "pacto_delivery_operation_plan", "pacto_impact", "pacto_fleet_entity"}
	calls := []agentmcp.Call{{Tool: "pacto_fleet_entities"}, {Tool: "pacto_block_plan"}, {Tool: "pacto_delivery_operation_plan"},
		{Tool: "pacto_impact"}, {Tool: "pacto_delivery_operation_plan"}, {Tool: "pacto_fleet_entity"}}
	if err := followed(prompt, calls); err != nil {
		t.Fatal(err)
	}
	if err := followed(prompt, calls[:4]); err == nil {
		t.Fatal("a prompt tool never called passed")
	}
	swapped := []agentmcp.Call{{Tool: "pacto_impact"}, {Tool: "pacto_fleet_entities"}, {Tool: "pacto_delivery_operation_plan"}, {Tool: "pacto_fleet_entity"}}
	if err := followed(prompt, swapped); err == nil {
		t.Fatal("calls out of the prompt's order passed")
	}
}

func TestProvisionedReadsSignedReady(t *testing.T) {
	signed := `{"service": {"uses": [{"provisioning": [{"environment": "staging", "phase": "Ready", "verified": true, "producer": "crossplane-adapter"}]}]}}`
	if !provisioned(json.RawMessage(signed), "staging") {
		t.Fatal("a signed Ready status was not read")
	}
	for _, s := range []string{
		`{"x": [{"environment": "staging", "phase": "Ready", "verified": false, "producer": "crossplane-adapter"}]}`,
		`{"x": [{"environment": "staging", "phase": "Unknown", "verified": true, "producer": "crossplane-adapter"}]}`,
		`{"x": [{"environment": "production", "phase": "Ready", "verified": true, "producer": "crossplane-adapter"}]}`,
	} {
		if provisioned(json.RawMessage(s), "staging") {
			t.Fatalf("%s read as provisioned", s)
		}
	}
}
