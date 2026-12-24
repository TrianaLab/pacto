# Set up certificate-cert-manager on Cloudflare

cert-manager gets certificates from an ACME certificate authority such as
Let's Encrypt and validates each host through an HTTP-01 challenge served by
the public Gateway (GatewayClass `pacto`), so it needs no Cloudflare
token. A host behind Cloudflare's proxy or Cloudflare Tunnel already gets
Cloudflare's own edge certificate for visitors. A certificate from
cert-manager encrypts the hop from Cloudflare to the cluster and covers the
hosts that do not go through Cloudflare.

1. Install cert-manager and the Gateway through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.certManager.install=true --set platform.gateway.install=true
   ```

2. Point each allowed domain at the public Gateway in the Cloudflare zone,
   with the dns-record offering (`dns-record-external-dns`, steps for
   `cloudflare`) or in the dashboard. Behind Cloudflare Tunnel, route the
   host to the Gateway's Service in the tunnel's configuration. Either way
   the challenge path `/.well-known/acme-challenge/` of each host must
   reach the Gateway.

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
