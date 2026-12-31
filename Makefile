# `--match 'v[0-9]*'` restricts to core "vX.Y.Z" tags. Without it git describe
# picks the most recent tag of any kind, which is usually the k8s submodule's
# (integrations/kubernetes/vX.Y.Z) -- so a from-source `pacto version` reported
# the integration's version as the CLI's. Same guard as examples/demo/Makefile.
VERSION ?= $(shell git describe --tags --always --dirty --match 'v[0-9]*' 2>/dev/null || echo "dev")
GIT_COMMIT := $(shell git rev-parse HEAD 2>/dev/null || echo "unknown")
BUILD_DATE := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -ldflags "-X main.version=$(VERSION) -X main.gitCommit=$(GIT_COMMIT) -X main.buildDate=$(BUILD_DATE)"
GOBIN := $(shell go env GOBIN 2>/dev/null)
ifeq ($(GOBIN),)
GOPATH := $(shell go env GOPATH 2>/dev/null)
ifeq ($(GOPATH),)
GOPATH := $(HOME)/go
endif
GOBIN := $(GOPATH)/bin
endif

IMAGE := ghcr.io/trianalab/pacto/dashboard

.PHONY: build test test-browser-functional test-integration test-fleet-budgets test-ociindex-budgets test-registry-conformance test-acceptance-local test-acceptance-compose perf-envtest \
        test-acceptance-compose-selftest \
        test-browser test-browser-layout-full test-browser-live test-browser-compose docs-screenshots \
        e2e coverage lint check-section clean docs docs-build docs-demo demo-preview-clean gen-cli-docs gen-agent-context gen-llms docker-build docker-run \
        e2e-operational-graph e2e-operational-graph-core e2e-operational-graph-up e2e-operational-graph-status \
        e2e-operational-graph-logs e2e-operational-graph-down e2e-otel e2e-dashboard-wasm e2e-dashboard-kind \
        e2e-evidence-kind e2e-reconcile-kind e2e-upgrade-kind e2e-day-one \
        e2e-observation-kind e2e-observation-kind-up e2e-observation-kind-status \
        e2e-observation-kind-logs e2e-observation-kind-down \
        e2e-runtime-conformance-kind e2e-runtime-conformance-kind-up e2e-runtime-conformance-kind-status \
        e2e-runtime-conformance-kind-logs e2e-runtime-conformance-kind-down \
        e2e-runtime-docker e2e-runtime-run \
        e2e-delivery-demo e2e-delivery-demo-up e2e-delivery-demo-story e2e-delivery-demo-status \
        e2e-delivery-demo-logs e2e-delivery-demo-browser e2e-delivery-demo-reach e2e-delivery-demo-down \
        test-browser-docs-site \
        generate-dashboard-openapi generate-dashboard-sdk check-dashboard-sdk-drift \
        bpf-generate test-ebpf

# Local docs preview includes the in-browser WASM dashboard demo at /demo/.
DOCS_DEMO := docs/demo

# The docs site draws its diagrams at build time with the frontend's pinned
# Mermaid and Playwright (release/scripts/mkdocs_mermaid_hook.py), so every mkdocs
# build needs that package installed; the renderer installs its own Chromium.
# A real file target, not .PHONY: present means installed, so this costs nothing
# once node_modules exists.
MERMAID_RUNTIME := pkg/dashboard/frontend/node_modules/mermaid/dist/mermaid.min.js
$(MERMAID_RUNTIME): pkg/dashboard/frontend/package-lock.json
	cd pkg/dashboard/frontend && npm ci --ignore-scripts --no-audit --no-fund
	@touch $@

build:
	rm -f "$(GOBIN)/pacto"
	go build $(LDFLAGS) -o "$(GOBIN)/pacto" ./cmd/pacto

# ── Test levels ─────────────────────────────────────────────────────
# Target names state the SEMANTIC LEVEL, not the feature history. The taxonomy,
# and how to pick the right level for a new test, is the Testing section of
# CONTRIBUTING.md.

# Level 1 — unit.
test:
	go test -race ./... -v

# The fleet map's time and byte budgets (Review note N5 of the 509-S12 plan),
# every dashboard read a page sends (#600 P34), every agent read's row of
# pkg/fleet/budgets.json, over MCP and its CLI twin, and the snapshot build
# itself: without the race detector or coverage, so the times are the
# product's. 3000 services always; 10000 with PACTO_SCALE_FULL=1.
test-fleet-budgets:
	CGO_ENABLED=0 go test ./pkg/fleet -run TestBuildBudget -count=1 -v
	CGO_ENABLED=0 go test ./pkg/dashboard -run 'TestFleetMapBudget|TestFleetRelatedBudget|TestScopedReadsWithinBudget|TestFeedBudget|TestHistoryBudget|TestCompareBudget|TestTeamBudget|TestEveryDashboardReadHasABudgetRow|TestDashboardReadsWithinBudget' -count=1 -v
	CGO_ENABLED=0 go test ./internal/mcp -run TestAgentBudget -count=1 -v
	CGO_ENABLED=0 go test ./internal/cli -run TestAgentBudgetCLI -count=1 -v -timeout 30m
	CGO_ENABLED=0 go test ./examples/demo -run 'TestDemoBootBudget|TestScaleRoutesKeepTheEngine|TestScaleBootMemory' -count=1 -v

# The registry index's p95 budgets (pkg/ociindex/testdata/scale-budgets.json)
# over 1,000,000 referrers of 10,000 objects in three fake registries: the
# initial walk, a delta and a first page; then the Audit log's budgets
# (pkg/auditlog/testdata/scale-budgets.json) over 1,010,000 events: its first
# page, a filter change, a chain zoom and one full MCP page. Nightly, in
# layout-full.yml.
test-ociindex-budgets:
	CGO_ENABLED=0 go test -tags ociindex_scale ./pkg/ociindex -run TestScaleBudgets -count=1 -v -timeout 30m
	CGO_ENABLED=0 go test -tags auditlog_scale ./pkg/auditlog -run TestAuditScaleBudgets -count=1 -v -timeout 30m

# Level 2 — integration. The CLI driven IN PROCESS against a real in-process OCI
# registry and a real plugin binary on PATH: several real components wired
# together, but nothing a user could reach over a network. It was called `e2e`
# for historical reasons only.
test-integration:
	go test -tags integration ./tests/integration/ -v -count=1 -parallel 16 -timeout 300s
	# The acceptance layer's own Go code — the scenario fixture every surface
	# projects from, its projector, and the kind gates — lives under /tests/,
	# which ci-test excludes. Without this line the declaration that decides what
	# the live vertical must prove is itself never tested. The path is the whole
	# subtree, not the gates alone: a sibling package added beside them was
	# silently outside CI, which is exactly how the fixture's own tests came to
	# never run.
	go test -race ./tests/acceptance/... -count=1 -timeout 180s
	# The provider-adapter conformance fixture against an adapter that knows no
	# provider; the operator's ci-test runs it against the Crossplane adapter.
	go test -race ./tests/provideradapter/... -count=1 -timeout 180s

# Performance — the dashboard's delivery and fleet views, and the promoter,
# against a real kube-apiserver and etcd (envtest's binaries, fetched by the
# operator's setup-envtest). Latency, allocations and apiserver requests per
# request at 1, 10 and 50 callers, with budget assertions; see
# tests/perf/README.md. PERF_REPORT=<file> also writes the dashboard table.
perf-envtest:
	@assets="$$($(MAKE) -s --no-print-directory -C integrations/kubernetes setup-envtest | tail -n 1)"; \
	KUBEBUILDER_ASSETS="$$assets" go test -tags perfenvtest -run "TestPerfEnvtest|TestSharedReadsRBACIsolation|TestTokenSignInAgainstAPIServer" -count=1 -timeout 120m -v ./internal/cli/ && \
	cd integrations/kubernetes && KUBEBUILDER_ASSETS="$$assets" go test -tags perfenvtest -run "TestPerfPromoter|TestManagedStagesEnvtest" -count=1 -timeout 30m -v ./internal/delivery/

# Registry conformance: the registry probe, write-once tags and delivery record
# reads against a real zot (native Referrers) and a real CNCF distribution (no
# Referrers API). CI runs the same test inside ci-oci against its services,
# which pin these two images. The containers carry a run id and random ports,
# and are stopped (and so removed, --rm) on exit.
CONFORMANCE_ZOT_IMAGE = ghcr.io/project-zot/zot-minimal:v2.1.20@sha256:73f26433b341f4a319963f7c5e169858663a10565e4037e71605737daee202ee
CONFORMANCE_DISTRIBUTION_IMAGE = registry:2@sha256:a3d8aaa63ed8681a604f1dea0aa03f100d5895b6a58ace528858a7b332415373
test-registry-conformance:
	@id="pacto-conformance-$$$$-$$(date +%s)"; \
	trap 'docker stop "$$id-zot" "$$id-distribution" >/dev/null 2>&1' EXIT; \
	docker run -d --rm --name "$$id-zot" -p 127.0.0.1::5000 $(CONFORMANCE_ZOT_IMAGE) >/dev/null && \
	docker run -d --rm --name "$$id-distribution" -p 127.0.0.1::5000 $(CONFORMANCE_DISTRIBUTION_IMAGE) >/dev/null && \
	native="localhost:$$(docker port "$$id-zot" 5000/tcp | head -n 1 | sed 's/.*://')" && \
	tags="localhost:$$(docker port "$$id-distribution" 5000/tcp | head -n 1 | sed 's/.*://')" && \
	for h in "$$native" "$$tags"; do \
	  for _ in $$(seq 1 30); do curl -fsS -o /dev/null "http://$$h/v2/" && break; sleep 1; done; \
	done && \
	PACTO_CONFORMANCE_NATIVE_REGISTRY="$$native" PACTO_CONFORMANCE_TAGS_REGISTRY="$$tags" \
	  go test -tags registryconformance ./tests/registryconformance/... -count=1 -v

# Level 4 — local acceptance, cluster-free: builds pacto and drives the whole
# fleet story end to end against local fixtures (graph, signed evidence
# ingestion, OTel observation, reconciliation, impact). Verifiable anywhere Go
# runs — the live-Kubernetes source is covered by the kind acceptance.
test-acceptance-local:
	bash tests/acceptance/local/fleet-graph.sh
	bash tests/acceptance/local/demo-arc.sh
	bash tests/acceptance/local/ci-step.sh

# Level 4 — the distributed Compose demo, proved the way a stranger meets it:
# the application is published with `docker compose publish` and then executed
# straight out of the registry BY DIGEST, with no local compose file anywhere on
# the path. Separate from test-acceptance-local on purpose — that one is
# cluster-free AND daemon-free and has to stay runnable anywhere Go runs, while
# this needs Docker, a Compose new enough to own this artifact type (the
# projection declares the floor, and the harness checks it) and a few minutes to
# build the image.
test-acceptance-compose:
	bash tests/acceptance/local/compose-demo.sh

# That harness runs privileged in the host's network namespace, so the property
# that it only ever destroys what it itself created is one the machine it runs on
# depends on. Cheap (no demo, no images) and first, because the acceptance is the
# thing being trusted.
test-acceptance-compose-selftest:
	bash tests/acceptance/local/compose-demo.sh selftest

# Compatibility alias for the older name. Temporary: it exists so muscle memory
# and any out-of-tree caller keep working, not as a second name.
e2e: test-integration

# ── Local e2e lifecycle ──────────────────────────────────────────────
# Thin, user-facing aliases over the test-acceptance-* targets (in ci.mk) so a
# contributor can run ONE acceptance scenario without the whole `make ci` matrix.
# Each -kind scenario self-provisions its own kind cluster (honoring KIND_CLUSTER
# for reuse) and, on failure, dumps cluster diagnostics via tests/acceptance/kind/lib.sh.
# To keep a failed cluster + namespace for interactive inspection instead of
# tearing it down, set KEEP_E2E_CLUSTER=1 — the inspect knob for every -kind
# scenario:  KEEP_E2E_CLUSTER=1 make e2e-reconcile-kind
#
# The full operational-graph vertical additionally has a dev lifecycle so you can
# bring up a fully-configured install (operator + dashboard + Evidence Server +
# registry + reconciled Pacto CRs + ingested evidence) and test the product end to
# end in a browser:
#   make e2e-operational-graph-up      # bring it up and leave it running
#   make e2e-operational-graph-status  # component health
#   make e2e-operational-graph-logs    # component logs
#   make e2e-operational-graph-down    # tear it down
# e2e-dashboard-wasm builds the in-browser WASM dashboard demo and runs the
# Playwright browser suite against it (Chromium). It is the browser-level
# acceptance for the redesigned Operational Graph + Impact UI, with no cluster.

# Full operational-graph vertical in a local kind cluster: operator + dashboard +
# Evidence Server + in-cluster registry, with reconciled Pacto CRs (a declared
# dependency edge) and a signed EvidenceEnvelope ingested as an external target —
# everything a fully-configured install shows. Tears down unless KEEP_E2E_CLUSTER=1.
e2e-operational-graph:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/operational-graph.yaml

# Cluster-free core: the hermetic operational-graph acceptance (graph, evidence,
# OTel, reconcile, impact) — the same run as test-acceptance-local, verifiable
# anywhere Go runs.
e2e-operational-graph-core: test-acceptance-local

# Bring the full vertical UP and LEAVE it running for manual, end-to-end testing
# (prints how to reach the dashboard). Inspect with -status/-logs; tear down with -down.
e2e-operational-graph-up:
	KEEP_E2E_CLUSTER=1 $(SCENARIO_RUN) tests/acceptance/kind/scenarios/operational-graph.yaml
e2e-operational-graph-status:
	kubectl --context kind-$${KIND_CLUSTER:-pacto-og} -n pacto-system get pods,svc,pvc
	kubectl --context kind-$${KIND_CLUSTER:-pacto-og} -n demo get pacto -o wide
e2e-operational-graph-logs:
	for d in pacto-operator pacto-dashboard pacto-evidence; do \
	  kubectl --context kind-$${KIND_CLUSTER:-pacto-og} -n pacto-system logs deploy/$$d --all-containers --tail=200; done
e2e-operational-graph-down:
	kind delete cluster --name $${KIND_CLUSTER:-pacto-og}

# OTel observation acceptance is step 3 of the operational-graph story above; there
# is no collector-backed cluster scenario, so this runs the same cluster-free run.
e2e-otel: test-acceptance-local

# Level 6 — deterministic browser acceptance. Builds the WASM dashboard demo,
# ensures Chromium is installed, then runs the Playwright suite against the built
# app over FIXED data. Deliberately separate from test-browser-live: determinism
# and liveness are different properties and a merged suite proves neither.
#
# PW_SHARD=i/n runs one Playwright slice (CI shards the suite to fit its timeout).
# PW_SPECS runs only those spec files (ci.yml narrows a spec-only change to them).
# PW_LEG=scale|rest picks the cardinality stress harness and the demo story's timing with
# their time budgets (one worker) or everything else (playwright.config.ts), so CI shards each leg by its own
# weight; unset runs the whole suite.
# Every shard builds the demo and the doc export it needs; the engine smoke runs
# only in the rest leg when PW_SHARD is unset or names shard 1, so it is neither
# duplicated nor dropped.
PW_SHARD ?=
PW_LEG ?=
test-browser:
	$(MAKE) -C examples/demo build
# The offline `pacto doc --format html` export is served on a second origin for
# offline-export.spec.ts. The scale leg never opens it (playwright.config.ts starts
# no doc server for it), so its shards skip the build.
	$(if $(filter scale,$(PW_LEG)),@echo "doc export unused by the scale leg; skipped",$(MAKE) -C examples/demo doc-export)
# The engine smoke rides the build this target already paid for: a broken engine
# makes the browser failures downstream noise, so it runs before Playwright. Its
# fleet impact check -- `impact <old>→<new> is BREAKING` -- is the fixture tripwire.
	$(if $(filter scale,$(PW_LEG))$(filter-out 1/%,$(PW_SHARD)),@echo "engine smoke runs in shard 1 of the rest leg only; skipped in $(PW_LEG) shard $(PW_SHARD)",$(MAKE) -C examples/demo smoke)
# WebKit too, for the webkit project's demo smoke and story walk (Safari's smaller worker
# stack) and the scale leg's iPhone timing of the demo story. On CI their system libraries
# come from .github/actions/playwright-deps, cached, never from the mirror on every run.
	cd pkg/dashboard/frontend && npm ci --ignore-scripts && npx playwright install chromium webkit && PW_LEG=$(PW_LEG) npm run test:e2e --$(if $(PW_SHARD), --shard=$(PW_SHARD))$(if $(PW_SPECS), --pass-with-no-tests $(PW_SPECS))
e2e-dashboard-wasm: test-browser

# The full resolution pass of the detector suite (e2e-functional/run.sh): the vqa matrix at
# every width from 320 to 1920 and the collapsed-sidebar pass (run.sh without FAST), then
# the fleet map at 400, 3000 and 10000 generated services (the map tests of
# stress.spec.ts) with its time budgets asserted. Pull requests run the FAST tier (390
# and 1440) in ci.yml's dashboard-functional job (FN_LEG=detectors). CI runs this one in
# .github/workflows/layout-full.yml: nightly on main and on the changesets Version PR,
# where `required` gates the release on it. The budgets are wall-clock, so that spec
# runs alone on one worker in the first slice.
# PW_SHARD=i/n runs one slice of the detector suite's jobs (JOB_SHARD in run.sh).
PW_SUITE_PORT ?= 4611
test-browser-layout-full:
	$(MAKE) -C examples/demo build
	cd pkg/dashboard/frontend && npm ci --ignore-scripts && npx playwright install chromium && PW_SUITE_PORT=$(PW_SUITE_PORT) BASE="http://127.0.0.1:$(PW_SUITE_PORT)/index.html?live=0" SERVE=../../../examples/demo/dist $(if $(PW_SHARD),JOB_SHARD=$(PW_SHARD) )bash e2e-functional/run.sh
	$(if $(filter-out 1/%,$(PW_SHARD)),,cd pkg/dashboard/frontend && PACTO_LAYOUT_FULL=1 npx playwright test e2e/stress.spec.ts -g "the map draws" --project=desktop --workers=1)

# The end-to-end checks (#600, pkg/dashboard/frontend/e2e-functional): the use-case coverage gate, the
# control-effect crawler over every mapped route at 1440 and 390 (with the copy lint, layout, console and link checks
# and the extra flow routes of e2e-functional/extra-routes.yaml), the journey specs (one happy and one edge path per
# use case, plus the CLI/MCP parity journeys) and the detector suite (e2e-functional/run.sh; FAST=1 and ONLY="<jobs>"
# pass through, e2e-functional/jobs.yaml lists the jobs) and path-graph, every edge of every flow (FN_LEG=paths, part i of
# n from FN_SHARD=i/n). FN_LEG picks gate, crawl, journeys, detectors, paths or all
# (all runs the first three); FN_SHARD=i/n slices crawl, journeys and the detector jobs; FN_SPECS (CI: the journeys shard's spec files, dealt by their recorded times in tests/ciselect) runs those journey files instead of a --shard slice; FN_GREP narrows the journeys to a --grep over their titles (none runs none; tests/ciselect
# computes it from the use-case catalog). The demo is served on FN_PORT. CI runs it in the dashboard-functional job.
FN_PORT ?= 8026
FN_LEG ?= all
FN_SHARD ?= 1/1
FN_GREP ?=
FN_SPECS ?=
test-browser-functional:
	cd pkg/dashboard/frontend && npm ci --ignore-scripts
	$(if $(filter gate all,$(FN_LEG)),cd pkg/dashboard/frontend && node --test e2e-functional/*.test.mjs && node e2e-functional/copy-lint.mjs && node e2e-functional/gate.mjs)
	$(if $(filter crawl journeys detectors paths facts all,$(FN_LEG)),$(MAKE) -C examples/demo build && cd pkg/dashboard/frontend && npx playwright install chromium)
	$(if $(filter journeys all,$(FN_LEG)),CGO_ENABLED=0 go build -o $(CURDIR)/.functional-pacto ./cmd/pacto)
	$(if $(filter crawl all,$(FN_LEG)),cd pkg/dashboard/frontend && FN_PORT=$(FN_PORT) FN_SHARD=$(FN_SHARD) bash e2e-functional/crawl.sh)
	$(if $(filter detectors,$(FN_LEG)),cd pkg/dashboard/frontend && PW_SUITE_PORT=$(PW_SUITE_PORT) BASE="http://127.0.0.1:$(PW_SUITE_PORT)/index.html?live=0" SERVE=../../../examples/demo/dist JOB_SHARD=$(FN_SHARD) bash e2e-functional/run.sh)
	$(if $(filter paths,$(FN_LEG)),cd pkg/dashboard/frontend && PG_PARTS=$(lastword $(subst /, ,$(FN_SHARD))) ONLY=path-graph-$$(( $(firstword $(subst /, ,$(FN_SHARD))) - 1 )) PW_SUITE_PORT=$(PW_SUITE_PORT) BASE="http://127.0.0.1:$(PW_SUITE_PORT)/index.html?live=0" SERVE=../../../examples/demo/dist bash e2e-functional/run.sh)
	$(if $(filter facts,$(FN_LEG)),cd pkg/dashboard/frontend && FD_PARTS=$(lastword $(subst /, ,$(FN_SHARD))) ONLY=fact-divergence-$$(( $(firstword $(subst /, ,$(FN_SHARD))) - 1 )) PW_SUITE_PORT=$(PW_SUITE_PORT) BASE="http://127.0.0.1:$(PW_SUITE_PORT)/index.html?live=0" SERVE=../../../examples/demo/dist bash e2e-functional/run.sh)
	$(if $(filter journeys all,$(FN_LEG)),$(if $(filter none,$(FN_GREP)),@echo "no journey walks what this change alters; skipped",cd pkg/dashboard/frontend && PW_FUNCTIONAL_PORT=$(FN_PORT) PACTO_BIN=$(CURDIR)/.functional-pacto npx playwright test -c playwright.functional.config.ts $(if $(FN_SPECS),$(FN_SPECS),--shard=$(FN_SHARD))$(if $(FN_GREP), --pass-with-no-tests --grep '$(FN_GREP)')))

# The dashboard screenshots in docs/assets/screenshots, captured from the built WASM
# demo at 1600x1000 in both themes, so they are reproducible rather than hand-made.
docs-screenshots:
	$(MAKE) -C examples/demo build
	cd pkg/dashboard/frontend && npm ci --ignore-scripts && npx playwright install chromium && npx playwright test --config playwright.screenshots.config.ts

e2e-dashboard-kind: test-acceptance-kind-dashboard
e2e-evidence-kind: test-acceptance-kind-evidence
e2e-reconcile-kind: test-acceptance-kind-reconcile
e2e-upgrade-kind: test-acceptance-kind-upgrade
e2e-day-one: test-acceptance-kind-day-one test-acceptance-kind-day-one-agent

# Operator-managed offline observation packaging in a local kind cluster: an
# externally managed PVC and a ConfigMap each carry a trace export, the operator
# mounts them read-only under their declared names, and the live Product API is
# asserted for identity, observed edges and failed-source behavior. Same
# up/status/logs/down lifecycle as the operational-graph vertical.
e2e-observation-kind: test-acceptance-kind-observation
e2e-observation-kind-up:
	KEEP_E2E_CLUSTER=1 $(SCENARIO_RUN) tests/acceptance/kind/scenarios/observation.yaml
e2e-observation-kind-status:
	kubectl --context kind-$${KIND_CLUSTER:-pacto-obs} -n pacto-system get pods,pvc
	kubectl --context kind-$${KIND_CLUSTER:-pacto-obs} -n pacto-system get deployment pacto-dashboard \
	  -o jsonpath='{range .spec.template.spec.containers[0].volumeMounts[*]}{.name}{" "}{.mountPath}{" readOnly="}{.readOnly}{"\n"}{end}'
e2e-observation-kind-logs:
	for d in pacto-operator pacto-dashboard; do \
	  kubectl --context kind-$${KIND_CLUSTER:-pacto-obs} -n pacto-system logs deploy/$$d --all-containers --tail=200; done
e2e-observation-kind-down:
	kind delete cluster --name $${KIND_CLUSTER:-pacto-obs}

# eBPF runtime conformance in a local kind cluster: the node agent, the kernel
# merge and every runtime contract field's verdict against live workloads. Same
# up/status/logs/down lifecycle as the observation vertical.
e2e-runtime-conformance-kind: test-acceptance-kind-runtime-conformance
e2e-runtime-conformance-kind-up:
	KEEP_E2E_CLUSTER=1 bash tests/acceptance/kind/runtime-conformance.sh up
e2e-runtime-conformance-kind-status:
	bash tests/acceptance/kind/runtime-conformance.sh status
e2e-runtime-conformance-kind-logs:
	bash tests/acceptance/kind/runtime-conformance.sh logs
e2e-runtime-conformance-kind-down:
	bash tests/acceptance/kind/runtime-conformance.sh down

# The Kubernetes delivery demo (docs/examples/dashboard-demo.md): -up leaves it
# running, -story plays the payments story, -browser runs B6 to B10, the agent
# beat and the dashboard journeys, -reach adds prod-us (a second cluster, applied
# by Argo CD, following test through signed records
# and refusing a version prod-eu froze on), -down removes it. e2e-delivery-demo runs them all; CI runs it in shards (DELIVERY_DEMO_SHARD).
e2e-delivery-demo: test-acceptance-kind-delivery-demo
e2e-delivery-demo-up:
	bash tests/acceptance/kind/delivery-demo.sh up
e2e-delivery-demo-story:
	bash tests/acceptance/kind/delivery-demo.sh story
e2e-delivery-demo-status:
	bash tests/acceptance/kind/delivery-demo.sh status
e2e-delivery-demo-logs:
	bash tests/acceptance/kind/delivery-demo.sh logs
e2e-delivery-demo-browser:
	bash tests/acceptance/kind/delivery-demo.sh browser
e2e-delivery-demo-reach:
	bash tests/acceptance/kind/delivery-demo.sh reach
e2e-delivery-demo-down:
	bash tests/acceptance/kind/delivery-demo.sh down

# Portable runtime evidence on the local Docker daemon: the host agent over
# labelled containers, and `pacto run` in its privileged and unprivileged modes.
e2e-runtime-docker: test-acceptance-local-runtime-docker
e2e-runtime-run: test-acceptance-local-runtime-run

# Level 6 — deterministic browser acceptance for the DOCUMENTATION SITE, which is
# a different product from the dashboard: `mkdocs build --strict` with the real
# config, served over HTTP, driven in Chromium. Proves the diagrams a reader opens
# actually render — on a core page, on a page the integration hook injects, and
# after Material's instant navigation, with every cross-origin request aborted so
# the site cannot pass by borrowing someone else's runtime.
test-browser-docs-site: $(MERMAID_RUNTIME)
	cd pkg/dashboard/frontend && npx playwright install chromium && npx playwright test -c playwright.docs-site.config.ts

# Level 7 — live-browser acceptance: the full vertical (operator + dashboard +
# Evidence Server + registry + reconciled CRs + ingested evidence) plus a
# Playwright/Chromium run against the LIVE, port-forwarded dashboard over keys
# DISCOVERED from the real Product API.
test-browser-live:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/operational-graph.yaml

# Level 7 on the OTHER surface: the same journeys, in the same browser, against
# the demo a stranger pulled — so what ships as "try Pacto" is held to the product
# acceptance rather than to a screenshot. The journey that opens an operational
# target skips here, naming the capability Compose declares it lacks.
test-browser-compose:
	bash tests/acceptance/local/compose-demo.sh browser

coverage:
	go test -race $(COVER_PKGS) -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@go tool cover -func=coverage.out | tail -1

# lint runs the same format and vet gates CI does, so it fails where CI fails.
lint: ci-fmt ci-vet check-section

# check-section is the reusable U+00A7 gate: zero section-sign glyphs in authored
# files (generated UI bundles excluded by path). See scripts/check-section-sign.sh.
check-section:
	@sh scripts/check-section-sign.sh

gen-cli-docs:
	go run ./cmd/gendocs/

# gen-agent-context writes docs/llms.txt, the agent context pacto skills prints.
gen-agent-context:
	go run ./cmd/pacto skills --fleet --delivery > docs/llms.txt

# gen-llms writes docs/llms-full.txt (the agent context plus the pages an agent
# needs); it reads llms.txt.
gen-llms: gen-agent-context
	python3 release/scripts/gen_llms.py

# --- Generated dashboard TypeScript SDK (ADR-6) ---------------------------------
# Huma/OpenAPI is the single source of truth for dashboard HTTP transport. The
# TypeScript request/response types are generated deterministically from that
# contract by a pinned generator (openapi-typescript), so there is no hand-written
# wire schema to drift. The generated artifacts are committed and drift-checked.
SDK_DIR := pkg/dashboard/frontend/src/lib/generated
DEMO_BUNDLE_DIR := examples/demo/pacto-dashboard/interfaces

# generate-dashboard-openapi writes the deterministic OpenAPI contract that feeds
# both the SDK generator and the demo's committed dashboard bundle (a bundle ref
# cannot point outside its own directory, so the demo needs its own copy). Huma
# marshals with sorted keys, so re-running is byte-stable. One generator run, two
# destinations, so the copies cannot diverge by hand.
generate-dashboard-openapi:
	go run ./cmd/genbundle dashboard-openapi > $(SDK_DIR)/openapi.json
	cp $(SDK_DIR)/openapi.json $(DEMO_BUNDLE_DIR)/openapi.json

# generate-dashboard-sdk regenerates the OpenAPI contract and the TypeScript SDK
# from it with the pinned generator. Requires `npm ci` in the frontend first.
generate-dashboard-sdk: generate-dashboard-openapi
	cd pkg/dashboard/frontend && npm run gen:sdk

# check-dashboard-sdk-drift proves the committed OpenAPI + SDK are current: it
# regenerates both from the live Go/Huma definitions and fails if anything differs.
# A backend schema or operation change without regenerated frontend artifacts fails
# here. Run from a clean checkout after `npm ci --ignore-scripts`.
check-dashboard-sdk-drift: generate-dashboard-sdk
	git diff --exit-code -- $(SDK_DIR) $(DEMO_BUNDLE_DIR) || { \
		echo "dashboard SDK is stale: run 'make generate-dashboard-sdk' and commit $(SDK_DIR) $(DEMO_BUNDLE_DIR)"; \
		exit 1; \
	}

# Documentation (MkDocs Material). Install with `pip install -r docs/requirements.txt`
# (it pins Material and mkdocs-redirects, which the build needs). Both targets first build the
# in-browser WASM demo into docs/demo/ so the local preview exposes it, mirroring
# the deployed site. mkdocs honors site_url, so it serves at root locally
# and the demo lives at /demo/ both locally and in production.
docs: $(DOCS_DEMO)/app.wasm $(MERMAID_RUNTIME)
	mkdocs serve

docs-build: $(DOCS_DEMO)/app.wasm $(MERMAID_RUNTIME)
	mkdocs build

# Build the WASM dashboard demo into docs/demo/ (gitignored) with a relative
# asset base, so `mkdocs serve`/`build` serve it correctly at any mount. Rebuilt
# when missing OR when any demo source changes (dashboard frontend, demo bundles,
# demo Go/boot glue) so `make docs` always reflects the current source. Force a
# full refresh with `make demo-preview-clean`.
DEMO_SOURCES := $(shell find pkg/dashboard/frontend/src examples/demo/bundles examples/demo/partners -type f 2>/dev/null) \
	$(wildcard examples/demo/*.go) $(wildcard examples/demo/*.js) examples/demo/Makefile \
	pkg/dashboard/frontend/package.json pkg/dashboard/frontend/package-lock.json
$(DOCS_DEMO)/app.wasm: $(DEMO_SOURCES)
	$(MAKE) docs-demo

# docs-demo is the one place the demo is mounted into the docs tree: build it,
# smoke the wasm engine (smoke.mjs reads examples/demo/dist), then copy dist into
# docs/demo so mkdocs (and mike's internal build) ships it at /demo/. docs.yml
# and release.yml call it; the local docs targets reach it through app.wasm.
docs-demo:
	$(MAKE) -C examples/demo build
	$(MAKE) -C examples/demo smoke
	rm -rf $(DOCS_DEMO)
	mkdir -p $(DOCS_DEMO)
	cp -r examples/demo/dist/. $(DOCS_DEMO)/

demo-preview-clean:
	rm -rf $(DOCS_DEMO)

docker-build:
	docker build --build-arg VERSION=$(VERSION) --build-arg GIT_COMMIT=$(GIT_COMMIT) --build-arg BUILD_DATE=$(BUILD_DATE) -t $(IMAGE):$(VERSION) .

docker-run: docker-build
	# The image binds --host 0.0.0.0 without sign-in, which the dashboard refuses
	# unless anonymous access is allowed. 127.0.0.1 deliberately: publishing wide
	# would put every contract on the LAN.
	docker run --rm -p 127.0.0.1:3000:3000 -e PACTO_DASHBOARD_ALLOW_ANONYMOUS=true \
		-v "$(HOME)/.kube/config:/home/pacto/.kube/config:ro" \
		-v "$(HOME)/.cache/pacto:/home/pacto/.cache/pacto" \
		$(IMAGE):$(VERSION)

# bpf2go must match the github.com/cilium/ebpf version in go.mod: the generated
# loader calls into that library. Apple clang has no BPF target, so the object is
# compiled in a pinned Linux image; the output (internal/runtimewatch/ebpf/
# sockstate_bpfel.*) is committed, so neither CI nor the image build needs clang.
BPF2GO_VERSION ?= v0.22.0
BPF_BUILDER_IMAGE ?= golang:1.26.9-trixie@sha256:f06b7122f888680048afb247c4e5f49c0069eb6c4c1ccae0f3f4834527a8d22c
RUNTIMEWATCH_EBPF_DIR := internal/runtimewatch/ebpf

bpf-generate: ## Regenerate the agent's eBPF object and Go bindings (needs Docker).
	docker run --rm -v "$(CURDIR):/src" -w /src/$(RUNTIMEWATCH_EBPF_DIR) \
		$(BPF_BUILDER_IMAGE) bash -ec 'export DEBIAN_FRONTEND=noninteractive; \
		apt-get update -qq && apt-get install -y -qq --no-install-recommends clang llvm libbpf-dev >/dev/null; \
		bash /src/release/scripts/retry.sh env GOFLAGS= GOWORK=off go install github.com/cilium/ebpf/cmd/bpf2go@$(BPF2GO_VERSION); \
		bpf2go -target bpfel -go-package ebpf -tags linux sockstate bpf/sockstate.c -- -O2 -g -Wall -Werror -I/usr/include/$$(uname -m)-linux-gnu; \
		chown $(shell id -u):$(shell id -g) sockstate_bpfel.go sockstate_bpfel.o'

# The kernel test loads and attaches the real program, so it needs root and a
# Linux kernel with BTF; on macOS that is Docker Desktop's VM. It also creates a
# child cgroup, which --privileged makes writable. The image pins an older Go
# with GOTOOLCHAIN=local, so auto fetches the version go.work asks for.
test-ebpf: ## Run the agent kernel test in a privileged container (needs Docker).
	docker run --rm --privileged -v "$(CURDIR):/src" -w /src \
		-e GOFLAGS=-buildvcs=false -e GOTOOLCHAIN=auto $(BPF_BUILDER_IMAGE) \
		go test -tags ebpf -count=1 -v ./$(RUNTIMEWATCH_EBPF_DIR)/

clean:
	rm -f "$(GOBIN)/pacto" coverage.out coverage.html

include ci.mk
