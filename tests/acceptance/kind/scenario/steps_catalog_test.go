package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const catalogVars = "vars: {PACTO: pacto, REG_HOST: 10.0.0.1:5000, LREG: '127.0.0.1:5651', LOCAL_REG_PORT: '5651'}\n"

func catalogRunner(t *testing.T, actions string, f *fake) *testRunner {
	t.Helper()
	return newRawRunner(t, strings.Replace(steps(actions), "steps:", catalogVars+"steps:", 1), f, nil)
}

const composition = `spec:
  pipeline:
    - input:
        spec:
          url: oci://ghcr.io/trianalab/pacto/mirror/vcluster
          tag: 1.0.0
`

// helmComposition installs a chart of the catalog's charts.yaml mirror.
const helmComposition = `            spec:
              forProvider:
                chart: {url: "oci://ghcr.io/trianalab/pacto/catalog/charts/grafana:15.1.0@sha256:aa"}
`

const chartsYAML = `charts:
  - {name: grafana, upstream: oci://ghcr.io/grafana-community/helm-charts/grafana, version: 15.1.0, digest: "sha256:aa", mirror: oci://ghcr.io/trianalab/pacto/catalog/charts/grafana}
`

func TestCatalogPush(t *testing.T) {
	f := &fake{}
	tr := catalogRunner(t, "      - catalogPush: {base: '${REG_HOST}/upstream', version: 9.9.0, key: /k/upstream.key}\n        save: PACK\n      - pass: ${PACK}\n", f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	push := f.call(t, "gencatalogpack")
	if got := strings.Join(push.Argv, " "); got != "go run ./cmd/gencatalogpack push --dir "+filepath.Join(tr.root, "catalog", "starter")+" --base 10.0.0.1:5000/upstream --version 9.9.0 --sign-key /k/upstream.key" ||
		push.Dir != tr.root || !strings.Contains(strings.Join(push.Env, " "), "HTTP_PROXY=http://127.0.0.1:5651 NO_PROXY= no_proxy= PACTO_INSECURE_REGISTRIES=10.0.0.1:5000") {
		t.Errorf("push %s in %s", got, push.Dir)
	}
	if !strings.Contains(tr.out.String(), "PASS: 10.0.0.1:5000/upstream/starter-catalog:9.9.0") || f.ran("push.sh") {
		t.Errorf("out %s", tr.out.String())
	}

	// Mirrored: the charts pushed over a fresh forward, the tree rewritten.
	f = (&fake{}).on("push.sh", bad("connection reset"), ok(""))
	tr = catalogRunner(t, "      - catalogPush: {base: b, version: '1', key: k, mirror: {namespace: ns, target: svc/pacto-registry, local: '${LOCAL_REG_PORT}', remote: '5000'}}\n", f)
	writeFiles(t, tr.root, map[string]string{"catalog/starter/adapters/vcluster/composition.yaml": composition,
		"catalog/starter/adapters/lgtm/composition.yaml": helmComposition, "catalog/starter/charts.yaml": chartsYAML})
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if got := strings.Join(f.call(t, "oras").Argv, " "); got != "oras cp --to-plain-http ghcr.io/grafana-community/helm-charts/grafana@sha256:aa 127.0.0.1:5651/catalog/charts/grafana:15.1.0" {
		t.Errorf("oras %s", got)
	}
	mirrored := filepath.Join(tr.vars.saved["WORK"], "starter-mirrored")
	if got := readOr(t, filepath.Join(mirrored, "adapters/vcluster/composition.yaml")); !strings.Contains(got, "          url: oci://10.0.0.1:5000/mirror/vcluster\n          insecure: true\n          tag: 1.0.0\n") {
		t.Errorf("mirrored:\n%s", got)
	}
	if got := readOr(t, filepath.Join(tr.vars.saved["WORK"], "starter-mirrored", "adapters/lgtm/composition.yaml")); got != `            spec:
              forProvider:
                plainHTTP: true
                chart: {url: "oci://10.0.0.1:5000/catalog/charts/grafana:15.1.0@sha256:aa"}
` {
		t.Errorf("mirrored chart:\n%s", got)
	}
	if len(f.started) != 1 || !strings.Contains(strings.Join(f.call(t, "push.sh").Argv, " "), "release/mirror/push.sh push 127.0.0.1:5651/mirror") ||
		!strings.Contains(strings.Join(f.call(t, "gencatalogpack").Argv, " "), "--dir "+mirrored) {
		t.Errorf("calls %v started %v", f.calls, f.started)
	}
}

func TestCatalogPushFailures(t *testing.T) {
	const mirror = "mirror: {namespace: ns, target: svc/r, local: '5651', remote: '5000'}"
	for name, tc := range map[string]struct {
		actions string
		f       *fake
		want    string
	}{
		"expand":   {"      - catalogPush: {base: '${NOPE}', version: '1', key: k}\n", &fake{}, "undefined variable NOPE"},
		"push":     {"      - catalogPush: {base: b, version: '1', key: k}\n", (&fake{}).on("gencatalogpack", bad("unsigned")), "gencatalogpack pushes the starter catalog to b: got unsigned"},
		"mirror":   {"      - catalogPush: {base: b, version: '1', key: k, " + mirror + "}\n", (&fake{}).on("push.sh", bad("reset")), "the starter catalog's charts are mirrored to 127.0.0.1:5651/mirror: got reset"},
		"local":    {"      - catalogPush: {base: b, version: '1', key: k, mirror: {namespace: ns, target: t, local: '${NOPE}', remote: '1'}}\n", &fake{}, "undefined variable NOPE"},
		"tree":     {"      - catalogPush: {base: b, version: '1', key: k, dir: /absent, " + mirror + "}\n", &fake{}, "no such file"},
		"forwards": {"      - catalogPush: {base: b, version: '1', key: k, " + mirror + "}\n", &fake{startErr: errors.New("no kubectl")}, "mirrored to 127.0.0.1:5651/mirror: got no kubectl"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := catalogRunner(t, tc.actions, tc.f).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	// A chart oras cannot copy, and a charts.yaml that does not parse.
	for name, tc := range map[string]struct {
		charts string
		f      *fake
		want   string
	}{
		"oras":  {chartsYAML, (&fake{}).on("oras", bad("denied")), "mirrored to 127.0.0.1:5651/mirror: got denied"},
		"parse": {"charts: {", &fake{}, "mirrored to 127.0.0.1:5651/mirror: got yaml"},
	} {
		tr := catalogRunner(t, "      - catalogPush: {base: b, version: '1', key: k, "+mirror+"}\n", tc.f)
		writeFiles(t, tr.root, map[string]string{"catalog/starter/charts.yaml": tc.charts})
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, fl, tc.want)
		}
	}
	tr := newRawRunner(t, steps("      - catalogPush: {base: b, version: '1', key: k}\n"), &fake{}, nil)
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable REG_HOST") {
		t.Errorf("no REG_HOST: %v", fl)
	}
	tr = newRawRunner(t, strings.Replace(steps("      - catalogPush: {base: b, version: '1', key: k}\n"), "steps:", "vars: {REG_HOST: r}\nsteps:", 1), &fake{}, nil)
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable LREG") {
		t.Errorf("no LREG: %v", fl)
	}
	// An unreadable file, and a copy that cannot replace the last one.
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.yaml": composition})
	_ = os.Chmod(filepath.Join(dir, "a.yaml"), 0o000)
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "a.yaml"), 0o644) })
	if err := mirrorTree(dir, filepath.Join(t.TempDir(), "out"), "r"); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("unreadable: %v", err)
	}
	parent := t.TempDir()
	writeFiles(t, parent, map[string]string{"out/x": ""})
	_ = os.Chmod(filepath.Join(parent, "out"), 0o500)
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(parent, "out"), 0o755) })
	if err := mirrorTree(t.TempDir(), filepath.Join(parent, "out"), "r"); err == nil {
		t.Error("a copy that cannot be removed was replaced")
	}
}

const catalogPlan = `{"declarations":"apiVersion: v1\nkind: Note\n---\napiVersion: pkg.crossplane.io/v1\nkind: Configuration\nmetadata:\n  name: queue-nats\n---\napiVersion: pkg.crossplane.io/v1\nkind: Configuration\nmetadata:\n  name: postgresql-aws-rds\n"}`

func TestCatalogImport(t *testing.T) {
	f := (&fake{}).on("block plan", ok(catalogPlan))
	tr := catalogRunner(t, "      - catalogImport: {pack: '${REG_HOST}/upstream/starter-catalog:1.0.0', registry: '${REG_HOST}/acme', trustKey: /k/up.pub, signKey: /k/org.key, skipPackages: [postgresql-aws-rds]}\n", f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	plan := filepath.Join(tr.vars.saved["WORK"], "catalog-plan.json")
	if got := strings.Join(f.call(t, "block plan").Argv, " "); got != "pacto block plan offering --start catalog:oci://10.0.0.1:5000/upstream/starter-catalog:1.0.0 --registry 10.0.0.1:5000/acme --trust-key /k/up.pub -o json" ||
		readOr(t, plan) != catalogPlan {
		t.Errorf("plan %s", got)
	}
	if got := strings.Join(f.call(t, "block publish").Argv, " "); got != "pacto block publish --plan "+plan+" --registry 10.0.0.1:5000/acme --trust-key /k/up.pub --sign-key /k/org.key --rekor-url= -o json" {
		t.Errorf("publish %s", got)
	}
	if got := f.call(t, "apply -f -").Stdin; got != "---\napiVersion: pkg.crossplane.io/v1\nkind: Configuration\nmetadata:\n  name: queue-nats\n" {
		t.Errorf("applied:\n%s", got)
	}
	if !f.ran("kubectl wait --for=condition=Healthy configurations.pkg.crossplane.io --all --timeout=600s") {
		t.Error("no Healthy wait")
	}
}

func TestCatalogImportFailures(t *testing.T) {
	const action = "      - catalogImport: {pack: p, registry: r, trustKey: t, signKey: s}\n"
	for name, tc := range map[string]struct {
		actions string
		f       *fake
		want    string
	}{
		"plan":    {action, (&fake{}).on("block plan", Result{Exit: 1, Stdout: `{"error":"untrusted"}`}), `pacto block plan --start catalog:oci://p plans: got {"error":"untrusted"}`},
		"publish": {action, (&fake{}).on("block publish", bad("denied")), "pacto block publish --plan of the catalog p succeeds: got denied"},
		"healthy": {action, (&fake{}).on("condition=Healthy", bad("timed out")), "the Configurations read Healthy within 600s"},
		"sign":    {strings.Replace(action, "signKey: s", "signKey: '${NOPE}'", 1), &fake{}, "undefined variable NOPE"},
		"pack":    {strings.Replace(action, "pack: p", "pack: '${NOPE}'", 1), &fake{}, "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := catalogRunner(t, tc.actions, tc.f).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	tr := catalogRunner(t, action, &fake{})
	tr.vars.saved["WORK"] = filepath.Join(t.TempDir(), "absent")
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no such file") {
		t.Errorf("plan file: %v", fl)
	}
	if got := configurations("", nil); got != "" {
		t.Errorf("no declarations: %q", got)
	}
	if got := configurations("---\nmetadata:\n  name: \n", []string{"x"}); got != "---\nmetadata:\n  name: \n\n" {
		t.Errorf("an empty name: %q", got)
	}
}

const dashboardDeploys = `{"items":[{"spec":{"template":{"spec":{"containers":[{"args":["--leader-elect"]}]}}}},
 {"spec":{"template":{"spec":{"containers":[{},{"args":["--dashboard-trusted-root-configmap=pacto-trusted-root"]}]}}}}]}`

func TestTrustCI(t *testing.T) {
	f := (&fake{}).on("get deploy -o json", ok(dashboardDeploys)).on("trusted-root", ok("pacto-trusted-root"))
	tr, msg := outcome(t, `      - trustCI: {refs: [acme/a@sha256:1, acme/b@sha256:2], signer: /bin/sign, root: /k/root.json, registry: 127.0.0.1:1,
          subject: ci, repository: src, release: rel, chart: /chart, namespace: ns, deliveryNamespace: dns}
`, f)
	if msg != "" {
		t.Fatal(msg)
	}
	for _, want := range []string{
		"/bin/sign -root /k/root.json -registry 127.0.0.1:1 -subject ci -repository src acme/a@sha256:1 acme/b@sha256:2",
		"helm upgrade rel /chart -n ns --reuse-values --set-file delivery.publishers.trustedRoot=/k/root.json --wait --timeout 300s",
		"kubectl -n dns rollout status deploy/pacto-operator-delivery --timeout=180s", "rollout status deployment/pacto-dashboard",
	} {
		if !f.ran(want) {
			t.Errorf("no call %s\n%s", want, tr.out.String())
		}
	}
	for name, tc := range map[string]struct {
		f    *fake
		want string
	}{
		"sign":    {(&fake{}).on("-subject", bad("no OIDC")), "the organization's CI (ci) signs a@sha256:1: got no OIDC"},
		"no flag": {(&fake{}).on("get deploy -o json", ok(`{"items":[]}`)), "the upgraded operator passes the dashboard --dashboard-trusted-root-configmap=NAME"},
		"mount":   {(&fake{}).on("get deploy -o json", ok(dashboardDeploys)).on("trusted-root", ok("old")), "within 2m0s, the operator mounts the trusted root pacto-trusted-root"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, msg := outcome(t, "      - trustCI: {refs: [a@sha256:1], signer: s, root: r, registry: g, subject: ci, repository: x, chart: c, namespace: n, deliveryNamespace: d}\n", tc.f); !strings.Contains(msg, tc.want) {
				t.Fatalf("%s, want %q", msg, tc.want)
			}
		})
	}
	if fl := newRawRunner(t, steps("      - trustCI: {refs: [a]}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable SIGN_BIN") {
		t.Errorf("defaults: %v", fl)
	}
	if fl := newRawRunner(t, steps("      - trustCI: {refs: ['${NOPE}'], signer: s, root: r, registry: g, subject: ci, repository: x, chart: c, namespace: n, deliveryNamespace: d}\n"),
		&fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("refs: %v", fl)
	}
}

func TestPortForwardReplacesItsOwn(t *testing.T) {
	f := &fake{}
	tr := newTestRunner(t, steps("      - pass: x\n"), f, nil)
	tr.dial = func(string) bool { return false }
	fwd := &PortForward{Namespace: "ns", Target: "svc/r", Local: "1", Remote: "2"}
	for i := 0; i < 2; i++ {
		_ = tr.portForward(t.Context(), tr.vars, fwd, "")
	}
	if len(f.started) != 2 || f.stopped != 1 {
		t.Errorf("started %d, stopped %d", len(f.started), f.stopped)
	}
}
