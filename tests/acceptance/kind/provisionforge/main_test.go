package main

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
)

// The forged intent is refused for its signature alone: with the signature
// left unchecked it opens as a well-formed intent whose changes hash to its
// plan digest, so a refusal in the kind scenario is the trust check's.
func TestForgedIntentIsWellFormed(t *testing.T) {
	f := forgery{cluster: "uid", namespace: "team-billing", name: "forged-database-staging", seq: 3,
		revision: "oci://reg/acme/ledger@sha256:" + strings.Repeat("a", 64), offering: "oci://reg/acme/xpostgresql@sha256:" + strings.Repeat("b", 64)}
	bundle, err := forge(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	st, _, err := delivery.OpenProvisionIntent(bundle, deliveryrecord.Unchecked)
	if err != nil {
		t.Fatal(err)
	}
	c := st.Predicate.Changes
	if st.Predicate.Seq != 3 || st.Predicate.Cluster != "uid" || len(c) != 1 || c[0].Name != f.name || c[0].OfferingDigest == "" {
		t.Fatalf("got %+v", st.Predicate)
	}
}
