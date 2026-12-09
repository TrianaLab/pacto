# Set up bucket-seaweedfs on any cluster

The seaweedfs adapter runs one SeaweedFS server per bucket in the
service's namespace from plain Kubernetes objects. No Crossplane provider
and no cloud account is needed.

1. Apply the `bucket-seaweedfs` Configuration package of this catalog. It
   depends on the `bucket` package, which installs the interface's XRD.

## Check the setup

```bash
kubectl get crd buckets.catalog.pacto.trianalab.io
kubectl get composition bucket-seaweedfs
```
