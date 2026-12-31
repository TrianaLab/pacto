// Command scan is the internet scanner of the live-cloud run: from outside,
// with no credential, it sends the public-listener walk (the routes the
// class test sends, publicwalk.Walk) to the real public host and checks
// the certificate, the plain-HTTP answers and the open ports.
//
//	scan -host 1-2-3-4.sslip.io -issuer "Let's Encrypt"
//	scan -host pacto.example.com -ip 1.2.3.4 -open 22 -plain=false -issuer ""
//
// It fails on any route that answers data without sign-in, a certificate
// from another issuer, plain HTTP that does not redirect to HTTPS (the ACME
// challenge path aside), and any open TCP port on the host's address beside
// -open. Behind Cloudflare Tunnel the name is Cloudflare's: -ip names the
// VM, whose only open port is SSH, and Cloudflare answers plain HTTP.
package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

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

func main() {
	host := flag.String("host", "", "the public host name, such as 1-2-3-4.sslip.io")
	issuer := flag.String("issuer", "Let's Encrypt", "a word the certificate's issuer organization holds; empty checks none")
	ip := flag.String("ip", "", "the VM's address the ports are probed on (default: the host)")
	openList := flag.String("open", "22,80,443", "the ports the recipe opens: SSH from the caller only, HTTP for ACME and the redirect, HTTPS")
	plain := flag.Bool("plain", true, "check that plain HTTP redirects to HTTPS and the ACME challenge path does not")
	flag.Parse()
	var open []int
	for _, f := range strings.Split(*openList, ",") {
		if p, err := strconv.Atoi(strings.TrimSpace(f)); err == nil {
			open = append(open, p)
		}
	}
	if *ip == "" {
		*ip = *host
	}
	if *host == "" {
		fmt.Fprintln(os.Stderr, "usage: scan -host NAME [-issuer WORD]")
		os.Exit(2)
	}
	var failures []string
	fail := func(f string, a ...any) { failures = append(failures, fmt.Sprintf(f, a...)) }
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		// ponytail: the chain is checked by issuer below, so a staging run
		// (whose root no system trusts) scans the same routes.
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // the issuer is checked by name

	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 20 * time.Second}, "tcp", *host+":443", &tls.Config{ServerName: *host, InsecureSkipVerify: true}) //nolint:gosec // read the leaf, then judge its issuer
	if err != nil {
		fail("TLS to %s:443: %v", *host, err)
	} else {
		leaf := conn.ConnectionState().PeerCertificates[0]
		byIssuer := *issuer == "" || slices.ContainsFunc(leaf.Issuer.Organization, func(o string) bool { return strings.Contains(o, *issuer) })
		if !byIssuer || leaf.VerifyHostname(*host) != nil {
			fail("the certificate on %s is issued by %v for %v", *host, leaf.Issuer.Organization, leaf.DNSNames)
		}
		_ = conn.Close()
	}

	routes, err := publicwalk.Walk()
	if err != nil {
		fail("the walk: %v", err)
	}
	for _, r := range routes {
		if slices.Contains(publicwalk.SignedOutPaths, r.Path) {
			continue
		}
		code, loc, body, err := send(client, r.Method, "https://"+*host+r.Path)
		if err != nil {
			fail("%s %s: %v", r.Method, r.Path, err)
			continue
		}
		if !publicwalk.HoldsNoData(code, loc) {
			fail("%s %s answers a caller with no credential: %d %.120q", r.Method, r.Path, code, body)
		}
	}

	if *plain {
		if code, loc, _, err := send(client, http.MethodGet, "http://"+*host+"/api/services"); err != nil || code < 300 || code > 399 || !strings.HasPrefix(loc, "https://") {
			fail("plain HTTP is not redirected to HTTPS: %d %q %v", code, loc, err)
		}
		if code, loc, _, err := send(client, http.MethodGet, "http://"+*host+"/.well-known/acme-challenge/x"); err != nil || strings.HasPrefix(loc, "https://") {
			fail("the ACME challenge path is redirected or unreachable: %d %q %v", code, loc, err)
		}
	}

	for _, p := range openPorts(*ip, append(probed(), 80, 443)) {
		if !slices.Contains(open, p) {
			fail("port %d answers from the internet", p)
		}
	}

	for _, f := range failures {
		fmt.Println("FAIL", f)
	}
	if len(failures) > 0 {
		os.Exit(1)
	}
	fmt.Printf("ok: %d routes refuse a caller with no credential and only ports %v answer\n", len(routes), open)
}

// send makes one request with no credential and returns the status, the
// Location and the start of the body.
func send(c *http.Client, method, url string) (int, string, string, error) {
	req, err := http.NewRequest(method, url, strings.NewReader("{}"))
	if err != nil {
		return 0, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return resp.StatusCode, resp.Header.Get("Location"), string(body), nil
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
