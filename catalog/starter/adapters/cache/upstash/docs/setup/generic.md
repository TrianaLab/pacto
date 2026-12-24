# Set up cache-upstash on any cluster

The upstash adapter creates an Upstash Redis database per claim in your
Upstash account. It runs Upstash's own Terraform provider inside the
Crossplane Terraform provider, and the workspace writes the connection
Secret `<resource>-valkey-auth`, the name every cache adapter's Secret
has, with `host`, `port` and `password`. The
resource status names `host`, `port` and `passwordSecretName`, as on every
cache adapter.

Upstash reaches an account only through an API key, a static key. A person
creates the key in the Upstash console and stores it from their own
terminal. An agent never handles it.

1. Create a management API key in the Upstash console (**Account**,
   **Management API**, **Create API key**), and note the email of the
   account.

2. Store the email and the key where the provider reads them:

   ```bash
   read -r UPSTASH_EMAIL && read -rs UPSTASH_KEY && kubectl create secret generic upstash-api-key \
     -n crossplane-system --from-literal=email="$UPSTASH_EMAIL" --from-literal=key="$UPSTASH_KEY" && \
   unset UPSTASH_KEY
   ```

3. Apply the `cache-upstash` Configuration package of this catalog. It
   installs the Crossplane Terraform provider
   (`xpkg.crossplane.io/crossplane-contrib/provider-terraform`) and depends
   on the `cache` package, which installs the interface's XRD.

4. Add the email and the key to the ClusterProviderConfig `default`, which
   every workspace of the Terraform provider uses. Each workspace receives
   them as the files `upstash-email` and `upstash-api-key`, which its
   Upstash provider reads. Create it if the cluster has none; if it exists,
   for the bucket-cloudflare-r2 adapter for one, add the two credentials to
   its list instead:

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: tf.m.upbound.io/v1beta1
   kind: ClusterProviderConfig
   metadata: {name: default}
   spec:
     credentials:
       - filename: upstash-email
         source: Secret
         secretRef: {namespace: crossplane-system, name: upstash-api-key, key: email}
       - filename: upstash-api-key
         source: Secret
         secretRef: {namespace: crossplane-system, name: upstash-api-key, key: key}
     configuration: |
       terraform {
         backend "kubernetes" {
           secret_suffix     = "providerconfig-default"
           namespace         = "crossplane-system"
           in_cluster_config = true
         }
       }
   EOF
   ```

5. Bind the adapter in the cache offering for each environment that uses
   it, with the primary region nearest the cluster:

   ```bash
   pacto block plan offering/cache --set adapters.production.ref=<cache-upstash@digest> \
     --set adapters.production.values.primaryRegion=eu-west-1
   ```

## Connect with TLS

Upstash accepts TLS connections only. A workload connects to `host` and
`port` with TLS on, such as the URL `rediss://default:<password>@<host>:<port>`.

## Cost

A database costs 0 USD while the account stays inside Upstash's free plan:
one database, 250 MB of data and 500,000 commands a month
(https://upstash.com/pricing/redis, read 2026-12-20). The adapter prices
one database as the whole allowance of commands, so a plan with a second
database in the same account shows it past the allowance. The workspace
turns automatic plan upgrades off.

## Risks

- A free account holds one database. A second claim fails at Upstash
  until the account moves to a paid plan, which bills its use.
- `memoryMiB`, `replicas` and `persistence` are fixed by the Upstash plan
  and not enforced. `evictionPolicy` turns eviction on, or off for
  `noeviction`.
- The vendor's Terraform provider had its last release, 2.1.0, on
  2025-08-27 (https://registry.terraform.io/providers/upstash/upstash).
- Deleting the claim deletes the database and its data.

## Check the setup

```bash
kubectl get crd workspaces.tf.m.upbound.io
kubectl get providers.pkg.crossplane.io -o wide
kubectl get clusterproviderconfigs.tf.m.upbound.io default
```

When the CRD answers, the provider is healthy and the ClusterProviderConfig
exists, mark the readiness claim `setup-upstash-account` done.
