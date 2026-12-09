package oci

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// TestPingCacheChecksOncePerRun: every operation of a run with a ping cache
// shares the registry's one answer to the version check, where each
// operation without one checks again; the reads answer the same.
func TestPingCacheChecksOncePerRun(t *testing.T) {
	var pings atomic.Int32
	reg := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			pings.Add(1)
		}
		reg.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	c := NewClient(authn.NewMultiKeychain(), WithInsecureRegistries(host))
	ref := host + "/acme/orders:1.0.0"
	raw := "pactoVersion: \"2.0\"\nservice:\n  name: orders\n  version: 1.0.0\n"
	ct, err := contract.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Push(t.Context(), ref, &contract.Bundle{Contract: ct, RawYAML: []byte(raw), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}}}); err != nil {
		t.Fatal(err)
	}
	reads := func(ctx context.Context) int32 {
		pings.Store(0)
		for range 5 {
			if tags, err := c.ListTags(ctx, host+"/acme/orders"); err != nil || len(tags) != 1 {
				t.Fatalf("%v %v", tags, err)
			}
		}
		return pings.Load()
	}
	without, with := reads(t.Context()), reads(WithPingCache(t.Context()))
	if without < 5 || with != 1 {
		t.Fatalf("version checks for five reads: %d without the cache, %d with it", without, with)
	}
}

// answerTransport answers every request with status, counting them.
type answerTransport struct {
	status int
	err    error
	calls  int
}

func (a *answerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	a.calls++
	if a.err != nil {
		return nil, a.err
	}
	return &http.Response{StatusCode: a.status, Header: http.Header{"Www-Authenticate": {"Bearer realm=x"}}, Body: http.NoBody, Request: req}, nil
}

func get(t *testing.T, rt http.RoundTripper, url string) (*http.Response, error) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	return rt.RoundTrip(req)
}

// TestPingTransportEdges: a challenge is kept and answered over the scheme
// that gave it, the other scheme failing at once; a kept answer expires;
// an error or an undecided status is asked again; any other request goes
// through.
func TestPingTransportEdges(t *testing.T) {
	now := time.Unix(0, 0)
	base := &answerTransport{status: http.StatusUnauthorized}
	rt := pingTransport{base: base, cache: &pingCache{answers: map[string]pingAnswer{}, now: func() time.Time { return now }}}
	for range 2 {
		resp, err := get(t, rt, "http://reg.test/v2/")
		if err != nil || resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") != "Bearer realm=x" {
			t.Fatalf("%+v %v", resp, err)
		}
	}
	if _, err := get(t, rt, "https://reg.test/v2/"); err == nil || base.calls != 1 {
		t.Fatalf("the other scheme: %v after %d calls", err, base.calls)
	}
	now = now.Add(pingTTL)
	if _, _ = get(t, rt, "https://reg.test/v2/"); base.calls != 2 {
		t.Fatalf("an expired answer was kept: %d calls", base.calls)
	}
	_, _ = get(t, rt, "https://reg.test/v2/acme/tags/list")
	for _, b := range []*answerTransport{{status: http.StatusInternalServerError}, {err: errors.New("down")}} {
		rt.base = b
		_, _ = get(t, rt, "http://other.test/v2/")
		_, _ = get(t, rt, "http://other.test/v2/")
		if b.calls != 2 {
			t.Fatalf("an undecided answer was kept: %d calls", b.calls)
		}
	}
	if base.calls != 3 {
		t.Fatalf("a request that is no version check was not sent: %d calls", base.calls)
	}
}

// TestClientTransport: without a ping cache a client's requests go through
// its own transport; with one, through the cache over it, or over the
// default transport when it has none.
func TestClientTransport(t *testing.T) {
	own := &answerTransport{status: http.StatusOK}
	ctx := WithPingCache(t.Context())
	if NewClient(nil).Transport(t.Context()) != nil || NewClient(nil, WithTransport(own)).Transport(t.Context()) != own {
		t.Fatal("without a cache the client's own transport is not used")
	}
	if pt, ok := NewClient(nil, WithTransport(own)).Transport(ctx).(pingTransport); !ok || pt.base != own {
		t.Fatalf("%+v", pt)
	}
	if pt, ok := NewClient(nil).Transport(ctx).(pingTransport); !ok || pt.base != remote.DefaultTransport {
		t.Fatalf("%+v", pt)
	}
}
