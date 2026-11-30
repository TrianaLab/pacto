# Write a contract and check a change

Give each service you own a contract, and Pacto tells you before every merge which consumers your change breaks.

Six steps take a service from no contract to delivery through Stages. The
first four run on your machine and the last two in your pipeline and cluster.
The [Quickstart](quickstart.md) runs steps 1 to 4 on a two-line contract first.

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

`pacto init` reads the Dockerfile, Kubernetes files, Helm chart, Compose file and owner files a folder holds and writes `pacto.yaml` with the files it references, such as a configuration schema. A folder with none of those gets a starter template (mode `blank` in `--output-format json`). Init keeps a `pacto.yaml` that is already there, so you can run it again after you fix a folder. The plan lists the services each one calls, what init could not tell under **Unknown** and what to do **Next**. [What pacto init reads](pactify.md) lists every source, every flag and what init never reads.

You can start from somewhere else too:

- **A golden path.** List your platform team's with `pacto fleet entities --template`, then run `pacto init <dir> --from <path> --owner <team>` ([Create a service from a golden path](golden-paths.md)).
- **A running cluster.** `pacto init --cluster --namespace <ns> --out <dir>` drafts a contract for each workload no Pacto describes ([Draft from a running cluster](pactify.md#draft-from-a-running-cluster)).
- **An agent.** The MCP tool `pacto_create` with `pactify: true` plans the same contracts and writes them only when the agent sets `dry_run` to false.

<!-- TODO(494-rebase): name the pacto_block_* tool an agent uses here once the block kernel lands; pacto_create is folded into it. -->

</section>
<section data-for="gaps" data-kicker="Step 2 of 6" markdown>

## Step 2 of 6: Fill in what init could not tell

Work through the **Unknown** list of each service.

- **Dependencies.** Replace each `compatibility: unknown` with the versions your service accepts, such as `^2.0.0` for any 2.x. With the other service's contract in `--fleet`, init proposes a range in a comment. Until you declare one, impact cannot tell whether a change to that dependency breaks your service, and a `BREAKING` change stays unverified. Then run `pacto lock .` ([Lockfile](lockfile.md)).
- **Interfaces.** Pacto sees API changes only in an interface the contract declares. The `openapi-infer` plugin writes `interfaces/openapi.yaml` from FastAPI or Huma code; run it from the service folder with the project's dependencies installed.
- **Configuration.** If your configuration already ships a JSON Schema, such as a Helm chart's `values.schema.json`, vendor that file into the folder and point `configurations[].schema` at it. Otherwise the `schema-infer` plugin writes one from a config file, resolved relative to the folder.
- **Infrastructure.** Find what your platform team offers with `pacto fleet search --offering <slug>` and pick a version with `pacto fleet versions <slug>`. `pacto validate` checks the values you write against the provider's schema ([Provision infrastructure through contracts](provision-infrastructure.md)).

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
    the schema exists, or list it in [`.pactoignore`](pactoignore.md).

Both plugins ship as separate binaries. The installer script fetches them; `go install` and `make build` build only `pacto` ([Official plugins](plugins.md#official-plugins)).

</section>
<section data-for="validate" data-kicker="Step 3 of 6" markdown>

## Step 3 of 6: Validate

```bash
for d in services/*/; do pacto validate "$d"; done
pacto init --plan services/payments --fleet services
```

`--fleet` reads the other contracts and lists the services that declare this one under `Used by`. [Validation layers](contract-reference/validation.md) lists every rule and error code, and [Contract sections](contract-reference/sections.md) every field.

</section>
<section data-for="impact" data-kicker="Step 4 of 6" markdown>

## Step 4 of 6: Check a change before it ships

```bash
pacto diff oci://ghcr.io/acme/payments:1.4.0 services/payments
pacto impact oci://ghcr.io/acme/payments:1.4.0 services/payments --local services
```

`pacto diff` classifies the change as `NON_BREAKING`, `POTENTIAL_BREAKING` or `BREAKING`. `pacto impact` lists the services that depend on yours, whether each accepts the new version, where they run and who owns them, and ends with a release gate. [Check a change before it ships](impact.md#check-a-change-before-it-ships) explains the gate and its exit codes.

### What each command answers

| Command | Question it answers |
| --- | --- |
| `pacto validate` | Is this contract legal? |
| `pacto diff` | Is my change breaking for anyone who uses it? |
| `pacto impact` | Which consumers, and where do they run? |
| The [operator](integrations/kubernetes/overview.md), a controller you install in the cluster | Does reality still match what was declared? |

`validate` and `diff` pay off at one service; `impact` and the graph of who calls whom pay off at the second consumer.

</section>
<section data-for="ci" data-kicker="Step 5 of 6" markdown>

## Step 5 of 6: Publish a version

You need a registry login (`pacto login registry.example -u <user>` or `docker login`), a Docker builder that writes an image to a folder (`docker buildx create --use --driver docker-container`) and a CI that hands out an OIDC token, or a cosign key. In your build pipeline, on the merged commit:

```bash
pacto ci              # what would be published, and the version; writes nothing
pacto ci --publish    # publish it
```

`pacto ci --publish` builds the image, pushes it with your Kubernetes files and the contract and signs them, keyless as the CI identity unless you pass `--sign-key`. With no `service.version` declared, the first version is `1.0.0` and each later one raises the number the change needs. A declared version too small for the change is refused, and a published version is never overwritten ([Publish from CI](publish-from-ci.md)).

</section>
<section data-for="stages" data-kicker="Step 6 of 6" markdown>

## Step 6 of 6: Ship through Stages

Delivery is opt-in, installed once per cluster ([Install](integrations/kubernetes/delivery-setup.md#install)). With delivery on, Pacto creates a [Stage](glossary.md#stage) for each environment of the installation ladder (`staging`, then `production`) once a signed version is published. Each Stage starts on observe: it moves nothing, and your GitOps tool keeps applying the tag you deploy until you [leave observe](autonomy.md#leaving-observe).

```bash
kubectl get stages.delivery.pacto.trianalab.io -A          # the digest each Stage runs
pacto delivery history -n staging --stage my-service-staging
```

When Pacto holds a change and asks you, read the question, then answer `approve`, `accept-unknown` or `reject`:

```bash
pacto delivery explain -n prod <change>
pacto delivery approve -n prod <change> --decision approve
```

In the dashboard, **Delivery** opens the **Inbox** of changes waiting for your decision. [Decide, unfreeze and roll back](pactify-decide.md) says why you were asked and what you need to be allowed to answer.

</section>
</div>

## Try it

Plan the contracts for every service folder in your repository; the plan changes nothing:

```bash
pacto init --plan services/*
```

## Verify

Run `pacto dashboard` and open your service. [The service page](dashboard-service-page.md) shows its owner and contract, the dependencies it declares with a count of those outside the range you accept and the version each Stage runs.

## Next

Check every pull request automatically: [Put it in your repository](ci.md).
