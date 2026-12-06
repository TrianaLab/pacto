# Set up certificate-cert-manager on Azure

cert-manager gets certificates from an ACME certificate authority such as
Let's Encrypt and validates each host through a DNS-01 challenge in Azure DNS. It
reaches the zone through a managed identity federated with its
ServiceAccount (`cert-manager` in the `cert-manager` namespace) by
Microsoft Entra Workload ID, so no client secret is stored in the
cluster.

1. Install cert-manager through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.certManager.install=true
   ```

2. Create the managed identity, let it manage records in the zone and
   federate it with the cert-manager ServiceAccount:

   ```bash
   az identity create --resource-group dns --name pacto-cert-manager
   CLIENT_ID=$(az identity show --resource-group dns --name pacto-cert-manager --query clientId -o tsv)
   ZONE_ID=$(az network dns zone show --resource-group dns --name apps.example.com --query id -o tsv)
   az role assignment create --assignee "$CLIENT_ID" --role "DNS Zone Contributor" --scope "$ZONE_ID"
   ISSUER=$(az aks show --resource-group my-rg --name my-cluster --query oidcIssuerProfile.issuerUrl -o tsv)
   az identity federated-credential create --resource-group dns --identity-name pacto-cert-manager --name cert-manager \
     --issuer "$ISSUER" --subject system:serviceaccount:cert-manager:cert-manager
   kubectl label serviceaccount cert-manager -n cert-manager azure.workload.identity/use=true
   ```

3. Create the ClusterIssuer and allow it:

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: cert-manager.io/v1
   kind: ClusterIssuer
   metadata: {name: letsencrypt}
   spec:
     acme:
       server: https://acme-v02.api.letsencrypt.org/directory
       email: platform@example.com
       privateKeySecretRef: {name: letsencrypt-account}
       solvers:
         - dns01:
             azureDNS:
               subscriptionID: <subscription>
               resourceGroupName: dns
               hostedZoneName: apps.example.com
               environment: AzurePublicCloud
               managedIdentity: {clientID: $CLIENT_ID}
   EOF
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set 'platform.allowed.issuers={letsencrypt}' --set 'platform.allowed.domains={apps.example.com}'
   ```

## Check the setup

Request a certificate with the certificate offering for a host under an
allowed domain and wait until it is Ready:

```bash
kubectl wait --for=condition=Ready tlscertificates.catalog.pacto.trianalab.io/<name> -n <namespace> --timeout=10m
```

When it is Ready, mark the readiness claim `setup-acme-issuer` done.
