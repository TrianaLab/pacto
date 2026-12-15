# Set up model-envoy-ai-gateway on any cluster

1. Install Envoy Gateway with its rate limit service failing closed, so a
   call is refused when the quota cannot be checked:

   ```bash
   helm install eg oci://docker.io/envoyproxy/gateway-helm -n envoy-gateway-system --create-namespace \
     --set config.envoyGateway.rateLimit.backend.type=Redis \
     --set config.envoyGateway.rateLimit.backend.redis.url=<redis host:port> \
     --set config.envoyGateway.rateLimit.failClosed=true
   ```

2. Install Envoy AI Gateway:

   ```bash
   helm install aieg-crd oci://docker.io/envoyproxy/ai-gateway-crds-helm --version v1.3.0 -n envoy-ai-gateway-system --create-namespace
   helm install aieg oci://docker.io/envoyproxy/ai-gateway-helm --version v1.3.0 -n envoy-ai-gateway-system
   ```

   Envoy Gateway must call it as its extension server and serve the
   Backend API: add the values of
   https://github.com/envoyproxy/ai-gateway/blob/v1.3.0/manifests/envoy-gateway-values.yaml
   (`config.envoyGateway.extensionApis.enableBackend` and
   `config.envoyGateway.extensionManager`) to the Envoy Gateway install of
   step 1. Without them the gateway never accepts a model's route.

   When the Pacto operator chart installs Envoy Gateway
   (`platform.gateway.install`), skip the install of step 1 and give that
   Envoy Gateway the same settings through the chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.gateway.rateLimit.backend.type=Redis \
     --set platform.gateway.rateLimit.backend.redis.url=<redis host:port> \
     --set platform.gateway.rateLimit.failClosed=true \
     --set platform.gateway.extensionApis.enableBackend=true \
     --set-json 'platform.gateway.extensionManager=<extensionManager of envoy-gateway-values.yaml, as JSON>'
   ```

3. Sync the provider key into the namespace of each service that claims a
   provider model with the secrets-store offering, as the Secret the
   offering's binding names in `providerAuthRef` (key `apiKey`).

4. List the models this installation's environments may claim in the
   Pacto operator chart, for example
   `--set 'platform.allowed.models={claude-sonnet-4-5}'`. A model left
   out is refused there.

## Check the setup

```bash
kubectl get crd aigatewayroutes.aigateway.envoyproxy.io backendtrafficpolicies.gateway.envoyproxy.io
```

When the CRDs answer, mark the readiness claim `setup-ai-gateway` done.

Each model runs on a Gateway of its own on GatewayClass `pacto-models`,
which the Pacto operator creates under profile platform. The class merges no
Gateways: Envoy AI Gateway injects its extproc sidecar only into a proxy
that belongs to one Gateway. To bring your own Envoy Gateway, create
`pacto-models` with an EnvoyProxy that leaves `mergeGateways` unset.
