# Set up lgtm-helm on any cluster

1. Install provider-helm (v1.5.0 or later, which serves the namespaced
   `helm.m.crossplane.io` Release) and give it a default
   ClusterProviderConfig that uses its own identity:

   ```bash
   kubectl apply -f - <<'YAML'
   apiVersion: pkg.crossplane.io/v1
   kind: Provider
   metadata: {name: provider-helm}
   spec: {package: xpkg.crossplane.io/crossplane-contrib/provider-helm:v1.5.0}
   YAML
   kubectl wait provider.pkg.crossplane.io/provider-helm --for=condition=Healthy --timeout=5m
   kubectl apply -f - <<'YAML'
   apiVersion: helm.m.crossplane.io/v1beta1
   kind: ClusterProviderConfig
   metadata: {name: default}
   spec: {credentials: {source: InjectedIdentity}}
   YAML
   ```

2. Grant provider-helm's ServiceAccount the rights to install the charts in
   the namespaces your stacks run in: Deployments, StatefulSets, Services,
   ConfigMaps and PodDisruptionBudgets.

3. The Composition pulls each chart from
   `ghcr.io/trianalab/pacto/catalog/charts/<chart>`, pinned by digest. A
   cluster that cannot reach ghcr.io mirrors each entry of the catalog's
   `charts.yaml` with `oras cp`, which keeps the digest.

## What the adapter composes

For each stack, one Release per chart (Grafana, Loki, Tempo, Mimir and the
ingest OpenTelemetry Collector) in the stack's namespace and two Services
labelled `pacto.trianalab.io/claim` and `pacto.trianalab.io/serves`: one for
`otlp` (port 4317) and one for `ui` (port 3000). The charts create no
ServiceAccount, Secret or RBAC object. Grafana reads the database Secret,
and Loki, Tempo and Mimir read the bucket Secret, each under its own
prefix. Until the database, the bucket and the ingest route are provisioned
the stack composes nothing and reads Composed False, naming the part it
waits for.

## Check the setup

```bash
kubectl get crd releases.helm.m.crossplane.io
kubectl get clusterproviderconfig.helm.m.crossplane.io default
```

When both answer, mark the readiness claim `setup-provider-helm` done.
