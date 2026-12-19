# Contributing to Pacto

Thanks for helping. This guide gets you from a fresh clone to a merged pull request. The short version:

1. Fork, clone and run `make build`.
2. Make your change, with tests (coverage must stay at 100%).
3. Run `make ci` before you push.
4. Title the pull request `type: description`, for example `fix: handle empty refs`.
5. Add a changeset (`npx changeset`) if users will notice the change.

## Code of Conduct

By participating in this project, you agree to treat all contributors with respect and maintain a welcoming, inclusive environment.

## Getting Started

### Prerequisites

To build and test the Go engine:

- [Go 1.26+](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- A terminal with `make` available
- [golangci-lint](https://golangci-lint.run/welcome/install/) (for linting)

`make ci` runs the gates for the whole monorepo, so it needs more than that:

- [Node 22+](https://nodejs.org/) and npm — the dashboard frontend gates and the release orchestrator's Node tests
- [Helm](https://helm.sh/docs/intro/install/) and [helm-docs](https://github.com/norwoodj/helm-docs) — the operator chart gates
- [Python 3.12+](https://www.python.org/downloads/) with `pip install -r docs/requirements.txt` — the documentation gates
- Network access on first run: `ci-cyclo` fetches `gocyclo`, and the operator's tests download envtest assets

### Setting Up Your Development Environment

1. **Fork and clone the repository:**

   ```bash
   git clone https://github.com/<your-username>/pacto.git
   cd pacto
   ```

2. **Install dependencies:**

   ```bash
   go mod download
   ```

3. **Build the binary:**

   ```bash
   make build
   ```

4. **Run the full CI pipeline locally:**

   ```bash
   make ci
   ```

   This runs the same checks as a pull request in GitHub Actions: formatting, vet, complexity, lint, unit tests at 100% coverage, the CLI integration suite, the frontend suite, the operator tests and the chart checks. **Run it before every push.** The kind, Compose and browser tests need Docker and run in their own CI jobs.

   Individual targets:

   ```bash
   make test              # unit tests
   make test-integration  # in-process CLI integration suite (build tag `integration`)
   make lint              # gofmt, go vet and the U+00A7 gate, failing as CI does
   make coverage          # coverage report with HTML output
   ```

   `make e2e` is a deprecated alias for `make test-integration`.

   Acceptance scenarios run one at a time (thin aliases over the
   `test-acceptance-*` targets):

   ```bash
   make e2e-operational-graph       # kind: FULL vertical (operator + dashboard + Evidence Server + registry), asserts end to end
   make e2e-operational-graph-core  # cluster-free fleet story: graph, evidence, OTel, reconcile, impact
   make e2e-otel                    # OTel observation acceptance (part of the operational-graph-core run)
   make e2e-dashboard-wasm          # browser (Playwright) suite against the built WASM dashboard demo
   make e2e-reconcile-kind          # kind: full operator reconcile cycle (dashboard enabled)
   make e2e-dashboard-kind          # kind: dashboard enabled/disabled lifecycle, no crashloop
   make e2e-evidence-kind           # kind: operator-managed Evidence Server + real in-cluster ingestion
   make e2e-upgrade-kind            # kind: real v4 -> v5 chart + CRD migration
   make e2e-day-one                 # kind: day-one budget, inferred to delivered, person and MCP-only agent runs
   make e2e-runtime-conformance-kind # kind: eBPF node agent + runtime conformance of every contract field
   make e2e-runtime-docker          # Docker: host agent judging labelled containers with eBPF
   make e2e-runtime-run             # Docker: pacto run, privileged (eBPF) and unprivileged (/proc)
   ```

   [kind](https://kind.sigs.k8s.io/) runs a throwaway Kubernetes cluster inside
   Docker. The `-kind` scenarios each create one (reused via
   `KIND_CLUSTER`) and, on failure, dump cluster diagnostics before exiting. To
   keep a failed cluster and its namespace for inspection instead of tearing it
   down, set `KEEP_E2E_CLUSTER=1` (e.g. `KEEP_E2E_CLUSTER=1 make e2e-reconcile-kind`).
   `make e2e-runtime-conformance-kind-up` leaves the eBPF node agent scenario
   running the same way, with `-status`, `-logs` and `-down` beside it.
   `make e2e-delivery-demo` plays the
   [Kubernetes delivery demo](docs/examples/dashboard-demo.md#kubernetes) (about 45
   minutes); `DELIVERY_DEMO_SHARD=browser` runs one of its CI shards.

   **Test the whole product locally.** One command installs the operator,
   dashboard, Evidence Server and a registry with sample contracts, and leaves
   the cluster running so you can click through it in a browser:

   ```bash
   make e2e-operational-graph-up      # bring it up and leave it running (prints how to reach the dashboard)
   make e2e-operational-graph-status  # component health
   make e2e-operational-graph-logs    # component logs
   make e2e-operational-graph-down    # tear it down
   ```

   After `-up`, port-forward the dashboard and open the graph:

   ```bash
   export KUBECONFIG=$(mktemp) && kind get kubeconfig --name pacto-og > $KUBECONFIG
   kubectl -n pacto-system port-forward svc/pacto-dashboard 8080:3000
   open http://localhost:8080/#/
   ```

   For the same product story with **no cluster at all**, the in-browser WASM demo
   runs the real dashboard + API compiled to wasm over embedded data:

   ```bash
   make -C examples/demo build && make -C examples/demo serve   # then open the printed URL
   ```

   The docs site (which embeds the WASM demo at `/demo/`) is built by
   `make docs` / `make docs-build`.

## How to Contribute

### Reporting Bugs

If you find a bug, please [open an issue](https://github.com/TrianaLab/pacto/issues/new?template=bug_report.yml) using the bug report template. Include:

- Steps to reproduce the issue
- Expected vs. actual behavior
- Your environment (OS, Go version, Pacto version)
- Relevant logs or error messages

### Suggesting Features

Have an idea? [Open a feature request](https://github.com/TrianaLab/pacto/issues/new?template=feature_request.yml) using the feature request template. Describe the problem you're trying to solve and the solution you'd like to see.

A feature request answers these questions, which come from the [tenets](MANIFEST.md#tenets):

1. Which part of the answer to "which services does this change break" does it improve?
2. Does it work for a service whose code Pacto does not own?
3. Does it build on an artifact that already exists, such as OCI, OpenAPI, AsyncAPI or Kubernetes, instead of creating a new place for the same facts?
4. Does it keep the core observe-only? A feature that acts belongs to the opt-in delivery component.
5. Which real failure that someone hit does it come from?

### Submitting Changes

1. **Create a branch** from `main`:

   ```bash
   git checkout -b feat/my-feature
   ```

   Use a descriptive branch name with a prefix: `feat/`, `fix/`, `docs/`, `refactor/`, `test/`.

2. **Make your changes.** Keep commits focused and atomic.

3. **Write or update tests.** All new functionality must include tests. All bug fixes must include a regression test. The project requires **100% total statement coverage** across the measured packages — see [Testing](#testing).

4. **Run the CI pipeline locally before pushing:**

   ```bash
   make ci
   ```

   This is the same set of gates GitHub Actions runs on a pull request. The kind, Compose and browser acceptances run only in CI.

5. **Write a clear commit message** following the project's convention:

   ```text
   feat: add support for gRPC interface validation
   fix(oci): resolve $ref in nested configuration schemas
   feat!: rename the readiness gate field
   ```

   CI checks your **pull request title** and leaves individual commit messages alone: `.github/workflows/pr-title.yml` requires `<type>[(scope)][!]: <description>`, where type is one of `feat`, `fix`, `docs`, `chore`, `refactor`, `test`, `ci`, `perf`, `build` or `style`. Put `!` before the colon for a breaking change.

6. **Open a pull request** against `main`. Fill in the PR template and link any related issues.

## Development Guidelines

### Project Structure

```text
pacto/
  cmd/pacto/          # CLI entrypoint (bootstrap only)
  cmd/gendocs/        # CLI docs generator
  pkg/                # Public, reusable core packages
    contract/         #   Domain model (Contract, Bundle, types)
    validation/       #   Three-layer validator (structural, cross-field, policy)
    diff/             #   Change classifier
    graph/            #   Dependency resolver
    doc/              #   Markdown documentation generator
    sbom/             #   SBOM parser and differ
    override/         #   YAML override engine
    plugin/           #   Plugin protocol and runner
  internal/           # Internal packages (not importable externally)
    app/              #   Application service layer (orchestrates pkg/*)
    cli/              #   Cobra command handlers (thin adapters)
    mcp/              #   MCP server adapter
    update/           #   Version update checker
    testutil/         #   Shared test utilities
  integrations/       # Delivery outside the CLI
    kubernetes/       #   The operator: a second Go module, its own go.mod
  tests/              # Tests that span packages
    integration/      #   CLI driven in process against a real registry
    architecture/     #   Structural rules about the repository itself
    acceptance/local/ #   Whole user stories, no cluster
    acceptance/kind/  #   The product against a real Kubernetes cluster
    release/          #   The release system produces what it claims
  docs/               # Documentation site (MkDocs)
  examples/           # Runnable demos, including the Compose fleet
  release/            # The release pipeline, its units and its scripts
  scripts/            # Build and install scripts
```

Core domain logic lives in `pkg/` and can be imported by external projects. Infrastructure and CLI wiring lives in `internal/`. `integrations/kubernetes` is a separate Go module with its own `go.mod`, joined to the root by `go.work` — never run `go mod tidy` there, because the workspace carries a `replace` that tidy cannot see.

[ARCHITECTURE.md](ARCHITECTURE.md) explains why the tree is shaped this way: the dependency graph, the layer boundaries and the invariants a change must preserve.

### Code Style

- Follow standard Go conventions and idioms.
- Code must pass `golangci-lint` (run via `make ci`).
- Keep functions small and focused. Cyclomatic complexity must stay at 15 or below.
- Use meaningful names for variables, functions and packages.

### Testing

Pacto has eight test levels. **A test belongs to exactly one**, chosen by what
it checks — never by its filename, its language or the feature that happened to
introduce it.

| # | Level | What it checks | Lives in | Language | Run with |
|---|-------|----------------|----------|----------|----------|
| 1 | Unit | One package, in isolation | beside the code (`*_test.go`, `*.test.ts`) | Go, TypeScript | `make test`, `make ci-ui` |
| 2 | Integration | Several real components wired together, nothing over a network a user could reach | `tests/integration/`, `integrations/kubernetes/test/` | Go | `make test-integration`, `make ci-e2e-envtest` |
| 3 | Architecture / invariant | Structural rules about the repository itself | `tests/architecture/` | Go | `make ci-gates` |
| 4 | Local acceptance, cluster-free | A whole user story, with no Kubernetes | `tests/acceptance/local/` | Shell + Go | `make test-acceptance-local`, `make test-acceptance-compose` |
| 5 | Kind / system acceptance | The product against a real Kubernetes cluster | `tests/acceptance/kind/`; drive an agent over MCP with `tests/acceptance/agentmcp/` and `agent-lib.sh` | Shell + Go | `make test-acceptance-kind` |
| 6 | Browser acceptance, deterministic | A real shipped artifact over fixed data | `pkg/dashboard/frontend/e2e/` (dashboard), `pkg/dashboard/frontend/e2e-docs-site/` (documentation site) | TypeScript | `make test-browser`, `make test-browser-docs-site` |
| 7 | Live-browser acceptance | The real frontend against a real running deployment | `pkg/dashboard/frontend/e2e-live/` | TypeScript | `make test-browser-live`, `make test-browser-compose` |
| 8 | Release verification | The release system produces what it claims | `tests/release/`, `release/orchestrator/` | Go, Node | `make ci-gates` (Go), `make ci-oci` (the Node orchestrator tests), `make release-dry-run` |

- The project requires **every statement covered**. `ci-test` measures every package except `tests/`, `testutil`, the `cmd/gen*` generators, `examples/` and `internal/runtimewatch/ebpf`, and `scripts/ci/cover-exact.sh` fails it on any statement in the profile that never ran, printing each uncovered `file:line` range. A total that rounds to 100.0% is not enough. The operator's `ci-test` uses the same gate.
- Run `make coverage` to generate a coverage report and identify uncovered lines.

**Choosing a home for a new test.** Ask, in order:

1. **Is it a rule about the repository rather than the product?** ("core must
   stay Kubernetes-free", "generated artifacts are current") → level 3,
   `tests/architecture/`.
2. **Is it about the release system?** → level 8, `tests/release/`.
3. **Can one package prove it?** → level 1, beside the code. Prefer this. The
   100% coverage gate applies here.
4. **Does it need several real components, but nothing a user could reach over a
   network?** → level 2, `tests/integration/` (engine) or
   `integrations/kubernetes/test/` (operator, envtest).
5. **Is it a whole user story that needs no cluster?** → level 4,
   `tests/acceptance/local/`.
6. **Does it need a real Kubernetes cluster?** → level 5,
   `tests/acceptance/kind/`, as one of the existing scenarios or a new one.
7. **Is it browser-visible?** → level 6 if fixed data can prove it, level 7 only
   if it genuinely needs live cluster data. At level 6, pick the suite by the
   artifact under test: the dashboard bundle or the built documentation site.

Three more rules once you have picked:

- **Each Kind scenario is one boundary.** They are not merged: a merged cluster
  run cannot say which boundary broke, and cannot be sharded across CI. If your
  test is a new boundary, it is a new scenario with a new `make` target.
- **A new semantic assertion goes in Go.** If you find yourself reaching for
  `jq`, `grep` or an embedded interpreter inside a harness, the assertion belongs
  in that scenario's Go gate — where it can have a test of its own. Shell stays
  on thin process orchestration: bringing a cluster up, building an image,
  forwarding a port.
- **A shared projection needs two consumers.** When several surfaces describe
  the same fixture, the fixture is declared once as data
  (`tests/acceptance/scenario`) and each surface is a projection of it. A
  projection earns its place by having a surface that reads it, and a *shared*
  one by having two. A value with a single consumer is a property of the run and
  stays in the harness.

### CI Quality Gates

`make ci` runs seven legs, in this order:

| Leg | What it checks |
|-----|---------------|
| `ci-static` | `gofmt`, `go vet`, cyclomatic complexity, `golangci-lint`, the U+00A7 section-sign gate and drift in the CLI reference, the dashboard UI build and the generated dashboard SDK — plus the operator module's own static leg |
| `ci-gates` | Architecture/invariant (`tests/architecture/`) and release-verification (`tests/release/`) gates |
| `ci-engine` | Unit tests at 100% total coverage, the in-process CLI integration suite and the cluster-free local acceptance |
| `ci-dashboard` | Frontend lint and the Vitest suite |
| `ci-integration-kubernetes` | The operator's envtest suite and the Helm chart gates (lint, template, unittest, schema, docs drift) |
| `ci-e2e-envtest` | The operator acceptance matrix against a real API server, with no cluster |
| `ci-oci` | The public `pkg/oci` tests and the release orchestrator's Node tests |

Docker-dependent legs — `ci-e2e-compose` and the `test-acceptance-kind-*` scenarios — are not part of `make ci` and run as their own CI jobs.

#### Running chosen kind scenarios

To check a fix for some kind scenarios without the full pipeline, dispatch CI on your branch with the `scenarios` input (names as in `.github/ci-selection.json`, comma or space separated):

```bash
gh workflow run ci.yml --ref <branch> -f scenarios="gitops-kargo observe"
gh run list --workflow ci.yml --event workflow_dispatch --branch <branch> --limit 1
```

The run builds the images the scenarios load and runs only them (about 20 minutes); every other leg is skipped. An unknown name fails the `changes` job with the list of valid ones. Each targeted dispatch has its own concurrency group, so it never cancels the pull request's run or another dispatch. Its `required` check covers only what it ran, and the merge queue runs everything again before a merge. An empty `scenarios` keeps the full on-demand run.

### Documentation

- Update docs if your change affects user-facing behavior, CLI flags or the contract specification.
- Documentation lives in `docs/` and is built with [MkDocs Material](https://squidfunk.github.io/mkdocs-material/) (`mkdocs.yml`), versioned with [mike](https://github.com/jimporter/mike).
- Run `make docs` to preview the site locally with the in-browser dashboard demo, `make docs-serve` to preview it without the demo, or `make docs-build` to build it.
- CLI reference docs are auto-generated. Run `make gen-cli-docs` if you add or change CLI commands.
- The README's terminal GIFs are recorded with [vhs](https://github.com/charmbracelet/vhs). If the output changes, run `vhs docs/assets/tapes/<name>.tape` from the repository root to regenerate `docs/assets/gifs/<name>.gif`.
- A docs-only change reaches [pacto.run](https://pacto.run/latest/) on merge when `main` has no pending changesets: the `docs.yml` workflow redeploys the site over the current released version. When `main` carries pending changesets, the docs describe unreleased behavior, so add a `"@pacto/core": patch` changeset and the next release publishes the change.
- Diagrams are ```` ```mermaid ```` fences drawn by one shared component (`docs/javascripts/pacto-diagram.js` and `docs/stylesheets/pacto-diagram.css`), never styled per page. Every diagram names a one-line caption that says what to notice (`%% caption: ...` on the line after `flowchart LR`; the build fails without it), uses node ids of letters and digits only, and gives every node one semantic class with its shape:

    | Class | Shape | Use it for |
    |---|---|---|
    | `actor` | `(["..."])` | a person, or anyone who asks |
    | `agent` | `(["..."])` | an AI agent |
    | `core` | `("...")` | a part of Pacto |
    | `service` | `("...")` | a service, a document or a result |
    | `registry` | `[("...")]` | an OCI registry or a store of records |
    | `cluster` | `("...")` | a cluster or the Kubernetes API |
    | `gate` | `{{"..."}}` | a check, a decision or a hold |
    | `stage` | `[["..."]]` | a Stage or a step of a promotion |
    | `external` | `("...")` | a tool Pacto connects to, such as Flux |
    | `bad` | `("...")` | something broken or failed |
    | `unknown` | `("...")` | something Pacto cannot observe |

    The build draws every diagram to inline SVG (`release/scripts/mkdocs_mermaid_hook.py` runs the pinned Mermaid in Playwright's Chromium and caches the drawing under `.cache/diagrams/`), so no reader downloads a diagram runtime. A `flowchart LR` also gets a top-to-bottom drawing for phones, and one wider than the desktop column ships top to bottom only. Keep labels to a few words and diagrams to about eight nodes.
- Narrative pages are diagram-first and read as a short guided page: the value sentence; a two-to-three sentence orientation on what the page covers and why it matters; each diagram introduced by one sentence right above it and followed by three to five short takeaways in a list (what you can do, what you get); one line between two diagrams on how they relate; a `## Try it` section with the one command or click that shows it working; and one `## Next` with one link. `make docs-lint` (leg k) checks that shape outside the drawers. Every other fact goes in the details of the box or arrow it explains, in plain words about what the reader does and gets, never how Pacto is built. Write the details right after the fence, one section per box (keyed by its node id) and per labelled arrow (keyed `<from>-to-<to>`), in the order the diagram reads:

    ```markdown
    <div class="pd-details" markdown>
    <section data-for="registry" data-kicker="Source" markdown>

    ## Registry

    What it is, what you do with it and what happens.

    In the CLI
    :   `pacto fleet search`

    For agents
    :   `pacto_fleet_search`

    - [Where to go next](operational-graph.md)

    </section>
    </div>
    ```

    The heading is the drawer's title and keeps its anchor, so a link to it opens the drawer; `data-tone` (`bad`, `ok`, `gate`, `unknown`) colours an arrow. The definition list shows the command and the tool side by side, and a last list whose items are only links is where to go next (a list of facts keeps its bullets). Without JavaScript, in print and in search the sections read as text under the diagram. Every start, guide and concept page that stays in the narrative is diagram-first, so its inventory row says `interactive: true`: `make docs-lint` fails a row without it, and checks that every box and labelled arrow has details and that every section names one. `make test-browser-docs-site` checks every diagram for fit, contrast, centering, a caption and a class on every node, and every box and arrow for its drawer by pointer and keyboard.
- Run `make docs-lint` before pushing. It is the gate CI runs over Markdown syntax, prose and page structure, and it is deterministic — no model judges your writing. Rules live in `.markdownlint-cli2.jsonc`, `.vale/styles/Pacto/` and `release/scripts/docs_lint.py`.

### Operator (Kubernetes integration)

The Kubernetes operator is a nested Go module under `integrations/kubernetes/`, resolved against the engine through the root `go.work` — there is no separate engine checkout to clone. Its dev commands run from that directory and additionally require [Docker](https://docs.docker.com/get-docker/), [kubectl](https://kubernetes.io/docs/tasks/tools/) and [Kind](https://kind.sigs.k8s.io/):

```bash
cd integrations/kubernetes
make ci             # static checks + envtest tests + Helm chart validation
make test           # unit/integration tests (controller-runtime envtest)
make test-e2e       # e2e acceptance matrix against envtest
make lint           # golangci-lint
```

Deploy to a local cluster:

```bash
make run            # run the controller against your current kube context
make helm-install   # build image + helm install (CRDs included)
make helm-upgrade   # rebuild + upgrade the existing release
make helm-uninstall # remove the release
```

The operator's `make ci` adds a Helm chart gate (`ci-chart`: `helm lint`, template rendering, unit tests, schema validation, docs drift) on top of the standard fmt/vet/lint/test gates.

## Pull Request Process

1. Run `make ci` locally and ensure it passes.
2. Request a review from a maintainer.
3. Address review feedback. Push new commits rather than force-pushing so reviewers can see incremental changes.
4. Once approved, a maintainer will merge your PR.

## Releasing

Releases are managed by maintainers through a transaction-driven pipeline — not by
pushing a Git tag by hand.

Contributors: include a **changeset** with any user-facing change. Run

```bash
npx changeset
```

and commit the generated `.changeset/*.md` file describing the change and its semver
bump. The fixed changeset groups in `.changeset/config.json` keep the core and
Kubernetes module versions consistent.

Maintainers cut a release by running `npm run release:version` (which runs
`changeset version`, then builds and applies the release plan) and letting the
release workflow (`.github/workflows/release.yml`) build, publish and sign the
artifacts.

[release/README.md](release/README.md) is the maintainer guide to that pipeline:
what a transaction is, which publisher owns each unit and what to do when one
stops part-way.

## Questions?

If you're unsure about anything, feel free to [open an issue](https://github.com/TrianaLab/pacto/issues/new/choose) or ask in your pull request. We're happy to help!

## License

By contributing to Pacto, you agree that your contributions will be licensed under the [MIT License](LICENSE).
