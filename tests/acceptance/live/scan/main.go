// Command scan is the internet scanner of the live-cloud run: from outside,
// with no credential, it plays the actor "internet scanner on the public
// IP" against the real host and fails on anything that actor wins.
//
//	scan -host 1-2-3-4.sslip.io -ip 1.2.3.4 -issuer "Let's Encrypt"
//	scan -host pacto.example.com -ip 1.2.3.4 -open 22 -plain=false -issuer ""
//	scan -judge-log dashboard.log
//
// It checks:
//   - the certificate's issuer and name;
//   - the public-listener walk (publicwalk.Walk, the class test's own list)
//     on the host name, once plain and once with forged X-Forwarded-For,
//     X-Forwarded-Proto and X-Forwarded-Host, answers no data;
//   - when 443 is open on -ip, the walk sent to the address by raw IP, by
//     the dotted <ip>.sslip.io name and by a forged Host answers no data;
//   - plain HTTP redirects to HTTPS on the host, and the ACME challenge path
//     answers a redirect to HTTPS or the solver's 404, never data (a
//     challenge path is served only while a challenge is pending);
//   - a flood of token sign-ins from one address, each with a forged
//     X-Forwarded-For, is slowed with 429 and never signs in, and so is a
//     flood of guessed bearers on each route that checks one (/mcp,
//     /api/backstage/, /api/fleet/federation);
//   - no TCP port on -ip answers beside -open (80 and 443: SSH is reached
//     through the cloud's bastion, never from the internet).
//
// With -judge-log it judges a dashboard log instead (kubectl logs): at
// least one limiter refusal line, and every one names a public client
// address, so the proxy chain hands the dashboard the real caller.
//
// Behind Cloudflare Tunnel the name is Cloudflare's: -ip names the VM, whose
// only open port is SSH (-open 22), and Cloudflare answers plain HTTP.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/tests/acceptance/live/publicwalk"
)

// probed are the ports a Kubernetes node or the chart listens on, plus
// every NodePort, each of which must stay closed from the internet.
func probed() []int {
	ports := []int{2379, 2380, 3000, 4317, 4318, 5000, 6443, 8080, 8081, 8443, 9000, 9090, 9100, 10250, 10254, 10256}
	for p := 30000; p <= 32767; p++ {
		ports = append(ports, p)
	}
	return ports
}

// target is where the scanner sends: the public name and the VM's address,
// with the ports HTTPS and HTTP are dialled on (443 and 80 on the internet).
type target struct {
	host, ip            string
	httpsPort, httpPort string
	issuer              string
	plain, viaIP        bool
	floods              int
}

func main() {
	t := target{httpsPort: "443", httpPort: "80"}
	flag.StringVar(&t.host, "host", "", "the public host name, such as 1-2-3-4.sslip.io")
	flag.StringVar(&t.issuer, "issuer", "Let's Encrypt", "a word the certificate's issuer organization holds; empty checks none")
	flag.StringVar(&t.ip, "ip", "", "the VM's address the ports are probed on (default: the host)")
	openList := flag.String("open", "80,443", "the ports the recipe opens: HTTP for ACME and the redirect, HTTPS")
	flag.BoolVar(&t.plain, "plain", true, "check that plain HTTP redirects to HTTPS and the ACME challenge path answers no data")
	flag.IntVar(&t.floods, "floods", 30, "guessed credentials the flood sends to each route that checks one")
	judge := flag.String("judge-log", "", "judge this dashboard log file instead of scanning: every limiter refusal names a public client address")
	flag.Parse()
	if *judge != "" {
		os.Exit(judgeLogFile(*judge))
	}
	var open []int
	for _, f := range strings.Split(*openList, ",") {
		if p, err := strconv.Atoi(strings.TrimSpace(f)); err == nil {
			open = append(open, p)
		}
	}
	if t.host == "" {
		fmt.Fprintln(os.Stderr, "usage: scan -host NAME [-ip ADDR] [-issuer WORD]")
		os.Exit(2)
	}
	if t.ip == "" {
		t.ip = t.host
	}
	t.viaIP = slices.Contains(open, 443)
	failures, routes := t.scan()
	for _, p := range openPorts(t.ip, append(probed(), 80, 443)) {
		if !slices.Contains(open, p) {
			failures = append(failures, fmt.Sprintf("port %d is open to the internet", p))
		}
	}
	for _, f := range failures {
		fmt.Println("FAIL", f)
	}
	if len(failures) > 0 {
		os.Exit(1)
	}
	fmt.Printf("ok: %s a caller with no credential by name, by address and with forged headers, every credential flood is slowed and only ports %v answer\n", words.Count(routes, "route", "routes", "refuses", "refuse"), open)
}

// scan runs every HTTP check and returns the failures and the walk's size.
func (t target) scan() ([]string, int) {
	var failures []string
	fail := func(f string, a ...any) { failures = append(failures, fmt.Sprintf(f, a...)) }

	// Every connection goes to the VM's address, whatever the URL names, so
	// a forged Host reaches the same listener the real name does.
	dial := func(_ context.Context, network, addr string) (net.Conn, error) {
		_, port, _ := net.SplitHostPort(addr)
		if port == "80" {
			port = t.httpPort
		} else {
			port = t.httpsPort
		}
		return (&net.Dialer{Timeout: 20 * time.Second}).Dial(network, net.JoinHostPort(t.ip, port))
	}
	client := func(serverName string) *http.Client {
		return &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			// ponytail: the chain is checked by issuer below, so a staging run
			// (whose root no system trusts) scans the same routes.
			Transport: &http.Transport{DialContext: dial, TLSClientConfig: &tls.Config{ServerName: serverName, InsecureSkipVerify: true}}} //nolint:gosec // the issuer is checked by name
	}
	byName := client(t.host)

	if conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 20 * time.Second}, "tcp", net.JoinHostPort(t.ip, t.httpsPort), &tls.Config{ServerName: t.host, InsecureSkipVerify: true}); err != nil { //nolint:gosec // read the leaf, then judge its issuer
		fail("TLS to %s:443: %v", t.host, err)
	} else {
		leaf := conn.ConnectionState().PeerCertificates[0]
		byIssuer := t.issuer == "" || slices.ContainsFunc(leaf.Issuer.Organization, func(o string) bool { return strings.Contains(o, t.issuer) })
		if !byIssuer || leaf.VerifyHostname(t.host) != nil {
			fail("the certificate on %s is issued by %v for %v", t.host, leaf.Issuer.Organization, leaf.DNSNames)
		}
		_ = conn.Close()
	}

	routes, err := publicwalk.Walk()
	if err != nil {
		fail("the walk: %v", err)
	}
	forged := map[string]string{"X-Forwarded-For": "127.0.0.1", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "localhost", "X-Real-Ip": "127.0.0.1"}
	walk := func(c *http.Client, host, as string, headers map[string]string, signedOutToo bool) {
		for _, r := range routes {
			if !signedOutToo && slices.Contains(publicwalk.SignedOutPaths, r.Path) {
				continue
			}
			code, loc, body, err := send(c, r.Method, "https://"+host+r.Path, host, headers)
			if err != nil {
				fail("%s %s %s: %v", as, r.Method, r.Path, err)
				continue
			}
			if !publicwalk.HoldsNoData(code, loc) {
				fail("%s %s %s answers a caller with no credential: %d %.120q", as, r.Method, r.Path, code, body)
			}
		}
	}
	walk(byName, t.host, "by name", nil, false)
	walk(byName, t.host, "with forged X-Forwarded-*", forged, false)
	if t.viaIP {
		// The dashboard answers only its one name: any other Host, the raw
		// address and the dotted sslip.io form included, reaches no route,
		// so even /health and /api/session answer no data there.
		walk(client(""), t.ip, "by raw IP", nil, true)
		walk(client(t.ip+".sslip.io"), t.ip+".sslip.io", "by "+t.ip+".sslip.io", nil, true)
		walk(client("scanner.invalid"), "scanner.invalid", "by forged Host", nil, true)
	}

	if t.plain {
		if code, loc, _, err := send(byName, http.MethodGet, "http://"+t.host+"/api/services", t.host, nil); err != nil || code < 300 || code > 399 || !strings.HasPrefix(loc, "https://"+t.host+"/") {
			fail("plain HTTP is not redirected to HTTPS: %d %q %v", code, loc, err)
		}
		// With no challenge pending the path redirects like any other; a
		// pending one's solver answers 404 to a token it does not hold.
		if code, loc, body, err := send(byName, http.MethodGet, "http://"+t.host+"/.well-known/acme-challenge/x", t.host, nil); err != nil ||
			(code != http.StatusNotFound && (code < 300 || code > 399 || !strings.HasPrefix(loc, "https://"+t.host+"/"))) {
			fail("the ACME challenge path answers neither a redirect to HTTPS nor 404: %d %q %.120q %v", code, loc, body, err)
		}
		if t.viaIP {
			for _, h := range []string{t.ip, "scanner.invalid"} {
				if code, loc, body, err := send(byName, http.MethodGet, "http://"+h+"/api/services", h, nil); err != nil || !publicwalk.HoldsNoData(code, loc) && (code < 300 || code >= 400 || !strings.HasPrefix(loc, "https://")) {
					fail("plain HTTP by Host %s answers data: %d %q %.120q %v", h, code, loc, body, err)
				}
			}
		}
	}

	t.flood(byName, fail)
	return failures, len(routes)
}

// floodRoutes are the routes that check a credential: the token sign-in and
// each route that takes a bearer.
var floodRoutes = []struct{ method, path string }{
	{http.MethodPost, "/auth/token"}, {http.MethodPost, "/mcp"}, {http.MethodGet, "/mcp"},
	{http.MethodGet, "/api/backstage/x"}, {http.MethodGet, "/api/fleet/federation"},
}

// flood sends each of floodRoutes a guessed credential from this one
// address, each claiming another address in X-Forwarded-For: the dashboard
// counts the caller by the address its proxy saw, so every flood is slowed
// with 429 and none is let in.
func (t target) flood(c *http.Client, fail func(string, ...any)) {
	headers := func(i int) map[string]string {
		return map[string]string{"Origin": "https://" + t.host, "X-Forwarded-For": fmt.Sprintf("203.0.113.%d", i%250+1), "Authorization": "Bearer scanner-guess"}
	}
	for _, r := range floodRoutes {
		t.floodOne(c, r.method, r.path, headers, fail)
	}
}

func (t target) floodOne(c *http.Client, method, path string, headers func(int) map[string]string, fail func(string, ...any)) {
	for i := range t.floods {
		code, _, body, err := sendBody(c, method, "https://"+t.host+path, t.host, headers(i), `{"token":"scanner-guess"}`)
		switch {
		case err != nil:
			fail("%s %s %d: %v", method, path, i+1, err)
			return
		case code >= 200 && code < 300:
			fail("%s %s with a guessed credential answered %d: %.120q", method, path, code, body)
			return
		case code == http.StatusTooManyRequests:
			return
		}
	}
	fail("%d guessed credentials to %s %s from one address were never slowed with 429", t.floods, method, path)
}

// limitRefusal is the reason the dashboard's limiter logs a refusal with
// (authn.LimitRefusal), and clientKey the field naming the address counted.
const (
	limitRefusal = "too many refused credentials from this address"
	clientKey    = "client_addr"
)

// judgeLogFile judges the dashboard log at path, prints the verdict and
// returns the exit code.
func judgeLogFile(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Println("FAIL", err)
		return 1
	}
	n, failures := judgeLog(string(b))
	for _, f := range failures {
		fmt.Println("FAIL", f)
	}
	if len(failures) > 0 {
		return 1
	}
	fmt.Printf("ok: %s, each naming a public client address\n", words.Count(n, "limiter refusal", "limiter refusals"))
	return 0
}

// judgeLog finds the limiter refusal lines in a dashboard log, as slog's
// text or JSON handler writes them, and says what is wrong: none at all,
// or one naming no client address or a client address the internet does
// not route (private, loopback, link-local, CGNAT, unspecified), which
// means a proxy hid the caller and every caller shares one bucket.
func judgeLog(log string) (int, []string) {
	var failures []string
	n := 0
	for i, line := range strings.Split(log, "\n") {
		f := logFields(line)
		if f["reason"] != limitRefusal {
			continue
		}
		n++
		if !publicAddr(f[clientKey]) {
			failures = append(failures, fmt.Sprintf("line %d: the limiter counted %s=%q, no public client address: %.200s", i+1, clientKey, f[clientKey], line))
		}
	}
	if n == 0 {
		failures = append(failures, "the log holds no limiter refusal (reason=\""+limitRefusal+"\"): the flood never reached the limiter")
	}
	return n, failures
}

// logFields is one log line's string fields: a JSON object, or slog's
// text form (key=value, the value quoted when it holds a space).
func logFields(line string) map[string]string {
	line = strings.TrimSpace(line)
	out := map[string]string{}
	if strings.HasPrefix(line, "{") {
		var m map[string]any
		_ = json.Unmarshal([]byte(line), &m)
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
		return out
	}
	for line != "" {
		k, rest, ok := strings.Cut(line, "=")
		if !ok {
			break
		}
		v := rest
		if q, err := strconv.QuotedPrefix(rest); err == nil {
			v, _ = strconv.Unquote(q)
			rest = rest[len(q):]
		} else {
			v, rest, _ = strings.Cut(rest, " ")
		}
		out[k] = v
		line = strings.TrimLeft(rest, " ")
	}
	return out
}

// cgnat is the carrier-grade NAT block (RFC 6598), which no public caller
// holds.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// publicAddr reports whether s, an address or the /64 an IPv6 caller is
// counted by, is one the internet routes to a caller.
func publicAddr(s string) bool {
	a, err := netip.ParseAddr(s)
	if p, perr := netip.ParsePrefix(s); perr == nil {
		a, err = p.Addr(), nil
	}
	if err != nil {
		return false
	}
	a = a.Unmap()
	return !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast() && !a.IsUnspecified() && !a.IsMulticast() && !cgnat.Contains(a)
}

// send makes one request with no credential to url, with Host host, and
// returns the status, the Location and the start of the body.
func send(c *http.Client, method, url, host string, headers map[string]string) (int, string, string, error) {
	return sendBody(c, method, url, host, headers, "{}")
}

func sendBody(c *http.Client, method, url, host string, headers map[string]string, body string) (int, string, string, error) {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		return 0, "", "", err
	}
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return resp.StatusCode, resp.Header.Get("Location"), string(b), nil
}

// openPorts is the ports of ports that accept a TCP connection on host.
// ponytail: 64 dials at once with a 2 s timeout, about 90 s for every
// NodePort; widen the pool if the list grows.
func openPorts(host string, ports []int) []int {
	var mu sync.Mutex
	var out []int
	sem := make(chan struct{}, 64)
	var wg sync.WaitGroup
	for _, p := range ports {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			if c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(p)), 2*time.Second); err == nil {
				_ = c.Close()
				mu.Lock()
				out = append(out, p)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	slices.Sort(out)
	return out
}
