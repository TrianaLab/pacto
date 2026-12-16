# Set up vcluster-vcluster on any cluster

The vcluster adapter runs vcluster in the environment's namespace through
Flux and installs the Pacto operator chart the host names inside it, with
Flux, the gateway and cert-manager (the member baseline). No Crossplane
provider and no cloud account is needed.

1. Run Flux in the host cluster. The Pacto operator chart installs it with
   `--set flux.install=true`.

2. Install the Pacto operator chart in `pacto-operator-system` as release
   `pacto-operator`: it renders the ConfigMap `pacto-operator-idp-member`
   that names the member chart by digest.

3. Apply the `vcluster-vcluster` Configuration package of this catalog. It
   depends on the `vcluster` package, which installs the interface's XRD.

## Check the setup

```bash
kubectl get crd helmreleases.helm.toolkit.fluxcd.io ocirepositories.source.toolkit.fluxcd.io
kubectl -n pacto-operator-system get configmap pacto-operator-idp-member
```
