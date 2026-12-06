// Command personlogin plays a person's interactive Sigstore login, so a kind
// scenario runs `pacto block publish` as a person (the only signer that
// writes an accepted record) without a browser or the network.
//
//	personlogin -root FILE -env FILE -email EMAIL
//
// It starts a private Sigstore (pkg/signing/testutil: a Fulcio API and a
// timestamp authority) and an OpenID Connect issuer on the loopback whose
// authorization endpoint logs EMAIL in at once: opening the address the CLI
// prints (curl -L) sends the code straight back to the CLI's listener, and
// the ID token carries a fresh auth_time. It writes the Sigstore's
// trusted_root.json to FILE and, to the -env file, ISSUER, FULCIO and TSA,
// the values of --oidc-issuer-url, --fulcio-url and --timestamp-url. It
// serves until it is killed.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

// tb is the testing.TB testutil.New asks for, outside a test: a fatal error
// ends the command, and the servers it starts stop when the command exits.
type tb struct{ testing.TB }

func (tb) Helper()                      {}
func (tb) Cleanup(func())               {} // ponytail: the process exit stops the servers
func (tb) Fatal(args ...any)            { log.Fatal(args...) }
func (tb) Fatalf(f string, args ...any) { log.Fatalf(f, args...) }

func main() {
	root := flag.String("root", "", "where to write the private Sigstore's trusted_root.json")
	env := flag.String("env", "", "where to write ISSUER, FULCIO and TSA")
	email := flag.String("email", "", "the person who logs in")
	flag.Parse()
	if *root == "" || *env == "" || *email == "" {
		log.Fatal("usage: personlogin -root FILE -env FILE -email EMAIL")
	}
	ss := testutil.New(tb{})
	issuer, err := newIssuer(*email)
	if err != nil {
		log.Fatal(err)
	}
	srv := httptest.NewServer(issuer)
	issuer.url = srv.URL
	if err := os.WriteFile(*root, ss.RootJSON, 0o600); err != nil {
		log.Fatal(err)
	}
	vars := fmt.Sprintf("ISSUER=%s\nFULCIO=%s\nTSA=%s\n", srv.URL, ss.Fulcio, ss.TSA)
	if err := os.WriteFile(*env, []byte(vars), 0o600); err != nil {
		log.Fatal(err)
	}
	select {}
}

// issuer is an OpenID Connect provider that logs email in at every
// authorization request.
type issuer struct {
	url, email string
	signer     jose.Signer
	jwks       jose.JSONWebKeySet
	mu         sync.Mutex
	nonces     map[string]string // code -> nonce
	clients    map[string]string // code -> client
}

func newIssuer(email string) (*issuer, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
	if err != nil {
		return nil, err
	}
	return &issuer{email: email, signer: signer, nonces: map[string]string{}, clients: map[string]string{},
		jwks: jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}}}, nil
}

func (i *issuer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		writeJSON(w, map[string]any{"issuer": i.url, "authorization_endpoint": i.url + "/auth", "token_endpoint": i.url + "/token",
			"jwks_uri": i.url + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	case "/keys":
		writeJSON(w, i.jwks)
	case "/auth":
		i.authorize(w, r)
	case "/token":
		i.token(w, r)
	default:
		http.NotFound(w, r)
	}
}

// authorize logs the person in at once and sends the code to redirect_uri.
func (i *issuer) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || back.Hostname() != "127.0.0.1" {
		http.Error(w, "redirect_uri must be a loopback address", http.StatusBadRequest)
		return
	}
	code := rand.Text()
	i.mu.Lock()
	i.nonces[code], i.clients[code] = q.Get("nonce"), q.Get("client_id")
	i.mu.Unlock()
	v := back.Query()
	v.Set("code", code)
	v.Set("state", q.Get("state"))
	back.RawQuery = v.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

// token exchanges a code for an ID token naming the person, logged in now.
func (i *issuer) token(w http.ResponseWriter, r *http.Request) {
	code := r.PostFormValue("code")
	i.mu.Lock()
	nonce, ok := i.nonces[code]
	client := i.clients[code]
	delete(i.nonces, code)
	i.mu.Unlock()
	if !ok {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	idToken, err := i.idToken(client, nonce, time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"access_token": rand.Text(), "token_type": "Bearer", "expires_in": 300, "id_token": idToken})
}

func (i *issuer) idToken(client, nonce string, now time.Time) (string, error) {
	if client == "" {
		return "", errors.New("no client_id")
	}
	claims := map[string]any{"iss": i.url, "sub": i.email, "email": i.email, "email_verified": true, "aud": client,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "auth_time": now.Unix(), "nonce": nonce}
	return jwt.Signed(i.signer).Claims(claims).Serialize()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
