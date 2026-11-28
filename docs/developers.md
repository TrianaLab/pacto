# Pacto for Developers

You own the service, so you own its contract. This guide shows how to write one next to your code: a `pacto.yaml` file that says what your service exposes, what it needs and how it behaves. Platform engineers, CI and other teams then read the same file instead of asking you.

New to Pacto? Start with the five-minute [Quickstart](quickstart.md). The
[CLI reference](cli-reference.md) lists every command and
[contract sections](contract-reference/sections.md) lists every field.

---

## Your workflow

```mermaid
flowchart LR
    A[Write code] --> B[Infer schemas]
    B --> C[Define pacto.yaml]
    C --> D[pacto validate]
    D --> F[pacto ci]
    F --> G[CI / Platform picks it up]
```

### 1. Initialize your contract

```bash
pacto init my-service
```

This creates a `my-service/` directory (a [bundle](glossary.md#bundle)) with a valid starter contract. Edit `pacto.yaml` to match your service.

### 2. Infer schemas from your code (optional)

If your config already ships a JSON Schema, such as your Helm chart's `values.schema.json`, vendor that file into your bundle and point `configurations[].schema` at it. Otherwise the `schema-infer` plugin generates one from a config file.

#### Generating a configuration schema

Pacto resolves the `--option file=` path relative to the **bundle directory**, so keep the config file inside the bundle. With `config.yaml` in `my-service/`:

```bash
pacto generate schema-infer my-service --option file=config.yaml -o my-service
```

This generates `my-service/config.schema.json`. Reference it in your contract:

```yaml
configurations:
  - name: default
    required: true
    schema: config.schema.json
```

!!! warning "Secret leak trap"
    The plugin leaves your `config.yaml` sitting in the bundle, and **a bundle
    directory is published whole**. `pacto pack` and `pacto push` upload every file
    under it, so `pacto pull` hands your config values, secrets included, to anyone
    who can read the artifact. The contract needs only the inferred schema. Delete
    the input once the schema exists, or list it in
    [`.pactoignore`](pactoignore.md) if you want to keep it beside the contract.

#### Generating an OpenAPI spec

If your service exposes an HTTP API using FastAPI or Huma, use the `openapi-infer` plugin to extract an OpenAPI 3.1 spec from your source code:

```bash
# Auto-detect the framework: FastAPI or Huma (generates interfaces/openapi.yaml)
pacto generate openapi-infer my-service -o my-service

# Override framework detection
pacto generate openapi-infer my-service -o my-service --option framework=fastapi
```

Both plugins need the `pacto.yaml` that step 1 wrote. The starter contract
already points its `api` interface at `interfaces/openapi.yaml`. A contract
that `pacto init` read from a Dockerfile and manifests has an interface only
when it found an OpenAPI file, so add the `interfaces` entry yourself.

Both plugins live in a separate repository and ship as separate binaries. The installer script fetches them alongside the CLI; `go install` and `make build` build only `pacto`. See [Official plugins](plugins.md#official-plugins) for how to get them.

### 3. Define the contract

See [Contract sections](contract-reference/sections.md) for interfaces, workload, state and capabilities; [Dependencies and state](contract-reference/dependencies-and-state.md) for dependencies; and [Configuration and policy](contract-reference/configuration-and-policy.md) for configurations and policies.

### 4. Validate and publish

```bash
pacto ci              # on a pull request: validate and plan every service
pacto ci --publish    # on the merged commit: publish every changed service
```

See [Validation layers](contract-reference/validation.md) for the rules and error codes. In CI, `pacto ci init` writes the one step that runs both; see [Put it in your repository](ci.md). A published version is signed and never overwritten.

On Kubernetes, the [operator](integrations/kubernetes/overview.md) checks what your service does on the network against this contract. See [runtime conformance](integrations/kubernetes/runtime-conformance.md).

---

## Offerings and infrastructure

Your platform team may publish contracts for the infrastructure it offers, such
as a PostgreSQL database. Find them on the dashboard's Offerings page or with
`pacto fleet search --offering <slug>`, pick a version with
`pacto fleet versions <slug>`, then reference the contract from yours and write
the values its schema lets you control. `pacto validate` checks those values
against the provider's schema, and the Offerings page shows what the platform
reports about your resource. See
[Provision infrastructure through contracts](provision-infrastructure.md).

---

## Golden paths

Your platform team may publish golden paths: contracts a new service starts
from. List them with `pacto fleet entities --template` or on the dashboard's
Golden paths page, then create your service with
`pacto init <dir> --from <path> --owner <team>`. See
[Create a service from a golden path](golden-paths.md).

---

## What each command answers

| Command | Question it answers |
| --- | --- |
| `pacto validate` | Is this contract legal? |
| `pacto diff` | Is my change breaking for anyone who uses it? |
| `pacto impact` | Which consumers, and where do they run? |
| The [operator](integrations/kubernetes/overview.md), a controller you install in the cluster | Does reality still match what was declared? |

`validate` and `diff` pay off at one service; `impact` and the graph of who
calls whom pay off at the second consumer.

---

## What's next

- [Contract reference](contract-reference/index.md): every field, precisely
- [Composition patterns](patterns/index.md): the compositions these primitives
  are usually assembled into
- [CLI reference](cli-reference.md): every command and flag
- [For platform engineers](platform-engineers.md): the other side of the same
  contract
