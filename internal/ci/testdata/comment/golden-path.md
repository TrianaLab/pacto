<!-- pacto-ci -->
## ⚠ Golden path `go-http-postgres` 1.2.0 → 1.3.0 · 15 services created from it

![variables](https://img.shields.io/badge/variables-1%20breaking-c0392b) ![upgrade](https://img.shields.io/badge/upgrade-11%20clean%20%C2%B7%204%20conflicts-f9a825) ![template files](https://img.shields.io/badge/template%20files-1%20sensitive-6a5acd)

This revision changes 3 template files, adds `observability`. One variable becomes stricter, so `pacto init --from` calls that no longer fit are refused with `ParameterOutOfRange`.

### Services created from this path

| Revision | Services | After merge |
|---|---|---|
| `1.2.0` | 12 · `invoices`, `ledger-api`, `notify` and 9 more | behind its golden path |
| `1.1.0` | 3 · `billing-legacy`, `quotes`, `fx-rates` | behind its golden path |
| `1.3.0` | 0 | current |

### What the upgrade would do for them

```mermaid
flowchart LR
  G["go-http-postgres 1.3.0"]:::path
  A["11 services · merge cleanly"]:::ok
  G --> A
  B["4 services · conflict"]:::warn
  G --> B
  classDef path fill:#ede9fe,stroke:#6d28d9,color:#1e1b4b
  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16
  classDef warn fill:#fef9c3,stroke:#a16207,color:#422006
```

Sampled with a three-way merge (recorded revision → 1.3.0 → each repository). Pacto never pushes: each team runs the upgrade and reviews it.

| File | Clean | Conflict |
|---|---|---|
| `.github/workflows/pacto.yml` | 15 | 0 |
| `Dockerfile` | 11 | 4 · `billing-legacy`, `quotes`, `fx-rates` and 1 more |
| `pacto.yaml` | 15 | 0 |

### Template variables

- ✕ **Breaking:** `serviceName` narrowed · `minimum length 3 → 4`
- ✓ Compatible: `goVersion` widened · `enum gains 1.25`

### Template file safety

- ⚠ **`TemplateFileSensitive`** · `.github/workflows/pacto.yml`: `changes a CI workflow every new service receives; a person reviews it before publishing`

<details>
<summary><b>Files a new service gets</b> · 5 files</summary>

```text
pacto.yaml                   contract with postgresql small and observability
Dockerfile                   distroless, non-root, Go 1.24
cmd/server/main.go           HTTP server with health and readiness
.github/workflows/pacto.yml  15-line CI caller: trianalab/pacto@v5
README.md
```

</details>

<details>
<summary><b>Plan the upgrade for one service</b></summary>

```text
pacto block plan golden-path/invoices --upgrade-origin --dir <checkout of invoices>
```

Agent prompt:

```text
Connect to Pacto over MCP (https://pacto.acme.io/mcp). For service invoices, call
pacto_block_plan with upgrade_origin to 1.3.0, apply the clean files, show me the
conflicts side by side, run pacto_check, and open a pull request for the owners.
```

</details>

[Open the golden paths](https://pacto.acme.io/#/offerings?tab=golden-paths) · [Machine-readable result](https://github.com/acme/shop/actions/runs/1) · <sub>Pacto 5.0.0 · checked a1b2c3d · updated on every push</sub>
