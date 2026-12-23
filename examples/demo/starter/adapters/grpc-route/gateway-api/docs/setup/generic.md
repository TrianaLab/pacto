# Set up grpc-route-gateway-api on any cluster

The gatewayApi adapter composes a Gateway API GRPCRoute per route, behind a
Gateway of its own or the shared Gateway of a gateway service. Any
conformant Gateway API implementation that serves GRPCRoute serves it.

1. Run a Gateway API implementation that serves GRPCRoute and the
   GatewayClasses `pacto` (public) and `pacto-internal` (inside the cluster
   only). With `platform.gateway.install` the Pacto operator chart installs
   Envoy Gateway and both classes.

2. List the domains routes may use in `platform.allowed.domains` of the
   Pacto operator chart, installed as release `pacto-operator` in
   `pacto-operator-system`: the Composition reads them from the ConfigMap
   `pacto-operator-idp-allowed` the chart renders there.

3. Apply the `grpc-route-gateway-api` Configuration package of this
   catalog. It depends on the `grpc-route` package, which installs the
   interface's XRD.

## Check the setup

```bash
kubectl get gatewayclass pacto pacto-internal
kubectl get crd grpcroutes.gateway.networking.k8s.io
```
