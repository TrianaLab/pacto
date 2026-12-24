# Set up bucket-cloudflare-r2 on any cluster

The cloudflareR2 adapter creates an R2 bucket per claim in your Cloudflare
account, with an API token that may only read and write that bucket. It
runs Cloudflare's own Terraform provider inside the Crossplane Terraform
provider, and the workspace writes the connection Secret `<resource>-s3`
with `AWS_ENDPOINT_URL`, `BUCKET`, `AWS_ACCESS_KEY_ID` and
`AWS_SECRET_ACCESS_KEY`.

Cloudflare reaches an account only through an API token, a static key. A
person creates the token in the Cloudflare dashboard and stores it from
their own terminal. An agent never handles it.

1. Enable R2 on the account in the Cloudflare dashboard (**R2 Object
   Storage**), and note the account ID shown there.

2. Create an API token for the provider (**My Profile**, **API Tokens**,
   **Create Token**, **Custom token**) with two permissions:
   - Account, **Workers R2 Storage**, Edit, on that account only. It
     creates and deletes the buckets.
   - User, **API Tokens**, Edit. It creates the token each bucket gets.

3. Store the token where the provider reads it:

   ```bash
   read -rs CF_TOKEN && kubectl create secret generic cloudflare-api-token \
     -n crossplane-system --from-literal=token="$CF_TOKEN" && unset CF_TOKEN
   ```

4. Apply the `bucket-cloudflare-r2` Configuration package of this catalog.
   It installs the Crossplane Terraform provider
   (`xpkg.crossplane.io/crossplane-contrib/provider-terraform`) and depends
   on the `bucket` package, which installs the interface's XRD.

5. Create the ClusterProviderConfig `default`, which the workspaces use. It
   writes the token into each workspace as the file
   `cloudflare-api-token`, which the workspace's Cloudflare provider reads,
   and keeps the Terraform state in a Secret of the cluster, one per
   workspace:

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: tf.m.upbound.io/v1beta1
   kind: ClusterProviderConfig
   metadata: {name: default}
   spec:
     credentials:
       - filename: cloudflare-api-token
         source: Secret
         secretRef: {namespace: crossplane-system, name: cloudflare-api-token, key: token}
     configuration: |
       terraform {
         backend "kubernetes" {
           secret_suffix     = "cloudflare"
           namespace         = "crossplane-system"
           in_cluster_config = true
         }
       }
   EOF
   ```

6. Bind the adapter in the bucket offering for each environment that uses
   it, with the account:

   ```bash
   pacto block plan offering/bucket --set adapters.production.ref=<bucket-cloudflare-r2@digest> \
     --set adapters.production.values.accountId=<account id> \
     --set adapters.production.values.location=weur
   ```

## Cost

A bucket costs 0 USD while the account stays inside R2's free monthly
allowance of 10 GB-months of Standard storage with 1 million Class A and
10 million Class B operations. R2 charges no egress fee
(https://developers.cloudflare.com/r2/pricing/, read 2026-12-20). The
adapter prices one bucket as the whole storage allowance, so a plan with a
second bucket in the same account shows it past the allowance.

## Risks

- Whether Cloudflare asks for a payment method before it enables R2 on a
  free account is **unverified**. The pricing page does not say.
- Use past the allowance is billed to the account. R2 cannot cap a
  bucket's size, so `quotaGi` is not enforced.
- Deleting the claim deletes the bucket and its token. R2 refuses to
  delete a bucket that still holds objects, so the workspace reports the
  error until the bucket is empty.
- The ClusterProviderConfig `default` serves every workspace of the
  Crossplane Terraform provider, such as the cache-upstash adapter's. If the
  cluster already has one, add the credential to it instead of replacing
  it. Keep provider blocks out of its configuration: each workspace
  configures its own provider.
- The provider's token may create API tokens for its user. Keep it in
  `crossplane-system` only, and revoke it in the dashboard when you remove
  the adapter.

## Check the setup

```bash
kubectl get crd workspaces.tf.m.upbound.io
kubectl get providers.pkg.crossplane.io -o wide
kubectl get clusterproviderconfigs.tf.m.upbound.io default
```

When the CRD answers, the provider is healthy and the ClusterProviderConfig
exists, mark the readiness claim `setup-cloudflare-account` done.
