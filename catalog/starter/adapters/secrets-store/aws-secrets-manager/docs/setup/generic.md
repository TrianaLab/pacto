# Set up secrets-store-aws-secrets-manager on any cluster

The awsSecretsManager adapter reads AWS Secrets Manager through External Secrets Operator, as the
service account a consumer names, through IAM Roles for Service Accounts (or EKS Pod Identity). The offering's binding sets
the AWS region (`region`) in `adapterValues` or `adapters.<environment>.values`.

1. Install External Secrets Operator:

   ```bash
   helm install external-secrets oci://ghcr.io/external-secrets/charts/external-secrets \
     -n external-secrets --create-namespace
   ```

2. Grant each service account that claims a secrets store read access to
   its secrets in AWS Secrets Manager through IAM Roles for Service Accounts (or EKS Pod Identity). Create no static credential.

## Check the setup

```bash
kubectl get crd secretstores.external-secrets.io externalsecrets.external-secrets.io
kubectl -n external-secrets rollout status deploy/external-secrets
```

When both answer, mark the readiness claim `setup-external-secrets` done.
