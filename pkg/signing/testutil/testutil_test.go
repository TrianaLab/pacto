package testutil

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// TestLeafCertSAN: a URL subject gets the URI SAN Fulcio issues for a GitHub
// workflow, any other subject an email SAN.
func TestLeafCertSAN(t *testing.T) {
	root, rootKey, err := ca.GenerateRootCa()
	must(t, err)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	workflow := "https://github.com/acme/payments/.github/workflows/release.yml@refs/heads/main"
	uri, err := leafCert(time.Now(), workflow, "https://token.actions.githubusercontent.com", "", "", "", sourceIDs{}, key.Public(), root, rootKey)
	must(t, err)
	if len(uri.URIs) != 1 || uri.URIs[0].String() != workflow || len(uri.EmailAddresses) != 0 {
		t.Errorf("URI SAN: %v %v", uri.URIs, uri.EmailAddresses)
	}
	email, err := leafCert(time.Now(), "ci@acme.example", "https://idp.example", "", "", "", sourceIDs{}, key.Public(), root, rootKey)
	must(t, err)
	if len(email.EmailAddresses) != 1 || len(email.URIs) != 0 {
		t.Errorf("email SAN: %v %v", email.URIs, email.EmailAddresses)
	}
}

// TestCITokenGitHubClaims: a GitHub token carries repository in owner/repo
// form and job_workflow_ref; the fake Fulcio attests the repository URL.
func TestCITokenGitHubClaims(t *testing.T) {
	sub := "https://github.com/TrianaLab/pacto-actions/.github/workflows/ci.yml@0123"
	for _, repo := range []string{"acme/payments", "https://github.com/acme/payments"} {
		var claims map[string]string
		raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(CIToken(sub, githubIssuer, repo, "refs/heads/main"), ".")[1])
		must(t, json.Unmarshal(raw, &claims))
		if claims["repository"] != "acme/payments" || claims["job_workflow_ref"] != "TrianaLab/pacto-actions/.github/workflows/ci.yml@0123" {
			t.Errorf("%s: claims %v", repo, claims)
		}
		if got := sourceRepository(githubIssuer, claims["repository"]); got != "https://github.com/acme/payments" {
			t.Errorf("source repository %q", got)
		}
	}
	if got := sourceRepository("https://gitlab.example", "https://gitlab.example/acme/x"); got != "https://gitlab.example/acme/x" {
		t.Errorf("GitLab source repository %q", got)
	}
}

// TestPersonVerifiesLogins: with Person set, a person's token gets a
// certificate only when Person verifies it, for the email Person names; a CI
// workload's token is issued as before.
func TestPersonVerifiesLogins(t *testing.T) {
	s := New(t)
	good := TokenWith(map[string]string{"email": "carol@example.com"})
	s.Person = func(tok string) (string, string, error) {
		if tok != good {
			return "", "", errors.New("not a login")
		}
		return "carol@example.com", "https://idp.example", nil
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := cryptoutils.MarshalPublicKeyToPEM(key.Public())
	body, _ := json.Marshal(map[string]any{"publicKeyRequest": map[string]any{"publicKey": map[string]string{"content": string(pub)}}})
	issue := func(tok string) (*x509.Certificate, int) {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, s.Fulcio, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		must(t, err)
		defer func() { _ = resp.Body.Close() }()
		var out struct {
			Sct struct {
				Chain struct{ Certificates []string } `json:"chain"`
			} `json:"signedCertificateEmbeddedSct"`
		}
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&out) != nil || len(out.Sct.Chain.Certificates) == 0 {
			return nil, resp.StatusCode
		}
		b, _ := pem.Decode([]byte(out.Sct.Chain.Certificates[0]))
		c, err := x509.ParseCertificate(b.Bytes)
		must(t, err)
		return c, resp.StatusCode
	}
	if _, code := issue(Token("carol@example.com", "https://idp.example")); code != http.StatusUnauthorized {
		t.Errorf("an unverified person's token: %d, want 401", code)
	}
	if c, _ := issue(good); c == nil || len(c.EmailAddresses) != 1 || c.EmailAddresses[0] != "carol@example.com" {
		t.Errorf("a verified login: %v", c)
	}
	workflow := "https://github.com/acme/payments/.github/workflows/release.yml@refs/heads/main"
	if c, _ := issue(CIToken(workflow, githubIssuer, "acme/payments", "refs/heads/main")); c == nil || len(c.URIs) != 1 || c.URIs[0].String() != workflow {
		t.Errorf("a CI token: %v", c)
	}
}

// TestTimestampAuthorityOutlivesAScenario: a Sigstore a kind scenario keeps
// running (keylesssign -serve) still dates signatures an hour on.
func TestTimestampAuthorityOutlivesAScenario(t *testing.T) {
	tsa, ok := New(t).Root.TimestampingAuthorities()[0].(*root.SigstoreTimestampingAuthority)
	if !ok || time.Until(tsa.Leaf.NotAfter) < time.Hour {
		t.Fatalf("the timestamp authority's certificate expires too soon: %+v", tsa)
	}
}

// TestSignsHoursIntoItsLife: a Sigstore a local eval run keeps serving
// (keylesssign -serve, about four hours) still issues, dates and verifies a
// signature three hours after it started: sigstore-go's test intermediates
// expire after two.
func TestSignsHoursIntoItsLife(t *testing.T) {
	s := New(t)
	start := time.Now()
	s.Advance(3 * time.Hour)
	tok := Token("ci@acme.example", "https://issuer.example")
	signer, err := signing.Keyless(s.Fulcio, s.TSA, "", func(context.Context) (string, error) { return tok, nil }, s.Root)
	must(t, err)
	b, err := signer.Sign(t.Context(), "application/vnd.in-toto+json", []byte(`{"_type":"https://in-toto.io/Statement/v1"}`))
	must(t, err)
	tr, err := root.NewTrustedRootFromJSON(s.RootJSON)
	must(t, err)
	who, at, err := signing.VerifyKeyless(b, tr)
	must(t, err)
	if who.Subject != "ci@acme.example" || at.Before(start.Add(3*time.Hour).Truncate(time.Second)) { // the TSA dates to the second
		t.Errorf("signed by %+v at %v, want ci@acme.example three hours after %v", who, at, start)
	}
	short := NewWithLifetime(t, time.Hour)
	short.Advance(3 * time.Hour)
	signer, err = signing.Keyless(short.Fulcio, short.TSA, "", func(context.Context) (string, error) { return tok, nil }, short.Root)
	must(t, err)
	if _, err := signer.Sign(t.Context(), "application/vnd.in-toto+json", []byte(`{}`)); err == nil {
		t.Error("a Sigstore signed past its lifetime")
	}
}
