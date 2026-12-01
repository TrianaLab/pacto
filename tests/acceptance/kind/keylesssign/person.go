package main

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
)

// sigstoreAudience is the audience Fulcio requires of a login's ID token: the
// client `pacto block publish` logs in with by default.
const sigstoreAudience = "sigstore"

// identityProvider is the run's OpenID Connect provider for one test person:
// the authorization code flow with PKCE a CLI's browser login runs, the
// person's password checked on every authorization (each one is a fresh
// login, so auth_time is always now). Only loopback redirects are allowed,
// as for a public CLI client. Fulcio issues a person's certificate only for
// an ID token verify accepts, so nobody on the runner gets one without the
// password.
type identityProvider struct {
	URL             string
	email, password string
	key             *ecdsa.PrivateKey
	verifier        *oidc.IDTokenVerifier

	mu    sync.Mutex
	codes map[string]grant
}

// grant is one authorization waiting for its code to be exchanged.
type grant struct {
	client, redirect, nonce, challenge string
	at                                 time.Time
}

func newIdentityProvider(email, password string) *identityProvider {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p := &identityProvider{email: email, password: password, key: key, codes: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /keys", p.keys)
	mux.HandleFunc("GET /auth", p.authorize)
	mux.HandleFunc("POST /token", p.token)
	p.URL = httptest.NewServer(mux).URL // ponytail: the process exit stops it
	p.verifier = oidc.NewVerifier(p.URL, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{key.Public()}},
		&oidc.Config{ClientID: sigstoreAudience, SupportedSigningAlgs: []string{string(jose.ES256)}})
	return p
}

// verify is what Fulcio checks of an interactive login's token: signed by
// this provider for the sigstore audience, unexpired, with a verified email.
func (p *identityProvider) verify(raw string) (string, string, error) {
	tok, err := p.verifier.Verify(context.Background(), raw)
	if err != nil {
		return "", "", err
	}
	var c struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if err := tok.Claims(&c); err != nil || c.Email == "" || !c.Verified {
		return "", "", errors.New("the token names no verified email")
	}
	return c.Email, tok.Issuer, nil
}

func (p *identityProvider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"issuer": p.URL, "authorization_endpoint": p.URL + "/auth", "token_endpoint": p.URL + "/token",
		"jwks_uri": p.URL + "/keys", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
		"id_token_signing_alg_values_supported": []string{string(jose.ES256)}, "code_challenge_methods_supported": []string{"S256"}})
}

func (p *identityProvider) keys(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: p.key.Public(), Algorithm: string(jose.ES256), Use: "sig", KeyID: "person"}}})
}

// authorize logs the person in with HTTP basic authentication and sends the
// browser back to the client's loopback listener with a code.
func (p *identityProvider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || redirect.Scheme != "http" || !loopback(redirect.Hostname()) || q.Get("response_type") != "code" ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		http.Error(w, "a code flow with PKCE to a loopback redirect is required", http.StatusBadRequest)
		return
	}
	user, pass, ok := r.BasicAuth()
	if !ok || subtle.ConstantTimeCompare([]byte(user), []byte(p.email)) != 1 || subtle.ConstantTimeCompare([]byte(pass), []byte(p.password)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="login"`)
		http.Error(w, "log in", http.StatusUnauthorized)
		return
	}
	code := nonce()
	p.mu.Lock()
	p.codes[code] = grant{client: q.Get("client_id"), redirect: redirect.String(), nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), at: time.Now()}
	p.mu.Unlock()
	back := redirect.Query()
	back.Set("code", code)
	back.Set("state", q.Get("state"))
	// The redirect goes back to a fixed loopback host on the client's port,
	// so no part of the request picks where the browser lands.
	port, err := strconv.Atoi(redirect.Port())
	if err != nil {
		http.Error(w, "the loopback redirect names no port", http.StatusBadRequest)
		return
	}
	host := "127.0.0.1"
	switch redirect.Hostname() {
	case "localhost":
		host = "localhost"
	case "::1":
		host = "[::1]"
	}
	http.Redirect(w, r, fmt.Sprintf("http://%s:%d/%s?%s", host, port, strings.TrimPrefix(redirect.EscapedPath(), "/"), back.Encode()), http.StatusFound)
}

// token exchanges a code, once, for the person's ID token.
func (p *identityProvider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	client := r.PostForm.Get("client_id")
	if u, _, ok := r.BasicAuth(); ok {
		client = u
	}
	p.mu.Lock()
	g, ok := p.codes[r.PostForm.Get("code")]
	delete(p.codes, r.PostForm.Get("code"))
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !ok || g.client != client || g.redirect != r.PostForm.Get("redirect_uri") || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	now := time.Now()
	claims, _ := json.Marshal(map[string]any{"iss": p.URL, "sub": p.email, "aud": client, "iat": now.Unix(), "exp": now.Add(10 * time.Minute).Unix(),
		"auth_time": g.at.Unix(), "nonce": g.nonce, "email": p.email, "email_verified": true})
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: p.key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "person"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jws, err := signer.Sign(claims)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	idToken, _ := jws.CompactSerialize()
	writeJSON(w, map[string]any{"access_token": nonce(), "token_type": "Bearer", "expires_in": 600, "id_token": idToken})
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func nonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
