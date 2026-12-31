# Set up observability-otel-collector on any cluster

1. Install cert-manager if the cluster has none (the operator's webhook
   needs it), then the OpenTelemetry Operator:

   ```bash
   helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts
   helm install opentelemetry-operator open-telemetry/opentelemetry-operator --version 0.131.0 \
     -n opentelemetry-operator-system --create-namespace \
     --set manager.collectorImage.repository=otel/opentelemetry-collector-contrib \
     --set-json 'manager.extraArgs=["--labels-filter=pacto.trianalab.io/service","--labels-filter=to.pacto.trianalab.io/*"]'
   ```

   The labels filter keeps Pacto's service labels off the collector's pods:
   only Pacto's placement of a service may set them on a pod, and the
   installation refuses any other writer. Keep chart 0.131.0 (operator
   v0.165.0): an older operator, such as v0.141.0, drops `--labels-filter`,
   and the installation then refuses the collector's Deployment.

## Check the setup

```bash
kubectl get crd opentelemetrycollectors.opentelemetry.io instrumentations.opentelemetry.io
kubectl -n opentelemetry-operator-system rollout status deploy/opentelemetry-operator
```

When both answer, mark the readiness claim `setup-opentelemetry-operator` done.
