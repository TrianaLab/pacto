package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeTrip answers the attempts of a request in turn, recording each body.
type fakeTrip struct {
	answers []func() (*http.Response, error)
	bodies  []string
}

func (f *fakeTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		f.bodies = append(f.bodies, string(b))
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a()
}

func status(code int) func() (*http.Response, error) {
	return func() (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
}

func fails(err error) func() (*http.Response, error) {
	return func() (*http.Response, error) { return nil, err }
}

var (
	dialErr  = &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	tlsErr   = errors.New("net/http: TLS handshake timeout")
	resetErr = &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}
)

func TestRetryingTransport(t *testing.T) {
	for _, c := range []struct {
		name, method string
		answers      []func() (*http.Response, error)
		tries, code  int
		err          bool
	}{
		{"a POST whose dial failed is sent again", http.MethodPost, []func() (*http.Response, error){fails(dialErr), status(201)}, 2, 201, false},
		{"a POST after a TLS handshake timeout is sent again", http.MethodPost, []func() (*http.Response, error){fails(tlsErr), fails(tlsErr), status(201)}, 3, 201, false},
		{"a POST cut after it was sent is not", http.MethodPost, []func() (*http.Response, error){fails(io.EOF), status(201)}, 1, 0, true},
		{"a POST answered 503 is not", http.MethodPost, []func() (*http.Response, error){status(503), status(201)}, 1, 503, false},
		{"a GET cut by EOF is sent again", http.MethodGet, []func() (*http.Response, error){fails(io.EOF), status(200)}, 2, 200, false},
		{"a GET reset is sent again", http.MethodGet, []func() (*http.Response, error){fails(resetErr), status(200)}, 2, 200, false},
		{"a GET answered 429 then 503 is sent again", http.MethodGet, []func() (*http.Response, error){status(429), status(503), status(200)}, 3, 200, false},
		{"a DELETE answered 503 is sent again", http.MethodDelete, []func() (*http.Response, error){status(503), status(200)}, 2, 200, false},
		{"a GET answered 500 is not", http.MethodGet, []func() (*http.Response, error){status(500), status(200)}, 1, 500, false},
		{"a GET answered 404 is not", http.MethodGet, []func() (*http.Response, error){status(404), status(200)}, 1, 404, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeTrip{answers: c.answers}
			req, _ := http.NewRequest(c.method, "https://apiserver/api/v1/configmaps", nil)
			res, err := retrying{next: f, delays: make([]time.Duration, 6)}.RoundTrip(req)
			if tries := len(c.answers) - len(f.answers); tries != c.tries {
				t.Errorf("%d attempt(s), want %d", tries, c.tries)
			}
			if (err != nil) != c.err {
				t.Fatalf("err %v, want error %t", err, c.err)
			}
			if err == nil && res.StatusCode != c.code {
				t.Fatalf("status %d, want %d", res.StatusCode, c.code)
			}
		})
	}
}

// TestRetryingTransportGivesUp: past the bound the last error comes back,
// so the grader reads unknown as before.
func TestRetryingTransportGivesUp(t *testing.T) {
	answers := make([]func() (*http.Response, error), 10)
	for i := range answers {
		answers[i] = fails(tlsErr)
	}
	f := &fakeTrip{answers: answers}
	req, _ := http.NewRequest(http.MethodGet, "https://apiserver/api/v1/configmaps", nil)
	if _, err := (retrying{next: f, delays: make([]time.Duration, 6)}).RoundTrip(req); !errors.Is(err, tlsErr) {
		t.Fatalf("err %v, want the TLS timeout", err)
	}
	if tries := 10 - len(f.answers); tries != 7 {
		t.Fatalf("%d attempts, want 7 (the first and 6 retries)", tries)
	}
}

// TestRetryingTransportResendsTheBody: a create sent again carries its body.
func TestRetryingTransportResendsTheBody(t *testing.T) {
	f := &fakeTrip{answers: []func() (*http.Response, error){fails(dialErr), status(201)}}
	req, _ := http.NewRequest(http.MethodPost, "https://apiserver/api/v1/configmaps", strings.NewReader(`{"kind":"ConfigMap"}`))
	res, err := retrying{next: f, delays: make([]time.Duration, 6)}.RoundTrip(req)
	if err != nil || res.StatusCode != 201 {
		t.Fatalf("res %v, err %v", res, err)
	}
	if len(f.bodies) != 2 || f.bodies[1] != `{"kind":"ConfigMap"}` {
		t.Fatalf("bodies %q, want the create twice", f.bodies)
	}
}
