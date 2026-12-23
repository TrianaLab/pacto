package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The platform steps: the install idp-catalog-lib.sh made
// (idp_starter_install, idp_starter_platform), typed. What the install
// reads (its values file, its helm arguments, the keys) is named in the
// profile; what is here is what every platform install does.

const (
	metalLBManifest = "https://raw.githubusercontent.com/metallb/metallb/v0.14.9/config/manifests/metallb-native.yaml"
	cnpgManifest    = "https://raw.githubusercontent.com/cloudnative-pg/cloudnative-pg/release-1.27/releases/cnpg-1.27.1.yaml"
	// installerAccount is the ServiceAccount the platform's HelmReleases run as.
	installerAccount = "pacto-operator-idp-installer"
)

// platformStep installs Pacto with profile platform on the cluster
// KUBECONFIG names:
//
//	installPlatform:
//	  release: pacto-operator
//	  chart: CHART
//	  namespace: NS                   the operator's
//	  namespaces: [NS, ...]           created first, with NS
//	  keys: DIR                       the keys step's: e2e-ca, dex, recorder
//	  values: FILE                    helm -f
//	  set: [KEY=VALUE, ...]           helm --set
//	  setFile: [KEY=FILE, ...]        helm --set-file
//	  deliveryNamespace: DNS          the promoter's
//	  gatewayNamespace: GWNS          Envoy Gateway's
//	  adapter: NAME                   the Crossplane adapter's Deployment
//
// Before the install: MetalLB (an address pool from the kind network) and
// CloudNativePG, the run's certificate authority and Dex's certificate as
// Secrets, the recorder's key and the Evidence Server's trust (pacto
// evidence keygen). After it: Crossplane, Flux, the HelmReleases and the
// GatewayClasses ready, the operator restarted so it runs pacto-evidence
// and the adapter, Envoy Gateway trusting the run's CA and the
// ClusterIssuer e2e-ca Ready.
type platformStep struct {
	Release    string   `yaml:"release"`
	Chart      string   `yaml:"chart"`
	Namespace  string   `yaml:"namespace"`
	Namespaces []string `yaml:"namespaces,omitempty"`
	Keys       string   `yaml:"keys"`
	Values     string   `yaml:"values"`
	Set        []string `yaml:"set,omitempty"`
	SetFile    []string `yaml:"setFile,omitempty"`
	Delivery   string   `yaml:"deliveryNamespace"`
	Gateway    string   `yaml:"gatewayNamespace"`
	Adapter    string   `yaml:"adapter"`
	Pool       string   `yaml:"pool,omitempty"`
}

func init() { register("installPlatform", func() Typed { return &platformStep{} }) }

// platform is a platformStep with every field expanded.
type platform struct {
	release, chart, ns, keys, values, dns, gw, adapter, pacto string
	namespaces, set, setFile                                  []string
	caB64                                                     string // the run's CA certificate
}

func (p *platformStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{p.Release, p.Chart, p.Namespace, p.Keys, p.Values, p.Delivery, p.Gateway, p.Adapter, "${PACTO}", orDefault(p.Pool, "255.200-255.250")})
	if err != nil {
		return err
	}
	pl := platform{release: f[0], chart: f[1], ns: f[2], keys: f[3], values: f[4], dns: f[5], gw: f[6], adapter: f[7], pacto: f[8]}
	if pl.namespaces, err = s.expandAll(p.Namespaces); err != nil {
		return err
	}
	if pl.set, err = s.expandAll(p.Set); err != nil {
		return err
	}
	if pl.setFile, err = s.expandAll(p.SetFile); err != nil {
		return err
	}
	ca, err := os.ReadFile(filepath.Join(pl.keys, "e2e-ca.crt"))
	if err != nil {
		return err
	}
	pl.caB64 = base64.StdEncoding.EncodeToString(ca)
	if err := r.ops(ctx, s, pl.prerequisites()); err != nil {
		return err
	}
	if err := r.addressPool(ctx, s, f[9]); err != nil {
		return err
	}
	if err := r.ops(ctx, s, pl.install()); err != nil {
		return err
	}
	r.printf("  PASS: one helm install of %s with profile platform rolled out\n", pl.release)
	if err := r.ops(ctx, s, pl.services()); err != nil {
		return err
	}
	r.printf("  PASS: Crossplane and Flux run, pacto-operator-envoy-gateway and pacto-operator-cert-manager are Ready as %s, GatewayClasses pacto, pacto-internal and pacto-models are Accepted\n", installerAccount)
	if err := r.ops(ctx, s, pl.controllers()); err != nil {
		return err
	}
	r.printf("  PASS: pacto-evidence, %s and Dex run; Envoy Gateway trusts the run's CA; the ClusterIssuer e2e-ca is Ready\n", pl.adapter)
	return nil
}

func kubectl(args ...string) []string { return append([]string{"kubectl"}, args...) }

// prerequisites: the namespaces, MetalLB and CloudNativePG.
func (pl platform) prerequisites() []op {
	var list []op
	for _, n := range append([]string{pl.ns}, pl.namespaces...) {
		list = append(list, op{argv: kubectl("apply", "-f", "-"), stdin: fmt.Sprintf(`{"apiVersion":"v1","kind":"Namespace","metadata":{"name":%q}}`, n),
			what: "the namespace " + n + " exists"})
	}
	return append(list,
		op{argv: kubectl("apply", "-f", metalLBManifest), infra: "install MetalLB"},
		op{argv: kubectl("apply", "--server-side", "-f", cnpgManifest), infra: "install CloudNativePG"},
		op{argv: kubectl("-n", "metallb-system", "rollout", "status", "deploy/controller", "--timeout=300s"), infra: "roll out MetalLB"},
		op{argv: kubectl("-n", "cnpg-system", "rollout", "status", "deploy/cnpg-controller-manager", "--timeout=300s"), infra: "roll out CloudNativePG"},
	)
}

var ipv4Subnet = regexp.MustCompile(`^[0-9]+\.[0-9]+\.`)

// addressPool gives MetalLB the range pool (two octets each end, as
// 255.200-255.250) of the kind network, so the public Gateway's
// LoadBalancer Service gets an address.
func (r *Runner) addressPool(ctx context.Context, s *scope, pool string) error {
	res := r.runIn(ctx, s, "", nil, "", "docker", "network", "inspect", "kind", "-f", "{{range .IPAM.Config}}{{.Subnet}} {{end}}")
	prefix := ""
	for _, subnet := range strings.Fields(res.Stdout) {
		if prefix == "" {
			prefix = strings.TrimSuffix(ipv4Subnet.FindString(subnet), ".")
		}
	}
	if prefix == "" {
		return fail("the kind network has an IPv4 subnet", res.combined())
	}
	lo, hi, _ := strings.Cut(pool, "-")
	manifest := fmt.Sprintf(`apiVersion: metallb.io/v1beta1
kind: IPAddressPool
metadata: {name: kind, namespace: metallb-system}
spec: {addresses: ["%s.%s-%s.%s"]}
---
apiVersion: metallb.io/v1beta1
kind: L2Advertisement
metadata: {name: kind, namespace: metallb-system}
`, prefix, lo, prefix, hi)
	// The webhook serves a little after the controller reads Ready.
	return r.op(ctx, s, op{argv: kubectl("apply", "-f", "-"), stdin: manifest, wait: 3 * time.Minute, what: "MetalLB takes the address pool"})
}

// install: the run's identity material as Secrets, then the one helm install.
func (pl platform) install() []op {
	key := func(name string) string { return filepath.Join(pl.keys, name) }
	argv := []string{"helm", "install", pl.release, pl.chart, "-n", pl.ns, "-f", pl.values}
	for _, kv := range pl.set {
		argv = append(argv, "--set", kv)
	}
	for _, kv := range pl.setFile {
		argv = append(argv, "--set-file", kv)
	}
	return []op{
		{argv: kubectl("-n", pl.ns, "create", "secret", "generic", "e2e-ca", "--from-file=ca.crt="+key("e2e-ca.crt")), what: "the Secret e2e-ca is created"},
		// The same authority as a ConfigMap, which the identity provider's
		// entry names (caConfigMapRef): the gateway's proxy trusts Dex through it.
		{argv: kubectl("-n", pl.ns, "create", "configmap", "e2e-ca", "--from-file=ca.crt="+key("e2e-ca.crt")), what: "the ConfigMap e2e-ca is created"},
		{argv: kubectl("-n", pl.ns, "create", "secret", "tls", "dex-tls", "--cert="+key("dex.crt"), "--key="+key("dex.key")), what: "the Secret dex-tls is created"},
		{argv: kubectl("-n", pl.dns, "create", "secret", "generic", "recorder-key", "--from-file=key.pem="+key("recorder.key")), what: "the Secret recorder-key is created"},
		{argv: []string{pl.pacto, "evidence", "keygen", "--out", key("evidence"), "--key-id", "runtime"}, what: "pacto evidence keygen writes the runtime key"},
		{argv: kubectl("-n", pl.ns, "create", "secret", "generic", "pacto-operator-evidence-trust", "--from-file="+key("evidence/runtime.pub")),
			what: "the Secret pacto-operator-evidence-trust is created"},
		{argv: append(argv, "--wait", "--timeout", "420s"), what: "the one helm install with profile platform rolls out"},
	}
}

// rollout is a rollout status of a Deployment in ns.
func rollout(ns, deploy, what string) op {
	return op{argv: kubectl("-n", ns, "rollout", "status", "deployment/"+deploy, "--timeout=180s"), what: what}
}

// services: Crossplane, Flux, the HelmReleases the operator runs as the
// installer and the GatewayClasses.
func (pl platform) services() []op {
	list := []op{rollout(pl.ns, "crossplane", "the Crossplane Deployment is Ready")}
	for _, c := range []string{"source-controller", "kustomize-controller", "helm-controller"} {
		list = append(list, rollout("flux-system", c, "Flux "+c+" is Ready"))
	}
	for _, hr := range []string{"pacto-operator-envoy-gateway", "pacto-operator-cert-manager"} {
		list = append(list, op{argv: kubectl("-n", pl.ns, "get", "helmreleases.helm.toolkit.fluxcd.io", hr, "-o", "json"), wait: 10 * time.Minute,
			holds: helmReleaseReady, what: "the HelmRelease " + hr + " reads Ready as " + installerAccount})
	}
	for _, gc := range []string{"pacto", "pacto-internal", "pacto-models"} {
		list = append(list, op{argv: kubectl("get", "gatewayclasses.gateway.networking.k8s.io", gc, "-o", `jsonpath={.status.conditions[?(@.type=="Accepted")].status}`),
			wait: 6 * time.Minute, holds: stdoutIs("True"), what: "the GatewayClass " + gc + " reads Accepted"})
	}
	return list
}

// helmReleaseReady: run as the installer and Ready.
func helmReleaseReady(res Result) bool {
	var hr struct {
		Spec struct {
			ServiceAccountName string `json:"serviceAccountName"`
		} `json:"spec"`
		Status struct {
			Conditions []struct{ Type, Status string } `json:"conditions"`
		} `json:"status"`
	}
	if !res.ok() || json.Unmarshal([]byte(res.Stdout), &hr) != nil || hr.Spec.ServiceAccountName != installerAccount {
		return false
	}
	for _, c := range hr.Status.Conditions {
		if c.Type == "Ready" && c.Status == "True" {
			return true
		}
	}
	return false
}

func stdoutIs(want string) func(Result) bool {
	return func(res Result) bool { return res.ok() && strings.TrimSpace(res.Stdout) == want }
}

func stdoutSet(res Result) bool { return res.ok() && strings.TrimSpace(res.Stdout) != "" }

// envoyTrust mounts the run's CA into Envoy Gateway, which reads the
// identity provider's discovery document.
const envoyTrust = `{"spec":{"template":{"spec":{"volumes":[{"name":"e2e-ca","secret":{"secretName":"e2e-ca"}}],"containers":[{"name":"envoy-gateway","env":[{"name":"SSL_CERT_FILE","value":"/etc/e2e-ca/ca.crt"}],"volumeMounts":[{"name":"e2e-ca","mountPath":"/etc/e2e-ca","readOnly":true}]}]}}}}`

const clusterIssuer = `{"apiVersion":"cert-manager.io/v1","kind":"ClusterIssuer","metadata":{"name":"e2e-ca"},"spec":{"ca":{"secretName":"e2e-ca-issuer"}}}`

// controllers: the operator restarted (it decides the Evidence Server and
// the adapter at start, with Crossplane served), pacto-evidence, the
// adapter and Dex, Envoy Gateway trusting the run's CA and the
// ClusterIssuer e2e-ca.
func (pl platform) controllers() []op {
	exists := func(d string) op {
		return op{argv: kubectl("-n", pl.ns, "get", "deploy", d), wait: 11 * time.Minute, what: "the operator runs " + d}
	}
	return []op{
		{argv: kubectl("-n", pl.ns, "rollout", "restart", "deploy/pacto-operator"), what: "the operator restarts"},
		rollout(pl.ns, "pacto-operator", "the restarted operator is Ready"),
		exists("pacto-evidence"), rollout(pl.ns, "pacto-evidence", "pacto-evidence is Ready"),
		exists(pl.adapter), rollout(pl.ns, pl.adapter, pl.adapter+" is Ready"),
		// The Deployment is Recreate, so it answers nothing while it rolls.
		{argv: kubectl("-n", pl.ns, "get", "deploy", "pacto-evidence", "-o", `jsonpath={.spec.template.metadata.annotations.pacto\.trianalab\.io/checksum-trust-managed}`),
			wait: 3 * time.Minute, holds: stdoutSet, what: "pacto-evidence mounts the adapter's managed trust"},
		rollout(pl.ns, "pacto-evidence", "pacto-evidence is Ready on the adapter's managed trust"),
		rollout(pl.ns, "pacto-dex", "Dex is Ready"),
		{argv: kubectl("apply", "-f", "-"), stdin: pl.gatewayCA(), what: "the Secret e2e-ca is in " + pl.gw},
		{argv: kubectl("-n", pl.gw, "patch", "deploy", "envoy-gateway", "-p", envoyTrust), what: "Envoy Gateway takes the run's certificate authority"},
		rollout(pl.gw, "envoy-gateway", "Envoy Gateway rolls out with the run's certificate authority"),
		{argv: kubectl("-n", "cert-manager", "create", "secret", "tls", "e2e-ca-issuer", "--cert="+filepath.Join(pl.keys, "e2e-ca.crt"),
			"--key="+filepath.Join(pl.keys, "e2e-ca.key")), what: "the Secret e2e-ca-issuer is created"},
		{argv: kubectl("apply", "-f", "-"), stdin: clusterIssuer, wait: 3 * time.Minute, what: "cert-manager accepts the ClusterIssuer e2e-ca"},
		{argv: kubectl("get", "clusterissuers.cert-manager.io", "e2e-ca", "-o", `jsonpath={.status.conditions[?(@.type=="Ready")].status}`),
			wait: 3 * time.Minute, holds: stdoutIs("True"), what: "the ClusterIssuer e2e-ca reads Ready"},
	}
}

// gatewayCA is the Secret e2e-ca in the gateway's namespace.
func (pl platform) gatewayCA() string {
	return `{"apiVersion":"v1","kind":"Secret","metadata":{"name":"e2e-ca","namespace":` + fmt.Sprintf("%q", pl.gw) + `},"data":{"ca.crt":"` + pl.caB64 + `"}}`
}
