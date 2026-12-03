package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestCIConfigEnvironmentKey: --environment, the config key
// publish.environment and PACTO_PUBLISH_ENVIRONMENT name one environment;
// none names none, and --environment or --wait without --publish is an
// error.
func TestCIConfigEnvironmentKey(t *testing.T) {
	ciEnvOff(t)
	statsOff(t)
	t.Setenv("PACTO_PUBLISH_ENVIRONMENT", "")
	dir := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "pacto.yaml")
	if err := os.WriteFile(cfg, []byte("publish:\n  environment: pr-9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) *app.CIPublishOptions {
		t.Helper()
		var got app.CIPublishOptions
		if _, _, err := runRoot(t, ciPubDeps(pubRows()[2:], "", &got), nil, append([]string{"ci", dir, "--publish", "--registry", "ghcr.io/acme"}, args...)...); err != nil {
			t.Fatal(err)
		}
		return &got
	}
	if got := run("--environment", "pr-482", "--wait", "2m"); got.Environment == nil || got.Environment.Name != "pr-482" || got.Environment.Wait != 2*time.Minute {
		t.Fatalf("flag: %+v", got.Environment)
	}
	if got := run("--config", cfg); got.Environment == nil || got.Environment.Name != "pr-9" || got.Environment.Wait != app.DefaultCIEnvironmentWait {
		t.Fatalf("config key: %+v", got.Environment)
	}
	if got := run(); got.Environment != nil {
		t.Fatalf("no environment named: %+v", got.Environment)
	}
	t.Setenv("PACTO_PUBLISH_ENVIRONMENT", "pr-7")
	if got := run(); got.Environment == nil || got.Environment.Name != "pr-7" {
		t.Fatalf("environment variable: %+v", got.Environment)
	}
	for _, f := range [][]string{{"--environment", "pr-482"}, {"--wait", "1m"}} {
		if _, _, err := runRoot(t, defaultDeps(), nil, append([]string{"ci", dir}, f...)...); err == nil || !strings.Contains(err.Error(), f[0]+" needs --publish") {
			t.Errorf("%v without --publish: %v", f, err)
		}
	}
}

// TestCIEnvironmentHubIsTheCurrentContext: the environment's hub is the
// current kubeconfig context; one that cannot be reached is an error the
// run reports as an unread hub, and a waiting line goes to stderr.
func TestCIEnvironmentHubIsTheCurrentContext(t *testing.T) {
	ciEnvOff(t)
	statsOff(t)
	t.Setenv("PACTO_PUBLISH_ENVIRONMENT", "")
	var got app.CIPublishOptions
	d := ciPubDeps(pubRows()[2:], "", &got)
	d.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }
	if _, _, err := runRoot(t, d, nil, "ci", t.TempDir(), "--publish", "--registry", "ghcr.io/acme", "--environment", "pr-482"); err != nil {
		t.Fatal(err)
	}
	if _, err := got.Environment.Hub(t.Context(), "ghcr.io/acme"); err == nil || !strings.Contains(err.Error(), "reaching the hub cluster: no kubeconfig") {
		t.Fatalf("hub: %v", err)
	}
	got.Environment.Waiting("waiting for environment pr-482")

	// A reachable hub: the run reads its ladder and plans over its
	// members, and creates nothing there.
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "kube-system", "uid": clusterHubUID}}}
	c := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), ns)
	d.newDynamic = func() (dynamic.Interface, error) { return c, nil }
	if _, _, err := runRoot(t, d, nil, "ci", t.TempDir(), "--publish", "--registry", "ghcr.io/acme", "--environment", "pr-482"); err != nil {
		t.Fatal(err)
	}
	hub, err := got.Environment.Hub(t.Context(), "ghcr.io/acme")
	if err != nil || len(hub.Rungs) != 0 {
		t.Fatalf("hub %+v: %v", hub, err)
	}
	_, _ = hub.Plan(t.Context(), delivery.Request{Service: "payments", Environment: "pr-482", To: "sha256:" + strings.Repeat("a", 64)})
	for _, a := range c.Actions() {
		if a.GetVerb() == "create" && a.GetResource().Resource != "selfsubjectaccessreviews" && a.GetResource().Resource != "selfsubjectreviews" {
			t.Errorf("the CI run created %s on the hub", a.GetResource().Resource)
		}
	}
}
