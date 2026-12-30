[![CI](https://github.com/TrianaLab/pacto/actions/workflows/ci.yml/badge.svg)](https://github.com/TrianaLab/pacto/actions/workflows/ci.yml) [![Docs](https://img.shields.io/badge/docs-pacto.run-blue)](https://pacto.run) [![PkgGoDev](https://pkg.go.dev/badge/github.com/trianalab/pacto/v5)](https://pkg.go.dev/github.com/trianalab/pacto/v5) [![codecov](https://codecov.io/github/TrianaLab/pacto/graph/badge.svg?token=p3AJpP3BbO)](https://codecov.io/github/TrianaLab/pacto) [![GitHub Release](https://img.shields.io/github/v/release/TrianaLab/pacto)](https://github.com/TrianaLab/pacto/releases/latest) [![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/pacto-operator)](https://artifacthub.io/packages/search?repo=pacto-operator) [![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

# Pacto

<!-- pacto:promise -->
**Let agents change your platform safely.**

Pacto is the control plane for what agents and people change in your platform. Every change goes through a contract and is planned and checked against who it affects before it applies.

**See · Gate · Deliver.** See what runs and what it depends on. Gate every change on the services it breaks. Deliver it through your environments with a person deciding.

Start on your laptop: `pacto impact` tells you which services a change breaks, with no account.

**[Try it on your laptop (no account)](https://pacto.run/latest/quickstart/#step-5-of-5-find-the-affected-consumers)** · **[Start as a small team](https://pacto.run/latest/run-alone-or-small-team/)**
<!-- /pacto:promise -->

It knows who owns what, who calls whom, what runs where and what a change
breaks, and that operational context is what makes the checks possible.

- **See what runs:** people and agents ask who owns a service, what it calls
  and what runs where. Every answer says what is declared, observed or
  inferred, and what Pacto cannot observe is Unknown, never counted as fine.
- **Gate every change:** each dependency records the version range it
  accepts, so `pacto diff` says whether a change is breaking and
  `pacto impact` names the consumers it breaks before it ships.
- **Deliver through Stages:** opt-in promotion on top of the platform you
  run, or platform mode with Crossplane and Flux when you have none.

A contract is one YAML file per service: who owns it, what it offers, which
services it calls and which of their versions it accepts. You publish it to
the OCI registry you already run.

**[Live demo](https://pacto.run/latest/demo/?story)** · **[Pacto for agents](https://pacto.run/latest/mcp-integration/)** · **[Quickstart](https://pacto.run/latest/quickstart/)** · **[Adopt Pacto in minutes](https://pacto.run/latest/quickstart/#run-it-on-a-cluster)** · **[Documentation](https://pacto.run)**

> **Why Pacto exists:** [MANIFEST.md](MANIFEST.md)

![The Pacto dashboard overview on the demo fleet: it answers "Is anything wrong?" with three running targets that break their contract, one that fails its health check and four invalid revisions, warns that the snapshot is missing data and shows the declared ↔ observed match and contract completeness above the fleet map](docs/assets/screenshots/dashboard-overview-light.png#gh-light-mode-only)
![The Pacto dashboard overview on the demo fleet: it answers "Is anything wrong?" with three running targets that break their contract, one that fails its health check and four invalid revisions, warns that the snapshot is missing data and shows the declared ↔ observed match and contract completeness above the fleet map](docs/assets/screenshots/dashboard-overview-dark.png#gh-dark-mode-only)

---

## Breaking-change impact

When `auth` is about to ship 3.0 and both consumer contracts are in the
current folder, `pacto impact` reads the version range each consumer declares:

```sh
pacto impact ./auth-2.1.0 ./auth-3.0.0 --local .
```

![pacto impact for auth 2.1.0 to 3.0.0: classification BREAKING with one breaking change, two affected consumers (checkout incompatible, owned by commerce; reporting compatible by range, owned by analytics) and release gate unverified because nothing says where the consumers run](docs/assets/gifs/impact.gif)

The folder says nothing about where the consumers run, so the release gate is
`unverified` and the command exits 2. It exits 1 when an incompatible
consumer runs on a known target.

`pacto diff` works in any pull request and says whether a change is breaking.
`pacto impact` says which consumers it breaks once Pacto can see your fleet:
pass the consumer contracts with `--root`, or read a live fleet with `--k8s`
or `--evidence-url`. With `--local` alone it sees only the contracts in that
folder, so it cannot know who else consumes the service.

```yaml
- name: Check for breaking changes
  run: pacto diff oci://ghcr.io/acme/contracts/my-service .
```

`pacto diff` exits 1 when the change is `BREAKING`, so the check fails.
[Put it in your repository](https://pacto.run/latest/ci/) sets up the whole
job.

The dashboard's Change analysis shows both answers on one page. Here it compares two
versions of `payments-service` in the [live demo](https://pacto.run/latest/demo/#/):

![Change analysis in the dashboard for payments-service 1.2.1 to 2.0.1: breaking and blocked, with four affected consumers, two of them incompatible](docs/assets/screenshots/dashboard-change-analysis-light.png#gh-light-mode-only)
![Change analysis in the dashboard for payments-service 1.2.1 to 2.0.1: breaking and blocked, with four affected consumers, two of them incompatible](docs/assets/screenshots/dashboard-change-analysis-dark.png#gh-dark-mode-only)

## Check what is actually running

Pacto compares what a running service does on the network with what its
contract declares. It watches TCP connections in the Linux kernel with eBPF
(small programs the kernel runs on events) and reports a declared port nobody
listens on, or a declared dependency the service keeps failing to reach.
`pacto run` wraps one command, `pacto agent` watches a host and the Kubernetes
operator can deploy the same agent on every node (opt-in,
`nodeAgent.enabled`).

Full results need Linux 5.11 or later with BTF (kernel type information) and
cgroup v2. They also need root or the `BPF`, `PERFMON` and `SYS_PTRACE`
capabilities. Off
Kubernetes, Linux 5.8 to 5.10 also works with the `SYS_RESOURCE` capability.
On Kubernetes the node agent has no `SYS_RESOURCE`, so plan for 5.11 or
later. See
[Runtime conformance](https://pacto.run/latest/runtime-conformance/#requirements).

## Generate contracts from what you have

`pacto init` reads a service's Dockerfile and Kubernetes manifests and writes
a contract, with a list of what it could not tell. The workload's environment
becomes a configuration schema, a URL that names another service becomes a
dependency and a probe becomes a health check. It takes many folders at
once, and `--plan` shows the result without writing anything:

```bash
pacto init --plan --output-format json services/checkout services/payments
pacto init --cluster --namespace shop --out drafts --plan
```

`--cluster` drafts a contract for every workload in the namespace that no
Pacto resource describes. See
[Draft from a running cluster](https://pacto.run/latest/contract-reference/#draft-from-a-running-cluster).

## Delivery and the autonomy ladder

Delivery is the third rung, after seeing what runs and gating each change. When
you are ready, Pacto's opt-in delivery component promotes the changes the
contract graph clears and gates each one within the approvals you set. Flux
or Argo CD still apply every version. When another tool already promotes,
delivery only gates.

> **Needs:** Kubernetes 1.30 or later with Flux; Argo CD is experimental.
> Signed records, and so the two automatic autonomy levels, need a registry
> that serves the OCI Referrers API. GHCR does not serve it.

Each Stage, one service in one environment, climbs
[the autonomy ladder](https://pacto.run/latest/how-pacto-works/#the-four-levels) from observe, where
Pacto moves nothing, to autonomous. A person confirms every step up. A change
that breaks a consumer waits for that consumer's owners, and when Pacto cannot
see enough it answers Unknown and waits for a person.

OCIOps means signed artifacts in your registry and evidence decide which
version runs where, and Git is optional. Read
[how delivery works](https://pacto.run/latest/how-pacto-works/#stages-and-records)
and [what OCIOps means](https://pacto.run/latest/why-pacto/#ociops-the-registry-is-the-source-of-truth).

## Known limitations

- A default Helm install probes health and observes metrics only in
  namespaces labelled `pacto.trianalab.io/observe`; elsewhere it observes
  health passively and reports declared metrics `Unsupported`. Set
  `controller.probing` and `controller.metricsObservation` to `on` to check
  them in every namespace; see
  [opt-in features](https://pacto.run/latest/integrations/kubernetes/troubleshooting/#opt-in-features).
- The opt-in node agent needs Linux 5.11 or later with BTF on every node; see
  [requirements](https://pacto.run/latest/runtime-conformance/#requirements).
- Signed delivery records and evidence need a registry that serves the OCI
  Referrers API; see
  [registry conformance](https://pacto.run/latest/how-pacto-works/#registry-conformance).
- Delivery runs only on Kubernetes; see
  [delivery](https://pacto.run/latest/how-pacto-works/#stages-and-records).
- `pacto init` never renders Helm chart templates and reads Compose files only
  into the inferred record; see
  [Folders init cannot read whole](https://pacto.run/latest/contract-reference/#folders-init-cannot-read-whole).

The operator's limits are listed in
[Limitations](https://pacto.run/latest/integrations/kubernetes/troubleshooting/#known-limits).

## What you keep if you stop using Pacto

Pacto invents three files:
`pacto.yaml`, an optional [`.pactoignore`](https://pacto.run/latest/contract-reference/#pactoignore) and the
`pacto.lock` that [`pacto lock`](https://pacto.run/latest/contract-reference/#lockfile) writes. Nothing outside Pacto reads any
of them. In a cluster, the `Pacto` and delivery custom resources are Pacto's
too. That is the whole of the lock-in. Everything those files wrap stays
yours, and you can check that:

- **The contract source is yours already.** `pacto.yaml` and the files beside it
  are plain YAML and JSON living in your repository, and the interfaces inside
  are the OpenAPI, AsyncAPI, gRPC and JSON Schema documents you maintained
  before Pacto existed. Delete the tooling and those files are unchanged.
- **The registry is yours already.** A published bundle is an ordinary OCI
  artifact in your own registry, such as GHCR, ECR, ACR or Artifactory. Signed
  delivery records and evidence also need a registry that serves the OCI
  Referrers API, which GHCR does not. Nothing is stored on infrastructure
  operated by the project. Pacto can record what it catches as unsigned
  statistics in a registry you name; `pacto stats` and the dashboard Metrics
  page total them, and nothing leaves your registry.
  [Measure what Pacto does](https://pacto.run/latest/investigate-a-problem/#measure-what-pacto-does)
  shows how.
- **A published bundle opens without Pacto.** It is a gzipped tar layer, so
  standard OCI tooling is enough to get the files back out (below).
- **Removing the runtime side leaves your workloads untouched.** The operator
  controller observes workloads and never modifies them, so uninstalling it
  stops the checking and leaves every workload exactly as it was. The opt-in
  delivery component writes only the version digest on the Flux or Argo CD
  source that applies each environment, so removing it leaves each environment
  on the last version it moved. Uninstalling does take Pacto's own components
  with it: the managed dashboard and Evidence Server are garbage-collected
  along with the controller, and a few cluster-scoped objects outlive the
  release and need deleting by hand. Both removal paths, and every object that
  survives them, are written down: [uninstall the CLI](https://pacto.run/latest/quickstart/#uninstall)
  and [uninstall the operator](https://pacto.run/latest/integrations/kubernetes/installation/#uninstall).

Unpacking a published bundle with no Pacto binary anywhere in reach needs
[`oras`](https://oras.land/docs/installation) and [`jq`](https://jqlang.org/download/),
neither of which is a Pacto tool:

```bash
REPO=ghcr.io/your-org/your-service
TAG=1.0.0
DIGEST=$(oras manifest fetch "$REPO:$TAG" | jq -r '.layers[0].digest')
oras blob fetch --output bundle.tar.gz "$REPO@$DIGEST"
tar -xzf bundle.tar.gz    # pacto.yaml, interfaces/, configuration/, sbom/
```

## How Pacto fits with other tools

Pacto composes the interface tools it sits between, such as OpenAPI and config
schemas, and complements the deploy tools, such as Helm and Terraform. Its
core makes no deployment decisions. The opt-in delivery component decides
which version runs where and leaves applying it to Flux or Argo CD.

[How Pacto relates to other tools](https://pacto.run/latest/why-pacto/#how-pacto-compares)
compares Pacto with nearby projects, with the criteria, a source for each row
and where each tool wins.

## Installation

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh | bash
```

[Installation](https://pacto.run/latest/quickstart/#step-1-of-5-install-pacto) covers `go install`,
building from source, pinning a version, installing without `sudo` and
uninstalling.

## GitHub Action

The `trianalab/pacto` action plans every Pacto contract in a pull request and
keeps one comment on it: the verdict, who the change affects, what changed
in each contract, refusals with their next step and inline suggestions on
`pacto.yaml`. On a push to the default branch it publishes the changed
services. It installs the Pacto release of its own commit, checked against
its checksum and provenance. `pacto ci init` writes the caller, pinned to a
release commit; see
[GitHub Actions](https://pacto.run/latest/github-actions/).

## Documentation

Full documentation at **[pacto.run](https://pacto.run)**.

Start where the site starts: the
[live demo](https://pacto.run/latest/demo/?story), then the path for what you
came to do.

- **Context:** [Pacto for agents](https://pacto.run/latest/mcp-integration/)
  connects an agent over MCP.
- **Breaking-change impact:** the [Quickstart](https://pacto.run/latest/quickstart/)
  writes a contract and checks a change.
- **Delivery and the platform side:**
  [Adopt Pacto in minutes](https://pacto.run/latest/quickstart/#run-it-on-a-cluster) puts
  Pacto on your platform.

Every term is in the [glossary](https://pacto.run/latest/glossary/), and every
command in the [CLI reference](https://pacto.run/latest/cli-reference).

---

## License

Fully open source under the [MIT](LICENSE) license, delivery included, with no
hosted service.
