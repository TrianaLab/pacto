import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative, posix } from 'node:path';
import { parse } from 'svelte/compiler';
import { PENDING_REDRAW, isLegacyFile } from './pendingRedraw.ts';
import { COHESION_ALLOWLIST } from './cohesionAllowlist.ts';

/**
 * Architecture guard (ADR-6): the generated OpenAPI SDK is
 * the ONLY way the dashboard talks to the backend. This test fails if new code
 * bypasses it - a raw fetch of a backend route, or a hand-built `/api/...` URL -
 * outside the single transport seam and the facade. It keeps the wire contract
 * from drifting back into scattered handwritten clients.
 *
 * Allowed exceptions, by design:
 *  - lib/transport.ts   the single fetch seam behind the generated client;
 *  - lib/api.ts         the facade, which passes typed operation paths to the
 *                       generated client (type-checked against the contract, not
 *                       URL construction);
 *  - lib/generated/**   the generated SDK itself.
 *
 * The remaining item-9 invariants are enforced at COMPILE time in api.typetest.ts
 * (svelte-check, threshold error), which is stronger than a regex and is what
 * TypeScript can verify directly: facade request types derive from the generated
 * operations, no facade method returns `Promise<unknown>`, and product entity detail
 * leaves the facade as NarrowedEntityDetail. This file covers the structural
 * invariants TypeScript cannot: where raw fetch and backend paths may appear, that
 * the static fixtures are request-semantic, and that no hand-written wire DTO mirror
 * has returned.
 */

const SRC = join(process.cwd(), 'src'); // vitest runs from the frontend package root

const FETCH_ALLOW = ['lib/transport.ts'];
const API_PATH_ALLOW = ['lib/transport.ts', 'lib/api.ts'];

function sourceFiles(dir: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === 'generated' || entry.name === 'node_modules') continue;
      out.push(...sourceFiles(full));
      continue;
    }
    if (!/\.(ts|svelte)$/.test(entry.name)) continue;
    // Test and compile-time-test files legitimately reference paths/fetch mocks.
    if (/\.(test|typetest)\.ts$/.test(entry.name)) continue;
    out.push(full);
  }
  return out;
}

const files = sourceFiles(SRC).map((f) => ({ rel: relative(SRC, f), body: readFileSync(f, 'utf8') }));
// The ported dashboard (#600): the approved mockup's stylesheet and markup, copied verbatim. The design-system rules of the
// Svelte views below do not judge it; the mockup's own detector suite (e2e-mockup/) and app/frame.test.ts do.
const PORT = /^app\//;

describe('frontend backend-access architecture', () => {
  it('scans a non-trivial set of source files', () => {
    expect(files.length).toBeGreaterThan(20);
  });

  // RAW_NETWORK flags common raw network-capability usage: bare `fetch(`, the global
  // fetch qualified or optional-chained (`window.fetch(`, `globalThis.fetch(`,
  // `self.fetch(`, `window?.fetch(`), and the other raw-HTTP capabilities
  // (`new XMLHttpRequest`/`EventSource`/`WebSocket`, `.sendBeacon(`). It is a
  // best-effort defense-in-depth text scan: a dynamic alias (`const f = fetch`) or a
  // bracket-access spelling (`globalThis['fetch']`) can still evade a text scan, so a
  // lint-level no-restricted rule is the durable enforcement (a noted follow-up). It
  // deliberately does NOT match the word "fetch" in prose or a `fetch:` property.
  const RAW_NETWORK =
    /(?<![.\w])fetch\s*\(|\b(?:globalThis|window|self)\s*\??\.\s*fetch\s*\(|new\s+(?:XMLHttpRequest|EventSource|WebSocket)\b|\.sendBeacon\s*\(/;
  // BACKEND_PATH flags a hand-built backend route literal. `/health` and `/metrics`
  // are anchored to a full path segment (a trailing char that is neither a word char
  // nor a hyphen) so a client route or asset like `/metrics-overview`, `/health-report`
  // or `/metricsIcon` is NOT a false positive in a fleet health/metrics dashboard.
  const BACKEND_PATH = /['"`]\/(?:api\/|(?:health|metrics)(?![\w-]))/;

  it('performs raw backend network access only in the transport seam', () => {
    const offenders = files
      .filter((f) => !FETCH_ALLOW.includes(f.rel))
      .filter((f) => RAW_NETWORK.test(f.body))
      .map((f) => f.rel);
    expect(offenders, `raw network access outside the transport seam: ${offenders.join(', ')}`).toEqual([]);
  });

  it('references a backend path only in the facade and transport', () => {
    const offenders = files
      .filter((f) => !API_PATH_ALLOW.includes(f.rel))
      .filter((f) => BACKEND_PATH.test(f.body))
      .map((f) => f.rel);
    expect(offenders, `hand-built backend URL outside the generated-SDK facade: ${offenders.join(', ')}`).toEqual([]);
  });

  it('the guard patterns catch common raw-access spellings without lookalike false positives', () => {
    // Self-test the regexes so a future weakening (or an over-broad tweak) is caught.
    for (const bad of [
      'fetch("/x")', 'window.fetch(u)', 'globalThis.fetch(u)', 'self.fetch(u)',
      'window?.fetch(u)', 'new XMLHttpRequest()', 'new WebSocket(u)', 'new EventSource(u)', 'navigator.sendBeacon(u)',
    ]) {
      expect(RAW_NETWORK.test(bad), `RAW_NETWORK should flag: ${bad}`).toBe(true);
    }
    for (const ok of ['// a failed fetch never', 'fetch: fetchAll', 'const refetch = () => {}', 'obj.prefetch(x)']) {
      expect(RAW_NETWORK.test(ok), `RAW_NETWORK must not flag: ${ok}`).toBe(false);
    }
    for (const bad of ["'/api/services'", "'/health'", "`/metrics`", "'/health/x'"]) {
      expect(BACKEND_PATH.test(bad), `BACKEND_PATH should flag: ${bad}`).toBe(true);
    }
    for (const ok of ["'/metrics-overview'", "'/health-report'", "'/metricsIcon.svg'", "'/apiary'"]) {
      expect(BACKEND_PATH.test(ok), `BACKEND_PATH must not flag lookalike: ${ok}`).toBe(false);
    }
  });

  it('matches static fixtures by request semantics, not by raw pathname', () => {
    const transport = readFileSync(join(SRC, 'lib/transport.ts'), 'utf8');
    // A request-semantic model: fixtures carry method + path + normalized query (+
    // body), and the matcher compares those - never a raw-URL/pathname table lookup.
    expect(transport, 'StaticRoute must carry an HTTP method').toMatch(/interface StaticRoute[\s\S]*method:/);
    expect(transport, 'StaticRoute must carry a path').toMatch(/interface StaticRoute[\s\S]*path:/);
    expect(transport, 'the matcher must compare the request method').toMatch(/r\.method/);
    // The old pathname-only lookup ("pathname in data.routes") must not return.
    expect(transport, 'static matching must not be pathname-only').not.toMatch(/\bin\s+data\.routes\b/);
    expect(transport).not.toMatch(/data\.routes\[/);
  });

  it('keeps no hand-written wire DTO mirror (the generated schema is the only wire truth)', () => {
    // ADR-6 reversed the hand-maintained productTypes.ts mirror + in-Go structural
    // drift parser. Neither may return: the generated SDK is the single wire truth.
    const files = readdirSync(join(SRC, 'lib'));
    expect(files, 'a hand-written wire DTO mirror (productTypes.ts) must not exist').not.toContain('productTypes.ts');
    expect(files).not.toContain('productTypes.typetest.ts');
  });
});

/**
 * Product visual-coherence guard. The complaint that started this work was that the
 * app "feels like several generations of Pacto UI stitched together", and the most
 * literal instance of that was one control -- a `<details>` disclosure -- carrying five
 * unrelated designs across five product screens: an accent-coloured link, quiet grey,
 * an inherited default, a hand-rolled caret, and one whose `display: flex` summary had
 * silently lost its native marker and so read as a dead label.
 *
 * Legacy `pacto doc` surfaces (src/sections/**) are deliberately out of scope: that host
 * is not Fleet-capable and keeps its own presentation.
 */
describe('product visual coherence', () => {
  const PRODUCT_DISCLOSURE = files.filter(
    (f) => /\.svelte$/.test(f.rel) && !f.rel.startsWith('sections/') && !PORT.test(f.rel) && f.body.includes('<details'),
  );

  it('scans the product disclosures', () => {
    expect(PRODUCT_DISCLOSURE.length).toBeGreaterThanOrEqual(4);
  });

  it('opens every product disclosure with the one shared control', () => {
    const offenders = PRODUCT_DISCLOSURE.filter(
      (f) => !/<details[^>]*class="[^"]*\bdisclosure\b/.test(f.body)
        || !f.body.includes('class="disclosure-caret"'),
    ).map((f) => f.rel);
    expect(
      offenders,
      `product <details> must use the shared .disclosure class and .disclosure-caret: ${offenders.join(', ')}`,
    ).toEqual([]);
  });

  it('defines the shared disclosure exactly once, in the shared stylesheet', () => {
    const css = readFileSync(join(SRC, 'styles/components.css'), 'utf8');
    expect(css).toMatch(/\.disclosure\s*>\s*summary\s*\{/);
    // A summary laid out with flex loses ::marker, which is how the caret earns its keep.
    expect(css).toMatch(/\.disclosure-caret\b/);
  });
});

/**
 * Visualization-system guard.
 *
 * The redesign audit RETIRED four chart types from the product because each answered a
 * question the data cannot support: a readiness donut (a part-of-whole reading of scores
 * that are not parts of a whole), a heatmap and a treemap (dense colour with no textual
 * equivalent), and a priority quadrant (a synthetic two-axis score nobody can trace back
 * to a finding; since deleted). The others still exist, and legitimately so, on the legacy
 * non-Fleet `pacto doc` surfaces, which keep their own presentation and are out of scope.
 *
 * What must not happen is their quiet return to the product. This guard names the product
 * surfaces explicitly, so adding a Fleet view puts it under the rule automatically, and a
 * decision to bring one of these back has to be made out loud by editing this list.
 */
describe('product visualization system', () => {
  const isProduct = (rel: string) =>
    /^views\/Fleet[^/]*\.svelte$/.test(rel) || rel.startsWith('views/entity/') || rel.startsWith('components/viz/');
  const PRODUCT = files.filter((f) => isProduct(f.rel));

  // The primitives the product is allowed to draw with. Each is bounded, textual and
  // accessible by construction; see components/viz/viz.test.ts for their contracts.
  // #597 grew the set out loud: ColumnChart (columns, stacked columns, the column
  // sparkline) and LineChart (the coverage lines, the line sparkline) draw marks only,
  // hatch every unknown and give every bucket a keyboard tooltip, and each card that
  // hosts one also prints every number in its table view. RangeDots draws lead time as a
  // dot at p50 and a line to p90 on one log axis, with an unjoined row hatched "unknown".
  // RateGrid brings a heatmap back, and only because it fixes what retired the old one
  // ("dense colour with no textual equivalent"): every cell is a table cell with its
  // count, denominator and percent in words, the card's table view prints every number,
  // and colour is an ordinal ramp of 4 bins plus a distinct real-zero cell and the hatch.
  const ALLOWED_VIZ = ['ColumnChart.svelte', 'DistributionBar.svelte', 'HorizontalBars.svelte', 'LineChart.svelte', 'PostureBars.svelte', 'RangeDots.svelte', 'RateGrid.svelte'];
  // Retired: a shape whose meaning the product data cannot honestly support.
  const RETIRED = /\b(ReadinessDonut|ReadinessHeatmap|TreemapChart)\b|conic-gradient|stroke-dasharray/;

  it('scans the product surfaces', () => {
    expect(PRODUCT.length).toBeGreaterThanOrEqual(10);
  });

  it('draws with the shared primitives only, and never with a retired chart type', () => {
    const offenders = PRODUCT.filter((f) => RETIRED.test(f.body)).map((f) => f.rel);
    expect(
      offenders,
      `retired chart type (donut/heatmap/treemap/quadrant) back on a product surface: ${offenders.join(', ')}`,
    ).toEqual([]);
  });

  // SPEC 12, G4: the marks are SVG and every word is HTML placed from the same scale.
  it('puts no <text> in a viz primitive', () => {
    const viz = PRODUCT.filter((f) => f.rel.startsWith('components/viz/') && f.rel.endsWith('.svelte'));
    expect(viz.length).toBeGreaterThan(0);
    for (const f of viz) expect(f.body, f.rel).not.toMatch(/<text\b/);
  });

  it('keeps the primitive set closed, so a new chart type is a decision and not an accident', () => {
    const present = readdirSync(join(SRC, 'components/viz')).filter((f) => f.endsWith('.svelte'));
    expect(present.sort()).toEqual(ALLOWED_VIZ.slice().sort());
  });

  // Illustrations: one answer drawn beside the table that carries it in full. Not chart
  // primitives, so not in ALLOWED_VIZ; their dash is the non-colour channel (unknown is
  // dashed, a broken edge flows), not a retired chart shape.
  const ILLUSTRATIONS = ['components/figure/ImpactFigure.svelte'];

  it('keeps every illustration beside the table that carries its answer in full', () => {
    for (const rel of ILLUSTRATIONS) {
      expect(files.some((f) => f.rel === rel), `${rel} is listed but missing`).toBe(true);
      const name = rel.split('/').pop()!;
      const hosts = files.filter((f) => f.rel.endsWith('.svelte') && f.body.includes(`/${name}'`));
      expect(hosts.length, `${name} is drawn nowhere`).toBeGreaterThan(0);
      for (const h of hosts) {
        expect(h.body, `${h.rel} draws ${name} without its table`).toContain('data-testid="changes-consumers"');
      }
    }
  });

  it('still allows the legacy non-Fleet host its own charts', () => {
    // Proof the guard is scoped, not vacuous: the retired components DO still exist and
    // are still used somewhere, just never on a product surface.
    const legacy = files.filter((f) => !isProduct(f.rel) && RETIRED.test(f.body)).map((f) => f.rel);
    expect(legacy.length, 'the guard would be vacuous if nothing used these anywhere').toBeGreaterThan(0);
  });
});

/**
 * Design-system guards.
 *
 * Three defects motivated these, and each was invisible to a green test suite because
 * every one of them is a CSS declaration that silently does nothing:
 *
 *  1. A component reached for `--text-md`, `--radius-md` or `--c-accent-border` before
 *     any of them was declared. An undefined custom property makes the whole
 *     declaration invalid at computed-value time, so `font-size: var(--text-md)`
 *     did not fall back to something close -- it INHERITED, and a section title that
 *     was trying to be one size ended up whatever its parent happened to be.
 *  2. Components picked a size by HTML tag, so the same visual role rendered at two
 *     sizes depending on whether it was nested, and the fix-ups were hard-coded
 *     `font-size` overrides on `h2`/`h3` selectors -- a second, private type scale.
 *  3. Definitions lived in a `data-tip`, a CSS `::after` fed by `attr()`. It is
 *     mouse-only: a `<th>` or a `<span>` takes no focus, and the shared rule removes
 *     the tooltip entirely under `@media (hover: none)`.
 *
 * SCOPE, stated explicitly because the token rule would otherwise produce false
 * positives: only GLOBAL design tokens are checked -- the families declared in
 * styles/tokens.css and listed in GLOBAL_TOKEN_FAMILIES below. A component-local
 * custom property (`--tone-c`, set by a tone class and read by the element it colours)
 * belongs to its component, is not part of the shared vocabulary, and is not checked.
 * A file that declares a token itself is likewise never flagged for using it.
 *
 * This is a source scan over files on disk, not a runtime sanitizer: it parses
 * declarations and `var()` references out of stylesheets and component `<style>`
 * blocks. Requirement 20's e2e/typography.spec.ts is the other half -- it measures
 * COMPUTED styles in a real browser, which is the only place "these two look the same"
 * can actually be proven.
 */
describe('product design system', () => {
  const STYLES = join(SRC, 'styles');
  const globalCss = readdirSync(STYLES)
    .filter((f) => f.endsWith('.css'))
    .map((f) => readFileSync(join(STYLES, f), 'utf8'))
    .join('\n');

  const declarations = (css: string) => new Set(css.match(/--[a-zA-Z0-9-]+(?=\s*:)/g) ?? []);
  const references = (css: string) =>
    new Set([...css.matchAll(/var\(\s*(--[a-zA-Z0-9-]+)/g)].map((m) => m[1]));

  const DECLARED = declarations(globalCss);
  // The shared vocabulary, by family. Anything outside these prefixes is a
  // component-local variable and out of scope by design.
  const GLOBAL_TOKEN_FAMILIES = [
    '--text-', '--font-', '--line-', '--sp-', '--radius-', '--c-', '--shadow-',
    '--role-', '--touch-', '--transition-', '--chart-', '--container-', '--navbar-',
    // Motion is four families, not the two the ramp is named after: without '--dur-'
    // and '--ease-' a typo'd var(--dur-2s) would be treated as component-owned and
    // never checked, which is exactly how a motion value gets re-invented.
    '--dur-', '--ease-', '--motion-', '--stagger-',
    // Figures (SPEC 3.1).
    '--fig-',
  ];
  const isGlobalToken = (t: string) => GLOBAL_TOKEN_FAMILIES.some((p) => t.startsWith(p));

  // Every source file that can carry CSS: components, views and the stylesheets
  // themselves (a token family that references a token from another family is the same
  // bug one level up).
  const STYLED = [
    ...files.filter((f) => f.rel.endsWith('.svelte') && !PORT.test(f.rel)),
    ...readdirSync(STYLES).filter((f) => f.endsWith('.css'))
      .map((f) => ({ rel: `styles/${f}`, body: readFileSync(join(STYLES, f), 'utf8') })),
  ];

  it('declares a real token vocabulary', () => {
    expect(DECLARED.size).toBeGreaterThan(50);
    // The three that were missing, named so a regression is unambiguous.
    for (const t of ['--text-md', '--radius-md', '--c-accent-border']) {
      expect(DECLARED.has(t), `${t} must be declared`).toBe(true);
    }
  });

  it('references no undeclared global design token', () => {
    const offenders: string[] = [];
    for (const f of STYLED) {
      const local = declarations(f.body);
      for (const t of references(f.body)) {
        if (isGlobalToken(t) && !DECLARED.has(t) && !local.has(t)) offenders.push(`${f.rel}: ${t}`);
      }
    }
    expect(offenders, `undeclared global design token:\n  ${offenders.join('\n  ')}`).toEqual([]);
  });

  it('declares no global design token that nothing reads', () => {
    // A token nothing references is a value a reader would trust and nobody renders.
    const read = new Set(STYLED.flatMap((f) => [...references(f.body)]));
    const code = files.filter((f) => !f.rel.endsWith('.svelte')).map((f) => f.body).join('\n');
    const unread = [...DECLARED].filter((t) => isGlobalToken(t) && !read.has(t) && !code.includes(`'${t}'`));
    expect(unread, `global design tokens nothing reads:\n  ${unread.join('\n  ')}`).toEqual([]);
  });

  it('scopes the token rule to the shared vocabulary, not to component-local variables', () => {
    // Proof the rule is scoped rather than vacuous or over-broad: `--tone-c` is a real
    // component-local variable in the tree, is NOT globally declared, and must not be
    // flagged; a made-up token in a global family must be.
    expect(DECLARED.has('--tone-c'), 'the fixture assumes --tone-c is component-local').toBe(false);
    expect(isGlobalToken('--tone-c')).toBe(false);
    expect(isGlobalToken('--text-enormous')).toBe(true);
    expect(DECLARED.has('--text-enormous')).toBe(false);
    const usesLocal = files.filter((f) => references(f.body).has('--tone-c'));
    expect(usesLocal.length, 'the scope carve-out would be vacuous if nothing used a local var').toBeGreaterThan(0);
  });

  /**
   * Requirement 8: a component picks a ROLE, not a size. The typography roles are the
   * whole vocabulary, and a heading's LEVEL (its place in the outline) must not decide
   * how big it looks -- that coupling is what put a section title above the page title
   * it sat under.
   */
  const ROLE_CLASSES = [...globalCss.matchAll(/^\.(t-[a-z0-9-]+)\s*[,{]/gm)].map((m) => m[1]);
  const PRODUCT_SURFACES = files.filter((f) => f.rel.endsWith('.svelte')).filter((f) =>
    /^views\/(Fleet[^/]*|ChangeAnalysisView|GraphView)\.svelte$/.test(f.rel)
    || f.rel.startsWith('views/entity/')
    || /^components\/(PageHeader|PreviewSection|OperationalSummary|HelpTip|EntityIdentity|Breadcrumbs|ServiceList|ExternalSystems)\.svelte$/.test(f.rel)
    || f.rel.startsWith('components/viz/'));

  it('scans the product surfaces', () => {
    expect(PRODUCT_SURFACES.length).toBeGreaterThanOrEqual(15);
    expect(STYLED.length).toBeGreaterThan(30);
  });

  it('declares the nine typography roles once, in the shared stylesheet', () => {
    expect([...new Set(ROLE_CLASSES)].sort()).toEqual([
      't-body', 't-body-2', 't-code', 't-label', 't-meta', 't-metric',
      't-page-title', 't-section-title', 't-subsection-title',
    ]);
  });

  it('uses only declared role classes on product surfaces', () => {
    const known = new Set(ROLE_CLASSES);
    const offenders: string[] = [];
    for (const f of PRODUCT_SURFACES) {
      for (const m of f.body.matchAll(/\bt-[a-z0-9-]+\b/g)) {
        if (!known.has(m[0])) offenders.push(`${f.rel}: ${m[0]}`);
      }
    }
    expect(offenders, `unknown typography role class:\n  ${offenders.join('\n  ')}`).toEqual([]);
  });

  it('sets no font-size on a heading selector, so visual role stays independent of level', () => {
    // `h2 { font-size: ... }` inside a component is the private type scale returning.
    // base.css maps each level to its default role once; a component that wants a
    // different look asks for a different ROLE class.
    const HEADING_SIZE = /(^|[\s,{}])h[1-6]\b[^{}]*\{[^{}]*font-size\s*:/m;
    const offenders = PRODUCT_SURFACES
      .filter((f) => HEADING_SIZE.test(f.body))
      .map((f) => f.rel);
    expect(offenders, `hard-coded heading font-size on a product surface: ${offenders.join(', ')}`).toEqual([]);
    // Non-vacuous: the pattern really does match the shape it is looking for.
    expect(HEADING_SIZE.test('.gv-drawer-head h2 { margin: 0; font-size: var(--text-md); }')).toBe(true);
    expect(HEADING_SIZE.test('.rr-head h2 { margin: 0; }')).toBe(false);
  });

  /**
   * Requirement 22: ONE shared visible page-title grammar, in ONE place.
   *
   * Found by the browser acceptance, not by reading source: the Operational graph and
   * Change analysis workspaces named themselves with a bare `<h1>`. base.css paints an
   * h1 at the page-title role, so both LOOKED right -- and both sat outside every check
   * that reasons about roles, which is how they were the only two canonical routes with
   * no measurable page title at all.
   *
   * A role class on each private h1 fixed the size and left the grammar duplicated, so
   * the rule is now the stronger one: a product page does not write a page title, it
   * asks PageHeader for one. That is also what makes the eyebrow, the status badge, the
   * count and the `document.title` mirror arrive with it instead of per page.
   */
  it('takes every product page title from the one shared header', () => {
    const offenders = PRODUCT_SURFACES
      .filter((f) => f.rel !== 'components/PageHeader.svelte' && /<h1\b/.test(f.body))
      .map((f) => f.rel);
    expect(offenders, `a product page declaring its own page title:\n  ${offenders.join('\n  ')}`).toEqual([]);

    const header = readFileSync(join(SRC, 'components/PageHeader.svelte'), 'utf8');
    expect(header, 'the shared header must carry the page-title role').toMatch(/<h1\b[^>]*t-page-title/);

    // Non-vacuous: the product surfaces really are pages with titles -- they just get
    // them from the header now. And the legacy host still writes its own h1s, so this
    // is a scope rather than a claim that the tag has left the repository.
    const usesHeader = PRODUCT_SURFACES.filter((f) => /<PageHeader\b/.test(f.body)).length;
    expect(usesHeader, 'no product surface renders the shared header').toBeGreaterThan(4);
    expect(files.filter((f) => /<h1\b/.test(f.body)).length).toBeGreaterThan(1);
  });

  /**
   * Requirement 17: ONE page scaffold, in ONE place.
   *
   * The Operational graph and Change analysis sat at different distances from the app
   * bar. The cause was not a missing margin on one page: every product view carried a
   * PRIVATE copy of the same shell rule, the copies had drifted to two different gap
   * values, and one view had no shell at all and inherited whatever its first child
   * brought. Eight near-identical rules cannot stay identical.
   *
   * `workspace-geometry.spec.ts` measures the result in the browser, which is the real
   * acceptance. This is the cheap source-level companion: it names the file that opened
   * a ninth copy, in the unit run, before anything is built.
   */
  it('roots every product page on the one shared page scaffold', () => {
    // Pages, not page CONTENTS: `views/entity/*` are the per-kind bodies rendered
    // inside the entity page, and a body that opened its own shell would be a page
    // inside a page.
    const PAGES = PRODUCT_SURFACES.filter((f) => /^views\/[^/]+\.svelte$/.test(f.rel));
    // Comments and `<svelte:*>` bindings render nothing, so they may precede the shell.
    // One alternative per character class, none of them overlapping and none nested in a
    // second quantifier, so the prelude has a single parse instead of one per comment.
    // ListPage (the #600 list anatomy) opens the same shell itself.
    const ROOT = /<\/script>(?:\s|<!--(?:[^-]|-(?!->))*-->|<svelte:[^>]*>)*(?:<div class="product-page">|<ListPage\b)/;
    const offenders = PAGES.filter((f) => !ROOT.test(f.body)).map((f) => f.rel);
    expect(offenders, `a product page with a shell of its own:\n  ${offenders.join('\n  ')}`).toEqual([]);
    expect(PAGES.length, 'no product pages were scanned').toBeGreaterThan(6);

    // The scaffold itself lives in the shared stylesheet, once, and lays the page out.
    // Without this the rule above would be satisfiable by a class nobody styles.
    expect(globalCss, 'the shared page scaffold must be declared once, globally')
      .toMatch(/\.product-page\s*\{[^}]*flex-direction:\s*column[^}]*gap:/);
    expect(PAGES.filter((f) => /\.product-page\s*\{/.test(f.body)).map((f) => f.rel),
      'a product page redeclaring the shared scaffold').toEqual([]);
  });

  /**
   * Requirement 18: ONE product list row, in ONE place.
   *
   * Six views each rendered "a list of entities" as free-floating cards, and each had
   * written its own list/row/pager set privately: `.sv-*`, `.lv-*` three times over,
   * `.attn-*` twice. Same intent, six copies, and they had already drifted -- two of the
   * pagers had a hover rule the others lacked. One divider list with a full-row target
   * replaces all six, so a change to how a row feels is one edit rather than six.
   */
  it('roots every product list row on the one shared row rule', () => {
    const ROWS = PRODUCT_SURFACES.filter((f) => /class="[^"]*\bpl-row\b/.test(f.body));
    expect(ROWS.length, 'no product surface uses the shared row').toBeGreaterThan(2);
    expect(globalCss, 'the shared row must be declared once, globally').toMatch(/\.pl-row\s*\{[^}]*border-bottom:/);

    // A view may still shape its own row (the attention row is a two-column grid), but
    // the frame, the divider, the hover and the pager are not its business.
    const offenders = PRODUCT_SURFACES
      .filter((f) => /\.(sv|lv|attn|evi)-(list|pager|page|range)\s*[,{]/.test(f.body))
      .map((f) => f.rel);
    expect(offenders, `a product view redeclaring the shared list:\n  ${offenders.join('\n  ')}`).toEqual([]);
  });

  /**
   * A role class only wins if nothing outranks it. `.section-title` is the legacy V1
   * uppercase micro-label at --text-sm; put it on the same element as a role class and
   * the cascade picks the legacy rule, so a subsection title rendered a step SMALLER
   * than the body text beneath it while its siblings rendered correctly. The stylesheet
   * was valid, the class list was the bug.
   */
  it('never mixes a legacy V1 class with a typography role on the same element', () => {
    const LEGACY = ['section-title', 'tab-count', 'text-2', 'text-3'];
    const offenders: string[] = [];
    for (const f of PRODUCT_SURFACES) {
      for (const m of f.body.matchAll(/class="([^"]*\bt-[a-z0-9-]+\b[^"]*)"/g)) {
        const classes = m[1].split(/\s+/);
        const clash = classes.filter((c) => LEGACY.includes(c));
        if (clash.length) offenders.push(`${f.rel}: "${m[1]}" (legacy: ${clash.join(', ')})`);
      }
    }
    expect(offenders, `a legacy class competing with a typography role:\n  ${offenders.join('\n  ')}`).toEqual([]);
  });

  /**
   * Requirement 13: the default-open policy is INFORMATIONAL. An active failure is
   * never something a reader has to go looking for, so a section toned as an error
   * cannot also be collapsed shut.
   */
  it('never collapses an error-toned section shut by default', () => {
    const offenders: string[] = [];
    for (const f of PRODUCT_SURFACES) {
      for (const m of f.body.matchAll(/<PreviewSection\b[^>]*>/gs)) {
        const tag = m[0];
        if (!/tone="err"/.test(tag)) continue;
        if (/\bcollapsible\b/.test(tag) && !/open=\{true\}|\bopen\b(?!=)/.test(tag)) {
          offenders.push(`${f.rel}: ${tag.slice(0, 80)}`);
        }
      }
    }
    expect(offenders, `an error-toned section must not default to collapsed:\n  ${offenders.join('\n  ')}`).toEqual([]);
  });

  /**
   * Requirement 14 / 19: hover is supplementary, never the sole access path.
   *
   * `data-tip` renders its text through a CSS `::after { content: attr(data-tip) }`,
   * which means the words exist ONLY while a pointer hovers: they are not in the
   * accessibility tree, the host is usually not focusable, and the shared rule hides
   * them outright under `@media (hover: none)`. HelpTip is the product's answer -- a
   * real button, reachable by Tab and by touch, dismissed by Escape.
   *
   * Legacy `pacto doc` surfaces keep `data-tip`; they are a different host and out of
   * scope, which is also what keeps this guard honest rather than vacuous.
   */
  it('carries no hover-only definition on a product surface', () => {
    const offenders = PRODUCT_SURFACES.filter((f) => f.body.includes('data-tip')).map((f) => f.rel);
    expect(offenders, `hover-only data-tip on a product surface: ${offenders.join(', ')}`).toEqual([]);
    // Non-vacuous: the legacy host still uses data-tip, so the rule is a scope, not a
    // statement that the attribute has disappeared from the repository.
    const legacy = files.filter((f) => f.body.includes('data-tip')).map((f) => f.rel);
    expect(legacy.length, 'the guard would be vacuous if data-tip existed nowhere').toBeGreaterThan(0);
  });

  it('keeps the help affordance keyboard-, screen-reader- and touch-operable', () => {
    const tip = readFileSync(join(SRC, 'components/HelpTip.svelte'), 'utf8');
    expect(tip, 'the affordance must be a real button, not a hover target').toMatch(/<button\b/);
    expect(tip, 'it must have an accessible name').toMatch(/aria-label=/);
    expect(tip, 'its open state must be exposed').toMatch(/aria-expanded=/);
    expect(tip, 'the text must be associated with the control, not just painted').toMatch(/aria-describedby=/);
    expect(tip, 'Escape must close it').toMatch(/'Escape'/);
    expect(tip, 'it must open on focus, not only on hover').toMatch(/onfocus=/);
  });
});

/**
 * Product vocabulary. "Fleet" is an internal word -- the snapshot package, the /fleet
 * routes, the host capability flag -- and it kept leaking into the words on screen
 * ("Fleet posture" above a page about services, "how this fleet knows"). The words a
 * product surface renders are services, revisions, operational targets and data
 * sources; the internal name is allowed anywhere it is a route, an identifier or a
 * comment, and nowhere a reader can see it.
 */
describe('product vocabulary', () => {
  const PRODUCT_UI = files.filter((f) => f.rel.endsWith('.svelte')).filter((f) =>
    /^views\/(Fleet[^/]*|ChangeAnalysisView|GraphView)\.svelte$/.test(f.rel)
    || f.rel.startsWith('views/entity/')
    || /^components\/(viz\/.*|OperationalSummary|Navbar|Breadcrumbs|EntitySearch)\.svelte$/.test(f.rel));

  /**
   * The words a reader can actually see, taken from the Svelte compiler's own parse of
   * the component rather than by deleting things from its text.
   *
   * That distinction is the point. This used to strip the script block, the stylesheet,
   * the comments and the class attributes with a chain of regex replacements -- which
   * is exactly the shape of a hand-rolled HTML sanitizer, and was read as one. It never
   * was one: it is source analysis, in a test, over files on disk. So it now says so
   * structurally. Nothing is removed. The parser already hands back the script, the
   * stylesheet and the template as separate things, so this walks the template alone,
   * and within it only the nodes that reach the screen: text, and the human-readable
   * literals in attributes and template expressions beside it.
   */
  const readerVisibleText = (source: string): string => {
    const out: string[] = [];
    const visit = (node: unknown): void => {
      if (Array.isArray(node)) { node.forEach(visit); return; }
      if (!node || typeof node !== 'object') return;
      const n = node as { type?: string; data?: string; name?: string; value?: unknown };
      switch (n.type) {
        // A note to the next developer, and a hook for the stylesheet. Neither is read
        // by anyone using the product.
        case 'Comment':
        case 'ClassDirective':
          return;
        case 'Text':
          out.push(String(n.data ?? ''));
          return;
        case 'Attribute':
          if (n.name === 'class') return;
          break;
        case 'Literal': // a string built inside a template expression
          if (typeof n.value === 'string') out.push(n.value);
          return;
        case 'TemplateElement':
          out.push(String((n.value as { cooked?: string } | undefined)?.cooked ?? ''));
          return;
      }
      for (const v of Object.values(n)) if (v && typeof v === 'object') visit(v);
    };
    visit(parse(source, { modern: true }).fragment);
    return out.join('\n');
  };
  // A route, an identifier or a view id -- never a word a reader sees.
  const INTERNAL = /fleet[A-Z][A-Za-z]*|[/'"#]fleet|fleet-[a-z]/g;

  it('scans the product surfaces', () => {
    expect(PRODUCT_UI.length).toBeGreaterThanOrEqual(12);
  });

  it('reads the words a reader sees, and not the ones only a developer does', () => {
    // The guard is only worth its green tick if the extraction underneath it is right,
    // so it is checked against a component that puts the internal name in all six
    // places at once -- three a reader meets, three they never do.
    const sample = [
      "<script>const fleetLoader = 'fleet inside the script';</script>",
      '<!-- fleet inside a comment -->',
      '<div class="fleet-card" class:fleet-active={true} title="fleet inside a title">',
      "  fleet inside the text {'fleet inside an expression'}",
      '</div>',
      '<style>.fleet-card { color: red; }</style>',
    ].join('\n');
    const visible = readerVisibleText(sample);
    expect(visible).toContain('fleet inside the text');
    expect(visible).toContain('fleet inside a title');
    expect(visible).toContain('fleet inside an expression');
    expect(visible).not.toContain('inside the script');
    expect(visible).not.toContain('inside a comment');
    expect(visible).not.toContain('fleet-card');
    expect(visible).not.toContain('fleet-active');
  });

  it('renders the internal name nowhere a reader can see it', () => {
    const offenders = PRODUCT_UI
      .filter((f) => /\bfleets?\b/i.test(readerVisibleText(f.body).replace(INTERNAL, '')))
      .map((f) => f.rel);
    expect(offenders, `internal "fleet" wording rendered on a product surface: ${offenders.join(', ')}`).toEqual([]);
  });

  it('proves the guard is not vacuous: the internal name is still used as a route', () => {
    const routed = PRODUCT_UI.filter((f) => INTERNAL.test(f.body)).map((f) => f.rel);
    expect(routed.length).toBeGreaterThan(0);
  });
});

/**
 * In-page navigation guard.
 *
 * A long page needs a way to reach its own sections, and there are two ways to build
 * one. Only one of them is available here.
 *
 * The obvious way -- `<a href="#operational-summary">` -- is what the platform is for,
 * and it is exactly wrong in this application: the URL fragment ALREADY carries the
 * route. A jump link would overwrite `#/fleet/services/x` with `#operational-summary`,
 * so following it would navigate away from the page it was trying to scroll, and Back
 * would then walk through jump targets instead of pages. So in-page navigation is a
 * button that scrolls, and the fragment keeps its single meaning.
 *
 * The second rule is what keeps the navigator honest. Its entries are DISCOVERED from
 * the rendered DOM, never hand-listed beside a page: a page that hand-lists its own
 * contents offers sections the data did not produce as soon as the two drift, which is
 * a worse failure than having no contents list at all.
 */
describe('product in-page navigation', () => {
  // The product host, plus the shared components it is built from. The legacy `pacto
  // doc` surfaces (src/sections/**, ServiceDetailView) are a different host with their
  // own contents list and their own navigation, and stay out of scope.
  const PRODUCT_UI = files.filter((f) => f.rel.endsWith('.svelte')).filter((f) =>
    /^views\/(Fleet[^/]*|ChangeAnalysisView|GraphView)\.svelte$/.test(f.rel)
    || f.rel.startsWith('views/entity/')
    || f.rel.startsWith('components/'));

  // A source scan reads comments too, and both rules below are about what the TEMPLATE
  // does -- a comment explaining why an `href="#anchor"` is forbidden must not read as
  // one. Comments are removed before matching, never from the file.
  //
  // Each comment body is written as "anything but the terminator", so a run of adjacent
  // comments has exactly one parse and the match is linear rather than exponential in
  // the number of them. The strip repeats until it reaches a fixed point, because
  // removing one comment can complete another around it.
  const strip = (s: string, re: RegExp): string => {
    for (let prev = ''; prev !== s; ) { prev = s; s = s.replace(re, ''); }
    return s;
  };
  const code = (s: string) =>
    strip(strip(s, /<!--(?:[^-]|-(?!->))*-->/g), /\/\*(?:[^*]|\*(?!\/))*\*\//g)
      .replace(/^\s*\/\/.*$/gm, '');

  it('scans the product surfaces', () => {
    expect(PRODUCT_UI.length).toBeGreaterThanOrEqual(15);
  });

  it('spends the URL fragment on routes only, never on a jump target', () => {
    // Any literal fragment href must be a ROUTE (`#/...`). `#` alone and `#anchor` are
    // both the second-meaning bug; the router owns everything after the hash.
    const JUMP = /href\s*=\s*(?:"#(?!\/)|'#(?!\/)|\{`#(?!\/))/;
    const offenders = PRODUCT_UI.filter((f) => JUMP.test(code(f.body))).map((f) => f.rel);
    expect(offenders, `an in-page fragment link would collide with the hash route: ${offenders.join(', ')}`).toEqual([]);
    // Non-vacuous, in both directions: the pattern catches the shape it names, it does
    // NOT catch the route form, and the product really is full of links -- they are just
    // built by the router's URL helpers rather than written as literals, which is the
    // other half of why a raw fragment href stands out as a mistake.
    expect(JUMP.test('<a href="#operational-summary">')).toBe(true);
    expect(JUMP.test('<a href="#">')).toBe(true);
    expect(JUMP.test('<a href="#/fleet/services">')).toBe(false);
    expect(PRODUCT_UI.filter((f) => /href=\{/.test(f.body)).length).toBeGreaterThan(3);
    expect(readFileSync(join(SRC, 'lib/router.ts'), 'utf8')).toMatch(/'#\//);
  });
});

/**
 * Figure guards (SPEC 12, G4). The drawing draws marks and HTML carries every word, so
 * a figure primitive never holds an SVG <text> and nothing rotates or skews text. Depth
 * is drawn only where it is a fact: an iso primitive takes the layers it stacks.
 * Explainers ("How this works") draw a mechanism, never a status, so they use neutral
 * and accent only.
 */
describe('figures', () => {
  const FIG = join(SRC, 'components/figure');
  const figFiles = sourceFiles(FIG).map((f) => ({ rel: relative(SRC, f), body: readFileSync(f, 'utf8') }))
    .filter((f) => !f.rel.endsWith('.test.ts'));
  const figCss = readFileSync(join(SRC, 'styles/figure.css'), 'utf8');

  it('exists, so the guards below are not vacuous', () => {
    expect(figFiles.map((f) => f.rel)).toEqual(expect.arrayContaining(['components/figure/Figure.svelte', 'components/figure/Stack.svelte']));
  });

  it('puts no <text> in a figure primitive and rotates or skews nothing', () => {
    for (const f of figFiles) expect(f.body, f.rel).not.toMatch(/<text\b/);
    for (const [rel, body] of [...figFiles.map((f) => [f.rel, f.body]), ['styles/figure.css', figCss]]) {
      expect(body, rel).not.toMatch(/\b(rotate|skew[XY]?)\(/);
    }
  });

  it('requires the layers or count an iso primitive stacks', () => {
    for (const [name, prop] of [['Stack.svelte', 'layers']]) {
      const body = figFiles.find((f) => f.rel === `components/figure/${name}`)!.body;
      expect(body, name).toMatch(new RegExp(`let \\{ ${prop}[,} ]`));
      expect(body, name).toMatch(new RegExp(`\\{ ${prop}: [^?]`));
    }
  });

  // S10 and G4: a mark that stands for many members is never toned by its worst one.
  it('lets a station or a hub take only neutral or accent', () => {
    for (const name of ['Station.svelte', 'HubNode.svelte']) {
      const body = figFiles.find((f) => f.rel === `components/figure/${name}`)!.body;
      expect(body, name).toMatch(/tone\?: 'neutral' \| 'accent'|tone\?: 'accent' \| 'neutral'/);
    }
  });

  it('keeps explainers to neutral and accent', () => {
    const explain = figFiles.filter((f) => f.rel.startsWith('components/figure/explain/'));
    for (const f of explain) expect(f.body, f.rel).not.toMatch(/--c-(ok|warn|err)\b|\bt-(ok|warn|err)\b/);
  });
});

// Responsive by construction (SPEC 24.1, 24.6): a text container never takes a fixed
// pixel width (it overflows the moment the font or the column changes), and a grid
// never lays a bare `auto` track beside a squeezable one (an auto column of identifiers
// shrank to one character per line on Publish). Each needs a minimum a person chose:
// `minmax(<n>ch, auto)`, `max-content`, rem or ch. The lists below are the reviewed
// exceptions (the sidebar's own 232px, a counts column beside a 1fr label); a new
// occurrence fails here, and a fixed one is taken off the list.
describe('responsive by construction', () => {
  const styleFiles = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = join(dir, e.name);
    if (e.isDirectory()) return e.name === 'generated' ? [] : styleFiles(full);
    return /\.(svelte|css)$/.test(e.name) ? [full] : [];
  });
  const decls = styleFiles(SRC).filter((f) => !PORT.test(relative(SRC, f))).flatMap((f) => {
    const rel = relative(SRC, f);
    const body = readFileSync(f, 'utf8');
    return [...body.matchAll(/(?<![\w-])(width|inline-size|min-width|min-inline-size|grid-template-columns)\s*:\s*([^;}\n]+)/g)]
      .map((m) => ({ rel, prop: m[1], value: m[2].trim() }));
  });
  const key = (d: { rel: string; prop: string; value: string }) => `${d.rel}: ${d.prop}: ${d.value}`;

  // A min-width and a max-width query at the same breakpoint both match at exactly
  // that width, so both layouts apply at once; the second must be exclusive (width < X).
  it('never lets two container queries of one container overlap at a breakpoint', () => {
    const overlaps = styleFiles(SRC).flatMap((f) => {
      const body = readFileSync(f, 'utf8');
      const at = (bound: string) => new Set([...body.matchAll(new RegExp(`@container\\s+([\\w-]+)\\s*\\(${bound}-width:\\s*([\\d.]+\\w+)\\)`, 'g'))].map((m) => `${m[1]} ${m[2]}`));
      const max = at('max');
      return [...at('min')].filter((q) => max.has(q)).map((q) => `${relative(SRC, f)}: ${q}`);
    });
    expect(overlaps).toEqual([]);
  });

  const FIXED_WIDTH_REVIEWED = [
    'StatsBar.svelte: width: 120px',
    'sections/OverviewSection.svelte: min-width: 240px',
    'styles/base.css: min-width: 560px',
    'components/Sidebar.svelte: inline-size: 232px',
    'components/FilterBar.svelte: min-width: 180px',
    'views/FleetSourcesView.svelte: min-width: 220px',
    'views/FleetGoldenPathsView.svelte: min-width: 220px',
    'views/FleetEntityListView.svelte: min-width: 220px',
    'views/FleetEntityListView.svelte: min-width: 180px',
    'views/FleetOfferingsView.svelte: min-width: 220px',
    'views/ServiceListView.svelte: min-width: 220px',
  ];
  const AUTO_TRACK_REVIEWED = [
    'App.svelte: grid-template-columns: auto minmax(0, 1fr)',
    'styles/figure.css: grid-template-columns: 14px minmax(0, 1fr) auto',
    'styles/components.css: grid-template-columns: auto 1fr',
    'styles/components.css: grid-template-columns: minmax(0, 1fr) auto',
    'components/viz/HorizontalBars.svelte: grid-template-columns: minmax(6ch, 20ch) 1fr auto',
    'components/viz/HorizontalBars.svelte: grid-template-columns: 1fr auto',
  ];

  it('scans the style rules', () => {
    expect(decls.length).toBeGreaterThan(200);
  });

  it('lets a free-text badge wrap inside a table cell, over the one-line rule for badges elsewhere', () => {
    // A fixed-layout column cannot widen for a badge: at max-content it paints over the
    // next column. The cell rule must outrank `.badge:not(.wrap)` (0,2,0).
    const css = readFileSync(join(SRC, 'styles/components.css'), 'utf8');
    const rule = css.match(/td \.badge:not\(\.status-badge\)[^{]*\{([^}]*)\}/);
    expect(rule?.[1]).toMatch(/white-space: normal/);
    expect(rule?.[1]).toMatch(/min-width: 0/);
    expect(rule?.[1]).toMatch(/max-width: 100%/);
  });

  it('sizes no box in a page from the viewport: beside the sidebar the viewport is wider than the page', () => {
    // Overlays (dialogs, popovers) live in components and may; a view's in-flow box
    // sizes from its container (cqi or %), as the propose panel on the board does.
    // The script blocks are cut out by the compiler's own ranges: the markup and the styles remain.
    const withoutScripts = (f: string) => {
      const src = readFileSync(f, 'utf8');
      if (!f.endsWith('.svelte')) return src;
      const ast = parse(src, { modern: true });
      return [ast.module, ast.instance].filter((s) => s != null).sort((x, y) => y.start - x.start)
        .reduce((out, s) => out.slice(0, s.start) + out.slice(s.end), src);
    };
    const views = styleFiles(join(SRC, 'views')).filter((f) => /\d\s*vw\b/.test(withoutScripts(f)));
    expect(views.map((f) => relative(SRC, f))).toEqual([]);
  });

  it('gives no text container a fixed pixel width beyond the reviewed ones', () => {
    const found = [...new Set(decls.filter((d) => d.prop !== 'grid-template-columns' && /^\d{3,}px$/.test(d.value)).map(key))];
    expect(found.filter((k) => !FIXED_WIDTH_REVIEWED.includes(k))).toEqual([]);
    expect(FIXED_WIDTH_REVIEWED.filter((k) => !found.includes(k)), 'fixed: take it off the list').toEqual([]);
  });

  it('lays no bare auto grid track beyond the reviewed ones', () => {
    // A bare `auto` track: not the max of a minmax() someone gave a floor.
    const bare = (v: string) => /(^|[\s(,])auto(?=[\s),]|$)/.test(v.replace(/minmax\([^()]*(\([^()]*\)[^()]*)*\)/g, 'M'));
    const found = [...new Set(decls.filter((d) => d.prop === 'grid-template-columns' && bare(d.value)).map(key))];
    expect(found.filter((k) => !AUTO_TRACK_REVIEWED.includes(k))).toEqual([]);
    expect(AUTO_TRACK_REVIEWED.filter((k) => !found.includes(k)), 'fixed: take it off the list').toEqual([]);
  });
});

// SPEC 2.2: the edge carries contrast and the hatch carries pattern. The hatch's grey
// stripes are the colour of muted text, so a glyph drawn over them breaks up: the hatch
// is a swatch beside the word, on an element that holds no text.
describe('hatch never behind text', () => {
  type Node = { type?: string; name?: string; data?: string; attributes?: Node[]; value?: unknown; fragment?: { nodes: Node[] } };
  // An element is hatched by a class token or a class:hatch directive.
  const hatched = (n: Node) => (n.attributes ?? []).some((a) =>
    (a.type === 'ClassDirective' && a.name === 'hatch') ||
    (a.type === 'Attribute' && a.name === 'class' && Array.isArray(a.value) &&
      (a.value as Node[]).some((v) => v.type === 'Text' && /(^|\s)hatch(\s|$)/.test(String(v.data)))));
  const textInside = (source: string) => {
    const out: string[] = [];
    const visit = (node: unknown) => {
      if (Array.isArray(node)) { node.forEach(visit); return; }
      if (!node || typeof node !== 'object') return;
      const n = node as Node;
      if (n.type === 'RegularElement' && hatched(n) && (n.fragment?.nodes ?? []).some((c) => c.type !== 'Text' || String(c.data).trim() !== '')) {
        out.push(`<${n.name} class=hatch>`);
      }
      for (const v of Object.values(n)) if (v && typeof v === 'object') visit(v);
    };
    visit(parse(source, { modern: true }).fragment);
    return out;
  };

  // A hatched bar segment whose label sits on its own opaque plate, so no glyph meets a stripe.
  const PLATED: Record<string, RegExp> = {
    'components/viz/DistributionBar.svelte': /\.dist-seg\.hatch \.dist-seg-text \{[^}]*background: var\(--c-surface\)/,
  };

  it('puts the hatch only on empty elements', () => {
    const offenders = files.filter((f) => f.rel.endsWith('.svelte'))
      .filter((f) => !PLATED[f.rel]?.test(f.body))
      .flatMap((f) => textInside(f.body).map((tag) => `${f.rel}: ${tag}`));
    expect(offenders).toEqual([]);
  });

  it('catches a hatched badge that holds its word', () => {
    expect(textInside('<span class="badge hatch">unknown</span>')).toHaveLength(1);
    expect(textInside('<span class="badge" class:hatch={x}>{label}</span>')).toHaveLength(1);
    expect(textInside('<span class="badge"><span class="sv-hatch hatch" aria-hidden="true"></span>unknown</span>')).toEqual([]);
    expect(textInside('<i class="t-x" class:hatch={h} onmouseenter={() => go()}></i>')).toEqual([]);
  });
});

/**
 * #600 P11: tables only behind "Search / table view", every count with its items,
 * every figure with its key and its summary, every status glyph with its word. A page
 * comes under these rules from the commit that redraws it: until then PENDING_REDRAW
 * (pendingRedraw.ts) exempts its files and the components only it reaches, and the
 * offline export's own views are exempt by path (Out of scope).
 */
describe('the no-table rule and the figure rules', () => {
  type El = { type: string; name?: string; data?: string; attributes?: { type: string; name?: string; value?: unknown }[]; fragment?: { nodes: El[] } };
  const ELEMENT = new Set(['RegularElement', 'Component', 'SvelteElement', 'SvelteComponent']);
  const parsed = new Map<string, unknown>(); // each rule walks the same files: parse once
  /** visit calls fn on every element and component with its element ancestors, innermost last. */
  const visit = (source: string, fn: (n: El, anc: El[]) => void) => {
    const walk = (node: unknown, anc: El[]) => {
      if (Array.isArray(node)) { for (const x of node) walk(x, anc); return; }
      if (!node || typeof node !== 'object') return;
      const n = node as El;
      const el = ELEMENT.has(n.type);
      if (el) fn(n, anc);
      const next = el ? [...anc, n] : anc;
      for (const v of Object.values(n)) if (v && typeof v === 'object') walk(v, next);
    };
    if (!parsed.has(source)) parsed.set(source, parse(source, { modern: true }).fragment);
    walk(parsed.get(source), []);
  };
  const has = (n: El, attr: string) => (n.attributes ?? []).some((a) => a.name === attr || (a.type === 'SnippetBlock' && a.name === attr));
  const snippetNamed = (n: El, name: string) => (n.fragment?.nodes ?? []).some((c) => c.type === 'SnippetBlock' && (c as unknown as { expression: { name: string } }).expression?.name === name);

  const svelteFiles = files.filter((f) => f.rel.endsWith('.svelte'));
  const importers = new Map<string, string[]>();
  for (const f of files) {
    for (const m of f.body.matchAll(/(?:from\s+|import\(\s*)'(\.{1,2}\/[^']+)'/g)) {
      const to = posix.normalize(posix.join(posix.dirname(f.rel), m[1]));
      importers.set(to, [...(importers.get(to) ?? []), f.rel]);
    }
  }
  const pendingFiles = new Set(Object.values(PENDING_REDRAW).flatMap((p) => p.files));
  /** exempt: legacy, a page still to redraw, or a component such a page reaches. */
  const exempt = (rel: string) => {
    const seen = new Set<string>();
    const queue = [rel];
    while (queue.length) {
      const x = queue.shift()!;
      if (seen.has(x)) continue;
      seen.add(x);
      if (isLegacyFile(x) || pendingFiles.has(x)) return true;
      // An entity page is redrawn kind by kind: FleetEntityView stays pending until its
      // last kind lands, so it never exempts the entity pages already redrawn.
      queue.push(...(importers.get(x) ?? []).filter((i) => !(x.startsWith('views/entity/') && i === 'views/FleetEntityView.svelte')));
    }
    return false;
  };
  const checked = svelteFiles.filter((f) => !exempt(f.rel) && !PORT.test(f.rel));
  const base = (rel: string) => rel.split('/').pop()!.replace(/\.svelte$/, '');

  it('names real files in PENDING_REDRAW, each with its phase', () => {
    for (const [page, p] of Object.entries(PENDING_REDRAW)) {
      expect(p.phase, page).toMatch(/^P(1[4-9]|2\d|3[01])a?$/);
      for (const rel of p.files) expect(files.some((f) => f.rel === rel), `${page}: ${rel}`).toBe(true);
    }
  });

  // A component renders a table when its own markup has one, or a table component, outside
  // a TableToggle. The closure runs to a fixed point, so a wrapper of a table is one too.
  const rawTable = (source: string, tables: Set<string>) => {
    let found = false;
    visit(source, (n, anc) => {
      const table = (n.type === 'RegularElement' && n.name === 'table') || (n.type === 'Component' && tables.has(n.name ?? ''));
      if (table && !anc.some((a) => a.type === 'Component' && a.name === 'TableToggle')) found = true;
    });
    return found;
  };
  // A heatmap is a figure: RateGrid draws its colour cells on table markup for the
  // keyboard grid, so it is a chart, never a table shown by default.
  const FIGURE_TABLES = new Set(['RateGrid', 'AdoptionBlock']); // AdoptionBlock draws its table only behind its own Search / table view toggle
  const tableComponents = (() => {
    const t = new Set(['GroupTable', 'ServicesTable', 'DiffChangesTable']);
    for (let grew = true; grew;) {
      grew = false;
      for (const f of svelteFiles) {
        if (f.rel.startsWith('views/') || t.has(base(f.rel)) || FIGURE_TABLES.has(base(f.rel)) || !rawTable(f.body, t)) continue;
        t.add(base(f.rel));
        grew = true;
      }
    }
    return t;
  })();

  it('tableOnlyInsideToggle: shows a table on a page only behind its Search / table view toggle', () => {
    const offenders = checked.filter((f) => f.rel.startsWith('views/') && rawTable(f.body, tableComponents)).map((f) => f.rel);
    expect(offenders, 'a page shows a table by default: put it inside <TableToggle>').toEqual([]);
  });

  it('tableOnlyInsideToggle catches a bare table and a table component, and lets a toggled one through', () => {
    const t = new Set(['GroupTable']);
    expect(rawTable('<table><tbody></tbody></table>', t)).toBe(true);
    expect(rawTable('<div><GroupTable /></div>', t)).toBe(true);
    expect(rawTable('<TableToggle count={3}><div><table></table></div></TableToggle>', t)).toBe(false);
    expect(rawTable('<TableToggle count={3}><GroupTable /></TableToggle>', t)).toBe(false);
    expect(tableComponents.has('DiffChangesTable')).toBe(true);
  });

  const missing = (source: string, component: string, need: (n: El) => boolean) => {
    let n = 0;
    visit(source, (el) => { if (el.type === 'Component' && el.name === component && !need(el)) n++; });
    return n;
  };
  const countTile = (n: El) => has(n, 'href') && has(n, 'title');

  it('countTileNeedsItems: links every count tile to its items and states its denominator', () => {
    const offenders = checked.filter((f) => missing(f.body, 'CountTile', countTile)).map((f) => f.rel);
    expect(offenders, 'a CountTile needs href (its items) and title (its denominator)').toEqual([]);
    expect(missing('<CountTile more={3} href={h} />', 'CountTile', countTile)).toBe(1);
    expect(missing('<CountTile more={3} href={h} title="services = declared + inferred" />', 'CountTile', countTile)).toBe(0);
  });

  const figure = (n: El) => has(n, 'key') && (has(n, 'summary') || snippetNamed(n, 'caption'));

  it('figureHasKeyAndSummary: gives every figure its How to read this key and a summary in words', () => {
    const offenders = checked.flatMap((f) => ['Figure', 'FocusFigure'].filter((c) => missing(f.body, c, figure)).map((c) => `${f.rel}: <${c}>`));
    expect(offenders, 'a figure needs key and summary (or its caption snippet)').toEqual([]);
    expect(missing('<FocusFigure id="a" question="q" center={c} />', 'FocusFigure', figure)).toBe(1);
    expect(missing('<FocusFigure id="a" question="q" summary="s" key={k} center={c} />', 'FocusFigure', figure)).toBe(0);
    expect(missing('<Figure id="a" question="q" key={k}>{#snippet caption()}s{/snippet}</Figure>', 'Figure', figure)).toBe(0);
  });

  // A Node with a state glyph is decoration (aria-hidden): something beside it says the
  // state in words. An element whose only text is a status glyph is named starting with it.
  const GLYPH_ONLY = /^\s*[✕▲?✓]\s*$/;
  const bareGlyphs = (source: string) => {
    const out: string[] = [];
    visit(source, (n, anc) => {
      if (n.type === 'Component' && n.name === 'Node' && has(n, 'glyph')) {
        const parent = anc[anc.length - 1];
        const siblings = (parent?.fragment?.nodes ?? []).filter((c) => c !== n && !(c.type === 'Text' && !String(c.data).trim()));
        if (parent && !siblings.length) out.push('<Node glyph> alone');
      }
      if (n.type === 'RegularElement') {
        const kids = n.fragment?.nodes ?? [];
        if (kids.length !== 1 || kids[0].type !== 'Text' || !GLYPH_ONLY.test(String(kids[0].data))) return;
        const hidden = (n.attributes ?? []).some((a) => a.name === 'aria-hidden');
        const label = (n.attributes ?? []).find((a) => a.name === 'aria-label');
        const first = Array.isArray(label?.value) ? (label!.value as El[])[0] : null;
        const glyph = String(kids[0].data).trim();
        if (!hidden && !(first && (first.type !== 'Text' || String(first.data).startsWith(glyph)))) out.push(`<${n.name}>${glyph}</${n.name}>`);
      }
    });
    return out;
  };

  it('glyphHasWord: never shows a status glyph without its word or a name that starts with it', () => {
    const offenders = checked.flatMap((f) => bareGlyphs(f.body).map((g) => `${f.rel}: ${g}`));
    expect(offenders).toEqual([]);
    expect(bareGlyphs('<span><Node glyph="err" /></span>')).toHaveLength(1);
    expect(bareGlyphs('<span><Node glyph="err" /> Not compliant</span>')).toEqual([]);
    expect(bareGlyphs('<a href="#">✕</a>')).toHaveLength(1);
    expect(bareGlyphs('<a href="#" aria-label="✕ billing range excludes 2.7: explain cause">✕</a>')).toEqual([]);
    expect(bareGlyphs('<span aria-hidden="true">✕</span>')).toEqual([]);
  });

  // An owner, a contract or an entity named on a page is one click from its page (#600 D3):
  // the shared link components always draw an anchor with an href (or the one that does).
  const linksOut = (source: string) => {
    let ok = false;
    visit(source, (n) => {
      if (n.type === 'RegularElement' && n.name === 'a' && has(n, 'href')) ok = true;
      if (n.type === 'Component' && n.name === 'EntityLink' && has(n, 'ref')) ok = true;
    });
    return ok;
  };
  it('ownerAndContractRefsLink: OwnerLink, ContractReference and EntityLink always link to the page', () => {
    for (const rel of ['components/OwnerLink.svelte', 'components/ContractReference.svelte', 'components/EntityLink.svelte']) {
      const f = svelteFiles.find((x) => x.rel === rel);
      expect(f, rel).toBeTruthy();
      expect(linksOut(f!.body), `${rel} draws no link`).toBe(true);
    }
    expect(linksOut('<span>{name}</span>')).toBe(false);
    expect(linksOut('<a href={u}>{name}</a>')).toBe(true);
    expect(linksOut('<a>{name}</a>')).toBe(false);
  });

  it('noFixedTextWidth: keeps the shared visual forms under the responsive rules', () => {
    // The responsive describe above scans every .svelte and .css under src; these are in it.
    for (const rel of ['components/figure/FocusFigure.svelte', 'components/CardList.svelte', 'components/SegFilter.svelte', 'components/TableToggle.svelte', 'components/HowToRead.svelte', 'components/Copyable.svelte']) {
      const f = svelteFiles.find((x) => x.rel === rel);
      expect(f, rel).toBeTruthy();
      expect(f!.body, rel).toMatch(/<style>/);
      expect(f!.body, `${rel} sizes text from the viewport`).not.toMatch(/\d\s*vw\b/);
    }
  });
});

/**
 * #600 P22b (amendment 26f addendum): one component per control. Outside lib/primitives
 * a page never draws the raw element or a hand-rolled look-alike of a control the
 * primitives own: Listbox (no native select, no datalist), SearchField (no raw search
 * input), Button (no element styled .btn by hand). Visual values come from the tokens,
 * never an inline style; numbers go through the shared formatters; an icon comes from a
 * figure or a primitive, never an ad-hoc svg. COHESION_ALLOWLIST (cohesionAllowlist.ts)
 * holds what each rule still tolerates per file: it only shrinks.
 */
describe('one component per control', () => {
  const VISUAL = '(?:color|background(?:-color)?|border(?:-[a-z]+)*?(?:-color|-radius)?|outline-color|fill|stroke|font-family|font-size|font-weight|line-height|letter-spacing|box-shadow|z-index|(?:row-|column-)?gap|margin(?:-[a-z]+)*|padding(?:-[a-z]+)*)';
  const RULES: Record<string, RegExp> = {
    nativeSelect: /<select\b/g,
    datalist: /<datalist\b/g,
    rawSearchInput: /<input\b[^>]*\btype="search"/g,
    buttonLookalike: /<(?:a|button)\b[^>]*\bclass="[^"]*(?<![\w-])btn(?![\w-])/g,
    inlineVisualStyle: new RegExp(`\\bstyle="[^"]*(?<![\\w-])${VISUAL}\\s*:|\\bstyle:${VISUAL}[=\\s/>]`, 'g'),
    rawFormatter: /\.(?:toLocaleString|toFixed)\(/g,
    adHocSvg: /<svg\b/g,
  };
  // Where a rule's element is the point: the primitives, and the figure and chart kits.
  const OWNS: Record<string, RegExp> = { adHocSvg: /^(?:lib\/primitives|components\/(?:figure|viz|drill|history))\// };
  const strip = (s: string) => s.replace(/<!--[\s\S]*?-->/g, '').replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');
  const scanned = files.filter((f) => f.rel.endsWith('.svelte') && !f.rel.startsWith('lib/primitives/') && !PORT.test(f.rel));
  const count = (rule: string, body: string) => (strip(body).match(RULES[rule]) ?? []).length;
  const found = (rule: string) => Object.fromEntries(scanned
    .filter((f) => !OWNS[rule]?.test(f.rel))
    .map((f) => [f.rel, count(rule, f.body)] as const).filter(([, n]) => n > 0));

  for (const rule of Object.keys(RULES)) {
    it(`${rule}: no new offender, and the allowlist only shrinks`, () => {
      const have = found(rule);
      const listed = COHESION_ALLOWLIST[rule] ?? {};
      const fresh = Object.entries(have).filter(([f, n]) => n > (listed[f] ?? 0)).map(([f, n]) => `${f}: ${n} (listed ${listed[f] ?? 0})`);
      const stale = Object.entries(listed).filter(([f, n]) => (have[f] ?? 0) < n).map(([f, n]) => `${f}: ${have[f] ?? 0} (listed ${n})`);
      expect(fresh, `${rule}: use the shared primitive in lib/primitives (or a token, or a formatter)`).toEqual([]);
      expect(stale, `${rule}: lower these in cohesionAllowlist.ts`).toEqual([]);
    });
  }

  it('the rules catch what they name', () => {
    const n = (rule: string, s: string) => count(rule, s);
    expect(n('nativeSelect', '<select value={v}><option>a</option></select>')).toBe(1);
    expect(n('nativeSelect', '<!-- a native <select> is gone -->')).toBe(0);
    expect(n('datalist', '<datalist id="x"></datalist>')).toBe(1);
    expect(n('rawSearchInput', '<input class="input" type="search" bind:value={q} />')).toBe(1);
    expect(n('rawSearchInput', '<SearchField bind:value={q} />')).toBe(0);
    expect(n('buttonLookalike', '<a class="btn btn-sm" href={u}>Open</a>')).toBe(1);
    expect(n('buttonLookalike', '<button type="button" class="btn-ghost x">x</button>')).toBe(0);
    expect(n('buttonLookalike', '<Button size="sm" href={u}>Open</Button>')).toBe(0);
    expect(n('inlineVisualStyle', '<p style="margin-top:12px">x</p>')).toBe(1);
    expect(n('inlineVisualStyle', '<i style:color={c}></i>')).toBe(1);
    expect(n('inlineVisualStyle', '<i style:left={`${x}px`} style="width: 40%"></i>')).toBe(0);
    expect(n('rawFormatter', '{n.toFixed(1)} and {d.toLocaleString()}')).toBe(2);
    expect(n('adHocSvg', '<svg viewBox="0 0 4 4"></svg>')).toBe(1);
  });

  it('names real files in the allowlist', () => {
    for (const [rule, byFile] of Object.entries(COHESION_ALLOWLIST)) {
      expect(Object.keys(RULES), rule).toContain(rule);
      for (const rel of Object.keys(byFile)) expect(files.some((f) => f.rel === rel), `${rule}: ${rel}`).toBe(true);
    }
  });

  it('keeps Listbox the one dropdown: themed, keyboard and ARIA complete', () => {
    const lb = files.find((f) => f.rel === 'lib/primitives/Listbox.svelte')!.body;
    for (const need of ['aria-haspopup="listbox"', 'role="listbox"', 'role="option"', 'aria-activedescendant', 'aria-expanded', 'Escape:', "'ArrowDown'", 'var(--z-dropdown)']) {
      expect(lb, need).toContain(need);
    }
  });
});

// #600 P37a (amendment 2026-11-24): every element that asks a person to act shows its
// next command with an Agent prompt beside it. A file whose markup reads a next command
// (a nextAction, a .cli or a .cmd) renders AgentPrompt, or NextActionLink, which does.
describe('every next command has its Agent prompt', () => {
  // Says where the same answer lives, asks nothing of a person.
  const NOT_AN_ASK = new Set(['components/ListPage.svelte', 'components/AgentPrompt.svelte', 'components/NextActionLink.svelte']);
  const markup = (body: string) => body.replace(/<script[\s\S]*?<\/script>/g, '').replace(/<style[\s\S]*?<\/style>/g, '').replace(/<!--[\s\S]*?-->/g, '');
  const asks = (body: string) => /\{[^}]*(?:nextAction|\.cli|\.cmd)\b[^}]*\}/.test(markup(body));
  const answers = (body: string) => /<(?:AgentPrompt|NextActionLink)\b/.test(body);

  it('finds the asks, so the rule is not vacuous', () => {
    expect(files.filter((f) => f.rel.endsWith('.svelte') && asks(f.body)).length).toBeGreaterThan(5);
  });

  it('renders AgentPrompt wherever a next command shows', () => {
    const bad = files.filter((f) => f.rel.endsWith('.svelte') && !NOT_AN_ASK.has(f.rel) && !isLegacyFile(f.rel) && asks(f.body) && !answers(f.body)).map((f) => f.rel);
    expect(bad, 'render <AgentPrompt goal=… cli=… /> beside the next command').toEqual([]);
  });

  it('catches a bare next command and lets an answered one through', () => {
    expect(asks('<p>Next: {item.nextAction.cli}</p>') && !answers('<p>Next: {item.nextAction.cli}</p>')).toBe(true);
    expect(answers('<p>{r.cmd} <AgentPrompt goal="x" cli={r.cmd} /></p>')).toBe(true);
    expect(asks('<script>const c = a.cli;</script><p>none</p>')).toBe(false);
  });
});

describe('the ported dashboard (#600)', () => {
  const port = files.filter((f) => PORT.test(f.rel) && f.rel.endsWith('.svelte'));
  it('scans the port', () => expect(port.length).toBeGreaterThan(5));
  // Svelte's templating escapes every API string; a raw-HTML block would let one through, so the port has none.
  it('renders no raw HTML', () => expect(port.filter((f) => /\{@html\b/.test(f.body)).map((f) => f.rel)).toEqual([]));
});

// noHandWrittenBlockValidation (#600, M10b; the building-block system): a block parameter's control comes from its
// input_schema through SchemaForm, and POST /api/block/check judges its value. No other port file gives a control a bound
// or reads one to judge a value; the catalog's adapter (offerings.ts) only turns the API's parameters into that schema
// and the cards' figures.
describe('noHandWrittenBlockValidation', () => {
  const port = files.filter((f) => PORT.test(f.rel) && !/\.test\.ts$/.test(f.rel));
  const OWN = new Set(['app/kit/SchemaForm.svelte', 'app/data/api/offerings.ts']);
  const BOUND_ATTR = /<(?:input|select|textarea)\b[^>]*\s(?:min|max|pattern|minlength|maxlength)=/;
  const BOUND_READ = /\.(?:minimum|maximum|exclusiveMinimum|exclusiveMaximum|minLength|maxLength)\b|\.p\??\.pattern\b/;
  const bad = (body: string) => BOUND_ATTR.test(body) || BOUND_READ.test(body);
  it('catches a bound on a control and a bound read to judge a value', () => {
    expect([bad('<input name="p.x" min={t.range?.[0]}>'), bad('if (n > p.maximum) return out()'), bad('<input name="q">')]).toEqual([true, true, false]);
  });
  it('gives no control a bound and reads none outside SchemaForm and the catalog adapter', () => {
    expect(port.some((f) => f.rel === 'app/kit/SchemaForm.svelte' && bad(f.body))).toBe(true);
    expect(port.filter((f) => !OWN.has(f.rel) && bad(f.body)).map((f) => f.rel)).toEqual([]);
  });
});

describe('the ported dashboard data layer (#600, M3)', () => {
  const port = files.filter((f) => PORT.test(f.rel));
  // the raw network and backend path rules of the first describe scan every file under src/, the port's data layer included
  it('is under the backend-access rules', () => expect(port.some((f) => f.rel === 'app/data/live.svelte.ts')).toBe(true));
  // the suite's globals are written in one place, so a page never grows a hidden window API
  it('writes window globals only in hooks.ts', () => {
    const W = /\b(?:window|globalThis|self)\s*\.\s*[\w$]+\s*=(?!=)|Object\.assign\(\s*(?:window|globalThis)\b/;
    expect(port.filter((f) => f.rel !== 'app/hooks.ts' && W.test(f.body)).map((f) => f.rel)).toEqual([]);
  });
  // each area is its own chunk, loaded by the router before its page renders
  it('imports area views only through import() in router.ts', () => {
    const stat = /\bimport\s[^;(]*?from\s+['"][^'"]*\/views\//;
    const dyn = /\bimport\(\s*['"][^'"]*\/views\//;
    expect(port.filter((f) => stat.test(f.body) || (f.rel !== 'app/router.ts' && dyn.test(f.body))).map((f) => f.rel)).toEqual([]);
  });
  // no seed in production: the mockup's generators, random source, id arithmetic and its invented names stay out of the port
  it('holds no seed data', () => {
    const SEED = /\brng\(|Math\.random|\.id %|\bgenerate\(|acme\.io|alice@|\b(?:invoices|payments-reconciler-2|shipping-quote-3|github-2|payments-edge|sven\.T|us-west|team-billing|kafka-topic|go-http-postgres|promote-billing)\b/;
    expect(port.filter((f) => SEED.test(f.body)).map((f) => f.rel)).toEqual([]);
  });
});

/**
 * Agent parity (Amendment A11): every operation a view calls through the
 * generated SDK has an agent path in internal/cli/testdata/agent-paths.yaml,
 * the map TestEveryUIOperationHasAnAgentPath holds to the dashboard OpenAPI
 * and the MCP tools. A view cannot call an endpoint the map does not know.
 */
describe('agent parity', () => {
  const spec = JSON.parse(readFileSync(join(SRC, 'lib/generated/openapi.json'), 'utf8')) as {
    paths: Record<string, Record<string, { operationId?: string }>>;
  };
  const mapped = new Set(
    readFileSync(join(process.cwd(), '../../../internal/cli/testdata/agent-paths.yaml'), 'utf8')
      .split('\n')
      .map((l) => /^([a-z][a-z0-9-]*):/.exec(l)?.[1])
      .filter((id): id is string => !!id),
  );
  const CALL = /\.(GET|POST|PUT|PATCH|DELETE)\(\s*['"`]([^'"`]+)['"`]/g;

  it('uiCallsOnlyMappedOperations', () => {
    const calls = files.flatMap((f) => [...f.body.matchAll(CALL)].map((m) => ({ rel: f.rel, method: m[1].toLowerCase(), path: m[2] })));
    expect(calls.length).toBeGreaterThan(20);
    const offenders = calls
      .map((c) => ({ ...c, id: spec.paths[c.path]?.[c.method]?.operationId }))
      .filter((c) => !c.id || !mapped.has(c.id))
      .map((c) => `${c.rel}: ${c.method.toUpperCase()} ${c.path} (${c.id ?? 'no operation'})`);
    expect(offenders, 'operations a view calls with no agent path in internal/cli/testdata/agent-paths.yaml').toEqual([]);
  });
});

// Svelte drops the spaces that open or close a block's text ({#if x} · y renders "x· y", M12d). svelte.config.js keeps the
// spaces written on one line beside a block tag, once for every file, so a view writes its copy as the mockup does.
describe('no copy space lost at a block edge', () => {
  it('keeps the spaces beside a block tag and leaves layout whitespace to Svelte', async () => {
    const { preprocess, compile } = await import('svelte/compiler');
    // @ts-expect-error — the config is plain JavaScript with no declaration file
    const { keepBlockSpace } = await import('../../svelte.config.js');
    const src = `<b>{a}</b>{#if a} · {a}{/if}{#if a}<b>p</b> · {/if}{#each [a] as c, i (c)}{#if i}, {/if}{c} {/each}{#if a}\n  <b>q</b>\n{/if}{#if a} <i>r</i>{/if}`;
    const out = compile((await preprocess(src, keepBlockSpace)).code, { generate: 'server' }).js.code;
    for (const t of ['--> · ${', '<b>p</b> · `', '-->, `', '(c)} `', '--><b>q</b>`', '--><i>r</i>`']) expect(out).toContain(t);
  }, 30000); // the compiler import is slow on a loaded runner
});
