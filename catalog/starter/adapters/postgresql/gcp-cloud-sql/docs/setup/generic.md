# Set up postgresql-gcp-cloud-sql on any cluster

The gcpCloudSql adapter composes a Cloud SQL for PostgreSQL instance with
the database `app` and the user `app` through the Crossplane GCP SQL
provider, and the connection Secret `<resource>-app` with `uri`, `host`,
`port`, `dbname`, `user` and `password`. The instance takes a private
address in the network the binding names and no public address.

1. Enable the Cloud SQL Admin API in the project, and give the network
   private services access, so Cloud SQL can take an address in it
   (https://cloud.google.com/sql/docs/postgres/configure-private-services-access):

   ```bash
   gcloud services enable sqladmin.googleapis.com servicenetworking.googleapis.com --project <project>
   gcloud compute addresses create google-managed-services-<network> --global \
     --purpose=VPC_PEERING --prefix-length=16 --network=<network> --project <project>
   gcloud services vpc-peerings connect --service=servicenetworking.googleapis.com \
     --ranges=google-managed-services-<network> --network=<network> --project <project>
   ```

2. Apply the `postgresql-gcp-cloud-sql` Configuration package of this
   catalog. It installs the GCP SQL provider
   (`xpkg.upbound.io/upbound/provider-gcp-sql`) and depends on the
   `postgresql` package, which installs the interface's XRD.

3. Give the provider's default configuration a workload identity allowed
   to manage Cloud SQL instances (`roles/cloudsql.admin`), never a key
   file. On GKE, bind the provider's Kubernetes service account to a Google
   service account with Workload Identity Federation, then create the
   ClusterProviderConfig `default`:

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: gcp.m.upbound.io/v1beta1
   kind: ClusterProviderConfig
   metadata: {name: default}
   spec:
     projectID: <project>
     credentials: {source: InjectedIdentity}
   EOF
   ```

4. Bind the adapter in the postgresql offering for each environment that
   uses it, with its region and network:

   ```bash
   pacto block plan offering/postgresql --set adapters.production.ref=<postgresql-gcp-cloud-sql@digest> \
     --set adapters.production.values.region=europe-west1 \
     --set adapters.production.values.network=projects/<project>/global/networks/<network>
   ```

## Cost

Cloud SQL has no free tier. Class `small` runs on `db-f1-micro` at
0.0105 USD an hour, about 7.67 USD a month, with no SLA; storage and
backups bill on top (https://cloud.google.com/sql/pricing, read
2026-12-20). Classes `medium` and `large` run on custom machine types the
page prices per vCPU and GB, so the adapter gives them no price and a plan
shows each claim of them as unknown cost.

## Backups and recovery

The instance keeps a daily backup for `backupRetentionDays` and its
transaction log for up to seven days, so it can be recovered to any point
within them. It has deletion protection on and keeps its backups when it
is deleted. A governed restore creates a new instance beside the running
one: a clone of it at the point in time, or the backup run whose ID the
snapshot names. CI does not exercise this path against Google Cloud.

## Risks

- Deleting the claim fails while deletion protection is on. Turn it off on
  the instance first; its backups stay.
- Cloud SQL keeps an instance's name for up to a week after it is deleted,
  so a claim of the same name cannot be created again until then.
- `backupBucket` is not used: Cloud SQL keeps its own backups.

## Check the setup

```bash
kubectl get crd databaseinstances.sql.gcp.m.upbound.io
kubectl get providers.pkg.crossplane.io -o wide
kubectl get clusterproviderconfigs.gcp.m.upbound.io default
```

When the CRD answers, the provider is healthy and the ClusterProviderConfig
exists, mark the readiness claim `setup-gcp-project` done.
