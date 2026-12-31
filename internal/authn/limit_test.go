package authn

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func tokenAttempt(h http.Handler, token, remote string, xff ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "https://dash.example/auth/token", strings.NewReader(`{"token":"`+token+`"}`))
	r.Header.Set("Origin", "https://dash.example")
	r.RemoteAddr = remote
	for _, x := range xff {
		r.Header.Add("X-Forwarded-For", x)
	}
	return serve(h, r)
}

// TestTokenSignInIsRateLimited: each address gets a burst of failed token
// sign-ins, then 429 with Retry-After before any TokenReview runs; another
// address is untouched and a good token is never what uses the budget up.
func TestTokenSignInIsRateLimited(t *testing.T) {
	f := &bearerFake{}
	h := bearerDashboard(f).Routes()
	for range 2 * signInBurst {
		expect(t, tokenAttempt(h, "good", "203.0.113.9:1").Code == http.StatusNoContent, "a good token is never limited")
	}
	for i := range signInBurst {
		expect(t, tokenAttempt(h, "bad", "203.0.113.7:1").Code == http.StatusUnauthorized, "attempt %d is reviewed", i)
	}
	calls := f.calls
	rec := tokenAttempt(h, "good", "203.0.113.7:2")
	secs, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	expect(t, rec.Code == http.StatusTooManyRequests && err == nil && secs > 0 && secs <= int(signInEvery/time.Second),
		"over the burst: %d Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	expect(t, f.calls == calls, "a limited attempt runs no TokenReview")
	expect(t, tokenAttempt(h, "bad", "203.0.113.8:1").Code == http.StatusUnauthorized, "another address keeps its budget")
}

// TestSignInLimitRefills: a refused address gets one attempt back every
// signInEvery, and never more than the burst.
func TestSignInLimitRefills(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &signInLimit{now: func() time.Time { return now }}
	for range signInBurst {
		_, ok := l.take("a")
		expect(t, ok, "within the burst")
	}
	wait, ok := l.take("a")
	expect(t, !ok && wait == signInEvery, "over the burst: %v %v", wait, ok)
	now = now.Add(signInEvery)
	_, ok = l.take("a")
	expect(t, ok, "one attempt back after signInEvery")
	now = now.Add(time.Hour)
	for range signInBurst {
		_, ok := l.take("a")
		expect(t, ok, "the bucket refills to the burst")
	}
	_, ok = l.take("a")
	expect(t, !ok, "and no further")
}

// TestLimiterKeysOnRemoteAddrWithoutTrustedProxy: a peer on a public address
// is keyed by that address whatever X-Forwarded-For says; a peer on a private
// or loopback address is the cluster's proxy, so the last hop it appended
// names the client. An IPv6 client is keyed by its /64.
func TestLimiterKeysOnRemoteAddrWithoutTrustedProxy(t *testing.T) {
	req := func(remote string, xff ...string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
		r.RemoteAddr = remote
		for _, x := range xff {
			r.Header.Add("X-Forwarded-For", x)
		}
		return r
	}
	for _, c := range []struct {
		r    *http.Request
		want string
	}{
		{req("198.51.100.4:5555", "10.0.0.1"), "198.51.100.4"},
		{req("198.51.100.4:5555"), "198.51.100.4"},
		{req("10.42.0.7:4444", "1.1.1.1, 198.51.100.9"), "198.51.100.9"},
		{req("10.42.0.7:4444", "1.1.1.1", "198.51.100.9"), "198.51.100.9"},
		{req("127.0.0.1:4444", "not-an-ip"), "127.0.0.1"},
		{req("10.42.0.7:4444"), "10.42.0.7"},
		{req("[2001:db8:1:2:3:4:5:6]:443"), "2001:db8:1:2::/64"},
	} {
		if got := clientAddr(c.r); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.r.RemoteAddr, c.r.Header.Values("X-Forwarded-For"), got, c.want)
		}
	}
	l := &signInLimit{}
	for i := range signInAddresses + 1 {
		l.take(strconv.Itoa(i))
	}
	expect(t, len(l.seen) <= signInAddresses, "the limiter holds at most %d addresses: %d", signInAddresses, len(l.seen))
}

// TestRefusedAddressStaysRefusedPastTheCap: a caller rotating through more
// addresses than the limiter remembers, each with one refused guess, never
// frees an address that used its burst up.
func TestRefusedAddressStaysRefusedPastTheCap(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &signInLimit{now: func() time.Time { return now }}
	for range signInBurst {
		l.take("198.51.100.1")
	}
	for i := range signInAddresses + 10 {
		l.take("10." + strconv.Itoa(i>>16&255) + "." + strconv.Itoa(i>>8&255) + "." + strconv.Itoa(i&255))
	}
	_, ok := l.take("198.51.100.1")
	expect(t, !ok, "the refused address was forgotten after %d other addresses", signInAddresses+10)
	expect(t, len(l.seen) <= signInAddresses, "the limiter holds at most %d buckets: %d", signInAddresses, len(l.seen))
}

// TestAcceptedAttemptsKeepNoBucket: an attempt whose credential was
// accepted gives its token back and leaves nothing behind.
func TestAcceptedAttemptsKeepNoBucket(t *testing.T) {
	l := &signInLimit{}
	for i := range 100 {
		addr := "198.51.100." + strconv.Itoa(i)
		if i%2 == 1 {
			addr = "2001:db8:" + strconv.Itoa(i) + "::/64"
		}
		_, ok := l.take(addr)
		expect(t, ok, "attempt %d", i)
		l.give(addr)
	}
	expect(t, len(l.seen) == 0, "accepted attempts left %d buckets", len(l.seen))
}

// TestRotatingSlash64sInOneSlash48IsRefused: an IPv6 caller spreading its
// guesses over the /64s of its /48 is refused once the /48 has had its
// burst refused, and another /48 keeps its budget.
func TestRotatingSlash64sInOneSlash48IsRefused(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &signInLimit{now: func() time.Time { return now }}
	refused := -1
	for i := range 1000 {
		if _, ok := l.take("2001:db8:7:" + strconv.FormatInt(int64(i), 16) + "::/64"); !ok {
			refused = i
			break
		}
	}
	expect(t, refused == signInWideBurst, "rotating /64s in one /48 was refused after %d attempts, want %d", refused, signInWideBurst)
	_, ok := l.take("2001:db8:8::/64")
	expect(t, ok, "another /48 keeps its budget")
}

// TestLimitRefusalLogNamesTheClient: the limiter's refusal log line names
// the client address it counted, the one the live scan judges.
func TestLimitRefusalLogNamesTheClient(t *testing.T) {
	logs := &strings.Builder{}
	h := bearerDashboard(&bearerFake{}).Routes()
	for range signInBurst + 1 {
		r := httptest.NewRequest(http.MethodPost, "https://dash.example/auth/token", strings.NewReader(`{"token":"bad"}`))
		r.RemoteAddr, r.Header["X-Forwarded-For"] = "10.42.0.7:1", []string{"198.51.100.20"}
		r.Header.Set("Origin", "https://dash.example")
		serve(h, logged(r, logs))
	}
	has(t, logs, "reason=\""+LimitRefusal+"\"", "client_addr=198.51.100.20")
}

// TestEveryCredentialCheckSpendsOneLimiter: a bearer read, a route outside
// sign-in that takes a bearer (Limit) and the token sign-in spend one
// bucket per address: a refused bearer is answered 429 past the burst before
// any review runs, an accepted one never uses the burst up, and a stream
// that answers gives its token back when it starts.
func TestEveryCredentialCheckSpendsOneLimiter(t *testing.T) {
	f := &bearerFake{}
	d := bearerDashboard(f)
	mw := d.Middleware(echo(&State{}))
	for range 2 * signInBurst {
		expect(t, serve(mw, bearerReq(http.MethodGet, "/api/backstage/x", "good")).Code == http.StatusTeapot, "a good bearer is never limited")
	}
	for i := range signInBurst {
		expect(t, serve(mw, bearerReq(http.MethodGet, "/api/fleet/federation", "bad")).Code == http.StatusUnauthorized, "bad bearer %d is reviewed", i)
	}
	calls := f.calls
	rec := serve(mw, bearerReq(http.MethodGet, "/api/backstage/x", "good"))
	expect(t, rec.Code == http.StatusTooManyRequests && rec.Header().Get("Retry-After") != "", "past the burst: %d", rec.Code)
	expect(t, f.calls == calls, "a limited bearer runs no review")
	outside := d.Limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	expect(t, serve(outside, bearerReq(http.MethodPost, "/mcp", "bad")).Code == http.StatusTooManyRequests, "an outside route shares the bucket")
	expect(t, tokenAttempt(d.Routes(), "good", "192.0.2.1:1").Code == http.StatusTooManyRequests, "and the token sign-in too")

	other := func() *http.Request {
		r := bearerReq(http.MethodGet, "/mcp", "x")
		r.RemoteAddr = "198.51.100.3:1"
		return r
	}
	stream := d.Limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.NewResponseController(w).Flush() }))
	for range 2 * signInBurst {
		expect(t, serve(stream, other()).Code == http.StatusOK, "a stream that answers is never limited")
	}
}
