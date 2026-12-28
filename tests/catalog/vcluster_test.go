package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// The fixed coordinates the vcluster composition reads the member operator
// chart from: the host operator chart's ConfigMap.
const memberName = "pacto-operator-idp-member"

// memberDigest is the member chart's digest the ConfigMap names.
var memberDigest = "sha256:" + strings.Repeat("a", 64)

// member is that ConfigMap with chart, version, digest and the optional keys.
func member(extra string) string {
	return "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: " + memberName + ", namespace: " + allowedNS + "}\n" +
		"data:\n  chart: oci://registry.test/pacto-operator\n  version: 7.1.0\n  digest: " + memberDigest + "\n" + extra
}

func vclusterXR(composition, extra string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: VCluster\nmetadata: {name: preview-env, namespace: team-a, creationTimestamp: '2026-12-01T10:00:00Z'}\n" +
		"spec: {kubernetesVersion: '1.36'" + extra + ", crossplane: {compositionRef: {name: " + composition + "}}}"
}

// byName is the composed object of kind named name in r.
func (r rendered) byName(kind, name string) map[string]any {
	for _, m := range r.all {
		if m["kind"] == kind && m["metadata"].(map[string]any)["name"] == name {
			return m
		}
	}
	return nil
}

// xrdStatus is the status schema of the vcluster XRD's one version.
func xrdStatus(t *testing.T) map[string]any {
	xrd := yamlDoc(t, filepath.Join(tree, "crossplane", "vcluster", "xrd.yaml"))
	v := xrd["spec"].(map[string]any)["versions"].([]any)[0].(map[string]any)
	return v["schema"].(map[string]any)["openAPIV3Schema"].(map[string]any)["properties"].(map[string]any)["status"].(map[string]any)
}

// TestVClusterExposesIdentity: the XRD publishes the kubeconfig Secret and
// the OIDC issuer in status, and every Composition patches both: the
// Secret its kubeconfig is composed into, reachable inside the host
// cluster, and the issuer of the virtual API server's service account tokens.
func TestVClusterExposesIdentity(t *testing.T) {
	status := xrdStatus(t)["properties"].(map[string]any)
	for _, f := range []string{"kubeconfigSecret", "cluster", "expiresAt"} {
		if status[f] == nil {
			t.Errorf("the XRD status has no %s", f)
		}
	}
	doc := offeringSchema(t, offering(t, "vcluster"))
	for field, tier := range map[string]string{"class": schemax.TierContract, "kubernetesVersion": schemax.TierContract, "ttlHours": schemax.TierTunable} {
		if got, declared := schemax.TierAt(doc, []string{field}); !declared || got != tier {
			t.Errorf("%s is %s (declared %v), want %s", field, got, declared, tier)
		}
	}
	for _, c := range compositionNames(t, filepath.Join(tree, "crossplane", "vcluster")) {
		r := render(t, renderCase{pkg: "vcluster", composition: c, xr: vclusterXR(c, ", ttlHours: 48"), required: []string{member("")}})
		s := r.xr["status"].(map[string]any)
		if s["kubeconfigSecret"] != "preview-env-kubeconfig" || s["cluster"].(map[string]any)["oidcIssuer"] != "https://preview-env.team-a.svc" || s["expiresAt"] != "2026-12-03T10:00:00Z" {
			t.Errorf("%s: status %v", c, s)
		}
		vc := r.byName("HelmRelease", "preview-env-vcluster")
		if vc == nil {
			t.Fatalf("%s: no vcluster HelmRelease in %v", c, r.all)
		}
		values := vc["spec"].(map[string]any)["values"].(map[string]any)
		secrets := values["exportKubeConfig"].(map[string]any)["additionalSecrets"].([]any)[0].(map[string]any)
		if secrets["name"] != "preview-env-vcluster-kubeconfig" || secrets["server"] != "https://preview-env.team-a.svc:443" {
			t.Errorf("%s: kubeconfig exported to %v", c, secrets)
		}
		args := values["controlPlane"].(map[string]any)["distro"].(map[string]any)["k8s"].(map[string]any)["apiServer"].(map[string]any)["extraArgs"].([]any)
		if !slices.Contains(args, any("--service-account-issuer=https://preview-env.team-a.svc")) ||
			!slices.Contains(args, any("--api-audiences=https://kubernetes.default.svc.cluster.local,https://kubernetes.default.svc,https://kubernetes.default,https://preview-env.team-a.svc")) {
			t.Errorf("%s: API server args %v", c, args)
		}
		pvc := values["controlPlane"].(map[string]any)["statefulSet"].(map[string]any)["persistence"].(map[string]any)["volumeClaim"].(map[string]any)
		if pvc["retentionPolicy"] != "Retain" {
			t.Errorf("%s: the volume is not kept: %v", c, pvc)
		}
		vclusterSurvivesLoad(t, c, values["controlPlane"])
	}
}

// TestVClusterGrantsIssuerDiscovery: every vcluster Composition grants
// anonymous read of its issuer's discovery and JWKS documents inside the
// virtual cluster, so a stack's ingest verifies its tokens with no
// credential and no grant from the platform team.
func TestVClusterGrantsIssuerDiscovery(t *testing.T) {
	for _, p := range []string{
		filepath.Join(tree, "adapters/vcluster/vcluster/crossplane/composition-vcluster-vcluster-vcluster-small.yaml"),
		filepath.Join(tree, "adapters/vcluster/vcluster/crossplane/composition-vcluster-vcluster-vcluster-standard.yaml"),
		filepath.Join(tree, "crossplane/vcluster/composition-vcluster-small.yaml"),
		filepath.Join(tree, "crossplane/vcluster/composition-vcluster-standard.yaml"),
	} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		containsAll(t, string(raw), `                        metadata: {name: pacto-service-account-issuer-discovery}
                        roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: "system:service-account-issuer-discovery"}
                        subjects: [{apiGroup: rbac.authorization.k8s.io, kind: Group, name: "system:unauthenticated"}]`)
	}
}

// TestVClusterReleaseNameFitsHelm: the vcluster StatefulSet takes the
// release name, and its pods carry the label controller-revision-hash
// "<name>-<10 characters>", which may be at most 63 bytes, so the release
// name may be at most 52 bytes (under Helm's own 53). An XR named with 53 or
// more characters gets the release name of its first 43 characters and 8 hex
// of its sha256 (the same on every render), and the service the kubeconfig
// server, the issuer and the serving certificate name agrees with it. A name
// of 52 characters stays as it is.
func TestVClusterReleaseNameFitsHelm(t *testing.T) {
	base := strings.Repeat("invoices-preview-", 4)
	for _, n := range []int{63, 53, 52} {
		long := base[:n]
		want := long
		if n > 52 {
			sum := sha256.Sum256([]byte(long))
			want = long[:43] + "-" + hex.EncodeToString(sum[:])[:8]
		}
		checkVClusterReleaseName(t, long, want)
	}
}

func checkVClusterReleaseName(t *testing.T, long, want string) {
	t.Helper()
	svc := want + ".team-a.svc"
	for _, pkg := range []string{"vcluster", "adapters/vcluster/vcluster/crossplane"} {
		for _, c := range compositionNames(t, pkgDir(pkg)) {
			xr := strings.Replace(vclusterXR(c, ""), "name: preview-env,", "name: "+long+",", 1)
			r := render(t, renderCase{pkg: pkg, composition: c, xr: xr, required: []string{member("")}})
			vc := r.byName("HelmRelease", long+"-vcluster")
			if vc == nil {
				t.Fatalf("%s: no vcluster HelmRelease in %v", c, r.all)
			}
			spec := vc["spec"].(map[string]any)
			if got, _ := spec["releaseName"].(string); got != want || len(got) > 52 {
				t.Errorf("%s: releaseName %q (%d bytes), want %q", c, got, len(got), want)
			}
			values := spec["values"].(map[string]any)
			cp := values["controlPlane"].(map[string]any)
			secrets := values["exportKubeConfig"].(map[string]any)["additionalSecrets"].([]any)[0].(map[string]any)
			if secrets["server"] != "https://"+svc+":443" {
				t.Errorf("%s: kubeconfig server %v, want https://%s:443", c, secrets["server"], svc)
			}
			if sans := cp["proxy"].(map[string]any)["extraSANs"].([]any); !slices.Contains(sans, any(svc)) {
				t.Errorf("%s: serving certificate SANs %v, want %s", c, sans, svc)
			}
			args := cp["distro"].(map[string]any)["k8s"].(map[string]any)["apiServer"].(map[string]any)["extraArgs"].([]any)
			if !slices.Contains(args, any("--service-account-issuer=https://"+svc)) {
				t.Errorf("%s: API server args %v, want the issuer https://%s", c, args, svc)
			}
			if got := r.xr["status"].(map[string]any)["cluster"].(map[string]any)["oidcIssuer"]; got != "https://"+svc {
				t.Errorf("%s: status oidcIssuer %v, want https://%s", c, got, svc)
			}
		}
	}
}

// vclusterSurvivesLoad: on a loaded node the control plane of class c keeps
// a share of CPU and memory, room to grow past it, and is restarted only
// after it stops answering for 3 minutes, each probe waiting 10s (the
// chart's default restarts it after 2 minutes of 3s timeouts).
func vclusterSurvivesLoad(t *testing.T, c string, controlPlane any) {
	t.Helper()
	cp, _ := controlPlane.(map[string]any)
	sts, ok := cp["statefulSet"].(map[string]any)
	if !ok {
		t.Fatalf("%s: no controlPlane.statefulSet in the vcluster values: %v", c, controlPlane)
	}
	probes, _ := sts["probes"].(map[string]any)
	live, _ := probes["livenessProbe"].(map[string]any)
	if live["timeoutSeconds"] != 10 || live["periodSeconds"] != 10 || live["failureThreshold"] != 18 {
		t.Errorf("%s: liveness probe %v", c, live)
	}
	for _, p := range []string{"readinessProbe", "startupProbe"} {
		if pr, _ := probes[p].(map[string]any); pr["timeoutSeconds"] != 10 {
			t.Errorf("%s: %s %v", c, p, pr)
		}
	}
	want := map[string]map[string]any{"vcluster-small": {"cpu": "500m", "memory": "512Mi"}, "vcluster-standard": {"cpu": "1", "memory": "2Gi"}}[c]
	res, _ := sts["resources"].(map[string]any)
	req, ok := res["requests"].(map[string]any)
	if !ok {
		t.Fatalf("%s: no controlPlane.statefulSet.resources.requests: %v", c, sts["resources"])
	}
	if want == nil || req["cpu"] != want["cpu"] || req["memory"] != want["memory"] {
		t.Errorf("%s: control plane requests %v, want %v", c, req, want)
	}
	// The limits leave headroom over the requests: the 1Gi small limit was
	// OOMKilled under ordinary load.
	wantLim := map[string]map[string]any{"vcluster-small": {"cpu": "1", "memory": "2Gi"}, "vcluster-standard": {"cpu": "2", "memory": "4Gi"}}[c]
	lim := sts["resources"].(map[string]any)["limits"].(map[string]any)
	if wantLim == nil || lim["cpu"] != wantLim["cpu"] || lim["memory"] != wantLim["memory"] {
		t.Errorf("%s: control plane limits %v, want %v", c, lim, wantLim)
	}
}

// TestVClusterInstallsMemberBaseline: the member HelmRelease installs the
// operator chart the host's ConfigMap names, pulled by its digest only
// (KB-S13-1), inside the vcluster through its kubeconfig and only once the
// vcluster release is Ready, with the baseline values winning over the
// platform's; the vcluster chart is pinned by commit; without the
// ConfigMap, or without a sha256 digest in it, the composition composes
// nothing.
func TestVClusterInstallsMemberBaseline(t *testing.T) {
	t.Parallel()
	const c = "vcluster-small"
	extra := "  insecure: \"true\"\n  values: |\n    image: {pullPolicy: Never}\n    profile: default\n"
	r := render(t, renderCase{pkg: "vcluster", composition: c, xr: vclusterXR(c, ""), required: []string{member(extra)}})
	src := r.byName("OCIRepository", "pacto-installer-preview-env-member")
	if src == nil {
		t.Fatalf("no member OCIRepository in %v", r.all)
	}
	spec := src["spec"].(map[string]any)
	if ref := spec["ref"].(map[string]any); spec["url"] != "oci://registry.test/pacto-operator" || ref["digest"] != memberDigest || len(ref) != 1 || spec["insecure"] != true {
		t.Errorf("member source %v, want the digest only", spec)
	}
	hr := r.byName("HelmRelease", "preview-env-member")["spec"].(map[string]any)
	if hr["kubeConfig"].(map[string]any)["secretRef"].(map[string]any)["name"] != "preview-env-vcluster-kubeconfig" {
		t.Errorf("member release targets %v", hr["kubeConfig"])
	}
	if deps := hr["dependsOn"].([]any); deps[0].(map[string]any)["name"] != "preview-env-vcluster" {
		t.Errorf("member release depends on %v", deps)
	}
	values := hr["values"].(map[string]any)
	platform := values["platform"].(map[string]any)
	if values["profile"] != "platform" || values["image"].(map[string]any)["pullPolicy"] != "Never" {
		t.Errorf("member values %v", values)
	}
	for _, k := range []string{"flux", "gateway", "certManager"} {
		if platform[k].(map[string]any)["install"] != true {
			t.Errorf("member values do not install %s: %v", k, platform)
		}
	}
	chartSrc := r.byName("OCIRepository", "pacto-installer-preview-env-vcluster")["spec"].(map[string]any)
	if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(chartSrc["ref"].(map[string]any)["digest"].(string)) {
		t.Errorf("the vcluster chart is not pinned by OCI digest: %v", chartSrc["ref"])
	}
	if u := r.byName("Usage", "preview-env-member-uses-vcluster"); u == nil {
		t.Error("no Usage keeps the vcluster until the member release is gone")
	}

	for _, digest := range []string{"", "sha256:abc"} {
		cm := strings.Replace(member(""), "  digest: "+memberDigest+"\n", "  digest: '"+digest+"'\n", 1)
		render(t, renderCase{pkg: "vcluster", composition: c, xr: vclusterXR(c, ""), required: []string{cm}}).refused(t, "MemberChartUnpinned")
	}
	render(t, renderCase{pkg: "vcluster", composition: c, xr: vclusterXR(c, "")}).refused(t, "MemberChartUnread")
}

// The objects a vcluster XR of environment pr-482 reads beside the member
// chart: the hub's member baseline, the member's detection ConfigMap as
// vcluster syncs it to the host namespace, and vcluster's kubeconfig export.
const (
	envXR = "apiVersion: catalog.pacto.trianalab.io/v1\nkind: VCluster\nmetadata: {name: env-pr-482, namespace: pacto-env-pr-482, labels: {pacto.trianalab.io/environment: pr-482}}\n" +
		"spec: {kubernetesVersion: '1.36', crossplane: {compositionRef: {name: vcluster-small}}}"
	memberBaseline = "apiVersion: apiextensions.crossplane.io/v1beta1\nkind: EnvironmentConfig\nmetadata: {name: pacto-member-baseline}\n" +
		"data: {hubURL: 'https://hub.acme.io', registry: reg.acme.io/pacto, caConfigMap: hub-ca, chartVersion: 7.1.0, registryPullSecret: pull, " +
		"publisherIdentities: {registry: ghcr.io/acme, defaultBranch: trunk, policy: 'ghcr.io/acme/policy:current', policySigners: 'keys: []'}, " +
		"trustedRootRef: {secret: member-trusted-root}}"
	// trustedRootSecret is the Secret the baseline names, as the organization
	// provisions it in pacto-environments: trusted_root.json is {"mediaType":"root"}.
	trustedRootSecret = "apiVersion: v1\nkind: Secret\nmetadata: {name: member-trusted-root, namespace: pacto-environments}\n" +
		"data: {trusted_root.json: eyJtZWRpYVR5cGUiOiJyb290In0=}"
	adminKubeconfig = "apiVersion: v1\nkind: Secret\nmetadata: {name: env-pr-482-vcluster-kubeconfig, namespace: pacto-env-pr-482}\ndata: {config: a3ViZWNvbmZpZw==}"
	memberUID       = "0b6f2c1e-1111-4222-8333-444455556666"
	// recorderKeySecret and evidenceTrustSecret are the member Secrets the
	// organization provisions in pacto-environments.
	recorderKeySecret   = "apiVersion: v1\nkind: Secret\nmetadata: {name: member-recorder-key, namespace: pacto-environments}\ndata: {key.pem: a2V5}"
	evidenceTrustSecret = "apiVersion: v1\nkind: Secret\nmetadata: {name: member-evidence-trust, namespace: pacto-environments}\ndata: {acme.pub: cHVi}"
)

// syncedConfigMap is the member's ConfigMap name in pacto-operator-system as
// vcluster env-pr-482 syncs it to the host, holding detected.json.
func syncedConfigMap(name, detected string) string {
	return "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: " + name + "-x-pacto-operator-system-x-env-pr-482\n  namespace: pacto-env-pr-482\n" +
		"  labels: {vcluster.loft.sh/managed-by: env-pr-482, vcluster.loft.sh/namespace: pacto-operator-system}\n" +
		"  annotations: {vcluster.loft.sh/object-name: " + name + ", vcluster.loft.sh/object-namespace: pacto-operator-system}\n" +
		"data:\n  detected.json: '" + detected + "'"
}

// TestVClusterProducesCluster: the vcluster offering produces a cluster
// with the identity of envoffering.InterfaceV1. The XRD is annotated, types
// status.cluster and names the connection key kubeconfig (a v2 XRD lists no
// connectionSecretKeys); the declared bundle declares the capability and
// passes the interface check. Under a hub, a Composition composes the
// connection Secret <environment>-kubeconfig from vcluster's export, fills
// status.cluster from the member's synced pacto-operator-detected ConfigMap
// and gives the member the hub's baseline: hub URL, registry, publishers
// with the signed policy, its signers and the trusted root the baseline
// names, Crossplane and member requests for its environment only. A named
// trusted root that cannot be read composes nothing.
func TestVClusterProducesCluster(t *testing.T) {
	xrd := yamlDoc(t, filepath.Join(tree, "crossplane", "vcluster", "xrd.yaml"))
	ann := xrd["metadata"].(map[string]any)["annotations"].(map[string]any)
	if ann[envoffering.AnnotationProduces] != envoffering.ProducesCluster || ann[envoffering.AnnotationConnectionKeys] != envoffering.InterfaceV1.ConnectionKey {
		t.Fatalf("the XRD annotations %v", ann)
	}
	if missing := envoffering.CheckInterface(xrdStatus(t), []string{ann[envoffering.AnnotationConnectionKeys].(string)}); len(missing) > 0 {
		t.Fatalf("the XRD lacks %v", missing)
	}
	dir := filepath.Join(tree, offering(t, "vcluster").Path)
	b, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(b))
	if err != nil || !envoffering.Produces(c) {
		t.Fatalf("the offering declares no %s: %v", envoffering.Capability, err)
	}
	if missing := envoffering.CheckBundle(os.DirFS(dir)); len(missing) > 0 {
		t.Fatalf("the bundle lacks %v", missing)
	}

	detected := `{"cluster":"` + memberUID + `","installation":{"snapshotKeyID":"sha256:abc"}}`
	r := render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
		required: []string{member(""), memberBaseline, trustedRootSecret, adminKubeconfig, syncedConfigMap("pacto-operator-detected", detected)}})
	s := r.xr["status"].(map[string]any)
	cluster := s["cluster"].(map[string]any)
	if s["kubeconfigSecret"] != "pr-482-kubeconfig" || cluster["uid"] != memberUID || cluster["memberKeyID"] != "sha256:abc" ||
		cluster["oidcIssuer"] != "https://env-pr-482.pacto-env-pr-482.svc" {
		t.Errorf("status %v", s)
	}
	if sec := r.byName("Secret", "pr-482-kubeconfig"); sec == nil || sec["data"].(map[string]any)["kubeconfig"] != "a3ViZWNvbmZpZw==" {
		t.Errorf("connection Secret %v", sec)
	}
	values := r.byName("HelmRelease", "env-pr-482-member")["spec"].(map[string]any)["values"].(map[string]any)
	hub, pubs := values["hub"].(map[string]any), values["delivery"].(map[string]any)["publishers"].(map[string]any)
	envs := values["delivery"].(map[string]any)["remote"].(map[string]any)["allow"].(map[string]any)["environments"].([]any)
	if hub["url"] != "https://hub.acme.io" || hub["caConfigMap"] != "hub-ca" || values["registry"] != "reg.acme.io/pacto" || values["registryPullSecret"] != "pull" ||
		pubs["registry"] != "ghcr.io/acme" || pubs["defaultBranch"] != "trunk" || pubs["policy"] != "ghcr.io/acme/policy:current" ||
		pubs["policySigners"] != "keys: []" || pubs["trustedRoot"] != `{"mediaType":"root"}` || !slices.Equal(envs, []any{"pr-482"}) ||
		values["delivery"].(map[string]any)["environments"].(map[string]any)["provision"] != false ||
		values["platform"].(map[string]any)["crossplane"].(map[string]any)["install"] != true {
		t.Errorf("member values %v", values)
	}
	vc := r.byName("HelmRelease", "env-pr-482-vcluster")["spec"].(map[string]any)["values"].(map[string]any)
	if vc["sync"].(map[string]any)["toHost"].(map[string]any)["configMaps"].(map[string]any)["all"] != true {
		t.Errorf("vcluster does not sync the member's ConfigMaps: %v", vc["sync"])
	}

	// Before the member runs, or from another ConfigMap: no uid or key, and
	// no connection Secret before vcluster exported its kubeconfig.
	r = render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
		required: []string{member(""), syncedConfigMap("other", detected)}})
	cluster = r.xr["status"].(map[string]any)["cluster"].(map[string]any)
	if cluster["uid"] != nil || cluster["memberKeyID"] != nil || r.byName("Secret", "pr-482-kubeconfig") != nil {
		t.Errorf("status %v, composed %v", cluster, r.all)
	}
	if values := r.byName("HelmRelease", "env-pr-482-member")["spec"].(map[string]any)["values"].(map[string]any); values["hub"] != nil || values["registry"] != nil {
		t.Errorf("member values with no hub baseline %v", values)
	}

	// The baseline names a trusted root the namespace does not hold: the
	// member would trust other publishers than the hub, so nothing is composed.
	render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
		required: []string{member(""), memberBaseline, adminKubeconfig}}).refused(t, "TrustedRootUnread")
}

// recorderPublicKey is a member recorder public key as the hub publishes it.
const recorderPublicKey = "-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEAIB61oRkdVcAcjyNvklnhbwhVbFKItTGR30HL+TLqXFI=\n-----END PUBLIC KEY-----\n"

// TestVClusterProvisionsWithOrganizationSecrets: when the baseline names
// the recorder key and Evidence Server trust Secrets the organization
// provisions in pacto-environments, the composition copies both into the
// XR's namespace, the environment's own, and vcluster syncs the copies into
// the member by name, so the member's recorder and Evidence Server use them
// and its own provider adapter runs; the delivery namespace is created with
// the vcluster, so the synced key and the member chart never race for it.
// Without either named, the member gets neither; with one unreadable,
// nothing is composed (S-18: no environment's vcluster reads the shared
// namespace).
func TestVClusterProvisionsWithOrganizationSecrets(t *testing.T) {
	baseline := strings.Replace(memberBaseline, "trustedRootRef: {secret: member-trusted-root}",
		"trustedRootRef: {secret: member-trusted-root}, recorderKeyRef: {secret: member-recorder-key, publicKey: "+strconv.Quote(recorderPublicKey)+"}, evidenceTrustRef: {secret: member-evidence-trust}", 1)
	for _, c := range []string{"vcluster-small", "vcluster-standard"} {
		xr := strings.Replace(envXR, "vcluster-small", c, 1)
		r := render(t, renderCase{pkg: "vcluster", composition: c, xr: xr,
			required: []string{member(""), baseline, trustedRootSecret, adminKubeconfig, recorderKeySecret, evidenceTrustSecret}})
		vc := r.byName("HelmRelease", "env-pr-482-vcluster")["spec"].(map[string]any)["values"].(map[string]any)
		secrets, _ := vc["sync"].(map[string]any)["fromHost"].(map[string]any)["secrets"].(map[string]any)
		byName, _ := secrets["mappings"].(map[string]any)["byName"].(map[string]any)
		if secrets["enabled"] != true || byName["/env-pr-482-member-recorder-key"] != "pacto-delivery/pacto-recorder-key" ||
			byName["/env-pr-482-member-evidence-trust"] != "pacto-operator-system/pacto-operator-evidence-trust" || len(byName) != 2 {
			t.Errorf("%s: vcluster syncs %v", c, secrets)
		}
		for name, key := range map[string]string{"env-pr-482-member-recorder-key": "key.pem", "env-pr-482-member-evidence-trust": "acme.pub"} {
			if sec := r.byName("Secret", name); sec == nil || sec["data"].(map[string]any)[key] == nil {
				t.Errorf("%s: no copy %s holding %s in %v", c, name, key, r.all)
			}
		}
		manifests := vc["experimental"].(map[string]any)["deploy"].(map[string]any)["vcluster"].(map[string]any)["manifests"].(string)
		if !strings.Contains(manifests, "metadata: {name: pacto-delivery}") {
			t.Errorf("%s: vcluster creates no pacto-delivery namespace: %s", c, manifests)
		}
		values := r.byName("HelmRelease", "env-pr-482-member")["spec"].(map[string]any)["values"].(map[string]any)
		d := values["delivery"].(map[string]any)
		ed := d["recorder"].(map[string]any)["signing"].(map[string]any)["ed25519"].(map[string]any)
		trust := values["evidence"].(map[string]any)["trust"].(map[string]any)
		// The public half the hub derived becomes the member recorder's
		// publicKey, so the member advertises the key its records verify under.
		if pub := d["recorder"].(map[string]any)["signing"].(map[string]any)["publicKey"]; pub != recorderPublicKey {
			t.Errorf("%s: member recorder publicKey %q, want the baseline's", c, pub)
		}
		if d["namespace"] != "pacto-delivery" || d["createNamespace"] != false || ed["secretName"] != "pacto-recorder-key" ||
			trust["existingSecret"] != "pacto-operator-evidence-trust" || d["publishers"] == nil || d["remote"] == nil {
			t.Errorf("%s: member values %v", c, values)
		}
	}
	// Both named, one not readable in pacto-environments: nothing is composed.
	render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
		required: []string{member(""), baseline, trustedRootSecret, adminKubeconfig, recorderKeySecret}}).refused(t, "MemberSecretsUnread")
	// Only one of the two named: nothing is synced and the member gets neither.
	half := strings.Replace(memberBaseline, "trustedRootRef: {secret: member-trusted-root}",
		"trustedRootRef: {secret: member-trusted-root}, recorderKeyRef: {secret: member-recorder-key}", 1)
	for _, b := range []string{memberBaseline, half} {
		r := render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
			required: []string{member(""), b, trustedRootSecret, adminKubeconfig}})
		vc := r.byName("HelmRelease", "env-pr-482-vcluster")["spec"].(map[string]any)["values"].(map[string]any)
		values := r.byName("HelmRelease", "env-pr-482-member")["spec"].(map[string]any)["values"].(map[string]any)
		if vc["sync"].(map[string]any)["fromHost"] != nil || values["evidence"] != nil || values["delivery"].(map[string]any)["recorder"] != nil {
			t.Errorf("with %q: vcluster sync %v, member values %v", b, vc["sync"], values)
		}
	}
}

// hubEvidenceSecret is the hub adapter's trust the organization provisions
// in pacto-environments, a copy of <release>-evidence-managed-trust.
const hubEvidenceSecret = "apiVersion: v1\nkind: Secret\nmetadata: {name: hub-evidence-trust, namespace: pacto-environments}\n" +
	"data: {trust.yaml: dHJ1c3Q=, crossplane-adapter.pub: cHVi}"

// TestVClusterReadsHubEvidence: with the hub's Evidence Server URL and the
// Secret of its adapter's trust in the baseline, the composition copies
// that Secret into the XR's namespace, vcluster syncs the copy into the
// member's pacto-delivery and the member's promoter reads the hub's reports
// there, verifying each under it (delivery.evidenceURLs and
// delivery.evidenceTrust). An unreadable Secret composes nothing.
func TestVClusterReadsHubEvidence(t *testing.T) {
	baseline := strings.Replace(memberBaseline, "trustedRootRef: {secret: member-trusted-root}",
		"trustedRootRef: {secret: member-trusted-root}, hubEvidence: {url: 'http://10.96.0.10:8686', secret: hub-evidence-trust}", 1)
	for _, c := range []string{"vcluster-small", "vcluster-standard"} {
		xr := strings.Replace(envXR, "vcluster-small", c, 1)
		r := render(t, renderCase{pkg: "vcluster", composition: c, xr: xr,
			required: []string{member(""), baseline, trustedRootSecret, adminKubeconfig, hubEvidenceSecret}})
		vc := r.byName("HelmRelease", "env-pr-482-vcluster")["spec"].(map[string]any)["values"].(map[string]any)
		secrets, _ := vc["sync"].(map[string]any)["fromHost"].(map[string]any)["secrets"].(map[string]any)
		byName, _ := secrets["mappings"].(map[string]any)["byName"].(map[string]any)
		if secrets["enabled"] != true || byName["/env-pr-482-hub-evidence-trust"] != "pacto-delivery/pacto-hub-evidence-trust" || len(byName) != 1 {
			t.Errorf("%s: vcluster syncs %v", c, secrets)
		}
		if sec := r.byName("Secret", "env-pr-482-hub-evidence-trust"); sec == nil || sec["data"].(map[string]any)["trust.yaml"] != "dHJ1c3Q=" {
			t.Errorf("%s: no copy of the hub's trust in %v", c, r.all)
		}
		manifests := vc["experimental"].(map[string]any)["deploy"].(map[string]any)["vcluster"].(map[string]any)["manifests"].(string)
		if !strings.Contains(manifests, "metadata: {name: pacto-delivery}") {
			t.Errorf("%s: vcluster creates no pacto-delivery namespace: %s", c, manifests)
		}
		values := r.byName("HelmRelease", "env-pr-482-member")["spec"].(map[string]any)["values"].(map[string]any)
		d := values["delivery"].(map[string]any)
		urls, _ := d["evidenceURLs"].([]any)
		trust, _ := d["evidenceTrust"].(map[string]any)
		if len(urls) != 1 || urls[0] != "http://10.96.0.10:8686" || trust["existingSecret"] != "pacto-hub-evidence-trust" || trust["configKey"] != "trust.yaml" ||
			d["namespace"] != "pacto-delivery" || d["createNamespace"] != false || d["recorder"] != nil || values["evidence"] != nil {
			t.Errorf("%s: member values %v", c, values)
		}
	}
	render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
		required: []string{member(""), baseline, trustedRootSecret, adminKubeconfig}}).refused(t, "HubEvidenceTrustUnread")
	// A URL with no Secret named reads no hub report.
	half := strings.Replace(memberBaseline, "trustedRootRef: {secret: member-trusted-root}",
		"trustedRootRef: {secret: member-trusted-root}, hubEvidence: {url: 'http://10.96.0.10:8686'}", 1)
	r := render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
		required: []string{member(""), half, trustedRootSecret, adminKubeconfig}})
	if d := r.byName("HelmRelease", "env-pr-482-member")["spec"].(map[string]any)["values"].(map[string]any)["delivery"].(map[string]any); d["evidenceURLs"] != nil {
		t.Errorf("a URL alone: member delivery %v", d)
	}
}

// TestVClusterKubeconfigReaders (KB-S13-1, S-18): the admin kubeconfig
// vcluster exports and its copy <environment>-kubeconfig stay in the XR's
// namespace, the environment's own, and the composition composes no
// binding: the installer ServiceAccount the promoter binds there installs
// the vcluster and member charts, and the
// composition grants no Pacto ServiceAccount and no service namespace a
// read of either Secret. The chart side (Pacto reads no Secret cluster-wide,
// and in pacto-environments only the member recorder key it is named) is
// rbac_inventory_test.yaml's.
func TestVClusterKubeconfigReaders(t *testing.T) {
	r := render(t, renderCase{pkg: "vcluster", composition: "vcluster-small", xr: envXR,
		required: []string{member(""), memberBaseline, trustedRootSecret, adminKubeconfig}})
	for _, m := range r.all {
		md := m["metadata"].(map[string]any)
		switch m["kind"] {
		case "Secret":
			if md["name"] != "pr-482-kubeconfig" || (md["namespace"] != nil && md["namespace"] != "pacto-env-pr-482") {
				t.Errorf("composed Secret %v", md)
			}
		case "ClusterRoleBinding", "ClusterRole", "RoleBinding", "Role":
			t.Errorf("composed %s %v on the host", m["kind"], md["name"])
		}
	}
}

var (
	serviceAccountName = regexp.MustCompile(`(?m)serviceAccountName:[ \t]*(.+?)[ \t]*$`)
)

// TestComposedHelmReleasesNameServiceAccount: every HelmRelease a starter
// Composition composes runs as pacto-composition-installer (the chart's Flux
// runs helm-controller with --default-service-account=default), the account
// the Pacto chart renders with its Role and RoleBinding
// (templates/idp/composition-installer.yaml), and no starter Composition
// composes a ServiceAccount, Role or binding: the producer installer's
// composed-access policy refuses them.
func TestComposedHelmReleasesNameServiceAccount(t *testing.T) {
	const installer = "pacto-composition-installer"
	chart, err := os.ReadFile(filepath.Join("..", "..", "integrations", "kubernetes", "charts", "pacto-operator", "templates", "idp", "composition-installer.yaml"))
	if err != nil || !strings.Contains(string(chart), `$name := "`+installer+`"`) {
		t.Fatalf("the chart renders no %s: %v", installer, err)
	}
	releases := 0
	for _, f := range compositionFiles(t) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range strings.Split(string(b), "\n            ---\n") {
			kind := composedKind.FindStringSubmatch(d)
			if kind == nil {
				continue
			}
			switch kind[1] {
			case "ServiceAccount", "Role", "RoleBinding", "ClusterRole", "ClusterRoleBinding":
				t.Errorf("%s composes a %s", f, kind[1])
			case "HelmRelease":
				releases++
				if m := serviceAccountName.FindStringSubmatch(d); m == nil || m[1] != "{{ $installer }}" || !strings.Contains(string(b), `$installer := "`+installer+`"`) {
					t.Errorf("%s: a HelmRelease runs as %v, not %s", f, m, installer)
				}
			}
		}
	}
	if releases == 0 {
		t.Fatal("no starter Composition composes a HelmRelease")
	}
}

// composedKind is the kind of a document a Composition's inline template
// composes, at the template's own indentation.
var composedKind = regexp.MustCompile(`(?m)^            kind:\s*(\S+)\s*$`)

var (
	releaseName    = regexp.MustCompile(`(?m)^              name: (.+)$`)
	releaseTimeout = regexp.MustCompile(`(?m)^              timeout:[ \t]*(\S+)[ \t]*$`)
	// releaseRemediation is the remediation of a HelmRelease's install or
	// upgrade block: the block key at the spec's indentation, then its
	// deeper lines up to remediation.
	releaseRemediation = regexp.MustCompile(`(?m)^              (install|upgrade):\n(?:                .*\n)*?                remediation: \{retries: (\d+)`)
)

// TestComposedHelmReleasesRecover: every HelmRelease a starter Composition
// composes retries a failed install and upgrade and gives each attempt room
// for a cold image pull. Flux's default is no retry, so one timeout leaves
// the release Failed for good and the composite never turns Ready.
func TestComposedHelmReleasesRecover(t *testing.T) {
	releases := 0
	for _, f := range compositionFiles(t) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range strings.Split(string(b), "\n            ---\n") {
			if kind := composedKind.FindStringSubmatch(d); kind == nil || kind[1] != "HelmRelease" {
				continue
			}
			releases++
			name := releaseName.FindStringSubmatch(d)[1]
			if m := releaseTimeout.FindStringSubmatch(d); m == nil {
				t.Errorf("%s %s: no timeout", f, name)
			} else if dur, err := time.ParseDuration(m[1]); err != nil || dur < 10*time.Minute {
				t.Errorf("%s %s: timeout %s is under 10m (%v)", f, name, m[1], err)
			}
			retries := map[string]string{}
			for _, m := range releaseRemediation.FindAllStringSubmatch(d, -1) {
				retries[m[1]] = m[2]
			}
			for _, block := range []string{"install", "upgrade"} {
				if n, err := strconv.Atoi(retries[block]); err != nil || n <= 0 {
					t.Errorf("%s %s: %s.remediation.retries is %q, want > 0", f, name, block, retries[block])
				}
			}
		}
	}
	if releases == 0 {
		t.Fatal("no starter Composition composes a HelmRelease")
	}
}
