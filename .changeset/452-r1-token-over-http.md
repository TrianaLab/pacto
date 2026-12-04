---
"@pacto/core": patch
---

A child installation (`pacto-installation` source) or an OpenCost source whose URL is plain `http://` no longer receives its token unless the host is a loopback address or, from inside a cluster, an in-cluster Service name (`http://<service>.<namespace>.svc:<port>`), the rule Backstage sources already follow. Such a source now reads as unavailable with the reason, and no request is sent; use `https://` or the in-cluster Service name. A child or OpenCost answer larger than its bound (16 MiB and 8 MiB) is refused with the bound named instead of being read as malformed.
