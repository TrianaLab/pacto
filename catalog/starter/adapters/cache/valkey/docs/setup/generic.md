# Set up cache-valkey on any cluster

1. Run Flux's source and helm controllers, which install the Valkey
   chart. An installation with `profile: platform` runs them already
   (`platform.flux.install=true`); on any other cluster:

   ```bash
   flux install --components=source-controller,helm-controller
   ```

## Check the setup

```bash
kubectl get crd ocirepositories.source.toolkit.fluxcd.io helmreleases.helm.toolkit.fluxcd.io
kubectl -n flux-system rollout status deploy/helm-controller
```

When both answer, mark the readiness claim `setup-flux` done.
