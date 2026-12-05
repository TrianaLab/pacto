/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package dashboard

import (
	"context"
	"time"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// The fleet-read token a child installation mints for its parent (KB-S14-4):
// a pacto-viewer token for the dashboard audience only, which the child's
// dashboard takes on GET /api/fleet/federation and its /mcp lists no write
// tool for.
const (
	FleetReadServiceAccount = "pacto-viewer"
	FleetReadAudience       = "pacto-dashboard"
	FleetReadTTL            = 24 * time.Hour
	// FleetReadTokenKey holds the token in the Secret.
	FleetReadTokenKey = "token"
	// FleetReadExpiresAnnotation is when the token in the Secret expires.
	FleetReadExpiresAnnotation = "pacto.trianalab.io/expires-at"
	fleetReadCheckEvery        = time.Hour
)

// FleetReadMinter keeps the fleet-read token in the Secret Secret of
// Namespace, renewed once half its 24h life has passed, so the Secret a
// parent reads (through whatever syncs it across clusters) never holds an
// expired token. Expiry is the only revocation: a token never outlives 24h.
type FleetReadMinter struct {
	Client    client.Client
	Namespace string
	Secret    string
	Now       func() time.Time
}

// Start mints at once and then checks every hour until ctx ends; a failed
// mint is logged and retried at the next check. It defines no
// NeedLeaderElection, so the manager runs it on the elected replica only.
func (m *FleetReadMinter) Start(ctx context.Context) error {
	return m.run(ctx, nil)
}

func (m *FleetReadMinter) run(ctx context.Context, tick component.Ticker) error {
	mint := func(ctx context.Context) {
		if err := m.Mint(ctx); err != nil {
			logf.FromContext(ctx).Error(err, "Failed to mint the fleet-read token", "secret", m.Namespace+"/"+m.Secret)
		}
	}
	mint(ctx)
	component.Every(ctx, fleetReadCheckEvery, tick, nil, mint)
	return nil
}

// Mint writes a fresh token into the Secret when it holds none, its expiry
// does not read or half its life has passed.
func (m *FleetReadMinter) Mint(ctx context.Context) error {
	sec := &corev1.Secret{}
	err := m.Client.Get(ctx, client.ObjectKey{Namespace: m.Namespace, Name: m.Secret}, sec)
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	exists := err == nil
	if exp, perr := time.Parse(time.RFC3339, sec.Annotations[FleetReadExpiresAnnotation]); exists && perr == nil && m.Now().Before(exp.Add(-FleetReadTTL/2)) {
		return nil
	}
	ttl := int64(FleetReadTTL.Seconds())
	tr := &authenticationv1.TokenRequest{Spec: authenticationv1.TokenRequestSpec{Audiences: []string{FleetReadAudience}, ExpirationSeconds: &ttl}}
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: m.Namespace, Name: FleetReadServiceAccount}}
	if err := m.Client.SubResource("token").Create(ctx, sa, tr); err != nil {
		return err
	}
	sec.Namespace, sec.Name, sec.Type = m.Namespace, m.Secret, corev1.SecretTypeOpaque
	if sec.Annotations == nil {
		sec.Annotations = map[string]string{}
	}
	sec.Annotations[FleetReadExpiresAnnotation] = tr.Status.ExpirationTimestamp.UTC().Format(time.RFC3339)
	sec.Data = map[string][]byte{FleetReadTokenKey: []byte(tr.Status.Token)}
	if exists {
		return m.Client.Update(ctx, sec)
	}
	return m.Client.Create(ctx, sec)
}
