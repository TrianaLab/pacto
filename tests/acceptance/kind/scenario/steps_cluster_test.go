package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixtures and the record lines lib.sh _shared_objects and
// _shared_kube_system printed for them (bash and jq, run once on a fake
// kubectl).
const (
	apiResources = `bindings                                       v1                                true         Binding
configmaps                        cm           v1                                true         ConfigMap
events                            ev           v1                                true         Event
namespaces                        ns           v1                                false        Namespace
deployments                       deploy       apps/v1                           true         Deployment
apiservices                                    apiregistration.k8s.io/v1         false        APIService
events                            ev           events.k8s.io/v1                  true         Event
customresourcedefinitions         crd,crds     apiextensions.k8s.io/v1           false        CustomResourceDefinition
`
	clusterObjects = `{"items":[
{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"default"}},
{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"default"}},
{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"kube-root-ca.crt","namespace":"default"}},
{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"owned","namespace":"kube-system","ownerReferences":[{"name":"x"}]}},
{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"coredns","namespace":"kube-system","ownerReferences":[]}},
{"apiVersion":"apiregistration.k8s.io/v1","kind":"APIService","metadata":{"name":"v1.","labels":{"kube-aggregator.kubernetes.io/automanaged":"onstart"}}},
{"apiVersion":"apiregistration.k8s.io/v1","kind":"APIService","metadata":{"name":"v1beta1.metrics","labels":{"a":"b"}}},
{"apiVersion":"events.k8s.io/v1","kind":"Event","metadata":{"name":"e","namespace":"default"}},
{"apiVersion":"v1","kind":"Pod","metadata":{"name":"p","namespace":"default"}}
]}`
	recordedObjects = `-|apiservices.apiregistration.k8s.io/v1beta1.metrics
-|namespaces/default
default|configmaps/kube-root-ca.crt
kube-system|deployments.apps/coredns
`
	kubeSystemMaps     = `{"items":[{"metadata":{"name":"coredns"},"data":{"Corefile":".:53 {\n  errors\n}\n","z":"<&>\u007f"}},{"metadata":{"name":"empty"}},{"metadata":{"name":"e2"},"data":{}}]}`
	recordedKubeSystem = `[
  {
    "data": {
      "Corefile": ".:53 {\n  errors\n}\n",
      "z": "<&>\u007f"
    },
    "name": "coredns"
  },
  {
    "data": null,
    "name": "empty"
  },
  {
    "data": {},
    "name": "e2"
  }
]
`
	controlPlaneID = "0123456789abcdef"
)

func withTeardown(actions, teardown string) string {
	return steps(actions) + "teardown:\n" + teardown
}

// sharedRunner is a runner on a cluster a CI group shares; it returns the
// record's directory.
func sharedRunner(t *testing.T, body string, f *fake) (*testRunner, string) {
	t.Helper()
	tr := newTestRunner(t, body, f, nil)
	tmp := t.TempDir()
	tr.vars.saved["PACTO_KIND_SHARED"] = "1"
	tr.vars.saved["RUNNER_TEMP"] = tmp
	return tr, filepath.Join(tmp, "kind-shared", "c-"+controlPlaneID[:12])
}

func readOr(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func TestKindCluster(t *testing.T) {
	f := (&fake{}).on("kind get clusters", ok(""), ok("other\nc\n")).on("kind get kubeconfig", ok("apiVersion: v1\n"))
	tr := newTestRunner(t, withTeardown("      - kindCluster: {name: c, start: true}\n      - kindCluster: {name: c}\n",
		"  - kindCluster: {name: c, teardown: true, namespace: ns}\n"), f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !f.ran("kind create cluster --name c --wait 90s") || !f.ran("kind delete cluster --name c") || f.ran("docker inspect") {
		t.Errorf("calls %v", f.calls)
	}
	if kc := tr.vars.saved["KUBECONFIG"]; readOr(t, kc) != "apiVersion: v1\n" {
		t.Errorf("KUBECONFIG %s", kc)
	}

}

func TestKindClusterInfra(t *testing.T) {
	// The background creation and every retry fail: an infrastructure failure.
	f := (&fake{}).on("kind create", bad("boom"))
	tr := newTestRunner(t, steps("      - kindCluster: {name: c, start: true, config: /k.yaml}\n      - kindCluster: {name: c, config: /k.yaml}\n"), f, nil)
	fl := tr.failure(t)
	out := tr.out.String()
	if fl == nil || !fl.Infra || !strings.Contains(fl.Error(), "create kind cluster c works within 3 attempts: got boom") ||
		!strings.Contains(out, "background cluster creation failed; trying again") || !strings.Contains(out, "INFRASTRUCTURE FAILED: create kind cluster c (3 attempts)") ||
		!f.ran("--config /k.yaml") || !f.ran("kind delete cluster --name c") {
		t.Fatalf("%v\n%s", fl, out)
	}

}

func TestKindClusterExists(t *testing.T) {
	// An existing cluster is not created again.
	f := (&fake{}).on("kind get clusters", ok("c\n"))
	if _, msg := outcome(t, "      - kindCluster: {name: c, start: true}\n", f); msg != "" || f.ran("kind create") {
		t.Fatalf("%s %v", msg, f.calls)
	}
}

func TestKindClusterFailures(t *testing.T) {
	f := (&fake{}).on("kind get clusters", ok("c")).on("kind get kubeconfig", bad("no such cluster"))
	if _, msg := outcome(t, "      - kindCluster: {name: c}\n", f); !strings.Contains(msg, "kind writes the kubeconfig of c: got no such cluster") {
		t.Errorf("kubeconfig: %s", msg)
	}
	tr := newTestRunner(t, steps("      - kindCluster: {name: c}\n"), (&fake{}).on("kind get clusters", ok("c")), nil)
	tr.vars.saved["WORK"] = filepath.Join(t.TempDir(), "absent")
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no such file") {
		t.Errorf("kubeconfig write: %v", fl)
	}
	tr, _ = sharedRunner(t, steps("      - kindCluster: {name: c}\n"), (&fake{}).on("kind get clusters", ok("c")).on("docker inspect", ok(controlPlaneID)))
	file := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(file, nil, 0o644)
	tr.vars.saved["RUNNER_TEMP"] = file
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "not a directory") {
		t.Errorf("record dir: %v", fl)
	}
	if fl := newRawRunner(t, steps("      - kindCluster: {name: '${NOPE}'}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("expand: %v", fl)
	}
	dir := t.TempDir()
	for body, want := range map[string]string{
		"      - kindCluster: {name: ''}\n":                             "kindCluster needs a name",
		"      - kindCluster: {name: c, start: true, teardown: true}\n": "either starts or tears down",
	} {
		if _, err := Load(writeScenario(t, dir, "s.yaml", steps(body))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load: %v, want %q", err, want)
		}
	}
}

func sharedFake() *fake {
	return (&fake{}).on("kind get clusters", ok("c")).on("kind get kubeconfig", ok("kc")).on("docker inspect", ok(controlPlaneID+"\n")).
		on("api-resources", ok(apiResources)).on("-n kube-system get configmap", ok(kubeSystemMaps)).on("kubectl get bindings,", ok(clusterObjects)).
		on("kind get nodes", ok("n1\nn2\n")).on("docker exec n1", ok("b\na\n")).on("docker exec n2", bad("ls: no such file"))
}

func TestSharedRecord(t *testing.T) {
	f := sharedFake()
	tr, st := sharedRunner(t, steps("      - kindCluster: {name: c, noReuse: true}\n"), f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	for name, want := range map[string]string{"objects": recordedObjects, "kube-system": recordedKubeSystem, "certs.d": "n1 a\nn1 b\n", "config": "none\n", "audit": ""} {
		if got := readOr(t, filepath.Join(st, name)); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
		}
	}
	if !strings.Contains(strings.Join(f.call(t, "kubectl get bindings").Argv, " "),
		"get bindings,configmaps,namespaces,deployments.apps,apiservices.apiregistration.k8s.io,customresourcedefinitions.apiextensions.k8s.io -A -o json") {
		t.Errorf("types %v", f.call(t, "kubectl get bindings").Argv)
	}

	// A kind config whose API server writes an audit log: recorded so.
	tr, st = sharedRunner(t, steps("      - kindCluster: {name: c, config: '${WORK}/kind.yaml'}\n"), sharedFake())
	cfg := filepath.Join(tr.vars.saved["WORK"], "kind.yaml")
	_ = os.WriteFile(cfg, []byte("audit-log-path: /x\n"), 0o644)
	if fl := tr.failure(t); fl != nil || readOr(t, filepath.Join(st, "audit")) != "" ||
		readOr(t, filepath.Join(st, "config")) != "157304389\n" {
		t.Fatalf("%v %q", fl, readOr(t, filepath.Join(st, "config")))
	}

	// Objects that cannot be listed: the cluster will not be reused.
	tr, st = sharedRunner(t, steps("      - kindCluster: {name: c}\n"), (&fake{}).on("kind get clusters", ok("c")).on("docker inspect", ok(controlPlaneID)))
	if fl := tr.failure(t); fl != nil || readOr(t, filepath.Join(st, "audit")) != "" || readOr(t, filepath.Join(st, "objects")) != "" ||
		!strings.Contains(tr.out.String(), "shared cluster c: could not list its objects; it will not be reused") {
		t.Fatalf("%v %s", fl, tr.out.String())
	}
}

func TestSharedReuseAndDrop(t *testing.T) {
	record := func(st string, files ...string) {
		_ = os.MkdirAll(st, 0o755)
		for _, f := range files {
			body := ""
			if f == "config" {
				body = "none\n"
			}
			_ = os.WriteFile(filepath.Join(st, f), []byte(body), 0o644)
		}
	}
	f := sharedFake()
	tr, st := sharedRunner(t, steps("      - kindCluster: {name: c, start: true}\n      - kindCluster: {name: c}\n"), f)
	record(st, "config")
	if fl := tr.failure(t); fl != nil || strings.Count(tr.out.String(), "shared cluster c: reused") != 1 || f.ran("api-resources") || f.ran("kind delete") {
		t.Fatalf("reuse: %v %s", fl, tr.out.String())
	}
	f = sharedFake()
	tr, st = sharedRunner(t, steps("      - kindCluster: {name: c}\n"), f)
	record(st, "config", "audit")
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "created again, its control plane writes an audit log") || !f.ran("kind delete cluster --name c") {
		t.Fatalf("audit: %v %s", fl, tr.out.String())
	}
	f = sharedFake()
	tr, st = sharedRunner(t, steps("      - kindCluster: {name: c, config: /absent.yaml}\n"), f)
	record(st, "config")
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "created again, this scenario asks for another kind config") {
		t.Fatalf("config: %v %s", fl, tr.out.String())
	}
}

func TestKindClusterTeardown(t *testing.T) {
	for name, tc := range map[string]struct {
		saved      map[string]string
		fails      bool
		want       string
		deleteWant bool
	}{
		"failed in CI":  {map[string]string{"CI": "true"}, true, "failed in CI — leaving namespace 'ns' in kind cluster 'c' for the diagnostics step", false},
		"passed in CI":  {map[string]string{"CI": "true"}, false, "", true},
		"kept":          {map[string]string{"KEEP_E2E_CLUSTER": "1"}, false, "for inspection (KUBECONFIG=unset)", false},
		"shared":        {map[string]string{"PACTO_KIND_SHARED": "1"}, false, "", false},
		"kept, with kc": {map[string]string{"KEEP_E2E_CLUSTER": "1", "KUBECONFIG": "/kc"}, false, "(KUBECONFIG=/kc)", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("false", bad("no"))
			action := "      - pass: fine\n"
			if tc.fails {
				action = "      - run: ['false']\n"
			}
			tr := newTestRunner(t, withTeardown(action, "  - kindCluster: {name: c, teardown: true, namespace: ns}\n"), f, nil)
			for k, v := range tc.saved {
				tr.vars.saved[k] = v
			}
			_ = tr.failure(t)
			if !strings.Contains(tr.out.String(), tc.want) || f.ran("kind delete") != tc.deleteWant {
				t.Errorf("%s\n%v", tr.out.String(), f.calls)
			}
		})
	}
}

func TestSharedHelpers(t *testing.T) {
	tr := newTestRunner(t, steps("      - pass: x\n"), (&fake{}).on("docker inspect", ok("short")).on("kube-system", bad("down")), nil)
	tr.vars.saved["PACTO_KIND_SHARED"] = "1"
	k := &kindCluster{ctx: context.Background(), r: tr.Runner, s: tr.vars, name: "c"}
	if k.state() != "" || k.kubeSystem() != "" || k.nodeDirs() != "" {
		t.Error("a short id, unreadable ConfigMaps or no nodes give nothing")
	}
	for name, f := range map[string]*fake{
		"no types":  (&fake{}).on("api-resources", ok("")),
		"no output": (&fake{}).on("api-resources", ok(apiResources)).on("kubectl get", ok("  ")),
		"not json":  (&fake{}).on("api-resources", ok(apiResources)).on("kubectl get", ok("{")),
	} {
		tr.cmd = f
		if _, listed := k.objects(); listed {
			t.Errorf("%s: listed", name)
		}
	}
	for in, want := range map[string]uint32{"": 4294967295, "hello\n": 3015617425, strings.Repeat("a", 300): 1664553091} {
		if got := cksum([]byte(in)); got != want {
			t.Errorf("cksum(%.10q) = %d, want %d", in, got, want)
		}
	}
	if got := jqPretty(map[string]string{"a": "\u2028\u2029\x7f"}); got != "{\n  \"a\": \"\u2028\u2029\\u007f\"\n}\n" {
		t.Errorf("jqPretty %q", got)
	}
}
