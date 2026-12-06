# Pacto dashboard — WebAssembly demo

A static, browser-only build of `pacto dashboard`. The Pacto engine and a curated
set of demo contracts are compiled to WebAssembly and baked in, so the whole
dashboard — fleet, dependency graph, version history, version diff, readiness —
runs client-side with no backend and no live registry.

**Live site:** https://pacto.run/latest/demo/

## Scope: what this demo is (and is not)

This is an **offline contract, graph and dashboard showcase**. Everything you see —
the fleet, the dependency graph, version history, version diff and readiness — is
derived from static contracts compiled into the page. It runs with no backend, no
live registry and no Kubernetes.

It is **not** a Kubernetes runtime compliance demonstration. There is no operator,
no reconciliation and no runtime 4-state evaluation (Compliant / NonCompliant /
Unknown / Invalid) here — those need a live cluster observing real workloads.

For the runtime compliance story, see the real end-to-end journeys, which reconcile
a contract on a live cluster and drive its status through a Compliant → Unknown →
Compliant transition:

- kind acceptance harness: [`tests/acceptance/kind/reconcile.sh`](../../tests/acceptance/kind/reconcile.sh)
- operator envtest acceptance suite: `make -C integrations/kubernetes test-e2e`

## How it works

```
index.html ─► assets/*          the dashboard's Svelte UI, rebuilt with base=./
   ├─ tour.js, tours.js         the guided-tour runner and the two tours it runs
   └─ boot.js                   starts the engine worker; routes /api,/health,/metrics to it
                                     │
   app fetch('/api/services') ──────┘  (a fetch shim intercepts only those paths)
                                     ▼  postMessage
                                engine.js (Web Worker) ─► wasm_exec.js, Go's wasm runtime glue
                                     ▼
                                app.wasm: httptest → Pacto's Huma handlers
                                     │
                                EmbedSource  (contract index over //go:embed bundles)
```

- `source_embed.go` — indexes the embedded bundles by service name and version.
- `source_fleet.go` — builds the operational graph the product UI reads: the embedded
  revisions plus five sources, so the demo shows a real estate rather than a clean
  one. A registry (what was declared), a cluster collector (what is running), a
  telemetry collector that corroborates two of those targets and contributes the
  observed call edges, a partial registry mirror and the unreachable telemetry
  collector of an edge cluster.
  Between them the targets cover three compliance verdicts (Compliant,
  NonCompliant and Unknown), exact and inferred revision matches alongside targets
  with nothing to match against, fresh / stale / never-observed evidence, one
  service running in two scopes, and the labels and observed runtime values a
  target page exists to show. Nothing is invented: a target with no evidence stays Unknown, and
  the only EXACT match pins the real content digest of an embedded revision.
- `main_wasm.go` — builds the dashboard's Huma API in memory and exposes `__pactoServe`.
- `engine.js` — runs the wasm engine in a Web Worker, so its boot and its heavier
  answers never stall the page: the loading counter and the skeletons keep moving.
- `boot.js` — starts the worker and shims `fetch` for `/api`, `/health`, `/metrics`,
  passing those calls to the worker. `__pactoServe` and `__pactoPersona` keep their
  names on `window` and return promises. It also draws the demo strip that offers
  the guided tours.
- `tour.js` — the guided-tour runner: the spotlight overlay, the bubble and the gates
  that move a tour from step to step.
- `tours.js` — the fleet tour and the delivery story as data, plus the simulated
  sign-in and person switch their gates read.

The graph, dependents and cross-reference views derive from each contract's
declared dependencies (every referenced service is embedded), so no OCI resolver
is needed.

## Build

Requirements: Go 1.26+, Node 22+, make.

```bash
make build                 # builds dist/ at the relative base ./
make build BASE=/          # build at site root for local preview
make smoke                 # exercise the built wasm engine in Node
make serve                 # preview at http://localhost:8088/
```

`make build` rebuilds the dashboard UI from `../../pkg/dashboard/frontend` into a
scratch dir and copies it into `dist/`; it never modifies the committed
`pkg/dashboard/ui` (which the real `pacto dashboard` server uses).

## Large fleets

`?fleet=N` in the page address, with N one of 40, 400, 3000 or 10000, swaps
the demo contracts for a generated fleet of that size, read as one Kubernetes
source. The fleet map and the browser scale suite are proved at these sizes.
The generated contracts live in memory, so no demo bundle changes, and the
delivery story and change analysis stay with the default demo:

```bash
make serve                 # then open http://localhost:8088/?fleet=3000
```

`?scale=` keeps the demo story and grows its collections beside it, which is
what the stress harness (`e2e/stress.spec.ts`) opens every route with.
`?scale=100` multiplies every collection by 100, up to its cap.
`?scale=services:5000,ladders:40` sets each named collection to that count.
The collections are `services`, `clusters`, `versions`, `names`, `ladders`,
`envs`, `audit`, `drafts`, `sources` and `members`
(`source_scale.go` lists their bases and caps).

## Explore the contracts on the CLI

The demo contracts are published at `ghcr.io/trianalab/pacto/<service>`, so these
resolve over the network. Build the CLI first with `make build` at the repo root.

```bash
# A breaking change: payments-service 1.2.0 -> 2.0.0 (drops /charges).
make breaking-change

# A smaller evolution, 1.0.0 -> 1.1.0: additive paths and a new config key, but a
# tightened field description, so Pacto classifies it POTENTIAL_BREAKING.
make evolution

# Resolve the dependency closure.
make graph

# Inspect any contract — a published ref or a local bundle path.
make explain REF=bundles/payments-service/v2.1.0
```

`pacto validate` works the same way:

```bash
pacto validate oci://ghcr.io/trianalab/pacto/payments-service:2.1.1
pacto validate oci://ghcr.io/trianalab/pacto/payments-service:2.1.1 --readiness
```

The second one fails on purpose: 2.1.1 declares a readiness gate of 80 and one
30-weight claim is `not-done`, so it scores 70 and reports `READINESS_GATE_UNMET`.

### Why these use published refs and not `./bundles`

The Makefile CLI demo targets use published OCI coordinates rather than local
paths to exercise real registry resolution. Local paths work too now that the
synthetic lockfiles are gone.

## Size

`app.wasm` is about 19.3 MB raw and 4.7 MB gzipped (measured 2026-10-30). It links no Kubernetes
client (`TestWasmBuildHasNoKubernetes` keeps it that way): most of it is the Go
runtime, the contract engine and the embedded demo data. Acceptable for a cached
static asset.

## Don't use sudo

This build never needs root. A single `sudo make` leaves root-owned artifacts
that wedge later non-sudo builds; the Makefile's preflight detects this and
prints a one-time fix.
