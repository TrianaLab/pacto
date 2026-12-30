package authn

import (
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// signInEvery and signInBurst: each client address may have signInBurst
	// sign-ins refused at once and one more every signInEvery (10 a minute),
	// so a flood of guesses never turns into a flood of TokenReviews or calls
	// to the identity provider.
	signInEvery = 6 * time.Second
	signInBurst = 5
	// signInAddresses bounds the addresses the limiter remembers.
	signInAddresses = 10000
)

// signInLimit is a token bucket per client address, spent by each sign-in
// the cluster or the identity provider refused (401). An attempt holds a
// token while it runs, so parallel guesses cannot overrun the bucket, and
// gives it back unless it was refused: people who sign in often, or send a
// malformed request, are never limited.
type signInLimit struct {
	mu   sync.Mutex
	seen map[string]*bucket
	now  func() time.Time // nil: time.Now
}

type bucket struct {
	tokens float64
	at     time.Time
}

// take holds a token of addr's bucket, or says how long until one is free.
func (l *signInLimit) take(addr string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.now != nil {
		now = l.now()
	}
	if l.seen == nil || len(l.seen) >= signInAddresses {
		// ponytail: forgetting every address at the cap lets a caller with
		// thousands of addresses start over; evict by last use if that matters.
		l.seen = map[string]*bucket{}
	}
	b := l.seen[addr]
	if b == nil {
		b = &bucket{tokens: signInBurst, at: now}
		l.seen[addr] = b
	}
	b.tokens = min(signInBurst, b.tokens+float64(now.Sub(b.at))/float64(signInEvery))
	b.at = now
	if b.tokens < 1 {
		return time.Duration((1 - b.tokens) * float64(signInEvery)), false
	}
	b.tokens--
	return 0, true
}

// give returns a token take held.
func (l *signInLimit) give(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b := l.seen[addr]; b != nil {
		b.tokens = min(signInBurst, b.tokens+1)
	}
}

// statusWriter remembers the status a handler answered with.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

// wrap answers 429 with Retry-After, before h runs, once the caller's
// address has had its burst of sign-ins refused.
func (l *signInLimit) wrap(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		addr := clientAddr(r)
		wait, ok := l.take(addr)
		if !ok {
			secs := strconv.Itoa(int(math.Ceil(wait.Seconds())))
			Refused(r.Context(), r, "dashboard refused a sign-in", "reason", "too many refused sign-ins from this address")
			w.Header().Set("Retry-After", secs)
			http.Error(w, "too many refused sign-ins from this address: try again in "+secs+" seconds", http.StatusTooManyRequests)
			return
		}
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		h(sw, r)
		if sw.code != http.StatusUnauthorized {
			l.give(addr)
		}
	}
}

// clientAddr is the address a sign-in is counted against: the peer, unless
// the peer is on a private or loopback address, which only the cluster's own
// proxy (k3s Traefik, an Ingress controller) is; then the last
// X-Forwarded-For hop, the one that proxy appended. An IPv6 client counts by
// its /64, which one host holds whole.
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	// ponytail: any private peer counts as the proxy, so a pod inside the
	// cluster could name another client or spread its guesses; the chart has
	// no trustedProxies value, and RemoteAddr alone would be Traefik's pod for
	// every caller. Add a trusted-proxies value if in-cluster callers matter.
	// The client's own address reaches Traefik only because the Oracle recipe
	// sets its Service to externalTrafficPolicy: Local
	// (TestOracleTraefikSeesTheCaller); behind the Cluster policy ServiceLB
	// masquerades every caller as one svclb address.
	if hops := r.Header.Values("X-Forwarded-For"); len(hops) > 0 && (addr.IsPrivate() || addr.IsLoopback()) {
		last := hops[len(hops)-1]
		if hop, err := netip.ParseAddr(strings.TrimSpace(last[strings.LastIndex(last, ",")+1:])); err == nil {
			addr = hop
		}
	}
	if addr = addr.Unmap(); addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}
