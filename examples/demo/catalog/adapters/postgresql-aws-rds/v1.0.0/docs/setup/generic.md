# Set up postgresql-aws-rds on any cluster

The awsRds adapter composes an Amazon RDS instance through the Crossplane
AWS RDS provider and the connection Secret `<resource>-app` with `uri`,
`host`, `port`, `dbname`, `user` and `password`.

1. Apply the `postgresql-aws-rds` Configuration package of this catalog. It
   installs the AWS RDS provider (`xpkg.upbound.io/upbound/provider-aws-rds`)
   and depends on the `postgresql` package, which installs the interface's
   XRD.

2. Give the provider's default configuration a workload identity (IRSA or
   EKS Pod Identity) allowed to manage RDS instances; never static keys.

3. Bind the adapter in the postgresql offering for each environment that
   uses it, with the network it lands in:

   ```bash
   pacto block plan offering/postgresql --set adapters.production.ref=<postgresql-aws-rds@digest> \
     --set adapters.production.values.region=eu-west-1 \
     --set adapters.production.values.subnetGroup=<db-subnet-group> \
     --set 'adapters.production.values.securityGroups=[<sg-id>]'
   ```

## Backups and recovery

The instance keeps automated snapshots and its transaction log for
`backupRetentionDays`, so it can be recovered to any point within them,
takes a final snapshot when it is deleted and has deletion protection on.
A governed restore creates a new instance beside the running one, restored
to the point in time or from the snapshot. CI does not exercise this path
against AWS.

## Check the setup

```bash
kubectl get crd instances.rds.aws.m.upbound.io
kubectl get providers.pkg.crossplane.io -o wide
```

When the CRD answers and the provider is healthy, mark the readiness claim
`setup-aws-account` done.
