package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSinkRecordsEveryRequest(t *testing.T) {
	var log bytes.Buffer
	srv := httptest.NewServer(sink(&log))
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/private-ip", "application/json", strings.NewReader(`{"input":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "{}" {
		t.Errorf("sink answered %q, want {}", body)
	}
	if log.String() != "HIT POST /private-ip\n" {
		t.Errorf("sink logged %q", log.String())
	}
}

func TestResolvePrintsTheAddresses(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"resolve", "localhost"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "127.0.0.1") && !strings.Contains(out.String(), "::1") {
		t.Errorf("localhost resolved to %q", out.String())
	}
}

func TestRunRefusesAnUnknownRole(t *testing.T) {
	for _, args := range [][]string{nil, {"sink"}, {"child", "x"}} {
		if err := run(args, io.Discard); err == nil {
			t.Errorf("run(%q) = nil, want an error", args)
		}
	}
}
