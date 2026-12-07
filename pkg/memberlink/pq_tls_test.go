package memberlink

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// TestMemberLinkNegotiatesHybridPostQuantum: the member's own dial to the
// hub negotiates the hybrid X25519MLKEM768 key exchange (sec-c P13b).
func TestMemberLinkNegotiatesHybridPostQuantum(t *testing.T) {
	got := make(chan tls.CurveID, 1)
	srv := httptest.NewTLSServer(websocket.Server{
		Handshake: func(_ *websocket.Config, r *http.Request) error { got <- r.TLS.CurveID; return nil },
		Handler:   func(ws *websocket.Conn) { _ = ws.Close() },
	})
	defer srv.Close()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	_, _ = newTestMember(srv.URL, roots, nil).session(t.Context(), hubURL(t, srv.URL))
	select {
	case c := <-got:
		if c != tls.X25519MLKEM768 {
			t.Errorf("the member link negotiated %s, want X25519MLKEM768", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the member never reached the hub")
	}
}
