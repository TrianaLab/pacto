# environment-offerings fixtures

Fixtures for the environment-offerings scenarios (`tests/acceptance/kind/scenarios/environment-offerings-*.yaml`):

- `providerconfig-crd.yaml`: a ProviderConfig kind (`e2e.pacto.trianalab.io/v1`)
  standing in for a cloud provider's, so the refusals phase needs no cloud
  provider installed.
- `providerconfigs.yaml`: `dev-eu` with a federated credential source and
  `static-eu` with a key in a Secret. No `prod-eu` exists.
- `environment-cloud-xrd.yaml`: an environment offering's XRD that produces a
  cluster, its `target` closed to `prod-eu`, `dev-eu` and `static-eu` and
  mapped to that ProviderConfig kind. It has no Composition: a composite of it
  is created and never reads Ready.
- `environment-cloud/`: the offering contract of that XRD, published and
  accepted as any offering.
- `environment-existing.yaml` and `environment-existing/`: an environment
  offering that adopts a cluster which already runs (composable-blocks' member
  kind cluster as environment `qa`). Its Composition `existing-cluster` reads
  Ready at once and reports the uid, issuer and issuer CA its values name.
- `crossplane-compose-vcluster.yaml`: the kinds the starter vcluster
  Compositions compose, granted to Crossplane by the platform team.
- `kind.yaml`: the scenario's cluster, a control plane and a worker, so the
  ci phase's two environments, each a vcluster with a whole member inside,
  schedule beside the hub on a 4-CPU runner.
