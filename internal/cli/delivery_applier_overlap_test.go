package cli

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// overlapRegistry is a registry whose <host>/acme/pacto-sources holds an
// Argo CD and a Flux source that both claim every namespace of eu-prod,
// written past the planner as a second writer would; it returns
// <host>/acme.
func overlapRegistry(t *testing.T) string {
	t.Helper()
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	reg := publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), host)
	repo := host + "/acme/pacto-sources"
	for tag, typ := range map[string]string{"argo-prod.1": "argocd", "flux-mirror.1": "flux"} {
		body, _ := json.Marshal(map[string]any{"type": typ, "cluster": "eu-prod", "namespace": "*"})
		d, err := reg.Write(t.Context(), repo, publish.Blob("application/vnd.pacto.source.v1+json", body, nil))
		if err == nil {
			err = reg.Tag(t.Context(), repo, d, tag)
		}
		expect(t, err == nil, "push %s: %v", tag, err)
	}
	return host + "/acme"
}

// registryDetection is a detection advertising registry as the installation's.
func registryDetection(t *testing.T, registry string) string {
	t.Helper()
	res := detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now()}
	if registry != "" {
		res.Installation = &detect.Installation{Registry: registry}
	}
	b, _ := json.Marshal(res)
	path := filepath.Join(t.TempDir(), "detected.json")
	expect(t, os.WriteFile(path, b, 0o600) == nil, "detection")
	return path
}

// statusOverlaps runs pacto delivery status --service payments with v and
// args, in JSON and as text.
func statusOverlaps(t *testing.T, v *viper.Viper, args ...string) (delivery.ServiceStatus, string) {
	t.Helper()
	var s delivery.ServiceStatus
	var text string
	for _, format := range []string{"json", "text"} {
		v.Set(outputFormatKey, format)
		cmd := newDeliveryCommand(app.NewService(nil, nil), v, readDeps(nil))
		out := &strings.Builder{}
		cmd.SetOut(out)
		cmd.SetErr(io.Discard)
		cmd.SetArgs(append([]string{"status", "--service", "payments"}, args...))
		expect(t, cmd.Execute() == nil, "%s status %v:\n%s", format, args, out)
		if format == "json" {
			expect(t, json.Unmarshal([]byte(out.String()), &s) == nil, "not a status: %s", out)
		}
		text = out.String()
	}
	return s, text
}

const overlapLine = "  prod/payments-prod ApplierOverlap: The argocd source argo-prod and the flux source flux-mirror " +
	"both claim namespace * of cluster eu-prod"

// TestDeliveryStatusShowsApplierOverlap: pacto delivery status reads the
// installation's data sources from --registry, delivery.registry or the
// registry --detected advertises, and names two appliers claiming a
// Stage's namespace on its row, in JSON and as text.
func TestDeliveryStatusShowsApplierOverlap(t *testing.T) {
	reg := overlapRegistry(t)
	config := viper.New()
	config.Set(deliveryRegistryKey, reg)
	for name, tc := range map[string]struct {
		v    *viper.Viper
		args []string
	}{
		"flag":      {viper.New(), []string{"--registry", reg}},
		"config":    {config, nil},
		"detection": {viper.New(), []string{"--detected", registryDetection(t, reg)}},
	} {
		s, text := statusOverlaps(t, tc.v, tc.args...)
		i := slices.IndexFunc(s.Stages, func(r delivery.StageRow) bool { return r.Stage == "payments-prod" })
		expect(t, i >= 0 && len(s.Stages[i].ApplierOverlap) == 1, "%s: no overlap on the row: %+v", name, s.Stages)
		expect(t, s.Stages[i].ApplierOverlap[0].Code == refusal.ApplierOverlap, "%s: %+v", name, s.Stages[i].ApplierOverlap)
		expect(t, unknownOf(s) == "", "%s: %v", name, s.Unreadable)
		expect(t, strings.Contains(text, "applier overlap:\n"+overlapLine), "%s text:\n%s", name, text)
	}
}

// TestDeliveryStatusOverlapUnknown: with no data sources it can read, pacto
// delivery status says the overlaps are unknown and why, in the dashboard's
// words, and the answer is partial.
func TestDeliveryStatusOverlapUnknown(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		why  string
	}{
		"no registry":     {nil, noInstallationRegistry},
		"no advertised":   {[]string{"--detected", registryDetection(t, "")}, "advertises no registry"},
		"unreadable":      {[]string{"--detected", filepath.Join(t.TempDir(), "missing.json")}, "names no registry"},
		"unreachable reg": {[]string{"--registry", "127.0.0.1:1/acme"}, "127.0.0.1:1"},
	} {
		s, text := statusOverlaps(t, viper.New(), tc.args...)
		const unknown = "the installation's data sources, so applier overlaps are unknown: "
		got := unknownOf(s)
		expect(t, s.Completeness == "partial" && strings.HasPrefix(got, unknown) && strings.Contains(got, tc.why),
			"%s: %s %v", name, s.Completeness, s.Unreadable)
		expect(t, strings.Contains(text, got) && !strings.Contains(text, "applier overlap:"), "%s text:\n%s", name, text)
	}
}

// TestApplierOverlapParity: pacto delivery status, pacto_delivery_status
// on a stdio pacto mcp --delivery (registry from --discover, as the
// dashboard's from its own) and on the dashboard's /mcp name the same
// overlaps, and say the same when the sources cannot be read.
func TestApplierOverlapParity(t *testing.T) {
	reg := overlapRegistry(t)
	for _, at := range []string{reg, "127.0.0.1:1/acme"} {
		cli, _ := statusOverlaps(t, viper.New(), "--registry", at)
		srv := mcpReadServer(t, readDeps(nil), map[string]string{"discover": at})
		text, isErr := callText(t, srv, "pacto_delivery_status", map[string]any{"service": "payments"})
		expect(t, !isErr, "stdio: %s", text)
		var stdio, dash delivery.ServiceStatus
		expect(t, json.Unmarshal([]byte(text), &stdio) == nil, "stdio: %s", text)
		w := newDashMCPWorld(t, nil)
		w.id.appliers = app.NewService(nil, nil).ApplierSources([]string{at})
		text, isErr = remoteCall(t, w.mcp(t), "person", "pacto_delivery_status", `{"service":"payments"}`)
		expect(t, !isErr && json.Unmarshal([]byte(text), &dash) == nil, "dashboard: %s", text)
		want := overlapsOf(cli)
		expect(t, len(want) > 0, "%s: no rows", at)
		expect(t, reflect.DeepEqual(want, overlapsOf(stdio)) && reflect.DeepEqual(want, overlapsOf(dash)),
			"%s differs:\ncli:   %v\nstdio: %v\ndash:  %v", at, want, overlapsOf(stdio), overlapsOf(dash))
		expect(t, unknownOf(cli) == unknownOf(stdio) && unknownOf(cli) == unknownOf(dash),
			"%s unknown differs:\ncli:   %q\nstdio: %q\ndash:  %q", at, unknownOf(cli), unknownOf(stdio), unknownOf(dash))
	}
}

// overlapsOf is each row's overlaps, by Stage.
func overlapsOf(s delivery.ServiceStatus) map[string][]refusal.Refusal {
	out := map[string][]refusal.Refusal{}
	for _, r := range s.Stages {
		out[r.Namespace+"/"+r.Stage] = r.ApplierOverlap
	}
	return out
}

// unknownOf is the answer's note that the overlaps are unknown, "" for none.
func unknownOf(s delivery.ServiceStatus) string {
	i := slices.IndexFunc(s.Unreadable, func(u string) bool { return strings.Contains(u, "applier overlaps are unknown") })
	if i < 0 {
		return ""
	}
	return s.Unreadable[i]
}
