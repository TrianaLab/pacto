/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"errors"
	"strings"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	sigtest "github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

// TestPublishersOfferingsJudgeTheRule: an offering a rule signer signed
// reads verified by the rule, which the provision gate accepts; an unsigned
// one reads unsigned, a person's signature unverified, a reference with no
// digest is not checked.
func TestPublishersOfferingsJudgeTheRule(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	accepted := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	unsigned := w.push("1.1.0", "")
	person := w.push("1.2.0", "", w.signer(sigtest.Token("dana@example.com", "https://accounts.google.com")))
	ref := func(d string) string { return "oci://" + w.host + "/payments@" + d }
	got := w.p.Offerings(t.Context(), []string{ref(accepted), ref(unsigned), ref(person), "oci://" + w.host + "/payments:1.0.0"})
	if len(got) != 4 {
		t.Fatalf("got %+v", got)
	}
	if s := got[0].Signature.Signature; got[0].Digest != accepted || s.Status != fleet.SignatureVerified || s.Source != "rule" || s.Signer != acmeSubject {
		t.Errorf("accepted: %+v", got[0])
	}
	if _, _, reason, _, _ := fleet.OfferingAcceptance(&fleet.ContractRevision{Provenance: got[0].Signature}); reason != "" {
		t.Errorf("the gate does not accept a rule-signed offering: %s", reason)
	}
	if s := got[1].Signature.Signature; s.Status != fleet.SignatureUnsigned {
		t.Errorf("unsigned: %+v", s)
	}
	if s := got[2].Signature.Signature; s.Status != fleet.SignatureUnverified || s.Reason == "" {
		t.Errorf("person: %+v", s)
	}
	if got[3].Signature != nil || !strings.Contains(got[3].Err, "pins no digest") {
		t.Errorf("no digest: %+v", got[3])
	}
}

// TestPublishersOfferingsListSigners: who signed an offering is listed
// with the verdict, classified, so the provision gate reads a binding a
// person signed (bindingByPerson) as the client does.
func TestPublishersOfferingsListSigners(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	ci := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	person := w.push("1.2.0", "", w.signer(sigtest.Token("dana@example.com", "https://accounts.google.com")))
	ref := func(d string) string { return "oci://" + w.host + "/payments@" + d }
	got := w.p.Offerings(t.Context(), []string{ref(ci), ref(person)})
	dana := fleet.VerifiedSigner{Subject: "dana@example.com", Issuer: "https://accounts.google.com", Class: "human"}
	if s := got[1].Signature.Signers; len(s) != 1 || s[0] != dana {
		t.Errorf("person signers: %+v", s)
	}
	if s := got[0].Signature.Signers; len(s) != 1 || s[0].Subject != acmeSubject || s[0].Class != "ci" {
		t.Errorf("rule signers: %+v", s)
	}
}

// TestPublishersOfferingsUnknownWhenUnread: a signature or a trusted root
// that cannot be read reads unknown, never refused.
func TestPublishersOfferingsUnknownWhenUnread(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	accepted := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	ref := func(d string) string { return "oci://" + w.host + "/payments@" + d }
	w.reg.referrersErr = errors.New("referrers down")
	if s := w.p.Offerings(t.Context(), []string{ref(accepted)})[0].Signature.Signature; s.Status != fleet.SignatureUnknown ||
		!strings.Contains(s.Reason, "referrers down") {
		t.Errorf("unreadable signature: %+v", s)
	}
	w.p.Root, w.p.tm, w.p.rootNext = func() (root.TrustedMaterial, error) { return nil, errors.New("tuf unreachable") }, nil, w.e.now
	if o := w.p.Offerings(t.Context(), []string{ref(accepted)})[0]; o.Digest != accepted || o.Signature.Signature.Status != fleet.SignatureUnknown ||
		!strings.Contains(o.Signature.Signature.Reason, "tuf unreachable") {
		t.Errorf("no root: %+v", o)
	}
}
