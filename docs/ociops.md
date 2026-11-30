# OCIOps

With OCIOps your registry decides what runs where: every version is a signed OCI artifact, every decision leaves signed evidence beside it and you check any change without opening a pull request.

CI publishes signed versions, the hub reads them by digest and records every
decision back, and Flux or Argo CD still apply the version. You keep one
auditable source of truth that no one can rewrite, with or without Git.

Every arrow meets the registry:

```mermaid
flowchart LR
  %% caption: Every arrow meets the registry: what runs is read from it by digest and recorded back to it.
  accTitle: OCIOps
  accDescr: CI publishes signed versions to the OCI registry. One helm install bootstraps the hub operator, which reads each version from the registry by digest, records every decision back to it and hands the digest to Flux or Argo CD. A member cluster publishes its snapshot to the registry.
  ci("CI: pacto publish"):::external -->|signed| registry[("OCI registry")]:::registry
  install(["helm install"]):::actor --> hub("Hub: operator"):::cluster
  registry -->|digest| hub
  hub -->|record| registry
  member("Member cluster"):::cluster -->|snapshot| registry
  hub -->|digest| applier("Flux or Argo CD"):::external
  %% TODO(494-rebase): draw the export path once 511-S9 ships pacto export helm:
  %% registry -->|pacto export helm| chart[("Helm chart in OCI")]:::registry
```

- `pacto publish` signs each version, so a Stage can check who published it.
- The hub reads every version by digest, never by a tag that can move.
- Each finished operation can leave a signed record you check with `oras` and `cosign`, without Pacto.
- A member cluster joins through the registry alone, with no network path to the hub.
- Teams that keep manifests in Git still can.

<div class="pd-details" markdown>
<section data-for="ci" data-kicker="Publish" markdown>

## CI publishes

`pacto publish` signs each version as an OCI [digest](glossary.md#digest) and pushes it to your registry.

In the CLI
:   `pacto publish`

- [Publishing](publishing.md)

</section>
<section data-for="registry" data-kicker="Source of truth" markdown>

## The registry is the source of truth

Signed artifacts and evidence decide which version runs where. Your OCI registry holds every version, every decision record and every cluster snapshot.

### Read back every object

Every published block and bundle reads back as code. `pacto block get oci://<repo>:<version>@<digest> -o json` prints a block's kind, parameters, outputs, requirements and setup steps, and `pacto pull <ref>` writes any bundle's files to disk.

<!-- TODO(494-rebase): once #600 ships the Code button and 511-S9 ships pacto export helm, add: the Code button shows each object's code in the dashboard, `pacto block get -o yaml` prints it, and `pacto export helm` exports the whole installation as a Helm chart in OCI, so nothing is locked in. -->

In the CLI
:   `pacto pull <ref>`

</section>
<section data-for="install" data-kicker="Bootstrap" markdown>

## Change the platform the way you change a service

One `helm install` bootstraps Pacto. The [offerings](glossary.md#platform-offering) and golden paths your teams consume are blocks published to the registry and changed through the same flow as a service: `pacto check` validates the files, `pacto block plan` plans the change and `pacto block publish` publishes the plan a person reviewed.

<!-- TODO(494-rebase): once 511-S9 self-adoption lands, say that Pacto governs itself from the bootstrap: its own settings, offerings, Stages and sources are Pacto objects published to OCI and changed through the same plan, check and approval flow. -->

In the CLI
:   `pacto block plan`

</section>
<section data-for="hub" data-kicker="Cluster" markdown>

## Hub

The operator on the hub reads each version from the registry by digest, decides which version each Stage runs and records every decision back to the registry.

- [How delivery works](integrations/kubernetes/delivery.md)

</section>
<section data-for="member" data-kicker="Cluster" markdown>

## Member cluster

A member cluster joins the hub through the registry alone, with no kubeconfig and no network path between the two.

- [Member clusters](member-clusters.md)

</section>
<section data-for="applier" data-kicker="Apply" markdown>

## Git is optional

Flux or Argo CD apply the version. Teams that keep their manifests in Git still can: the [GitOps promotion gates](integrations/kubernetes/gitops.md) stop a breaking change in Flux or Argo CD while Git stays their source. In platform mode Pacto creates each service's `OCIRepository` and Flux objects from its bundle ([platform mode](integrations/kubernetes/delivery-platform.md)), so no repository holds the version that runs.

</section>
<section data-for="ci-to-registry" data-kicker="Arrow" markdown>

## Signed

Each version arrives signed, so a Stage can check who published it.

</section>
<section data-for="registry-to-hub" data-kicker="Arrow" markdown>

## Digest

The hub reads a version by its digest, never by a tag that can move.

</section>
<section data-for="hub-to-registry" data-kicker="Arrow" markdown>

## Record

With the [recorder](glossary.md#recorder) on, every finished operation leaves a signed record as an OCI [referrer](glossary.md#referrer), which you check with `oras` and `cosign` and no Pacto.

- [Verify a record](verify-a-record.md)

</section>
<section data-for="member-to-registry" data-kicker="Arrow" markdown>

## Snapshot

The member publishes what runs on it to the registry, where the hub reads it.

</section>
<section data-for="hub-to-applier" data-kicker="Arrow" markdown>

## Digest to apply

Pacto writes the digest onto a Flux [OCIRepository](glossary.md#ocirepository) or an OCI-sourced Argo CD Application, and Flux or Argo CD apply it. On a Stage set to an automatic [level](glossary.md#level), evidence moves the change and a person is asked only when the evidence runs out.

</section>
</div>

## Try it

From a service folder, see what a signed publish would push and what would refuse it; this writes nothing:

```bash
pacto publish --plan
```

## Next

See how a change moves through Stages: [how delivery works](integrations/kubernetes/delivery.md).
