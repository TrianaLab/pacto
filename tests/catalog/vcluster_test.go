package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// The fixed coordinates the vcluster composition reads the member operator
// chart from: the host operator chart's ConfigMap.
const memberName = "pacto-operator-idp-member"

// member is that ConfigMap with chart, version and the optional keys.
func member(extra string) string {
	return "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: " + memberName + ", namespace: " + allowedNS + "}\n" +
		"data:\n  chart: oci://registry.test/pacto-operator\n  version: 7.1.0\n" + extra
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

// TestVClusterExposesIdentity: the XRD publishes the kubeconfig Secret and
// the OIDC issuer in status, and every Composition patches both: the
// Secret its kubeconfig is exported to, reachable inside the host cluster,
// and the issuer of the virtual API server's service account tokens.
func TestVClusterExposesIdentity(t *testing.T) {
	xrd := yamlDoc(t, filepath.Join(tree, "crossplane", "vcluster", "xrd.yaml"))
	v := xrd["spec"].(map[string]any)["versions"].([]any)[0].(map[string]any)
	status := v["schema"].(map[string]any)["openAPIV3Schema"].(map[string]any)["properties"].(map[string]any)["status"].(map[string]any)["properties"].(map[string]any)
	for _, f := range []string{"kubeconfigSecret", "oidcIssuer", "expiresAt"} {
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
		if s["kubeconfigSecret"] != "preview-env-kubeconfig" || s["oidcIssuer"] != "https://preview-env.team-a.svc" || s["expiresAt"] != "2026-12-03T10:00:00Z" {
			t.Errorf("%s: status %v", c, s)
		}
		vc := r.byName("HelmRelease", "preview-env-vcluster")
		if vc == nil {
			t.Fatalf("%s: no vcluster HelmRelease in %v", c, r.all)
		}
		values := vc["spec"].(map[string]any)["values"].(map[string]any)
		secrets := values["exportKubeConfig"].(map[string]any)["additionalSecrets"].([]any)[0].(map[string]any)
		if secrets["name"] != "preview-env-kubeconfig" || secrets["server"] != "https://preview-env.team-a.svc:443" {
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
	}
}

// TestVClusterInstallsMemberBaseline: the member HelmRelease installs the
// operator chart the host's ConfigMap names, at the host's version or
// digest, inside the vcluster through its kubeconfig and only once the
// vcluster release is Ready, with the baseline values winning over the
// platform's; the vcluster chart is pinned by commit; without the
// ConfigMap the composition composes nothing.
func TestVClusterInstallsMemberBaseline(t *testing.T) {
	t.Parallel()
	const c = "vcluster-small"
	extra := "  insecure: \"true\"\n  values: |\n    image: {pullPolicy: Never}\n    profile: default\n"
	r := render(t, renderCase{pkg: "vcluster", composition: c, xr: vclusterXR(c, ""), required: []string{member(extra)}})
	src := r.byName("OCIRepository", "preview-env-member")
	if src == nil {
		t.Fatalf("no member OCIRepository in %v", r.all)
	}
	spec := src["spec"].(map[string]any)
	if spec["url"] != "oci://registry.test/pacto-operator" || spec["ref"].(map[string]any)["tag"] != "7.1.0" || spec["insecure"] != true {
		t.Errorf("member source %v", spec)
	}
	hr := r.byName("HelmRelease", "preview-env-member")["spec"].(map[string]any)
	if hr["kubeConfig"].(map[string]any)["secretRef"].(map[string]any)["name"] != "preview-env-kubeconfig" {
		t.Errorf("member release targets %v", hr["kubeConfig"])
	}
	if deps := hr["dependsOn"].([]any); deps[0].(map[string]any)["name"] != "preview-env-vcluster" {
		t.Errorf("member release depends on %v", deps)
	}
	values := hr["values"].(map[string]any)
	idp := values["idp"].(map[string]any)
	if values["profile"] != "idp" || values["image"].(map[string]any)["pullPolicy"] != "Never" {
		t.Errorf("member values %v", values)
	}
	for _, k := range []string{"flux", "gateway", "certManager"} {
		if idp[k].(map[string]any)["install"] != true {
			t.Errorf("member values do not install %s: %v", k, idp)
		}
	}
	chartSrc := r.byName("OCIRepository", "preview-env-vcluster")["spec"].(map[string]any)
	if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(chartSrc["ref"].(map[string]any)["digest"].(string)) {
		t.Errorf("the vcluster chart is not pinned by OCI digest: %v", chartSrc["ref"])
	}
	if u := r.byName("Usage", "preview-env-member-uses-vcluster"); u == nil {
		t.Error("no Usage keeps the vcluster until the member release is gone")
	}
	for _, part := range []string{"installer", "installer-role", "installer-binding"} {
		if u := r.byName("Usage", "preview-env-vcluster-uses-"+part); u == nil {
			t.Errorf("no Usage keeps the %s until the vcluster release, which uninstalls as it, is gone", part)
		}
	}

	digest := "sha256:" + strings.Repeat("a", 64)
	r = render(t, renderCase{pkg: "vcluster", composition: c, xr: vclusterXR(c, ""), required: []string{member("  digest: " + digest + "\n")}})
	ref := r.byName("OCIRepository", "preview-env-member")["spec"].(map[string]any)["ref"].(map[string]any)
	if ref["digest"] != digest || ref["tag"] != nil {
		t.Errorf("member source ref %v, want the digest only", ref)
	}

	render(t, renderCase{pkg: "vcluster", composition: c, xr: vclusterXR(c, "")}).refused(t, "MemberChartUnread")
}

var (
	serviceAccountName = regexp.MustCompile(`(?m)serviceAccountName:[ \t]*(.+?)[ \t]*$`)
	metadataName       = regexp.MustCompile(`(?m)^\s*name:[ \t]*(.+?)[ \t]*$`)
	subjectName        = regexp.MustCompile(`kind:\s*ServiceAccount,\s*name:\s*([^,]+?)\s*,`)
)

// TestComposedHelmReleasesNameServiceAccount: every HelmRelease a starter
// Composition composes runs as a ServiceAccount it names (the chart's Flux
// runs helm-controller with --default-service-account=default), and the
// same Composition composes that ServiceAccount, a Role and a RoleBinding
// granting it the Role.
func TestComposedHelmReleasesNameServiceAccount(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(tree, "crossplane", "*", "composition-*.yaml"))
	releases := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		docs := strings.Split(string(b), "\n            ---\n")
		of := func(kind string) []string {
			var out []string
			for _, d := range docs {
				if regexp.MustCompile(`(?m)^\s*kind:\s*` + kind + `\s*$`).MatchString(d) {
					out = append(out, d)
				}
			}
			return out
		}
		for _, hr := range of("HelmRelease") {
			releases++
			m := serviceAccountName.FindStringSubmatch(hr)
			if m == nil {
				t.Errorf("%s: a HelmRelease names no serviceAccountName", f)
				continue
			}
			sa := m[1]
			if !slices.ContainsFunc(of("ServiceAccount"), func(d string) bool { return metadataName.FindStringSubmatch(d)[1] == sa }) {
				t.Errorf("%s: no ServiceAccount %s", f, sa)
			}
			if len(of("Role")) == 0 {
				t.Errorf("%s: no Role for %s", f, sa)
			}
			if !slices.ContainsFunc(of("RoleBinding"), func(d string) bool {
				s := subjectName.FindStringSubmatch(d)
				return s != nil && s[1] == sa
			}) {
				t.Errorf("%s: no RoleBinding grants %s", f, sa)
			}
		}
	}
	if releases == 0 {
		t.Fatal("no starter Composition composes a HelmRelease")
	}
}
