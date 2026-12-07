package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/sigstore/sigstore-go/pkg/root"

	pactoauthn "github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

// The signature the kind scenario attaches is one the promoter's watch
// accepts under the rule derived from ghcr.io/acme, read back through the
// trusted root the command wrote, as the promoter reads it.
func TestRunSignsWhatTheDerivedRuleAccepts(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	reg := publish.NewClient(authn.DefaultKeychain, host)
	img, _ := random.Image(32, 1)
	d, err := reg.Write(t.Context(), host+"/apps/payments", img)
	if err != nil {
		t.Fatal(err)
	}
	const repo = "https://github.com/acme/payments"
	rootFile := filepath.Join(t.TempDir(), "trusted_root.json")
	if err := run(t.Context(), testutil.New(t), rootFile, host, repo+"/.github/workflows/release.yml@refs/heads/main",
		"https://token.actions.githubusercontent.com", repo, "refs/heads/main", false, "", []string{"apps/payments@" + d}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(rootFile)
	tr, err := root.NewTrustedRootFromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	rule, _ := delivery.DeriveRule("ghcr.io/acme", "main")
	v, _, _ := publish.CheckPublisher(t.Context(), reg, tr, false, host+"/apps/payments", d, delivery.ServiceRef{Name: "payments"}, repo,
		[]delivery.PublisherRule{rule}, delivery.PublisherSourceRule, nil, nil)
	if v.Verdict != delivery.VerdictAccepted || v.Source != delivery.PublisherSourceRule {
		t.Fatalf("verdict %+v", v)
	}
	if err := run(t.Context(), testutil.New(t), rootFile, host, "s", "i", repo, "r", false, "", []string{"no-digest"}); err == nil {
		t.Error("a ref with no digest signed")
	}
	if err := run(t.Context(), testutil.New(t), "", host, "s", "i", repo, "r", false, "", nil); err == nil {
		t.Error("no root file and no refs ran")
	}
}

// A person's certificate comes only from the person's login: the CLI's own
// fresh browser login (prompt=login, max_age=0, PKCE, auth_time) against the
// run's identity provider, logged in with the password, signs a digest that
// verifies as that email from that issuer under the served root. A wrong
// password gets no code, and a token the provider did not sign gets no
// certificate.
func TestServedPersonSignsOnlyAfterALogin(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	reg := publish.NewClient(authn.DefaultKeychain, host)
	img, _ := random.Image(32, 1)
	d, err := reg.Write(t.Context(), host+"/acme/offerings/redis-cache", img)
	if err != nil {
		t.Fatal(err)
	}
	const email, password = "carol@example.com", "password"
	env, rootFile := filepath.Join(t.TempDir(), "sigstore.env"), filepath.Join(t.TempDir(), "trusted_root.json")
	ss := testutil.New(t)
	idp := newIdentityProvider(email, password)
	ss.Person = idp.verify
	if err := serve(env, rootFile, email+":"+password); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(env); !strings.Contains(string(raw), "OIDC_ISSUER=http://127.0.0.1:") {
		t.Fatalf("the served URLs: %s", raw)
	}
	if err := serve(env, rootFile, "no-password"); err == nil {
		t.Error("a person without a password was served")
	}

	login := func(pass string) (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		return pactoauthn.FreshIDToken(ctx, pactoauthn.FreshConfig{IssuerURL: idp.URL, ClientID: sigstoreAudience, ExtraScopes: []string{"email"},
			Prompt: func(u string) {
				if !strings.Contains(u, "prompt=login") || !strings.Contains(u, "max_age=0") {
					t.Errorf("the login is not forced: %s", u)
				}
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
				req.SetBasicAuth(email, pass)
				if resp, err := http.DefaultClient.Do(req); err == nil {
					_ = resp.Body.Close()
					if resp.StatusCode != http.StatusOK {
						cancel() // refused: no code ever reaches the listener
					}
				}
			}})
	}
	if _, err := login("wrong"); err == nil {
		t.Fatal("a wrong password logged in")
	}
	tok, err := login(password)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(tok string) error {
		s, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) { return tok, nil }, ss.Root)
		if err != nil {
			return err
		}
		return publish.SignDigest(t.Context(), reg, s, host+"/acme/offerings/redis-cache", d)
	}
	if err := sign(testutil.Token(email, idp.URL)); err == nil {
		t.Fatal("a token the provider never signed got a person's certificate")
	}
	if err := sign(tok); err != nil {
		t.Fatal(err)
	}
	pol := signing.Policy{Identity: email, Issuer: idp.URL, Root: ss.Root}
	if err := publish.VerifyDigest(t.Context(), reg, publish.PolicyVerifier(pol), host+"/acme/offerings/redis-cache", d); err != nil {
		t.Fatalf("the person's signature does not verify: %v", err)
	}
	if id := delivery.Classified(delivery.PublisherIdentity{Subject: email, Issuer: idp.URL}, nil); id.Class != delivery.ClassHuman {
		t.Errorf("the login reads as %s (%s), not a person", id.Class, id.ClassifiedBy)
	}
}

// TestServeWithoutAPersonWritesRootAndURLs: -serve without -person names the
// private Sigstore a person's pacto command signs against with any token.
func TestServeWithoutAPersonWritesRootAndURLs(t *testing.T) {
	dir := t.TempDir()
	rootFile, env := filepath.Join(dir, "root.json"), filepath.Join(dir, "sigstore.env")
	if err := serve(env, rootFile, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(env)
	if !strings.HasPrefix(string(got), "FULCIO_URL=http://") || !strings.Contains(string(got), "\nTSA_URL=http://") || strings.Contains(string(got), "OIDC_ISSUER") {
		t.Fatalf("%q", got)
	}
	if raw, _ := os.ReadFile(rootFile); len(raw) == 0 {
		t.Fatal("the trusted root was not written")
	}
	if serve(env, "", "") == nil {
		t.Fatal("serve without -root wrote nothing and said nothing")
	}
}
