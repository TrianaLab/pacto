package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// The members and the namespace of the hand-off case: the hub's placement
// places invoices in staging on both members in handoffPlaced only.
const (
	handoffOutOfScope   = "member-1" // creates in handoffOther
	handoffForeignRepo  = "member-2" // names an offering outside the hub's registry
	handoffPlaced       = "sec-handoff"
	handoffOther        = "sec-handoff-other"
	handoffForeignOffer = "evil.example.com/acme/offerings/postgresql"
)

// handoff writes, under dir, the trust a hub's Crossplane adapter reads
// (records-trust.yaml, member-handoff.yaml and member-handoff-placement.yaml,
// the file names of integrations/kubernetes/internal/crossplaneadapter) and
// the adapter's key (key.pem), then pushes to records one hand-off intent per
// member, each signed by that member's own recorder key: member-1 creates a
// claim in a namespace the placement does not give it (HandoffOutOfScope),
// member-2 one from an offering outside registry (HandoffRepositoryNotAllowed).
func handoff(ctx context.Context, dir, records, hub, registry string) error {
	_, hubKey, _ := ed25519.GenerateKey(rand.Reader)
	_, adapterKey, _ := ed25519.GenerateKey(rand.Reader)
	members := map[string]ed25519.PrivateKey{}
	var handoffs delivery.TrustConfig
	for _, m := range []string{handoffOutOfScope, handoffForeignRepo} {
		_, members[m], _ = ed25519.GenerateKey(rand.Reader)
		handoffs.Keys = append(handoffs.Keys, trusted(members[m], delivery.ProvisionHandoffStream(hub, m)))
	}
	der, _ := x509.MarshalPKCS8PrivateKey(adapterKey) // an Ed25519 key always marshals
	files := map[string]any{
		"records-trust.yaml":            delivery.TrustConfig{Keys: []delivery.TrustedKey{trusted(hubKey, delivery.ProvisionIntentStream(hub))}},
		"member-handoff.yaml":           handoffs,
		"member-handoff-placement.yaml": delivery.PlacementPolicy{At: "2026-12-07T00:00:00Z", Rules: []delivery.PlacementRule{{Name: "sec", ClusterUIDs: []string{handoffOutOfScope, handoffForeignRepo}, Services: []string{"invoices"}, Environments: []string{"staging"}, Namespace: handoffPlaced}}},
	}
	for name, v := range files {
		b, _ := json.Marshal(v) // plain structs always marshal
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "key.pem"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		return err
	}
	repo, err := ocireferrer.Open(records, ocireferrer.Options{})
	if err != nil {
		return err
	}
	offering := registry + "/offerings/postgresql"
	for m, ns := range map[string][2]string{handoffOutOfScope: {handoffOther, offering}, handoffForeignRepo: {handoffPlaced, handoffForeignOffer}} {
		p := handoffIntent(m, hub, ns[0], ns[1])
		kp, _ := signing.FromPrivateKey(members[m]) // an Ed25519 key always converts
		b, _, err := delivery.SignProvisionIntent(ctx, signing.Keyed(kp, ""), delivery.NewProvisionIntentStatement(p))
		if err != nil {
			return err
		}
		if err := ocireferrer.Push(ctx, repo, deliveryrecord.Anchor(p.Stream())); err != nil {
			return err
		}
		if _, err := deliveryrecord.Push(ctx, repo, p.Stream(), capabilities.ReferrersNative, delivery.PredicateProvisionIntent, b,
			map[string]string{deliveryrecord.AnnUID: p.Record}); err != nil {
			return fmt.Errorf("pushing %s's hand-off: %w", m, err)
		}
	}
	return nil
}

// trusted is key's public key trusted for stream only.
func trusted(key ed25519.PrivateKey, stream string) delivery.TrustedKey {
	der, _ := x509.MarshalPKIXPublicKey(key.Public()) // an Ed25519 key always marshals
	return delivery.TrustedKey{PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), Streams: []string{stream}}
}

// handoffIntent is member m's first hand-off intent to hub: a control-plane
// create of invoices' staging database in namespace ns from offering.
func handoffIntent(m, hub, ns, offering string) delivery.ProvisionIntent {
	svc := delivery.ServiceRef{Domain: "billing", Name: "invoices"}
	c := delivery.ProvisionChange{Action: delivery.ProvisionCreate, Namespace: ns,
		Name:          delivery.ResourceName(svc.Domain, svc.Name, "database", "staging"),
		Configuration: "database", Offering: "postgresqlinstance", Class: "small", Stateful: true,
		DeletionPolicy: delivery.DeletionOrphan, OfferingRepository: offering,
		OfferingDigest: "sha256:4b2a000000000000000000000000000000000000000000000000000000000000",
		RendersOn:      "control-plane", Cluster: hub}
	return delivery.ProvisionIntent{Cluster: m, Hub: hub, Seq: 1, Stage: "invoices-staging", Namespace: ns, Environment: "staging",
		Service: svc, Revision: "ghcr.io/acme/invoices@sha256:7c1e000000000000000000000000000000000000000000000000000000000000",
		PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c}),
		Changes:    []delivery.ProvisionIntentChange{{ProvisionChange: c, Values: map[string]any{"class": "small", "storageGB": 20}}}, Record: "rec-" + m}
}
