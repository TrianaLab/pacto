# Leave Pacto delivery

This page is for a team that wants to stop using
[Pacto delivery](delivery.md) and keep running its services. Delivery only
moves the digest a Flux or Argo CD source points at, so leaving it changes
nothing that runs: Flux or Argo CD keep applying the last version Pacto chose.

## Turn delivery off or uninstall

There are two ways to stop delivery:

- **Turn it off.** Set `delivery.enabled=false`, move off `profile: platform` if
  you use it, and run `helm upgrade`. The promoter, the recorder and their
  admission policies go away. An operation the recorder had not recorded
  keeps its record finalizer until delivery comes back. The operator keeps
  checking every running workload against its contract, and `pacto impact`
  keeps answering who a change breaks.
- **Uninstall.** `helm uninstall` removes the whole chart, operator included.
  A pre-delete hook first waits `delivery.uninstall.wait` (default `2m`) for
  the recorder, then releases the record finalizer of every operation left
  and logs the ones it could not record. The chart's NOTES print the command
  that reads that log; the Job stays in the release namespace after the
  uninstall.

Either way, no workload is deleted unless you ask for it.

## What stays

After `helm uninstall` these stay in the cluster:

| What | Why |
|---|---|
| The delivery CRDs | `helm.sh/resource-policy: keep`, so your history stays |
| Every `Stage`, `Operation` and `Approval` | They are custom resources of the kept CRDs. Operations no longer carry a finalizer, so they delete at once |
| The workloads | Pacto never applied them; Flux or Argo CD did |
| Flux `OCIRepository` and Argo CD `Application` objects | They stay at the last digest Pacto wrote |
| The namespaces Pacto created for services | Kept unless `delivery.uninstall.deleteNamespaces=true`. With it, only the namespaces the promoter's private state records with their UID are deleted, never a namespace that only carries a Pacto label |
| The signed records in your registry | They are OCI referrers of each version and still verify with `pacto delivery record verify` |

The [installation guide](installation.md#uninstall) lists what the operator
leaves and how to remove the CRDs.

## Point Flux or Argo CD at a version yourself

Without delivery, the version that runs is whatever your source points at.
`pacto publish` pushes each version as plain OCI manifests or a Helm chart,
so any tool that reads an OCI registry can follow it:

- **Flux:** set the `OCIRepository` `spec.ref` to a tag, a semver range or a
  digest (`spec.ref.digest`), and remove the
  `delivery.pacto.trianalab.io/apply-ref` label.
- **Argo CD:** set the `Application` source `targetRevision` to the tag or
  digest of the chart or manifests.

From then on, changing that field is how a version moves.

## Keep verifying signatures

`pacto publish` signs each version with a Sigstore bundle, the format cosign
v3 writes. Keep Flux checking it: set `spec.verify` on every `OCIRepository`
with `provider: cosign` and a `secretRef` (a public key) or a
`matchOIDCIdentity` (keyless) naming who publishes.

```yaml
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: payments, namespace: production}
spec:
  url: oci://registry/apps/payments
  ref: {digest: "sha256:..."}
  verify:
    provider: cosign
    matchOIDCIdentity:
      - issuer: "^https://token\\.actions\\.githubusercontent\\.com$"
        subject: "^https://github\\.com/acme/payments/\\.github/workflows/release\\.yml@refs/heads/main$"
```

When the installation set `delivery.publishers.trustedRoot` (a private
Sigstore or an air-gapped install), Flux needs that root too. Create a Secret
holding the same `trusted_root.json` in each namespace and point every
`OCIRepository` at it with `spec.verify.trustedRootSecretRef`.
[Setup and gates](delivery-setup.md#set-up-a-stage) shows how a Stage reads
the same `spec.verify`.

```bash
kubectl -n production create secret generic sigstore-root \
  --from-file=trusted_root.json
```

```yaml
  verify:
    provider: cosign
    trustedRootSecretRef: {name: sigstore-root}
```

## Come back later

Set `delivery.enabled=true` again. The promoter reads the kept CRDs, Stages
and records again.
