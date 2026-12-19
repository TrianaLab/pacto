# Set up secrets-store-azure-key-vault on any cluster

The azureKeyVault adapter reads Azure Key Vault through External Secrets Operator, as the
service account a consumer names, through Microsoft Entra Workload ID. The offering's binding sets
the vault name (`region`) in `adapterValues` or `adapters.<environment>.values`.

1. Install External Secrets Operator:

   ```bash
   helm install external-secrets oci://ghcr.io/external-secrets/charts/external-secrets \
     -n external-secrets --create-namespace
   ```

2. Grant each service account that claims a secrets store read access to
   its secrets in Azure Key Vault through Microsoft Entra Workload ID. Create no static credential.

## Check the setup

```bash
kubectl get crd secretstores.external-secrets.io externalsecrets.external-secrets.io
kubectl -n external-secrets rollout status deploy/external-secrets
```

When both answer, mark the readiness claim `setup-external-secrets` done.
