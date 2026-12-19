---
"@pacto/core": patch
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/starter-catalog": minor
---

The http-route and certificate offerings mark `host` tunable, so an environment file sets its own host over the contract's default, still closed against `platform.allowed.domains`; environments that share a cluster each serve a host of their own. The provision gate reads the host another service holds in the environment from that service's environment file. Every Gateway of GatewayClass `pacto` or `pacto-internal` shares one proxy, so a route of its own Gateway whose host, class and listener a route created before it already serves composes nothing and reads `Ready` False with the reason `HostClaimed`, naming that route. Under `platform.gateway.install` the operator also creates GatewayClass `pacto-models`, whose EnvoyProxy merges no Gateways, and the model offerings serve each model on it: Envoy AI Gateway injects its extproc sidecar only into a proxy that belongs to one Gateway.
