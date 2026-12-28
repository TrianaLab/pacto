package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The typed steps of the composable blocks scenario (#452): an issuer's
// JWKS reachable from the stack's cluster, OTLP signals sent under a
// workload identity, a tenant's view of Tempo, Loki or Mimir and a Grafana
// sign-in through the identity provider.

// jwksReachableStep proves, before any export, that the issuer of a
// cluster's ServiceAccount tokens answers its discovery document and a JWKS
// with at least one key from a pod of the stack's cluster: what the
// ingest's token validation reads. It proves reachability; whether the
// ingest trusts the issuer's certificate is the stack's IngestTrusted
// condition.
//
//	jwksReachable: {issuer: https://member-control-plane:6443, namespace: team-a, image: IMG}
type jwksReachableStep struct {
	Issuer    string `yaml:"issuer"`
	Namespace string `yaml:"namespace"`
	Image     string `yaml:"image"`
	Cluster   string `yaml:"cluster,omitempty"`
}

// otlpSendStep sends one trace (and, with Log and Metric, one log line and
// one metric) with telemetrygen from a pod in Namespace of Cluster to
// Endpoint, each carrying the attribute e2e.id=TraceID (the log line's body
// is "e2e TraceID"), so a tenant query finds exactly this run's signals.
// With ServiceAccount the pod sends that account's token, minted with the
// endpoint's host as its audience, as a bearer: the token a projected
// volume gives the account's pods. Address pins the endpoint's host to an
// IP (the shared gateway's), and Headers are sent as they are (a client
// that sets its own X-Scope-OrgID). An http:// endpoint is plain text; an
// https:// one is TLS that skips verifying the certificate, which the
// route's certificate check proves elsewhere. Its result is telemetrygen's
// output; with no expect the step needs every export to succeed.
//
//	otlpSend: {namespace: payments, endpoint: "http://checkout-collector:4317", traceID: "${RUN}-member", log: true, metric: true, image: IMG}
type otlpSendStep struct {
	Cluster        string            `yaml:"cluster,omitempty"`
	Namespace      string            `yaml:"namespace"`
	ServiceAccount string            `yaml:"serviceAccount,omitempty"`
	Endpoint       string            `yaml:"endpoint"`
	TraceID        string            `yaml:"traceID"`
	Log            bool              `yaml:"log,omitempty"`
	Metric         bool              `yaml:"metric,omitempty"`
	Image          string            `yaml:"image"`
	Address        string            `yaml:"address,omitempty"`
	Headers        map[string]string `yaml:"headers,omitempty"`
}

// tenantQueryStep asks one backend of a stack, at URL (a port-forward to
// its query Service), for the signals carrying e2e.id=TraceID as Tenant
// (the X-Scope-OrgID header the ingest sets): Expect found needs at least
// one, absent needs a successful answer with none. Tempo is asked by
// TraceQL, Loki for a line holding the id and Mimir for a series labelled
// e2e_id.
//
//	tenantQuery: {backend: tempo, url: "http://127.0.0.1:5891", tenant: payments.checkout, traceID: "${RUN}", expect: found}
type tenantQueryStep struct {
	Backend string `yaml:"backend"`
	URL     string `yaml:"url"`
	Tenant  string `yaml:"tenant"`
	TraceID string `yaml:"traceID"`
	Expect  string `yaml:"expect"`
}

// grafanaLoginStep opens https://Host/ as a browser would and compares the
// final status with Expect. With no User it follows no redirect, so an
// anonymous visit reads the redirect to the identity provider (302). With
// User it follows every redirect, signs in on the identity provider's
// password form with User and Password and reads where it lands: 200 for a
// user the login admits, 403 for one it does not. Resolve maps a host:port
// to the address dialled instead (a port-forward to the gateway or the
// identity provider) and CA is the PEM file TLS trusts. Then GETs each
// path on Host in the signed-in session, as the person's browser would, and
// checks the body holds every contains and no notContains (a Grafana
// organisation's data sources, its dashboards).
//
//	grafanaLogin: {host: grafana.obs.apps.e2e.test, user: obs@acme.test, password: P, expect: 200, ca: "${KEYS}/e2e-ca.crt",
//	               resolve: {"grafana.obs.apps.e2e.test:443": "127.0.0.1:5893"},
//	               then: [{path: "/api/frontend/settings?orgId=2", contains: [payments.checkout], notContains: [payments.refunds]}]}
type grafanaLoginStep struct {
	Host     string            `yaml:"host"`
	User     string            `yaml:"user,omitempty"`
	Password string            `yaml:"password,omitempty"`
	Expect   int               `yaml:"expect"`
	Resolve  map[string]string `yaml:"resolve,omitempty"`
	CA       string            `yaml:"ca,omitempty"`
	Then     []grafanaGet      `yaml:"then,omitempty"`
}

// grafanaGet is one page a signed-in grafanaLogin reads.
type grafanaGet struct {
	Path        string   `yaml:"path"`
	Contains    []string `yaml:"contains,omitempty"`
	NotContains []string `yaml:"notContains,omitempty"`
}

func init() {
	register("jwksReachable", func() Typed { return &jwksReachableStep{} })
	register("otlpSend", func() Typed { return &otlpSendStep{} })
	register("tenantQuery", func() Typed { return &tenantQueryStep{} })
	register("grafanaLogin", func() Typed { return &grafanaLoginStep{} })
}

// literal reports whether v is set and holds no reference, so a check of
// its value is meaningful before the run expands it.
func literal(v string) bool { return v != "" && !strings.Contains(v, "${") }

// need names each empty field of a step.
func need(kind string, fields ...[2]string) []error {
	var errs []error
	for _, f := range fields {
		if f[1] == "" {
			errs = append(errs, fmt.Errorf("%s needs %s", kind, f[0]))
		}
	}
	return errs
}

func (j *jwksReachableStep) Validate() []error {
	errs := need("jwksReachable", [2]string{"issuer", j.Issuer}, [2]string{"namespace", j.Namespace}, [2]string{"image", j.Image})
	if literal(j.Issuer) && !strings.HasPrefix(j.Issuer, "https://") {
		errs = append(errs, fmt.Errorf("jwksReachable issuer %q is an https:// address", j.Issuer))
	}
	return errs
}

func (o *otlpSendStep) Validate() []error {
	errs := need("otlpSend", [2]string{"namespace", o.Namespace}, [2]string{"endpoint", o.Endpoint}, [2]string{"traceID", o.TraceID}, [2]string{"image", o.Image})
	if literal(o.Endpoint) {
		if _, _, err := otlpTarget(o.Endpoint); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (q *tenantQueryStep) Validate() []error {
	errs := need("tenantQuery", [2]string{"url", q.URL}, [2]string{"tenant", q.Tenant}, [2]string{"traceID", q.TraceID})
	if !strings.Contains(q.Backend, "${") && !slices.Contains([]string{"tempo", "loki", "mimir"}, q.Backend) {
		errs = append(errs, fmt.Errorf("tenantQuery backend %q is tempo, loki or mimir", q.Backend))
	}
	if !strings.Contains(q.Expect, "${") && q.Expect != "found" && q.Expect != "absent" {
		errs = append(errs, fmt.Errorf("tenantQuery expect %q is found or absent", q.Expect))
	}
	return errs
}

func (g *grafanaLoginStep) Validate() []error {
	errs := need("grafanaLogin", [2]string{"host", g.Host})
	if g.Expect < 100 || g.Expect > 599 {
		errs = append(errs, fmt.Errorf("grafanaLogin expect %d is an HTTP status", g.Expect))
	}
	if g.Password != "" && g.User == "" {
		errs = append(errs, errors.New("grafanaLogin password needs user"))
	}
	for _, t := range g.Then {
		if !strings.HasPrefix(t.Path, "/") {
			errs = append(errs, fmt.Errorf("grafanaLogin then path %q starts with /", t.Path))
		}
	}
	return errs
}

// podRun runs image once in a pod of namespace on cluster, removed after,
// with args after --; overrides is the pod's --overrides JSON, or "".
func (r *Runner) podRun(ctx context.Context, s *scope, cluster, namespace, name, image, overrides string, args ...string) Result {
	argv := []string{"-n", namespace, "run", fmt.Sprintf("%s-%d", name, r.now().UnixNano()%1_000_000), "--rm", "-i", "--restart=Never", "--quiet", "--image=" + image}
	if overrides != "" {
		argv = append(argv, "--overrides="+overrides)
	}
	return r.kubectl(ctx, s, cluster, "", append(append(argv, "--"), args...)...)
}

// jsonIn decodes the JSON object in out: kubectl run -i may print an attach
// warning before the pod's output.
func jsonIn(out string, v any) error {
	i, j := strings.Index(out, "{"), strings.LastIndex(out, "}")
	if i < 0 || j < i {
		return errors.New("no JSON object")
	}
	return json.Unmarshal([]byte(out[i:j+1]), v)
}

func (j *jwksReachableStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{j.Issuer, j.Namespace, j.Image, orDefault(j.Cluster, a.Cluster)})
	if err != nil {
		return err
	}
	issuer := strings.TrimSuffix(f[0], "/")
	curl := func(u string) Result {
		return r.podRun(ctx, s, f[3], f[1], "jwks", f[2], "", "curl", "-fsSk", "--max-time", "10", u)
	}
	res := curl(issuer + "/.well-known/openid-configuration")
	var doc struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if !res.ok() || jsonIn(res.Stdout, &doc) != nil || doc.JWKSURI == "" {
		return fail("the issuer %s answers its discovery document from %s", res.combined(), issuer, f[1])
	}
	if doc.Issuer != issuer {
		return fail("the discovery document of %s names it as its issuer", doc.Issuer, issuer)
	}
	res = curl(doc.JWKSURI)
	var keys struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if !res.ok() || jsonIn(res.Stdout, &keys) != nil || len(keys.Keys) == 0 {
		return fail("the issuer %s serves a JWKS with a key at %s", res.combined(), issuer, doc.JWKSURI)
	}
	r.printf("  the issuer %s serves %d key(s) at %s\n", issuer, len(keys.Keys), doc.JWKSURI)
	return nil
}

// otlpTarget splits an OTLP endpoint into its host:port and whether it is
// plain text.
func otlpTarget(endpoint string) (hostPort string, plain bool, err error) {
	u, perr := url.Parse(endpoint)
	if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Port() == "" {
		return "", false, fmt.Errorf("otlpSend endpoint %q is http:// or https:// with a host and a port", endpoint)
	}
	return u.Host, u.Scheme == "http", nil
}

// Result runs the sends and returns their output.
func (o *otlpSendStep) Result(ctx context.Context, r *Runner, s *scope, a Action) (Result, error) {
	f, err := s.expandAll([]string{orDefault(o.Cluster, a.Cluster), o.Namespace, o.ServiceAccount, o.Endpoint, o.TraceID, o.Image, o.Address})
	if err != nil {
		return Result{}, err
	}
	hdrs, err := s.expandMap(o.Headers)
	if err != nil {
		return Result{}, err
	}
	target, plain, err := otlpTarget(f[3])
	if err != nil {
		return Result{}, err
	}
	host, _, _ := net.SplitHostPort(target)
	common := []string{"--otlp-endpoint", target, "--telemetry-attributes", fmt.Sprintf("e2e.id=%q", f[4])}
	if plain {
		common = append(common, "--otlp-insecure")
	} else {
		common = append(common, "--otlp-insecure-skip-verify")
	}
	if f[2] != "" {
		tok := r.kubectl(ctx, s, f[0], "", "-n", f[1], "create", "token", f[2], "--audience", host, "--duration", "10m")
		if !tok.ok() {
			return Result{}, fail("the ServiceAccount %s/%s gets a token for %s", tok.combined(), f[1], f[2], host)
		}
		hdrs["Authorization"] = "Bearer " + strings.TrimSpace(tok.Stdout)
	}
	for _, k := range slices.Sorted(maps.Keys(hdrs)) {
		common = append(common, "--otlp-header", fmt.Sprintf("%s=%q", k, hdrs[k]))
	}
	overrides := ""
	if f[6] != "" {
		b, _ := json.Marshal(map[string]any{"apiVersion": "v1", "spec": map[string]any{"hostAliases": []any{map[string]any{"ip": f[6], "hostnames": []string{host}}}}})
		overrides = string(b)
	}
	sends := [][]string{{"traces", "--traces", "1"}}
	if o.Log {
		sends = append(sends, []string{"logs", "--logs", "1", "--body", "e2e " + f[4]})
	}
	if o.Metric {
		sends = append(sends, []string{"metrics", "--metrics", "1"})
	}
	var out Result
	for _, send := range sends {
		res := r.podRun(ctx, s, f[0], f[1], "otlp-"+send[0], f[5], overrides, append(send, common...)...)
		out.Stdout += res.Stdout
		out.Stderr += res.Stderr
		if out.Exit == 0 && !res.ok() {
			out.Exit, out.Err = orDefault(res.Exit, 1), res.Err
		}
	}
	return out, nil
}

// exportFailed reads an export error in telemetrygen's output: it logs a
// refused export and still exits 0.
func exportFailed(out string) bool {
	return strings.Contains(out, "rpc error") || strings.Contains(out, "failed to export") || strings.Contains(out, "Unauthenticated")
}

func (o *otlpSendStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	res, err := o.Result(ctx, r, s, a)
	if err != nil {
		return err
	}
	r.printf("%s\n", tail(res.combined(), 2000))
	if a.Expect != nil {
		return expectIn(s, a.Expect, res)
	}
	if !res.ok() || exportFailed(res.combined()) {
		return fail("telemetrygen exports %s to %s", res.combined(), s.because(o.TraceID), s.because(o.Endpoint))
	}
	return nil
}

// tenantPath is the query of backend for the signals carrying id.
func tenantPath(backend, id string) string {
	switch backend {
	case "tempo":
		return "/api/search?" + url.Values{"q": {fmt.Sprintf(`{ span.e2e.id = %q }`, id)}}.Encode()
	case "loki":
		return "/loki/api/v1/query_range?" + url.Values{"query": {fmt.Sprintf(`{service_name=~".+"} |= %q`, "e2e "+id)}}.Encode()
	}
	return "/prometheus/api/v1/query?" + url.Values{"query": {fmt.Sprintf(`{e2e_id=%q}`, id)}}.Encode()
}

// tenantCount is how many traces, streams or series an answer holds.
func tenantCount(backend string, body []byte) (int, error) {
	var ans struct {
		Traces []json.RawMessage `json:"traces"`
		Data   struct {
			Result []json.RawMessage `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &ans); err != nil {
		return 0, err
	}
	if backend == "tempo" {
		return len(ans.Traces), nil
	}
	return len(ans.Data.Result), nil
}

func (q *tenantQueryStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{q.Backend, q.URL, q.Tenant, q.TraceID, q.Expect})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(f[1], "/")+tenantPath(f[0], f[3]), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Scope-OrgID", f[2])
	what := fmt.Sprintf("%s as tenant %s %s e2e.id=%s", f[0], f[2], map[string]string{"found": "holds", "absent": "holds no"}[f[4]], f[3])
	resp, err := r.http.Do(req)
	if err != nil {
		return fail("%s", err.Error(), what)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail("%s", resp.Status+": "+string(body), what)
	}
	n, err := tenantCount(f[0], body)
	if err != nil {
		return fail("%s", "no JSON answer: "+string(body), what)
	}
	if (n > 0) != (f[4] == "found") {
		return fail("%s", fmt.Sprintf("%d match(es): %s", n, body), what)
	}
	return nil
}

// loginClient is a browser for grafanaLogin: a cookie jar, the CA trusted,
// the hosts resolved and redirects followed only when follow.
func (g *grafanaLoginStep) loginClient(ca string, resolve map[string]string, follow bool) (*http.Client, error) {
	tlsc := &tls.Config{MinVersion: tls.VersionTLS12}
	if ca != "" {
		pem, err := os.ReadFile(ca)
		if err != nil {
			return nil, err
		}
		tlsc.RootCAs = x509.NewCertPool()
		if !tlsc.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("grafanaLogin ca %s holds no certificate", ca)
		}
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{TLSClientConfig: tlsc, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return d.DialContext(ctx, network, orDefault(resolve[addr], addr))
	}}
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Transport: tr, Jar: jar, Timeout: 30 * time.Second}
	if !follow {
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return c, nil
}

func (g *grafanaLoginStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{g.Host, g.User, g.Password, g.CA})
	if err != nil {
		return err
	}
	resolve, err := s.expandMap(g.Resolve)
	if err != nil {
		return err
	}
	c, err := g.loginClient(f[3], resolve, f[1] != "")
	if err != nil {
		return err
	}
	who := orDefault(f[1], "an anonymous visitor")
	what := fmt.Sprintf("https://%s/ answers %s %d", f[0], who, g.Expect)
	resp, err := c.Get("https://" + f[0] + "/")
	if err != nil {
		return fail("%s", err.Error(), what)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	// The identity provider's password form: post the person's credentials
	// back to it and follow where it sends.
	if f[1] != "" && resp.StatusCode == http.StatusOK && strings.Contains(string(body), `name="password"`) {
		resp, err = c.PostForm(resp.Request.URL.String(), url.Values{"login": {f[1]}, "password": {f[2]}})
		if err != nil {
			return fail("%s", err.Error(), what)
		}
		_ = resp.Body.Close()
	}
	r.printf("  https://%s/ answers %s %s (%s)\n", f[0], who, resp.Status, orDefault(resp.Header.Get("Location"), resp.Request.URL.String()))
	if resp.StatusCode != g.Expect {
		return fail("%s", strconv.Itoa(resp.StatusCode)+" at "+resp.Request.URL.String(), what)
	}
	for _, t := range g.Then {
		if err := g.read(c, s, f[0], who, t); err != nil {
			return err
		}
	}
	return nil
}

// read GETs t.Path on host in c's session and checks its body.
func (g *grafanaLoginStep) read(c *http.Client, s *scope, host, who string, t grafanaGet) error {
	f, err := s.expandAll(append(append([]string{t.Path}, t.Contains...), t.NotContains...))
	if err != nil {
		return err
	}
	contains, notContains := f[1:1+len(t.Contains)], f[1+len(t.Contains):]
	what := fmt.Sprintf("https://%s%s shows %s %v and not %v", host, f[0], who, contains, notContains)
	resp, err := c.Get("https://" + host + f[0])
	if err != nil {
		return fail("%s", err.Error(), what)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	for _, w := range contains {
		if !strings.Contains(string(body), w) {
			return fail("%s", resp.Status+": "+string(body), what)
		}
	}
	for _, w := range notContains {
		if strings.Contains(string(body), w) {
			return fail("%s", resp.Status+": "+string(body), what)
		}
	}
	return nil
}
