# Set up gateway-gateway-api on any cluster

The gatewayApi adapter composes one Gateway API Gateway per gateway
service, which the routes of many services attach to. Any conformant
Gateway API implementation serves it.

1. Run a Gateway API implementation that serves the GatewayClasses `pacto`
   (public) and `pacto-internal` (inside the cluster only). With
   `platform.gateway.install` the Pacto operator chart installs Envoy
   Gateway and both classes.

2. List the domains listeners may serve in `platform.allowed.domains` of
   the Pacto operator chart, installed as release `pacto-operator` in
   `pacto-operator-system`: the Composition reads them from the ConfigMap
   `pacto-operator-idp-allowed` the chart renders there.

3. For `dns.record`, run external-dns with its CRD source
   (`platform.externalDNS.install` in the Pacto operator chart).

4. Apply the `gateway-gateway-api` Configuration package of this catalog.
   It depends on the `gateway` package, which installs the interface's XRD.

## Check the setup

```bash
kubectl get gatewayclass pacto pacto-internal
kubectl -n pacto-operator-system get configmap pacto-operator-idp-allowed
```
