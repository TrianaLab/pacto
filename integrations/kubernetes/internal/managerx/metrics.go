/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package managerx holds what the operator and the delivery binaries share
// about their controller-runtime managers: one metrics server configuration,
// so neither serves metrics with HTTP/2 on or without authentication when the
// other does not.
package managerx

import (
	"crypto/tls"
	"flag"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

// Metrics is a manager's metrics server configuration.
type Metrics struct {
	Addr                        string
	Secure, HTTP2               bool
	CertPath, CertName, CertKey string
}

// Bind registers the metrics flags on fs.
func (m *Metrics) Bind(fs *flag.FlagSet) {
	fs.StringVar(&m.Addr, "metrics-bind-address", ":8080", "The address the metrics endpoint binds to. "+
		"Use :8443 for HTTPS or :8080 for HTTP, or set to 0 to disable the metrics service.")
	fs.BoolVar(&m.Secure, "metrics-secure", false,
		"If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=true to enable HTTPS.")
	fs.StringVar(&m.CertPath, "metrics-cert-path", "",
		"The directory that contains the metrics server certificate.")
	fs.StringVar(&m.CertName, "metrics-cert-name", "tls.crt", "The name of the metrics server certificate file.")
	fs.StringVar(&m.CertKey, "metrics-cert-key", "tls.key", "The name of the metrics server key file.")
	fs.BoolVar(&m.HTTP2, "enable-http2", false,
		"If set, HTTP/2 will be enabled for the metrics server")
}

// Options are the metrics server options: TLS with Go's default key
// exchange, which negotiates the hybrid X25519MLKEM768, and every request
// authenticated and authorized (TokenReview and SubjectAccessReview) when
// Secure. HTTP/2 stays off unless HTTP2, for the HTTP/2 Stream Cancellation
// and Rapid Reset CVEs (GHSA-qppj-fm5r-hxr3, GHSA-4374-p667-p6c8). Without a
// CertPath controller-runtime serves a self-signed certificate; mount a
// managed one (cert-manager, for one) in production.
func (m Metrics) Options() metricsserver.Options {
	log := ctrl.Log.WithName("metrics")
	opts := metricsserver.Options{BindAddress: m.Addr, SecureServing: m.Secure}
	if !m.HTTP2 {
		opts.TLSOpts = append(opts.TLSOpts, func(c *tls.Config) {
			log.Info("Disabling HTTP/2")
			c.NextProtos = []string{"http/1.1"}
		})
	}
	if m.Secure {
		opts.FilterProvider = filters.WithAuthenticationAndAuthorization
	}
	if m.CertPath != "" {
		log.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", m.CertPath, "metrics-cert-name", m.CertName, "metrics-cert-key", m.CertKey)
		opts.CertDir, opts.CertName, opts.KeyName = m.CertPath, m.CertName, m.CertKey
	}
	return opts
}
