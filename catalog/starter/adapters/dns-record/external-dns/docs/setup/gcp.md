# Set up dns-record-external-dns on Google Cloud

external-dns publishes records in a Cloud DNS managed zone. It reaches the
zone through a Google service account bound to its ServiceAccount
(`external-dns` in the `external-dns` namespace) by Workload Identity, so
no key file is stored in the cluster.

1. Create the managed zone for each allowed domain, or reuse the one you
   have:

   ```bash
   gcloud dns managed-zones create apps --dns-name=apps.example.com. --description="Pacto apps"
   ```

2. Create the Google service account and let it manage DNS records:

   ```bash
   gcloud iam service-accounts create pacto-external-dns
   GSA=pacto-external-dns@<project>.iam.gserviceaccount.com
   gcloud projects add-iam-policy-binding <project> \
     --member="serviceAccount:$GSA" --role=roles/dns.admin
   ```

3. Let the external-dns ServiceAccount act as it (GKE with Workload
   Identity on):

   ```bash
   gcloud iam service-accounts add-iam-policy-binding pacto-external-dns@<project>.iam.gserviceaccount.com \
     --role=roles/iam.workloadIdentityUser --member="serviceAccount:<project>.svc.id.goog[external-dns/external-dns]"
   ```

4. Install external-dns through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.externalDNS.install=true --set platform.externalDNS.provider=google \
     --set 'platform.allowed.domains={apps.example.com}' \
     --set-string 'platform.externalDNS.serviceAccountAnnotations.iam\.gke\.io/gcp-service-account=pacto-external-dns@<project>.iam.gserviceaccount.com'
   ```

## Check the setup

Create a TXT dns-record under the allowed domain and look it up:

```bash
dig +short TXT pacto-check.apps.example.com
```

When the record answers, mark the readiness claim `setup-dns-zone` done.
