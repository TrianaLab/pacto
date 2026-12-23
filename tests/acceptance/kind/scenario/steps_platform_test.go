package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const platformAction = `      - installPlatform:
          release: pacto-operator
          chart: /chart
          namespace: ns
          namespaces: [dns, team-a]
          keys: ${WORK}/keys
          values: /values.yaml
          set: [profile=platform]
          setFile: ["blocks.publishers[0].key=/up.pub"]
          deliveryNamespace: dns
          gatewayNamespace: gw
          adapter: adapter
`

const readyRelease = `{"spec":{"serviceAccountName":"pacto-operator-idp-installer"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`

// platformFake answers a platform install that works.
func platformFake() *fake {
	return (&fake{}).on("docker network inspect kind", ok("fc00:f853::/64 172.18.0.0/16 ")).
		on("get helmreleases", ok(readyRelease)).
		on("Accepted", ok("True")).on("checksum-trust-managed", ok("abc")).on("clusterissuers", ok("True"))
}

func platformRunner(t *testing.T, actions string, f *fake) *testRunner {
	t.Helper()
	tr := newRawRunner(t, strings.Replace(steps(actions), "steps:", "vars: {PACTO: /bin/pacto}\nsteps:", 1), f, nil)
	writeFiles(t, filepath.Join(tr.vars.saved["WORK"], "keys"), map[string]string{"e2e-ca.crt": "CA PEM\n"})
	return tr
}

func TestInstallPlatform(t *testing.T) {
	f := platformFake()
	tr := platformRunner(t, platformAction, f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	keys := filepath.Join(tr.vars.saved["WORK"], "keys")
	for _, want := range []string{
		"kubectl apply -f https://raw.githubusercontent.com/metallb/", "kubectl apply --server-side -f https://raw.githubusercontent.com/cloudnative-pg/",
		"kubectl -n dns create secret generic recorder-key --from-file=key.pem=" + keys + "/recorder.key",
		"/bin/pacto evidence keygen --out " + keys + "/evidence --key-id runtime",
		"--from-file=" + keys + "/evidence/runtime.pub",
		"helm install pacto-operator /chart -n ns -f /values.yaml --set profile=platform --set-file blocks.publishers[0].key=/up.pub --wait --timeout 420s",
		"rollout restart deploy/pacto-operator", "kubectl -n gw patch deploy envoy-gateway",
		"kubectl -n cert-manager create secret tls e2e-ca-issuer --cert=" + keys + "/e2e-ca.crt --key=" + keys + "/e2e-ca.key",
	} {
		if !f.ran(want) {
			t.Errorf("no call %s", want)
		}
	}
	var stdins []string
	for _, c := range f.calls {
		stdins = append(stdins, c.Stdin)
	}
	all := strings.Join(stdins, "\n")
	for _, want := range []string{`"name":"team-a"`, `addresses: ["172.18.255.200-172.18.255.250"]`, base64.StdEncoding.EncodeToString([]byte("CA PEM\n")), `"kind":"ClusterIssuer"`} {
		if !strings.Contains(all, want) {
			t.Errorf("no manifest holds %s", want)
		}
	}
	if out := tr.out.String(); !strings.Contains(out, "PASS: pacto-evidence, adapter and Dex run") {
		t.Errorf("out %s", out)
	}
	// A second platform cluster on the kind network takes a pool of its own.
	f = platformFake()
	if fl := platformRunner(t, platformAction+"          pool: 254.200-254.250\n", f).failure(t); fl != nil {
		t.Fatal(fl)
	}
	pooled := false
	for _, c := range f.calls {
		pooled = pooled || strings.Contains(c.Stdin, `addresses: ["172.18.254.200-172.18.254.250"]`)
	}
	if !pooled {
		t.Error("no pool 172.18.254.200-172.18.254.250")
	}
}

func TestInstallPlatformFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f    *fake
		want string
	}{
		"namespace": {platformFake().first("apply -f - {\"apiVersion\":\"v1\",\"kind\":\"Namespace\"", bad("forbidden")), "the namespace ns exists: got forbidden"},
		"metallb":   {platformFake().first("metallb-native", bad("unreachable")), "install MetalLB works within 3 attempts"},
		"no subnet": {platformFake().first("docker network inspect", ok("fc00::/64")), "the kind network has an IPv4 subnet"},
		"pool":      {platformFake().first("IPAddressPool", bad("webhook not ready")), "within 3m0s, MetalLB takes the address pool"},
		"secret":    {platformFake().first("create secret generic e2e-ca", bad("exists")), "the Secret e2e-ca is created"},
		"install":   {platformFake().first("helm install", bad("timed out")), "the one helm install with profile platform rolls out"},
		"crossplane": {platformFake().first("deployment/crossplane", bad("not ready")),
			"the Crossplane Deployment is Ready"},
		"release": {platformFake().first("get helmreleases", ok(`{"spec":{"serviceAccountName":"pacto-operator-idp-installer"},"status":{"conditions":[{"type":"Ready","status":"False"}]}}`)),
			"within 10m0s, the HelmRelease pacto-operator-envoy-gateway reads Ready as pacto-operator-idp-installer"},
		"evidence": {platformFake().first("get deploy pacto-evidence", bad("NotFound")), "within 11m0s, the operator runs pacto-evidence"},
		"issuer":   {platformFake().first("clusterissuers", ok("False")), "within 3m0s, the ClusterIssuer e2e-ca reads Ready"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := platformRunner(t, platformAction, tc.f).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	tr := platformRunner(t, platformAction, platformFake())
	_ = os.Remove(filepath.Join(tr.vars.saved["WORK"], "keys", "e2e-ca.crt"))
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "e2e-ca.crt: no such file") {
		t.Errorf("no CA: %v", fl)
	}
	for _, field := range []string{"chart: /chart", "namespaces: [dns, team-a]", "set: [profile=platform]", `setFile: ["blocks.publishers[0].key=/up.pub"]`} {
		key, _, _ := strings.Cut(field, ": ")
		broken := strings.Replace(platformAction, field, key+": "+map[bool]string{true: "'${NOPE}'", false: "['${NOPE}']"}[key == "chart"], 1)
		if fl := platformRunner(t, broken, platformFake()).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
			t.Errorf("%s: %v", key, fl)
		}
	}
}

func TestHelmReleaseReady(t *testing.T) {
	for in, want := range map[string]bool{
		readyRelease: true,
		`{"spec":{"serviceAccountName":"other"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`: false,
		`{`: false,
	} {
		if helmReleaseReady(ok(in)) != want {
			t.Errorf("helmReleaseReady(%s) != %v", in, want)
		}
	}
	if helmReleaseReady(bad("NotFound")) {
		t.Error("a missing HelmRelease reads Ready")
	}
}

func TestOps(t *testing.T) {
	tr := newTestRunner(t, steps("      - pass: x\n"), (&fake{}).on("flaky", bad("no"), ok("yes")), nil)
	ctx := t.Context()
	if err := tr.op(ctx, tr.vars, op{argv: []string{"flaky"}, wait: time.Minute, holds: stdoutIs("yes")}); err != nil {
		t.Fatal(err)
	}
	if tr.clock.t.Sub(time.Unix(1_000_000, 0)) != 3*time.Second {
		t.Errorf("waited %s", tr.clock.t.Sub(time.Unix(1_000_000, 0)))
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tr.cmd = (&fake{}).on("x", bad("no"))
	if err := tr.infra(cancelled, "x", func() Result { return bad("no") }); err == nil || isClaim(err) {
		t.Errorf("a cancelled infra retry: %v", err)
	}
	if _, err := regEnv(newScope(Vars{})); err == nil {
		t.Error("regEnv without LREG")
	}
	if orDefault("", "d") != "d" || orDefault("v", "d") != "v" || len(lines("a\n\n b \n")) != 2 {
		t.Error("helpers")
	}
}
