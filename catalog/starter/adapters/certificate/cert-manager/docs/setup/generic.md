# Set up certificate-cert-manager on any environment

cert-manager gets certificates from an ACME certificate authority such as
Let's Encrypt and validates each host through an HTTP-01 challenge served by the
public Gateway (GatewayClass `pacto`). It needs no DNS credentials, only a
public address for every host. Use a DNS-01 solver of your DNS provider
instead for hosts that are not reachable from the internet.

1. Install cert-manager and the Gateway through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.certManager.install=true --set platform.gateway.install=true
   ```

2. Point each allowed domain at the public Gateway's address (with the
   dns-record offering or at your DNS provider).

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
         - http01:
             gatewayHTTPRoute:
               parentRefs: [{name: <public gateway>, namespace: <gateway namespace>, kind: Gateway}]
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
