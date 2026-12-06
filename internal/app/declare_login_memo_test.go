package app

import (
	"context"
	"errors"
	"testing"
)

// TestLoginMemoAsksOnce: under WithLoginMemo the Sigstore login runs until
// it first succeeds, and every later signer of the command reuses its
// token; with no memo each signer logs in again.
func TestLoginMemoAsksOnce(t *testing.T) {
	noAmbient(t)
	o := sigstoreRoot(t)
	tok, calls := personToken("ana@acme.com"), 0
	fail := true
	o.Login = func(context.Context) (string, error) {
		calls++
		if fail {
			fail = false
			return "", errors.New("the browser closed")
		}
		return tok, nil
	}
	svc := &Service{}
	ctx := WithLoginMemo(t.Context())
	if _, err := svc.loginDeclareSigner(ctx, o); err == nil {
		t.Fatal("a failed login signed")
	}
	for range 2 {
		if c, err := svc.loginDeclareSigner(ctx, o); err != nil || c.Source != signerLogin {
			t.Fatalf("%+v %v", c, err)
		}
	}
	if calls != 2 {
		t.Fatalf("the login ran %d times, want 2: once failed, once kept", calls)
	}
	if _, err := svc.loginDeclareSigner(t.Context(), o); err != nil || calls != 3 {
		t.Fatalf("with no memo: %v, %d logins", err, calls)
	}
}
