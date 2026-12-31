// Command cloud does the live-cloud run's two chores outside the recipe's
// numbered steps, each the way a person does it:
//
//	cloud teardown STATE_DIR PLAN   run the recipe's own "## Tear down"
//	cloud tunnel create|delete HOST the recipe's manual Cloudflare step
//
// teardown reads the signed recipe the plan names (pacto block get REF
// --setup PROVIDER) and runs the bash fence under "## Tear down" with the
// plan's inputs as REGION, COMPARTMENT, BUCKET and DOMAIN. The Tear down
// finds what it deletes by name, so it runs even when the state folder is
// missing (a run that stopped early, or a state path that does not match):
// it first runs the plan's own sign-in step again, which writes the
// oci-login the Tear down reads. With no plan the run created nothing,
// since the plan is written before any step runs.
//
// tunnel create makes a remotely managed tunnel named after HOST's first
// label, routes HOST to the dashboard Service and adds the proxied CNAME,
// then writes the run token to $RUNNER_TEMP/tunnel/token (mode 600);
// delete removes the record and the tunnel. It reads CF_API_TOKEN,
// CF_ACCOUNT_ID and CF_ZONE_ID. API shapes: https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/get-started/create-remote-tunnel-api/
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	var err error
	switch {
	case len(os.Args) == 4 && os.Args[1] == "teardown":
		err = teardown(os.Args[2], os.Args[3])
	case len(os.Args) == 4 && os.Args[1] == "tunnel":
		err = tunnel(cloudflare{token: os.Getenv("CF_API_TOKEN"), base: "https://api.cloudflare.com/client/v4"}, os.Args[2], os.Args[3])
	default:
		err = errors.New("usage: cloud teardown STATE_DIR PLAN | cloud tunnel create|delete HOST")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// plan is what teardown reads of a bootstrap plan file.
type plan struct {
	Block, Digest, Provider string
	Inputs                  map[string]string
	Steps                   []struct {
		N       int
		Command string
	}
}

func teardown(state, planFile string) error {
	_, statErr := os.Stat(state)
	missing := errors.Is(statErr, os.ErrNotExist)
	raw, err := os.ReadFile(planFile)
	if errors.Is(err, os.ErrNotExist) && missing {
		fmt.Printf("nothing to tear down: neither %s nor the plan %s exists, so the run created nothing\n", state, planFile)
		return nil
	}
	if err != nil {
		return fmt.Errorf("the state folder exists but the plan does not: %w", err)
	}
	var p plan
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	env := append(os.Environ(), "REGION="+p.Inputs["region"], "COMPARTMENT="+p.Inputs["compartment"], "BUCKET="+p.Inputs["backupBucket"], "DOMAIN="+p.Inputs["domain"])
	if missing {
		fmt.Printf("%s does not exist: signing in again through the plan's own step, then sweeping by name\n", state)
		if err := signIn(p, env); err != nil {
			return err
		}
	}
	setup, err := exec.Command("pacto", "block", "get", p.Block+"@"+p.Digest, "--setup", p.Provider).Output()
	if err != nil {
		return fmt.Errorf("pacto block get %s@%s --setup %s: %w", p.Block, p.Digest, p.Provider, err)
	}
	script, err := tearDownSection(string(setup))
	if err != nil {
		return fmt.Errorf("the recipe %s@%s: %w", p.Block, p.Digest, err)
	}
	return bash(script, env)
}

// signIn runs the plan's steps that write the oci-login file the Oracle
// Tear down sources, as bootstrap --apply ran them; a provider whose CLI
// reads its token from the environment (hcloud) has none.
func signIn(p plan, env []string) error {
	for _, s := range p.Steps {
		if strings.Contains(s.Command, `> "$S/oci-login"`) {
			if err := bash(s.Command, env); err != nil {
				return fmt.Errorf("the plan's sign-in step %d: %w", s.N, err)
			}
		}
	}
	return nil
}

func bash(script string, env []string) error {
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", script)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = env
	return cmd.Run()
}

// tearDownSection is the first bash fence under a setup file's
// "## Tear down" heading.
func tearDownSection(md string) (string, error) {
	_, after, ok := strings.Cut(md, "\n## Tear down\n")
	if !ok {
		return "", errors.New("no Tear down section")
	}
	if next := strings.Index(after, "\n## "); next >= 0 {
		after = after[:next]
	}
	_, body, ok := strings.Cut(after, "\n```bash\n")
	if !ok {
		return "", errors.New("the Tear down section has no bash fence")
	}
	body, _, ok = strings.Cut(body, "\n```")
	if !ok || strings.TrimSpace(body) == "" {
		return "", errors.New("the Tear down section's bash fence is empty or open")
	}
	return body + "\n", nil
}

// cloudflare is the Cloudflare API with one token.
type cloudflare struct{ token, base string }

// call sends one request and decodes the envelope's result into out.
func (c cloudflare) call(method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	var env struct {
		Success bool            `json:"success"`
		Errors  json.RawMessage `json:"errors"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return fmt.Errorf("%s %s: %d, %w", method, path, resp.StatusCode, err)
	}
	if !env.Success {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, env.Errors)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(env.Result, out)
}

type idOnly struct {
	ID string `json:"id"`
}

func tunnel(c cloudflare, op, host string) error {
	account, zone := os.Getenv("CF_ACCOUNT_ID"), os.Getenv("CF_ZONE_ID")
	name, _, _ := strings.Cut(host, ".")
	switch op {
	case "create":
		var t struct {
			ID    string `json:"id"`
			Token string `json:"token"`
		}
		if err := c.call(http.MethodPost, "/accounts/"+account+"/cfd_tunnel", map[string]string{"name": name, "config_src": "cloudflare"}, &t); err != nil {
			return err
		}
		fmt.Println("::add-mask::" + t.Token)
		ingress := map[string]any{"config": map[string]any{"ingress": []map[string]string{
			{"hostname": host, "service": "http://pacto-dashboard.pacto-operator-system.svc:3000"}, {"service": "http_status:404"}}}}
		if err := c.call(http.MethodPut, "/accounts/"+account+"/cfd_tunnel/"+t.ID+"/configurations", ingress, nil); err != nil {
			return err
		}
		record := map[string]any{"type": "CNAME", "name": host, "content": t.ID + ".cfargotunnel.com", "proxied": true}
		if err := c.call(http.MethodPost, "/zones/"+zone+"/dns_records", record, nil); err != nil {
			return err
		}
		dir := filepath.Join(os.Getenv("RUNNER_TEMP"), "tunnel")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "token"), []byte(t.Token), 0o600)
	case "delete":
		var records, tunnels []idOnly
		if err := c.call(http.MethodGet, "/zones/"+zone+"/dns_records?name="+url.QueryEscape(host), nil, &records); err != nil {
			return err
		}
		for _, r := range records {
			if err := c.call(http.MethodDelete, "/zones/"+zone+"/dns_records/"+r.ID, nil, nil); err != nil {
				return err
			}
		}
		if err := c.call(http.MethodGet, "/accounts/"+account+"/cfd_tunnel?is_deleted=false&name="+url.QueryEscape(name), nil, &tunnels); err != nil {
			return err
		}
		for _, t := range tunnels {
			_ = c.call(http.MethodDelete, "/accounts/"+account+"/cfd_tunnel/"+t.ID+"/connections", nil, nil) // none open: nothing to close
			if err := c.call(http.MethodDelete, "/accounts/"+account+"/cfd_tunnel/"+t.ID, nil, nil); err != nil {
				return err
			}
		}
		return nil
	}
	return errors.New("usage: cloud tunnel create|delete HOST")
}
