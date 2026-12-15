/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package selfobserve makes an installation observe itself: the operator
// applies one Pacto per Pacto component running in its own namespace, each
// pointing at the contract bundle the release publishes for that component
// at the version that runs, so Pacto shows up in its own fleet like any
// other service.
package selfobserve

import (
	"context"
	"errors"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
)

// FieldOwner is the field manager the self Pactos are applied as.
const FieldOwner = "pacto-self-observation"

// Component is one of Pacto's own Deployments in the installation's
// namespace. Contract is its bundle reference (repository:tag); an empty
// one means the component is off, or this build has no published bundle,
// and its Pacto is removed.
type Component struct {
	Service, Deployment, Contract string
}

// Pacto is the Pacto that observes c in namespace.
func Pacto(namespace string, c Component) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{
			"contractRef": map[string]any{"oci": c.Contract},
			"target": map[string]any{
				"serviceName": c.Service,
				"workloadRef": map[string]any{"name": c.Deployment, "kind": "Deployment"},
			},
		},
	}}
	u.SetAPIVersion(pactov1.GroupVersion.String())
	u.SetKind("Pacto")
	u.SetNamespace(namespace)
	u.SetName(c.Service)
	u.SetLabels(component.Labels("self-observation", c.Service))
	return u
}

// Observer applies the self Pactos once at start. It never stops the
// manager: an installation that cannot write its own Pactos still runs,
// and a bundle it cannot pull shows in that Pacto's status.
type Observer struct {
	Client     client.Client
	Namespace  string
	Components []Component
}

// Sync applies the Pacto of every component with a contract and deletes
// the one of every component without.
func (o *Observer) Sync(ctx context.Context) error {
	var errs []error
	for _, c := range o.Components {
		u := Pacto(o.Namespace, c)
		if c.Contract == "" {
			if err := o.Client.Delete(ctx, u); err != nil && !apierrors.IsNotFound(err) {
				errs = append(errs, err)
			}
			continue
		}
		errs = append(errs, o.Client.Apply(ctx, client.ApplyConfigurationFromUnstructured(u),
			client.FieldOwner(FieldOwner), client.ForceOwnership))
	}
	return errors.Join(errs...)
}

// Start is the manager.Runnable body.
func (o *Observer) Start(ctx context.Context) error {
	if err := o.Sync(ctx); err != nil {
		logf.FromContext(ctx).WithName("self-observation").Error(err, "Applying the installation's own Pactos failed")
	}
	return nil
}
