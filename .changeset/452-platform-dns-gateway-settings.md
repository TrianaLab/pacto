---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/starter-catalog": patch
---

Under profile platform the operator chart gives the external-dns and Envoy Gateway it installs the settings a provider or an extension needs. `platform.externalDNS.env` and `platform.externalDNS.extraArgs` reach the external-dns container, so a provider that reads its environment or its flags (such as `coredns` with `ETCD_URLS`, or `rfc2136` with its host and zone) uses the packaged external-dns. An environment variable read from a Secret is a static credential and is refused, as are the flags the chart sets itself (provider, sources, domain filters, policy, registry and owner ID). `platform.gateway.rateLimit`, `platform.gateway.extensionManager` and `platform.gateway.extensionApis` become the rate limit, extension server and extension APIs of Envoy Gateway's configuration, so the model offering's Envoy AI Gateway adapter runs on the Envoy Gateway the chart installs; a change rolls the Envoy Gateway pod. The operator takes them as `--idp-gateway-values`. Each setting needs its install value, the schema closes each one to the upstream fields, and a settings block that sets `platform.gateway.extensionManager` needs a person: the extension server may rewrite every route. The dns-record and model adapters' setup steps show both.
