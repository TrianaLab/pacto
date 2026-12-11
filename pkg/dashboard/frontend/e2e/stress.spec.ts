import { test, expect, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { loaded } from './page';
import { overlapCheck } from './iso-overlap';
import { whitespaceCheck, oneOfEachFamily } from './whitespace';
import { itemPk } from '../src/app/data/api/findings';

// The cardinality stress harness (#600 M13b2, maintainer 2026-12-05): every route of the use-case catalog
// (e2e-functional/use-cases.yaml, opened at its e2e-functional/route-map.yaml address, the story's own names) at 1440 and
// 390, on the WASM demo grown by its one multiplier (?scale=, examples/demo/source_scale.go) at x1, x10, x100 and x1000.
// Per route and width:
//   - nothing overlaps, no text is clipped without an ellipsis and its full value on hover or focus, and the page never
//     scrolls sideways: the detector suite's own detectors (e2e-functional/vqa-detect.js), their
//     overlap, overflow and truncation families;
//   - no list draws more than MAX_ITEMS at once (it pages, groups or virtualises), and no read is asked twice;
//   - every read the server paged, whatever page size it asked, states its true total in a list's label (a limit=1 facts
//     read and an answer that holds its whole collection are not paged);
//   - the route draws within ROUTE_BUDGET at x100 and below where the spec runs alone (the scale leg on CI);
//   - no console error and no page error;
//   - every isometric stage on the route (#600 M15e) passes the isometric overlap check: no label, conduit label,
//     platform name or control overlaps another or is clipped (e2e/iso-overlap.ts);
//   - no fitted drawing or open drill is mostly empty space, and a drill that names findings opens with its cause and
//     next step on screen (e2e/whitespace.ts, #600 M15o). Each level also opens one drill per finding family.
// One test per level, so the scale leg shards by level (ci.yml dashboard-e2e). The fleet view's paint and layout budgets
// at 400 and 3000 generated services (the former fleet-map-scale.spec.ts) run here too, on the same multiplier.
// STRESS_LEVELS=1,10 narrows the levels locally.

const FULL = !!process.env.PACTO_LAYOUT_FULL;
const ASSERT = FULL || process.env.PW_LEG === 'scale';
const LEVELS = (process.env.STRESS_LEVELS || '1,10,100,1000').split(',').map(Number);
const WIDTHS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
// First meaningful paint after a route change, in ms, asserted at x100 and below.
const ROUTE_BUDGET = 2500;
// The largest list a page may draw at once; past it, it pages, groups or virtualises.
const MAX_ITEMS = 200;
// The detector families that cardinality breaks: boxes on boxes, sideways scroll, clipped text, content spilling
// out of its card or cut by its scroller.
const VQA = new Set(['overlap', 'hscroll', 'xscroll', 'trunc-no-title', 'outside-card', 'scroll-cut']);
const DETECT = readFileSync(join(process.cwd(), 'e2e-functional', 'vqa-detect.js'), 'utf8');

interface RouteEntry { id: string; dashboard: string }
const PARITY = load(readFileSync(join(process.cwd(), 'e2e-functional', 'route-map.yaml'), 'utf8')) as { routes: RouteEntry[] };
const CATALOG = load(readFileSync(join(process.cwd(), 'e2e-functional', 'use-cases.yaml'), 'utf8')) as { usecases: { routes?: string[] }[] };
const USED = new Set(CATALOG.usecases.flatMap((u) => u.routes ?? []));
// the isometric neighbourhood at its extremes (#600 M15n2): a fan-in service (api-gateway, the most callers in the story) and
// a fan-out one (orders-service), each also with one more hop drawn
// and the one fleet view (#600 M15n3) on every Group by, whole and focused, on Home and on a service page
const ISO: RouteEntry[] = [{ id: 'iso-fan-in', dashboard: '#/services/api-gateway' }, { id: 'iso-fan-out', dashboard: '#/services/orders-service' },
  ...['domain', 'team', 'env'].flatMap((g) => [{ id: `fleet-${g}`, dashboard: `#/?show=all&group=${g}` }, { id: `fleet-${g}-focus`, dashboard: `#/?show=all&group=${g}&focus=payments-service` }, { id: `fleet-svc-${g}`, dashboard: `#/services/api-gateway?group=${g}` }])];
// from x10 the demo generates a fan-in that grows with the level (examples/demo source_scale.go fanin): its hub's neighbourhood
const FAN_IN: RouteEntry = { id: 'iso-fan-in-generated', dashboard: '#/services/scale-fan-in-hub' };
ISO.push(FAN_IN);
const ROUTES = [...PARITY.routes.filter((r) => USED.has(r.id)), ...ISO];

test('every route of the use-case catalog has an address to open', () => {
  const known = new Set(PARITY.routes.map((r) => r.id));
  expect([...USED].filter((id) => !known.has(id))).toEqual([]);
});

// The live poll and the engine's refresh empty the cache and let every view ask again (see readProblems).
const POLLS = new Set(['GET /api/fleet/overview', 'GET /api/delivery/inbox?limit=1', 'EVENT pacto:refresh']);
type Served = { path: string; start: number; end: number; total?: number };
type Win = Window & { __pactoReady?: Promise<void>; __served?: Served[]; __vqa?: () => { cat: string; el: string; msg: string }[] };

/** Records every API path the app asks where boot.js routes it (Playwright never sees a wasm-served fetch), with the
 *  total a paged read states. */
function recordServed() {
  const w = window as unknown as Win & { __pactoServe?: unknown };
  type Res = { status: number; body: string };
  type Serve = (...a: unknown[]) => Promise<Res>;
  let real: Serve | null = null;
  w.__served = [];
  window.addEventListener('pacto:refresh', () => { const at = performance.now(); w.__served!.push({ path: 'EVENT pacto:refresh', start: at, end: at }); });
  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() {
      if (!real) return undefined;
      return (...a: unknown[]) => {
        const rec: Served = { path: `${String(a[0])} ${String(a[1])}`, start: performance.now(), end: 0 };
        w.__served!.push(rec);
        return Promise.resolve(real!(...a)).then((res) => {
          if (/[?&](limit|cursor)=/.test(String(a[1])) && res?.status === 200) {
            try {
              const d = JSON.parse(res.body);
              const t = d?.total ?? d?.meta?.total ?? d?.page?.total;
              // Owed only by a read the server paged: an answer that holds its whole collection (total <= the items it
              // carries) gives the page every item, and what the page counts may rightly differ from the read's total
              // (problems without their notes, a tally by severity). A limit=1 read asks for the answer's facts (its
              // facets, a tally, the newest record), never a list. Every other page size, however small (a top eight,
              // the six newest events), is a list that states its true total. Recorded in the plan, M13b3 decisions.
              const got = Math.max(0, ...Object.values(d ?? {}).filter(Array.isArray).map((x) => (x as unknown[]).length));
              if (typeof t === 'number' && t > got && !/[?&]limit=1(&|$)/.test(String(a[1]))) rec.total = t;
            } catch { /* not JSON */ }
          }
          return res;
        }).finally(() => { rec.end = performance.now(); });
      };
    },
    set(v: Serve) { real = v; },
  });
}

/** listProblems names every list in the view that draws more than MAX_ITEMS items at once. */
async function listProblems(page: Page): Promise<string[]> {
  return page.evaluate((max) => {
    const out: string[] = [];
    for (const el of document.querySelectorAll('main .view.on ul, main .view.on ol, main .view.on [role="list"], main .view.on [role="grid"], main .view.on tbody, main .view.on svg g')) {
      const n = [...el.children].filter((c) => (c as HTMLElement).offsetParent !== null || c instanceof SVGElement).length;
      if (n > max) out.push(`<${el.tagName.toLowerCase()} ${el.getAttribute('aria-label') ?? el.className}> draws ${n} items at once`);
    }
    return out;
  }, MAX_ITEMS);
}

// The elements that label a list: its heading, fold, caption, pager, the link or button that opens the rest, a figure's
// term and value (dt, dd) and the count beside a title. A list's own rows never state its total, so their text is not read.
const LABELS = 'h1,h2,h3,h4,h5,h6,summary,caption,legend,label,th,dt,dd,button,a,[role="heading"],[role="status"],.pager,.more,.count,.n,.cnt,.sub,.k';

/** totalProblems: every read the server paged states its true total in an element that labels a list (LABELS, or an
 *  aria-label), shown, as a whole number: 12 is never read off 120, 2026-12-01, 09:12 or 1.2k. The page's text and the reads are taken
 *  in one task, so a live refresh between them cannot pair one answer with another's text, and a read asked again (the
 *  demo's promoter refreshes every 9 s) owes only its newest answer. */
async function totalProblems(page: Page, mark: number): Promise<string[]> {
  const { labels, served } = await page.evaluate(({ m, sel }) => {
    const shown = (el: Element) => (el as HTMLElement).offsetParent !== null || el.closest('details') !== null;
    const out: string[] = [];
    for (const el of document.querySelectorAll(sel)) if (shown(el)) out.push((el as HTMLElement).innerText ?? el.textContent ?? '');
    // a hidden element's label states nothing to anyone: only a shown element's aria-label counts
    for (const el of document.querySelectorAll('[aria-label]')) if (shown(el)) out.push(el.getAttribute('aria-label') ?? '');
    return { labels: out, served: (window as unknown as Win).__served!.slice(m) };
  }, { m: mark, sel: LABELS });
  const newest = new Map(served.filter((r) => r.end).map((r) => [r.path, r]));
  const out: string[] = [];
  for (const r of newest.values()) {
    if (r.total === undefined || POLLS.has(r.path)) continue;
    const n = r.total;
    const forms = [String(n), n.toLocaleString('en-US'), `${Math.round(n / 1000)}k`, `${(n / 1000).toFixed(1)}k`, `${Math.round(n / 1000)}K`, `${(n / 1000).toFixed(1)}K`];
    const whole = forms.map((f) => new RegExp(`(^|[^\\d.,:/-])${f.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![\\d]|[.,:/-]\\d)`));
    if (!labels.some((t) => whole.some((re) => re.test(t)))) out.push(`${r.path} answers a total of ${n} that no list label states`);
  }
  return [...new Set(out)];
}

/** quiet waits until every read has answered and the app asks nothing new for half a second. */
async function quiet(page: Page): Promise<void> {
  const count = () => page.evaluate(() => {
    const all = (window as unknown as Win).__served!;
    return all.some((r) => !r.end) ? -all.length : all.length;
  });
  let last = await count();
  for (let held = 0, i = 0; held < 2 && i < 40; i++) {
    await page.waitForTimeout(250); // the sampling interval, not a guess at an end
    const now = await count();
    held = now === last && now >= 0 ? held + 1 : 0;
    last = now;
  }
}

/** readProblems: no read asked twice in one route change, until the first poll empties the cache. */
function readProblems(served: Served[]): string[] {
  const out = new Set<string>();
  const seen = new Set<string>();
  for (const { path: p } of served) {
    if (POLLS.has(p)) break;
    if (!p.startsWith('GET ')) continue;
    if (seen.has(p)) out.add(`${p} asked twice`);
    seen.add(p);
  }
  return [...out];
}

/** geometryProblems: the detectors' cardinality families, the list bound and the isometric overlap check, at the
 *  current width. */
async function geometryProblems(page: Page, width: number): Promise<string[]> {
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  const vqa = await page.evaluate(() => (window as unknown as Win).__vqa?.() ?? []);
  const iso = await overlapCheck(page);
  const ws = await whitespaceCheck(page);
  return [...vqa.filter((f) => VQA.has(f.cat)).map((f) => `${width}: ${f.cat} ${f.el}: ${f.msg}`), ...(await listProblems(page)).map((p) => `${width}: ${p}`), ...iso.problems.map((p) => `${width}: isometric ${p}`), ...ws.map((p) => `${width}: whitespace ${p}`)];
}

// the whole fleet reads at its default fit (#600 M15r item 9): the unfocused fleet view is never drawn at lod-far, and its
// platform names and model plates are drawn, however many services the fleet holds
async function fleetReadable(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const w = document.querySelector('main .view.on #mapwrap');
    const svg = w?.querySelector('.iso-svg');
    if (!w || !svg || w.getAttribute('data-focus')) return [];
    const shown = (sel: string) => [...svg.querySelectorAll(sel)].some((e) => getComputedStyle(e).display !== 'none' && (e as SVGGraphicsElement).getBBox().width > 0);
    const out: string[] = [];
    if (svg.classList.contains('lod-far')) out.push('the whole fleet fits at lod-far: its names and plates are hidden');
    if (svg.querySelector('.iso-n') && !shown('.iso-n .pl')) out.push('the whole fleet draws no model plate at its default fit');
    return out;
  });
}

const TIMEOUT: Record<number, number> = { 1: 1_200_000, 10: 1_200_000, 100: 1_800_000, 1000: 3_600_000 };

for (const level of LEVELS) {
  test(`every use-case route holds at x${level}`, async ({ page }) => {
    test.setTimeout(TIMEOUT[level] ?? 3_600_000);
    const errors: string[] = [];
    page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
    page.on('pageerror', (e) => errors.push(e.message));
    await page.setViewportSize(WIDTHS[0]);
    await page.addInitScript(recordServed);
    await page.addInitScript(DETECT);
    const t0 = Date.now();
    await page.goto(`/index.html?live=0&scale=${level}#/`);
    await page.evaluate(() => (window as unknown as Win).__pactoReady);
    const boot = Date.now() - t0;
    await loaded(page);
    const report: string[] = [`x${level}: snapshot build and boot ${boot} ms`];
    const failures: string[] = [];
    for (const e of ROUTES.filter((r) => r !== FAN_IN || level > 1)) {
      await test.step(e.id, async () => {
        // the route before may still be reading: a live refresh during its geometry checks re-reads it in stages, and a
        // read it issues after this mark would be counted against this route
        await quiet(page);
        const mark = await page.evaluate(() => (window as unknown as Win).__served!.length);
        const errMark = errors.length;
        const start = Date.now();
        await page.evaluate((h) => { location.hash = h; }, e.dashboard);
        let drawn = -1;
        try {
          await loaded(page);
          drawn = Date.now() - start;
        } catch {
          failures.push(`${e.id} (${e.dashboard}): never finished drawing`);
        }
        await quiet(page);
        const served = await page.evaluate((m) => (window as unknown as Win).__served!.slice(m), mark);
        const totals = await totalProblems(page, mark);
        const problems = [
          ...(await geometryProblems(page, WIDTHS[0].width)),
          ...(await fleetReadable(page)),
          ...totals,
          ...readProblems(served),
        ];
        if (ASSERT && level <= 100 && drawn > ROUTE_BUDGET) problems.push(`drew in ${drawn} ms, budget ${ROUTE_BUDGET} ms`);
        await page.setViewportSize(WIDTHS[1]);
        problems.push(...(await geometryProblems(page, WIDTHS[1].width)));
        await page.setViewportSize(WIDTHS[0]);
        // one more hop, where the drawing offers it, holds the same checks
        const far = page.locator('main .view.on .iso-stage [data-iso-far]').first();
        if (ISO.includes(e) && (await far.count())) { await far.click(); problems.push(...(await geometryProblems(page, WIDTHS[0].width)).map((p) => `one more hop: ${p}`)); await far.click(); }
        problems.push(...errors.slice(errMark).map((m) => `console error: ${m.slice(0, 200)}`));
        report.push(`${e.id}: drawn in ${drawn} ms, ${served.length} reads`);
        for (const p of problems) failures.push(`${e.id} (${e.dashboard}): ${p}`);
      });
    }
    // Explain cause at this size: one drill per finding family, at both widths
    await test.step('drills', async () => {
      await page.evaluate(() => { location.hash = '#/'; });
      await loaded(page);
      for (const it of await oneOfEachFamily(page)) {
        const key = itemPk(it);
        await page.evaluate((k) => { location.hash = `#/?drill=${encodeURIComponent(k)}`; }, key);
        try { await expect(page.locator('.drill .lede').first()).toBeVisible({ timeout: 15_000 }); } catch { failures.push(`drill ${key}: never opened`); continue; }
        await quiet(page);
        const problems = [...(await geometryProblems(page, WIDTHS[0].width))];
        await page.setViewportSize(WIDTHS[1]);
        problems.push(...(await geometryProblems(page, WIDTHS[1].width)));
        await page.setViewportSize(WIDTHS[0]);
        for (const p of problems) failures.push(`drill ${key}: ${p}`);
      }
      await page.evaluate(() => { location.hash = '#/'; });
    });
    const timing = report.join('\n');
    console.log(timing);
    test.info().annotations.push({ type: 'timing', description: timing });
    expect(failures, failures.join('\n')).toEqual([]);
  });
}

// The fleet view at real sizes (509-S12, AC12; #600 M11, M15n3): the story grown by N generated services
// (?scale=services:N) on the full-screen view (#/graph), on every Group by: no refusal, the drawing reads the first page
// of the groups it draws only (never every node), passes the isometric checks, and its first paint after ready and its
// p95 layout time stay within their budgets where the spec runs alone; PACTO_LAYOUT_FULL=1 adds 10000. The engine's
// snapshot build in wasm is logged, never asserted.
const MAP_SIZES = FULL ? [400, 3000, 10000] : [400, 3000];
// First paint after ready and p95 layout of the whole-fleet drawing, in ms.
const MAP_BUDGET: Record<number, { paint: number; frame: number }> = { 3000: { paint: 1500, frame: 30 }, 10000: { paint: 3000, frame: 40 } };
type Stat = { n: number; p50: number; p95: number; max: number } | null;
type Hooks = { bench: (runs?: number) => { all: Stat } | null };
type MapWin = Win & { __perf?: Hooks };

for (const n of MAP_SIZES) {
  test(`the fleet view draws the story grown by ${n} generated services`, async ({ page }) => {
    test.setTimeout(900_000);
    await page.addInitScript(recordServed);
    const t0 = Date.now();
    await page.goto(`/index.html?scale=services:${n}#/graph`);
    await page.evaluate(() => (window as unknown as Win).__pactoReady);
    const ready = Date.now();
    const st = page.locator('#mapwrap .graph > .iso-stage');
    await expect(st.locator('svg.iso-svg .iso-n').first()).toBeAttached({ timeout: 120_000 });
    const paint = Date.now() - ready;
    await expect(page.locator('#mapwrap').getByRole('alert'), 'the view never refuses a fleet').toHaveCount(0);
    const problems: string[] = [];
    for (const g of ['domain', 'team', 'env']) {
      await page.evaluate((q) => { location.hash = `#/graph?group=${q}`; }, g);
      await expect(page.locator('#mapwrap')).toHaveAttribute('data-group', g === 'env' ? 'environment' : g);
      await quiet(page);
      problems.push(...(await overlapCheck(page)).problems.map((p) => `${g}: ${p}`));
      const pages = await page.evaluate(() => (window as unknown as Win).__served!.filter((s) => s.path.startsWith('GET /api/fleet/map/nodes') && /[?&]limit=120\b/.test(s.path)).length);
      expect(pages, `${g}: the view reads one page of each drawn group`).toBeGreaterThan(0);
    }
    const unbounded = await page.evaluate(() => (window as unknown as Win).__served!.filter((s) => s.path.startsWith('GET /api/fleet/map/nodes') && !/[?&]limit=120\b/.test(s.path)).map((s) => s.path));
    expect(unbounded, 'no read of every node of a group').toEqual([]);
    const b = await page.evaluate(() => (window as unknown as MapWin).__perf!.bench(48));
    const p95 = b?.all?.p95 ?? 0;
    const timing = `services:${n}: snapshot build and boot ${ready - t0} ms, first fleet view paint ${paint} ms after ready, layout p95 ${p95.toFixed(1)} ms`;
    console.log(timing);
    test.info().annotations.push({ type: 'timing', description: timing });
    expect(problems, problems.join('\n')).toEqual([]);
    const budget = MAP_BUDGET[n];
    if (ASSERT && budget) {
      expect(paint, `first fleet view paint at ${n} services`).toBeLessThanOrEqual(budget.paint);
      expect(p95, `p95 layout at ${n} services`).toBeLessThanOrEqual(budget.frame);
    }
  });
}
