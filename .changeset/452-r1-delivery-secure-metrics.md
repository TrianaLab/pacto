---
"@pacto/k8s-module": patch
"@pacto/operator-chart": patch
---

The delivery promoter and recorder serve metrics with the operator's settings: HTTP/2 off, and `--metrics-secure`, `--metrics-cert-path`, `--metrics-cert-name`, `--metrics-cert-key` and `--enable-http2` as on the operator. The chart value `delivery.metrics.secure` (off by default) serves both over HTTPS, authenticates and authorizes each scrape, grants the promoter and recorder the TokenReview and SubjectAccessReview they need, scrapes the ServiceMonitors with a token and renders a `<fullname>-<namespace>-metrics-reader` ClusterRole to bind your Prometheus to.
