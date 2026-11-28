package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// provisionRefusalFixture is a provision refusal of payments on ns/stage,
// the i-th one, as the recorder signs it.
func provisionRefusalFixture(ns, stage string, i int) delivery.ProvisionRefusal {
	return delivery.ProvisionRefusal{Service: delivery.ServiceRef{Name: "payments"}, Namespace: ns, Stage: stage, Environment: "prod",
		Revision: "oci://reg/pactos/payments@" + cliA, Codes: []refusal.Code{refusal.ParameterOutOfRange},
		Refused: []string{"pacto.parameters: storageGB 900 is above 500"}, Next: "pacto edit . --set configurations[database].values.storageGB=500",
		Message: "Rejected: a gate failed", Record: fmt.Sprintf("prov-%d", i), Operation: fmt.Sprintf("payments-prod-provision-%d", i),
		At: fmt.Sprintf("2026-11-22T10:%02d:00Z", i)}
}

// failOn fails every registry request whose path holds digest.
type failOn struct {
	remote.Client
	digest string
}

func (f failOn) Do(r *http.Request) (*http.Response, error) {
	if strings.Contains(r.URL.Path, f.digest) {
		return nil, errors.New("referrers down")
	}
	return f.Client.Do(r)
}

// provisionRefusals is applyRefusalsFixture plus a provision refusal of
// payments on prod/b-payments and one on staging/b-payments, signed with the
// returned key; push adds one more, refusals reads the answer and anchor is
// the digest of the provision refusal stream's anchor.
func provisionRefusals(t *testing.T) (id *dashboardIdentity, streams string, pub ed25519.PublicKey, push func(delivery.ProvisionRefusal),
	refusals func() *dashboard.PublishRefusals, anchor string) {
	t.Helper()
	ctx := context.Background()
	id, _, streams, _ = applyRefusalsFixture(t)
	streamsRepo, _ := ocireferrer.Open(streams, ocireferrer.Options{})
	a := deliveryrecord.Anchor(delivery.ProvisionRefusalStream(delivery.ServiceRef{Name: "payments"}))
	if err := ocireferrer.Push(ctx, streamsRepo, a); err != nil {
		t.Fatal(err)
	}
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	push = func(r delivery.ProvisionRefusal) {
		b, _, err := delivery.SignProvisionRefusal(ctx, edSigner(key), delivery.NewProvisionRefusalStatement(r))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := deliveryrecord.PushProvisionRefusal(ctx, streamsRepo, capabilities.ReferrersNative, b); err != nil {
			t.Fatal(err)
		}
	}
	push(provisionRefusalFixture("prod", "b-payments", 1))
	push(provisionRefusalFixture("staging", "b-payments", 2))
	refusals = func() *dashboard.PublishRefusals {
		t.Helper()
		api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
		expect(t, err == nil, "delivery: %v", err)
		r, err := api.PublishRefusals(ctx, "prod")
		expect(t, err == nil && r != nil, "refusals: %v %v", r, err)
		return r
	}
	return id, streams, pub, push, refusals, a.ManifestDesc.Digest.Encoded()
}

// TestDeliveryRefusalsListsProvisionWithNext: the provisions their gates
// refused on a Stage the caller lists reach the refusals answer beside the
// refused promotes, read from the same record stream with every code and the
// command that unblocks it, verified with the delivery trust config; a
// refusal on a Stage the caller cannot list never does.
func TestDeliveryRefusalsListsProvisionWithNext(t *testing.T) {
	id, _, pub, _, refusals, _ := provisionRefusals(t)
	r := refusals()
	expect(t, len(r.Provision) == 1, "only the listed Stage's: %+v", r.Provision)
	p := r.Provision[0]
	expect(t, p.Service.Name == "payments" && p.Namespace == "prod" && p.Stage == "b-payments" && p.Codes[0] == refusal.ParameterOutOfRange &&
		p.Next == "pacto edit . --set configurations[database].values.storageGB=500" && p.Record == "prov-1" && !p.Verified, "a refused provision: %+v", p)
	trust, _ := app.DeliveryTrust(writeTrust(t, pub))
	id.trust = trust
	expect(t, refusals().Provision[0].Verified, "verified with the delivery trust config")
}

// TestDeliveryRefusalsProvisionPartial: a cut provision refusal stream, a
// refusal whose signature does not verify and a stream that cannot be read
// each make the answer partial and are named.
func TestDeliveryRefusalsProvisionPartial(t *testing.T) {
	id, streams, _, push, refusals, anchor := provisionRefusals(t)
	for i := 3; i <= deliveryrecord.MaxProvisionRefusals+1; i++ {
		push(provisionRefusalFixture("staging", "b-payments", i))
	}
	r := refusals()
	expect(t, r.Completeness == "partial" && strings.Contains(strings.Join(r.Unreadable, "|"), "payments: more than 20 refused provisions"), "cut: %+v", r)

	other, _, _ := ed25519.GenerateKey(rand.Reader)
	id.trust, _ = app.DeliveryTrust(writeTrust(t, other))
	r = refusals()
	expect(t, len(r.Provision) == 0 && r.Completeness == "partial", "unverified: %+v", r)
	id.trust = nil

	records := id.records
	id.records = func(p string, insecure ...string) (*remote.Repository, error) {
		rr, err := records(p, insecure...)
		if p == streams {
			rr.Client = failOn{rr.Client, anchor}
		}
		return rr, err
	}
	r = refusals()
	expect(t, r.Completeness == "partial" && strings.Contains(strings.Join(r.Unreadable, "|"), "payments: reading the refused provisions"), "unread: %+v", r)
}
