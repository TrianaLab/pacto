# Pacto with Flux

Keep Flux. Pacto stops it shipping changes that break a consumer, and moves
delivery to signed artifacts when you are ready. You move one Kustomization
or HelmRelease at a time through three steps: observe, gate and OCI. Each
step after the first is a declaration a person publishes to OCI, which the
operator applies to the object's annotations; see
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

The dashboard's My work shows the services Pacto inferred from what Flux
applies, their owners and the first risks, each with up to three real
services or unknown with the reason. `pacto fleet overview` and
`pacto_fleet_overview` answer the same. See
[profile observe](integrations/kubernetes/profiles.md#observe).

## Gate

Flux cannot refuse an artifact for what is inside it, so Pacto holds the
next reconcile instead. Turn the Flux gate on, outside profile observe:

```bash
helm upgrade pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --reset-then-reuse-values \
  --set profile=default --set adoption.flux.gate=true
```

Then plan the step and have a person listed in `delivery.identities.signers`
publish it, with delivery on or off:

```bash
pacto block plan adoption/payments -n payments --kind Kustomization --step gate --registry ghcr.io/acme
pacto block publish adoption/payments -n payments --kind Kustomization --step gate --registry ghcr.io/acme --intent sha256:...
```

The operator applies the signed declaration as this annotation on the
Kustomization or HelmRelease:

```yaml
metadata:
  annotations:
    pacto.trianalab.io/gate: impact
```

The operator judges the contracts the object applies, as
`pacto impact --running` does. While the verdict reads `blocked`, or
`unverified` unless `adoption.flux.allowUnverified` is set, it sets
`spec.suspend: true` and the annotation `pacto.trianalab.io/held` with the
verdict. It lifts only a hold it set, never a suspend a person set. An
admission policy lets the operator change only those two fields, and only on
declared objects. The chart values `adoption.gate.selector` and
`adoption.gate.namespaceSelector` declare the gate for many objects at once.

## Move to OCI

The OCI step points the object at the signed deploy bundle of the version it
runs now, and Flux keeps applying. It needs
[Pacto delivery](integrations/kubernetes/delivery-setup.md#install) on, with
the installation ladder and an accepted publisher. Publish the `oci` step the
same way (`--step oci`); the operator sets:

```yaml
metadata:
  annotations:
    pacto.trianalab.io/delivery: oci
```

The operator creates the managed Stage beside the object and raises an adopt
Operation that waits for one person. Once a person approves, the promoter
creates the OCIRepository `<service>-<environment>` at the bundle's digest,
verifying the publisher with the trusted root it puts in the namespace, and
repoints the Kustomization's `sourceRef` (a HelmRelease's `chartRef`) to it.
Later versions move as promotes. After the switch the promoter holds a
blocked version instead of suspending the object.

To go back, publish a revert (`--step revert`). Pacto raises a release Operation that
waits for a person, repoints the object to its Git source and deletes the
OCIRepository it created.

### When a parent applies the object

When another Kustomization applies the object from Git, it would undo
Pacto's change. The plan refuses with `SourceOwnedByParent` and prints what
to commit in the parent: the `sourceRef` or `chartRef`, the path and the
`apply-ref` label. Once that is applied the plan reads the source unchanged,
and Pacto only creates the Stage.

## Answers for Flux

| Question | Answer |
|---|---|
| Where you review | The plan of the step a person publishes, then the adopt Operation's plan and objects diff |
| How you roll back | `pacto delivery undo`, or publish a revert to return to Git |
| When Pacto is down | Flux keeps the approved digest; a hold stays until Pacto lifts it or a person resumes the object |
| How you audit | `pacto delivery history --stage <stage>` lists the signed records |
| Air-gapped mirrors | Mirror the bundles with their signatures; the OCIRepository reads the mirror |
| How agents stay safe | `pacto_block_plan` writes nothing; adopt and release need a person |
| Git write credential | None: a person publishes the step to OCI, Pacto writes only the Flux objects |

## Limits

- The revision that broke the contract is already applied when the hold
  lands: the gate stops the next reconcile. Catch a breaking change earlier
  with [`pacto impact`](impact.md) in the pull request.
- Admission refuses the gate and delivery annotations from anyone but the
  operator (`WrittenOutsideBlock`), but a label gate can be removed by whoever
  edits the object. Use `adoption.gate.namespaceSelector` for a gate they
  cannot remove.
- A HelmRelease whose chart comes from `spec.chart` (a HelmChart) cannot
  move to OCI.
