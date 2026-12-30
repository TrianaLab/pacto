# Describe a service

Give each service you own a contract, and Pacto tells you before every merge which consumers your change breaks.

Six steps take a service from no contract to delivery through Stages. The
first four run on your machine and the last two in your pipeline and cluster.
A golden path from your platform team can replace the first step. Steps 1 to
3 let Pacto See the service, steps 4 and 5 Gate each change on its consumers
and step 6 Delivers it.

Select a step for its commands:

```mermaid
flowchart LR
    %% caption: Six steps from a first contract to delivery through Stages.
    accTitle: From a first contract to delivery
    accDescr: pacto init, fill the gaps, pacto validate, pacto impact, pacto ci to publish, then ship through Stages.
    init("1 pacto init"):::core --> gaps(["2 fill the gaps"]):::actor --> validate("3 pacto validate"):::core
    validate --> impact("4 pacto impact"):::core --> ci{{"5 pacto ci"}}:::gate --> stages[["6 Stages"]]:::stage
```

- `pacto init` writes a contract from the Dockerfile, Kubernetes files, Helm chart and owner files a folder already holds.
- Each dependency needs the range of versions you accept, or impact cannot tell whether a change breaks you.
- `pacto impact` lists who depends on your service, whether each accepts the new version and who owns it.
- `pacto ci --publish` builds, pushes and signs a version and never overwrites a published one.
- Delivery is opt-in, and each Stage starts on observe: it moves nothing until you choose.

<div class="pd-details" markdown>
<section data-for="init" data-kicker="Step 1 of 6" markdown>

## Step 1 of 6: Write or generate the contract

From the root of your repository, plan every service folder at once, then write the contracts:

```bash
pacto init --plan services/*            # what init would write; changes nothing
pacto init --owner payments services/*
```

`pacto init` reads the Dockerfile, Kubernetes files, Helm chart, Compose file and owner files a folder holds and writes `pacto.yaml`. Init keeps a `pacto.yaml` that is already there, so you can run it again after you fix a folder. The plan lists the services each one calls, what init could not tell under **Unknown** and what to do **Next** ([What pacto init reads](contract-reference/index.md#pactify)). For several services, the plan lists their folders under **Next**.

You can start from somewhere else too:

- **A golden path.** See [Publish a golden path](#golden-paths) below.
- **A running cluster.** `pacto init --cluster --namespace <ns> --out <dir>` drafts a contract for each workload no Pacto describes ([Draft from a running cluster](contract-reference/index.md#draft-from-a-running-cluster)).
- **An agent.** The MCP tool `pacto_block_plan` with kind `service`, start `scratch` and a `dir` plans the contract of one folder and writes nothing.

</section>
<section data-for="gaps" data-kicker="Step 2 of 6" markdown>

## Step 2 of 6: Fill in what init could not tell

Work through the **Unknown** list of each service.

- **Dependencies.** Replace each `compatibility: unknown` with the versions your service accepts, such as `^2.0.0` for any 2.x. With the other service's contract in `--fleet`, init proposes a range in a comment. Until you declare one, impact cannot tell whether a change to that dependency breaks your service, and a `BREAKING` change stays unverified. Then run `pacto lock .` ([Lockfile](contract-reference/index.md#lockfile)).
- **Interfaces.** Pacto sees API changes only in an interface the contract declares. The `openapi-infer` plugin writes `interfaces/openapi.yaml` from FastAPI or Huma code; run it from the service folder with the project's dependencies installed.
- **Configuration.** If your configuration already ships a JSON Schema, such as a Helm chart's `values.schema.json`, vendor that file into the folder and point `configurations[].schema` at it. Otherwise the `schema-infer` plugin writes one from a config file, resolved relative to the folder.
- **Infrastructure.** Find what your platform team offers with `pacto fleet search --offering <slug>` and pick a version with `pacto fleet versions <slug>`. `pacto validate` checks the values you write against the provider's schema ([use what your platform offers](#service)).

```bash
cd services/payments
pacto generate openapi-infer . -o .
pacto generate schema-infer . --option file=config.yaml -o .
```

Then declare the interface in `pacto.yaml`:

```yaml
interfaces:
  - name: api
    type: openapi
    ref: interfaces/openapi.yaml
```

!!! warning "Delete the config file the plugin read"
    A service folder is published whole: `pacto pack` and `pacto push` upload
    every file in it, so `pacto pull` hands your config values, secrets
    included, to anyone who can read the artifact. Delete `config.yaml` once
    the schema exists, or list it in [`.pactoignore`](contract-reference/index.md#pactoignore).

Both plugins ship as separate binaries. The installer script fetches them; `go install` and `make build` build only `pacto` ([Official plugins](contract-reference/index.md#official-plugins)).

### Level 1: use what your platform offers { #service }

A service uses the offerings your platform team publishes and sets their
values, the first of the [levels of building](how-pacto-works.md#levels).
The contract references an offering twice: a dependency carries the version
range and a configuration reference carries the request:

```yaml
pactoVersion: "2.4"
dependencies:
  - name: postgresql
    ref: oci://ghcr.io/trianalab/pacto/catalog/postgresql
    required: true
    compatibility: ^1.3.0
configurations:
  - name: database
    ref: oci://ghcr.io/trianalab/pacto/catalog/postgresql:1.3.0
    configuration: provisioning
    required: true
    values:
      class: medium
      version: "17"
      storageGi: 50
```

- An environment file may change only the fields the offering marks `tunable` ([offering parameters](contract-reference/index.md#offering-parameters)).
- `pacto validate` (`pacto_check` for an agent) checks the values and fails with `CONFIG_REF_UNRESOLVED` when it cannot fetch the offering; `pacto lock` pins it.
- The published revision is the request. An agent follows the MCP prompt `pacto_create_infrastructure` and never approves.
- The service page's **Resources** section, `pacto fleet entity service <key>` and `pacto_fleet_entity` show each [resource it consumes](operational-graph-reference.md#resources-a-service-consumes) per environment.
- The workload reads the [connection Secret](contract-reference/index.md#connection-secrets) the adapter writes.
- `set_environment_values` changes a request and `remove_configuration_refs` retires it; a retire keeps a stateful resource's data ([delete it](integrations/kubernetes/delivery-setup.md#delete-kept-data)).

In the dashboard
:   **Build** > **A service**

</section>
<section data-for="validate" data-kicker="Step 3 of 6" markdown>

## Step 3 of 6: Validate

```bash
for d in services/*/; do pacto validate "$d"; done
pacto init --plan services/payments --fleet services
```

`--fleet` reads the other contracts and lists the services that declare this one under `Used by`. [Validation layers](contract-reference/index.md#validation) lists every rule and error code, and [Contract sections](contract-reference/index.md#sections) every field.

</section>
<section data-for="impact" data-kicker="Step 4 of 6" markdown>

## Step 4 of 6: Check a change before it ships

```bash
pacto diff oci://ghcr.io/acme/payments:1.4.0 services/payments
pacto impact oci://ghcr.io/acme/payments:1.4.0 services/payments --local services
```

`pacto diff` classifies the change as `NON_BREAKING`, `POTENTIAL_BREAKING` or `BREAKING`. `pacto impact` lists the services that depend on yours, whether each accepts the new version, where they run and who owns them, and ends with a release gate. [Check a change before it ships](how-pacto-works.md#check-a-change-before-it-ships) explains the gate and its exit codes.

### What each command answers

| Command | Question it answers |
| --- | --- |
| `pacto validate` | Is this contract legal? |
| `pacto diff` | Is my change breaking for anyone who uses it? |
| `pacto impact` | Which consumers, and where do they run? |
| The [operator](how-pacto-works.md#clusters), a controller you install in the cluster | Does reality still match what was declared? |

`validate` and `diff` pay off at one service; `impact` and the graph of who calls whom pay off at the second consumer.

</section>
<section data-for="ci" data-kicker="Step 5 of 6" markdown>

## Step 5 of 6: Publish a version

You need a registry login (`pacto login registry.example -u <user>` or `docker login`), a Docker builder that writes an image to a folder (`docker buildx create --use --driver docker-container`) and a CI that hands out an OIDC token, or a cosign key. In your build pipeline, on the merged commit:

```bash
pacto ci              # what would be published, and the version; writes nothing
pacto ci --publish    # publish it
```

`pacto ci --publish` builds the image, pushes it with your Kubernetes files and the contract and signs them, keyless as the CI identity unless you pass `--sign-key`. With no `service.version` declared, each version raises the number the change needs, and a published version is never overwritten ([Check a change in CI](ci.md)).

</section>
<section data-for="stages" data-kicker="Step 6 of 6" markdown>

## Step 6 of 6: Ship through Stages

Delivery is opt-in, installed once per cluster ([Install](integrations/kubernetes/delivery-setup.md#install)). With delivery on, Pacto creates a [Stage](glossary.md#stage) for each environment (`staging`, then `production`) once a signed version is published. Each Stage starts on observe: it moves nothing until you [leave observe](integrations/kubernetes/delivery-setup.md#leaving-observe).

```bash
kubectl get stages.delivery.pacto.trianalab.io -A          # the digest each Stage runs
pacto delivery history -n staging --stage my-service-staging
```

When Pacto holds a change and asks you, read the question, then answer `approve`, `accept-unknown` or `reject`:

```bash
pacto delivery explain -n prod <change>
pacto delivery approve -n prod <change> --decision approve
```

In the dashboard, **Delivery** opens **Needs you**, the changes waiting for your decision ([Deliver a change](integrations/kubernetes/delivery-operations.md)).

</section>
</div>

A golden path gives you a better first step than an empty folder: a signed bundle your platform team publishes, which every new service of its kind starts from. The fleet then links the service back to the path it came from.

```mermaid
flowchart LR
    %% caption: The platform team publishes a path; you, the dashboard or an agent create a service from it.
    accTitle: A service from a golden path
    accDescr: The platform team publishes a golden path. You find it, Pacto checks who signed it, and pacto init --from creates the service, or the dashboard or an agent does. The plugins you name add files.
    publish[("Golden path")]:::registry --> find("Find one"):::service
    find --> trust{{"Trust"}}:::gate
    trust --> create("pacto init --from"):::core
    ui(["Dashboard or agent"]):::agent --> create
    create --> plugins("Plugins"):::external
```

- A golden path is a signed Pacto bundle whose contract declares `service.template`.
- `pacto init --from` copies the path and gives the new service its own name, owner, version and signing key.
- Pacto checks who signed the path; with no template key the signature step reads `unknown`.
- The new contract is validated with every reference resolved before any file is written.
- The dashboard and agents create services from the same path.

<div class="pd-details" markdown>
<section data-for="publish" data-kicker="Platform team" markdown>

## Publish a golden path { #golden-paths }

A golden path holds the contract and files every new service of its kind
starts with, marked by `service.template`. Your platform team publishes it,
as [Save it as a golden path](offer-to-teams.md#golden-path) shows, and the
fleet lists the offerings it requires as its requirements.

</section>
<section data-for="find" data-kicker="Developer" markdown>

## Find one { #find-one }

List the paths with `pacto fleet entities --template`, the MCP tool
`pacto_fleet_entities` with `template: only` or **Golden paths** in the
dashboard's sidebar. Each path shows its summary, requirements, plugins,
signature and a command to copy.

![The Golden paths tab of Offerings: each path with the services it created](assets/screenshots/dashboard-golden-paths-light.png#only-light)
![The Golden paths tab of Offerings: each path with the services it created](assets/screenshots/dashboard-golden-paths-dark.png#only-dark)

Each surface finds the paths
[published](integrations/kubernetes/delivery-setup.md#the-organization-index-entry) under a registry: the
chart's `registry` value, `pacto dashboard --registry ghcr.io/acme` or
`--discover ghcr.io/acme` on the CLI and MCP. GHCR serves no `_catalog`, so
there a path with no index entry is unknown, never absent.

A golden path runs nowhere and never counts as a running service or as a
consumer. A deployed service that declares `service.template` raises
`GOLDEN_PATH_DEPLOYED`. Templates from a
[Backstage catalog](any-platform.md#software-templates) show as inferred
golden paths until a person accepts one.

</section>
<section data-for="trust" data-kicker="Check" markdown>

## Trust { #trust }

Pacto checks the signature against the template keys (`role: template`) of a
trust config, read from `--trust` or `PACTO_DELIVERY_TRUST`. When the trust
config names a template key, a path no matching key signed creates nothing.
When it names none, or the path is a directory, the signature step says
`unknown`: neither a pass nor a failure
([an example](investigate-a-problem.md#check-who-signed-a-golden-path)).

The fleet shows a path's signature as Verified when its signer is accepted
by a publisher rule, a pin or a signed policy
([which publishers Pacto accepts](integrations/kubernetes/access-and-security.md#which-publishers-pacto-accepts)).
A service created from the path keeps its signature step `unknown`; only the
creation step, checked against your template keys, can say `done`.

</section>
<section data-for="create" data-kicker="Developer" markdown>

## Create a service

```bash
pacto init gift-cards --from oci://ghcr.io/acme/paths/http-service:1.0.0 \
  --owner checkout --domain commerce --registry ghcr.io/acme --plan
```

`--plan` shows the contract, the files and the steps and changes nothing; run
the command again without it to write them. The new service keeps the path's
interfaces, dependencies and configurations and gets its own name, version
`0.1.0`, owner, domain and signing key. `service.origin` records the path it
came from. `--values` and `--set` change any field first, and `--delivery`
also plans its Pacto resource.

Pacto validates the result with every reference resolved before it writes
anything, and it only adds files: a folder that already holds a `pacto.yaml`
is refused.

</section>
<section data-for="ui" data-kicker="Dashboard or agent" markdown>

## Create a service from the dashboard or an agent { #create-a-service-from-the-dashboard-or-an-agent }

With a registry, a golden path's page in the dashboard offers **Start from
it**, which opens the service builder with what the path brings. Name the
service, pick its owner team, set the values of each offering, then
**Review and publish**. A service found running with no contract offers
**Describe it in a contract**, which opens **Build a service** started from
its workload. Pacto holds no Git token.

An agent plans the same service with `pacto_block_plan`, kind `golden-path`
and start `golden_path`, over `pacto mcp --transport stdio`, and
`pacto_block_publish` writes only a `draft-<n>` that a person signs. Both need `create` on
`services.pacto.trianalab.io` in the namespace the caller names; a default
install lets nobody create until granted.

</section>
<section data-for="plugins" data-kicker="Optional" markdown>

## Plugins { #plugins }

Only the plugins you name run, and Pacto never fetches one:
`--run-plugins dockerfile,github-actions`. A plugin reads a temporary copy of
the planned files and adds the files it returns, such as a CI workflow. When
the trust config names a template key, plugins run only from a verified path.

</section>
</div>

## Try it

Plan the contracts for every service folder in your repository; the plan changes nothing:

```bash
pacto init --plan services/*
```

## Next

Check every pull request automatically: [Check a change in CI](ci.md).
