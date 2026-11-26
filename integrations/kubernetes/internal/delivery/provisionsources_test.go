/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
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

// TestEvidenceProvisionedReadsTheTargets: the reports come from the
// Evidence Server's targets projection; a server that reads in part says
// why.
func TestEvidenceProvisionedReadsTheTargets(t *testing.T) {
	body := evidenceingest.TargetsResponse{SchemaVersion: evidenceingest.TargetsSchemaVersionExtensions, Targets: []evidenceingest.TargetDTO{},
		Health:       evidenceingest.SourceHealth{Status: evidenceingest.HealthReady},
		Provisioning: []evidenceingest.ProvisioningDTO{{Subject: "s", Service: "invoices", ContractRef: "oci://r/invoices@" + c1, Producer: "crossplane-adapter", Kind: "dependency", Name: "xpostgresql"}}}
	status, raw := http.StatusOK, []byte(nil)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != evidenceingest.TargetsPath {
			http.NotFound(rw, r)
			return
		}
		rw.WriteHeader(status)
		_, _ = rw.Write(raw)
	}))
	defer srv.Close()
	read := EvidenceProvisioned(srv.URL+"/", srv.Client())
	raw, _ = json.Marshal(body)
	if raws, why := read(t.Context()); len(raws) != 1 || raws[0].Service != "invoices" || !raws[0].Verified || why != "" {
		t.Fatalf("complete: %+v %q", raws, why)
	}
	body.Truncated = true
	raw, _ = json.Marshal(body)
	if raws, why := read(t.Context()); len(raws) != 1 || !strings.Contains(why, "truncated") {
		t.Fatalf("partial: %+v %q", raws, why)
	}
}

// TestEvidenceProvisionedUnreadable: a server that cannot be read or
// answers garbage reads nothing, with why.
func TestEvidenceProvisionedUnreadable(t *testing.T) {
	status, raw := http.StatusOK, []byte("{")
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(status)
		_, _ = rw.Write(raw)
	}))
	defer srv.Close()
	read := EvidenceProvisioned(srv.URL, srv.Client())
	if raws, why := read(t.Context()); raws != nil || !strings.Contains(why, "cannot read") {
		t.Fatalf("garbage: %+v %q", raws, why)
	}
	status = http.StatusServiceUnavailable
	if raws, why := read(t.Context()); raws != nil || !strings.Contains(why, "status 503") {
		t.Fatalf("unavailable: %+v %q", raws, why)
	}
	if raws, why := EvidenceProvisioned("http://127.0.0.1:0", srv.Client())(t.Context()); raws != nil || !strings.Contains(why, "could not be read") {
		t.Fatalf("unreachable: %+v %q", raws, why)
	}
	if raws, why := EvidenceProvisioned("::", srv.Client())(t.Context()); raws != nil || why == "" {
		t.Fatalf("bad url: %+v %q", raws, why)
	}
}
