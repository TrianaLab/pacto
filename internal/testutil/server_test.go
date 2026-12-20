package testutil

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestUniqueServerNeverReusesAnAddress: a server started on the port of an
// earlier one is dropped and another started.
func TestUniqueServerNeverReusesAnAddress(t *testing.T) {
	first := NewServer(t, http.NotFoundHandler())
	addr := first.Listener.Addr().String()
	first.Close()
	reused := 0
	srv := UniqueServer(t, func() *httptest.Server {
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		if reused == 0 {
			l, err := net.Listen("tcp", addr)
			if err != nil {
				t.Skipf("the port was taken meanwhile: %v", err)
			}
			_ = srv.Listener.Close()
			srv.Listener = l
		}
		reused++
		srv.Start()
		return srv
	})
	if got := srv.Listener.Addr().String(); got == addr || reused < 2 {
		t.Fatalf("handed out %s again (%d servers started)", got, reused)
	}
}
