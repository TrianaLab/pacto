# CI-specific targets. Included by the main Makefile.
# This file is the single source of truth for all CI quality gates.
# Do not edit without verifying that the GitHub Actions pipelines still match.

BUNDLE_DIR := pactos/pacto-dashboard

# Pinned Repowise CLI version for the advisory ci-arch architecture-health leg.
REPOWISE_VERSION ?= 0.36.0

.PHONY: ci ci-static ci-static-engine ci-engine ci-dashboard ci-integration-kubernetes flow-parity \
       ci-e2e-envtest ci-perf-envtest ci-e2e-compose ci-release-version kind-install docs-serve docs-deploy \
       test-acceptance-local-runtime-docker test-acceptance-local-runtime-run test-acceptance-declare-pr \
       test-acceptance-kind test-acceptance-kind-dashboard test-acceptance-kind-upgrade test-acceptance-kind-reconcile \
       test-acceptance-kind-evidence test-acceptance-kind-operational-graph test-acceptance-kind-observation \
       test-acceptance-kind-gitops-flux test-acceptance-kind-gitops-argocd test-acceptance-kind-gitops-argocd-sync test-acceptance-kind-linked-workloads test-acceptance-kind-gitops-kargo test-acceptance-kind-runtime-conformance \
       test-acceptance-kind-delivery test-acceptance-kind-delivery-core test-acceptance-kind-delivery-health test-acceptance-kind-delivery-publish test-acceptance-kind-delivery-identity test-acceptance-kind-delivery-records test-acceptance-kind-delivery-ladder test-acceptance-kind-delivery-registrytags test-acceptance-kind-delivery-argocd test-acceptance-kind-delivery-idp-flux test-acceptance-kind-delivery-environments test-acceptance-kind-delivery-ladders test-acceptance-kind-delivery-lifecycle test-acceptance-kind-delivery-demo test-acceptance-kind-least-privilege test-acceptance-kind-security-attacks test-acceptance-kind-day-one test-acceptance-kind-day-one-agent test-acceptance-kind-solo-fit test-acceptance-kind-bootstrap-generic test-acceptance-kind-solo-graduate test-acceptance-kind-solo-public-tls \
       test-acceptance-kind-profiles test-acceptance-kind-observe test-acceptance-kind-idp test-acceptance-kind-multi-cluster test-acceptance-kind-cluster-join test-acceptance-kind-cluster-install test-acceptance-kind-member-review test-acceptance-kind-managed-resources test-acceptance-kind-delivery-member test-acceptance-kind-crossplane-provisioning test-acceptance-kind-producer-install test-acceptance-kind-producer-member test-acceptance-kind-idp-starter-vcluster test-acceptance-kind-idp-starter test-acceptance-kind-idp-starter-extend test-acceptance-kind-starter-catalog-recovery test-acceptance-kind-starter-catalog-data-hub test-acceptance-kind-starter-catalog-data-vcluster test-acceptance-kind-starter-catalog-data-temporary test-acceptance-kind-starter-catalog-data-member test-acceptance-kind-starter-catalog-net-edge test-acceptance-kind-starter-catalog-net-runtime test-acceptance-kind-starter-catalog-net-edge-member test-acceptance-kind-starter-catalog-net-runtime-member test-acceptance-kind-starter-catalog-fullstack test-acceptance-kind-starter-catalog-fullstack-member test-acceptance-kind-starter-catalog-cloud test-acceptance-kind-brownfield-crossplane test-acceptance-kind-idp-share-blocks test-acceptance-kind-idp-share-blocks-federation test-acceptance-kind-opencost test-acceptance-kind-agent-infra test-acceptance-kind-agent-infra-refusals test-acceptance-kind-environment-offerings test-acceptance-kind-environment-offerings-create test-acceptance-kind-environment-offerings-retire test-acceptance-kind-environment-offerings-refusals test-acceptance-kind-environment-offerings-ci test-acceptance-kind-environment-offerings-lifecycle test-acceptance-kind-environment-offerings-fullstack test-acceptance-kind-export-helm test-acceptance-kind-starter-catalog test-acceptance-kind-starter-catalog-yaml test-acceptance-kind-starter-catalog-recovery-yaml test-acceptance-kind-adoption-argocd test-acceptance-kind-adoption-flux test-acceptance-kind-composable-blocks test-acceptance-kind-composable-blocks-retire test-acceptance-kind-composable-blocks-members ci-oci ci-gates test-skeleton-smoke docs-generate docs-check docs-lint docs-build-strict artifact-drift release-dry-run docs-tokens \
       verify-k8s-standalone ci-scenario-runner ci-test ci-examples ci-ui ui-build ci-ui-drift ci-fmt ci-vet ci-cyclo ci-lint ci-arch ci-docs \
       gen-openapi gen-config-schema gen-sbom gen-bundle mermaid-check gen-demo-transcripts

# ── Monorepo CI matrix (go.work) ─────────────────────────────────────
# The root aggregate. Every leg delegates to the REAL underlying gate across the
# workspace modules. This is what CONTRIBUTING tells contributors to run and what
# .github/workflows/ci.yml requires.
ci: ci-static ci-gates ci-engine ci-dashboard ci-integration-kubernetes ci-e2e-envtest ci-oci

# Cross-cutting architecture/invariant + release-verification gates.
# tests/architecture holds the structural rules about the repository itself (core
# must stay k8s-free, collector docs exist, fleet routes stay neutral, the OTel
# path stays offline, the U+00A7 checker really rejects the glyph); tests/release
# holds the one-publisher, demo-ref and release-plan gates; tests/catalog holds
# the starter catalog's static checks (closed, tiered, pinned, no credential).
# All live under /tests/, which ci-test EXCLUDES (grep -v /tests/), so they get
# their own leg here and an ALWAYS-run CI job — a gate that never runs is not a
# gate. The golden-path skeleton smoke builds images and is its own leg
# (test-skeleton-smoke), so ci-gates skips it. Every flag comes before the
# packages: go test hands anything after the first flag that follows a
# package to the test binary, so packages listed after -timeout never ran.
ci-gates: ci-scenario-runner
	go test -timeout 35m -skip TestSkeletonSmoke ./tests/architecture/... ./tests/catalog/... ./tests/adapterkit/... ./tests/release/... ./tests/ciselect/... ./tests/acceptance/kind/xpkgcache/...

# The declarative kind runner's own unit tests, on fakes, at 100% coverage
# (it lives under /tests/, which ci-test's gate excludes), and every scenario
# file it runs validated (TestScenarioFilesValidate).
SCENARIO_COVER = $${RUNNER_TEMP:-/tmp}/scenario-cover.out
ci-scenario-runner:
	@go test ./tests/acceptance/kind/scenario/ -count=1 -coverprofile=$(SCENARIO_COVER)
	@total=$$(go tool cover -func=$(SCENARIO_COVER) | grep '^total:' | awk '{print $$NF}'); \
	if [ "$$total" != "100.0%" ]; then echo "FAIL: tests/acceptance/kind/scenario coverage is $$total, expected 100.0%"; \
		go tool cover -func=$(SCENARIO_COVER) | grep -v '100.0%'; exit 1; fi; \
	echo "    tests/acceptance/kind/scenario coverage: 100.0%"

# The golden-path skeleton smoke (tests/catalog TestSkeletonSmoke): builds a
# skeleton's image from its Dockerfile and runs it against a real PostgreSQL or
# JetStream server in Docker. SKELETON=<template>/<language> runs one, as each
# leg of the skeleton-smoke CI job does; empty runs all ten. It needs a Docker
# daemon and fails without one.
SKELETON ?=
test-skeleton-smoke:
	go test ./tests/catalog/ -count=1 -timeout 30m -run 'TestSkeletonSmoke$(if $(SKELETON),/^$(subst /,$$/^,$(SKELETON))$$)' -v

# Static leg: engine + kubernetes integration static gates.
ci-static: ci-static-engine
	$(MAKE) -C integrations/kubernetes ci-static

# Engine static gates (fmt, vet, cyclo, lint, U+00A7 section-sign gate, CLI docs
# drift, UI build drift, generated dashboard SDK drift). check-section is blocking
# here, not only under `lint`. The SDK drift gate runs after ci-ui-drift so the
# frontend's node_modules (npm ci) are already installed for the TS generator; the
# composite CI action provides the pinned Go for the OpenAPI export step.
ci-static-engine: ci-fmt ci-vet ci-cyclo ci-lint check-section ci-docs ci-ui-drift check-dashboard-sdk-drift

# Engine leg: unit tests (100% coverage gate) + the in-process CLI integration
# suite + the cluster-free local acceptance (tests/acceptance/local/fleet-graph.sh)
# + the fleet map budgets (test-fleet-budgets, no race detector).
# The Compose demo acceptance is NOT here: it needs a Docker daemon and an image
# build, and ci-engine is the leg a contributor runs on a laptop with nothing
# installed. It has its own job, ci-e2e-compose.
ifeq ($(ENGINE_SHARD),app)
ci-engine: ci-test
else ifeq ($(ENGINE_SHARD),examples)
ci-engine: ci-examples
else
ci-engine: ci-test test-integration test-acceptance-local test-fleet-budgets
endif

# Coherence C4: the seven journeys of internal/cli/testdata/flow_parity.yaml,
# each on the CLI, over MCP and through the dashboard API, with the same
# answers and refusal codes, and (C5) as an agent over MCP alone.
# TestFlowParityLedger fails when a test the ledger names is not matched
# here.
FLOW_PARITY_TESTS := ^(TestFlowParity.*|TestBlockStartParity|TestBlockPlanParity|TestGateCodesParity|TestRefusalParityAcrossSurfaces|TestAgentJourneysOver.*)$$
flow-parity:
	CGO_ENABLED=0 go test ./internal/cli -count=1 -run '$(FLOW_PARITY_TESTS)'

# The distributed Compose demo, end to end from a registry: push the artifact,
# pull it BY DIGEST into an empty directory outside the checkout, start it there
# and prove the same canonical fixture the Kind vertical proves — minus the
# capability Compose declares it does not have. See the header of
# tests/acceptance/local/compose-demo.sh for the run, and
# tests/acceptance/scenario/surface.go for the declared capability gap.
#
# test-browser-compose rather than test-acceptance-compose: same script, browser
# leg on. The Playwright run costs a couple of minutes on top of a bring-up that
# already happened, and the demo's claim is that the DASHBOARD works — proving only
# the JSON API would leave the part users actually look at untested on this surface.
#
# The selftest goes first and is separate: it proves the harness only destroys
# resources it created itself, which is a property of the harness rather than of
# the demo, and it costs seconds. Running it after the acceptance would mean
# learning that the privileged script is unsafe only once it had already run.
ci-e2e-compose: test-acceptance-compose-selftest test-browser-compose

# Portable runtime evidence on the local Docker daemon's kernel: the host agent
# judging labelled containers (runtime-docker.sh) and `pacto run` wrapping one
# command, privileged with eBPF and unprivileged from /proc (runtime-run.sh).
# Each builds the runtime image from the root Dockerfile; see the headers of the
# two scripts. They run as steps of the ci-e2e-compose job, which has the Docker
# daemon, rather than in ci-engine, which has to run on a laptop with nothing
# installed.
test-acceptance-local-runtime-docker:
	bash tests/acceptance/local/runtime-docker.sh

test-acceptance-local-runtime-run:
	bash tests/acceptance/local/runtime-run.sh

# pacto block publish --pr against a throwaway Gitea and registry on ephemeral
# loopback ports: one real pull request holding both files (see the script's
# header). A step of the ci-e2e-compose job, which has the Docker daemon.
test-acceptance-declare-pr:
	bash tests/acceptance/local/declare-pr-gitea.sh

# Dashboard leg: frontend lint + tests.
ci-dashboard: ci-ui

# Kubernetes integration leg: envtest-backed unit/integration tests + chart CI.
ci-integration-kubernetes:
	$(MAKE) -C integrations/kubernetes ci-test
	$(MAKE) -C integrations/kubernetes ci-chart

# Operator acceptance matrix against envtest — a real API server, no cluster and
# no kubelet, so this is LEVEL 2 (integration) despite the kubebuilder-standard
# `test-e2e` name inside the module. The name is kept because it is the
# convention of the module that owns it; the level is stated here.
ci-e2e-envtest:
	$(MAKE) -C integrations/kubernetes test-e2e

# The perf-envtest budgets at the size CI has time for: the 500-Stage pass of
# the dashboard and the promoter burst, about 5 minutes. See tests/perf/README.md.
ci-perf-envtest:
	PERF_QUICK=1 $(MAKE) perf-envtest

# Kind-backed acceptance — Pacto's formal verification against a real cluster:
# build the operator image via the monorepo Dockerfile, install the packaged
# chart, drive a real Compliant -> Unknown -> Compliant reconcile, upgrade from
# the previous published chart, then uninstall. Runs the exact image + chart the
# release simulation builds.
# The required kind leg runs the main reconcile e2e (dashboard enabled), the
# dashboard-modes acceptance: prove the operator does not
# crashloop when the dashboard is disabled, and the v4->v5 upgrade acceptance
#: a REAL cross-major chart + CRD migration (install the
# published v4 chart + its v4 CRDs, server-side apply the new CRDs, helm upgrade to
# the v5 chart, prove existing resources survive). dashboard-modes + upgrade run
# first (fast guards); reconcile.yaml then covers the full enabled reconcile cycle.
# CI runs these self-provisioning scenarios in groups (.github/ci-selection.json),
# one job per group: each spins up its own kind cluster locally, and in a CI
# group one cluster serves the group, reset to fresh after each scenario
# (scripts/ci/kind-scenario.sh, lib.sh shared_reset); `make
# test-acceptance-kind` still runs them all locally. The evidence scenario proves
# the operator-managed Evidence Server component (Deployment/Service/retained PVC,
# readiness, dashboard auto-wiring) in the existing operator chart.
#
# Each scenario is ONE boundary. They are not merged: a merged cluster run cannot
# say which boundary broke, and cannot be sharded.
test-acceptance-kind: test-acceptance-kind-dashboard test-acceptance-kind-upgrade test-acceptance-kind-reconcile \
	test-acceptance-kind-evidence test-acceptance-kind-operational-graph test-acceptance-kind-observation \
	test-acceptance-kind-gitops-flux test-acceptance-kind-gitops-argocd test-acceptance-kind-gitops-argocd-sync test-acceptance-kind-linked-workloads test-acceptance-kind-gitops-kargo test-acceptance-kind-runtime-conformance \
	test-acceptance-kind-delivery test-acceptance-kind-delivery-argocd test-acceptance-kind-delivery-idp-flux test-acceptance-kind-delivery-environments test-acceptance-kind-delivery-ladders test-acceptance-kind-delivery-lifecycle test-acceptance-kind-least-privilege test-acceptance-kind-security-attacks \
	test-acceptance-kind-profiles test-acceptance-kind-observe test-acceptance-kind-idp test-acceptance-kind-multi-cluster test-acceptance-kind-cluster-join test-acceptance-kind-cluster-install test-acceptance-kind-member-review \
	test-acceptance-kind-managed-resources test-acceptance-kind-delivery-member test-acceptance-kind-crossplane-provisioning \
	test-acceptance-kind-producer-install test-acceptance-kind-producer-member \
	test-acceptance-kind-idp-starter-vcluster test-acceptance-kind-idp-starter test-acceptance-kind-idp-starter-extend test-acceptance-kind-idp-share-blocks \
	test-acceptance-kind-starter-catalog-recovery test-acceptance-kind-starter-catalog-recovery-yaml test-acceptance-kind-starter-catalog-yaml test-acceptance-kind-starter-catalog-data-hub test-acceptance-kind-starter-catalog-data-vcluster test-acceptance-kind-starter-catalog-data-temporary test-acceptance-kind-starter-catalog-data-member test-acceptance-kind-starter-catalog-net-edge test-acceptance-kind-starter-catalog-net-runtime test-acceptance-kind-starter-catalog-net-edge-member test-acceptance-kind-starter-catalog-net-runtime-member test-acceptance-kind-starter-catalog-fullstack test-acceptance-kind-starter-catalog-fullstack-member test-acceptance-kind-starter-catalog-cloud \
	test-acceptance-kind-idp-share-blocks-federation test-acceptance-kind-opencost \
	test-acceptance-kind-brownfield-crossplane \
	test-acceptance-kind-agent-infra test-acceptance-kind-agent-infra-refusals \
	test-acceptance-kind-environment-offerings \
	test-acceptance-kind-adoption-argocd test-acceptance-kind-adoption-flux test-acceptance-kind-bootstrap-generic \
	test-acceptance-kind-solo-graduate test-acceptance-kind-solo-public-tls \
	test-acceptance-kind-composable-blocks \
	test-acceptance-kind-composable-blocks-retire \
	test-acceptance-kind-composable-blocks-members

test-acceptance-kind-dashboard:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/dashboard-modes.yaml

# Least privilege on a real API server: the default install reads no Secret
# cluster-wide (PullSecretNotGranted until controller.secretGrants names one),
# and a controller.watchNamespaces install renders no ClusterRole, reconciles
# only its namespaces and reports a partial fleet that names them.
test-acceptance-kind-least-privilege:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/least-privilege.yaml

# The release-C security attacks on a real API server: the operator writes only
# its own dashboard RBAC by name, no Pacto identity writes a workload, the
# dashboard refuses anonymous and cross-origin writes, a GitOps editor cannot
# change a pointer's spec.verify and a seeded canary reaches no log or status.
test-acceptance-kind-security-attacks:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/security-attacks.yaml

# Installation profiles on a real API server: profile hardened renders no
# cluster-scoped privilege, refuses a missing namespace list and delivery, and
# reads the cluster id through one kube-system Role; hardened with platform turns
# observation on and stays namespaced; dropping delivery keeps its namespace;
# platform runs delivery and the dashboard's capability answer says so.
test-acceptance-kind-profiles:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/profiles.yaml

# First value in under ten minutes, read-only: Argo CD and three workloads no
# contract describes, then helm install --set profile=observe; pacto_fleet_overview
# over /mcp names the inferred fleet, its owners and the first risks within
# PACTO_OBSERVE_BUDGET seconds (600), and the API server's audit log holds no
# write by a ServiceAccount of the release namespace outside it.
test-acceptance-kind-observe:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/observe.yaml

# Profile platform on a real API server: the Evidence Server runs only once the
# registry serves OCI Referrers and the trust Secret holds a key, the recorder
# stays off without a signer and the detected rows say why; platform.crossplane.install
# bootstraps upstream Crossplane; profile default then removes every platform piece
# and keeps observation, the target snapshot push and delivery, while the
# Crossplane CRDs and resources stay.
test-acceptance-kind-idp:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/idp.yaml

# Managed resources on a real API server: helm grants list on the catalog's
# managed kinds and an XRD's claim and composite plurals only when it runs after
# their CRDs appear, the operator reads two Crossplane claims and their RDS
# Instances, the published consumer joins through its connection Secret name, a
# signed provisioning record puts one resource through an offering and the
# hand-applied claim reads outside the contract.
test-acceptance-kind-managed-resources:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/managed-resources.yaml

# Provisioning through Crossplane on a real API server: a consumer's running
# revision gets its XR created through a provision Operation with no person,
# a shrink and a delete wait for one, the delete orphans what the XR composed,
# an Argo CD-run consumer is provisioned too and Argo CD tracking a block's XR
# is refused (WrittenOutsideBlock); the adapter's ServiceAccount writes XRs only, a forged intent writes
# nothing and turning the adapter off keeps every XR.
test-acceptance-kind-crossplane-provisioning:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/crossplane-provisioning.yaml

# Producers on a real API server (515-S5b): at profile platform the producer
# installer installs a provider a person published by digest, with
# dependency resolution off, under the guarded identity its runtime config
# names; an unsigned producer and an uninstall while an offering uses it are
# refused; the installer writes only its six resources and a ClusterRole
# wrapped in an Object composes nothing; at the govern level the installer is
# gone, every package stays and --detail install returns the manifests.
test-acceptance-kind-producer-install:
	bash tests/acceptance/kind/producer-install.sh

# Producers on a member (515-S5b): a producer naming a joined member installs
# there by digest and not on the hub, an offering available in the member's
# environment reads ProducerNotInstalled until it lands, the claim renders on
# the member, its connection Secret stays in the member's service namespace
# and the workload reads it through Pacto's one envFrom patch.
test-acceptance-kind-producer-member:
	bash tests/acceptance/kind/producer-member.sh

# The starter catalog's vcluster environment composition on a real API server:
# a VCluster XR in a consumer namespace runs vcluster through Flux with no
# cloud account, exposes its kubeconfig Secret and token issuer, installs the
# operator chart the host names (with Flux, Envoy Gateway and cert-manager)
# inside it; deleting it uninstalls both releases and keeps the volume.
test-acceptance-kind-idp-starter-vcluster:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/idp-starter-vcluster.yaml

# platform mode with the starter catalog from an empty cluster: one helm install
# with profile platform, Dex and the allowed lists, the catalog copied with pacto
# block plan --start catalog: and pacto block publish, a service created from
# a golden path gets a Ready PostgreSQL and an HTTPS route with a certificate
# and an OIDC login in staging; an internal route stays on the internal proxy,
# a held host and raw XRs outside the lists are refused and every refusal
# leaves the cluster unchanged; an expiring certificate raises
# PROVISIONING_EXPIRING.
test-acceptance-kind-idp-starter:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/idp-starter.yaml

# Extending platform mode with no Pacto change: with no catalog the operator runs
# and the offering lists are empty and complete; the organization's own
# offerings (an inferred XRD it accepts, one it pushes) are listed and
# consumed like the copied starter ones; a starter offering is replaced and
# another removed with registry and cluster operations, a second copy keeps
# the replacement; one contract consumes the organization's own offering
# beside the starter exposure offerings on Envoy Gateway and serves HTTPS.
# The operator image and the chart keep their digests throughout.
test-acceptance-kind-idp-starter-extend:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/idp-starter-extend.yaml

# Composable building blocks (#452): one LGTM stack from the
# observability-stack golden path admits collectors by workload identity,
# each in its own tenant, with a member kind cluster beside the hub.
test-acceptance-kind-composable-blocks:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/composable-blocks.yaml

test-acceptance-kind-composable-blocks-retire:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/composable-blocks-retire.yaml

test-acceptance-kind-composable-blocks-members:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/composable-blocks-members.yaml

# The starter catalog end to end (#452 Lane J): each scenario requests
# starter offerings through the one block path in every environment kind and
# proves their data path (starter-catalog-lib.sh). recovery kills the
# provisioners mid-provision, reconciles after Ready, runs a second consumer
# beside the first, refuses invalid parameters before anything exists and
# retires leaving nothing, on the bucket and queue offerings.
test-acceptance-kind-starter-catalog-recovery:
	bash tests/acceptance/kind/starter-catalog-recovery.sh

# The data offerings (postgresql, cache, queue, bucket, backup, secrets-store)
# with their data path, on the hub's staging and production, in a persistent
# vcluster environment, in a temporary one and in an environment backed by a
# joined member cluster; each phase on its own cluster.
test-acceptance-kind-starter-catalog-data-hub:
	SCD_PHASES=hub KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-data-hub} bash tests/acceptance/kind/starter-catalog-data.sh

test-acceptance-kind-starter-catalog-data-vcluster:
	SCD_PHASES=vcluster KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-data-vcluster} bash tests/acceptance/kind/starter-catalog-data.sh

test-acceptance-kind-starter-catalog-data-temporary:
	SCD_PHASES=temporary KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-data-temporary} bash tests/acceptance/kind/starter-catalog-data.sh

test-acceptance-kind-starter-catalog-data-member:
	SCD_PHASES=member KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-data-member} bash tests/acceptance/kind/starter-catalog-data.sh

# The network and runtime offerings: edge (certificate, http-route, oidc-auth,
# dns-record) and runtime (observability, agent-sandbox, model, pacto), on the
# hub's environments and in a joined member cluster's environment qa.
test-acceptance-kind-starter-catalog-net-edge:
	STARTER_NET_FAMILIES=edge KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-net-edge} bash tests/acceptance/kind/starter-catalog-net.sh

test-acceptance-kind-starter-catalog-net-runtime:
	STARTER_NET_FAMILIES=runtime KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-net-runtime} bash tests/acceptance/kind/starter-catalog-net.sh

test-acceptance-kind-starter-catalog-net-edge-member:
	STARTER_NET_FAMILIES=edge-member KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-net-edge-member} bash tests/acceptance/kind/starter-catalog-net.sh

test-acceptance-kind-starter-catalog-net-runtime-member:
	STARTER_NET_FAMILIES=runtime-member KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-net-runtime-member} bash tests/acceptance/kind/starter-catalog-net.sh

# Everything together on the hub, then in a joined member cluster: a Go
# service from http-postgres with a database, a cache, a queue, a route, its
# certificate, telemetry and backups, promoted staging to production, its
# HTTPS request proving each.
test-acceptance-kind-starter-catalog-fullstack:
	bash tests/acceptance/kind/starter-catalog-fullstack.sh

test-acceptance-kind-starter-catalog-fullstack-member:
	SC_FULLSTACK_ENV=member KIND_CLUSTER=$${KIND_CLUSTER:-pacto-sc-fullstack-member} bash tests/acceptance/kind/starter-catalog-fullstack.sh

# The cloud-only adapters against a local provider emulator: LocalStack in
# the cluster, with External Secrets Operator pointed at it, proves the
# awsSecretsManager adapter's live leg, its block path and its data path.
# awsRds, azureKeyVault and gcpSecretManager have no free emulator and keep
# the static and render legs (tests/catalog).
test-acceptance-kind-starter-catalog-cloud:
	bash tests/acceptance/kind/starter-catalog-cloud.sh

# Pacto on a platform that already runs its own Crossplane, XRD, Compositions
# and XRs in use: profile observe infers the platform's XRD as an offering and
# touches no Crossplane object, a person accepts it, profile platform with
# platform.crossplane.install false provisions through the existing
# Composition, and helm uninstall leaves Crossplane and every XR Ready.
test-acceptance-kind-brownfield-crossplane:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/brownfield-crossplane.yaml

# Environments as offerings on a real API server, one phase per CI leg
# (ENV_OFFERINGS_PHASES): create, where a preview environment payments
# declares on the starter vcluster offering is provisioned with no person,
# its virtual cluster joins the hub as a member with no manual step and the
# member verifies what it applies against the hub's trusted root; retire,
# where a member request for payments is held until the environment is
# ready, its route answers over HTTPS through the member's gateway and the
# environment is retired with no person once it expires; refusals, where a
# missing ProviderConfig, a static one, a target outside the list, a target
# outside unattendedTargets and the drop of a persistent environment are
# each refused or wait for a person with the cluster unchanged; ci, where
# pacto ci --publish --environment refuses an undeclared name, publishes a
# pull request into its declared preview and waits until it is ready.
test-acceptance-kind-environment-offerings: test-acceptance-kind-environment-offerings-create \
	test-acceptance-kind-environment-offerings-retire test-acceptance-kind-environment-offerings-refusals \
	test-acceptance-kind-environment-offerings-ci test-acceptance-kind-environment-offerings-lifecycle \
	test-acceptance-kind-environment-offerings-fullstack

test-acceptance-kind-environment-offerings-create:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/environment-offerings-create.yaml

test-acceptance-kind-environment-offerings-retire:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/environment-offerings-retire.yaml

test-acceptance-kind-environment-offerings-refusals:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/environment-offerings-refusals.yaml

test-acceptance-kind-environment-offerings-ci:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/environment-offerings-ci.yaml

test-acceptance-kind-environment-offerings-lifecycle:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/environment-offerings-lifecycle.yaml

test-acceptance-kind-environment-offerings-fullstack:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/environment-offerings-fullstack.yaml

# Sharing a building block between two installations: A publishes a block
# and a signed catalog; B lists it trusted with A's verdict, imports it
# narrowed (a person publishes, the copy keeps A's digest), holds a block an
# untrusted publisher signed, refuses the import over /mcp, gives the
# same codes as A, provisions it into the guarded namespace once its setup
# ran and grades A's breaking upgrade the way A does.
test-acceptance-kind-idp-share-blocks:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/idp-share-blocks.yaml

# Federation with a second installation (E68): the parent provisions a child
# installation on a second kind cluster through its pacto offering, the child
# lists the parent's catalog trusted, the parent reads the child's fleet with
# the fleet-read token the child's operator mints, an unreachable child reads
# partial and named, and the token writes nothing. Named after the share-blocks
# scenario it extends, so its CI leg installs the same ORAS and crossplane CLI.
test-acceptance-kind-idp-share-blocks-federation:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/idp-share-blocks-federation.yaml

# OpenCost as a cost source (E100): OpenCost reads Prometheus in kind, a
# labelled workload's cost is attributed to its service with its source and
# asOf, an unlabelled one is unattributed (Unknown, never 0), and an unread
# OpenCost leaves the contract answers as complete as before.
test-acceptance-kind-opencost:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/opencost.yaml

# An agent builds a service with infrastructure through offerings alone: on
# the dashboard's /mcp with its own ServiceAccount token, it reads the
# consumable postgresql offering, plans and proposes the promote of the
# revision CI published on behalf of a person, reads the provision plan the
# promoter raises and, after a second person approves, the database Ready and
# signed. Then, with the Stage's autonomy raised, a shrink of that database
# waits for a person, and override and unfreeze stay out of the agent's reach.
# Last, the agent adopts a running Helm release and a plain Deployment through
# wrapped offerings: observe-only, then managed, with no pod restarted, and a
# wrap whose values would change the workload stays observe-only.
# Every call and answer size is recorded against pkg/fleet/budgets.json.
# AGENT_INFRA_PHASES narrows the phases (comma separated).
test-acceptance-kind-agent-infra:
	AGENT_INFRA_PHASES=$${AGENT_INFRA_PHASES:-happy,destructive,bypass,wrap,baseline} bash tests/acceptance/kind/agent-infra.sh

# The same agent tries every way around the offering path on its own
# cluster: each row of pkg/block/testdata/conformance.yaml with a kind cell is
# refused with its code and next step at every layer the agent or the cluster
# reaches, and the Crossplane inventory and the provision intents stay
# unchanged around it.
test-acceptance-kind-agent-infra-refusals:
	AGENT_INFRA_PHASES=$${AGENT_INFRA_PHASES:-refusals} bash tests/acceptance/kind/agent-infra.sh

# Multi-cluster reads on two real API servers: one dashboard started with
# --context on the runner reads two kind clusters (an alias context of the
# first is read once), signs people in against the first context, and a
# ServiceAccount reader sees its namespace in its own cluster only while the
# other cluster is hidden as not-reviewable and the answer is partial.
test-acceptance-kind-multi-cluster:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/multi-cluster.yaml

# Join a cluster through the registry on two kind clusters and an authenticated
# zot: the member's operator publishes its snapshot, the hub lists it pending
# (CLI and dashboard through a pull-only credential), a swapped key gets nothing
# signed, a keyless approval by a user granted approve on clusterjoins brings
# the member's targets in, an ungranted record is not counted, a new key reads
# pending and a removal takes the targets out.
test-acceptance-kind-cluster-join:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/cluster-join.yaml

# Find candidate clusters and install a member through Argo CD and Flux on two
# kind clusters and a zot: the hub's inventory lists the member unmatched
# (hidden from a dashboard reader who may not approve), the generated
# ApplicationSet applied unchanged installs Pacto on the member and never on
# the hub, a stated UID reads same-uid while pending and matched once approved
# with prod as an inventory environment, deleting the ApplicationSet orphans,
# and the pushed Flux bootstrap pins its digest so a re-pointed tag changes
# nothing.
test-acceptance-kind-cluster-install:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/cluster-install.yaml

# Review people in a member cluster through its outbound channel on two kind
# clusters, Keycloak (issuer A, token exchange) and Dex (issuer B): the member
# dials the hub through a TLS ingress with nothing inbound (a default-deny
# NetworkPolicy), a token exchanged for the member works there and gets 401 on
# the hub, issuer-B people are hidden until a person approves a group mapping,
# an idle link outlives the ingress timeout, a stopped member is hidden, no
# token is logged and the member may not impersonate.
test-acceptance-kind-member-review:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/member-review.yaml

# Deliver to a remote cluster through its member on two kind clusters and an
# authenticated zot: a person's signed request on the member's request stream
# raises a held promote as the member's operator on that person's behalf, a
# person approves it from the hub's intent record and it ships through the
# member's Flux with the hub down; a forged version is rejected by
# pacto.published and listed as a member refusal; requests outside the
# allowlist, without a grant or from an unlisted issuer are refused or never
# answered; the apply survives the member's Pacto stopping and the registry going.
test-acceptance-kind-delivery-member:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-member.yaml

# Operator-managed OFFLINE observation packaging: a declared Helm observation
# source becomes a read-only mount whose stable Data Source identity and observed
# edge both show up in the live Product API — and a broken one is explicit
# unavailable knowledge instead of a silently empty graph. Narrow by design (no
# browser leg); the broad live journey is test-acceptance-kind-operational-graph.
test-acceptance-kind-observation:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/observation.yaml

# Full operational-graph vertical + a LIVE browser acceptance: brings up operator +
# dashboard + Evidence Server + registry with reconciled CRs and ingested evidence,
# then drives the LIVE dashboard in Chromium via Playwright. Runs on CI's classic
# Docker image store and on a Docker Desktop workstation alike: images reach the
# node through tests/acceptance/kind/kindload, which narrows each export to the
# node's own platform instead of asking containerd to import platforms this host
# never pulled. See the doc comment of tests/acceptance/kind/kindload.
test-acceptance-kind-operational-graph:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/operational-graph.yaml

test-acceptance-kind-upgrade:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/upgrade-v4-v5.yaml

test-acceptance-kind-reconcile:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/reconcile.yaml

test-acceptance-kind-evidence:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/evidence.yaml

# The contract verdict as a DEPLOYMENT GATE: real Flux, real OCIRepository, the
# two Kustomizations exactly as integrations/kubernetes/docs/delivery-operations.md publishes
# them. Proves the promotion does not run while the contract is violated and does
# run once it is satisfied — the claim the docs make, on the surface that makes it.
test-acceptance-kind-gitops-flux:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/gitops-flux.yaml

# pacto export helm round trip: export, delete, install the export, export again.
test-acceptance-kind-export-helm:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/export-helm.yaml

# The starter catalog on a fresh install (#452): one helm install imports its
# canonical offerings, a platform offering of the same name is kept, a rerun
# changes nothing and an upgrade only proposes the newer catalog.
test-acceptance-kind-starter-catalog:
	bash tests/acceptance/kind/starter-catalog.sh

# Declarative kind scenarios (Lane N): tests/acceptance/kind/scenario runs a
# YAML file under tests/acceptance/kind/scenarios, with typed steps, bounded
# waits, a budget for the whole run, every failure naming the scenario, step,
# context and expectation, and a JSON report. Each runs beside the bash
# scenario it ports until that one is deleted.
SCENARIO_RUN = go run ./tests/acceptance/kind/scenario run

test-acceptance-kind-starter-catalog-yaml:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/starter-catalog.yaml

test-acceptance-kind-starter-catalog-recovery-yaml:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/starter-catalog-recovery.yaml

# Declarative, staged adoption (#632) on Argo CD: an Application delivered from
# an in-cluster Git host moves gate -> OCIOps -> revert through two annotations,
# each source switch behind a person's approval; an agent approves nothing, a
# control-plane Application and an app-of-apps child are refused, and with the
# promoter down the Application keeps its digest and reads paused.
test-acceptance-kind-adoption-argocd:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/adoption-argocd.yaml

# The same adoption on a Flux Kustomization from Git: Pacto creates the pointer
# OCIRepository verifying against the trusted root Secret, repoints the
# Kustomization, and removing the annotation returns it to its GitRepository.
test-acceptance-kind-adoption-flux:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/adoption-flux.yaml

# The same verdict on Argo CD's surface: the health customization the same page
# publishes, judged first offline against every contract status (the argocd CLI's
# own Lua sandbox, no cluster) and then inside a real Argo CD serving an
# Application from an OCI source. Both halves run the documented file itself,
# because a customization Argo does not recognise leaves the Application green.
test-acceptance-kind-gitops-argocd:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/gitops-argocd.yaml

# Runtime conformance with no Pacto CR: Argo CD deploys two workloads whose
# contracts were published with `pacto publish --image`; the operator links one
# by its running image digest and one by its pacto.trianalab.io/contract
# annotation and evaluates both with the finding codes a Pacto CR gets. A
# hand-written Pacto CR still wins, and a digest two services record links none.
test-acceptance-kind-linked-workloads:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/linked-workloads.yaml

# The Argo CD sync gate: the documented Pacto plugin sidecar on argocd-repo-server
# judges each render with `pacto impact --running` against the operator's signed
# target snapshot, with delivery absent. Clear syncs; blocked, mismatched and
# unverified renders fail, and only the installation can let unverified through.
test-acceptance-kind-gitops-argocd-sync:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/gitops-argocd-sync.yaml

# The Kargo promotion gate: the documented pacto-impact ClusterAnalysisTemplate
# verifies Freight after each promotion with `pacto impact --running`, against
# the operator's signed target snapshot with delivery absent. Clear Freight
# verifies; blocked Freight fails; unverified Freight fails unless the Stage sets
# allow-unverified; the opt-in targets: k8s reads the cluster through the
# documented reader role.
test-acceptance-kind-gitops-kargo:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/gitops-kargo.yaml

# A service's first Stage on a cluster with Argo CD and no Flux CRD: the
# promoter's registry watch (candidates.registry) verifies the signatures of a
# private Sigstore against the rule derived from delivery.publishers.registry,
# publishes only what it covers (never the unsigned version), and an Argo CD
# Application applies the promote and the rollback.
test-acceptance-kind-delivery-argocd:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-argocd.yaml

# Profile platform from an empty cluster: Flux arrives only through the Pacto
# release's platform.flux.install value (vendored upstream, first at upgradeFrom),
# manifests, Kustomize and Helm ship through it, helm upgrade moves Flux to the
# pinned version with the workloads untouched, the manifest inspector refuses a
# ClusterRoleBinding with a signed record, and turning the value off or
# uninstalling Pacto leaves Flux and the workloads running. flux-vendor-verify
# (network) first proves files/flux/ is the pinned upstream release.
test-acceptance-kind-delivery-idp-flux:
	$(MAKE) -C integrations/kubernetes flux-vendor-verify
	bash tests/acceptance/kind/delivery-idp-flux.sh

# The installation ladder under profile platform: services published with no
# environments[] get managed Stages on suspended Flux objects that a person's
# first approval unlocks, a Helm-owned workload and a namespace of another team
# are never taken, a confirmed preview rung gets a leaf Stage in a namespace
# Pacto creates once a person lets it, one service-wide raise lifts staging and
# preview with one approval, a temporary environment retires after it expires,
# a delete made while the promoter was down is reported once, and helm
# uninstall deletes only the namespace Pacto recorded creating, when asked.
test-acceptance-kind-delivery-environments:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-environments.yaml

# A platform map with two ladders that share dev and production: each service
# gets its Stages along the ladder the map assigns it, by its team or by default.
test-acceptance-kind-delivery-ladders:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-ladders.yaml

# The day-one budget: a first install asks a person for no configuration value,
# sees the running workloads as inferred services within one fleet refresh with
# no Pacto CR, takes registry as its one delivery value with no promoter running,
# and declares a service whose pacto.yaml has 2 lines through pacto ci --publish
# and a 15-line CI caller. tests/acceptance/budgetcheck holds the rule.
test-acceptance-kind-day-one:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/day-one.yaml

# The same journey through MCP only: an agent's ServiceAccount does every step
# a person types over the dashboard's /mcp, and the apiserver's audit log shows
# it wrote no cluster object.
test-acceptance-kind-day-one-agent:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/day-one-agent.yaml

# Delivery opt-in, gate-only under Kargo's CRDs, paused and helm uninstall.
test-acceptance-kind-delivery-lifecycle:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-lifecycle.yaml

# eBPF runtime conformance: the operator-managed node agent attaches to a real
# kernel, and every runtime contract field's documented verdict is reproduced
# against live workloads, including the contradictions only the kernel can see
# (endpoints ready but nothing listening, refused dependencies, undeclared peers)
# and the agent's own stale and failed states.
test-acceptance-kind-runtime-conformance:
	bash tests/acceptance/kind/runtime-conformance.sh

# Pacto delivery, phase 1: the opt-in promoter with the Pacto contract check,
# Flux, the Pacto operator and zot. Proves the vision's first-step list (a good
# version reaches prod alone, a broken one is rolled back once and never
# retried, a breaking change asks only the broken consumer's team, Unknown
# waits, two agents yield one winner, a person's rollback holds automation, a
# stale check never verifies a new version) plus the admission policies. Phase 2
# adds Mira and the node agent: an error ratio over the limit rolls back citing
# the Mira query, too little telemetry holds as Unknown, a regression after
# release rolls back exactly once and an undeclared call fails the claim gate.
# The recorder runs throughout, and phase 6 proves every operation has a signed
# record on its subjects, that record verify and cosign accept them, and that a
# changed or chain-breaking record stops the stream and freezes its Stage.
# Each leg is a declarative scenario on a cluster of its own
# (tests/acceptance/kind/scenarios/delivery-<leg>.yaml, the profile delivery):
# core (phase 1), health (2), publish (3, then ordering 5, appliers 8,
# vulnerabilities 10 and waves 11), identity (4, after 1), records (6, after 1
# and 3), ladder (7) and registrytags (9, after 1). CI runs one leg a shard over
# images built once (ci-e2e-kind-delivery); locally DELIVERY_LEGS names the legs
# to run, one after another (all of them by default).
DELIVERY_LEGS ?= core health publish identity records ladder registrytags
test-acceptance-kind-delivery:
	$(MAKE) $(addprefix test-acceptance-kind-delivery-,$(DELIVERY_LEGS))

test-acceptance-kind-delivery-core:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-core.yaml

test-acceptance-kind-delivery-health:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-health.yaml

test-acceptance-kind-delivery-publish:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-publish.yaml

test-acceptance-kind-delivery-identity:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-identity.yaml

test-acceptance-kind-delivery-records:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-records.yaml

test-acceptance-kind-delivery-ladder:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-ladder.yaml

test-acceptance-kind-delivery-registrytags:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-registrytags.yaml

# The Kubernetes delivery demo: the payments story (examples/story) on a real
# cluster, up, story, the dashboard journeys, B10, the agent beat, a second
# cluster applied by Argo CD (reach) and down. It checks every beat
# against examples/story and fails on drift. CI runs it nightly, on demand and
# on pull requests that change delivery (.github/workflows/delivery-demo.yml),
# one shard per job: DELIVERY_DEMO_SHARD=<shard> (SHARDS in the script).
test-acceptance-kind-delivery-demo:
	bash tests/acceptance/kind/delivery-demo.sh all

# The solo fit check (C.1 phase A0): the draft solo profile on a node capped
# to FIT_MEMORY and FIT_CPUS. .github/workflows/solo-fit.yml runs it, never a
# pull request.
test-acceptance-kind-solo-fit:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/solo-fit.yaml

# pacto bootstrap generic (C.1 phase C2): a signed recipe is planned without
# running, refused without a terminal, and on a confirmed run installs the
# solo profile and adopts its own settings.
test-acceptance-kind-bootstrap-generic:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/bootstrap-generic.yaml

# Graduating a solo installation (C.1 phase A2): the exported chart reinstalls
# on a second cluster with an empty diff, and switching production's adapter
# binding plans a data move for production only.
test-acceptance-kind-solo-graduate:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/solo-graduate.yaml

# The oracle recipe's public listener (W14): Traefik with the recipe's values,
# pebble in place of Let's Encrypt, the certificate issued over HTTP-01 past
# the HTTPS redirect, and no route answering data without sign-in.
test-acceptance-kind-solo-public-tls:
	$(SCENARIO_RUN) tests/acceptance/kind/scenarios/solo-public-tls.yaml

# KIND_VERSION is the one kind pin; the kind jobs in ci.yml and delivery-demo.yml
# install it through this target.
KIND_VERSION = v0.30.0
kind-install:
	bash release/scripts/retry.sh go install sigs.k8s.io/kind@$(KIND_VERSION)

# OCI leg: the public oci package tests, the registry conformance test (the
# probe, write-once tags and record reads on the job's zot and distribution
# services) + the staging release-publisher tests.
ci-oci:
	go test ./pkg/oci/...
	go test -tags registryconformance ./tests/registryconformance/... -count=1
	node --test release/orchestrator/*.test.mjs

# Integration test for the version command: runs the REAL `npm run release:version`
# in a throwaway clone with pending changesets and proves it emits a ready
# transaction detect.mjs acts on. Needs node_modules (the CI job runs npm ci).
ci-release-version:
	bash release/orchestrator/test-release-version.sh

# The guided tour's terminal transcripts (docs/examples/dashboard-demo.md). Generated
# rather than transcribed, so docs-check's drift gate holds them to what the CLI
# actually prints. Offline: it reads the committed demo fixture and nothing else.
gen-demo-transcripts:
	bash release/scripts/gen_demo_transcripts.sh

# The docs site's tokens and fonts, generated from the dashboard's tokens.css
# (visual direction A, section 5.1): docs/stylesheets/tokens.css plus the Plex
# files in docs/assets/fonts/. docs-generate runs it, so docs-check's zero-drift
# step catches a hand edit to either; the dashboard side checks the same with
# `gen-docs-tokens.mjs --check` in npm run lint. Needs the frontend's postcss.
docs-tokens: $(MERMAID_RUNTIME)
	cd pkg/dashboard/frontend && node scripts/gen-docs-tokens.mjs

# Regenerate every generated doc across the workspace. Core CLI reference first,
# then the demo transcripts, then every discovered integration's own generator
# (via its integration.yaml documentation.generateCommand) so a future
# integration is picked up with no change here, then llms-full.txt.
docs-generate: docs-tokens gen-cli-docs gen-agent-context gen-demo-transcripts
	@for m in integrations/*/integration.yaml; do \
		[ -f "$$m" ] || continue; \
		cmd=$$(python3 -c "import yaml,sys; d=yaml.safe_load(open('$$m')) or {}; print((d.get('documentation') or {}).get('generateCommand',''))"); \
		[ -n "$$cmd" ] && { echo "==> $$cmd"; eval "$$cmd"; }; \
	done
	@# Last: llms-full.txt reads the agent context and the generated pages.
	python3 release/scripts/gen_llms.py

# Preview the assembled site locally (the hook assembles integration docs at build time).
# Every mkdocs/mike entry point in this repository carries $(MERMAID_RUNTIME): the
# site draws its diagrams at build time and the hook fails closed without it, so a
# target that reaches mkdocs without the prerequisite is a clean-checkout failure.
docs-serve: $(MERMAID_RUNTIME)
	mkdocs serve

# The strict build on its own, against a throwaway dir: the post-merge validation
# net in .github/workflows/docs.yml. It exists so that workflow calls a target that
# owns the runtime prerequisite instead of invoking mkdocs directly — on a clean
# runner a direct `mkdocs build --strict` aborts in the Mermaid hook.
docs-build-strict: $(MERMAID_RUNTIME)
	mkdocs build --strict --site-dir "$$(mktemp -d)"

# Publish the versioned site with mike. The site version tracks Pacto CORE (from
# release/release-manifest.json). Integration docs carry their OWN version stamp in
# the generated compatibility table, so a Kubernetes-only release re-runs this with
# the SAME core version and regenerated integration docs: the version selector entry
# is unchanged, only the integration content + compatibility badge move.
#
# mike commits the built site to the gh-pages branch (under <version>/, updating the
# `latest` alias + versions.json) and pushes it. GitHub Pages must be configured to
# serve from that branch (Settings > Pages > "Deploy from a branch: gh-pages /root");
# mike creates gh-pages on first run. The WASM demo is included when built into
# docs/demo/ first (the deploy workflow folds it there; locally run `make docs-build`).
# Docs deploy is a release-transaction unit: release.yml passes the EXACT released core version via PACTO_DOCS_CORE_VERSION
# so the versioned snapshot never depends on "latest release" guessing. docs.yml
# redeploys docs-only fixes through the same target, passing the version
# release/scripts/docs_publish_gate.sh checked: the current release, which already
# holds `latest`. A k8s-only release keeps the same core version and refreshes the
# integration docs inside that snapshot. Only a release transaction adds a version
# or moves `latest` to a new one.
#
# mike runs mkdocs internally, so the release publisher needs the same pinned
# Mermaid runtime every other entry point stages. Expressing it here is what lets
# release.yml keep calling plain `make docs-deploy` on a clean runner: the
# prerequisite travels with the target instead of being re-implemented in the job.
#
# Two publishers can meet on gh-pages: a docs fix that merges while a release is
# running. mike never fetches before it pushes, so the loser is rejected as
# non-fast-forward. The recipe commits locally, pushes, and on rejection resets the
# local gh-pages to the fresh remote tip and rebuilds, up to three times.
docs-deploy: docs-generate $(MERMAID_RUNTIME)
	@ver=$${PACTO_DOCS_CORE_VERSION:-$$(python3 -c "import json;print(json.load(open('release/release-manifest.json'))['units']['core']['version'])")}; \
	for try in 1 2 3; do \
	  echo "==> mike deploy --update-aliases $$ver latest (release, try $$try)"; \
	  mike deploy --update-aliases "$$ver" latest && mike set-default latest || exit 1; \
	  git push origin gh-pages && exit 0; \
	  echo "==> gh-pages moved during the build; rebuilding on the new tip"; \
	  git fetch origin +refs/heads/gh-pages:refs/remotes/origin/gh-pages && \
	    git update-ref refs/heads/gh-pages refs/remotes/origin/gh-pages || exit 1; \
	done; exit 1

# Blocking Mermaid syntax gate: every fenced ```mermaid block in docs/ +
# integrations/ must render via mermaid-cli (mmdc). mkdocs --strict does NOT parse
# mermaid (pymdownx.superfences only wraps it for client-side render), so a broken
# diagram ships silently — this is the only gate that covers EVERY fence. What it
# cannot see is the site: test-browser-docs-site drives the built pages in a real
# browser, for a few of them. Syntax everywhere, behaviour where it matters.
mermaid-check:
	python3 release/scripts/check_mermaid.py

# Deterministic documentation quality gate: Markdown syntax (markdownlint), prose
# (Vale + the Pacto style), and structural budgets (words per page/section,
# heading depth). No model decides any of it, so the verdict is reproducible.
# Fast and dependency-light compared to docs-check, which is why it is also a
# standalone target: it is the one to run while editing a page. docs-check
# depends on it, so the gate holds either way. See docs_lint.py.
docs-lint:
	python3 release/scripts/docs_lint.py

# Full documentation gate: regenerate from scratch, prove zero drift and zero
# second-run diff, strict build, and validate every fenced contract / CR example /
# flag / chart / artifact coordinate against the real sources. Runs docs-lint and
# mermaid-check first so bad prose and a broken diagram fail the same gate. The
# strict build stages the pinned Mermaid runtime into the site, so it needs the
# frontend dependency installed. See docs_check.py + docs_lint.py + check_mermaid.py.
docs-check: docs-lint mermaid-check $(MERMAID_RUNTIME)
	python3 release/scripts/docs_check.py

# artifact-drift = one-publisher-per-artifact gate + apply-release-plan
# idempotency (re-applying the plan must not mutate any tracked release-state file).
artifact-drift:
	@echo "==> one-publisher-per-artifact gate..."
	go test ./tests/release/...
	@echo "==> apply-release-plan idempotency..."
	node release/scripts/build-release-plan.mjs
	node release/scripts/apply-release-plan.mjs
	@git diff --quiet -- release/release-manifest.json release/release-plan.json \
		integrations/kubernetes/go.mod integrations/kubernetes/go.sum \
		integrations/kubernetes/integration.yaml \
		integrations/kubernetes/charts/pacto-operator/Chart.yaml \
		integrations/kubernetes/charts/pacto-operator/values.yaml \
		integrations/kubernetes/charts/pacto-operator/README.md \
		docs/examples/dashboard-demo.md \
		integrations/kubernetes/docs/installation.md \
		tests/acceptance/kind/fixtures/gitops/argocd-repo-server-pacto-patch.yaml \
		tests/acceptance/kind/fixtures/gitops/argocd-presync-pacto-impact.yaml \
		|| { echo "artifact drift: apply-release-plan is not idempotent (re-run mutated tracked files)"; exit 1; }
	@echo "    artifact-drift: OK"

# Staging release dry-run — the real release simulation: builds the real artifacts
# and pushes them to a disposable local registry via the SAME shared adapters
# production uses, proving digest idempotency, fail-closed immutability + resume.
# No production coordinate. This is the single staging evidence path.
release-dry-run:
	bash release/orchestrator/dry-run.sh

# External-consumer proof for the Kubernetes integration Go module: a throwaway
# module `go get`s github.com/trianalab/pacto/integrations/kubernetes/v7@v7.0.0 and
# builds it with GOWORK=off and no replace, proving the /v7 semantic-import path is
# valid Go and consumable by outside users. Local staging tags only, no publish.
# Also invoked by release/orchestrator/dry-run.sh after the core verify-standalone.
verify-k8s-standalone:
	bash release/orchestrator/verify-k8s-standalone.sh

# internal/runtimewatch/ebpf is excluded the way the operator excludes its /cmd:
# it loads a program into the kernel, so it is covered by `make test-ebpf` (a
# privileged container) and the kind e2e shards, not by unit tests.
# COVER_PKGS is the package set behind the 100% gate; `make coverage` reuses it.
# The gate is exact: scripts/ci/cover-exact.sh fails on any statement in the
# profile that never ran, so a rounded "total: 100.0%" no longer hides one.
COVER_LIST = go list ./... | grep -v /tests/ | grep -v /testutil | grep -v /cmd/gendocs | grep -v /cmd/genbundle | grep -v /cmd/genexternalcatalog | grep -v /cmd/gencatalogpack | grep -v /examples/ | grep -v /internal/runtimewatch/ebpf
COVER_PKGS = $$($(COVER_LIST))

# ENGINE_SHARD splits ci-engine over three CI runners (the ci-engine matrix in
# ci.yml). `app` runs internal/app's unit tests alone: one package and the
# longest by far (about 15 minutes under -race while its tests ran serially). `rest` runs every
# other package plus the remaining legs. Profiles are per package (no -coverpkg),
# so each shard with no uncovered statement is the same gate as the whole run.
# Unset runs everything, as on a laptop.
# The per-package timeout leaves room above the slowest package under -race
# (internal/cli, which runs whole commands), so a loaded runner does not fail it.
ENGINE_SHARD ?=
ifneq ($(filter-out app examples rest,$(ENGINE_SHARD)),)
$(error ENGINE_SHARD=$(ENGINE_SHARD): want app, examples, rest or unset)
endif
ENGINE_PKGS = $$($(COVER_LIST)$(if $(filter app,$(ENGINE_SHARD)), | grep '/internal/app$$')$(if $(filter rest,$(ENGINE_SHARD)), | grep -v '/internal/app$$')$(AFFECTED_FILTER))

# GO_AFFECTED narrows the unit, race and coverage run to the packages a pull
# request affects (tests/ciselect, ci.yml's changes job: the reverse closure of
# the change over `go list -deps`). Unset or empty runs every package, as on a
# laptop, on main and on the schedule. The gate holds on what runs: every
# statement of every measured package covered, whichever subset that is.
AFFECTED_FILTER = $(if $(GO_AFFECTED), | grep -Fx $(foreach p,$(GO_AFFECTED),-e $(p)))

ci-test:
	@echo "==> Running unit tests with race detector and coverage..."
	@pkgs="$(ENGINE_PKGS)"; \
	if [ -z "$$pkgs" ]; then echo "    no affected package in this shard: unit tests skipped"; exit 0; fi; \
	go test -race -timeout 40m $$pkgs -coverprofile=coverage.out || exit 1; \
	bash scripts/ci/cover-exact.sh coverage.out
ifeq ($(ENGINE_SHARD),)
	@$(MAKE) ci-examples
endif

# The example tests and the demo contracts: the examples shard of ci-engine on CI (their -race run outgrew the rest
# shard's hour beside its coverage run, run 52626242670), part of ci-test on a laptop.
ci-examples:
	@echo "==> Running example tests (no coverage gate)..."
# The demo package's 465 tests share process globals, so they run serially in one process: under -race that passed
# go test's 40 minutes on every CI run. It runs as three processes of a third of its tests each (go-test-parts.sh).
	@go test -race -timeout 40m $$(go list ./examples/... | grep -vx github.com/trianalab/pacto/v5/examples/demo)
	@bash scripts/ci/go-test-parts.sh ./examples/demo 3 40m -race
	@echo "==> Validating demo contracts (offline, full validator over the closure)..."
	@$(MAKE) -C examples/demo validate

# NPM_CI is the frontend install every CI leg uses, with npm's own fetch retries
# (the npm side of what release/scripts/retry.sh does for Go).
NPM_CI = npm ci --ignore-scripts --prefer-offline --fetch-retries=5 --fetch-retry-factor=2 --fetch-retry-mintimeout=20000 --fetch-retry-maxtimeout=120000

# VITEST_RELATED (ci.yml's changes job) runs only the unit tests related to the
# changed frontend sources (`vitest related`); "none" runs none, unset or empty
# runs them all.
VITEST_RUN = $(if $(VITEST_RELATED),$(if $(filter none,$(VITEST_RELATED)),echo "no frontend source changed: unit tests skipped",npx vitest related --run --passWithNoTests $(VITEST_RELATED)),npm test)

# The facts ratchets (the allowlist count and every lane's figure debt) read the sources from disk, so `vitest related`
# never selects them for a view change: they run on every ci-ui, whatever VITEST_RELATED holds.
FACTS_RATCHETS = src/app/facts.arch.test.ts src/app/data/facts.figures.test.ts

ci-ui:
	@echo "==> Running frontend lint & tests..."
	cd pkg/dashboard/frontend && $(NPM_CI) && npm run lint && $(VITEST_RUN) && npx vitest run $(FACTS_RATCHETS)

ci-fmt:
	@echo "==> Checking formatting..."
	@test -z "$$(gofmt -l .)" || (echo "gofmt found unformatted files:" && gofmt -l . && exit 1)

ci-vet:
	@echo "==> Running go vet..."
	go vet ./...

ci-cyclo:
	@echo "==> Checking cyclomatic complexity..."
	bash release/scripts/retry.sh go install github.com/fzipp/gocyclo/cmd/gocyclo@v0.6.0
	gocyclo -over 15 $$(find . -name '*.go' ! -path './vendor/*' ! -path './integrations/*' ! -path './tests/*' ! -name 'zz_generated*.go' ! -path './release/*')

ci-lint:
	@echo "==> Running linter..."
	golangci-lint run

# Architecture-health leg (ADVISORY — never blocks). Deterministic Repowise
# analysis: zero-LLM (`repowise init --no-prose`, no API key). Posts change-risk +
# code-health to the PR check summary in CI ($GITHUB_STEP_SUMMARY), stdout locally.
# Deliberately NOT part of the blocking `ci` aggregate above: metric hard-gates are
# noisy (a large but legitimate refactor scores "high"), so this informs review
# rather than gating. .github/workflows/repowise.yml just runs this target.
ci-arch:
	@echo "==> Running Repowise architecture-health analysis (advisory, zero-LLM)..."
	pip install --quiet "repowise==$(REPOWISE_VERSION)"
	repowise init --no-prose
	@tmp=$$(mktemp -d); \
	repowise risk "origin/$${GITHUB_BASE_REF:-main}..HEAD" --format json > $$tmp/risk.json 2>/dev/null || echo '{}' > $$tmp/risk.json; \
	repowise health --format json > $$tmp/health.json 2>/dev/null || echo '{}' > $$tmp/health.json; \
	python3 release/scripts/repowise_summary.py $$tmp/risk.json $$tmp/health.json >> "$${GITHUB_STEP_SUMMARY:-/dev/stdout}"; \
	rm -rf $$tmp

ci-docs:
	@echo "==> Checking CLI docs are up to date..."
	@$(MAKE) gen-cli-docs
	@git diff --exit-code docs/cli-reference.md docs/refusal-reference.md integrations/kubernetes/charts/pacto-operator/templates/delivery/_refusal-messages.tpl || (echo "CLI docs are out of date. Run 'make gen-cli-docs' and commit." && exit 1)
	@$(MAKE) gen-agent-context
	@$(MAKE) gen-llms
	@git diff --exit-code docs/llms.txt docs/llms-full.txt || (echo "docs/llms.txt or docs/llms-full.txt is out of date. Run 'make gen-llms' and commit." && exit 1)

# Rebuild the committed dashboard UI from frontend source. Single source of truth
# for the build incantation — reused by ci-ui-drift and the ui-rebuild workflow.
ui-build:
	@echo "==> Building dashboard UI..."
	cd pkg/dashboard/frontend && $(NPM_CI) && npm run build

ci-ui-drift: ui-build
	@echo "==> Checking committed dashboard UI build is up to date..."
	@git diff --exit-code pkg/dashboard/ui/ || (echo "Committed pkg/dashboard/ui/ is out of date. Run 'make ui-build' and commit." && exit 1)
	@# a rebuilt chunk the commit left out is untracked, which git diff never shows: the bundle then names a file it lacks
	@test -z "$$(git status --porcelain --untracked-files=all pkg/dashboard/ui/)" || (git status --porcelain --untracked-files=all pkg/dashboard/ui/ | head -5; echo "pkg/dashboard/ui/ has files the commit lacks. Run 'make ui-build' and commit them (git add pkg/dashboard/ui)." && exit 1)

# ── Bundle generation targets ────────────────────────────────────────
# Both generated contract artifacts come from ./cmd/genbundle, which reads the
# live Huma operation registrations and the live config struct — the same source
# the TypeScript SDK and `check-dashboard-sdk-drift` use, so the contract we
# publish cannot drift from what the server actually serves.
#
# This used to infer the OpenAPI spec from Go source with pacto-plugin-openapi-infer.
# Inference could not see the Product/Fleet API registrations: it found 18 paths
# where the server serves 32, so we published a contract describing half the surface
# with nothing to catch it. Read the registrations, do not guess at them.

gen-openapi:
	@echo "==> Generating OpenAPI spec..."
	@mkdir -p $(BUNDLE_DIR)/interfaces
	go run ./cmd/genbundle dashboard-openapi > $(BUNDLE_DIR)/interfaces/openapi.json

gen-config-schema:
	@echo "==> Generating configuration JSON schema..."
	@mkdir -p $(BUNDLE_DIR)/configuration
	go run ./cmd/genbundle config-schema > $(BUNDLE_DIR)/configuration/schema.json

gen-sbom:
	@echo "==> Generating SBOM with syft..."
	@mkdir -p $(BUNDLE_DIR)/sbom
	syft dir:. -o spdx-json > $(BUNDLE_DIR)/sbom/sbom.spdx.json

gen-bundle: gen-openapi gen-config-schema gen-sbom
	@echo "==> Bundle artifacts generated in $(BUNDLE_DIR)/"
