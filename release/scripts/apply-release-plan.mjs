#!/usr/bin/env node
// apply-release-plan.mjs — consume release/release-plan.json and MUTATE the working
// tree into release state, idempotently, then validate every mutated field.
//
// Every edit is keyed to a GENERIC pattern (a version regex, not the old value),
// so re-running produces a byte-identical tree: run twice -> the second `git diff`
// is empty. It also emits release/release-manifest.json (every release unit ->
// {version, coordinate, tag, artifactKind}).
import { readFileSync, writeFileSync, readdirSync, existsSync, mkdtempSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { stable } from '../orchestrator/canonical.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const R = (...p) => join(root, ...p);
const plan = JSON.parse(readFileSync(R('release', 'release-plan.json'), 'utf8'));

// ---- values from the plan (single source of truth) ----
const core = plan.groups.core;
const k8s = plan.groups.kubernetes;
const chart = k8s.artifacts.find((a) => a.unit === 'operator-chart');
const opImage = k8s.artifacts.find((a) => a.unit === 'operator-image');
const dlImage = k8s.artifacts.find((a) => a.unit === 'delivery-image');
const chartVersion = chart.chartVersion;      // e.g. 4.7.0
const appVersion = chart.appVersion;          // e.g. 4.7.0
const imageTag = chart.defaultImageTag;       // e.g. 4.7.0
const opImageCoord = opImage.coordinate;      // ghcr.io/.../pacto-controller
const compat = k8s.compatibility.pactoCore;   // e.g. >=2.0.0
const pin = k8s.goModPin;                      // { module, version:"v2.7.0" }
const assertNoReplace = k8s.assertNoReplace;   // release state must carry no replace

// Matches a semver core, optionally with a prerelease suffix.
const SEMVER = String.raw`\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?`;
const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

const changed = [];
function edit(relPath, fn) {
  const p = R(relPath);
  const before = readFileSync(p, 'utf8');
  const after = fn(before);
  if (after !== before) { writeFileSync(p, after); changed.push(relPath); }
  return after;
}
function assert(cond, msg) {
  if (!cond) { console.error(`apply-release-plan: FAIL — ${msg}`); process.exit(1); }
}

// ---- 1. integration go.mod: pin published core; fail closed on any replace ----
// assertNoReplace declares the release-state invariant: a replace directive must
// NOT survive into a published go.mod. This is enforcement, not removal — a stray
// replace is a mistake to surface loudly, never something to silently rewrite.
//
// The pin has to name a version that CAN exist. Go's import-compat rule ties the
// halves together — a `/vN` path carries only vN.y.z, an unsuffixed path only
// v0/v1 — so `.../v3` at `v4.0.0` is not a require whose module is missing, it is
// one go refuses to parse. A major core bump produced exactly that, because the
// version advances and the module path does not; renaming the path is a separate,
// deliberate step. build-release-plan.mjs now refuses to emit such a plan, so this
// is unreachable through the release path and guards the hand-edited one.
const majorOf = (v) => Number(/^v(\d+)\./.exec(v)?.[1] ?? NaN);
const pathMajor = Number(/\/v(\d+)$/.exec(pin.module)?.[1] ?? 1);
assert(pathMajor >= 2 ? majorOf(pin.version) === pathMajor : majorOf(pin.version) <= 1,
  `release plan pins ${pin.module} at ${pin.version}, which that module path cannot carry ` +
  `(a /v${pathMajor} path requires v${pathMajor}.y.z). Rename the module path to ` +
  `/v${majorOf(pin.version)} before pinning this version — writing the require anyway ` +
  'produces a go.mod go cannot parse.');
{
  const rel = 'integrations/kubernetes/go.mod';
  const after = edit(rel, (s) =>
    s.replace(new RegExp(`${esc(pin.module)} v${SEMVER}`), `${pin.module} ${pin.version}`));
  assert(after.includes(`${pin.module} ${pin.version}`),
    `${rel}: core require not pinned to ${pin.version}`);
  if (assertNoReplace) {
    assert(!/^\s*replace(\s|\()/m.test(after),
      `${rel}: a replace directive is present — release state must have none`);
  }
}

// ---- 1a. go.work: keep the versioned replace in lockstep with the pinned core ----
// The workspace resolves the not-yet-published core via a version-pinned replace
// (`<module> vX.Y.Z => .`). When the core version bumps, this pin MUST move with the
// go.mod require, or the workspace tries to fetch the unpublished new version and
// `go mod download` fails ("unknown revision"). Unlike the go.mod, a go.work replace
// is legitimate (it is the dev/CI workspace, never a published module).
{
  const rel = 'go.work';
  const after = edit(rel, (s) =>
    s.replace(new RegExp(`(replace ${esc(pin.module)} )v${SEMVER}( => \\.)`),
      `$1${pin.version}$2`));
  assert(after.includes(`replace ${pin.module} ${pin.version} => .`),
    `${rel}: versioned core replace not pinned to ${pin.version}`);
}

// ---- 2. chart Chart.yaml: version, appVersion, artifacthub images ----
// The operator chart also installs the opt-in delivery promoter (delivery.enabled),
// whose image tag defaults to the same appVersion, so moving appVersion here points
// both at the images the same release publishes.
{
  // Artifact Hub lists the delivery image beside the controller: one chart ships both.
  const rel = 'integrations/kubernetes/charts/pacto-operator/Chart.yaml';
  const after = edit(rel, (s) => {
    s = s.replace(/^version:.*$/m, `version: ${chart.chartVersion}`);
    s = s.replace(/^appVersion:.*$/m, `appVersion: "${chart.appVersion}"`);
    // Artifact Hub image annotation: add once, then keep its tag in sync.
    if (!s.includes('artifacthub.io/images')) {
      if (!s.endsWith('\n')) s += '\n';
      if (!/^annotations:/m.test(s)) s += 'annotations:\n';
      s += `  artifacthub.io/images: |\n    - name: pacto-controller\n` +
           `      image: ${opImageCoord}:${chart.appVersion}\n`;
    }
    s = s.replace(new RegExp(`(${esc(opImageCoord)}:)v?${SEMVER}`), `$1${chart.appVersion}`);
    s = s.replace(new RegExp(`(${esc(dlImage.coordinate)}:)v?${SEMVER}`), `$1${chart.appVersion}`);
    return s;
  });
  assert(new RegExp(`^version: ${esc(chart.chartVersion)}$`, 'm').test(after), `${rel}: version != ${chart.chartVersion}`);
  assert(new RegExp(`^appVersion: "${esc(chart.appVersion)}"$`, 'm').test(after), `${rel}: appVersion != ${chart.appVersion}`);
  assert(after.includes(`${opImageCoord}:${chart.appVersion}`), `${rel}: artifacthub image tag != ${chart.appVersion}`);
  assert(after.includes(`${dlImage.coordinate}:${chart.appVersion}`), `${rel}: artifacthub delivery image tag != ${chart.appVersion}`);
}
// image.tag intentionally NOT pinned in values.yaml: the chart deployment defaults
// the tag to .Chart.AppVersion, so pinning it here would only create helm-docs drift.

// ---- 4. artifacthub-repo.yml consistency (repo metadata carries no version) ----
{
  const rel = 'integrations/kubernetes/artifacthub-repo.yml';
  assert(existsSync(R(rel)) && /repositoryID:/.test(readFileSync(R(rel), 'utf8')),
    `${rel}: missing or lacks repositoryID`);
}

// ---- 5. integration.yaml compatibility (pactoCore) ----
{
  const rel = 'integrations/kubernetes/integration.yaml';
  const after = edit(rel, (s) => s.replace(/(pactoCore:\s*)"[^"]*"/, `$1"${compat}"`));
  assert(after.includes(`pactoCore: "${compat}"`), `${rel}: pactoCore != ${compat}`);
}

// ---- 6. generated install examples: chart README badges + --version pin ----
{
  const rel = 'integrations/kubernetes/charts/pacto-operator/README.md';
  const after = edit(rel, (s) => {
    s = s.replace(new RegExp(`(--version )v?${SEMVER}`, 'g'), `$1${chartVersion}`);
    // helm-docs badges: alt text + shields.io URL, chart version and appVersion.
    s = s.replace(new RegExp(`(?<!App)Version: ${SEMVER}`, 'g'), `Version: ${chartVersion}`);
    s = s.replace(new RegExp(`(?<!App)Version-${SEMVER}-informational`, 'g'), `Version-${chartVersion}-informational`);
    s = s.replace(new RegExp(`AppVersion: ${SEMVER}`, 'g'), `AppVersion: ${appVersion}`);
    s = s.replace(new RegExp(`AppVersion-${SEMVER}-informational`, 'g'), `AppVersion-${appVersion}-informational`);
    return s;
  });
  assert(after.includes(`--version ${chartVersion}`), `${rel}: install snippet not pinned to ${chartVersion}`);
}

// ---- 6b. core docs: the image coordinates a reader copy-pastes ----
// Same failure the chart README's `--version` pin already had, on the other side
// of the repo: a tag written by hand goes stale at the next release and ships a
// command that resolves to nothing. Keyed to the coordinate rather than the old
// tag, so re-running is a no-op. This list is not the guarantee — docs_check (h)
// holds EVERY page to the published tag, so a doc pinning a coordinate this list
// has never heard of fails the gate instead of rotting.
{
  const images = Object.values(plan.groups)
    .flatMap((g) => g.artifacts)
    .filter((a) => a.kind === 'oci-image' && a.coordinate);
  const pages = [
    'docs/examples/dashboard-demo.md',
    // A transcript of the operator's own startup log, which names the dashboard
    // image it deploys. Sample output ages exactly like a command does.
    'integrations/kubernetes/docs/installation.md',
    // The Argo CD sync gate fixtures, published verbatim on the GitOps page.
    'tests/acceptance/kind/fixtures/gitops/argocd-repo-server-pacto-patch.yaml',
    'tests/acceptance/kind/fixtures/gitops/argocd-presync-pacto-impact.yaml',
    // The Kargo ClusterAnalysisTemplate, a YAML fixture published through --8<--;
    // docs_check (h) scans only *.md, so TestKargoTemplatePinsTheReleasedImage guards it.
    'tests/acceptance/kind/fixtures/gitops/kargo-cluster-analysis-template.yaml',
  ];
  for (const rel of pages) {
    const after = edit(rel, (s) => {
      for (const a of images) {
        s = s.replace(new RegExp(`(${esc(a.coordinate)}:)v?${SEMVER}`, 'g'), `$1${a.tag}`);
      }
      return s;
    });
    for (const a of images) {
      for (const [found] of after.matchAll(new RegExp(`${esc(a.coordinate)}:v?${SEMVER}`, 'g'))) {
        assert(found === `${a.coordinate}:${a.tag}`, `${rel}: ${found} != ${a.coordinate}:${a.tag}`);
      }
    }
  }
}

// ---- 6c. the GitLab template installs the core release of its own commit ----
// The GitHub Action reads release/units/pacto-core/package.json at run time; a
// GitLab remote include reads only its own file, so the version is written
// into it. Before section 8: the template is part of the root module.
{
  const rel = 'integrations/gitlab/pacto.yml';
  const after = edit(rel, (s) => s.replace(new RegExp(`(PACTO_VERSION: )"${SEMVER}"`), `$1"${core.version}"`));
  assert(after.includes(`PACTO_VERSION: "${core.version}"`), `${rel}: PACTO_VERSION != ${core.version}`);
}

// ---- 6d. pacto ci init pins the newest published release ----
// A development build's caller names internal/ci PublishedTag; the release
// that writes it holds action.yml, so the note it prints before then goes.
{
  const rel = 'internal/ci/caller.go';
  const cli = core.artifacts.find((a) => a.unit === 'cli');
  const tag = cli.release ?? cli.tag ?? `v${core.version}`;
  const after = edit(rel, (s) => s
    .replace(new RegExp(`(PublishedTag\\s*= )"v${SEMVER}"`), `$1"${tag}"`)
    .replace(/(publishedTagHasAction\s*= )(true|false)/, '$1true'));
  assert(after.includes(`"${tag}"`) && /publishedTagHasAction\s*= true/.test(after), `${rel}: PublishedTag != ${tag}`);
}

// ---- 7. release-manifest.json: every unit -> {version, coordinate, tag, artifactKind} ----
{
  const unitsDir = R('release', 'units');
  const unitCoord = {};
  for (const id of readdirSync(unitsDir)) {
    const pj = JSON.parse(readFileSync(join(unitsDir, id, 'package.json'), 'utf8'));
    unitCoord[pj.pacto.releaseUnit] = pj.pacto.coordinate;
  }
  const units = {};
  for (const g of Object.values(plan.groups)) {
    for (const a of g.artifacts) {
      const tag = a.tag ?? a.release ?? a.chartVersion ?? (a.version != null ? String(a.version) : String(g.version));
      units[a.unit] = {
        version: g.version,
        coordinate: a.coordinate ?? unitCoord[a.unit] ?? null,
        tag,
        artifactKind: a.kind,
      };
    }
  }
  const manifest = stable({ schema: 'pacto-release-manifest/v1', units });
  const rel = 'release/release-manifest.json';
  const text = JSON.stringify(manifest, null, 2) + '\n';
  const p = R(rel);
  if (!existsSync(p) || readFileSync(p, 'utf8') !== text) { writeFileSync(p, text); changed.push(rel); }
}

// ---- 8. integration go.sum: carry checksums for the core version we just pinned ----
// LAST on purpose. See the staging note below: the hash is computed from this working
// tree, so every section that writes a file inside the ROOT module has to have run.
//
// The operator is consumed STANDALONE — go.work's replace does not travel with it — so
// its committed go.sum must hold the checksums for the exact core version the require
// in section 1 names. Bumping the require without the sums leaves a module that cannot
// be built with the default `-mod=readonly`: `go build ./...` fails with "missing go.sum
// entry" for every pacto/v3 package. That is not hypothetical. Between 2026-09-07 and
// 2026-09-11 the require said v3.3.0 then v3.3.1 while the sums still said v3.2.7, and it
// shipped that way in the published integrations/kubernetes/v5.4.0 tag, because this
// script moved the pin and nothing moved the sums.
//
// Nothing downstream noticed: the operator Dockerfile, verify-standalone.sh and
// verify-k8s-standalone.sh all run with GOFLAGS=-mod=mod and GONOSUMDB for
// github.com/trianalab/*, which tells go to WRITE whatever entries are missing and skip the
// checksum database. Held by TestOperatorGoSumCoversThePinnedCoreVersion, which reads the
// two committed files and compares them with no flags in the way.
//
// The version being pinned is normally NOT published yet — this runs while generating the
// Version PR, before the tag exists — so the checksums cannot be fetched. They do not need
// to be: a go.sum hash is derived from module CONTENT, so we stage the content locally,
// point git at this repository through a PROCESS-SCOPED config (never the user's global),
// and let `go mod download` compute the same hash the proxy will later serve.
//
// The content to stage is this WORKING TREE, not HEAD. HEAD is the commit the Version PR
// branches from; the release tags the commit the Version PR creates, and everything
// between the two is written by `changeset version`, build-release-plan.mjs and the
// sections above -- CHANGELOGs, unit package.json versions, the consumed changeset,
// go.work, the release manifests, the image coordinates in docs/. All of those live in the
// root module, so hashing HEAD mints a hash for a tree that will never be published.
// v3.3.2 shipped that way: go.sum carried the hash of the pre-bump commit and every
// `go build` in integrations/kubernetes failed with a checksum MISMATCH -- a security
// error, and a worse failure than the missing entry this section exists to prevent.
//
// The published module still wins when it exists, so a backfill (pinning an
// already-published version from an unrelated tree) reads the real hash instead of
// minting one. The staging commit is the fallback, taken only when the proxy genuinely
// does not have this version.
//
// Skipped entirely when the entry is already present, which is every run between releases —
// including ci.mk's artifact-drift idempotency check, which re-runs this script and demands
// a byte-identical tree. Deterministic input, deterministic hash, so the re-run is a no-op.
// Section 1 has already proved the pin names a version this module path can carry, so the
// coordinate resolved below is one the proxy can actually be asked about.
//
// Also skipped between a module-path rename and the major changeset that follows it. The
// path already says /vN, so the plan pins vN.0.0, but the core unit still reads vN-1:
// nothing at vN.0.0 is released from this tree, and the commit that will be is the Version
// PR's, whose CHANGELOGs and unit versions change the hash. Minting the entry here would
// then freeze it, because a present entry is never recomputed, and ship the v3.3.2
// mismatch. go.work's replace resolves the pin in the meantime; the Version PR, where the
// unit reaches vN, stages the entry from the tree it releases. The same rule exempts
// TestOperatorGoSumCoversThePinnedCoreVersion.
const renamePending = majorOf(`v${core.version}`) < pathMajor;
{
  const rel = 'integrations/kubernetes/go.sum';
  const before = readFileSync(R(rel), 'utf8');
  if (!renamePending && !before.includes(`${pin.module} ${pin.version} h1:`)) {
    const opDir = R('integrations', 'kubernetes');
    // Section 1 already pinned the require, so go.mod is at its final state here.
    // `-mod=mod` below licenses go to rewrite it; nothing about resolving one
    // already-required module should, so treat any rewrite as a bug rather than
    // letting go quietly restate the operator's requirements mid-release.
    const goModBefore = readFileSync(R('integrations', 'kubernetes', 'go.mod'), 'utf8');
    const run = (cmd, args, opts = {}) =>
      execFileSync(cmd, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'], ...opts });
    // A throwaway module cache per attempt: a hash must come from the source this run
    // resolved, never from whatever a previous run happened to leave behind.
    const download = (extra) => run('go', ['mod', 'download', pin.module], {
      cwd: opDir,
      env: {
        ...process.env,
        GOWORK: 'off', GOFLAGS: '-mod=mod',
        GOMODCACHE: mkdtempSync(join(tmpdir(), 'aprp-mod-')),
        ...extra,
      },
    });

    let published = true;
    try {
      // Authoritative path: the real proxy with the checksum database ON. Anything
      // inherited that would bypass either is cleared, so a published version can only
      // produce the hash the rest of the world will verify against.
      download({ GOPRIVATE: '', GONOPROXY: '', GONOSUMDB: '', GONOSUMCHECK: '' });
    } catch {
      published = false;
    }
    if (!published) {
      const gitConfig = join(mkdtempSync(join(tmpdir(), 'aprp-git-')), 'config');
      writeFileSync(gitConfig,
        `[url "file://${root}"]\n\tinsteadOf = https://github.com/trianalab/pacto\n`);
      // The worktree as a commit object, through a TEMPORARY index so the real one is
      // untouched. Fixed identity and dates keep the object -- and so the whole run --
      // reproducible for the artifact-drift re-run. go builds the zip from the tagged
      // TREE, so the commit's parent and metadata never reach the hash.
      const stagingCommit = () => {
        const env = { ...process.env, GIT_INDEX_FILE: join(mkdtempSync(join(tmpdir(), 'aprp-idx-')), 'index') };
        run('git', ['-C', root, 'read-tree', 'HEAD'], { env });
        run('git', ['-C', root, 'add', '-A'], { env });
        const tree = run('git', ['-C', root, 'write-tree'], { env }).trim();
        return run('git', ['-C', root, 'commit-tree', tree, '-p', 'HEAD', '-m', 'release staging'], {
          env: {
            ...env,
            GIT_AUTHOR_NAME: 'pacto-release', GIT_AUTHOR_EMAIL: 'release@pacto.invalid',
            GIT_COMMITTER_NAME: 'pacto-release', GIT_COMMITTER_EMAIL: 'release@pacto.invalid',
            GIT_AUTHOR_DATE: '1970-01-01T00:00:00Z', GIT_COMMITTER_DATE: '1970-01-01T00:00:00Z',
          },
        }).trim();
      };
      // Unpublished, so the tag should not exist. If one does, it is the source of truth
      // for its own version — resolve through it rather than clobbering it.
      const staged = run('git', ['-C', root, 'tag', '-l', pin.version]).trim() !== '';
      try {
        if (!staged) run('git', ['-C', root, 'tag', pin.version, stagingCommit()]);
        download({
          GIT_CONFIG_GLOBAL: gitConfig, GIT_CONFIG_SYSTEM: '/dev/null',
          GOPRIVATE: 'github.com/trianalab/*', GONOSUMDB: 'github.com/trianalab/*',
        });
      } finally {
        if (!staged) { try { run('git', ['-C', root, 'tag', '-d', pin.version]); } catch { /* best effort */ } }
      }
    }
    assert(readFileSync(R('integrations', 'kubernetes', 'go.mod'), 'utf8') === goModBefore,
      'integrations/kubernetes/go.mod: rewritten by `go mod download`; only its go.sum may move here');
    const after = readFileSync(R(rel), 'utf8');
    assert(after.includes(`${pin.module} ${pin.version} h1:`),
      `${rel}: no checksum for ${pin.module} ${pin.version} after go mod download`);
    assert(after.includes(`${pin.module} ${pin.version}/go.mod h1:`),
      `${rel}: no go.mod checksum for ${pin.module} ${pin.version} after go mod download`);
    // go rewrote the file on disk; record it the same way edit() would.
    if (after !== before) changed.push(rel);
  }
}

console.log(
  `apply-release-plan: core v${core.version}, kubernetes v${k8s.version} — ` +
  (changed.length ? `updated ${changed.length} file(s):\n  ${changed.join('\n  ')}` : 'no changes (already at release state)'));
