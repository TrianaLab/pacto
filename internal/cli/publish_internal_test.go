package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func runPublish(t *testing.T, d deps, format string, args ...string) (string, error) {
	t.Helper()
	out, _, err := runPublishStderr(t, d, format, args...)
	return out, err
}

// runPublishStderr runs pacto publish and returns its stdout and stderr.
func runPublishStderr(t *testing.T, d deps, format string, args ...string) (string, string, error) {
	t.Helper()
	v := viper.New()
	v.Set(outputFormatKey, format)
	cmd := newPublishCommand(app.NewService(nil, nil), v, d, newRunRecorder("test", d))
	out, stderr := &strings.Builder{}, &strings.Builder{}
	cmd.SetOut(out)
	cmd.SetErr(stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), stderr.String(), err
}

func publishPlan(ready bool) publish.Plan {
	check := publish.Check{Name: "version", Passed: true, Message: "needs a major bump"}
	if !ready {
		check = publish.Failed("version", "service.version", refusal.VersionBumpRequired, "needs a major bump")
	}
	return publish.Plan{Service: "payments", Version: "1.0.0", Revision: "abc", Ready: ready, Missing: 1,
		Checks: []publish.Check{check},
		Items:  []publish.Item{{Name: "manifests", Type: "manifests", Ref: "reg/deploy:1.0.0", State: publish.Absent}}}
}

// TestPublishRefusalPrintsNext: a refused publish prints each refusal with
// its path, the closest valid version and the next step, exits 1 and, under
// json, carries the refusal in the exit document.
func TestPublishRefusalPrintsNext(t *testing.T) {
	var got app.PublishOptions
	p := publish.Plan{Service: "payments", Version: "2.4.3", Baseline: "2.4.2", RequiredBump: "major", Classification: "BREAKING",
		Checks: []publish.Check{publish.Failed("version", "service.version", refusal.VersionBumpRequired, "BREAKING since 2.4.2: 2.4.3 needs a major bump over 2.4.2: publish 3.0.0 or higher")}}
	for _, args := range [][]string{{"--plan"}, {}} {
		var err error
		if len(args) == 0 {
			err = publish.ErrNotReady
		}
		_, out, runErr := runPublishStderr(t, publishDeps(&publish.Result{Plan: p}, err, &got), "text", args...)
		var exit *ExitError
		expect(t, errors.As(runErr, &exit) && exit.Code == 1, "%q: exit %v", args, runErr)
		for _, w := range []string{"refused payments 2.4.3: VersionBumpRequired\n", "  service.version: BREAKING since 2.4.2", "  valid: 3.0.0\n",
			"  Next: pacto publish --set service.version=3.0.0"} {
			expect(t, strings.Contains(out, w), "%q: output lacks %q:\n%s", args, w, out)
		}
	}
	// The publish error already carries the refusal; a plan refuses with it.
	for _, err := range []error{fmt.Errorf("%w: %w", publish.ErrNotReady, p.Refusals()[0]), nil} {
		out, _ := runPublish(t, publishDeps(&publish.Result{Plan: p}, err, &got), "json", "--plan")
		var doc struct {
			Exit struct {
				Refusal struct {
					Code, Closest, CLI string
				}
			}
		}
		expect(t, json.NewDecoder(strings.NewReader(out)).Decode(&doc) == nil && doc.Exit.Refusal.Code == "VersionBumpRequired" &&
			doc.Exit.Refusal.Closest == "3.0.0" && doc.Exit.Refusal.CLI == "pacto publish --set service.version=3.0.0", "json exit: %s", out)
	}
}

// publishDeps answers every publish with res and err, and records the options.
func publishDeps(res *publish.Result, err error, got *app.PublishOptions) deps {
	d := deliveryDeps("system:serviceaccount:agents:bot", nil)
	d.publish = func(_ *app.Service, _ context.Context, o app.PublishOptions) (*publish.Result, error) {
		*got = o
		return res, err
	}
	return d
}

// wantRun checks one invocation: its error and what stdout says.
func wantRun(t *testing.T, out string, err error, wantErr bool, want ...string) {
	t.Helper()
	if (err != nil) != wantErr {
		t.Fatalf("err = %v, want error %v\n%s", err, wantErr, out)
	}
	for _, w := range want {
		if !strings.Contains(out, w) && (err == nil || !strings.Contains(err.Error(), w)) {
			t.Fatalf("output lacks %q:\n%s %v", w, out, err)
		}
	}
}

func TestPublishCommandPlan(t *testing.T) {
	var got app.PublishOptions
	out, err := runPublish(t, publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got), "text", "--plan", "--revision", "r", "-p", "svc")
	wantRun(t, out, err, false, "1 to publish; nothing was changed")
	if !got.Plan || got.Revision != "r" || got.Path != "svc" {
		t.Fatalf("options %+v", got)
	}
	out, stderr, err := runPublishStderr(t, publishDeps(&publish.Result{Plan: publishPlan(false)}, nil, &got), "text", "--plan")
	wantRun(t, out+stderr, err, true, "FAIL version: needs a major bump", "refused payments 1.0.0: VersionBumpRequired", "Next: set service.version to a newer version and publish again")
	// The directory is positional, as for init and validate; -p still works.
	_, err = runPublish(t, publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got), "text", "--plan", "svc")
	if err != nil || got.Path != "svc" {
		t.Fatalf("positional dir: %v %+v", err, got)
	}
	_, err = runPublish(t, publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got), "text", "--plan", "svc", "-p", "svc")
	wantRun(t, "", err, false)
	_, err = runPublish(t, publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got), "text", "--plan", "a", "-p", "b")
	wantRun(t, "", err, true, "given twice")
}

func TestPublishCommandPublish(t *testing.T) {
	var got app.PublishOptions
	done := &publish.Result{Plan: publishPlan(true), Actions: []string{"pushed manifests reg/deploy@" + cliB}, Digests: map[string]string{},
		Deploy: "reg/deploy@" + cliB}
	out, err := runPublish(t, publishDeps(done, nil, &got), "text", "--propose", "prod/payments-prod", "--on-behalf-of", "dana")
	wantRun(t, out, err, false, "pushed manifests", "Deploy: reg/deploy@"+cliB, "Proposed "+cliB+" on prod/payments-prod")
	// The Stage reads its candidates from a Flux OCIRepository, which then
	// verifies the deploy artifact: an ML-DSA signing key is refused.
	expect(t, got.FluxVerifies, "a Flux-fed Stage did not reach the publish: %+v", got)
	// Under json, stdout is the one result document; the propose line goes to
	// stderr and a failed propose rides in the document as its exit.
	out, err = runPublish(t, publishDeps(done, nil, &got), "json", "--propose", "prod/payments-prod", "--on-behalf-of", "dana")
	var doc map[string]any
	expect(t, err == nil && json.Unmarshal([]byte(out), &doc) == nil && doc["exit"] == nil, "json publish: %v %q", err, out)
	out, err = runPublish(t, publishDeps(done, nil, &got), "json", "--propose", "prod/payments-prod")
	doc = nil // the standalone command also prints its usage after the document
	expect(t, err != nil && json.NewDecoder(strings.NewReader(out)).Decode(&doc) == nil && doc["exit"] != nil, "json publish refused: %v %q", err, out)
	// An agent's propose names the person it acts for.
	out, err = runPublish(t, publishDeps(done, nil, &got), "text", "--propose", "prod/payments-prod")
	wantRun(t, out, err, true, "must name the person it acts for", "--on-behalf-of")
	// The promote carries the correlation id; a bad one or one without --propose is refused before publishing.
	var created string
	ticketed := publishDeps(done, nil, &got)
	inner := ticketed.newDynamic
	ticketed.newDynamic = func() (dynamic.Interface, error) {
		c, err := inner()
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "operations", func(a k8stesting.Action) (bool, runtime.Object, error) {
			raw, _ := json.Marshal(a.(k8stesting.CreateAction).GetObject())
			created = string(raw)
			return false, nil, nil
		})
		return c, err
	}
	out, err = runPublish(t, ticketed, "text", "--propose", "prod/payments-prod", "--on-behalf-of", "dana", "--correlation-id", "CHG-2041")
	wantRun(t, out, err, false, "Proposed "+cliB)
	if !strings.Contains(created, `"correlationID":"CHG-2041"`) {
		t.Fatalf("the promote lacks the correlation id: %s", created)
	}
	for _, args := range [][]string{{"--correlation-id", "CHG-2041"}, {"--propose", "prod/payments-prod", "--correlation-id", "bad\x1b"}} {
		got = app.PublishOptions{Revision: "not published"}
		_, err = runPublish(t, publishDeps(done, nil, &got), "text", args...)
		if err == nil || got.Revision != "not published" {
			t.Fatalf("%q: err %v, published %+v", args, err, got)
		}
	}
	nothing := &publish.Result{Plan: publishPlan(true), Actions: []string{}, Digests: map[string]string{"manifests": cliB},
		Notes: []string{"ignored 9.9.9: not signed by the publisher"}}
	out, err = runPublish(t, publishDeps(nothing, nil, &got), "json")
	wantRun(t, out, err, false, `"actions": []`, `"notes"`)
	out, err = runPublish(t, publishDeps(nothing, nil, &got), "text")
	wantRun(t, out, err, false, "Nothing to publish", "note: ignored 9.9.9: not signed by the publisher")
	out, err = runPublish(t, publishDeps(done, nil, &got), "bogus")
	wantRun(t, out, err, false)
}

func TestPublishCommandFailures(t *testing.T) {
	var got app.PublishOptions
	done := &publish.Result{Plan: publishPlan(true), Digests: map[string]string{}, Deploy: "reg/deploy@" + cliB}
	out, err := runPublish(t, publishDeps(nil, errors.New("contract validation failed"), &got), "text")
	wantRun(t, out, err, true, "contract validation failed")
	out, err = runPublish(t, publishDeps(nil, nil, &got), "text", "--propose", "payments")
	wantRun(t, out, err, true, "--propose takes <namespace>/<stage>")
	refused := publishDeps(done, nil, &got)
	refused.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no cluster") }
	out, err = runPublish(t, refused, "text", "--propose", "prod/payments-prod")
	wantRun(t, out, err, true, "no cluster")
	expect(t, !got.FluxVerifies, "an unreachable cluster read as a Flux Stage")
	out, err = runPublish(t, publishDeps(done, nil, &got), "text", "--propose", "prod/missing")
	wantRun(t, out, err, true, "published, but not proposed on prod/missing")
	expect(t, !got.FluxVerifies, "a Stage that cannot be read as a Flux Stage")
	noCreate := publishDeps(done, nil, &got)
	inner := noCreate.newDynamic
	noCreate.newDynamic = func() (dynamic.Interface, error) {
		c, _ := inner()
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "operations", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("forbidden")
		})
		return c, nil
	}
	out, err = runPublish(t, noCreate, "text", "--propose", "prod/payments-prod", "--on-behalf-of", "dana")
	wantRun(t, out, err, true, "published, but proposing it on prod/payments-prod failed")
	// The propose waits for the Stage to record the version as published.
	publishPoll = time.Millisecond
	unseen := &publish.Result{Plan: publishPlan(true), Digests: map[string]string{}, Deploy: "reg/deploy@" + cliA}
	out, err = runPublish(t, publishDeps(unseen, nil, &got), "text", "--propose", "prod/payments-prod", "--propose-timeout", "5ms")
	wantRun(t, out, err, true, "did not record "+cliA+" as published within 5ms")
	// A Stage that takes its candidates from another Stage has nothing to wait
	// for: the version is proposed at once.
	fromUpstream := publishDeps(unseen, nil, &got)
	cluster := fromUpstream.newDynamic
	fromUpstream.newDynamic = func() (dynamic.Interface, error) {
		c, err := cluster()
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "stages", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, u("delivery.pacto.trianalab.io/v1", "Stage", "payments-prod", map[string]any{
				"spec": map[string]any{"service": map[string]any{"name": "payments"}, "applyRef": map[string]any{"name": "payments"},
					"candidates": map[string]any{"upstreamStage": map[string]any{"name": "payments-test"}}}}), nil
		})
		return c, err
	}
	out, err = runPublish(t, fromUpstream, "text", "--propose", "prod/payments-prod", "--propose-timeout", "5ms", "--on-behalf-of", "dana")
	wantRun(t, out, err, false, "Proposed "+cliA+" on prod/payments-prod")
	// A refused publish never claims everything is published.
	refusedRes := &publish.Result{Plan: publishPlan(false), Actions: []string{}, Digests: map[string]string{}, Refusal: "the refusal is kept, signed, in reg/pacto/payments"}
	out, err = runPublish(t, publishDeps(refusedRes, publish.ErrNotReady, &got), "text")
	wantRun(t, out, err, true, "FAIL version")
	wantRun(t, out, err, true, "Refusal: the refusal is kept, signed, in reg/pacto/payments")
	if strings.Contains(out, "Nothing to publish") {
		t.Fatalf("a refused publish claims nothing is left to publish:\n%s", out)
	}
	// A run that failed after pushing the deploy artifact never tagged it, so
	// it names no Deploy: a script reading that line would deploy nothing.
	failedRes := &publish.Result{Plan: publishPlan(true), Actions: []string{"pushed manifests reg/deploy@" + cliB}, Digests: map[string]string{},
		Deploy: "reg/deploy@" + cliB}
	out, err = runPublish(t, publishDeps(failedRes, errors.New("signing: open cosign.key: no such file"), &got), "text")
	wantRun(t, out, err, true, "no such file")
	if strings.Contains(out, "Deploy:") {
		t.Fatalf("a failed publish names a deploy artifact:\n%s", out)
	}
}

func TestPublishCommandOutputFailure(t *testing.T) {
	var got app.PublishOptions
	v := viper.New()
	v.Set(outputFormatKey, "json")
	cmd := newPublishCommand(app.NewService(nil, nil), v, publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got), &runRecorder{})
	cmd.SetOut(errWriter{})
	cmd.SetErr(&strings.Builder{})
	cmd.SetArgs([]string{"--plan"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("a failed write surfaces")
	}
}

func TestMCPPublishMode(t *testing.T) {
	var got app.PublishOptions
	d := publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got)
	cmd := newMCPCommand(app.NewService(nil, nil), "v", d)
	_ = cmd.Flags().Set("publish", "true")
	if s, err := buildMCPServer(cmd, app.NewService(nil, nil), "v", nil, d); err != nil || s == nil {
		t.Fatalf("publish server: %v", err)
	}
	if res, err := mcpPublish(app.NewService(nil, nil), d)(context.Background(), pactomcp.PublishArgs{Path: "svc", Revision: "r", Image: "reg.example/api@sha256:1"}, true); err != nil || !res.Plan.Ready || got.Path != "svc" || !got.Plan || got.Image != "reg.example/api@sha256:1" {
		t.Fatalf("adapter: %+v %v", got, err)
	}
	if err := checkMCPMode(false, false, false, true, true); err == nil || !strings.Contains(err.Error(), "--publish") {
		t.Fatalf("modes: %v", err)
	}
	over := newMCPCommand(app.NewService(nil, nil), "v", d)
	over.SetArgs([]string{"--publish", "-t", "http"})
	over.SetOut(&strings.Builder{})
	over.SetErr(&strings.Builder{})
	if err := over.Execute(); !errors.Is(err, errPublishOverHTTP) {
		t.Fatalf("publish over HTTP must be refused: %v", err)
	}
}

// pacto_publish refuses a pull request pipeline the way pacto publish does:
// the adapter hands the runner's environment in.
func TestMCPPublishRefusesPullRequest(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_BASE_REF", "main")
	_, err := mcpPublish(app.NewService(nil, nil), defaultDeps())(context.Background(), pactomcp.PublishArgs{Path: t.TempDir()}, false)
	if err == nil || !strings.Contains(err.Error(), app.RefusedPullRequest) {
		t.Fatalf("a pull request pipeline publishes nothing: %v", err)
	}
}

// Every --on-behalf-of says the name is the person's cluster username: the
// own-change rule compares it with the approver's, so a Git login never matches.
func TestOnBehalfOfHelpNamesTheClusterUsername(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{}, defaultDeps())
	for _, path := range [][]string{{"publish"}, {"delivery", "propose"}, {"delivery", "plan"}} {
		cmd, _, err := root.Find(path)
		if err != nil {
			t.Fatal(err)
		}
		if usage := cmd.Flags().Lookup("on-behalf-of").Usage; !strings.Contains(usage, "Kubernetes username") || !strings.Contains(usage, "OIDC prefix") {
			t.Errorf("%v --on-behalf-of: %q", path, usage)
		}
	}
}

// TestPublishCommandDerivedFlags: the flags that shape a derived publish
// section reach the engine, with the process environment.
func TestPublishCommandDerivedFlags(t *testing.T) {
	var got app.PublishOptions
	_, err := runPublish(t, publishDeps(&publish.Result{Plan: publishPlan(true)}, nil, &got), "text", "--plan",
		"--image", "r.io/x@sha256:abc", "--registry", "r.io/acme", "--sign-key", "/k/cosign.key", "--no-transparency-log")
	if err != nil || got.Image != "r.io/x@sha256:abc" || got.Registry != "r.io/acme" || got.SignKey != "/k/cosign.key" || !got.NoTransparencyLog || got.Getenv == nil {
		t.Fatalf("options %+v %v", got, err)
	}
}

// TestWaitPublishedRegistry: a Stage fed by the registry watch waits on
// status.published too, and says the watch has not accepted the digest.
func TestWaitPublishedRegistry(t *testing.T) {
	var got app.PublishOptions
	publishPoll = time.Millisecond
	stageWith := func(published ...any) deps {
		d := publishDeps(&publish.Result{Plan: publishPlan(true), Digests: map[string]string{}, Deploy: "reg/deploy@" + cliA}, nil, &got)
		cluster := d.newDynamic
		d.newDynamic = func() (dynamic.Interface, error) {
			c, err := cluster()
			c.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "stages", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, u("delivery.pacto.trianalab.io/v1", "Stage", "payments-prod", map[string]any{
					"spec": map[string]any{"service": map[string]any{"name": "payments"}, "applyRef": map[string]any{"name": "payments"},
						"candidates": map[string]any{"registry": map[string]any{}}},
					"status": map[string]any{"published": published}}), nil
			})
			return c, err
		}
		return d
	}
	out, err := runPublish(t, stageWith(), "text", "--propose", "prod/payments-prod", "--propose-timeout", "5ms", "--on-behalf-of", "dana")
	wantRun(t, out, err, true, "the registry watch has not accepted "+cliA+" yet: see pacto delivery trust payments")
	out, err = runPublish(t, stageWith(cliA), "text", "--propose", "prod/payments-prod", "--propose-timeout", "5ms", "--on-behalf-of", "dana")
	wantRun(t, out, err, false, "Proposed "+cliA+" on prod/payments-prod")
}

// runPublishErr is runPublish keeping stderr too.
func runPublishErr(t *testing.T, d deps, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	v := viper.New()
	v.Set(outputFormatKey, "text")
	cmd := newPublishCommand(app.NewService(nil, nil), v, d, newRunRecorder("test", d))
	out, errw := &strings.Builder{}, &strings.Builder{}
	cmd.SetOut(out)
	cmd.SetErr(errw)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errw.String(), err
}

func TestPublishPrintsIndexLine(t *testing.T) {
	var got app.PublishOptions
	res := &publish.Result{Plan: publishPlan(true), Actions: []string{"pushed bundle"}, Digests: map[string]string{},
		Index: "indexed as reg/pacto-index:0123456789abcdef-1.0.0"}
	out, stderr, err := runPublishErr(t, publishDeps(res, nil, &got), "--index", "reg/pacto-index")
	wantRun(t, out, err, false, "Index: indexed as reg/pacto-index:0123456789abcdef-1.0.0")
	expect(t, stderr == "" && got.Index == "reg/pacto-index", "stderr: %q index %q", stderr, got.Index)
}

func TestPublishPrintsIndexWarning(t *testing.T) {
	var got app.PublishOptions
	res := &publish.Result{Plan: publishPlan(true), Actions: []string{"pushed bundle"}, Digests: map[string]string{},
		Index: "not indexed in reg/pacto-index: denied"}
	out, stderr, err := runPublishErr(t, publishDeps(res, nil, &got))
	wantRun(t, out, err, false, "pushed bundle")
	expect(t, strings.Contains(stderr, "warning: not indexed in reg/pacto-index: denied") && !strings.Contains(out, "Index:"),
		"stdout %q stderr %q", out, stderr)
}
