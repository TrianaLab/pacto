package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// wrapSecret is the password both wrapped workloads run with.
const wrapSecret = "change-me"

// shopDeployment is the Deployment shop as kubectl get -o json reads it in
// the agent-infra scenario's wrap phase.
const shopDeployment = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"annotations":{
"deployment.kubernetes.io/revision":"1","kubectl.kubernetes.io/last-applied-configuration":"{\"apiVersion\":\"apps/v1\",\"kind\":\"Deployment\",` +
	`\"metadata\":{\"labels\":{\"app\":\"shop\"},\"name\":\"shop\",\"namespace\":\"team-a\"},\"spec\":{\"replicas\":2}}\n"},
"creationTimestamp":"2026-12-07T03:20:00Z","generation":1,"labels":{"app":"shop"},"name":"shop","namespace":"team-a","resourceVersion":"12345",
"uid":"0b1c2d3e-1111-2222-3333-444455556666"},"spec":{"progressDeadlineSeconds":600,"replicas":2,"revisionHistoryLimit":10,
"selector":{"matchLabels":{"app":"shop"}},"strategy":{"rollingUpdate":{"maxSurge":"25%","maxUnavailable":"25%"},"type":"RollingUpdate"},
"template":{"metadata":{"labels":{"app":"shop"}},"spec":{"containers":[{"env":[{"name":"SHOP_PASSWORD","valueFrom":{"secretKeyRef":
{"key":"password","name":"shop-creds"}}}],"image":"registry.k8s.io/pause:3.9","imagePullPolicy":"IfNotPresent","name":"shop",
"ports":[{"containerPort":80,"protocol":"TCP"}],"resources":{},"terminationMessagePath":"/dev/termination-log","terminationMessagePolicy":"File"}],
"dnsPolicy":"ClusterFirst","restartPolicy":"Always","schedulerName":"default-scheduler","securityContext":{},"terminationGracePeriodSeconds":30}}},
"status":{"availableReplicas":2,"conditions":[{"lastTransitionTime":"2026-12-07T03:20:05Z","lastUpdateTime":"2026-12-07T03:20:05Z",
"message":"Deployment has minimum availability.","reason":"MinimumReplicasAvailable","status":"True","type":"Available"},
{"lastTransitionTime":"2026-12-07T03:20:00Z","lastUpdateTime":"2026-12-07T03:20:05Z","message":"ReplicaSet \"shop-6d4cf56db6\" has successfully progressed.",
"reason":"NewReplicaSetAvailable","status":"True","type":"Progressing"}],"observedGeneration":1,"readyReplicas":2,"replicas":2,"updatedReplicas":2}}`

// wrapSources are the agent-infra wrap phase's two sources: the Helm
// release web with its values (a password among them) and the Deployment
// shop.
func wrapSources(t *testing.T) []map[string]any {
	t.Helper()
	var shop map[string]any
	if err := json.Unmarshal([]byte(shopDeployment), &shop); err != nil {
		t.Fatal(err)
	}
	return []map[string]any{
		{"kind": "helm", "name": "web", "namespace": "team-a", "chart": "web", "chartVersion": "1.2.3", "repository": "oci://localhost:5001/charts",
			"values": map[string]any{"replicaCount": 2, "image": map[string]any{"repository": "registry.k8s.io/pause", "tag": "3.9"},
				"service": map[string]any{"port": 8080}, "auth": map[string]any{"password": wrapSecret}},
			"choices": []any{map[string]any{"path": "replicaCount", "tier": "tunable", "minimum": 1, "maximum": 5}, map[string]any{"path": "image.tag"}}},
		{"kind": "objects", "name": "shop", "namespace": "team-a", "objects": []any{shop},
			"choices": []any{map[string]any{"path": "deployment-shop.spec.replicas", "tier": "tunable", "minimum": 1, "maximum": 5}}},
	}
}

// planBudget is pacto_block_plan's row of the budget table.
func planBudget(t *testing.T) int {
	t.Helper()
	for _, r := range fleet.Budgets().Reads {
		if r.Surface == "mcp" && r.Read == "pacto_block_plan" {
			return r.Bytes
		}
	}
	t.Fatal("pacto_block_plan has no budget row")
	return 0
}

// planCapped is the capped an answer says, nil when it says none.
func planCapped(t *testing.T, res *mcpsdk.CallToolResult) *capped {
	t.Helper()
	b, _ := json.Marshal(res.StructuredContent)
	var sc struct {
		Capped *capped `json:"capped"`
	}
	_ = json.Unmarshal(b, &sc)
	return sc.Capped
}

// TestBlockPlanWrapWithinBudget: on a dashboard that stores drafts, the wrap
// draft of a running Helm release and of a plain Deployment, planned by the
// real offering planner, answers within pacto_block_plan's row: the files
// are left out and capped counts them, while the declarations, render,
// change, intent digest and the draft that waits for a person still answer
// and no answer holds the password. capped.rest answers the plan again
// whole, planning nothing (no second pending draft); a refused wrap is cut
// the same way; an intent digest never cut is refused.
func TestBlockPlanWrapWithinBudget(t *testing.T) {
	st := draftStore(t, nil)
	k := app.NewService(nil, nil).BlockKernel()
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Plans: true, Drafts: true, Pending: st}}))
	for _, src := range wrapSources(t) {
		res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": string(block.KindOffering), "name": src["name"],
			"start": map[string]any{"wrap": src}, "on_behalf_of": "alice@acme.com"})
		c := checkCutPlan(t, src["name"], res)
		checkPlanAgain(t, s, src["name"], c.Rest)
	}
	if pending, err := st.List(t.Context()); err != nil || len(pending) != 2 {
		t.Errorf("reading a cut plan again stored a draft: %d pending, %v", len(pending), err)
	}
	refused := wrapSources(t)[0]
	refused["choices"] = []any{map[string]any{"path": "no.such.value"}}
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": string(block.KindOffering), "name": "web", "start": map[string]any{"wrap": refused}})
	c := planCapped(t, res)
	if r := structuredRefusal(t, res); !res.IsError || r == nil || answerBytes(res) > planBudget(t) || c == nil || c.Omitted["files"] != 6 || c.Rest == nil {
		t.Fatalf("a refused wrap: %d bytes, capped %+v: %s", answerBytes(res), c, contentText(res))
	}
	if again := blockCall(t, s, c.Rest.Tool, c.Rest.Arguments); structuredRefusal(t, again) == nil {
		t.Errorf("a refused wrap answered again is no refusal: %s", contentText(again))
	}
	if r := structuredRefusal(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "offering", "intent_digest": "sha256:never"})); r == nil ||
		r.Code != refusal.IntentRequired {
		t.Errorf("an intent digest never cut: %+v", r)
	}
}

// checkCutPlan checks that res, the wrap plan of name, answers within its
// budget, cut of its files with capped saying so, and still answers what a
// person approves, with no password; it returns the capped.
func checkCutPlan(t *testing.T, name any, res *mcpsdk.CallToolResult) *capped {
	t.Helper()
	budget, text, c := planBudget(t), contentText(res), planCapped(t, res)
	switch {
	case res.IsError || answerBytes(res) > budget:
		t.Fatalf("%s: %d bytes over its budget of %d: %s", name, answerBytes(res), budget, text)
	case c == nil || c.Omitted["files"] != 6 || c.Bytes <= budget || c.Rest == nil || c.Rest.Arguments["detail"] != detailFull:
		t.Fatalf("%s: capped says no cut files and no call for them: %+v", name, c)
	case !strings.Contains(text, `"waitsFor":"person"`) || !strings.Contains(text, `"intentDigest":"sha256:`) ||
		!strings.Contains(text, `"declarations":`) || !strings.Contains(text, `"change":`):
		t.Errorf("%s: the cut answer lost what a person approves: %s", name, text)
	case strings.Contains(text, wrapSecret):
		t.Errorf("%s: the answer holds the password: %s", name, text)
	}
	return c
}

// checkPlanAgain checks that rest answers the plan of name whole, every
// file and no password, and that without detail full it names the call
// that does.
func checkPlanAgain(t *testing.T, s *mcpsdk.ClientSession, name any, rest *restCall) {
	t.Helper()
	args, _ := json.Marshal(rest.Arguments)
	var again map[string]any
	_ = json.Unmarshal(args, &again)
	whole := blockCall(t, s, rest.Tool, again)
	files, _ := blockAnswer(t, whole)["files"].(map[string]any)
	if whole.IsError || len(files) != 6 || answerBytes(whole) > fleet.Budgets().Defaults.FullAnswerBytes || strings.Contains(contentText(whole), wrapSecret) {
		t.Errorf("%s: the rest answered %d files in %d bytes: %s", name, len(files), answerBytes(whole), contentText(whole))
	}
	delete(again, "detail")
	if c := planCapped(t, blockCall(t, s, rest.Tool, again)); c == nil || c.Rest == nil || c.Rest.Arguments["detail"] != detailFull ||
		c.Rest.Arguments["intent_digest"] != again["intent_digest"] {
		t.Errorf("%s: answered again under the cap, it names no call that answers it whole: %+v", name, c)
	}
}

// TestBlockPlanStackWithinBudget: the plan of an eleven-configuration
// stack answers whole, parts included, within pacto_block_plan's row.
func TestBlockPlanStackWithinBudget(t *testing.T) {
	res := blockCall(t, stackServer(t, stackDecl(stackValues, "")), "pacto_block_plan", map[string]any{"kind": "service", "name": "obs-platform"})
	if res.IsError || answerBytes(res) > planBudget(t) || planCapped(t, res) != nil || !strings.Contains(contentText(res), `"parts":`) {
		t.Fatalf("%d bytes of %d: %s", answerBytes(res), planBudget(t), contentText(res))
	}
}

// bigPlanner plans a service whose files are over pacto_block_plan's cap,
// with no intent when noIntent.
type bigPlanner struct {
	echoPlanner
	noIntent bool
}

func (b *bigPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, err := b.echoPlanner.Plan(ctx, c)
	p.Files["big.txt"] = []byte(strings.Repeat("x", 2*planBudgetBytes))
	if b.noIntent {
		p.IntentDigest = ""
	}
	return p, err
}

// planBudgetBytes is over any answer cap a plan reads.
const planBudgetBytes = 1 << 20

// headDown is a registry whose head reads fail.
type headDown struct{ fakeBlocks }

func (headDown) Head(context.Context, string) (string, error) { return "", errors.New("registry down") }

// TestRefusedCutPlanAnswersAgainRefused: a plan the kernel refuses after
// its planner named an intent (the head could not be read) and that is
// over the cap is cut, and capped.rest answers it again as the refusal; one
// with no intent is cut with no call to answer it again.
func TestRefusedCutPlanAnswersAgainRefused(t *testing.T) {
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &bigPlanner{}}, Registry: &headDown{}})
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Plans: true}}))
	res := blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme"})
	c := planCapped(t, res)
	if r := structuredRefusal(t, res); r == nil || r.Code != refusal.RegistryUnreadable || c == nil || c.Rest == nil {
		t.Fatalf("refused and cut: capped %+v: %s", c, contentText(res))
	}
	if again := blockCall(t, s, c.Rest.Tool, c.Rest.Arguments); structuredRefusal(t, again) == nil {
		t.Errorf("answered again with no refusal: %s", contentText(again))
	}
	// a cut plan with no intent is kept for nobody: no call answers it again
	k = block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &bigPlanner{noIntent: true}}})
	s = catalogSession(t, mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: k, Plans: true}}))
	if c := planCapped(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "orders"})); c == nil || c.Rest != nil {
		t.Errorf("no intent: capped %+v", c)
	}
}
