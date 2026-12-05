# Set up backup-velero on any cluster

1. Create a bucket for backups and grant Velero access to it through the
   cloud's workload identity.

2. Install Velero with that bucket as its default backup storage location
   and, for the `fileCopy` method, the node agent:

   ```bash
   helm repo add vmware-tanzu https://vmware-tanzu.github.io/helm-charts
   helm install velero vmware-tanzu/velero -n velero --create-namespace \
     --set deployNodeAgent=true --set snapshotsEnabled=true \
     --set 'configuration.backupStorageLocation[0].name=default' \
     --set 'configuration.backupStorageLocation[0].provider=<provider>' \
     --set 'configuration.backupStorageLocation[0].bucket=<bucket>'
   ```

## Check the setup

```bash
kubectl -n velero get backupstoragelocations
```

When a location reads `Available`, mark the readiness claim `setup-velero` done.
