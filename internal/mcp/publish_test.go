package mcp

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func TestPublishTools(t *testing.T) {
	var gotPlan []bool
	var res *publish.Result
	var err error
	want := PublishArgs{Path: "svc", Revision: "r", Image: "reg.example/api@sha256:1", Registry: "reg.example", SignKey: "cosign.key", NoTransparencyLog: true}
	run := func(_ context.Context, a PublishArgs, plan bool) (*publish.Result, error) {
		gotPlan = append(gotPlan, plan)
		if a != want {
			return nil, fmt.Errorf("args: %+v", a) // a handler goroutine: never t.Fatal there
		}
		return res, err
	}
	server := NewPublishServer("v", run, Authoring{})
	args := map[string]any{"path": "svc", "revision": "r", "image": want.Image, "registry": want.Registry, "sign_key": want.SignKey, "no_transparency_log": true}
	res = &publish.Result{Plan: publish.Plan{Service: "payments", Ready: true, Missing: 2}, Actions: []string{"pushed"}, Notes: []string{"chart/secret.yaml holds a Secret"}}
	var p struct {
		publish.Plan
		Notes []string `json:"notes"`
	}
	decode(t, callToolOn(t, server, "pacto_publish_plan", args), &p)
	if !p.Ready || p.Missing != 2 || len(p.Notes) != 1 {
		t.Fatalf("plan: %+v", p)
	}
	var r publish.Result
	decode(t, callToolOn(t, server, "pacto_publish", args), &r)
	if len(r.Actions) != 1 || len(gotPlan) != 2 || !gotPlan[0] || gotPlan[1] {
		t.Fatalf("publish: %+v %v", r, gotPlan)
	}
	err = errors.New("publish refused: version: needs a major bump")
	if out := callToolOn(t, server, "pacto_publish", args); !out.IsError {
		t.Fatal("a refused publish is an error that carries the plan")
	}
	res = nil
	for _, tool := range []string{"pacto_publish_plan", "pacto_publish"} {
		if out := callToolOn(t, server, tool, args); !out.IsError {
			t.Fatalf("%s: a failure is an error", tool)
		}
	}
}

// The publish server reports itself through pacto_capabilities like every
// composed server: the publish mode, writes and stdio.
func TestPublishServerReportsCapabilities(t *testing.T) {
	var got capabilitiesAnswer
	decode(t, callToolOn(t, NewPublishServer("v", nil, Authoring{}), "pacto_capabilities", map[string]any{}), &got)
	if len(got.Modes) != 1 || got.Modes[0] != "publish" || !got.Writes || got.Transport != "stdio" || len(got.Authoring) != 4 {
		t.Errorf("capabilities = %+v", got)
	}
}

// TestPublishPlanRefusalStructured: a refused plan answers its first refusal
// with the plan beside it, and a refused publish the refusal the publish
// error carries.
func TestPublishPlanRefusalStructured(t *testing.T) {
	plan := publish.Plan{Service: "payments", Version: "2.4.3", Baseline: "2.4.2", RequiredBump: "major",
		Checks: []publish.Check{publish.Failed("version", "service.version", refusal.VersionBumpRequired, "needs a major bump")}}
	res := &publish.Result{Plan: plan}
	err := error(nil)
	server := NewPublishServer("v", func(context.Context, PublishArgs, bool) (*publish.Result, error) { return res, err }, Authoring{})
	out := callToolOn(t, server, "pacto_publish_plan", map[string]any{})
	r := structuredRefusal(t, out)
	sc, _ := out.StructuredContent.(map[string]any)
	if !out.IsError || r == nil || r.Code != refusal.VersionBumpRequired || r.Path != "service.version" || r.Closest != "3.0.0" ||
		r.MCP != "pacto_publish_plan" || sc["plan"] == nil || len(out.Content) != 2 {
		t.Fatalf("plan refusal: %+v %s", r, resultText(t, out))
	}
	err = fmt.Errorf("%w: %w", publish.ErrNotReady, plan.Refusals()[0])
	if r := structuredRefusal(t, callToolOn(t, server, "pacto_publish", map[string]any{})); r == nil || r.Code != refusal.VersionBumpRequired {
		t.Fatalf("publish refusal: %+v", r)
	}
}

// TestPublishRefusalsAtTheirArgument (cold test 10, C28): one refusal
// record words each surface: the plan's check and its refusal name the
// registry argument and call pacto_publish_plan with the caller's arguments
// plus it, while the CLI next step (--registry) stays for the person. A
// refusal pacto publish returns before planning is worded the same way.
func TestPublishRefusalsAtTheirArgument(t *testing.T) {
	plan := publish.Plan{Service: "payments", Checks: []publish.Check{
		publish.Failed("registry", "--registry", refusal.NoRegistry, "no registry to publish to"),
		publish.Failed("lock", "pacto.lock", refusal.LockMismatch, "stale")}}
	var err error
	server := NewPublishServer("v", func(context.Context, PublishArgs, bool) (*publish.Result, error) {
		if err != nil {
			return nil, err
		}
		return &publish.Result{Plan: plan}, nil
	}, Authoring{})
	const call = `pacto_publish_plan {"path":"svc","registry":"<host/path>"}`
	out := callToolOn(t, server, "pacto_publish_plan", map[string]any{"path": "svc"})
	r := structuredRefusal(t, out)
	if r == nil || r.Path != "registry" || r.MCP != call || r.CLI != "the same command with --registry <host/path>" {
		t.Fatalf("refusal %#v", *r)
	}
	sc, _ := out.StructuredContent.(map[string]any)
	checks, _ := sc["plan"].(map[string]any)["checks"].([]any)
	first, _ := checks[0].(map[string]any)
	second, _ := checks[1].(map[string]any)
	if first["path"] != "registry" || first["next"] != call || second["path"] != "pacto.lock" {
		t.Fatalf("checks %v", checks)
	}
	err = refusal.New(refusal.NoRegistry, "--registry", "no registry to publish to")
	for tool, want := range map[string]string{"pacto_publish_plan": call, "pacto_publish": `pacto_publish {"registry":"<host/path>"}`} {
		args := map[string]any{}
		if tool == "pacto_publish_plan" {
			args["path"] = "svc"
		}
		if r := structuredRefusal(t, callToolOn(t, server, tool, args)); r == nil || r.Path != "registry" || r.MCP != want {
			t.Errorf("%s: %+v", tool, r)
		}
	}
}
