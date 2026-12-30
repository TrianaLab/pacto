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
