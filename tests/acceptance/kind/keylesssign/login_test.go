package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pactoauthn "github.com/trianalab/pacto/v5/internal/authn"
)

// TestMain runs the test binary as a CLI that logs a person in when
// KEYLESSSIGN_LOGIN_ISSUER is set: it prints the login address on stderr,
// as pacto block publish does, and the subject it logged in on stdout.
func TestMain(m *testing.M) {
	if issuer := os.Getenv("KEYLESSSIGN_LOGIN_ISSUER"); issuer != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		tok, err := pactoauthn.FreshIDToken(ctx, pactoauthn.FreshConfig{IssuerURL: issuer, ClientID: sigstoreAudience, ExtraScopes: []string{"email"},
			Prompt: func(u string) { fmt.Fprintf(os.Stderr, "open %s to log in\n", u) }})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		fmt.Println(strings.Count(tok, ".") == 2)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// The person's login completes only through -as: the command's own login
// address is opened with the person's password, the command's output and
// status pass through, a wrong password stops the command, and a served
// file with no identity provider is refused.
func TestAsPersonOpensTheCommandsLogin(t *testing.T) {
	const email, password = "alice@acme.test", "alice-password"
	idp := newIdentityProvider(email, password)
	dir := t.TempDir()
	env := filepath.Join(dir, "sigstore.env")
	if err := os.WriteFile(env, []byte("FULCIO_URL=http://f\nOIDC_ISSUER="+idp.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KEYLESSSIGN_LOGIN_ISSUER", idp.URL)
	self := []string{os.Args[0], "-test.run=^$"}
	run := func(person string) (int, string, string, error) {
		var out, errOut bytes.Buffer
		code, err := asPerson(t.Context(), env, person, self, strings.NewReader(""), &out, &errOut)
		return code, out.String(), errOut.String(), err
	}
	code, out, errOut, err := run(email + ":" + password)
	if err != nil || code != 0 || out != "true\n" || !strings.Contains(errOut, idp.URL+"/auth?") {
		t.Fatalf("the person's login: %d %q %q %v", code, out, errOut, err)
	}
	if _, _, _, err := run(email + ":wrong"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("a wrong password logged in: %v", err)
	}
	t.Setenv("KEYLESSSIGN_LOGIN_ISSUER", "http://127.0.0.1:1")
	if code, _, _, err := run(email + ":" + password); err != nil || code != 3 {
		t.Fatalf("the command's status: %d %v", code, err)
	}
	if err := os.WriteFile(env, []byte("FULCIO_URL=http://f\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := run(email + ":" + password); err == nil || !strings.Contains(err.Error(), "OIDC_ISSUER") {
		t.Fatalf("no identity provider: %v", err)
	}
	if _, _, _, err := run("no-password"); err == nil {
		t.Fatal("a person without a password ran")
	}
}
