package cli

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"k8s.io/client-go/rest"
)

// TestPodLogReader: the log subresource read with the caller's config, the
// tail asked for, and a refusal said with its status.
func TestPodLogReader(t *testing.T) {
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/namespaces/preview-1/pods/web-0/log" && r.URL.Query().Get("tailLines") == "5" {
			_, _ = w.Write([]byte("one\ntwo\n"))
			return
		}
		if strings.Contains(r.URL.Path, "/cut/") { // a body cut short: the read fails
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("on"))
			c, _, _ := w.(http.Hijacker).Hijack()
			_ = c.Close()
			return
		}
		http.Error(w, "no", http.StatusForbidden)
	}))
	defer srv.Close()
	read := podLogReader(&rest.Config{Host: srv.URL})
	if got, err := read(context.Background(), "preview-1", "web-0", 5); err != nil || got != "one\ntwo\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := read(context.Background(), "other", "web-0", 5); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("refused: %v", err)
	}
	if _, err := read(context.Background(), "cut", "web-0", 5); err == nil {
		t.Fatal("cut short: no error")
	}
	if _, err := podLogReader(&rest.Config{Host: "http://127.0.0.1:1"})(context.Background(), "a", "b", 1); err == nil {
		t.Fatal("unreachable: no error")
	}
	if _, err := podLogReader(&rest.Config{Host: srv.URL, TLSClientConfig: rest.TLSClientConfig{CAFile: "/nonexistent"}})(context.Background(), "a", "b", 1); err == nil {
		t.Fatal("bad TLS config: no error")
	}
	if _, err := podLogReader(&rest.Config{Host: "http://\x7f"})(context.Background(), "a", "b", 1); err == nil {
		t.Fatal("bad host: no error")
	}
}
