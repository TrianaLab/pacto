package catalog

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func sandboxXR(runtime string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: AgentSandbox\nmetadata: {name: agent-sandbox-staging, namespace: team-a}\n" +
		"spec: {warmPoolSize: 2, cpuMillis: 500, memoryMiB: 512, egressCIDRs: [], idleTimeoutMinutes: 30, crossplane: {compositionRef: {name: agent-sandbox-" + runtime + "}}}"
}

func runtimeClass(name string) string {
	return "apiVersion: node.k8s.io/v1\nkind: RuntimeClass\nmetadata: {name: " + name + "}\nhandler: " + name
}

const sandboxAPI = "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata: {name: sandboxtemplates.extensions.agents.x-k8s.io}"

// TestSandboxRefusesWithoutItsRuntime: a cluster with no RuntimeClass for
// the adapter's runtime (kata on kind) composes nothing and reads Composed
// False RuntimeClassNotFound, so a sandbox no pod can run in never reads
// Ready; with the runtime but no agent-sandbox controller it reads
// SandboxAPINotServed.
func TestSandboxRefusesWithoutItsRuntime(t *testing.T) {
	t.Parallel()
	for _, rt := range []string{"gvisor", "kata"} {
		t.Run(rt, func(t *testing.T) {
			t.Parallel()
			pkg := "adapters/agent-sandbox/" + rt + "/crossplane"
			comp := "agent-sandbox-" + rt
			render(t, renderCase{pkg: pkg, composition: comp, xr: sandboxXR(rt), required: []string{sandboxAPI}}).refused(t, "RuntimeClassNotFound")
			render(t, renderCase{pkg: pkg, composition: comp, xr: sandboxXR(rt), required: []string{runtimeClass(rt)}}).refused(t, "SandboxAPINotServed")
		})
	}
}

// TestSandboxReadyOnceTheWarmPoolRuns: the composed template and warm pool
// are the v1beta1 kinds the agent-sandbox release serves, the template's
// pods run under the adapter's RuntimeClass, and the composite reads Ready
// only once the warm pool reports every sandbox it keeps ready.
func TestSandboxReadyOnceTheWarmPoolRuns(t *testing.T) {
	t.Parallel()
	for _, rt := range []string{"gvisor", "kata"} {
		t.Run(rt, func(t *testing.T) {
			t.Parallel()
			pkg := "adapters/agent-sandbox/" + rt + "/crossplane"
			comp := "agent-sandbox-" + rt
			required := []string{runtimeClass(rt), sandboxAPI}
			r := render(t, renderCase{pkg: pkg, composition: comp, xr: sandboxXR(rt), required: required})
			tpl := r.composed["SandboxTemplate"]
			if tpl == nil || tpl["apiVersion"] != "extensions.agents.x-k8s.io/v1beta1" || r.composed["SandboxWarmPool"]["apiVersion"] != "extensions.agents.x-k8s.io/v1beta1" {
				t.Fatalf("composed %v", r.composed)
			}
			pod := tpl["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
			if pod["runtimeClassName"] != rt {
				t.Errorf("runtimeClassName %v", pod["runtimeClassName"])
			}
			pool := func(ready int) string {
				return "apiVersion: extensions.agents.x-k8s.io/v1beta1\nkind: SandboxWarmPool\nmetadata: {name: agent-sandbox-staging, namespace: team-a, annotations: {crossplane.io/composition-resource-name: warm-pool}}\n" +
					"spec: {replicas: 2, sandboxTemplateRef: {name: agent-sandbox-staging}}\nstatus: {replicas: 2, readyReplicas: " + strconv.Itoa(ready) + "}"
			}
			if c := render(t, renderCase{pkg: pkg, composition: comp, xr: sandboxXR(rt), required: required, observed: pool(1)}).condition("Ready"); c == nil || c["status"] == "True" {
				t.Errorf("one of two sandboxes ready reads Ready: %v", c)
			}
			if c := render(t, renderCase{pkg: pkg, composition: comp, xr: sandboxXR(rt), required: required, observed: pool(2)}).condition("Ready"); c == nil || c["status"] != "True" {
				t.Errorf("every sandbox ready does not read Ready: %v", c)
			}
		})
	}
}

// TestObservabilityReadyOnceTheCollectorRuns: the OpenTelemetry Operator
// writes no Ready condition, so the composite reads Ready only once every
// collector pod reads Ready (status.scale.statusReplicas N/N).
func TestObservabilityReadyOnceTheCollectorRuns(t *testing.T) {
	t.Parallel()
	const pkg, comp = "adapters/observability/otel-collector/crossplane", "observability-otel-collector"
	xr := "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Observability\nmetadata: {name: shop-otel-staging, namespace: team-a}\n" +
		"spec: {endpoint: 'https://otlp.example.com', exporter: otlp, headersRef: '', samplingRatio: 0.1, crossplane: {compositionRef: {name: " + comp + "}}}"
	collector := func(replicas string) string {
		return "apiVersion: opentelemetry.io/v1beta1\nkind: OpenTelemetryCollector\nmetadata: {name: shop-otel-staging, namespace: team-a, annotations: {crossplane.io/composition-resource-name: collector}}\n" +
			"status: {scale: {replicas: 1, statusReplicas: '" + replicas + "'}}"
	}
	for replicas, want := range map[string]string{"": "False", "0/1": "False", "0/0": "False", "1/2": "False", "1/1": "True"} {
		observed := collector(replicas)
		if replicas == "" {
			observed = ""
		}
		if c := render(t, renderCase{pkg: pkg, composition: comp, xr: xr, observed: observed}).condition("Ready"); c == nil || c["status"] != want {
			t.Errorf("statusReplicas %q: Ready %v, want %s", replicas, c, want)
		}
	}
}

// TestAdapterCompositionsMatchTheInterfacePackage: every adapter
// Composition a provision picks composes with the very template its
// legacy twin in the interface package holds (only the header and the
// name differ), so a fix in one never stays out of the other. The model
// adapters once lost the policy readiness gate this way.
func TestAdapterCompositionsMatchTheInterfacePackage(t *testing.T) {
	t.Parallel()
	for _, c := range renames() {
		if c.oldPkg == "postgresql" || c.oldPkg == "vcluster" {
			continue // their adapters fold a producer branch or a class: TestRenamedCompositionsComposeTheSame holds them
		}
		body := func(pkg, comp string) []byte {
			data, err := os.ReadFile(filepath.Join(pkgDir(pkg), "composition-"+comp+".yaml"))
			if err != nil {
				t.Fatal(err)
			}
			i := bytes.Index(data, []byte("\nspec:\n"))
			if i < 0 {
				t.Fatalf("%s has no spec", comp)
			}
			return data[i:]
		}
		if !bytes.Equal(body(c.oldPkg, c.oldComp), body(c.newPkg, c.newComp)) {
			t.Errorf("%s/%s drifted from %s/%s", c.newPkg, c.newComp, c.oldPkg, c.oldComp)
		}
	}
}
