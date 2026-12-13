# Set up secrets-store-gcp-secret-manager on any cluster

The gcpSecretManager adapter reads Google Secret Manager through External Secrets Operator, as the
service account a consumer names, through Workload Identity Federation for GKE. The offering's binding sets
the Google Cloud project (`region`) in `adapterValues` or `adapters.<environment>.values`.

1. Install External Secrets Operator:

   ```bash
   helm install external-secrets oci://ghcr.io/external-secrets/charts/external-secrets \
     -n external-secrets --create-namespace
   ```

2. Grant each service account that claims a secrets store read access to
   its secrets in Google Secret Manager through Workload Identity Federation for GKE. Create no static credential.

## Check the setup

```bash
kubectl get crd secretstores.external-secrets.io externalsecrets.external-secrets.io
kubectl -n external-secrets rollout status deploy/external-secrets
```

When both answer, mark the readiness claim `setup-external-secrets` done.
