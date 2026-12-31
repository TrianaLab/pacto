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

- kind acceptance harness: [`tests/acceptance/kind/scenarios/reconcile.yaml`](../../tests/acceptance/kind/scenarios/reconcile.yaml)
- operator envtest acceptance suite: `make -C integrations/kubernetes test-e2e`

## How it works

```
index.html ─► assets/*          the dashboard's Svelte UI, rebuilt with base=./
   ├─ boot.js                   starts the engine worker; routes /api,/health,/metrics to it
   └─ story/story.js            the demo story (built from pkg/dashboard/frontend/src/story)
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
  names on `window` and return promises. It decides story mode (a `?story` or
  `?frame` link, or a bare URL in a tab a story was running in) and tells the story through `window.__pactoStoryMode`, and it
  holds the simulated sign-in and person switch (`window.__pactoSetPersona`).
- `story/story.js` — the demo story: one agent change in three acts over the real
  dashboard, built by `vite.story.config.js` for the demo only.
- `source_story.go` — the agent's three requests, run through the engine as the story
  reaches them (`__pactoStory(k)`).

The graph, dependents and cross-reference views derive from each contract's
declared dependencies (every referenced service is embedded), so no OCI resolver
is needed.

## The story

`/demo/?story` opens the story picker: one demo per user story, the long
tour first (one agent change in three acts, See, Gate and Deliver, over the
real dashboard). `?story=<id>` opens one demo and `?frame=<id>` one frame of
it. A bare `/demo/` opens the dashboard itself, signed in, as any URL with a
hash route such as `/demo/#/` does: the whole story world and no story
chrome. On a page, Show me how explains it in place, then walks you through
its demo or opens the picker.

| Where | What |
|---|---|
| `pkg/dashboard/frontend/src/story/engine.ts` | the state machine: frames, detect then settle or hold, Skip, Back and Next, keys, swipe, deep link and resume |
| `pkg/dashboard/frontend/src/story/frames.ts` | the frame table: route, narration, action, detector and Skip for each frame |
| `pkg/dashboard/frontend/src/story/*.svelte` | the chrome: demo bar, coach line, spotlight, opening, ending and phone thumb bar |
| `pkg/dashboard/frontend/vite.story.config.js` | builds `story/story.js` and `story/story.css` for the demo only |
| `source_story.go` | the agent's three requests, run through the engine |
| `story/` | the agent's bundles (payments-api 5.0.0 and 4.3.0, refunds-worker 0.2.0), embedded apart because nothing publishes them before the story does |

`__pactoStory(k)` runs the agent's requests 1 to k that have not run yet, so a
second call is a no-op. Request 1 proposes payments-api 5.0.0 and records the
refusal. Request 2 publishes 4.3.0. Request 3 asks for a database through the
postgresql offering, applies dev and staging and records the agent's refused
approval. Each request appends its Audit log entries to the in-tab registry.

The story drives the dashboard from outside: a detector reads the URL and the
dashboard's own landmarks (its headings, sections and drawings). No dashboard code imports `src/story`, and
`src/story/guard.test.ts` fails if the committed `pkg/dashboard/ui` ever contains
the story.

To add a frame:

1. Add an entry to `FRAMES` in `frames.ts` with its `act`, the `world` step it
   needs, a `route`, the `narration`, one `action`, a `done()` detector over the
   URL or the dashboard's own state and a `skip()` that performs the same action.
2. If the action leaves no observable state, add that state to the dashboard as
   a product feature (for example a selection in the URL), never as a story hook.
3. Walk it in `pkg/dashboard/frontend/e2e/story.spec.ts` on the desktop, `webkit`
   and `webkit-tablet` projects, then run `make build` here.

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

`?scale=` keeps the demo story and grows its collections beside it. The fleet
map, the browser scale suite and the stress harness (`e2e/stress.spec.ts`) are
proved with it. The generated contracts live in memory, so no demo bundle
changes:

```bash
make serve                 # then open http://localhost:8088/?scale=services:3000
```

`?scale=100` multiplies every collection by 100, up to its cap.
`?scale=services:5000,ladders:40` sets each named collection to that count.
The collections are `services` (up to 10000), `clusters`, `versions`, `names`,
`ladders`, `envs`, `audit`, `drafts`, `sources`, `members`, `offerings`,
`goldenPaths`, `vex`, `targets` and `findings` (`source_scale.go` lists their
bases and caps). `?fleet=N` is an older form, kept for the legacy browser
specs: it swaps the demo story for a generated fleet of N services.

Every switch works in the query (`?scale=1000#/`) and after the hash
(`#/?scale=1000`). A load that runs past 10 seconds says what Pacto still waits
for and offers Try again and the usual fleet.

## Audit states

Each state an audit plays opens on any route from one switch, `?state=<name>` (also after the hash, `#/?state=empty`; `?demo=<name>` is the same switch). A state on the address always opens the full dashboard, even in a tab that was running a story:

| State | Address |
|---|---|
| Empty (an organization with nothing in it yet) | `?state=empty` |
| Loading (every read held 15 s) | `?state=loading`, with `&delay=` in milliseconds |
| Error (every read fails as a dropped connection) | `?state=error` |
| Partial (some data sources did not answer, so a missing row is unknown) | `?state=partial` |
| Large | `?state=large` (the same as `?scale=1000`) |
| Long names (63 characters) | `?state=long` |
| View only | `?state=restricted` (the same as `?as=val`) |
| A decision that stopped waiting | `?state=stopped` (or `?state=expired`) |
| One read only | add `&statepath=` with a regular expression over the API path |

The older spellings `?empty=1`, `?fail=1`, `?fixture=long`, `?fixture=P4`, `?long=1` and `?names=long` open the same states, and a scale that empties a collection (`?scale=services:0`, `?scale=offerings:0`) opens the empty state. A state typed into a running tab (`#/delivery?state=empty`) boots the tab again in that state, and the switch moves into the address's query, so every page you open from there keeps it until you remove it.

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

`make build` measures `app.wasm` at `gzip -6` and writes the number to
`dist/version.json` as `gzipBytes`. The story's opening screen reads it, so the
download size it states is always the one the build measured. It was 7.5 MB on
2026-12-02. `release/scripts/docs_check.py` keeps the landing page's "about N MB"
within 1 MB of a fresh measurement. The engine links no Kubernetes client
(`TestWasmBuildHasNoKubernetes` keeps it that way): most of it is the Go runtime,
the contract engine and the embedded demo data.

## Don't use sudo

This build never needs root. A single `sudo make` leaves root-owned artifacts
that wedge later non-sudo builds; the Makefile's preflight detects this and
prints a one-time fix.
