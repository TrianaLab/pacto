package producerpkg

import (
	"context"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/kubecluster"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// packageResources are the producer package kinds a cluster can hold.
var packageResources = []string{"providers", "functions", "configurations"}

// maxInstalled bounds the packages one read lists per kind.
const maxInstalled = 500

// deployments is the Deployment resource.
var deployments = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}

// installerSelector selects the producer installer Deployment the operator
// runs under profile platform.
const installerSelector = "app.kubernetes.io/managed-by=pacto,app.kubernetes.io/component=producer-installer"

// Inventory is what one cluster holds: its UID, every producer package,
// whoever installed it, and whether Pacto's producer installer runs there.
type Inventory struct {
	UID       string
	Held      []block.InstalledProducer
	Installer bool
}

// Installed reads the inventory of the cluster dyn reads, as the operator's
// inventory lists it: each hosted producer whose XRDs and Compositions hold
// the content of the artifact files reads (block.HostedInstalled, the
// promoter's rule), then every package. A kind the cluster does not serve
// holds none; any other error leaves the inventory unread. An installer
// that cannot be listed reads as not running, so the detail stays at the
// govern level, which shows the manifests.
func Installed(ctx context.Context, dyn dynamic.Interface, files block.HostedFiles) (Inventory, error) {
	uid, err := kubecluster.ID(ctx, dyn)
	if err != nil {
		return Inventory{}, err
	}
	inv := Inventory{UID: uid, Held: []block.InstalledProducer{}}
	if l, err := dyn.Resource(deployments).List(ctx, metav1.ListOptions{LabelSelector: installerSelector, Limit: 1}); err == nil {
		inv.Installer = len(l.Items) > 0
	}
	live, err := liveHosted(ctx, dyn)
	if err != nil {
		return Inventory{}, err
	}
	if live != nil {
		hosted, err := block.HostedInstalled(ctx, live, files)
		if err != nil {
			return Inventory{}, err
		}
		inv.Held = append(inv.Held, hosted...)
	}
	for _, res := range packageResources {
		l, err := dyn.Resource(schema.GroupVersionResource{Group: "pkg.crossplane.io", Version: "v1", Resource: res}).List(ctx, metav1.ListOptions{Limit: maxInstalled})
		switch {
		case apierrors.IsNotFound(err):
			continue
		case err != nil:
			return Inventory{}, err
		}
		for _, u := range l.Items {
			inv.Held = append(inv.Held, installedOf(u))
		}
	}
	return inv, nil
}

// installedOf is one package object as the inventory lists it.
func installedOf(u unstructured.Unstructured) block.InstalledProducer {
	pkg, _, _ := unstructured.NestedString(u.Object, "spec", "package")
	resolved, _, _ := unstructured.NestedString(u.Object, "status", "resolvedPackage")
	_, digest, _ := strings.Cut(resolved, "@")
	if digest == "" {
		_, digest, _ = strings.Cut(pkg, "@")
	}
	health := "unknown"
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, c := range conds {
		if m, _ := c.(map[string]any); m["type"] == "Healthy" {
			switch m["status"] {
			case "True":
				health = "healthy"
			case "False":
				health = "unhealthy"
			}
		}
	}
	return block.InstalledProducer{Name: u.GetName(), Package: pkg, Digest: digest, Health: health}
}

// hostedResources are the resources of producer.HostedKinds, in order.
var hostedResources = []string{"compositeresourcedefinitions", "compositions"}

// liveHosted is the cluster's XRDs and Compositions by kind and name; nil
// when Crossplane is not served.
func liveHosted(ctx context.Context, dyn dynamic.Interface) (block.HostedObjects, error) {
	live := block.HostedObjects{}
	for i, kind := range producer.HostedKinds {
		l, err := dyn.Resource(schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: hostedResources[i]}).List(ctx, metav1.ListOptions{Limit: maxInstalled})
		switch {
		case apierrors.IsNotFound(err):
			return nil, nil
		case err != nil:
			return nil, err
		}
		live[kind] = map[string]map[string]any{}
		for _, u := range l.Items {
			live[kind][u.GetName()] = u.Object
		}
	}
	return live, nil
}
