package authn

import (
	"bufio"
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
	// credentials refused at once and one more every signInEvery (10 a
	// minute), so a flood of guesses never turns into a flood of
	// TokenReviews or calls to the identity provider.
	signInEvery = 6 * time.Second
	signInBurst = 5
	// signInWideBurst is the burst of an IPv6 /48, the block one site holds:
	// a caller rotating the /64s of its /48 is refused once the /48 has had
	// this many credentials refused, which an office's people do not reach.
	signInWideBurst = 4 * signInBurst
	// signInAddresses bounds the buckets the limiter remembers.
	signInAddresses = 10000
)

// LimitRefusal is the reason the limiter's refusal log line gives; the
// live scan finds those lines by it.
const LimitRefusal = "too many refused credentials from this address"

// signInLimit is a token bucket per client address, spent by each
// credential the cluster or the identity provider refused (401): a sign-in,
// a bearer read or a route outside sign-in that takes a bearer. An IPv6
// client also spends the bucket of its /48. An attempt holds a token while
// it runs, so parallel guesses cannot overrun the bucket, and gives it back
// unless it was refused: people who sign in often, or send a malformed
// request, are never limited. Only an address with a refusal outstanding
// keeps a bucket, so successful callers never fill the map.
type signInLimit struct {
	mu   sync.Mutex
	seen map[string]*bucket
	now  func() time.Time // nil: time.Now
}

type bucket struct {
	tokens, burst float64
	at            time.Time // the last take or give: the least recently used goes first
}

// level is b's tokens at now, refilled since b.at.
func (b *bucket) level(now time.Time) float64 {
	return min(b.burst, b.tokens+float64(now.Sub(b.at))/float64(signInEvery))
}

func (l *signInLimit) clock() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

// keys are the buckets addr spends: its own and, for an IPv6 /64, its /48.
func keys(addr string) map[string]float64 {
	k := map[string]float64{addr: signInBurst}
	if p, err := netip.ParsePrefix(addr); err == nil && p.Addr().Is6() && p.Bits() == 64 {
		wide, _ := p.Addr().Prefix(48)
		k[wide.String()] = signInWideBurst
	}
	return k
}

// take holds a token of each of addr's buckets, or says how long until
// every one has one free.
func (l *signInLimit) take(addr string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock()
	if l.seen == nil {
		l.seen = map[string]*bucket{}
	}
	ks := keys(addr)
	var wait time.Duration
	for k := range ks {
		if b := l.seen[k]; b != nil && b.level(now) < 1 {
			wait = max(wait, time.Duration((1-b.level(now))*float64(signInEvery)))
		}
	}
	if wait > 0 {
		return wait, false
	}
	for k, burst := range ks {
		b := l.seen[k]
		if b == nil {
			l.makeRoom(now)
			b = &bucket{tokens: burst, burst: burst, at: now}
			l.seen[k] = b
		}
		b.tokens, b.at = b.level(now)-1, now
	}
	return 0, true
}

// give returns a token take held; a bucket back at its burst is forgotten.
func (l *signInLimit) give(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock()
	for k := range keys(addr) {
		if b := l.seen[k]; b != nil {
			if b.tokens, b.at = b.level(now)+1, now; b.tokens >= b.burst {
				delete(l.seen, k)
			}
		}
	}
}

// makeRoom frees a bucket at the cap: every bucket refilled to its burst,
// else the one closest to it, the least recently used of those. A bucket
// with refusals outstanding is never dropped while a fuller one is held, so
// rotating through many addresses frees no caller that was refused.
// ponytail: one scan of the map per new bucket at the cap; a heap by level
// if signInAddresses grows past what one scan under the lock allows.
func (l *signInLimit) makeRoom(now time.Time) {
	if len(l.seen) < signInAddresses {
		return
	}
	var victim string
	var vOut float64
	var vAt time.Time
	for k, b := range l.seen {
		out := b.burst - b.level(now) // the refusals outstanding
		switch {
		case out <= 0:
			delete(l.seen, k)
		case victim == "" || out < vOut || out == vOut && b.at.Before(vAt):
			victim, vOut, vAt = k, out, b.at
		}
	}
	if len(l.seen) >= signInAddresses {
		delete(l.seen, victim)
	}
}

// statusWriter settles an attempt at the handler's first answer: the
// status it writes, a body (200) or a hijacked connection (an accepted
// upgrade), so a long-lived stream gives its token back when it starts.
type statusWriter struct {
	http.ResponseWriter
	settle  func(code int)
	settled bool
}

func (s *statusWriter) answer(code int) {
	if !s.settled {
		s.settled = true
		s.settle(code)
	}
}

func (s *statusWriter) WriteHeader(code int) {
	s.answer(code)
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.answer(http.StatusOK)
	return s.ResponseWriter.Write(b)
}

func (s *statusWriter) Flush() {
	s.answer(http.StatusOK)
	_ = http.NewResponseController(s.ResponseWriter).Flush()
}

func (s *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	s.answer(http.StatusSwitchingProtocols)
	return http.NewResponseController(s.ResponseWriter).Hijack()
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// admit holds a token of r's client address, or answers 429 with
// Retry-After and logs the refusal with what and the client address
// counted.
func (l *signInLimit) admit(w http.ResponseWriter, r *http.Request, what string) (string, bool) {
	addr := clientAddr(r)
	wait, ok := l.take(addr)
	if !ok {
		secs := strconv.Itoa(int(math.Ceil(wait.Seconds())))
		Refused(r.Context(), r, what, "reason", LimitRefusal, "client_addr", addr)
		w.Header().Set("Retry-After", secs)
		http.Error(w, LimitRefusal+": try again in "+secs+" seconds", http.StatusTooManyRequests)
	}
	return addr, ok
}

// wrap answers 429 with Retry-After, before h runs, once the caller's
// address has had its burst of credentials refused; h's 401 spends the
// token it held.
func (l *signInLimit) wrap(what string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr, ok := l.admit(w, r, what)
		if !ok {
			return
		}
		sw := &statusWriter{ResponseWriter: w, settle: func(code int) {
			if code != http.StatusUnauthorized {
				l.give(addr)
			}
		}}
		h.ServeHTTP(sw, r)
		sw.answer(http.StatusOK) // a handler that wrote nothing answered 200
	})
}

// Limit is h behind the dashboard's per-address limiter, the one its
// sign-ins and bearer reads spend: a 401 from h spends the caller's token,
// and a caller out of tokens is answered 429 before h runs. Every route
// outside sign-in that checks a credential is mounted through it
// (dashboard.Auth.Limit).
func (d *Dashboard) Limit(h http.Handler) http.Handler {
	return d.limit.wrap("dashboard refused a credential", h)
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
