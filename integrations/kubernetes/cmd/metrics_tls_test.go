/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"testing"
	"time"

	"k8s.io/client-go/rest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

// TestMetricsServerNegotiatesHybridPostQuantum: the operator's metrics
// server, built from the options the manager runs with and served by
// controller-runtime with its self-signed certificate, negotiates the hybrid
// X25519MLKEM768 key exchange with HTTP/2 off and on (sec-c P13b).
func TestMetricsServerNegotiatesHybridPostQuantum(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		opts := metricsOptions(&options{metricsAddr: "127.0.0.1:0", secureMetrics: true, enableHTTP2: http2})
		if opts.FilterProvider == nil || !opts.SecureServing {
			t.Fatalf("--metrics-secure serves no authenticated TLS: %+v", opts)
		}
		opts.FilterProvider = nil // authentication acts on requests, after the handshake
		srv, err := metricsserver.NewServer(opts, &rest.Config{}, http.DefaultClient)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- srv.Start(ctx) }()
		bound := srv.(interface{ GetBindAddr() string })
		addr := ""
		for end := time.Now().Add(10 * time.Second); addr == "" && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			addr = bound.GetBindAddr()
		}
		// The certificate is self-signed: only the key exchange is checked.
		//nolint:gosec // a self-signed test certificate
		conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12})
		if err != nil {
			cancel()
			t.Fatalf("http2 %v: %v", http2, err)
		}
		if got := conn.ConnectionState().CurveID; got != tls.X25519MLKEM768 {
			t.Errorf("http2 %v: the metrics server negotiated %s, want X25519MLKEM768", http2, got)
		}
		_ = conn.Close()
		cancel()
		<-done
	}
}
