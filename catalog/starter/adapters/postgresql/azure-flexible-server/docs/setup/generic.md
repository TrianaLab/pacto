# Set up postgresql-azure-flexible-server on any cluster

The azureFlexibleServer adapter composes an Azure Database for PostgreSQL
flexible server with the database `app` through the Crossplane Azure
DBforPostgreSQL provider, and the connection Secret `<resource>-app` with
`uri`, `host`, `port`, `dbname`, `user` and `password`. The server takes a
private address in the subnet the binding names and has no public access.

1. Create a subnet delegated to `Microsoft.DBforPostgreSQL/flexibleServers`
   and a private DNS zone that resolves the servers inside the network
   (https://learn.microsoft.com/en-us/azure/postgresql/flexible-server/concepts-networking-private):

   ```bash
   az network vnet subnet create -g <resource-group> --vnet-name <vnet> -n postgresql \
     --address-prefixes 10.0.8.0/24 --delegations Microsoft.DBforPostgreSQL/flexibleServers
   az network private-dns zone create -g <resource-group> -n <name>.postgres.database.azure.com
   az network private-dns link vnet create -g <resource-group> -n postgresql \
     -z <name>.postgres.database.azure.com -v <vnet> -e false
   ```

2. Apply the `postgresql-azure-flexible-server` Configuration package of
   this catalog. It installs the Azure DBforPostgreSQL provider
   (`xpkg.upbound.io/upbound/provider-azure-dbforpostgresql`) and depends
   on the `postgresql` package, which installs the interface's XRD.

3. Give the provider's default configuration a workload identity allowed
   to manage flexible servers in the resource group and to join the subnet
   and the DNS zone, never a client secret. On AKS, federate the provider's
   Kubernetes service account with a managed identity through Microsoft
   Entra Workload ID, then create the ClusterProviderConfig `default`:

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: azure.m.upbound.io/v1beta1
   kind: ClusterProviderConfig
   metadata: {name: default}
   spec:
     subscriptionID: <subscription id>
     tenantID: <tenant id>
     clientID: <managed identity client id>
     credentials: {source: OIDCTokenFile}
   EOF
   ```

4. Bind the adapter in the postgresql offering for each environment that
   uses it, with its network:

   ```bash
   pacto block plan offering/postgresql --set adapters.production.ref=<postgresql-azure-flexible-server@digest> \
     --set adapters.production.values.location=westeurope \
     --set adapters.production.values.resourceGroup=<resource-group> \
     --set adapters.production.values.delegatedSubnetId=<subnet id> \
     --set adapters.production.values.privateDnsZoneId=<private DNS zone id>
   ```

## Cost

The flexible server pricing page
(https://azure.microsoft.com/en-us/pricing/details/postgresql/flexible-server/,
read 2026-12-24) renders its prices in the browser and shows no figure for
any SKU. The adapter gives no class a price, so a plan shows each claim of
it as unknown cost. Read the price of the class's SKU in the Azure pricing
calculator before a person confirms the plan.

## Backups and recovery

Azure keeps the server's backups for `backupRetentionDays`, 7 days at
least, so it can be recovered to any point within them. A governed restore
with a point in time creates a new server beside the running one, restored
to it. Azure restores a flexible server only to a point in time, so a
restore names one. CI does not exercise this path against
Azure.

## Risks

- Deleting the claim deletes the server, and Azure takes no final backup.
  Add a delete lock on the resource group to guard it.
- `storageGi` rounds up to the next size Azure offers, 32 GiB at least,
  and storage bills by that size.
- A Burstable SKU, such as the `small` class's `B_Standard_B1ms`, runs no
  standby.
- `backupBucket` is not used: Azure keeps its own backups.

## Check the setup

```bash
kubectl get crd flexibleservers.dbforpostgresql.azure.m.upbound.io
kubectl get providers.pkg.crossplane.io -o wide
kubectl get clusterproviderconfigs.azure.m.upbound.io default
```

When the CRD answers, the provider is healthy and the ClusterProviderConfig
exists, mark the readiness claim `setup-azure-subscription` done.
