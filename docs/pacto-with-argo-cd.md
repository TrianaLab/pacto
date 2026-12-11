# Pacto with Argo CD

Keep Argo CD. Pacto stops it shipping changes that break a consumer, and
moves delivery to signed artifacts when you are ready. You move one
Application at a time through three steps: observe, gate and OCI. Each step
after the first is a declaration a person publishes to OCI, which the operator
applies to the Application's annotations; see
[From GitOps to OCIOps](gitops-to-ociops.md) for the comparison and the
questions every platform team asks.

## Observe

Install the operator read-only. It needs no contract, and writes nothing
outside its own namespace:

```bash
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set profile=observe
```

Within minutes the dashboard's My work shows the services Pacto inferred
from what Argo CD applies, their owners where a team label names one, and the
first risks: calls no contract declares, dependencies outside their range and
services with no owner. Each line names up to three real services, or reads
unknown with the reason. `pacto fleet overview` and the MCP tool
`pacto_fleet_overview` answer the same. See
[profile observe](integrations/kubernetes/profiles.md#observe).

## Gate

The gate stops the render of a declared Application whose change breaks a
consumer, before Argo CD applies anything. It needs the operator with
`registry` set, which publishes a signed adoptions statement beside each
cluster's target snapshot, and the
[Pacto plugin](integrations/kubernetes/gitops.md#gate-every-argo-cd-sync)
on `argocd-repo-server`. Tell the plugin to judge declared Applications only:

```bash
kubectl -n argocd set env deployment/argocd-repo-server -c pacto \
  PACTO_GATE_SCOPE=declared
```

Upgrade the plugin image with the operator. An older plugin cannot read a
newer operator's target snapshot, so it reads `TARGET_SNAPSHOT_INVALID` and
answers `unverified` on every change: it fails closed and never lets a change
through.

Then plan the step and have a person listed in `delivery.identities.signers`
publish it, with delivery on or off:

```bash
pacto block plan adoption/payments -n payments --step gate --registry ghcr.io/acme
pacto block publish adoption/payments -n payments --step gate --registry ghcr.io/acme --intent sha256:...
```

The operator applies the signed declaration as this annotation on the
Application:

```yaml
metadata:
  annotations:
    pacto.trianalab.io/gate: impact
```

When the gate changes, the
operator sets `argocd.argoproj.io/refresh: hard` on the live Application once,
never in Git, so Argo CD drops a render it cached before the gate. The declaration takes effect
within one snapshot interval. The Application's line on the service page and
the Adoption block read the verdict with its `asOf`: `clear`, `blocked` or
`unverified`. Argo CD's status alone never reads `clear`: Pacto also needs
the render after the declaration, by the Pacto plugin, and its own impact
read to agree. An Application that sets `spec.source.helm`, `kustomize` or
`directory` skips the plugin and reads `GateNotReachable`; give it the
[PreSync Job](integrations/kubernetes/gitops.md#fallback-a-presync-job-per-application)
instead.

To gate many Applications at once, set the chart value
`adoption.gate.selector` to a label selector, or
`adoption.gate.namespaceSelector` to a namespace label selector. A namespace
match gates every Application there whatever its annotations say.

## Move to OCI

The OCI step switches the Application's source to the signed deploy bundle
of the version it runs now, and Argo CD keeps applying. It needs
[Pacto delivery](integrations/kubernetes/delivery-setup.md#install) on, with
the installation ladder and an accepted publisher. Publish the `oci` step the
same way (`--step oci`); the operator sets:

```yaml
metadata:
  annotations:
    pacto.trianalab.io/delivery: oci
```

The operator creates the managed Stage beside the Application and raises an
adopt Operation that waits for one person. The plan names the source switch,
the objects diff, the impact verdict and who approves. Once a person
approves, the promoter sets `spec.source` to the `oci://` repository at the
bundle's digest and labels the Application
`delivery.pacto.trianalab.io/apply-ref`. Later versions move as promotes.

The AppProject must allow the OCI repository in `sourceRepos`, or the plan
refuses with `SourceNotAllowedByProject`. A version with no signed bundle
refuses with `NoSignedBundle`; publish it with `pacto ci --publish`.

To go back, publish a revert (`--step revert`). Pacto raises a release Operation that
restores the Git source it recorded and waits for a person.

### Applications in any namespace

A Stage applies through an Application in its own namespace. An Application
in the Argo CD namespace refuses with `ApplierOutsideStageNamespace`, and the
plan prints it moved to the workload namespace. Turn on
[Applications in any namespace](https://argo-cd.readthedocs.io/en/stable/operator-manual/app-any-namespace/)
in Argo CD and list that namespace in the AppProject's `sourceNamespaces`.

### When a parent applies the Application

With an app of apps or an ApplicationSet, the parent would undo Pacto's
change. The plan refuses with `SourceOwnedByParent` and prints what to commit
in the parent: the source switch, the `apply-ref` label and, in the parent
Application, `ignoreDifferences` on `/spec/source/targetRevision` with
`RespectIgnoreDifferences=true`, so later promotes stay. Once that is applied
the plan reads the source unchanged, and Pacto only creates the Stage.

## Answers for Argo CD

| Question | Answer |
|---|---|
| Where you review | The plan of the step a person publishes, then the adopt Operation's plan and objects diff |
| How you roll back | `pacto delivery undo`, or publish a revert to return to Git |
| When Pacto is down | Argo CD keeps the approved digest and stays Synced; nothing promotes |
| How you audit | `pacto delivery history --stage <stage>` lists the signed records |
| Air-gapped mirrors | Mirror the bundles with their signatures; the Application reads the mirror |
| How agents stay safe | `pacto_block_plan` writes nothing; adopt and release need a person |
| Git write credential | None: a person publishes the step to OCI, Pacto writes only the Application |

## Limits

- Admission refuses the gate and delivery annotations from anyone but the
  operator (`WrittenOutsideBlock`), but a label gate can be removed by whoever
  edits the Application. Use `adoption.gate.namespaceSelector` for a gate
  they cannot remove.
- A plugin image from core 4.6 or earlier ignores `PACTO_GATE_SCOPE` and
  keeps gating every Application it discovers. `declared` needs the image the
  current patch pins.
- Applications with several sources (`spec.sources`) cannot move to OCI.
- A declaration takes effect at the next snapshot, and its verdict carries
  the `asOf` it was read at.
