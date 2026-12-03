# Pacto dashboard — WebAssembly demo build.
#
# Produces a fully static site in $(DIST): the Pacto engine compiled to wasm, the
# dashboard UI rebuilt for the target base path, and the glue that routes the
# UI's API calls into wasm. No backend, no live OCI.
#
# Assets are referenced with a RELATIVE base (./), so the built site works at
# any mount point (root, /demo/, /pacto/demo/, …) with no domain assumptions.
# Override BASE only if you need absolute asset URLs for a specific deploy.
#
#   make build                 # relative base (works anywhere)
#   make serve                 # preview locally
#
# Bundles live in ./bundles and are embedded directly (no copy step). The UI is
# built from this repo's frontend source into a scratch dir and copied into
# $(DIST) — the committed pkg/dashboard/ui build is never touched.

BASE        ?= ./
DIST        ?= dist
# The offline `pacto doc --format html` export the browser suite audits. Written
# OUTSIDE $(DIST) so the published demo site never carries it, and served on its
# own origin because the embedded UI it reuses references its assets absolutely.
DOC_DIST    ?= .doc-export
DOC_BUNDLE  ?= bundles/payments-service/v2.0.1
GOROOT      := $(shell go env GOROOT)
SERVE_PORT  ?= 8088
# The dashboard's Content-Security-Policy (pkg/dashboard.ContentSecurityPolicy) as
# a <meta> tag, since a static host sends no headers: plus 'wasm-unsafe-eval' for
# the engine, plus worker-src for the worker it runs in, minus frame-ancestors,
# which browsers ignore in a <meta> tag.
# TestDemoCSPMatchesDashboard keeps the two in step.
DEMO_CSP    := default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'
FRONTEND    := $(abspath ../../pkg/dashboard/frontend)
UI_BUILD    := $(abspath .ui-build)
# Pacto CORE version this demo is built from — the latest core release tag,
# surfaced in the dashboard navbar via -ldflags into the wasm. `--match 'v[0-9]*'`
# restricts to core "vX.Y.Z" tags so the k8s submodule tag
# (integrations/kubernetes/vX.Y.Z), which git describe would otherwise pick as the
# most recent, never leaks into the navbar. Uses --abbrev=0 for a clean label.
# Needs tags available (CI must checkout with fetch-depth: 0); falls back to a
# short SHA, then "dev", when no tags are present.
VERSION     ?= $(shell git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || git rev-parse --short HEAD 2>/dev/null || echo dev)

.PHONY: run-records build preflight ui wasm wasmexec inject doc-export serve test validate smoke clean diff breaking-change evolution graph explain

build: preflight ui wasm wasmexec inject
	@echo "==> Built '$(DIST)' (base $(BASE))"

## Rewrite the golden of the demo run records (examples/story/runrecords.go)
## at the story's clock.
run-records:
	PACTO_UPDATE_RUN_RECORDS=1 go test -run TestRunRecordsGolden -count=1 ../story

## Fail fast with clear guidance if a previous `sudo make` left root-owned
## artifacts a normal-user build can't overwrite. This build never needs root.
preflight:
	@bad=$$(find $(DIST) $(UI_BUILD) -user root 2>/dev/null | head -1); \
	if [ -n "$$bad" ]; then \
	  echo "ERROR: root-owned build artifacts found (from a previous 'sudo make')."; \
	  echo "       This build does NOT need root. Remove them once with:"; \
	  echo "         sudo rm -rf examples/demo/dist examples/demo/.ui-build"; \
	  echo "       then re-run 'make build' WITHOUT sudo."; \
	  exit 1; \
	fi

## Rebuild the dashboard UI from this repo's frontend source with the correct
## base path, into a scratch dir, then copy into $(DIST). NEVER writes to
## pkg/dashboard/ui (the committed base-/ build used by the real server).
ui:
	@rm -rf $(DIST) $(UI_BUILD) && mkdir -p $(DIST)
	cd $(FRONTEND) && npm ci --no-audit --no-fund && npx vite build --base=$(BASE) --emptyOutDir --outDir $(UI_BUILD)
	@# The story (plan #640) builds apart, for the demo only: story/story.js and story/story.css.
	cd $(FRONTEND) && npx vite build --config vite.story.config.js --outDir $(UI_BUILD)/story
	@cp -r $(UI_BUILD)/. $(DIST)/
	@echo "==> Built UI and the story (base $(BASE))"

## Compile the engine to wasm. Bundles are embedded via //go:embed bundles.
## The Pacto version is baked in so /health (and thus the navbar) reports it.
wasm:
	@mkdir -p $(DIST)
	GOOS=js GOARCH=wasm go build -ldflags="-s -w -X main.version=$(VERSION)" -o $(DIST)/app.wasm .
	@echo "==> Built $(DIST)/app.wasm ($$(du -h $(DIST)/app.wasm | cut -f1), version $(VERSION))"

## Copy Go's wasm runtime glue (Go 1.24+ lib/wasm location). The engine worker
## (engine.js) loads it; the page itself never runs Go.
wasmexec:
	@mkdir -p $(DIST)
	@# GOROOT ships it read-only; replace it and make the copy writable so a rebuild can overwrite it.
	@rm -f $(DIST)/wasm_exec.js
	@cp "$(GOROOT)/lib/wasm/wasm_exec.js" $(DIST)/wasm_exec.js
	@chmod 0644 $(DIST)/wasm_exec.js
	@echo "==> Copied wasm_exec.js"

## Inject the wasm loader before the app's module script of both pages (index.html and
## the ported dashboard, next.html) and the story after it on index.html,
## add the no-JavaScript fallback and the SPA 404 fallback, and stamp the build.
## The engine and story assets (app.wasm, boot.js, engine.js, wasm_exec.js,
## story/story.js, story/story.css) have stable names, so without a cache-bust
## query a browser would serve a stale cached engine against a freshly-hashed UI
## after a redeploy (new UI calling an old wasm). A content token derived from the
## built wasm busts them together: boot.js and the story get it in their URL,
## boot.js hands its own query to the engine worker (engine.js), and the worker
## hands it to wasm_exec.js and app.wasm, so a new engine is picked up immediately.
## version.json carries the engine's gzip size, which the story's opening states.
##
## The <noscript> block goes in at build time rather than in the frontend's
## index.html, because it is specific to this demo: the real dashboard is served
## by a Go backend, this one IS the engine. Its link matches boot.js's DOCS_HREF —
## the demo deploys at /<version>/demo/ inside every mike version, so ../ reaches
## the docs for the same version. Idempotent.
inject:
	@bust=$$(git hash-object $(DIST)/app.wasm | cut -c1-12); \
	  gz=$$(gzip -6 -c $(DIST)/app.wasm | wc -c | tr -d ' '); \
	  cp boot.js engine.js $(DIST)/; \
	  for page in index next; do f=$(DIST)/$$page.html; [ -f $$f ] || continue; \
	  grep -q 'boot.js' $$f || { awk -v page="$$page" -v base="$(BASE)" -v bust="$$bust" -v csp="$(DEMO_CSP)" '\
	    /<meta name="viewport"/ && !csp_done { \
	      print "  <meta http-equiv=\"Content-Security-Policy\" content=\"" csp "\" />"; \
	      csp_done=1 \
	    } \
	    /<script type="module"/ && !done { \
	      print "  <script src=\"" base "boot.js?v=" bust "\"></script>"; \
	      print; \
	      if (page == "index") print "  <script type=\"module\" src=\"" base "story/story.js?v=" bust "\"></script>"; \
	      if (page == "index") print "  <link rel=\"stylesheet\" href=\"" base "story/story.css?v=" bust "\" />"; \
	      done=1; next \
	    } \
	    /<\/body>/ && !ns { \
	      print "  <noscript>"; \
	      print "    <div style=\"max-width:40rem;margin:0 auto;padding:4rem 1.5rem;color:var(--c-text,#f1f5f9);font-family:system-ui,sans-serif;line-height:1.6\">"; \
	      print "      <h1 style=\"font-size:1.5rem;margin:0 0 1rem\">Pacto dashboard demo</h1>"; \
	      print "      <p>This demo has no backend. The Pacto engine is compiled to WebAssembly and runs inside this tab, so it needs JavaScript enabled. Nothing you do in it leaves your browser.</p>"; \
	      print "      <p><a href=\"../examples/dashboard-demo/\" style=\"color:var(--c-accent,#818cf8)\">Read what the demo shows</a> — the same story in prose, no JavaScript required.</p>"; \
	      print "    </div>"; \
	      print "  </noscript>"; \
	      ns=1 \
	    } { print }' $$f > $$f.tmp && mv -f $$f.tmp $$f; }; done; \
	  cp $(DIST)/index.html $(DIST)/404.html; \
	  printf '{"base":"%s","version":"%s","build":"%s","gzipBytes":%s}\n' "$(BASE)" "$(VERSION)" "$$bust" "$$gz" > $(DIST)/version.json
	@echo "==> Injected loader (version $(VERSION)), 404.html, cache-busted engine, version.json"

## Build the offline static export of one demo bundle: `pacto doc -o NAME.html`
## writes a self-contained site to NAME/. This is the ONLY host of the legacy
## non-Fleet views -- a live host, the wasm demo included, serves /api/fleet/*
## and does not mount /api/services at all -- so it is what the browser suite's
## legacy structural audit runs against. Offline: the bundle is a local path.
doc-export:
	@rm -rf $(DOC_DIST)
	go run ../../cmd/pacto doc $(DOC_BUNDLE) -o $(DOC_DIST).html
	@echo "==> Built '$(DOC_DIST)' from $(DOC_BUNDLE)"

## Run the EmbedSource host tests.
test:
	go test ./...

## Run the FULL Pacto validator over every demo bundle (every service and every
## version) OFFLINE, resolving refs by service name within ./bundles. Fails if any
## contract is not valid v2. This is the offline proof that the demo contracts are
## valid; the live `pacto validate` against ghcr.io only passes once the release
## republishes the demo bundles as v2 (a production publish, out of scope here).
## The payments story contracts (../story/contracts) are validated as their own set,
## and so is the pactoVersion 2.6 contract with a file-less environment (testdata).
validate:
	go run ./validatebundles
	go run ./validatebundles ../story/contracts
	go run ./validatebundles testdata/contract-2.6

## Exercise the built wasm engine end-to-end in Node (needs `make build` first).
smoke:
	node smoke.mjs

## Preview locally under the same base path the site is deployed at.
serve:
	@rm -rf .serve && mkdir -p ".serve/$(BASE)" && cp -r $(DIST)/. ".serve/$(BASE)"
	@echo "==> Open http://localhost:$(SERVE_PORT)$(patsubst ./%,/%,$(BASE))"
	@cd .serve && python3 -m http.server $(SERVE_PORT)

## -- CLI demo narrative (published demo contracts) -------------------------
## These use the locally built `pacto` (run `make build` at the repo root first)
## against the demo contracts published at $(DEMO_REPO), so they need network.
##
## These targets use published OCI coordinates rather than ./bundles so the demo
## exercises real registry resolution. Local paths work too now that the synthetic
## lockfiles are gone.
DEMO_REPO ?= ghcr.io/trianalab/pacto
PAYMENTS  := oci://$(DEMO_REPO)/payments-service

## Compare two contracts: make diff OLD=<ref> NEW=<ref>
diff:
	@pacto diff $(OLD) $(NEW)

## Show the payments-service breaking change (1.2.0 -> 2.0.0).
## `pacto diff` exits 1 on BREAKING *and* on any resolution failure, so the exit
## code cannot tell the two apart -- assert on the classification instead, or a
## broken demo goes green while printing an error.
breaking-change:
	@out=$$(pacto diff $(PAYMENTS):1.2.0 $(PAYMENTS):2.0.0 --output-format markdown 2>&1); \
	 echo "$$out"; \
	 echo "$$out" | grep -q '^\*\*Classification:\*\* `BREAKING`' \
	   || { echo "==> expected a BREAKING classification" >&2; exit 1; }

## Show a smaller evolution (1.0.0 -> 1.1.0): additive paths and a new config
## key, but a tightened description, so Pacto classifies it POTENTIAL_BREAKING.
evolution:
	@out=$$(pacto diff $(PAYMENTS):1.0.0 $(PAYMENTS):1.1.0 --output-format markdown 2>&1); \
	 echo "$$out"; \
	 echo "$$out" | grep -q '^\*\*Classification:\*\* `POTENTIAL_BREAKING`' \
	   || { echo "==> expected a POTENTIAL_BREAKING classification" >&2; exit 1; }

## Resolve the dependency closure of a published contract: make graph REF=<ref>
graph:
	@pacto graph $(or $(REF),$(PAYMENTS):2.1.1)

## Print a human-readable summary of a contract: make explain REF=<path or ref>
## `explain` does not verify locks, so a local bundle path works here.
explain:
	@pacto explain $(REF)

clean:
	@rm -rf $(DIST) .serve $(UI_BUILD) $(DOC_DIST)
	@echo "==> Cleaned"
