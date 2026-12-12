#!/usr/bin/env node
// Deterministic release-plan generator. Reads the Changesets-managed release-unit
// versions (release/units/*/package.json) + integration manifests and emits a
// machine-readable release plan: Go module tags, image tags, chart version/
// appVersion, compatibility, the release-state go.mod pin (no replace), and the
// deterministic publish ORDER that keeps every published module resolvable.
//
// Pure + deterministic: running it twice produces a byte-identical plan.
import { readFileSync, writeFileSync, readdirSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { stable, sha256Stable, manifestSha as manifestShaOf } from '../orchestrator/canonical.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const unitsDir = join(root, 'release', 'units');

// Go's import-compatibility rule binds a module's version to its path: a path
// ending `/vN` carries only vN.y.z, and an unsuffixed path only v0 and v1. So
// pathMajor is the ONLY major a coordinate can publish — 1 when unsuffixed.
const pathMajorOf = (coordinate) => Number(coordinate.match(/\/v(\d+)$/)?.[1] ?? 1);

// A major bump advances the unit version; it does NOT rename the module path,
// which is a separate and deliberate first step of a major release (every import
// in the tree moves with it). Emitting the plan regardless produced coordinates
// that cannot exist — `github.com/trianalab/pacto/v3` at `v4.0.0` is not a
// version whose artifact is merely missing, it is a require go refuses to parse:
//
//	go.mod:79:2: require github.com/trianalab/pacto/v3: version "v4.0.0" invalid:
//	should be v3, not v4
//
// and apply-release-plan.mjs wrote exactly that into the operator's go.mod. Refuse
// to emit the plan instead. The release stops here, before the Version PR exists,
// with the missing step named — rather than mid-transaction with tags pushed.
function assertVersionFitsPath(what, coordinate, version, pathFix) {
  const pathMajor = pathMajorOf(coordinate);
  const verMajor = Number(String(version).replace(/^v/, '').split('.')[0]);
  const fits = pathMajor >= 2 ? verMajor === pathMajor : verMajor <= 1;
  if (fits) return;
  const carries = pathMajor >= 2 ? `v${pathMajor}.y.z` : 'v0.y.z and v1.y.z';
  throw new Error(
    `release plan refuses to emit: ${what} would publish ${coordinate} at v${String(version).replace(/^v/, '')}, ` +
    `but that module path carries only ${carries}.\n` +
    `A major bump does not rename the module path. Rename it to ` +
    `${coordinate.replace(/\/v\d+$/, '')}/v${verMajor} first — the import path, every importer, ` +
    `${pathFix} — then land the major changeset. See release/README.md.`,
  );
}

function readUnits() {
  const out = {};
  for (const id of readdirSync(unitsDir).sort()) {
    const pj = JSON.parse(readFileSync(join(unitsDir, id, 'package.json'), 'utf8'));
    out[pj.pacto.releaseUnit] = { version: pj.version, kind: pj.pacto.kind, coordinate: pj.pacto.coordinate };
  }
  return out;
}

function buildPlan(u) {
  const core = u['core'].version;             // e.g. 2.7.0
  const k8s = u['k8s-module'].version;        // e.g. 4.7.0
  // The core Go module path carries its major (github.com/trianalab/pacto/vN).
  // The published core version must therefore be on that major. Until the first
  // vN release is published, the unit version still reads the last-published
  // vN-1 (changesets bumps it to vN.0.0 at release time), so derive the pin +
  // compatibility from the PATH major, not the un-bumped unit version — this
  // keeps the go.work dev build + apply-release-plan on a valid vN and lands
  // exactly on vN.0.0 when the major changeset applies.
  const pathMajor = pathMajorOf(u['core'].coordinate);
  const coreMajor = Number(core.split('.')[0]);
  const pinVersion = pathMajor > coreMajor ? `v${pathMajor}.0.0` : `v${core}`;
  const compatMajor = Math.max(pathMajor, coreMajor);
  assertVersionFitsPath('the core group', u['core'].coordinate, pinVersion,
    'the /vN suffix in this coordinate, and go.work\'s replace');
  // The Kubernetes Go module path carries its OWN major (.../integrations/
  // kubernetes/vN). A Go module tag must live on the module path's major, so the
  // nested-module tag has to track the PATH major, not the un-bumped unit version
  // — exactly like core's pin above. Until the major changeset applies, the unit
  // version still reads the last-published vN-1 (4.7.0), so derive the tag
  // baseline from the path major so a /v5 module never gets a v4 tag; it lands on
  // the real v5.x when the major changeset bumps the unit. The image, chart and
  // docs stay on the unit version (they are OCI/doc versions, not Go modules).
  const k8sPathMajor = pathMajorOf(u['k8s-module'].coordinate);
  const k8sMajor = Number(k8s.split('.')[0]);
  const k8sModuleVersion = k8sPathMajor > k8sMajor ? `${k8sPathMajor}.0.0` : k8s;
  const k8sModuleTag = `integrations/kubernetes/v${k8sModuleVersion}`;
  assertVersionFitsPath('the kubernetes group', u['k8s-module'].coordinate, k8sModuleVersion,
    'the directory suffix in the module tag, and the operator\'s own module line');
  // Fixed groups: core line and k8s line move as a unit.
  const plan = {
    schema: 'pacto-release-plan/v1',
    groups: {
      core: {
        version: core,
        tags: [`v${core}`],                                   // root module tag
        artifacts: [
          { unit: 'core', kind: 'go-module', coordinate: u['core'].coordinate, tag: `v${core}` },
          { unit: 'cli', kind: 'binaries', release: `v${core}` },
          { unit: 'dashboard-image', kind: 'oci-image', coordinate: u['dashboard-image'].coordinate, tag: core },
          // Dashboard CONTRACT BUNDLE (pactos/pacto-dashboard) — the OCI-distributed
          // pacto contract for the dashboard service, published by .github/workflows/
          // pacto.yml. Distinct coordinate from the dashboard IMAGE above; owned here
          // so the one-publisher gate covers it and its version tracks the core line.
          { unit: 'dashboard-contract-bundle', kind: 'oci-image', coordinate: u['dashboard-contract-bundle'].coordinate, tag: core },
          // Demo OCI contract bundles (examples/demo/bundles) publish as a single
          // owned namespace. The per-bundle tags are the contract versions; this
          // unit tag tracks the core line so ownership + version move together. The
          // maintainer publishes to the production coordinate; the PR proof pushes
          // to a staging registry (release/scripts/publish-demo-bundles.sh).
          { unit: 'demo-bundles', kind: 'oci-image', coordinate: u['demo-bundles'].coordinate, tag: core },
          // The Compose demo artifact (tests/acceptance/scenario projected into a run
          // directory, pushed as one OCI layer). It is the ONLY way a stranger gets the
          // demo without cloning, so it ships on the core line like everything else the
          // core version promises. Not byte-deterministic — oras stamps its own layer —
          // so publish-oci-unit.sh adopts it by revision+version annotation, not digest.
          { unit: 'demo-compose', kind: 'oci-image', coordinate: u['demo-compose'].coordinate, tag: core },
          // The default external catalog (pkg/externalcatalog/default/catalog.yaml),
          // published at the digest every binary of this core version embeds and
          // signed keyless, so a fleet can prove the copy it classifies with.
          { unit: 'external-catalog', kind: 'oci-image', coordinate: u['external-catalog'].coordinate, tag: core },
          // The starter catalog pack (catalog/starter, built by cmd/gencatalogpack):
          // the pack at the core version, each entry at its own immutable version,
          // all signed keyless. Its job needs no kubernetes publisher, so a
          // core-only release publishes it too.
          { unit: 'starter-catalog', kind: 'oci-image', coordinate: u['starter-catalog'].coordinate, tag: core },
        ],
      },
      kubernetes: {
        version: k8s,
        tags: [k8sModuleTag],                                 // nested-module tag (path-major)
        // Release state: the integration go.mod pins the published core, NO replace.
        goModPin: { module: u['core'].coordinate, version: pinVersion },
        // Fail-closed: apply-release-plan asserts no replace directive survives into
        // release state (it never strips one — a stray replace is a mistake to surface,
        // not silently rewrite). Dev builds resolve via go.work, so none should exist.
        assertNoReplace: true,
        artifacts: [
          { unit: 'k8s-module', kind: 'go-module', coordinate: u['k8s-module'].coordinate, tag: k8sModuleTag },
          { unit: 'operator-image', kind: 'oci-image', coordinate: u['operator-image'].coordinate, tag: k8s },
          { unit: 'operator-chart', kind: 'helm-chart', coordinate: u['operator-chart'].coordinate, chartVersion: k8s, appVersion: k8s, defaultImageTag: k8s },
          // The opt-in delivery promoter: its own image, installed by the operator
          // chart (delivery.enabled) and versioned with it.
          { unit: 'delivery-image', kind: 'oci-image', coordinate: u['delivery-image'].coordinate, tag: k8s },
          // The contract bundles of the components this group ships (pactos/pacto-operator,
          // pacto-promoter, pacto-evidence), at the version that runs: the operator applies
          // a Pacto for each of its own components pointing here (self-observation, #632).
          { unit: 'operator-contract-bundle', kind: 'oci-image', coordinate: u['operator-contract-bundle'].coordinate, tag: k8s },
          { unit: 'promoter-contract-bundle', kind: 'oci-image', coordinate: u['promoter-contract-bundle'].coordinate, tag: k8s },
          { unit: 'evidence-contract-bundle', kind: 'oci-image', coordinate: u['evidence-contract-bundle'].coordinate, tag: k8s },
          { unit: 'k8s-docs', kind: 'docs', version: k8s },
        ],
        compatibility: { pactoCore: `>=${compatMajor}.0.0` },
      },
    },
    // Deterministic publish order: core module FIRST (so the k8s module's pin
    // resolves), then k8s group. Every step leaves published modules resolvable.
    publishOrder: [
      'core:go-module', 'core:dashboard-image', 'core:dashboard-contract-bundle',
      'core:external-catalog', 'core:starter-catalog', 'core:cli', 'core:demo-bundles', 'core:demo-compose',
      'kubernetes:go-mod-pin', 'kubernetes:go-module', 'kubernetes:operator-image',
      'kubernetes:operator-chart', 'kubernetes:delivery-image', 'kubernetes:contract-bundles',
      'kubernetes:docs',
    ],
  };
  return plan;
}

// buildTransaction — the release-ready plan.
// It is the ONLY source of release intent: publishing keys off `ready` +
// `changedUnits`, never off a file diff. `changedUnits` is every unit whose
// new version (from the just-bumped release/units) differs from the previous
// version recorded in the on-disk release-manifest.json — so a feature merge
// that bumps nothing yields an empty, not-ready transaction and publishes
// nothing. Fully deterministic: no clock, no randomness.
function readPrevVersions() {
  const p = join(root, 'release', 'release-manifest.json');
  if (!existsSync(p)) return {};
  const m = JSON.parse(readFileSync(p, 'utf8'));
  const out = {};
  for (const [unit, v] of Object.entries(m.units || {})) out[unit] = v.version;
  return out;
}

function buildTransaction(plan, units, prev) {
  const newVersions = {};
  const expectedTags = {};
  const expectedCoordinates = {};
  const unitGroup = {};
  for (const [groupName, g] of Object.entries(plan.groups)) {
    for (const a of g.artifacts) {
      newVersions[a.unit] = String(g.version);
      expectedTags[a.unit] = a.tag ?? a.release ?? a.chartVersion ??
        (a.version != null ? String(a.version) : String(g.version));
      expectedCoordinates[a.unit] = a.coordinate ?? units[a.unit]?.coordinate ?? null;
      unitGroup[a.unit] = groupName;
    }
  }
  // A unit is changed iff its version moved (or it is brand new).
  const changedUnits = Object.keys(newVersions)
    .filter((u) => prev[u] !== newVersions[u])
    .sort();
  const changedGroups = [...new Set(changedUnits.map((u) => unitGroup[u]))].sort();
  const previousVersions = {};
  for (const u of Object.keys(newVersions)) previousVersions[u] = prev[u] ?? null;

  const sha16 = (obj) => sha256Stable(obj).slice(0, 16);
  const manifestSha = manifestShaOf(newVersions);
  const transactionId = changedUnits.length
    ? sha16({ changedUnits, newVersions, previousVersions }) : '';

  const units_ = {};
  for (const u of changedUnits) units_[u] = { status: 'pending' };

  return stable({
    schema: 'pacto-release-transaction/v1',
    ready: changedUnits.length > 0,
    transactionId,
    sourceSha: '',                 // filled at release time = GITHUB_SHA
    manifestSha,
    changedGroups,
    changedUnits,
    previousVersions,
    newVersions,
    expectedTags,
    expectedCoordinates,
    dependencyOrder: plan.publishOrder,
    units: units_,
  });
}

const units = readUnits();
const plan = buildPlan(units);
const outPath = join(root, 'release', 'release-plan.json');
writeFileSync(outPath, JSON.stringify(stable(plan), null, 2) + '\n');
console.log(`wrote ${outPath} (core v${plan.groups.core.version}, kubernetes v${plan.groups.kubernetes.version})`);

// The transaction is written only with --transaction (the release:version path),
// so standalone plan / artifact-drift / dry-run runs never clobber it.
if (process.argv.includes('--transaction')) {
  const txn = buildTransaction(plan, units, readPrevVersions());
  const txnPath = join(root, 'release', 'release-transaction.json');
  writeFileSync(txnPath, JSON.stringify(txn, null, 2) + '\n');
  console.log(`wrote ${txnPath} (ready=${txn.ready}, changedUnits=[${txn.changedUnits.join(',')}])`);
}
