/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package idpinstalls

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	ns       = "pacto-system"
	fullname = "r-pacto-operator"
	gwChart  = "oci://docker.io/envoyproxy/gateway-helm@sha256:aaaa"
	cmChart  = "oci://quay.io/jetstack/charts/cert-manager@sha256:bbbb"
)

// newClient is a fake whose server-side apply creates or replaces the object,
// as the API server does for a sole field manager.
func newClient(objs ...runtime.Object) *dynfake.FakeDynamicClient {
	c := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		ociRepositories: "OCIRepositoryList", helmReleases: "HelmReleaseList",
		envoyProxies: "EnvoyProxyList", gatewayClasses: "GatewayClassList",
	}, objs...)
	c.PrependReactor("patch", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		p := a.(k8stesting.PatchAction)
		u := &unstructured.Unstructured{}
		if err := json.Unmarshal(p.GetPatch(), &u.Object); err != nil {
			return true, nil, err
		}
		tr := c.Tracker()
		if _, err := tr.Get(p.GetResource(), p.GetNamespace(), p.GetName()); err != nil {
			return true, u, tr.Create(p.GetResource(), u, p.GetNamespace())
		}
		return true, u, tr.Update(p.GetResource(), u, p.GetNamespace())
	})
	return c
}

func served(gvs ...string) func(string) (bool, error) {
	return func(gv string) (bool, error) { return slices.Contains(gvs, gv), nil }
}

func installer(c *dynfake.FakeDynamicClient, s func(string) (bool, error)) *Installer {
	return &Installer{Client: c, Served: s, Namespace: ns, Fullname: fullname,
		GatewayChart: gwChart, CertManagerChart: cmChart, GatewayClass: "pacto", Log: logr.Discard()}
}

func get(t *testing.T, c *dynfake.FakeDynamicClient, gvr schema.GroupVersionResource, namespace, name string) *unstructured.Unstructured {
	t.Helper()
	u, err := c.Resource(gvr).Namespace(namespace).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get %s %s: %v", gvr.Resource, name, err)
	}
	return u
}

func TestIdpInstallsAppliesFluxObjectsWhenServed(t *testing.T) {
	c := newClient()
	if err := installer(c, served(sourceAPI, helmAPI)).run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for suffix, want := range map[string][3]string{
		"envoy-gateway": {"oci://docker.io/envoyproxy/gateway-helm", "sha256:aaaa", "envoy-gateway-system"},
		"cert-manager":  {"oci://quay.io/jetstack/charts/cert-manager", "sha256:bbbb", "cert-manager"},
	} {
		name := fullname + "-" + suffix
		repo := get(t, c, ociRepositories, ns, name)
		url, _, _ := unstructured.NestedString(repo.Object, "spec", "url")
		digest, _, _ := unstructured.NestedString(repo.Object, "spec", "ref", "digest")
		if url != want[0] || digest != want[1] {
			t.Errorf("%s OCIRepository = %s@%s, want %s@%s", suffix, url, digest, want[0], want[1])
		}
		hr := get(t, c, helmReleases, ns, name)
		sa, _, _ := unstructured.NestedString(hr.Object, "spec", "serviceAccountName")
		target, _, _ := unstructured.NestedString(hr.Object, "spec", "targetNamespace")
		ref, _, _ := unstructured.NestedString(hr.Object, "spec", "chartRef", "name")
		crds, _, _ := unstructured.NestedString(hr.Object, "spec", "install", "crds")
		if sa != fullname+"-idp-installer" || target != want[2] || ref != name || crds != "CreateReplace" {
			t.Errorf("%s HelmRelease sa=%q target=%q chartRef=%q crds=%q", suffix, sa, target, ref, crds)
		}
		patches, _, _ := unstructured.NestedSlice(hr.Object, "spec", "postRenderers")
		strategy, _, _ := unstructured.NestedString(hr.Object, "spec", "postRenderStrategy")
		if len(patches) != 1 || strategy != "combined" {
			t.Errorf("%s HelmRelease postRenderers=%v strategy=%q, want the RBAC drop over hooks too", suffix, patches, strategy)
		}
		if _, ok := hr.GetLabels()["delivery.pacto.trianalab.io/apply-ref"]; ok {
			t.Errorf("%s carries the delivery apply-ref label", suffix)
		}
	}
	cm := get(t, c, helmReleases, ns, fullname+"-cert-manager")
	if on, _, _ := unstructured.NestedBool(cm.Object, "spec", "values", "enableCertificateOwnerRef"); !on {
		t.Error("cert-manager HelmRelease does not own the Secrets it issues by their Certificate")
	}
	if on, _, _ := unstructured.NestedBool(cm.Object, "spec", "values", "crds", "enabled"); !on {
		t.Error("cert-manager HelmRelease does not set crds.enabled")
	}
	// Envoy Gateway is not served yet: no GatewayClass.
	if l, _ := c.Resource(gatewayClasses).List(context.Background(), metav1.ListOptions{}); len(l.Items) != 0 {
		t.Errorf("GatewayClasses applied before Envoy Gateway is served: %d", len(l.Items))
	}
}

func TestIdpInstallsAppliesEnvoyGatewayWithItsValues(t *testing.T) {
	c := newClient()
	i := installer(c, served(sourceAPI, helmAPI))
	i.GatewayValues = map[string]any{"config": map[string]any{"envoyGateway": map[string]any{
		"rateLimit": map[string]any{"failClosed": true}}}}
	if err := i.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	hr := get(t, c, helmReleases, ns, fullname+"-envoy-gateway")
	if closed, _, _ := unstructured.NestedBool(hr.Object, "spec", "values", "config", "envoyGateway", "rateLimit", "failClosed"); !closed {
		t.Errorf("Envoy Gateway HelmRelease spec = %v, want the rate limit in its values", hr.Object["spec"])
	}
}

func TestIdpInstallsSkipsWhenFluxNotServed(t *testing.T) {
	c := newClient()
	if err := installer(c, served(sourceAPI)).run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(c.Actions()); n != 0 {
		t.Errorf("%d API calls with Flux not served", n)
	}
	boom := errors.New("discovery down")
	i := installer(c, func(string) (bool, error) { return false, boom })
	if err := i.run(context.Background()); !errors.Is(err, boom) {
		t.Errorf("run = %v, want the discovery error", err)
	}
}

func TestIdpInstallsRemovesHelmReleaseWhenFlagGone(t *testing.T) {
	c := newClient()
	i := installer(c, served(sourceAPI, helmAPI))
	ctx := context.Background()
	if err := i.run(ctx); err != nil {
		t.Fatal(err)
	}
	i.GatewayChart = ""
	if err := i.run(ctx); err != nil {
		t.Fatal(err)
	}
	for _, gvr := range []schema.GroupVersionResource{helmReleases, ociRepositories} {
		if _, err := c.Resource(gvr).Namespace(ns).Get(ctx, fullname+"-envoy-gateway", metav1.GetOptions{}); err == nil {
			t.Errorf("%s of Envoy Gateway kept after its value was turned off", gvr.Resource)
		}
		get(t, c, gvr, ns, fullname+"-cert-manager")
	}
	// A second pass with nothing left is a no-op.
	if err := i.run(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestIdpInstallsKeepsObjectsItDidNotApply(t *testing.T) {
	theirs := &unstructured.Unstructured{}
	theirs.SetAPIVersion(helmAPI)
	theirs.SetKind("HelmRelease")
	theirs.SetNamespace(ns)
	theirs.SetName(fullname + "-envoy-gateway")
	c := newClient(theirs)
	i := installer(c, served(sourceAPI, helmAPI))
	i.GatewayChart, i.CertManagerChart = "", ""
	if err := i.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	get(t, c, helmReleases, ns, fullname+"-envoy-gateway")
}

// TestIdpInstallsAppliesEveryGatewayClass: pacto and pacto-internal merge
// their Gateways; pacto-models does not, so each model Gateway runs a proxy
// of its own that Envoy AI Gateway injects its extproc sidecar into.
func TestIdpInstallsAppliesEveryGatewayClass(t *testing.T) {
	c := newClient()
	if err := installer(c, served(sourceAPI, helmAPI, envoyAPI, gatewayAPI)).run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for class, want := range map[string]struct {
		service string
		merge   bool
	}{"pacto": {"LoadBalancer", true}, "pacto-internal": {"ClusterIP", true}, "pacto-models": {"ClusterIP", false}} {
		gc := get(t, c, gatewayClasses, "", class)
		ctrl, _, _ := unstructured.NestedString(gc.Object, "spec", "controllerName")
		ref, _, _ := unstructured.NestedStringMap(gc.Object, "spec", "parametersRef")
		if ctrl != envoyController || ref["kind"] != "EnvoyProxy" || ref["name"] != class || ref["namespace"] != ns {
			t.Errorf("GatewayClass %s controller=%q parametersRef=%v", class, ctrl, ref)
		}
		proxy := get(t, c, envoyProxies, ns, class)
		merge, _, _ := unstructured.NestedBool(proxy.Object, "spec", "mergeGateways")
		svc, _, _ := unstructured.NestedString(proxy.Object, "spec", "provider", "kubernetes", "envoyService", "type")
		if merge != want.merge || svc != want.service {
			t.Errorf("EnvoyProxy %s mergeGateways=%v service=%q, want %v %s", class, merge, svc, want.merge, want.service)
		}
	}
}

func TestIdpInstallsNeverDeletesGatewayClasses(t *testing.T) {
	c := newClient()
	i := installer(c, served(sourceAPI, helmAPI, envoyAPI, gatewayAPI))
	ctx := context.Background()
	if err := i.run(ctx); err != nil {
		t.Fatal(err)
	}
	i.GatewayChart, i.GatewayClass = "", ""
	if err := i.run(ctx); err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Actions() {
		if a.GetVerb() == "delete" && (a.GetResource() == gatewayClasses || a.GetResource() == envoyProxies) {
			t.Errorf("deleted %s", a.GetResource().Resource)
		}
	}
	get(t, c, gatewayClasses, "", "pacto")
	get(t, c, gatewayClasses, "", "pacto-internal")
	get(t, c, gatewayClasses, "", "pacto-models")
}

func TestIdpInstallsEnvoyServedErrorAndNotServed(t *testing.T) {
	boom := errors.New("discovery down")
	i := installer(newClient(), func(gv string) (bool, error) {
		if gv == envoyAPI {
			return false, boom
		}
		return true, nil
	})
	if err := i.run(context.Background()); !errors.Is(err, boom) {
		t.Errorf("run = %v, want the discovery error", err)
	}
	c := newClient()
	if err := installer(c, served(sourceAPI, helmAPI, envoyAPI)).run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if l, _ := c.Resource(gatewayClasses).List(context.Background(), metav1.ListOptions{}); len(l.Items) != 0 {
		t.Error("GatewayClasses applied without the Gateway API served")
	}
}

func TestIdpInstallsRefusesUnpinnedChart(t *testing.T) {
	i := installer(newClient(), served(sourceAPI, helmAPI))
	i.CertManagerChart = "oci://quay.io/jetstack/charts/cert-manager:v1.21.3"
	if err := i.run(context.Background()); err == nil || !strings.Contains(err.Error(), "not pinned by digest") {
		t.Errorf("run = %v, want an unpinned chart error", err)
	}
	i.CertManagerChart, i.GatewayChart = cmChart, "oci://docker.io/envoyproxy/gateway-helm"
	if err := i.run(context.Background()); err == nil {
		t.Error("an unpinned Envoy Gateway chart was applied")
	}
	i.GatewayChart, i.ExternalDNSChart = gwChart, "oci://registry.k8s.io/external-dns/charts/external-dns:1.24.0"
	if err := i.run(context.Background()); err == nil {
		t.Error("an unpinned external-dns chart was applied")
	}
}

func TestIdpInstallsReturnsAPIErrors(t *testing.T) {
	boom := errors.New("boom")
	fail := func(verb, resource string) *Installer {
		c := newClient()
		c.PrependReactor(verb, resource, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, boom })
		return installer(c, served(sourceAPI, helmAPI, envoyAPI, gatewayAPI))
	}
	for _, tc := range []struct{ verb, resource string }{
		{"patch", "ocirepositories"}, {"patch", "helmreleases"}, {"patch", "envoyproxies"}, {"patch", "gatewayclasses"},
	} {
		if err := fail(tc.verb, tc.resource).run(context.Background()); !errors.Is(err, boom) {
			t.Errorf("%s %s: run = %v, want boom", tc.verb, tc.resource, err)
		}
	}
	for _, verb := range []string{"get", "delete"} {
		c := newClient()
		i := installer(c, served(sourceAPI, helmAPI))
		if err := i.run(context.Background()); err != nil {
			t.Fatal(err)
		}
		c.PrependReactor(verb, "helmreleases", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, boom })
		i.GatewayChart = ""
		if err := i.run(context.Background()); !errors.Is(err, boom) {
			t.Errorf("%s on removal: run = %v, want boom", verb, err)
		}
	}
	i := installer(newClient(), served(sourceAPI, helmAPI))
	i.GatewayChart = ""
	i.Client.(*dynfake.FakeDynamicClient).PrependReactor("delete", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, boom
	})
	if err := i.run(context.Background()); err != nil {
		t.Errorf("nothing to remove: run = %v", err)
	}
}

func TestIdpInstallsStartRunsUntilCancelled(t *testing.T) {
	c := newClient()
	i := installer(c, func(string) (bool, error) { return false, errors.New("down") })
	tick := make(chan time.Time)
	i.tick = func(time.Duration) <-chan time.Time { return tick }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- i.Start(ctx) }()
	tick <- time.Now()
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Without a tick hook Start makes its own ticker.
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if err := (&Installer{Client: c, Served: served(), Log: logr.Discard()}).Start(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestIdpInstallsAppliesExternalDNSWithItsValues(t *testing.T) {
	c := newClient()
	i := installer(c, served(sourceAPI, helmAPI))
	i.ExternalDNSChart = "oci://registry.k8s.io/external-dns/charts/external-dns@sha256:cccc"
	i.ExternalDNSValues = map[string]any{"provider": map[string]any{"name": "aws"}, "domainFilters": []any{"apps.acme.io"}}
	ctx := context.Background()
	if err := i.run(ctx); err != nil {
		t.Fatal(err)
	}
	name := fullname + "-external-dns"
	digest, _, _ := unstructured.NestedString(get(t, c, ociRepositories, ns, name).Object, "spec", "ref", "digest")
	hr := get(t, c, helmReleases, ns, name)
	target, _, _ := unstructured.NestedString(hr.Object, "spec", "targetNamespace")
	provider, _, _ := unstructured.NestedString(hr.Object, "spec", "values", "provider", "name")
	domains, _, _ := unstructured.NestedStringSlice(hr.Object, "spec", "values", "domainFilters")
	if digest != "sha256:cccc" || target != "external-dns" || provider != "aws" || !slices.Equal(domains, []string{"apps.acme.io"}) {
		t.Errorf("external-dns digest=%q target=%q provider=%q domains=%v", digest, target, provider, domains)
	}
	i.ExternalDNSChart = ""
	if err := i.run(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Resource(helmReleases).Namespace(ns).Get(ctx, name, metav1.GetOptions{}); err == nil {
		t.Error("the external-dns HelmRelease was kept after its value was turned off")
	}
}
