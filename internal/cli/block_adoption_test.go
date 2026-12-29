package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const adoptCLIDigest = "sha256:9f2c000000000000000000000000000000000000000000000000000000000000"

func adoptObj(apiVersion, kind, ns, name string, fields map[string]any) *unstructured.Unstructured {
	o := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{"namespace": ns, "name": name}}}
	for k, v := range fields {
		o.Object[k] = v
	}
	return o
}

// adoptionCluster is a cluster with the Application payments/payments
// declaring the OCI switch, its managed Stage and the adopt waiting for a
// person, plus extra objects.
func adoptionCluster(extra ...runtime.Object) func() (dynamic.Interface, error) {
	return func() (dynamic.Interface, error) {
		lists := map[schema.GroupVersionResource]string{
			{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"}:             "ApplicationList",
			{Group: "argoproj.io", Version: "v1alpha1", Resource: "appprojects"}:              "AppProjectList",
			{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Resource: "kustomizations"}: "KustomizationList",
			{Group: "helm.toolkit.fluxcd.io", Version: "v2", Resource: "helmreleases"}:        "HelmReleaseList",
			{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "gitrepositories"}:   "GitRepositoryList",
			{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}:         "StageList",
			{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "operations"}:     "OperationList",
		}
		app := adoptObj("argoproj.io/v1alpha1", "Application", "payments", "payments", map[string]any{
			"spec":   map[string]any{"project": "payments", "source": map[string]any{"repoURL": "https://git.acme.internal/payments.git", "targetRevision": "main", "path": "deploy/"}},
			"status": map[string]any{"resources": []any{map[string]any{"kind": "Deployment", "namespace": "payments", "name": "payments"}}}})
		app.SetAnnotations(map[string]string{delivery.AnnotationDelivery: delivery.DeliveryOCI})
		objs := append([]runtime.Object{app,
			adoptObj("argoproj.io/v1alpha1", "AppProject", "payments", "payments", map[string]any{"spec": map[string]any{"sourceRepos": []any{"oci://ghcr.io/acme/*"}}}),
			adoptObj("delivery.pacto.trianalab.io/v1", "Stage", "payments", "payments-staging", map[string]any{
				"spec": map[string]any{"service": map[string]any{"name": "payments"}, "environment": "staging", "applyRef": map[string]any{"kind": "Application", "name": "payments"}}}),
			adoptObj("delivery.pacto.trianalab.io/v1", "Operation", "payments", "payments-staging-adopt-1", map[string]any{
				"spec": map[string]any{"type": delivery.TypeAdopt, "stage": "payments-staging", "facet": "source", "reason": "add pacto.trianalab.io/delivery: oci to Application payments in namespace payments",
					"source": map[string]any{"from": map[string]any{"kind": "git", "url": "https://git.acme.internal/payments.git", "revision": "main", "path": "deploy/"},
						"to": map[string]any{"kind": "oci", "url": "oci://ghcr.io/acme/payments-deploy", "revision": adoptCLIDigest, "path": "."}}},
				"status": map[string]any{"phase": "Held", "plan": map[string]any{"objects": map[string]any{"addedCount": int64(0), "unchanged": int64(1), "completeness": "complete"}}}}),
		}, extra...)
		return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...), nil
	}
}

func adoptionDeps(extra ...runtime.Object) deps {
	d := defaultDeps()
	d.served = func(*rest.Config, string) (bool, error) { return true, nil }
	d.newDynamic = adoptionCluster(extra...)
	return d
}

// TestAdoptPlanTextMatchesUX: the text plan reads as the issue's UX: the
// declaration, the Stage and the source switch the adopt carries, the
// objects diff, impact, approval, the applier unchanged and the revert.
func TestAdoptPlanTextMatchesUX(t *testing.T) {
	out, _, err := runRoot(t, adoptionDeps(), nil, "block", "plan", "adoption/payments", "-n", "payments")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"declaration   unchanged on Application payments in namespace payments",
		"plan          Stage payments-staging",
		"  operation   payments-staging-adopt-1",
		"  source      git https://git.acme.internal/payments.git@main path deploy/",
		"           -> oci ghcr.io/acme/payments-deploy@" + adoptCLIDigest,
		"  project     allowed",
		"  objects     0 added, 0 removed, 0 changed, 0 unknown (complete)",
		"  impact      clear",
		"  approval    1 person (production follows in its own Stage)",
		"applier       Argo CD (unchanged)",
		"revert        publish a revert (pacto block plan adoption/payments --step revert); Pacto plans the return to the git source",
	}
	got := strings.Split(strings.TrimSpace(out), "\n")
	if len(got) != len(want)+4 || got[len(got)-1] != "only a person publishes it: hand it to a person" || !reflect.DeepEqual(got[:len(want)], want) || !strings.HasPrefix(got[len(want)], "asOf ") ||
		!strings.HasSuffix(got[len(want)], "  completeness complete") || !strings.HasPrefix(got[len(want)+1], "nothing was written: save the plan with --out plan.json") {
		t.Fatalf("got:\n%s", out)
	}
}

// TestAdoptPlanPrintsWhatStopsIt: a parent-owned source prints its refusal,
// the next step and what to commit in the parent instead; an unknown target
// and an unplaced Stage say so.
func TestAdoptPlanPrintsWhatStopsIt(t *testing.T) {
	owned := adoptObj("argoproj.io/v1alpha1", "Application", "payments", "orders", map[string]any{
		"spec": map[string]any{"source": map[string]any{"repoURL": "https://git.acme.internal/orders.git", "targetRevision": "main", "chart": "orders"}}})
	owned.SetAnnotations(map[string]string{"argocd.argoproj.io/tracking-id": "root:argoproj.io/Application:payments/orders"})
	out, _, err := runRoot(t, adoptionDeps(owned), nil, "block", "plan", "adoption/orders", "--step", "oci")
	if r, ok := refusal.As(err); !ok || r.Code != refusal.SourceOwnedByParent {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"plan          Stage (the operator names it when it places the service)", "           -> unknown",
		"chart orders", "refused       SourceOwnedByParent spec.source:", "  next        commit the patch in", "commit instead:\n", "completeness partial"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// TestAdoptPlanPatchOutput: -o patch prints the declaration to commit alone,
// and only an adoption takes it.
func TestAdoptPlanPatchOutput(t *testing.T) {
	out, _, err := runRoot(t, adoptionDeps(), nil, "block", "plan", "adoption/payments", "--step", "revert", "-o", "patch")
	if err != nil || !strings.HasPrefix(out, "apiVersion: argoproj.io/v1alpha1\nkind: Application\n") || !strings.Contains(out, "pacto.trianalab.io/delivery: null") ||
		!strings.Contains(out, "pacto.trianalab.io/gate: impact") {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, args := range [][]string{{"-o", "patch"}, {"--step", "gate"}, {"--kind", "Application"}} {
		_, _, err := runRoot(t, adoptionDeps(), nil, append([]string{"block", "plan", "service", "--start", "external:stripe"}, args...)...)
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "--output" {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// TestAdoptPlanOutRefusesOverwrite: --out writes the patch, refuses an
// existing file without --force, and writes nothing for a refused plan.
func TestAdoptPlanOutRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "patch.yaml")
	run := func(args ...string) error {
		_, _, err := runRoot(t, adoptionDeps(), nil, append([]string{"block", "plan", "adoption/payments", "--step", "gate", "--out", path}, args...)...)
		return err
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	written, _ := os.ReadFile(path)
	if !strings.Contains(string(written), "pacto.trianalab.io/gate: impact") {
		t.Fatalf("%s", written)
	}
	if r, ok := refusal.As(run()); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "--out" {
		t.Fatal("an existing file was overwritten without --force")
	}
	_ = os.WriteFile(path, []byte("old"), 0o600)
	if err := run("--force"); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(path); string(again) != string(written) {
		t.Fatalf("%s", again)
	}
	if err := run("--force", "--kind", "HelmRelease"); err == nil {
		t.Fatal("a plan that found nothing wrote")
	}
	_, _, err := runRoot(t, adoptionDeps(), nil, "block", "plan", "adoption/payments", "--out", filepath.Join(t.TempDir(), "missing", "p.yaml"))
	if err == nil {
		t.Fatal("a file in a missing folder was written")
	}
}

// TestAdoptPlanEmitsOneJSONDocument: -o json is one document holding the
// declaration and the whole plan as its detail.
func TestAdoptPlanEmitsOneJSONDocument(t *testing.T) {
	out, _, err := runRoot(t, adoptionDeps(), nil, "block", "plan", "adoption/payments", "-o", "json")
	doc := decode(t, out)
	detail, _ := doc["detail"].(map[string]any)
	if err != nil || doc["kind"] != "adoption" || !strings.Contains(doc["declarations"].(string), "kind: Application") || detail["operation"] != "payments-staging-adopt-1" {
		t.Fatalf("%v\n%s", err, out)
	}
}

// TestAdoptPlanShapesMatch: the CLI's JSON, the MCP structured answer and
// the kernel's block.Plan carry the same adoption plan and intent digest.
func TestAdoptPlanShapesMatch(t *testing.T) {
	d := adoptionDeps()
	out, _, err := runRoot(t, d, nil, "block", "plan", "adoption/payments", "-n", "payments", "--step", "oci", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var cli struct {
		Detail       map[string]any `json:"detail"`
		IntentDigest string         `json:"intentDigest"`
	}
	_ = json.Unmarshal([]byte(out), &cli)

	session := adoptionMCPSession(t, d)
	res, err := session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: map[string]any{"kind": "adoption", "name": "payments",
		"values": map[string]any{"namespace": "payments", "step": "oci"}}})
	if err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	var mcp struct {
		Detail       map[string]any `json:"detail"`
		IntentDigest string         `json:"intentDigest"`
	}
	raw, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(raw, &mcp)

	dyn, _ := d.newDynamic()
	p, err := (&app.Service{}).BlockKernel().PlanChange(app.WithBlockCaller(t.Context(), app.BlockCaller{Delivery: &app.Delivery{Dynamic: dyn}}),
		block.Change{Kind: block.KindAdoption, Name: "payments", Edit: &block.Edit{Values: map[string]any{"namespace": "payments", "step": "oci"}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(p.Detail)
	var kernel map[string]any
	_ = json.Unmarshal(raw, &kernel)
	for _, m := range []map[string]any{cli.Detail, mcp.Detail, kernel} {
		delete(m, "asOf") // read at each call
	}
	if cli.Detail["operation"] == nil || !reflect.DeepEqual(cli.Detail, mcp.Detail) || !reflect.DeepEqual(cli.Detail, kernel) || cli.IntentDigest == "" || cli.IntentDigest != mcp.IntentDigest || cli.IntentDigest != p.IntentDigest {
		t.Fatalf("cli %v\nmcp %v\nkernel %v", cli.Detail, mcp.Detail, kernel)
	}
}

func adoptionMCPSession(t *testing.T, d deps) *mcpsdk.ClientSession {
	t.Helper()
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(t.Context())
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// failOnWrites wraps a fake cluster so every action is recorded and any
// verb other than get, list or watch fails the test.
func failOnWrites(t *testing.T, cluster func() (dynamic.Interface, error), record func(string)) func() (dynamic.Interface, error) {
	return func() (dynamic.Interface, error) {
		dyn, err := cluster()
		if err != nil {
			return nil, err
		}
		dyn.(*dynamicfake.FakeDynamicClient).PrependReactor("*", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
			record(a.GetVerb() + " " + a.GetResource().Resource)
			if v := a.GetVerb(); v != "get" && v != "list" && v != "watch" {
				t.Errorf("the adoption plan wrote: %s %s", v, a.GetResource().Resource)
				return true, nil, errors.New("read-only")
			}
			return false, nil, nil
		})
		return dyn, nil
	}
}

// TestAdoptPlanToolIsReadOnly: pacto_block_plan {kind: adoption} is
// annotated read-only and, over MCP, only reads the cluster: any create,
// update, patch or delete fails the test.
func TestAdoptPlanToolIsReadOnly(t *testing.T) {
	d := adoptionDeps()
	var mu sync.Mutex
	var verbs []string
	d.newDynamic = failOnWrites(t, d.newDynamic, func(a string) { mu.Lock(); verbs = append(verbs, a); mu.Unlock() })
	session := adoptionMCPSession(t, d)
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var plan *mcpsdk.Tool
	for _, tl := range tools.Tools {
		if tl.Name == "pacto_block_plan" {
			plan = tl
		}
	}
	if plan == nil || plan.Annotations == nil || !plan.Annotations.ReadOnlyHint {
		t.Fatalf("pacto_block_plan is not annotated read-only: %+v", plan)
	}
	res, err := session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: map[string]any{"kind": "adoption", "name": "payments",
		"values": map[string]any{"namespace": "payments", "step": "oci"}}})
	if err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var got struct {
		Detail       map[string]any `json:"detail"`
		IntentDigest string         `json:"intentDigest"`
	}
	_ = json.Unmarshal(raw, &got)
	mu.Lock()
	defer mu.Unlock()
	if got.Detail["operation"] != "payments-staging-adopt-1" || got.IntentDigest == "" || len(verbs) == 0 {
		t.Fatalf("detail %v intent %q actions %v", got.Detail, got.IntentDigest, verbs)
	}
}

// TestSwitchSideNamesThePublisher: the OCI side of a switch names who signed
// its bundle when the plan knows it.
func TestSwitchSideNamesThePublisher(t *testing.T) {
	s := delivery.SourceRef{Kind: "oci", URL: "oci://ghcr.io/acme/payments-deploy", Revision: adoptCLIDigest, Path: "."}
	if got := switchSide(s, "acme-ci"); got != "oci ghcr.io/acme/payments-deploy@"+adoptCLIDigest+"  (signed, publisher acme-ci)" {
		t.Fatal(got)
	}
}

// TestAdoptionPatchOfAnotherPlan: a plan that is no adoption carries no patch.
func TestAdoptionPatchOfAnotherPlan(t *testing.T) {
	if p := adoptionPatch(block.Plan{}); p != "" {
		t.Fatalf("patch = %q", p)
	}
}

// TestAdoptPlanNoClusterIsClusterUnreachable: an adoption reads the cluster,
// so with no context reaching one its plan is refused ClusterUnreachable
// with the step that points a context at one.
func TestAdoptPlanNoClusterIsClusterUnreachable(t *testing.T) {
	d := adoptionDeps()
	d.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }
	_, _, err := runRoot(t, d, nil, "block", "plan", "adoption/payments", "-n", "payments")
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ClusterUnreachable || r.CLI != ClusterContextNext {
		t.Fatalf("an adoption with no cluster = %v", err)
	}
}
