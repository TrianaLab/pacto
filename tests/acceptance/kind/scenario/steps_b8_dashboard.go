package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// dashSessionStep signs a token in to a dashboard the way its sign-in page
// does (lib.sh dash_token_login): POST URL/auth/token with the dashboard's
// own Origin, and {"link": true} as the NOTES sign-in link posts. Saves the
// session cookie's value.
//
//	dashSession: {url: "http://127.0.0.1:${PORT}", token: "${TOKEN}", link: true}
//	save: SESSION
type dashSessionStep struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
	Link  bool   `yaml:"link,omitempty"`
}

func init() { register("dashSession", func() Typed { return &dashSessionStep{} }) }

func (d *dashSessionStep) Validate() []error {
	if d.URL == "" || d.Token == "" {
		return []error{errors.New("dashSession needs the dashboard's url and a token")}
	}
	return nil
}

func (d *dashSessionStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{d.URL, d.Token})
	if err != nil {
		return err
	}
	body := map[string]any{"token": f[1]}
	if d.Link {
		body["link"] = true
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f[0]+"/auth/token", strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	req.Header.Set("Origin", f[0])
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.http.Do(req)
	if err != nil {
		return fail("the token signs in to %s", err.Error(), f[0])
	}
	defer func() { _ = resp.Body.Close() }()
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-pacto-session" && c.Value != "" {
			return r.save(s, a.Save, Result{Stdout: c.Value})
		}
	}
	answer, _ := io.ReadAll(resp.Body)
	return fail("the token signs in to %s", fmt.Sprintf("HTTP %d %s", resp.StatusCode, answer), f[0])
}
