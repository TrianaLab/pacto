package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
)

// asPerson runs argv as person (EMAIL:PASSWORD) of the identity provider
// the served env file names (OIDC_ISSUER, keylesssign -serve -person): the
// command's stdin, stdout and stderr pass through, and the first login
// address of that issuer it prints on either stream is opened as the
// person's browser would (basic auth, redirects followed), so the
// command's interactive Sigstore login completes. A person signs only
// through such a login: an ambient token is never a person. It answers the
// command's exit status; a login the provider refuses stops the command.
func asPerson(ctx context.Context, env, person string, argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	email, password, ok := strings.Cut(person, ":")
	if !ok || email == "" || password == "" || len(argv) == 0 {
		return 0, errors.New("usage: keylesssign -as EMAIL:PASSWORD -login FILE CMD [ARGS...]")
	}
	raw, err := os.ReadFile(env)
	if err != nil {
		return 0, err
	}
	issuer := servedVar(string(raw), "OIDC_ISSUER")
	if issuer == "" {
		return 0, fmt.Errorf("%s names no OIDC_ISSUER: serve with -person", env)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	w := &loginWatch{re: regexp.MustCompile(regexp.QuoteMeta(issuer) + `/auth\?\S+\s`), open: func(u string) {
		if err := openLogin(ctx, u, email, password); err != nil {
			cancel(err)
		}
	}}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, io.MultiWriter(stdout, w), io.MultiWriter(stderr, w)
	err = cmd.Run()
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return 0, cause
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// loginWatch reads what a command prints and opens the first whole login
// address re matches, once.
type loginWatch struct {
	re   *regexp.Regexp
	open func(string)

	mu     sync.Mutex
	buf    bytes.Buffer
	opened bool
}

func (w *loginWatch) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.opened {
		return len(p), nil
	}
	w.buf.Write(p)
	if m := w.re.Find(w.buf.Bytes()); m != nil {
		w.opened = true
		go w.open(strings.TrimSpace(string(m)))
	}
	return len(p), nil
}

// openLogin opens the login address u as the person's browser: basic auth,
// redirects followed (to the command's loopback listener), an answer below
// 400.
func openLogin(ctx context.Context, u, email, password string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(email, password)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("the person's login at %s: %w", u, err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("the person's login at %s: %s", u, resp.Status)
	}
	return nil
}

// servedVar is the value of name in a served env file (NAME=VALUE lines).
func servedVar(raw, name string) string {
	for _, l := range strings.Split(raw, "\n") {
		if v, ok := strings.CutPrefix(l, name+"="); ok {
			return v
		}
	}
	return ""
}
