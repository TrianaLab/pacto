/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package idpinstalls installs Envoy Gateway, cert-manager and external-dns
// under profile platform (platform.gateway.install, platform.certManager.install,
// platform.externalDNS.install) through Flux objects the operator applies, and the GatewayClasses pacto, pacto-internal
// and pacto-models the reference compositions target. The chart cannot render a Flux object in the
// release that installs the Flux CRDs, so the operator applies them once Flux
// is served.
package idpinstalls

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-logr/logr"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/v5/pkg/tick"
)

const (
	// Interval is how often the installer converges.
	Interval = time.Minute
	// FieldManager owns every field the installer applies.
	FieldManager = component.ManagedByValue
	// Component labels every object the installer applies.
	Component = "idp-installs"

	sourceAPI  = "source.toolkit.fluxcd.io/v1"
	helmAPI    = "helm.toolkit.fluxcd.io/v2"
	envoyAPI   = "gateway.envoyproxy.io/v1alpha1"
	gatewayAPI = "gateway.networking.k8s.io/v1"

	envoyController = "gateway.envoyproxy.io/gatewayclass-controller"
	helmChartLayer  = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"
)

// dropRBAC is the post-renderer every HelmRelease carries: it deletes each
// rbac.authorization.k8s.io object of the upstream chart, hooks included
// (postRenderStrategy combined), so the installer creates no role. The Pacto
// chart creates the same roles from files/<product>/rbac.yaml
// (templates/idp/upstream-rbac.yaml): the installer could create them only
// holding every right they grant, or escalate and bind.
var dropRBAC = []any{map[string]any{"kustomize": map[string]any{"patches": []any{map[string]any{
	"target": map[string]any{"group": "rbac.authorization.k8s.io"},
	"patch":  "$patch: delete\napiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRole\nmetadata:\n  name: upstream-rbac\n",
}}}}}

var (
	ociRepositories = schema.GroupVersionResource{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "ocirepositories"}
	helmReleases    = schema.GroupVersionResource{Group: "helm.toolkit.fluxcd.io", Version: "v2", Resource: "helmreleases"}
	envoyProxies    = schema.GroupVersionResource{Group: "gateway.envoyproxy.io", Version: "v1alpha1", Resource: "envoyproxies"}
	gatewayClasses  = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gatewayclasses"}
)

// product is one upstream chart the installer may install.
type product struct {
	suffix, namespace string
	values            map[string]any
}

var (
	envoyGateway = product{suffix: "envoy-gateway", namespace: "envoy-gateway-system"}
	// cert-manager owns the Secret it issues into by the Certificate
	// (enableCertificateOwnerRef), so retiring a certificate offering
	// deletes its TLS Secret with it instead of leaving the key behind.
	certManager = product{suffix: "cert-manager", namespace: "cert-manager",
		values: map[string]any{"crds": map[string]any{"enabled": true}, "enableCertificateOwnerRef": true}}
	externalDNS = product{suffix: "external-dns", namespace: "external-dns"}
)

// Installer is the leader-only runnable. An empty chart turns its product off.
type Installer struct {
	Client dynamic.Interface
	// Served reports whether the cluster serves a group/version.
	Served func(gv string) (bool, error)
	// Namespace is the release namespace; Fullname names every object.
	Namespace, Fullname string
	// GatewayChart, CertManagerChart and ExternalDNSChart are <oci chart>@<digest>.
	GatewayChart, CertManagerChart, ExternalDNSChart string
	// ExternalDNSValues are the external-dns chart values the operator chart
	// rendered: provider, sources, the allowed domains as domain filters and
	// the ServiceAccount's federated identity and the provider settings.
	ExternalDNSValues map[string]any
	// GatewayValues are the Envoy Gateway chart values the operator chart
	// rendered: the rate limit, extension server and extension APIs of its
	// EnvoyGateway configuration. Nil applies the chart's defaults.
	GatewayValues map[string]any
	// GatewayClass is the public GatewayClass; the internal one is
	// <GatewayClass>-internal and the models one <GatewayClass>-models.
	// Empty creates none.
	GatewayClass string
	Log          logr.Logger

	tick tick.Ticker
}

// Start converges at once, then every Interval until ctx ends.
func (i *Installer) Start(ctx context.Context) error {
	converge := func(ctx context.Context) {
		if err := i.run(ctx); err != nil {
			i.Log.Error(err, "platform installs: will retry")
		}
	}
	converge(ctx)
	tick.Every(ctx, Interval, i.tick, nil, converge)
	return nil
}

// run applies or removes each product's Flux objects once Flux is served,
// then the GatewayClasses once Envoy Gateway is served.
func (i *Installer) run(ctx context.Context) error {
	flux, err := i.servedAll(sourceAPI, helmAPI)
	if err != nil || !flux {
		return err
	}
	gw := envoyGateway
	gw.values = i.GatewayValues
	if err := i.sync(ctx, gw, i.GatewayChart); err != nil {
		return err
	}
	if err := i.sync(ctx, certManager, i.CertManagerChart); err != nil {
		return err
	}
	dns := externalDNS
	dns.values = i.ExternalDNSValues
	if err := i.sync(ctx, dns, i.ExternalDNSChart); err != nil {
		return err
	}
	if i.GatewayClass == "" {
		return nil
	}
	envoy, err := i.servedAll(envoyAPI, gatewayAPI)
	if err != nil || !envoy {
		return err
	}
	return i.gatewayClasses(ctx)
}

func (i *Installer) servedAll(gvs ...string) (bool, error) {
	for _, gv := range gvs {
		ok, err := i.Served(gv)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// sync applies p's OCIRepository and HelmRelease, or deletes them when chart
// is empty: Flux then uninstalls the release and keeps the CRDs.
func (i *Installer) sync(ctx context.Context, p product, chart string) error {
	name := i.Fullname + "-" + p.suffix
	if chart == "" {
		return errors.Join(i.remove(ctx, helmReleases, name), i.remove(ctx, ociRepositories, name))
	}
	url, digest, ok := strings.Cut(chart, "@")
	if !ok {
		return fmt.Errorf("%s chart %q is not pinned by digest", p.suffix, chart)
	}
	repo := i.object(sourceAPI, "OCIRepository", name, map[string]any{
		"interval":      "10m",
		"url":           url,
		"ref":           map[string]any{"digest": digest},
		"layerSelector": map[string]any{"mediaType": helmChartLayer, "operation": "copy"},
	})
	spec := map[string]any{
		"interval":           "10m",
		"releaseName":        p.suffix,
		"targetNamespace":    p.namespace,
		"serviceAccountName": i.Fullname + "-idp-installer",
		"chartRef":           map[string]any{"kind": "OCIRepository", "name": name},
		"install":            map[string]any{"createNamespace": true, "crds": "CreateReplace"},
		"upgrade":            map[string]any{"crds": "CreateReplace"},
		"postRenderers":      dropRBAC,
		"postRenderStrategy": "combined",
	}
	if p.values != nil {
		spec["values"] = p.values
	}
	if err := i.apply(ctx, ociRepositories, repo); err != nil {
		return err
	}
	return i.apply(ctx, helmReleases, i.object(helmAPI, "HelmRelease", name, spec))
}

// gatewayClass is one GatewayClass the installer applies: its name suffix
// after Installer.GatewayClass, the type of its proxy Service and whether its
// EnvoyProxy merges its Gateways into one proxy.
type gatewayClass struct {
	suffix, service string
	merge           bool
}

// classes are the GatewayClasses the installer applies: the public and
// internal ones merge their Gateways, the models one does not, since Envoy
// AI Gateway finds a model's Gateway by the owning-gateway labels of its
// proxy pods, which a merged proxy carries none of, and only then injects
// the extproc sidecar the model's route needs.
var classes = []gatewayClass{{"", "LoadBalancer", true}, {"-internal", "ClusterIP", true}, {"-models", "ClusterIP", false}}

// gatewayClasses applies each of classes with its EnvoyProxy. It never
// deletes them.
func (i *Installer) gatewayClasses(ctx context.Context) error {
	for _, c := range classes {
		class := i.GatewayClass + c.suffix
		spec := map[string]any{
			"provider": map[string]any{"type": "Kubernetes",
				"kubernetes": map[string]any{"envoyService": map[string]any{"type": c.service}}},
		}
		if c.merge {
			spec["mergeGateways"] = true
		}
		proxy := i.object(envoyAPI, "EnvoyProxy", class, spec)
		gc := i.object(gatewayAPI, "GatewayClass", class, map[string]any{
			"controllerName": envoyController,
			"parametersRef": map[string]any{"group": "gateway.envoyproxy.io", "kind": "EnvoyProxy",
				"name": class, "namespace": i.Namespace},
		})
		unstructured.RemoveNestedField(gc.Object, "metadata", "namespace")
		if err := i.apply(ctx, envoyProxies, proxy); err != nil {
			return err
		}
		if err := i.apply(ctx, gatewayClasses, gc); err != nil {
			return err
		}
	}
	return nil
}

func (i *Installer) object(apiVersion, kind, name string, spec map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetName(name)
	u.SetNamespace(i.Namespace)
	u.SetLabels(component.Labels(Component, name))
	return u
}

func (i *Installer) apply(ctx context.Context, gvr schema.GroupVersionResource, u *unstructured.Unstructured) error {
	var r dynamic.ResourceInterface = i.Client.Resource(gvr)
	if ns := u.GetNamespace(); ns != "" {
		r = i.Client.Resource(gvr).Namespace(ns)
	}
	_, err := r.Apply(ctx, u.GetName(), u, metav1.ApplyOptions{FieldManager: FieldManager, Force: true})
	return err
}

// applyOwn server-side applies one of the component's own typed objects (the member issuers ConfigMap Members writes)
// under the installer's field manager: every object this component applies goes through this file.
func applyOwn(ctx context.Context, c client.Client, obj runtime.ApplyConfiguration) error {
	return c.Apply(ctx, obj, client.FieldOwner(FieldManager), client.ForceOwnership)
}

// remove deletes the installer's own object; one it did not label stays.
func (i *Installer) remove(ctx context.Context, gvr schema.GroupVersionResource, name string) error {
	r := i.Client.Resource(gvr).Namespace(i.Namespace)
	u, err := r.Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case err != nil:
		return err
	case u.GetLabels()[component.LabelComponent] != Component:
		return nil
	}
	return client.IgnoreNotFound(r.Delete(ctx, name, metav1.DeleteOptions{}))
}
