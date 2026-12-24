# Set up secrets-store on Oracle Cloud Vault

The starter catalog ships no adapter of this offering for Oracle Cloud
Vault. A service on Oracle Cloud, such as one on the k3s host `pacto
bootstrap oracle` creates, still reads its keys from a vault through
External Secrets Operator: you create the SecretStore and the
ExternalSecret in its namespace, the platform neither creates nor tracks
them, and the service names the synced Secret as an external dependency.
The k3s node signs in to the vault as itself (an instance principal), so
no API key is stored in the cluster.

Every `oci` command below is the Oracle Cloud CLI's
(https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/),
and the SecretStore follows External Secrets Operator's Oracle Vault
provider (https://external-secrets.io/latest/provider/oracle-vault/).

1. Install External Secrets Operator:

   ```bash
   helm install external-secrets oci://ghcr.io/external-secrets/charts/external-secrets \
     -n external-secrets --create-namespace
   ```

2. Create a vault and a master encryption key in the compartment, and note
   the vault's OCID and management endpoint:

   ```bash
   oci kms management vault create --compartment-id <compartment ocid> \
     --display-name pacto --vault-type DEFAULT --wait-for-state ACTIVE
   oci kms management key create --compartment-id <compartment ocid> --display-name pacto \
     --key-shape '{"algorithm": "AES", "length": 32}' --endpoint <management endpoint>
   ```

3. Let the k3s node read the compartment's secrets: a dynamic group that
   matches its instance, and a policy for the group:

   ```bash
   oci iam dynamic-group create --name pacto-k3s --description "The Pacto k3s host" \
     --matching-rule "instance.id = '<instance ocid>'"
   oci iam policy create --compartment-id <tenancy ocid> --name pacto-k3s-secrets \
     --description "The Pacto k3s host reads its secrets" \
     --statements '["Allow dynamic-group pacto-k3s to read secret-family in compartment id <compartment ocid>"]'
   ```

4. Store each key in the vault. Type the value from your own terminal so it
   stays out of your shell history and out of any agent:

   ```bash
   read -rs VALUE && oci vault secret create-base64 --compartment-id <compartment ocid> \
     --vault-id <vault ocid> --key-id <key ocid> --secret-name orders-api-token \
     --secret-content-content "$(printf %s "$VALUE" | base64)" && unset VALUE
   ```

5. Sync the keys into one Secret of the service's namespace:

   ```bash
   kubectl apply -n <namespace> -f - <<EOF
   apiVersion: external-secrets.io/v1
   kind: SecretStore
   metadata: {name: oracle-vault}
   spec:
     provider:
       oracle:
         vault: <vault ocid>
         region: <region>
         principalType: InstancePrincipal
   ---
   apiVersion: external-secrets.io/v1
   kind: ExternalSecret
   metadata: {name: orders-secrets}
   spec:
     refreshInterval: 1h
     secretStoreRef: {kind: SecretStore, name: oracle-vault}
     target: {name: orders-secrets}
     data:
       - {secretKey: API_TOKEN, remoteRef: {key: orders-api-token}}
   EOF
   ```

6. Name the Secret as an external dependency in the service's
   `pacto.yaml`, instead of a configuration from this offering, and give the
   workload its keys as environment variables:

   ```yaml
   dependencies:
     - name: secrets-store
       external: true
       required: true
       version: any
   ```

## Risks

- A plan that adds these keys shows no cost for them, because the platform
  does not create the vault. Whether a vault and its secrets stay inside
  the Always Free allowance is **unverified**: the Always Free page does
  not list Vault.
- Any pod on the node can sign in as the instance principal. Keep the
  policy to `read secret-family` in the one compartment.

## Check the setup

```bash
kubectl get externalsecret orders-secrets -n <namespace>
kubectl get secret orders-secrets -n <namespace> -o go-template='{{range $k, $v := .data}}{{$k}}{{"\n"}}{{end}}'
```

When the ExternalSecret reads `SecretSynced` and the Secret lists its keys,
the service can read them.
