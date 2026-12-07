package oci

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/v1/remote"
)

// pingTTL is how long a registry's answer to the version check is reused.
const pingTTL = time.Minute

type pingCacheKey struct{}

// WithPingCache is ctx remembering each registry's answer to the version
// check (GET /v2/) every registry operation starts with: the scheme that
// answered and the challenge, for a minute. One command reads and writes a
// registry hundreds of times, and over a slow link each check costs a round
// trip, two for a plain-HTTP host (https is tried first). A short-lived
// command keeps one; the answer is never shared across contexts.
func WithPingCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, pingCacheKey{}, &pingCache{answers: map[string]pingAnswer{}, now: time.Now})
}

type pingCache struct {
	mu      sync.Mutex
	answers map[string]pingAnswer // by host
	now     func() time.Time
}

// pingAnswer is the version check a host answered: over which scheme, with
// which status and challenge headers, and when.
type pingAnswer struct {
	scheme string
	status int
	header http.Header
	at     time.Time
}

// pingTransport answers the version check from the cache when the host
// answered one within pingTTL, and sends every other request through base.
type pingTransport struct {
	base  http.RoundTripper
	cache *pingCache
}

func (t pingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.URL.Path != "/v2/" {
		return t.base.RoundTrip(req)
	}
	host := req.URL.Host
	t.cache.mu.Lock()
	a, ok := t.cache.answers[host]
	t.cache.mu.Unlock()
	if ok && t.cache.now().Sub(a.at) < pingTTL {
		if a.scheme != req.URL.Scheme {
			// The scheme that answered wins the race the check runs between
			// https and http, as it did the first time.
			return nil, fmt.Errorf("%s answers over %s", host, a.scheme)
		}
		return &http.Response{Status: http.StatusText(a.status), StatusCode: a.status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
			Header: a.header.Clone(), Body: http.NoBody, Request: req}, nil
	}
	resp, err := t.base.RoundTrip(req)
	// Only an answer that decides the handshake is kept: open (200) or a
	// challenge (401). Anything else is asked again.
	if err == nil && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusUnauthorized) {
		t.cache.mu.Lock()
		t.cache.answers[host] = pingAnswer{scheme: req.URL.Scheme, status: resp.StatusCode, header: resp.Header.Clone(), at: t.cache.now()}
		t.cache.mu.Unlock()
	}
	return resp, err
}

// Transport is what the client's requests made with ctx go through: its
// own transport (nil is remote.DefaultTransport), answering version checks
// from ctx's ping cache when ctx has one (WithPingCache). A caller that
// wraps the transport of one request wraps this one.
func (c *Client) Transport(ctx context.Context) http.RoundTripper {
	pc, _ := ctx.Value(pingCacheKey{}).(*pingCache)
	if pc == nil {
		return c.transport
	}
	base := c.transport
	if base == nil {
		base = remote.DefaultTransport
	}
	return pingTransport{base: base, cache: pc}
}
