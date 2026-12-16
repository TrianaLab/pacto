# Set up secrets-store-openbao on any cluster

The openbao adapter reads OpenBao in the cluster through External Secrets
Operator.

1. Install External Secrets Operator:

   ```bash
   helm install external-secrets oci://ghcr.io/external-secrets/charts/external-secrets \
     -n external-secrets --create-namespace
   ```

2. Install OpenBao in the `openbao` namespace and enable its Kubernetes
   auth method with one role per namespace that reads `secret/`:

   ```bash
   helm install openbao oci://ghcr.io/openbao/charts/openbao -n openbao --create-namespace
   kubectl -n openbao exec openbao-0 -- bao auth enable kubernetes
   ```

## Check the setup

```bash
kubectl get crd secretstores.external-secrets.io externalsecrets.external-secrets.io
kubectl -n external-secrets rollout status deploy/external-secrets
```

When both answer, mark the readiness claim `setup-external-secrets` done.
