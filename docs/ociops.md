# OCIOps

With OCIOps your registry decides what runs where: every version is a signed
OCI artifact, every decision leaves signed evidence beside it and you check
any change without opening a pull request.

```mermaid
flowchart LR
  %% caption: Every arrow meets the registry: what runs is read from it by digest and recorded back to it.
  ci("CI: pacto publish"):::external -->|signed| registry[("OCI registry")]:::registry
  install(["helm install"]):::actor --> hub("Hub: operator"):::cluster
  registry -->|digest| hub
  hub -->|record| registry
  member("Member cluster"):::cluster -->|snapshot| registry
  hub -->|digest| applier("Flux or Argo CD"):::external
  %% TODO(494-rebase): draw the export path once 511-S9 ships pacto export helm:
  %% registry -->|pacto export helm| chart[("Helm chart in OCI")]:::registry
```

## The registry is the source of truth

Signed artifacts and evidence decide which version runs where. `pacto publish`
signs each version as an OCI [digest](glossary.md#digest), and Pacto writes
that digest onto a Flux [OCIRepository](glossary.md#ocirepository) or an
OCI-sourced Argo CD Application. Flux or Argo CD then apply it. On a Stage set
to an automatic [level](glossary.md#level), evidence moves the change and a
person is asked only when the evidence runs out. With the
[recorder](glossary.md#recorder) on, every finished operation leaves a signed
record as an OCI [referrer](glossary.md#referrer), which you check with `oras`
and `cosign` and no Pacto: see [Verify a record](verify-a-record.md).

## Git is optional

Teams that keep their manifests in Git still can. The
[GitOps promotion gates](integrations/kubernetes/gitops.md) stop a breaking
change in Flux or Argo CD while Git stays their source. In platform mode
Pacto creates each service's `OCIRepository` and Flux objects from its bundle
([platform mode](integrations/kubernetes/delivery-platform.md)), so no repository
holds the version that runs.

## Change the platform the way you change a service

One `helm install` bootstraps Pacto. A member cluster joins the hub through
the registry alone, with no kubeconfig and no network path between the two
([member clusters](member-clusters.md)). The
[offerings](glossary.md#platform-offering) and golden paths your teams consume
are blocks published to the registry and changed through the same flow as a
service: `pacto check` validates the files, `pacto block plan` plans the
change and `pacto block publish` publishes the plan a person reviewed.

<!-- TODO(494-rebase): once 511-S9 self-adoption lands, say that Pacto governs itself from the bootstrap: its own settings, offerings, Stages and sources are Pacto objects published to OCI and changed through the same plan, check and approval flow. -->

## Read back every object

Every published block and bundle reads back as code.
`pacto block get oci://<repo>:<version>@<digest> -o json` prints a block's
kind, parameters, outputs, requirements and setup steps, and `pacto pull <ref>`
writes any bundle's files to disk.

<!-- TODO(494-rebase): once #600 ships the Code button and 511-S9 ships pacto export helm, add: the Code button shows each object's code in the dashboard, `pacto block get -o yaml` prints it, and `pacto export helm` exports the whole installation as a Helm chart in OCI, so nothing is locked in. -->

## Next

See how a change moves through Stages: [how delivery works](integrations/kubernetes/delivery.md).
