---
# This is the getting-started page; it should win that query against any
# section that merely contains the words.
search:
  boost: 2
---

# Quickstart

<!-- pacto:promise -->
**Let agents change your platform safely.**

Pacto is the control plane for what agents and people change in your platform. Every change goes through a contract and is planned and checked against who it affects before it applies.

**See · Gate · Deliver.** See what runs and what it depends on. Gate every change on the services it breaks. Deliver it through your environments with a person deciding.

Start on your laptop: `pacto impact` tells you which services a change breaks, with no account.

**[Try it on your laptop (no account)](quickstart.md#step-5-of-5-find-the-affected-consumers)** · **[Start as a small team](run-alone-or-small-team.md)**
<!-- /pacto:promise -->

Catch a breaking change before it ships and see which consumer it breaks, in five short steps on your machine. You need no account, registry or cluster.

You write a [contract](glossary.md#contract) for `orders`, give it two consumers, then break one of them and let Pacto name it. The same check runs in CI later, so a breaking change never reaches the teams that call you by surprise.

Each box in the diagram is one step, with its commands and output:

```mermaid
flowchart LR
    %% caption: Five steps from an empty folder to the consumer a change breaks, then the same on a cluster.
    accTitle: Quickstart in five steps
    accDescr: Install Pacto, write a contract for orders, add two consumers, make a breaking change to orders and find which consumer it breaks, then run the same checks on a cluster.
    install("Install Pacto"):::core --> write("Write a contract"):::service
    write --> consumers("Add two consumers"):::service
    consumers --> breakit("Break orders"):::bad
    breakit --> impact{{"Who breaks"}}:::gate
    impact -.-> cluster("Run on a cluster"):::cluster
```

- A contract starts at two lines: a `pactoVersion` and a service name.
- Each consumer declares the range of `orders` versions it accepts.
- `pacto diff` classifies the change as breaking and exits 1, so a CI job can block the merge.
- `pacto impact` gives each consumer its own verdict: `checkout` breaks and `reporting` does not.
- With nothing saying where services run, the gate reads `unverified`: Pacto reports what it cannot see.

<div class="pd-details" markdown>
<section data-for="install" data-kicker="Step 1 of 5" markdown>

## Step 1 of 5: Install Pacto

### Via installer script

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh | bash
pacto version
```

The script checks each download's SHA-256 and puts `pacto` and the two
[official plugins](contract-reference/index.md#plugins) in `/usr/local/bin`. To install without `sudo`:

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh \
  | PACTO_INSTALL_DIR="$HOME/.local/bin" bash -s -- --no-sudo
```

If it fails with `Failed to fetch latest version`, set `GH_TOKEN` to any
GitHub token and run it again.

### Via Go or from source

```bash
go install github.com/trianalab/pacto/v5/cmd/pacto@latest
```

This needs Go 1.27.5 or later and installs no plugins. `make build` in a clone
does the same with the version stamped in.

### Update and uninstall { #uninstall }

```bash
pacto update              # latest release, checked by SHA-256
sudo rm -f /usr/local/bin/pacto \
           /usr/local/bin/pacto-plugin-schema-infer \
           /usr/local/bin/pacto-plugin-openapi-infer
rm -rf ~/.config/pacto ~/.cache/pacto
```

The last line removes registry credentials and the bundle cache. The
[support policy](support-policy.md#versions) lists which release each
`pactoVersion` needs and how to verify who built a release.

</section>
<section data-for="write" data-kicker="Step 2 of 5" markdown>

## Step 2 of 5: Write a contract

In an empty directory, create `orders/pacto.yaml` with the smallest contract
that validates:

```yaml title="orders/pacto.yaml"
pactoVersion: "2.6"
service: {name: orders}
```

Check it:

```console
$ pacto validate orders
orders is valid (service.version not declared)
...
```

`pacto validate` checks the file's shape, that its fields agree with each
other and your platform's policies. The
[contract reference](contract-reference/index.md#validation) lists
every rule.

</section>
<section data-for="consumers" data-kicker="Step 3 of 5" markdown>

## Step 3 of 5: Add a version, an API and two consumers

Give `orders` a version, an owner and an API. Replace `orders/pacto.yaml` and
add `orders/openapi.yaml`:

```yaml title="orders/pacto.yaml"
pactoVersion: "2.6"
service: {name: orders, version: 1.0.0, owner: {team: orders}}
interfaces:
  - {name: api, type: openapi, ref: openapi.yaml}
```

```yaml title="orders/openapi.yaml"
openapi: "3.0.0"
info: {title: orders, version: 1.0.0}
paths:
  /orders:
    get:
      responses: {"200": {description: OK}}
  /orders/{id}:
    get:
      responses: {"200": {description: OK}}
```

Two services call `orders`. Each one declares the range of `orders` versions
it accepts. Create `checkout/pacto.yaml` and `reporting/pacto.yaml`:

```yaml title="checkout/pacto.yaml"
pactoVersion: "2.6"
service: {name: checkout, owner: {team: checkout}}
dependencies:
  - {name: orders, ref: ../orders, compatibility: "^1.0.0"}
```

```yaml title="reporting/pacto.yaml"
pactoVersion: "2.6"
service: {name: reporting, owner: {team: finance}}
dependencies:
  - {name: orders, ref: ../orders, compatibility: ">=1.0.0"}
```

`checkout` accepts any 1.x version. `reporting` accepts 1.0.0 and everything
after it.

</section>
<section data-for="breakit" data-kicker="Step 4 of 5" markdown>

## Step 4 of 5: Make a breaking change

Copy `orders` to `orders-v2`, set `version: 2.0.0` in `orders-v2/pacto.yaml`
and delete the `/orders` path from `orders-v2/openapi.yaml`. Then compare the
two versions:

```console
$ pacto diff orders orders-v2
Classification: BREAKING
Required bump: major
Changes (2):
  [NON_BREAKING] service.version (modified): service.version modified [1.0.0 -> 2.0.0]
  [BREAKING] openapi.paths[/orders] (removed): API path /orders removed [- /orders]
breaking changes detected
```

The command exits 1 on a breaking change, so a CI job that runs it fails and
a branch protection rule blocks the merge.

</section>
<section data-for="impact" data-kicker="Step 5 of 5" markdown>

## Step 5 of 5: Find the affected consumers

`pacto impact` takes the same diff and grades every service that depends on
`orders`. `--local .` tells it where to look for them:

```console
$ pacto impact orders orders-v2 --local .
Impact: orders 1.0.0 -> 2.0.0
Classification: BREAKING
Breaking changes: 1
Potentially breaking changes: 0
Ranges: 2 declared and 0 accepted of 2 dependency edges (100%)
Affected consumers (2):
  checkout                     direct     confidence=contractual  compat=incompatible owner=checkout
    path: checkout > orders  provenance: declared  via: dependency
  reporting                    direct     confidence=contractual  compat=compatible   owner=finance
    path: reporting > orders  provenance: declared  via: dependency
    note: the range >=1.0.0 has no upper bound, so compatible only means the range >=1.0.0 accepts 2.0.0; this change is BREAKING, so check that reporting does not use what it removes or changes
By outcome: 1 incompatible, 0 unknown, 1 compatible
Most affected owners: checkout 1 (1 incompatible), finance 1
Release gate: unverified
unverified: the change is BREAKING and 2 consumers depend on orders, but none is shown to be both incompatible and running. Review each consumer, and add a source that knows where services run (for example --target-state) to tell deployed impact apart
```

Both consumers declare the same dependency and get opposite verdicts, because
each contract carries its own range: 2.0.0 is outside `checkout`'s range and
inside `reporting`'s. The note asks you to confirm that `reporting` does not
call `/orders`.

The gate reads `unverified` and the command exits 2: these files say nothing
about where the services run, so Pacto reports what it cannot see instead of
calling the change safe.
[Release gate and exit status](how-pacto-works.md#release-gate-and-exit-status)
explains the three outcomes.

</section>
<section data-for="cluster" data-kicker="On a cluster" markdown>

## Run it on a cluster { #run-it-on-a-cluster }

Keep Argo CD or Flux: Pacto stops them shipping a breaking change and moves
delivery to signed artifacts when you are ready, one application at a time
([From GitOps to OCIOps](integrations/kubernetes/delivery-setup.md#from-gitops-to-ociops)).
You turn on three rungs, one at a time:

- **See:** `--set profile=observe` ([profiles](integrations/kubernetes/installation.md#pick-a-profile))
  writes nothing outside the release namespace. It lists the workloads already
  running as inferred services, their owners and first risks within one fleet
  refresh, on the dashboard and to an agent over MCP, before any team writes a
  contract.
- **Gate:** under the default profile, `govern`, a health check holds an Argo CD Application or a Flux Kustomization
  while its Pacto is `NonCompliant`
  ([GitOps promotion gates](integrations/kubernetes/delivery-operations.md#gate-every-argo-cd-sync)).
- **Deliver:** `delivery.enabled=true` lets Stages move a signed digest onto
  your Flux or Argo CD source ([Deliver a change](integrations/kubernetes/delivery-operations.md)).
  `delivery.enabled=false` leaves it and changes nothing that runs.

Teams then get databases and other infrastructure only through the offerings
you publish ([Offer a building block to teams](offer-to-teams.md)).

For an evaluation cluster, the operator chart's quickstart values set
`profile: platform` and install an in-cluster registry, sign-in through Dex
and [delivery](glossary.md#delivery):

```bash
helm pull oci://ghcr.io/trianalab/pacto/charts/pacto-operator --untar
helm install pacto-operator ./pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  -f pacto-operator/values-quickstart.yaml
```

The install also imports the
[starter catalog](contract-reference/index.md#what-a-fresh-install-holds)'s
offerings into the in-cluster registry.

To sign in, point `pacto-dex` at your machine, forward both Services and read
the password of `admin@example.com`:

```bash
echo "127.0.0.1 pacto-dex" | sudo tee -a /etc/hosts
kubectl -n pacto-operator-system port-forward svc/pacto-dex 5556:5556 &
kubectl -n pacto-operator-system port-forward svc/pacto-dashboard 3000:3000 &
kubectl -n pacto-operator-system get secret pacto-dashboard-oidc \
  -o jsonpath='{.data.admin-password}' | base64 -d
```

These values are for evaluation only: their registry accepts anonymous pushes and
nothing speaks TLS. [Install and upgrade](integrations/kubernetes/installation.md)
covers a production install.

</section>
</div>

## Try it

Install Pacto, then open **Install Pacto** in the diagram and follow the steps:

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh | bash
```

## Next

[Write and check contracts](developers.md) for a real service, starting from
the files it already has.
