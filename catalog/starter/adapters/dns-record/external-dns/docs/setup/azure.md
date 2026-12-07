# Set up dns-record-external-dns on Azure

external-dns publishes records in an Azure DNS zone. It reaches the zone
through a managed identity federated with its ServiceAccount
(`external-dns` in the `external-dns` namespace) by Microsoft Entra
Workload ID, so no client secret is stored in the cluster.

1. Create the DNS zone for each allowed domain, or reuse the one you have:

   ```bash
   az network dns zone create --resource-group dns --name apps.example.com
   ```

2. Create the managed identity and let it manage records in the zone:

   ```bash
   az identity create --resource-group dns --name pacto-external-dns
   CLIENT_ID=$(az identity show --resource-group dns --name pacto-external-dns --query clientId -o tsv)
   ZONE_ID=$(az network dns zone show --resource-group dns --name apps.example.com --query id -o tsv)
   az role assignment create --assignee "$CLIENT_ID" --role "DNS Zone Contributor" --scope "$ZONE_ID"
   ```

3. Federate the identity with the external-dns ServiceAccount (AKS with
   the OIDC issuer and workload identity on):

   ```bash
   ISSUER=$(az aks show --resource-group my-rg --name my-cluster --query oidcIssuerProfile.issuerUrl -o tsv)
   az identity federated-credential create --resource-group dns --identity-name pacto-external-dns --name external-dns \
     --issuer "$ISSUER" --subject system:serviceaccount:external-dns:external-dns
   ```

4. Install external-dns through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.externalDNS.install=true --set platform.externalDNS.provider=azure \
     --set 'platform.allowed.domains={apps.example.com}' \
     --set-string "platform.externalDNS.serviceAccountAnnotations.azure\.workload\.identity/client-id=$CLIENT_ID"
   ```

## Check the setup

Create a TXT dns-record under the allowed domain and look it up:

```bash
dig +short TXT pacto-check.apps.example.com
```

When the record answers, mark the readiness claim `setup-dns-zone` done.
