package oci_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/trianalab/pacto/v4/pkg/oci"
)

// TestRegistryClientNegotiatesHybridPostQuantum: a registry read through
// Pacto's client and the transport it defaults to negotiates the hybrid
// X25519MLKEM768 key exchange; only the test's root is added (sec-c P13b).
func TestRegistryClientNegotiatesHybridPostQuantum(t *testing.T) {
	var got atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.Store(r.TLS.CurveID)
		http.NotFound(w, r)
	}))
	defer srv.Close()
	tr := remote.DefaultTransport.(*http.Transport).Clone()
	if tr.TLSClientConfig == nil {
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	tr.TLSClientConfig.RootCAs = srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	c := oci.NewClient(authn.NewMultiKeychain(), oci.WithTransport(tr))
	_, _ = c.Resolve(t.Context(), strings.TrimPrefix(srv.URL, "https://")+"/acme/payments:1.0.0")
	if c, ok := got.Load().(tls.CurveID); !ok || c != tls.X25519MLKEM768 {
		t.Errorf("the registry client negotiated %v, want X25519MLKEM768", got.Load())
	}
}
