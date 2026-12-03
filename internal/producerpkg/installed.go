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
// inventory lists it. A package kind the cluster does not serve holds none;
// any other error leaves the inventory unread. An installer that cannot be
// listed reads as not running, so the detail stays at the govern level,
// which shows the manifests.
func Installed(ctx context.Context, dyn dynamic.Interface) (Inventory, error) {
	uid, err := kubecluster.ID(ctx, dyn)
	if err != nil {
		return Inventory{}, err
	}
	inv := Inventory{UID: uid, Held: []block.InstalledProducer{}}
	if l, err := dyn.Resource(deployments).List(ctx, metav1.ListOptions{LabelSelector: installerSelector, Limit: 1}); err == nil {
		inv.Installer = len(l.Items) > 0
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
