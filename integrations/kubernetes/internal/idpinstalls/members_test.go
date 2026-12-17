/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package idpinstalls

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

var at = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

// envReport is a report of environment env that produced the cluster uid
// with issuer, verified and Ready unless changed.
func envReport(env, uid, issuer string) fleet.RawProvisioning {
	return fleet.RawProvisioning{Name: fleet.EnvironmentUse, Environment: env, Verified: true, Phase: string(evidence.PhaseReady),
		ObservedAt: at, Cluster: &evidence.ProducedCluster{UID: uid, OIDCIssuer: issuer}}
}

// TestMemberIssuersReadsVerifiedReadyClusters: a vcluster environment and a
// cluster environment each list the issuer their report names; the newest
// report of an environment wins.
func TestMemberIssuersReadsVerifiedReadyClusters(t *testing.T) {
	old := envReport("dev", "old-uid", "https://old.example.io")
	old.ObservedAt = at.Add(-time.Hour)
	issuers, envs, _ := MemberIssuers([]fleet.RawProvisioning{old, envReport("dev", "vc-uid", "https://vcluster.dev.example.io"),
		envReport("prod", "member-uid", "https://member.prod.example.io"), {Name: "database", Environment: "dev"}})
	if !maps.Equal(issuers, map[string]string{"vc-uid": "https://vcluster.dev.example.io", "member-uid": "https://member.prod.example.io"}) ||
		!maps.Equal(envs, map[string]string{"dev": "vc-uid", "prod": "member-uid"}) {
		t.Fatalf("issuers %v, environments %v", issuers, envs)
	}
}

func TestMemberIssuersSkipsUnverified(t *testing.T) {
	unverified := envReport("dev", "u1", "https://a.example.io")
	unverified.Verified = false
	notReady := envReport("staging", "u2", "https://b.example.io")
	notReady.Phase = string(evidence.PhaseDeleting)
	noCluster := envReport("qa", "u3", "https://c.example.io")
	noCluster.Cluster = nil
	if issuers, envs, cas := MemberIssuers([]fleet.RawProvisioning{unverified, notReady, noCluster}); len(issuers) != 0 || len(envs) != 0 || len(cas) != 0 {
		t.Fatalf("issuers %v, environments %v", issuers, envs)
	}
}

// members is a Members over a fake client that counts the applies.
func members(reports []fleet.RawProvisioning, applies *int) (*Members, client.Client) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	c := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
		Apply: func(ctx context.Context, c client.WithWatch, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
			*applies++
			return c.Apply(ctx, obj, opts...)
		}}).Build()
	return &Members{Client: c, Reader: c, Namespace: "pacto-operator-system", Fullname: "pacto-operator", OwnUID: "host-uid", Log: logr.Discard(),
		Provisioned: func(context.Context) ([]fleet.RawProvisioning, string) { return reports, "" },
		OwnIssuer:   func(context.Context) (string, error) { return "https://kubernetes.default.svc", nil }, OwnCA: []byte("PEM\n")}, c
}

// TestMembersConfigMapWrittenOnChangeOnly: the operator writes the host's
// issuer (every namespace environment on it) beside each environment's,
// and writes again only when the data changes.
func TestMembersConfigMapWrittenOnChangeOnly(t *testing.T) {
	applies := 0
	reports := []fleet.RawProvisioning{envReport("dev", "vc-uid", "https://vcluster.dev.example.io")}
	m, c := members(reports, &applies)
	ctx := context.Background()
	for range 2 {
		if err := m.sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	cm := &corev1.ConfigMap{}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "pacto-operator-system", Name: "pacto-operator-idp-members"}, cm); err != nil {
		t.Fatal(err)
	}
	want := "host-uid: https://kubernetes.default.svc\nvc-uid: https://vcluster.dev.example.io\n"
	if applies != 1 || cm.Data[IssuersKey] != want || cm.Data[EnvironmentsKey] != "dev: vc-uid\n" || cm.Data[CAKey] != "PEM\n" {
		t.Fatalf("applies %d, data %v", applies, cm.Data)
	}
	m.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) { return nil, "" }
	if err := m.sync(ctx); err != nil || applies != 2 {
		t.Fatalf("a removed environment: applies %d, %v", applies, err)
	}
}

// TestMembersKeepsTheConfigMapOnAPartialRead: unread reports or an
// unreadable own issuer leave the ConfigMap as it is.
func TestMembersKeepsTheConfigMapOnAPartialRead(t *testing.T) {
	applies := 0
	m, _ := members(nil, &applies)
	m.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) { return nil, "the Evidence Server is down" }
	if err := m.sync(context.Background()); err == nil || !strings.Contains(err.Error(), "stay as they are") || applies != 0 {
		t.Fatalf("applies %d, %v", applies, err)
	}
	m, _ = members(nil, &applies)
	m.OwnIssuer = func(context.Context) (string, error) { return "", errors.New("forbidden") }
	if err := m.sync(context.Background()); err == nil || applies != 0 {
		t.Fatalf("applies %d, %v", applies, err)
	}
	m, _ = members(nil, &applies)
	m.Reader = interceptor.NewClient(fake.NewClientBuilder().Build(), interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return errors.New("forbidden")
		}})
	if err := m.sync(context.Background()); err == nil || applies != 0 {
		t.Fatalf("an unreadable ConfigMap: applies %d, %v", applies, err)
	}
}

func TestMembersStartConverges(t *testing.T) {
	applies := 0
	m, _ := members(nil, &applies)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.Start(ctx); err != nil || applies != 1 {
		t.Fatalf("applies %d, %v", applies, err)
	}
	m.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) { return nil, "down" }
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestMemberIssuersDropsAConflictingCluster: two environments that name one
// cluster with different issuers list no issuer for it.
func TestMemberIssuersDropsAConflictingCluster(t *testing.T) {
	issuers, _, cas := MemberIssuers([]fleet.RawProvisioning{envReport("dev", "u1", "https://a.example.io"), envReport("qa", "u1", "https://evil.example.io"),
		withCA(envReport("prod", "u2", "https://b.example.io"), "CA-B"), envReport("stage", "u2", "https://b.example.io"),
		withCA(envReport("test", "u1", "https://a.example.io"), "CA-A")})
	if !maps.Equal(issuers, map[string]string{"u2": "https://b.example.io"}) || !maps.Equal(cas, map[string]string{"u2": "CA-B"}) {
		t.Fatalf("issuers %v, CAs %v", issuers, cas)
	}
}

// withCA is r with its cluster naming the issuer CA ca.
func withCA(r fleet.RawProvisioning, ca string) fleet.RawProvisioning {
	c := *r.Cluster
	c.IssuerCA = ca
	r.Cluster = &c
	return r
}

// TestMembersBundlesEachListedIssuerCA: the CA bundle holds this cluster's
// own CA, then each listed cluster's issuer CA once, so the ingest verifies
// a vcluster's or a member cluster's issuer as it verifies the host's.
func TestMembersBundlesEachListedIssuerCA(t *testing.T) {
	applies := 0
	m, c := members([]fleet.RawProvisioning{withCA(envReport("dev", "vc-uid", "https://vc.example.io"), "VC\n"),
		withCA(envReport("qa", "member-uid", "https://member.example.io"), "MEMBER"), withCA(envReport("own", "host-uid", "https://kubernetes.default.svc"), "PEM\n")}, &applies)
	m.OwnCA = []byte("PEM")
	ctx := context.Background()
	if err := m.sync(ctx); err != nil {
		t.Fatal(err)
	}
	cm := &corev1.ConfigMap{}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "pacto-operator-system", Name: "pacto-operator-idp-members"}, cm); err != nil {
		t.Fatal(err)
	}
	if got := cm.Data[CAKey]; got != "PEM\nMEMBER\nVC\n" {
		t.Fatalf("CA bundle %q", got)
	}
}
