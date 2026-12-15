---
"@pacto/starter-catalog": minor
---

The grpc-route offering marks `host` tunable as http-route does, so an environment file sets its own host over the contract's default, still closed against `platform.allowed.domains`. A gRPC route of its own Gateway whose host, class and listener a gRPC route created before it already serves composes nothing and reads `Ready` False with the reason `HostClaimed`, naming that route, instead of sharing a listener on the merged proxy.
