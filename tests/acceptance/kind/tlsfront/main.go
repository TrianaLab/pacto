// Command tlsfront serves https://-listen with the certificate -cert and
// -key and forwards every request to the plain HTTP address -to. The
// federation kind scenario puts it in front of a child installation's
// port-forwarded dashboard, since a pacto-installation source reads its
// child over https only.
//
// ponytail: one upstream, no timeouts beyond the defaults; it lives only
// for one kind run on the runner's loopback.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8443", "the https address to serve")
	to := flag.String("to", "", "the plain HTTP URL every request is forwarded to")
	cert := flag.String("cert", "", "the serving certificate (PEM)")
	key := flag.String("key", "", "its private key (PEM)")
	flag.Parse()
	upstream, err := url.Parse(*to)
	if err != nil || upstream.Host == "" {
		log.Fatalf("-to %q is no URL", *to)
	}
	srv := &http.Server{Addr: *listen, Handler: httputil.NewSingleHostReverseProxy(upstream), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(*cert, *key))
}
