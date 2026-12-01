package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

func serve(t *testing.T) *issuer {
	t.Helper()
	i, err := newIssuer("carol@acme.example")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(i)
	t.Cleanup(srv.Close)
	i.url = srv.URL
	return i
}

// The login `pacto block publish` runs against the issuer is fresh and names
// the person, whom Pacto classes as a person.
func TestFreshLoginNamesThePerson(t *testing.T) {
	i := serve(t)
	tok, err := authn.FreshIDToken(t.Context(), authn.FreshConfig{IssuerURL: i.url, ClientID: "sigstore",
		Prompt: func(u string) {
			go func() {
				if res, err := http.Get(u); err == nil {
					_ = res.Body.Close()
				}
			}()
		}})
	if err != nil {
		t.Fatal(err)
	}
	sub, iss, err := signing.TokenIdentity(tok)
	if err != nil || sub != "carol@acme.example" || iss != i.url {
		t.Fatalf("%q %q %v", sub, iss, err)
	}
	if c, _ := delivery.ClassifySigner(delivery.PublisherIdentity{Subject: sub, Issuer: iss}, nil); c != delivery.ClassHuman {
		t.Fatalf("class %s", c)
	}
}

func TestIssuerRefusals(t *testing.T) {
	i := serve(t)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, want := range map[string]int{
		"/auth?redirect_uri=" + url.QueryEscape("http://evil.example/cb"): http.StatusBadRequest,
		"/nothing": http.StatusNotFound,
	} {
		res, err := noFollow.Get(i.url + path)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s: %v %v", path, res, err)
		}
		_ = res.Body.Close()
	}
	res, err := http.PostForm(i.url+"/token", url.Values{"code": {"unknown"}})
	if err != nil || res.StatusCode != http.StatusBadRequest {
		t.Fatalf("%v %v", res, err)
	}
	_ = res.Body.Close()
	if _, err := i.idToken("", "n", time.Now()); err == nil {
		t.Fatal("no client")
	}
}

func TestAuthorizeKeepsState(t *testing.T) {
	i := serve(t)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := noFollow.Get(i.url + "/auth?client_id=c&state=s1&nonce=n&redirect_uri=" + url.QueryEscape("http://127.0.0.1:9/callback"))
	if err != nil || res.StatusCode != http.StatusFound || !strings.Contains(res.Header.Get("Location"), "state=s1") {
		t.Fatalf("%v %v", res, err)
	}
	_ = res.Body.Close()
}
