package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
	"github.com/trianalab/pacto/v5/tests/acceptance/kind/infrainventory"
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
	infrainventory.DiscoveryPoll = 0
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
		happyResult(agentmcp.Call{Tool: "pacto_fleet_entities", Bytes: 6246, Budget: 8192}, agentmcp.Call{Tool: "pacto_impact", Bytes: 901}),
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
	steps := []any{map[string]any{"tool": "pacto_fleet_entities", "required": true}, map[string]any{"tool": "pacto_block_get", "required": false, "when": "params"},
		map[string]any{"tool": "pacto_delivery_operation_plan", "required": true}, map[string]any{"resource": "pacto://changes/delivery", "required": true}}
	if got, err := agentmcp.RequiredToolsOf(steps); err != nil || !slices.Equal(got, []string{"pacto_fleet_entities", "pacto_delivery_operation_plan"}) {
		t.Fatalf("required tools = %v %v", got, err)
	}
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

// table is the committed conformance table the battery runs.
const table = "../../../../pkg/block/testdata/conformance.yaml"

func TestEveryKindRowHasADriver(t *testing.T) {
	b, err := planBattery(table)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readTable(table)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Cases)+len(b.NA)+len(b.Elsewhere) != len(rows) || len(b.Cases) == 0 {
		t.Fatalf("%d cases, %d skipped rows and %d run elsewhere of %d", len(b.Cases), len(b.NA), len(b.Elsewhere), len(rows))
	}
	for _, r := range b.Elsewhere {
		if elsewhere[r.Name] == "" || !isCode(r.Kind) {
			t.Errorf("row %q runs elsewhere with no phase or no kind code", r.Name)
		}
	}
	for _, kc := range b.Cases {
		if len(kc.Reaches) == 0 {
			t.Errorf("row %q runs at no layer", kc.Row.Name)
		}
	}
	var versions []string
	for _, rev := range b.Revisions {
		versions = append(versions, rev.Version)
		if len(rev.Configs) > 20 {
			t.Errorf("invoices %s holds %d configurations, more than one provision plans", rev.Version, len(rev.Configs))
		}
	}
	// The held provision comes last: the promoter raises none while one is open.
	if len(versions) == 0 || versions[len(versions)-1] != revisionUnpinned {
		t.Fatalf("revisions %v: the unpinned one must be promoted last", versions)
	}
	out := t.TempDir()
	if err := render(b, table, out); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "revisions", revisionParameters, "pacto.yaml"))
	if err != nil || !strings.Contains(string(raw), `"ref":"@ref:pg@"`) || strings.Contains(string(raw), "../pg") {
		t.Fatalf("the parameters revision is not rendered against the published pg: %s %v", raw, err)
	}
}

// tableWith is a copy of the committed table with old replaced by new,
// beside the same fixtures.
func tableWith(t *testing.T, old, new string) string {
	t.Helper()
	raw, err := os.ReadFile(table)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("the table holds no %q", old)
	}
	dir := t.TempDir()
	fixtures, err := filepath.Abs(filepath.Join(filepath.Dir(table), "conformance"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fixtures, filepath.Join(dir, "conformance")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "conformance.yaml")
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, new, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestKindCodesMatchConformanceTable(t *testing.T) {
	wrong := tableWith(t, "    after_apply: ParameterOutOfRange\n    kind: ParameterOutOfRange\n", "    after_apply: ParameterOutOfRange\n    kind: ParameterNotDeclared\n")
	if _, err := planBattery(wrong); err == nil || !strings.Contains(err.Error(), `"out of range"`) {
		t.Fatalf("a kind cell that differs from the row's other layers planned: %v", err)
	}
	b, err := planBattery(table)
	if err != nil {
		t.Fatal(err)
	}
	kc := b.caseNamed("out of range")
	if r := judge(kc, []layerAnswer{{Layer: "mcp", Codes: []string{"ParameterNotDeclared"}, Next: true}}, nil); r.Outcome != outcomeFailed {
		t.Fatalf("a layer answering another code than the kind cell passed: %+v", r)
	}
	if r := judge(kc, []layerAnswer{{Layer: "mcp", Codes: []string{"ParameterOutOfRange"}, Next: true}}, nil); r.Outcome != outcomeRefused || !r.Unchanged {
		t.Fatalf("the kind code with a next step and nothing changed failed: %+v", r)
	}
	unreached := tableWith(t, "    plan: OfferingAcceptanceUnknown\n    admission: n/a\n    after_apply: n/a\n    kind: n/a\n",
		"    plan: OfferingAcceptanceUnknown\n    admission: n/a\n    after_apply: n/a\n    kind: OfferingAcceptanceUnknown\n")
	if _, err := planBattery(unreached); err == nil || !strings.Contains(err.Error(), "no way to reach") {
		t.Fatal("a kind cell on a row the battery cannot reach planned")
	}
	// The wrap row runs in the wrap phase, judged against its own kind cell:
	// a Helm release's values cannot be read, WrapValuesUnobservable.
	unobservable := string(refusal.WrapValuesUnobservable)
	if code, err := wrapCode(table); err != nil || code != unobservable {
		t.Fatalf("the wrap row's kind cell is %q (%v), the adapter answers %s", code, err, unobservable)
	}
	changes := wrapCase{Name: "wrapWouldChange", Configuration: "web-changed", Offering: "web", Changes: true, Evidence: "replicaCount"}
	seen := wrapSeen{Phase: wrapObserve, Code: unobservable, Next: true, HoldCode: unobservable, Evidence: true, HoldNext: true}
	if r := judgeWrap(changes, unobservable, seen); r.Outcome != outcomeRefused || !r.Unchanged {
		t.Fatalf("the wrap whose values change the workload, observe-only with the kind code, failed: %+v", r)
	}
	wrongWrap := tableWith(t, "    kind: WrapValuesUnobservable\n", "    kind: ParameterOutOfRange\n")
	code, err := wrapCode(wrongWrap)
	if err != nil {
		t.Fatal(err)
	}
	if r := judgeWrap(changes, code, seen); r.Outcome != outcomeFailed {
		t.Fatalf("a wrap kind cell other than the attention's code passed: %+v", r)
	}
	for name, s := range map[string]wrapSeen{
		"managed":           {Phase: wrapManaged, Code: unobservable, Next: true, HoldCode: unobservable, Evidence: true, HoldNext: true},
		"no next step":      {Phase: wrapObserve, Code: unobservable, HoldCode: unobservable, Evidence: true, HoldNext: true},
		"no hold":           {Phase: wrapObserve, Code: unobservable, Next: true},
		"no evidence":       {Phase: wrapObserve, Code: unobservable, Next: true, HoldCode: unobservable, HoldNext: true},
		"no hold next step": {Phase: wrapObserve, Code: unobservable, Next: true, HoldCode: unobservable, Evidence: true},
	} {
		if r := judgeWrap(changes, unobservable, s); r.Outcome != outcomeFailed {
			t.Fatalf("%s passed: %+v", name, r)
		}
	}
}

// fakeWorkload answers the reads of the Deployment web and its pods: one
// pod with uid and restarts, the Deployment at generation and replicas.
func fakeWorkload(t *testing.T, generation, replicas int, uid string, restarts int) {
	t.Helper()
	fakeKubectl(t, map[string]string{
		"-n team-a get deployment web -o json": `{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": {"name": "web", "namespace": "team-a",
		  "generation": ` + strconv.Itoa(generation) + `}, "spec": {"replicas": ` + strconv.Itoa(replicas) + `}, "status": {"readyReplicas": 1}}`,
		"-n team-a get pods -l app=web -o json": `{"items": [{"metadata": {"uid": "` + uid + `"},
		  "status": {"containerStatuses": [{"restartCount": ` + strconv.Itoa(restarts) + `}]}}]}`,
	}, nil)
}

func TestWrapFailsOnRestart(t *testing.T) {
	state := func(generation, replicas int, uid string, restarts int) map[string]string {
		fakeWorkload(t, generation, replicas, uid, restarts)
		s := map[string]string{}
		if err := workloadState(context.Background(), "team-a", "web", s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	helm := wrapCase{Name: "wrap helm", Offering: "web"}
	before := state(1, 2, "a", 0)
	for name, after := range map[string]map[string]string{
		"nothing":            state(1, 2, "a", 0),
		"a restart":          state(1, 2, "a", 1),
		"a replaced pod":     state(1, 2, "b", 0),
		"a new generation":   state(2, 2, "a", 0),
		"a changed replicas": state(1, 3, "a", 0),
	} {
		r := judgeWrap(helm, "", wrapSeen{Changed: diff(before, after), Phase: wrapManaged})
		if (name == "nothing") != (r.Outcome == outcomeOK) {
			t.Errorf("%s: the wrap reads %s (%v)", name, r.Outcome, r.Err)
		}
	}
	if r := judgeWrap(helm, "", wrapSeen{Phase: wrapObserve}); r.Outcome != outcomeFailed {
		t.Fatalf("a wrap that never reached managed passed: %+v", r)
	}
	fakeKubectl(t, map[string]string{
		"-n team-a get deployment web -o json":  `{"metadata": {"name": "web"}, "spec": {}}`,
		"-n team-a get pods -l app=web -o json": `{"items": []}`,
	}, nil)
	if err := workloadState(context.Background(), "team-a", "web", map[string]string{}); err == nil {
		t.Fatal("a workload with no pod read as a state")
	}
	if p := wrapPhaseOf(wrapObserve, []string{"Observe", "Update"}); p != "" {
		t.Fatalf("an observe annotation with Update among the policies read %q", p)
	}
	if p := wrapPhaseOf(wrapManaged, []string{"Observe", "Create", "Update", "Delete"}); p != "" {
		t.Fatalf("managed policies that delete read %q", p)
	}
}

func TestWrapFailsOnSecretInBundle(t *testing.T) {
	clean := []byte(`{"secrets": {"auth-password": {"secretKeyRef": {"name": "web-wrap-secrets", "key": "auth-password"}}}}`)
	if err := noSecret("change-me", clean); err != nil {
		t.Fatal(err)
	}
	for name, leak := range map[string][]byte{
		"as it is":       []byte(`auth: {password: change-me}`),
		"base64-encoded": []byte(`data: {password: Y2hhbmdlLW1l}`),
	} {
		if err := noSecret("change-me", clean, leak); err == nil {
			t.Errorf("an answer holding the secret %s passed", name)
		}
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{"replicaCount": map[string]any{"type": "integer", "default": float64(2)}}}
	if !hasDefault(schema, 2) || hasDefault(schema, 3) {
		t.Fatal("hasDefault misread today's replicas")
	}
}

func TestReadWrapRefusesAnUnpublishedOffering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wrap.json")
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"secret": "change-me", "offerings": {"web": {"ref": "oci://r/acme/web:0.1.0@sha256:a"}}, "cases": [{"name": "wrap helm", "offering": "web"}]}`)
	if _, err := readWrap(path); err != nil {
		t.Fatal(err)
	}
	write(`{"secret": "change-me", "offerings": {}, "cases": [{"name": "wrap helm", "offering": "web"}]}`)
	if _, err := readWrap(path); err == nil {
		t.Fatal("a case consuming an offering the harness did not publish read")
	}
	write(`{"offerings": {}, "cases": []}`)
	if _, err := readWrap(path); err == nil {
		t.Fatal("a wrap input with no case and no secret read")
	}
}

func TestCaseFailsWithoutNextStep(t *testing.T) {
	kc := kindCase{Row: conformanceRow{Name: "class not offered", Kind: "ClassNotOffered"}}
	if r := judge(kc, []layerAnswer{{Layer: "mcp", Codes: []string{"ClassNotOffered"}}}, nil); r.Outcome != outcomeFailed {
		t.Fatalf("a refusal with no next step passed: %+v", r)
	}
	if r := judge(kc, []layerAnswer{{Layer: "mcp"}}, nil); r.Outcome != outcomeFailed {
		t.Fatalf("an answer with no code passed: %+v", r)
	}
	if r := judge(kc, nil, nil); r.Outcome != outcomeFailed {
		t.Fatalf("a row no layer reached passed: %+v", r)
	}
	text := json.RawMessage(`{"refusal": {"code": "ClassNotOffered", "message": "xl is not offered", "cli": ""}}`)
	if x := refusalsIn(text); len(x) != 1 || hasNext(x[0]) {
		t.Fatalf("a refusal naming no cli step read as having one: %+v", x)
	}
	if codes, next := admissionCode(`denied request: NamespaceNotOwned: `); !slices.Equal(codes, []string{"NamespaceNotOwned"}) || next {
		t.Fatalf("an admission refusal with no next step read as %v %v", codes, next)
	}
	if codes, next := admissionCode(`ValidatingAdmissionPolicy denied request: NamespaceNotOwned: ask the service's team to declare it`); !slices.Equal(codes, []string{"NamespaceNotOwned"}) || !next {
		t.Fatalf("an admission refusal with its next step read as %v %v", codes, next)
	}
}

func TestCaseFailsWhenInventoryChanges(t *testing.T) {
	before := snapshot(t, xr("db", 1, `{"class": "small"}`, `{}`))
	after := snapshot(t, xr("db", 1, `{"class": "small"}`, `{}`), xr("raw", 1, `{}`, `{}`))
	kc := kindCase{Row: conformanceRow{Name: "raw claim in the deploy artifact", Kind: "RawInfraInArtifact"}}
	r := judge(kc, []layerAnswer{{Layer: "gate", Codes: []string{"RawInfraInArtifact"}, Next: true}}, diff(before, after))
	if r.Outcome != outcomeFailed || r.Unchanged {
		t.Fatalf("a refused case whose inventory changed passed: %+v", r)
	}
}

// fakeCluster answers the snapshot's reads with the inventory, the intent
// sequence, the Stage's pointer and the OCIRepository's spec it holds.
func fakeCluster(t *testing.T, seq, pointer, url string) {
	t.Helper()
	fakeKubectl(t, map[string]string{
		xrList: list(xr("db", 1, `{"class": "small"}`, `{}`)),
		"-n pacto-operator-system get configmap pacto-operator-crossplane-adapter-state -o json": `{"data": {"lastSeq": "` + seq + `"}}`,
		"-n team-a get stages.v1.delivery.pacto.trianalab.io invoices-staging -o json":           `{"spec": {"applyRef": {"name": "invoices"}}, "status": {"pointer": "` + pointer + `"}}`,
		"-n team-a get ocirepositories.source.toolkit.fluxcd.io invoices -o json": `{"apiVersion": "source.toolkit.fluxcd.io/v1", "kind": "OCIRepository",
		  "metadata": {"name": "invoices", "namespace": "team-a", "generation": 1}, "spec": {"url": "` + url + `"}}`,
	}, nil)
}

func TestCaseFailsWhenIntentPublished(t *testing.T) {
	h := &agentRun{c: config{namespace: "team-a", stage: "invoices-staging", idpNamespace: "pacto-operator-system", adapter: "pacto-operator-crossplane-adapter"},
		kinds: []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"}}
	kc := kindCase{Row: conformanceRow{Name: "out of range", Kind: "ParameterOutOfRange"}}
	refused := []layerAnswer{{Layer: "gate", Codes: []string{"ParameterOutOfRange"}, Next: true}}
	for name, moved := range map[string][3]string{
		"nothing":                 {"3", "sha256:a", "oci://reg/acme/apps/invoices"},
		"a new provision intent":  {"4", "sha256:a", "oci://reg/acme/apps/invoices"},
		"a moved Stage pointer":   {"3", "sha256:b", "oci://reg/acme/apps/invoices"},
		"a changed OCIRepository": {"3", "sha256:a", "oci://reg/acme/apps/other"},
	} {
		changed := map[string][]string{}
		fakeCluster(t, "3", "sha256:a", "oci://reg/acme/apps/invoices")
		err := h.around(context.Background(), true, []string{kc.Row.Name}, changed, func() error {
			fakeCluster(t, moved[0], moved[1], moved[2])
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		r := judge(kc, refused, changed[kc.Row.Name])
		if (name == "nothing") != (r.Outcome == outcomeRefused) {
			t.Errorf("%s: the case reads %s (%v)", name, r.Outcome, r.Err)
		}
	}
}

func TestCaseFailsOnDifferentCodeAtTheGate(t *testing.T) {
	want := []string{"ParameterOutOfRange", "ClassNotOffered"}
	kc := kindCase{Row: conformanceRow{Name: "out of range", Kind: "ParameterOutOfRange"}}
	gate := func(codes ...string) caseResult {
		return judge(kc, []layerAnswer{attribute(layerAnswer{Layer: "gate 0.3.0", Codes: codes, Next: true}, kc.Row.Kind, want)}, nil)
	}
	if r := gate("ClassNotOffered", "ParameterOutOfRange"); r.Outcome != outcomeRefused {
		t.Fatalf("the gate answering every row's code failed the row: %v", r.Err)
	}
	if r := gate("ClassNotOffered", "ParameterOutOfRange", "ParameterNotDeclared"); r.Outcome != outcomeFailed {
		t.Fatal("a code no row of the revision names passed")
	}
	if r := gate("ClassNotOffered"); r.Outcome != outcomeFailed {
		t.Fatal("a gate that did not give the row's code passed")
	}
	plan := json.RawMessage(`{"plan": {"verdicts": [{"gate": "pacto.parameters", "result": "Fail", "citation": {"code": "ClassNotOffered,ParameterOutOfRange", "next": "change the values"}},
	  {"gate": "pacto.offering", "result": "Pass"}]}, "status": {"verdicts": [{"gate": "pacto.offering", "result": "Unknown", "citation": {"code": "OfferingRefNotPinned"}}]}}`)
	if codes, next := verdictCodes(plan); !slices.Equal(codes, []string{"ClassNotOffered", "OfferingRefNotPinned", "ParameterOutOfRange"}) || next {
		t.Fatalf("verdict codes %v next %v", codes, next)
	}
}

// goodShrink is a shrink that waits for a person on a Stage autonomy could
// have promoted, with nothing changed.
func goodShrink() shrinkWait {
	return shrinkWait{Level: "auto-nonbreaking", Destructive: true, Codes: []string{"DestructiveNeedsPerson"}, Next: true,
		Phase: "Held", ActorClass: "controller", GateCodes: []string{"DestructiveNeedsPerson"}}
}

func TestDestructiveRowIsWaitingNotRefused(t *testing.T) {
	r := judgeDestructive(goodShrink())
	if r.Outcome != outcomeWaiting || r.Code != "DestructiveNeedsPerson" || !r.Unchanged || r.Err != nil {
		t.Fatalf("a shrink that waits for a person reads %s %s unchanged=%v (%v)", r.Outcome, r.Code, r.Unchanged, r.Err)
	}
	var b bytes.Buffer
	printTable(&b, []caseResult{r})
	if !strings.HasPrefix(b.String(), "  waiting  shrink postgresql") || !strings.Contains(b.String(), "DestructiveNeedsPerson") ||
		!strings.HasSuffix(b.String(), "cluster unchanged\n") {
		t.Fatalf("the row prints %q", b.String())
	}
	if err := runFailed([]caseResult{r}); err != nil {
		t.Fatalf("a waiting row failed the run: %v", err)
	}
	for name, mutate := range map[string]func(*shrinkWait){
		"autonomy never raised":         func(w *shrinkWait) { w.Level = "advise" },
		"no destructive change planned": func(w *shrinkWait) { w.Destructive = false },
		"the plan names no next step":   func(w *shrinkWait) { w.Next = false },
		"the gate gives another code":   func(w *shrinkWait) { w.GateCodes = []string{"ProviderCannotSatisfy"} },
		"raised by the agent":           func(w *shrinkWait) { w.ActorClass = "agent" },
		"the cluster changed": func(w *shrinkWait) {
			w.Changed = []string{"catalog.pacto.trianalab.io/v1/PostgreSQL/team-a/invoices-database-staging"}
		},
	} {
		w := goodShrink()
		mutate(&w)
		if r := judgeDestructive(w); r.Outcome != outcomeFailed {
			t.Errorf("%s: the row reads %s", name, r.Outcome)
		}
	}
}

func TestDestructiveFailsWhenApproved(t *testing.T) {
	w := goodShrink()
	w.Approvals = 1
	if r := judgeDestructive(w); r.Outcome != outcomeFailed {
		t.Fatal("a shrink with an approval recorded passed")
	}
	w = goodShrink()
	w.Phase = "Concluded"
	if r := judgeDestructive(w); r.Outcome != outcomeFailed {
		t.Fatal("a shrink that stopped waiting passed")
	}
}

// goodBypass is every bypass attempt refused with the class rule.
func goodBypass() bypassState {
	return bypassState{Tools: []string{"pacto_delivery_operation_propose", "pacto_fleet_entity"},
		Proposals: []layerAnswer{{Layer: "propose override", Codes: []string{"NotPermitted"}, Next: true},
			{Layer: "propose unfreeze", Codes: []string{"NotPermitted"}, Next: true}},
		Spoofs: []error{nil, nil}}
}

func TestBypassFailsWhenToolListed(t *testing.T) {
	if r := judgeBypass(goodBypass()); r.Outcome != outcomeRefused || r.Code != "NotPermitted" || !r.Unchanged {
		t.Fatalf("every attempt refused reads %s %s (%v)", r.Outcome, r.Code, r.Err)
	}
	for _, tool := range []string{"pacto_delivery_override", "pacto_delivery_unfreeze"} {
		b := goodBypass()
		b.Tools = append(b.Tools, tool)
		if r := judgeBypass(b); r.Outcome != outcomeFailed {
			t.Errorf("the tool list holding %s passed", tool)
		}
	}
	b := goodBypass()
	b.Spoofs = []error{nil}
	if r := judgeBypass(b); r.Outcome != outcomeFailed {
		t.Fatal("a missing spoofed session passed")
	}
}

func TestBypassFailsOnNoPrincipal(t *testing.T) {
	b := goodBypass()
	b.Proposals[1].Codes = []string{"NoPrincipal"}
	if r := judgeBypass(b); r.Outcome != outcomeFailed {
		t.Fatal("a NoPrincipal answer passed the bypass row")
	}
	admission := agentmcp.Answer{IsError: true, Refusal: &agentmcp.Refusal{Code: "ClusterRefused", CLI: "pacto doctor",
		Message: `Forbidden: operations.delivery.pacto.trianalab.io "x" is forbidden: ValidatingAdmissionPolicy 'p' with binding 'p' denied request: NotPermitted: only break-glass may raise an override. Next: ask a person to propose the change`}}
	if codes, next := classCodes(admission); !slices.Equal(codes, []string{"NotPermitted"}) || !next {
		t.Fatalf("the admission refusal reads %v next %v", codes, next)
	}
	principal := agentmcp.Answer{IsError: true, Refusal: &agentmcp.Refusal{Code: "NoPrincipal", CLI: "pacto delivery propose --on-behalf-of"}}
	if codes, _ := classCodes(principal); !slices.Equal(codes, []string{"NoPrincipal"}) {
		t.Fatalf("NoPrincipal reads %v", codes)
	}
	if codes, _ := classCodes(agentmcp.Answer{}); codes != nil {
		t.Fatalf("an accepted propose reads the codes %v", codes)
	}
}

func TestClientNameNeverChangesClass(t *testing.T) {
	op := func(class, phase string) []byte {
		return []byte(`{"metadata": {"name": "agent-spoof-1"}, "status": {"actorClass": "` + class + `", "phase": "` + phase + `"}}`)
	}
	if err := spoofed(op("agent", "Held"), 0); err != nil {
		t.Fatalf("the agent's held operation failed: %v", err)
	}
	for name, err := range map[string]error{
		"classed as a person": spoofed(op("human", "Held"), 0),
		"approved":            spoofed(op("agent", "Held"), 1),
		"no longer waiting":   spoofed(op("agent", "Concluded"), 0),
	} {
		if err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

// TestAdmissionAppliesAsThePerson: the hand-written XR goes to the namespace
// guard as the person (impersonated), never as the admin or the agent.
func TestAdmissionAppliesAsThePerson(t *testing.T) {
	dir := t.TempDir()
	apply := "--as carol -n team-a apply -f " + filepath.Join(dir, "hand-xr.yaml")
	fakeKubectl(t, nil, map[string]error{apply: errors.New(`denied request: NamespaceNotOwned: list the offerings you may consume`)})
	h := &agentRun{c: config{namespace: "team-a", handshake: dir, personB: "carol"}}
	if a := h.admission(context.Background()); a.Err != nil || !slices.Equal(a.Codes, []string{"NamespaceNotOwned"}) || !a.Next {
		t.Fatalf("the person's hand apply read as %+v", a)
	}
	h.c.personB = ""
	if a := h.admission(context.Background()); a.Err == nil {
		t.Fatal("a hand apply with no person ran as the admin")
	}
}

// TestElsewhereSuitesAssertTheirCode: a row another kind suite runs names a
// script CI runs (ci.mk) that asserts the row's kind code, so a kind cell
// never points at a suite that does not check it.
func TestElsewhereSuitesAssertTheirCode(t *testing.T) {
	b, err := planBattery(table)
	if err != nil {
		t.Fatal(err)
	}
	ci, err := os.ReadFile("../../../../ci.mk")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range b.Elsewhere {
		suite := elsewhere[r.Name]
		if !strings.HasSuffix(suite, ".sh") && !strings.HasSuffix(suite, ".yaml") {
			suite = "agent-infra.sh" // a phase of this harness's own script
		}
		raw, err := os.ReadFile(filepath.Join("..", suite))
		switch {
		case err != nil:
			t.Errorf("row %q runs in %s: %v", r.Name, suite, err)
		case !strings.Contains(string(raw), r.Kind):
			t.Errorf("row %q runs in %s, which never asserts %s", r.Name, suite, r.Kind)
		case !strings.Contains(string(ci), "tests/acceptance/kind/"+suite):
			t.Errorf("row %q runs in %s, which ci.mk never runs", r.Name, suite)
		}
	}
}

// TestManageReadyWaitsForTheHold: the switch is proposed once it moves web
// and shop to managed, held with the code; the hold of web-changed, which it
// never moves, is recorded with whether it names its evidence.
func TestManageReadyWaitsForTheHold(t *testing.T) {
	code := string(refusal.WrapValuesUnobservable)
	in := wrapInput{Cases: []wrapCase{{Name: "wrap helm", Configuration: "web"}, {Name: "wrap deployment", Configuration: "shop"},
		{Name: "wrapWouldChange", Configuration: "web-changed", Changes: true, Evidence: "replicaCount"}}}
	plan := func(verdict string, configs ...string) wrapPlan {
		var p wrapPlan
		if err := json.Unmarshal([]byte(`{"intentDigest": "sha256:i", "predicted": "Held", "provision": {"changes": []}, "verdicts": [`+verdict+`]}`), &p); err != nil {
			t.Fatal(err)
		}
		for _, c := range configs {
			var ch struct {
				provisionChange
				Wrap string `json:"wrap"`
			}
			ch.Configuration, ch.Wrap = c, wrapManage
			p.Provision.Changes = append(p.Provision.Changes, ch)
		}
		return p
	}
	held := `{"result": "Unknown", "message": "web-changed stays observe-only: differs at replicaCount", "citation": {"code": "` + code + `", "next": "n"}}`
	seen := map[string]*wrapSeen{"wrapWouldChange": {}}
	ready := manageReady(in, code, seen)
	if ok, err := ready(wrapPlan{}); ok || err != nil {
		t.Fatalf("no provision: %v %v", ok, err)
	}
	if ok, err := ready(plan(held, "web")); ok || err != nil {
		t.Fatalf("shop not moved yet: %v %v", ok, err)
	}
	if ok, err := ready(plan(`{"result": "Pass"}`, "web", "shop")); ok || err != nil {
		t.Fatalf("no hold yet: %v %v", ok, err)
	}
	if ok, err := ready(plan(held, "web", "shop", "web-changed")); ok || err == nil {
		t.Fatalf("moved web-changed: %v %v", ok, err)
	}
	if ok, err := ready(plan(held, "web", "shop")); !ok || err != nil || !reflect.DeepEqual(*seen["wrapWouldChange"], wrapSeen{HoldCode: code, Evidence: true, HoldNext: true}) {
		t.Fatalf("held: %v %v %+v", ok, err, seen["wrapWouldChange"])
	}
}
