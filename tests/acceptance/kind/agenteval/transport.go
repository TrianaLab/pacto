package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// retryDelays are the waits between the attempts of retrying: 6 retries
// over about 90 s, long enough to ride out an apiserver or etcd restart
// (run 10's TLS handshake timeouts lasted minutes, not seconds).
var retryDelays = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second}

// retrying is the grader's REST transport: it sends a request again while
// the apiserver did not answer it, up to len(delays) times. Any verb is
// sent again when the request was never sent (a dial error or a TLS
// handshake timeout); a GET or DELETE also on a cut connection
// (transportError), a 429 or a 503, since sending it twice changes nothing.
// After the bound it returns what the last attempt got, so every path
// reads it as today: an error, so unknown.
type retrying struct {
	next   http.RoundTripper
	delays []time.Duration
}

func (t retrying) RoundTrip(req *http.Request) (*http.Response, error) {
	for try := 0; ; try++ {
		res, err := t.next.RoundTrip(req)
		if try >= len(t.delays) || !retryable(req, res, err) {
			return res, err
		}
		if req.Body != nil && req.Body != http.NoBody {
			if req.GetBody == nil {
				return res, err
			}
			body, berr := req.GetBody()
			if berr != nil {
				return res, err
			}
			req = req.Clone(req.Context())
			req.Body = body
		}
		if res != nil {
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
		}
		select {
		case <-req.Context().Done():
			return nil, errors.Join(req.Context().Err(), err)
		case <-time.After(t.delays[try]):
		}
	}
}

// retryable says req may be sent again after it got res or err.
func retryable(req *http.Request, res *http.Response, err error) bool {
	if err != nil && neverSent(err) {
		return true
	}
	if req.Method != http.MethodGet && req.Method != http.MethodDelete {
		return false
	}
	if err != nil {
		return transportError(err)
	}
	return res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable
}

// neverSent says err came before the request left: a dial error or a TLS
// handshake timeout (net/http's error type for it is unexported).
func neverSent(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial" || strings.Contains(err.Error(), "TLS handshake timeout")
}
