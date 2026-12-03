/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package dashboard

import (
	"context"
	"errors"
	"testing"
	"time"

	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func fleetReadMinter(now time.Time, funcs interceptor.Funcs, objs ...client.Object) *FleetReadMinter {
	viewer := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto", Name: FleetReadServiceAccount}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(append(objs, viewer)...).WithInterceptorFuncs(funcs).Build()
	return &FleetReadMinter{Client: c, Namespace: "pacto", Secret: "pacto-fleet-read", Now: func() time.Time { return now }}
}

func fleetReadSecret(t *testing.T, m *FleetReadMinter) *corev1.Secret {
	t.Helper()
	sec := &corev1.Secret{}
	if err := m.Client.Get(context.Background(), client.ObjectKey{Namespace: "pacto", Name: "pacto-fleet-read"}, sec); err != nil {
		t.Fatal(err)
	}
	return sec
}

// TestFleetReadMinterMintsAndRotates (KB-S14-4, E87): the child mints a
// pacto-viewer token for the dashboard audience, 24h, into the Secret; a
// token inside the first half of its life is kept, an older one or one
// whose expiry does not read is renewed.
func TestFleetReadMinterMintsAndRotates(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	var asked *authenticationv1.TokenRequest
	funcs := interceptor.Funcs{SubResourceCreate: func(ctx context.Context, c client.Client, sub string, obj, subObj client.Object, opts ...client.SubResourceCreateOption) error {
		asked = subObj.(*authenticationv1.TokenRequest)
		return c.SubResource(sub).Create(ctx, obj, subObj, opts...)
	}}
	m := fleetReadMinter(now, funcs)
	if err := m.Mint(context.Background()); err != nil {
		t.Fatal(err)
	}
	if asked.Spec.Audiences[0] != FleetReadAudience || *asked.Spec.ExpirationSeconds != 86400 {
		t.Fatalf("token request %+v", asked.Spec)
	}
	if sec := fleetReadSecret(t, m); string(sec.Data[FleetReadTokenKey]) != "fake-token" || sec.Annotations[FleetReadExpiresAnnotation] == "" {
		t.Fatalf("secret %+v", sec)
	}
	for _, c := range []struct {
		expires string
		renewed bool
	}{
		{now.Add(13 * time.Hour).Format(time.RFC3339), false},
		{now.Add(11 * time.Hour).Format(time.RFC3339), true},
		{"not a time", true},
	} {
		asked = nil
		old := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto", Name: "pacto-fleet-read",
			Annotations: map[string]string{FleetReadExpiresAnnotation: c.expires}}, Data: map[string][]byte{FleetReadTokenKey: []byte("old")}}
		m := fleetReadMinter(now, funcs, old)
		if err := m.Mint(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := string(fleetReadSecret(t, m).Data[FleetReadTokenKey]); (asked != nil) != c.renewed || (got == "fake-token") != c.renewed {
			t.Errorf("expires %s: renewed %v token %s", c.expires, asked != nil, got)
		}
	}
	old := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto", Name: "pacto-fleet-read"}}
	m = fleetReadMinter(now, interceptor.Funcs{}, old)
	if err := m.Mint(context.Background()); err != nil || fleetReadSecret(t, m).Annotations[FleetReadExpiresAnnotation] == "" {
		t.Fatalf("a Secret with no annotations is renewed: %v", err)
	}
}

// TestFleetReadMinterErrors: a Secret that does not read and a token the
// API refuses are errors, and the Secret keeps what it held.
func TestFleetReadMinterErrors(t *testing.T) {
	boom := errors.New("boom")
	m := fleetReadMinter(time.Now(), interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
		return boom
	}})
	if err := m.Mint(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("get: %v", err)
	}
	m = fleetReadMinter(time.Now(), interceptor.Funcs{SubResourceCreate: func(context.Context, client.Client, string, client.Object, client.Object, ...client.SubResourceCreateOption) error {
		return boom
	}})
	if err := m.Mint(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("token: %v", err)
	}
}

// TestFleetReadMinterRun: Start mints at once, logs a failure, checks again
// at each tick and stops with its context; one replica mints.
func TestFleetReadMinterRun(t *testing.T) {
	calls := 0
	m := fleetReadMinter(time.Now(), interceptor.Funcs{SubResourceCreate: func(context.Context, client.Client, string, client.Object, client.Object, ...client.SubResourceCreateOption) error {
		calls++
		return errors.New("refused")
	}})
	if !m.NeedLeaderElection() {
		t.Fatal("one replica mints")
	}
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan error)
	go func() { done <- m.run(ctx, tick) }()
	tick <- time.Now()
	cancel()
	if err := <-done; err != nil || calls < 2 {
		t.Fatalf("run %v after %d mints", err, calls)
	}
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
}
