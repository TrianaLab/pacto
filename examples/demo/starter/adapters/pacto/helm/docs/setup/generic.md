# Set up pacto-helm on any cluster

1. Run Flux's source and helm controllers in the parent, which install
   the Pacto chart. An installation with `profile: platform` runs them already
   (`platform.flux.install=true`); on any other cluster:

   ```bash
   flux install --components=source-controller,helm-controller
   ```

2. Set the publisher rule the child inherits in the parent's operator
   chart, for example `--set delivery.publishers.registry=ghcr.io/acme`.

3. In the child's cluster, bind the installer the parent impersonates,
   the ServiceAccount `pacto-composition-installer` of the resource's namespace:

   ```bash
   kubectl --kubeconfig <child kubeconfig> create clusterrolebinding pacto-parent-installer \
     --clusterrole=cluster-admin --serviceaccount=<namespace>:pacto-composition-installer
   ```

4. Store the child's kubeconfig in a Secret in the resource's namespace,
   key `value`.

## Check the setup

```bash
kubectl get crd ocirepositories.source.toolkit.fluxcd.io helmreleases.helm.toolkit.fluxcd.io
kubectl -n pacto-operator-system get configmap pacto-operator-idp-member -o jsonpath='{.data.publishersRegistry}'
```

When both answer, mark the readiness claim `setup-flux` done.
