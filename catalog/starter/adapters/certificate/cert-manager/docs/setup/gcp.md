# Set up certificate-cert-manager on Google Cloud

cert-manager gets certificates from an ACME certificate authority such as
Let's Encrypt and validates each host through a DNS-01 challenge in Cloud DNS.
It reaches the zone through a Google service account bound to its
ServiceAccount (`cert-manager` in the `cert-manager` namespace) by Workload
Identity, so no key file is stored in the cluster.

1. Install cert-manager through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.certManager.install=true
   ```

2. Create the Google service account, let it manage DNS records and bind it
   to the cert-manager ServiceAccount:

   ```bash
   gcloud iam service-accounts create pacto-cert-manager
   GSA=pacto-cert-manager@<project>.iam.gserviceaccount.com
   gcloud projects add-iam-policy-binding <project> \
     --member="serviceAccount:$GSA" --role=roles/dns.admin
   gcloud iam service-accounts add-iam-policy-binding pacto-cert-manager@<project>.iam.gserviceaccount.com \
     --role=roles/iam.workloadIdentityUser --member="serviceAccount:<project>.svc.id.goog[cert-manager/cert-manager]"
   kubectl annotate serviceaccount cert-manager -n cert-manager \
     iam.gke.io/gcp-service-account=pacto-cert-manager@<project>.iam.gserviceaccount.com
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
         - dns01: {cloudDNS: {project: <project>}}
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
