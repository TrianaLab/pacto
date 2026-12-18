package main

import (
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validateErr loads a one-step scenario and returns its load error ("" when
// it loads).
func validateErr(t *testing.T, action string) string {
	t.Helper()
	root := harnessFixture(t)
	p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps(action))
	if _, err := Load(p); err != nil {
		return err.Error()
	}
	return ""
}

func TestJWKSReachableValidate(t *testing.T) {
	for action, want := range map[string]string{
		"      - jwksReachable: {}\n":                                               "jwksReachable needs issuer",
		"      - jwksReachable: {issuer: http://x, namespace: n, image: i}\n":       "is an https:// address",
		"      - jwksReachable: {issuer: https://x, namespace: n}\n":                "jwksReachable needs image",
		"      - jwksReachable: {issuer: 'https://${H}', namespace: n, image: i}\n": "undefined variables",
		"      - jwksReachable: {issuer: https://x, namespace: n, image: i}\n":      "",
	} {
		if got := validateErr(t, action); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", action, got, want)
		}
	}
}

func TestOTLPSendValidate(t *testing.T) {
	for action, want := range map[string]string{
		"      - otlpSend: {}\n": "otlpSend needs namespace",
		"      - otlpSend: {namespace: n, endpoint: 'x:1', traceID: t, image: i}\n":           "is http:// or https:// with a host and a port",
		"      - otlpSend: {namespace: n, endpoint: 'https://x', traceID: t, image: i}\n":     "with a host and a port",
		"      - otlpSend: {namespace: n, endpoint: 'http://x:4317', image: i}\n":             "otlpSend needs traceID",
		"      - otlpSend: {namespace: n, endpoint: 'https://x:443', traceID: t, image: i}\n": "",
	} {
		if got := validateErr(t, action); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", action, got, want)
		}
	}
}

func TestTenantQueryValidate(t *testing.T) {
	for action, want := range map[string]string{
		"      - tenantQuery: {}\n": "tenantQuery needs url",
		"      - tenantQuery: {backend: jaeger, url: u, tenant: t, traceID: x, expect: found}\n": "is tempo, loki or mimir",
		"      - tenantQuery: {backend: tempo, url: u, tenant: t, traceID: x, expect: maybe}\n":  "is found or absent",
		"      - tenantQuery: {backend: mimir, url: u, tenant: t, traceID: x, expect: absent}\n": "",
	} {
		if got := validateErr(t, action); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", action, got, want)
		}
	}
}

func TestGrafanaLoginValidate(t *testing.T) {
	for action, want := range map[string]string{
		"      - grafanaLogin: {expect: 200}\n":                               "grafanaLogin needs host",
		"      - grafanaLogin: {host: h, expect: 42}\n":                       "is an HTTP status",
		"      - grafanaLogin: {host: h, password: p, expect: 200}\n":         "password needs user",
		"      - grafanaLogin: {host: h, expect: 302}\n":                      "",
		"      - grafanaLogin: {host: h, expect: 200, then: [{path: api}]}\n": "then path \"api\" starts with /",
	} {
		if got := validateErr(t, action); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", action, got, want)
		}
	}
}

const jwksStep = "      - jwksReachable: {issuer: 'https://m:6443/', namespace: team-a, image: curl, cluster: member}\n"

func TestJWKSReachable(t *testing.T) {
	disc := ok(`If you don't see a command prompt, try pressing enter.` + "\n" + `{"issuer":"https://m:6443","jwks_uri":"https://m:6443/openid/v1/jwks"}`)
	f := (&fake{}).on("openid-configuration", disc).on("openid/v1/jwks", ok(`{"keys":[{"kid":"a"}]}`))
	tr := newRawRunner(t, steps(jwksStep), f, nil)
	tr.sc.Clusters = map[string]string{"member": "/kc-member"}
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	c := f.call(t, "openid-configuration")
	if !strings.Contains(strings.Join(c.Argv, " "), "kubectl -n team-a run jwks-") || !strings.Contains(strings.Join(c.Argv, " "), "--image=curl -- curl -fsSk --max-time 10 https://m:6443/.well-known/openid-configuration") {
		t.Errorf("argv %v", c.Argv)
	}
	if !strings.Contains(tr.out.String(), "serves 1 key(s)") {
		t.Errorf("out %s", tr.out)
	}
}

func TestJWKSReachableFailures(t *testing.T) {
	good := ok(`{"issuer":"https://m:6443","jwks_uri":"https://m:6443/jwks"}`)
	for name, tc := range map[string]struct {
		f      *fake
		action string
		want   string
	}{
		"unreachable": {(&fake{}).on("openid-configuration", bad("timed out")), jwksStep, "the issuer https://m:6443 answers its discovery document from team-a"},
		"not json":    {(&fake{}).on("openid-configuration", ok("<html>")), jwksStep, "answers its discovery document"},
		"other":       {(&fake{}).on("openid-configuration", ok(`{"issuer":"https://kubernetes.default.svc","jwks_uri":"u"}`)), jwksStep, "names it as its issuer"},
		"no keys":     {(&fake{}).on("openid-configuration", good).on("/jwks", ok(`{"keys":[]}`)), jwksStep, "serves a JWKS with a key at https://m:6443/jwks"},
		"expand":      {&fake{}, "      - jwksReachable: {issuer: 'https://${NOPE}', namespace: n, image: i}\n", "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newRawRunner(t, steps(tc.action), tc.f, nil)
			tr.sc.Clusters = map[string]string{"member": "/kc-member"}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestOTLPSend(t *testing.T) {
	f := (&fake{}).on("create token", ok("tok\n"))
	tr := newRawRunner(t, steps(`      - otlpSend: {namespace: payments, serviceAccount: checkout, endpoint: "https://otlp.e2e.test:443", traceID: r1, log: true, metric: true,
          image: tg, address: 172.18.0.9, headers: {X-Scope-OrgID: other}}
`), f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	tok := strings.Join(f.call(t, "create token").Argv, " ")
	if tok != "kubectl -n payments create token checkout --audience otlp.e2e.test --duration 10m" {
		t.Errorf("token %s", tok)
	}
	traces := strings.Join(f.call(t, "run otlp-traces").Argv, " ")
	for _, w := range []string{`--overrides={"apiVersion":"v1","spec":{"hostAliases":[{"hostnames":["otlp.e2e.test"],"ip":"172.18.0.9"}]}}`,
		`-- traces --traces 1 --otlp-endpoint otlp.e2e.test:443 --telemetry-attributes e2e.id="r1" --otlp-insecure-skip-verify`,
		`--otlp-header Authorization="Bearer tok" --otlp-header X-Scope-OrgID="other"`} {
		if !strings.Contains(traces, w) {
			t.Errorf("traces %s lacks %s", traces, w)
		}
	}
	if !strings.Contains(strings.Join(f.call(t, "run otlp-logs").Argv, " "), "logs --logs 1 --body e2e r1") || !f.ran("run otlp-metrics") {
		t.Errorf("calls %v", f.calls)
	}
}

func TestOTLPSendPlainAndExpected(t *testing.T) {
	f := (&fake{}).on("otlp-traces", ok(`rpc error: code = Unauthenticated desc = 401`))
	tr := newRawRunner(t, steps(`      - otlpSend: {namespace: payments, endpoint: "http://collector:4317", traceID: r2, image: tg}
        expect: {contains: [Unauthenticated]}
      - check:
          step: {otlpSend: {namespace: payments, endpoint: "http://collector:4317", traceID: r3, image: tg}}
          expect: {contains: [Unauthenticated]}
`), f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	c := strings.Join(f.call(t, "otlp-traces").Argv, " ")
	if !strings.HasSuffix(c, "--otlp-insecure") || strings.Contains(c, "--overrides") || f.ran("create token") || f.ran("otlp-logs") {
		t.Errorf("argv %s calls %v", c, f.calls)
	}
}

func TestOTLPSendFailures(t *testing.T) {
	const plain = `      - otlpSend: {namespace: n, endpoint: "http://c:4317", traceID: r, image: tg, log: true}` + "\n"
	for name, tc := range map[string]struct {
		f      *fake
		action string
		want   string
	}{
		"refused":  {(&fake{}).on("otlp-traces", ok("failed to export: rpc error: code = Unauthenticated")), plain, "telemetrygen exports r to http://c:4317"},
		"exit":     {(&fake{}).on("otlp-logs", bad("pod failed")).on("otlp-traces", bad("first")), plain, "first"},
		"token":    {(&fake{}).on("create token", bad("forbidden")), `      - otlpSend: {namespace: n, serviceAccount: sa, endpoint: "https://h:443", traceID: r, image: tg}` + "\n", "the ServiceAccount n/sa gets a token for h"},
		"expand":   {&fake{}, `      - otlpSend: {namespace: "${NOPE}", endpoint: "http://c:4317", traceID: r, image: tg}` + "\n", "undefined variable NOPE"},
		"header":   {&fake{}, `      - otlpSend: {namespace: n, endpoint: "http://c:4317", traceID: r, image: tg, headers: {a: "${NOPE}"}}` + "\n", "undefined variable NOPE"},
		"endpoint": {&fake{}, "      - otlpSend: {namespace: n, endpoint: '${E}', traceID: r, image: tg}\n", "is http:// or https://"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newRawRunner(t, steps(tc.action), tc.f, nil)
			tr.vars.saved["E"] = "c:4317"
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

// backend answers each query by its path, and records the tenant it was
// asked as.
func backend(t *testing.T, answers map[string]string, tenants *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*tenants = append(*tenants, r.Header.Get("X-Scope-OrgID"))
		for prefix, body := range answers {
			if strings.HasPrefix(r.URL.Path, prefix) {
				if body == "500" {
					http.Error(w, "boom", http.StatusInternalServerError)
					return
				}
				_, _ = fmt.Fprint(w, body)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTenantQuery(t *testing.T) {
	var tenants []string
	srv := backend(t, map[string]string{"/api/search": `{"traces":[{"traceID":"a"}]}`, "/loki/": `{"data":{"result":[]}}`, "/prometheus/": `{"data":{"result":[{}]}}`}, &tenants)
	tr := newRawRunner(t, steps(fmt.Sprintf(`      - tenantQuery: {backend: tempo, url: "%[1]s/", tenant: payments.checkout, traceID: r1, expect: found}
      - tenantQuery: {backend: loki, url: "%[1]s", tenant: other, traceID: r1, expect: absent}
      - tenantQuery: {backend: mimir, url: "%[1]s", tenant: payments.checkout, traceID: r1, expect: found}
`, srv.URL)), &fake{}, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if strings.Join(tenants, ",") != "payments.checkout,other,payments.checkout" {
		t.Errorf("tenants %v", tenants)
	}
	for b, w := range map[string]string{"tempo": "/api/search?q=%7B+span.e2e.id+%3D+%22x%22+%7D", "loki": `query=%7Bservice_name%3D~%22.%2B%22%7D+%7C%3D+%22e2e+x%22`,
		"mimir": `/prometheus/api/v1/query?query=%7Be2e_id%3D%22x%22%7D`} {
		if p := tenantPath(b, "x"); !strings.Contains(p, w) {
			t.Errorf("%s: %s lacks %s", b, p, w)
		}
	}
}

func TestTenantQueryFailures(t *testing.T) {
	var tenants []string
	srv := backend(t, map[string]string{"/api/search": `{"traces":[{}]}`, "/loki/": "500", "/prometheus/": "not json"}, &tenants)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for name, tc := range map[string]struct{ action, want string }{
		"present": {fmt.Sprintf("      - tenantQuery: {backend: tempo, url: %q, tenant: other, traceID: r, expect: absent}\n", srv.URL), "tempo as tenant other holds no e2e.id=r: got 1 match(es)"},
		"status":  {fmt.Sprintf("      - tenantQuery: {backend: loki, url: %q, tenant: t, traceID: r, expect: found}\n", srv.URL), "500 Internal Server Error"},
		"json":    {fmt.Sprintf("      - tenantQuery: {backend: mimir, url: %q, tenant: t, traceID: r, expect: found}\n", srv.URL), "no JSON answer"},
		"closed":  {fmt.Sprintf("      - tenantQuery: {backend: tempo, url: %q, tenant: t, traceID: r, expect: found}\n", closed.URL), "connection refused"},
		"url":     {"      - tenantQuery: {backend: tempo, url: 'http://[::1', tenant: t, traceID: r, expect: found}\n", "missing ']'"},
		"expand":  {"      - tenantQuery: {backend: tempo, url: '${NOPE}', tenant: t, traceID: r, expect: found}\n", "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newRawRunner(t, steps(tc.action), &fake{}, nil)
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

// grafana is a TLS server playing Grafana behind its login and the
// identity provider's password form, and the CA file its certificate is in.
func grafana(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/dex/auth" && r.Method == http.MethodGet:
			_, _ = fmt.Fprint(w, `<form method="post"><input name="login"><input name="password" type="password"></form>`)
		case r.URL.Path == "/dex/auth" && r.FormValue("login") == "hang", r.URL.Path == "/hang":
			hj, _ := w.(http.Hijacker)
			c, _, _ := hj.Hijack()
			_ = c.Close()
		case r.URL.Path == "/dex/auth":
			v := "out"
			if r.FormValue("login") == "obs@acme.test" && r.FormValue("password") == "pw" {
				v = "in"
			}
			http.SetCookie(w, &http.Cookie{Name: "s", Value: v, Path: "/"})
			http.Redirect(w, r, "/", http.StatusSeeOther)
		default:
			c, err := r.Cookie("s")
			switch {
			case err != nil:
				http.Redirect(w, r, "/dex/auth", http.StatusFound)
			case c.Value == "in":
				_, _ = fmt.Fprint(w, "grafana")
			default:
				http.Error(w, "denied", http.StatusForbidden)
			}
		}
	}))
	t.Cleanup(srv.Close)
	ca := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o644); err != nil {
		t.Fatal(err)
	}
	return srv, ca
}

func TestGrafanaLogin(t *testing.T) {
	srv, ca := grafana(t)
	addr := srv.Listener.Addr().String()
	tr := newRawRunner(t, steps(fmt.Sprintf(`      - grafanaLogin: {host: example.com, expect: 302, ca: %[1]q, resolve: {"example.com:443": %[2]q}}
      - grafanaLogin: {host: example.com, user: obs@acme.test, password: pw, expect: 200, ca: %[1]q, resolve: {"example.com:443": %[2]q}}
      - grafanaLogin: {host: example.com, user: dev@acme.test, password: pw, expect: 403, ca: %[1]q, resolve: {"example.com:443": %[2]q}}
      - grafanaLogin: {host: example.com, user: obs@acme.test, password: pw, expect: 200, ca: %[1]q, resolve: {"example.com:443": %[2]q},
          then: [{path: "/api/frontend/settings?orgId=2", contains: [grafana], notContains: [denied]}]}
`, ca, addr)), &fake{}, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !strings.Contains(tr.out.String(), "answers an anonymous visitor 302 Found (/dex/auth)") || !strings.Contains(tr.out.String(), "answers dev@acme.test 403 Forbidden") {
		t.Errorf("out %s", tr.out)
	}
}

func TestGrafanaLoginFailures(t *testing.T) {
	srv, ca := grafana(t)
	addr := srv.Listener.Addr().String()
	notPEM := filepath.Join(t.TempDir(), "x.crt")
	if err := os.WriteFile(notPEM, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := fmt.Sprintf(`resolve: {"example.com:443": %q}`, addr)
	for name, tc := range map[string]struct{ action, want string }{
		"status":    {fmt.Sprintf("      - grafanaLogin: {host: example.com, expect: 200, ca: %q, %s}\n", ca, res), "https://example.com/ answers an anonymous visitor 200: got 302"},
		"untrusted": {fmt.Sprintf("      - grafanaLogin: {host: example.com, expect: 200, %s}\n", res), "certificate"},
		"post":      {fmt.Sprintf("      - grafanaLogin: {host: example.com, user: hang, expect: 200, ca: %q, %s}\n", ca, res), "EOF"},
		"no ca":     {"      - grafanaLogin: {host: example.com, expect: 200, ca: /nope.crt}\n", "no such file"},
		"bad ca":    {fmt.Sprintf("      - grafanaLogin: {host: example.com, expect: 200, ca: %q}\n", notPEM), "holds no certificate"},
		"expand":    {"      - grafanaLogin: {host: '${NOPE}', expect: 200}\n", "undefined variable NOPE"},
		"resolve":   {"      - grafanaLogin: {host: h, expect: 200, resolve: {a: '${NOPE}'}}\n", "undefined variable NOPE"},
		"then missing": {fmt.Sprintf("      - grafanaLogin: {host: example.com, user: obs@acme.test, password: pw, expect: 200, ca: %q, %s, then: [{path: /api/search, contains: [payments]}]}\n", ca, res),
			"https://example.com/api/search shows obs@acme.test [payments] and not []"},
		"then present": {fmt.Sprintf("      - grafanaLogin: {host: example.com, user: obs@acme.test, password: pw, expect: 200, ca: %q, %s, then: [{path: /api/search, notContains: [graf]}]}\n", ca, res),
			"200 OK: grafana"},
		"then error": {fmt.Sprintf("      - grafanaLogin: {host: example.com, user: obs@acme.test, password: pw, expect: 200, ca: %q, %s, then: [{path: /hang}]}\n", ca, res),
			"EOF"},
		"then expand": {fmt.Sprintf("      - grafanaLogin: {host: example.com, user: obs@acme.test, password: pw, expect: 200, ca: %q, %s, then: [{path: '/${NOPE}'}]}\n", ca, res),
			"undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newRawRunner(t, steps(tc.action), &fake{}, nil)
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}
