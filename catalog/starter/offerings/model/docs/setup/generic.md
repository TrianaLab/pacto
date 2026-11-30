# Set up model on any cluster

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
   helm install aieg oci://docker.io/envoyproxy/ai-gateway-helm -n envoy-ai-gateway-system --create-namespace
   ```

3. For self-hosted models, install KServe and give the cluster GPU nodes
   with the NVIDIA device plugin.

## Check the setup

```bash
kubectl get crd aigatewayroutes.aigateway.envoyproxy.io backendtrafficpolicies.gateway.envoyproxy.io
kubectl get crd inferenceservices.serving.kserve.io
```

When the CRDs answer, mark the readiness claim `setup-ai-gateway` done.
