import { test, expect, type Page } from '@playwright/test';
import { mkdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { layoutProblems, loaded } from './layoutGate';

// Every view at real volume (#600 P34, issue amendment 2026-11-18): the demo serves a
// generated fleet (?fleet=N, internal/fleetgen) and every route of views.yaml opens on
// it after the engine is ready, the way a reader moves between pages. Per route: no
// "too many to draw" refusal, no G1 layout problem (overlaps, truncation without a
// title), no list drawn past 200 items (a list that can grow pages or aggregates), no
// page-level sideways scroll at 390px, at most one related read and no read asked twice
// (one request per figure), and the route change within its budget. Every PR runs 3000
// in the scale leg (make test-browser PW_LEG=scale, alone on one worker);
// PACTO_LAYOUT_FULL=1 (nightly and the Version PR) adds 10000 and saves a screenshot of
// every route there. The engine's snapshot build in wasm is the demo engine, not the
// product path: it is logged, never asserted.
test.describe.configure({ mode: 'serial' });

const FULL = !!process.env.PACTO_LAYOUT_FULL;
const SIZES = FULL ? [3000, 10000] : [3000];
// Wall-clock budgets hold only where the spec runs alone.
const ASSERT = FULL || process.env.PW_LEG === 'scale';
// Route change after the engine is ready, in ms.
const ROUTE_BUDGET: Record<number, number> = { 3000: 1000, 10000: 2000 };
// The largest list a page may draw at once; past it, it pages, groups or virtualizes.
const MAX_ITEMS = 200;

interface RouteEntry { id: string; kind: string; view?: string; url?: string; host?: string; added?: string }
const VIEWS = load(readFileSync(join(process.cwd(), 'views.yaml'), 'utf8')) as { entries: RouteEntry[] };

// The routes views.yaml lists with no demo URL (added by the redesign), and the ones
// whose demo URL names the narrative's entities, opened here on the generated fleet's own.
const ADDED: Record<string, string> = {
  'route.changes': '#/fleet/changes/{pairService}?old={oldRevision}&new={newRevision}',
  'route.me': '#/me',
  'route.fleet-feed': '#/fleet/feed',
  'route.glossary': '#/glossary',
  'route.person': '#/fleet/people/{person}',
  'route.cluster': '#/fleet/clusters/{cluster}',
  'route.delivery-stage': '#/delivery/stages/{stageNamespace}/{stage}',
  'route.metrics-runs': '#/metrics/runs',
  'route.entity.revision.compare': '#/fleet/revisions/{newRevision}?compare={oldRevision}..{newRevision}',
  'route.build': '#/build',
};
// Route entries this spec does not open, each with why.
const NOT_HERE: Record<string, string> = {
  'route.repository': 'the repository kind waits for 508-S9 (R-15); rechecked in P39',
  'route.welcome': 'no route of its own: #/build is the first-run entry',
  'route.settings': 'built by 511-S9 P15, after #600',
};

// Routes whose route change may pass the budget, each with why. Every other route fits.
const KNOWN_SLOW: Record<string, string> = {
  'route.changes': 'the impact projection (POST /api/fleet/impact) resolves both bundles and diffs them; it is budgeted by the pacto_impact row, not as a page read',
};

// The read the app polls with (App.svelte), after which every view may ask again.
const POLL = 'GET /api/fleet/overview';
type Served = { path: string; start: number; end: number };
type Win = Window & { __pactoReady?: Promise<void>; __served?: Served[] };

/** Records every API path the app asks, where boot.js routes it (Playwright's interception
 *  never sees a wasm-served fetch). */
function recordServed() {
  const w = window as unknown as Win & { __pactoServe?: unknown };
  type Serve = (...a: unknown[]) => unknown;
  let real: Serve | null = null;
  w.__served = [];
  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() {
      if (!real) return undefined;
      return (...a: unknown[]) => {
        const rec: Served = { path: `${String(a[0])} ${String(a[1])}`, start: performance.now(), end: 0 };
        w.__served!.push(rec);
        return Promise.resolve(real!(...a)).finally(() => { rec.end = performance.now(); });
      };
    },
    set(v: Serve) { real = v; },
  });
}

/** keys are the generated fleet's entities the route URLs name, read from the API. */
async function keys(page: Page): Promise<Record<string, string>> {
  return page.evaluate(async () => {
    const get = async (p: string) => { const r = await fetch(p); return r.ok ? r.json() : {}; };
    const out: Record<string, string> = {};
    const first = async (kind: string) => ((await get(`/api/fleet/entities?kinds=${kind}&limit=1`)).entities || [])[0]?.key || '';
    for (const k of ['service', 'target', 'owner', 'source', 'domain', 'offering', 'external']) out[k] = await first(k);
    out.revision = await first('revision');
    // Two revisions of one service, so compare and Change analysis open on an answer.
    const many = await get('/api/fleet/entities?kinds=revision&limit=500');
    const by = new Map<string, string[]>();
    for (const e of many.entities || []) {
      const svc = String(e.key).split('@')[0];
      if (svc) by.set(svc, [...(by.get(svc) ?? []), e.key]);
    }
    const pair = [...by.values()].find((ks) => ks.length > 1) ?? [];
    [out.newRevision, out.oldRevision] = pair;
    out.pairService = pair.length ? pair[0].split('@')[0] : '';
    const srcs = await get('/api/fleet/entities?kinds=source&limit=1');
    const c = (srcs.meta?.clusters || [])[0];
    out.cluster = c?.id || c?.name || '';
    const team = await get(`/api/fleet/team?owner=${encodeURIComponent(out.owner)}`);
    const m = (team.members || [])[0];
    out.person = m?.identity || m?.email || '';
    const st = ((await get('/api/delivery/environments')).environments || [])[0];
    out.stageNamespace = st?.namespace || '';
    out.stage = st?.stage || '';
    return out;
  });
}

/** listProblems names every list in main that draws more than MAX_ITEMS items at once. */
async function listProblems(page: Page): Promise<string[]> {
  return page.evaluate((max) => {
    const out: string[] = [];
    for (const el of document.querySelectorAll('main ul, main ol, main [role="list"], main [role="grid"], main tbody, main svg g')) {
      const n = [...el.children].filter((c) => (c as HTMLElement).offsetParent !== null || c instanceof SVGElement).length;
      if (n > max) out.push(`<${el.tagName.toLowerCase()} ${el.getAttribute('aria-label') ?? el.className}> draws ${n} items at once`);
    }
    return out;
  }, MAX_ITEMS);
}

/** quiet waits until every read has answered and the app asks nothing new for half a
 *  second, so the next route is timed on its own reads. */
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

/** readProblems: at most one related read and no read asked twice in one route change.
 *  The app's poll (its overview read) lets every view ask again, so a read is counted
 *  twice only between two polls. */
function readProblems(paths: string[]): string[] {
  const out = new Set<string>();
  let seen = new Set<string>();
  let related = 0;
  for (const p of paths) {
    if (p === POLL) { seen = new Set(); related = 0; continue; }
    if (p.includes('/api/fleet/related') && ++related > 1) out.add(`${related} related reads`);
    if (!p.startsWith('GET ')) continue;
    if (seen.has(p)) out.add(`${p} asked twice`);
    seen.add(p);
  }
  return [...out];
}

for (const n of SIZES) {
  test(`every view holds at ${n} generated services`, async ({ page }) => {
    // The wasm engine builds the whole snapshot at boot: minutes at 10000 on a CI runner.
    test.setTimeout(n >= 10000 ? 2_400_000 : 1_200_000);
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.addInitScript(recordServed);
    const t0 = Date.now();
    await page.goto(`/index.html?fleet=${n}#/fleet`);
    await page.evaluate(() => (window as unknown as Win).__pactoReady);
    const boot = Date.now() - t0;
    await loaded(page);
    const firstLoad = Date.now() - t0 - boot;
    const k = await keys(page);
    const shots = join('test-results', 'scale-views', String(n));
    if (n >= 10000) mkdirSync(shots, { recursive: true });

    const routes = VIEWS.entries.filter((e) => e.kind === 'route' && e.host !== 'doc');
    const report: string[] = [`fleet=${n}: snapshot build and boot ${boot} ms, first load ${firstLoad} ms after ready`];
    const failures: string[] = [];
    for (const e of routes) {
      if (NOT_HERE[e.id]) { report.push(`${e.id}: not opened (${NOT_HERE[e.id]})`); continue; }
      const tmpl = ADDED[e.id] ?? e.url;
      expect(tmpl, `${e.id} has a demo URL, an ADDED URL or a NOT_HERE reason`).toBeTruthy();
      const missing = [...tmpl!.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).filter((name) => !k[name]);
      if (missing.length) { report.push(`${e.id}: skipped, the generated fleet has no ${missing.join(', ')}`); continue; }
      const url = tmpl!.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(k[name]));
      await test.step(e.id, async () => {
        const mark = await page.evaluate(() => (window as unknown as Win).__served!.length);
        const start = Date.now();
        const pageStart = await page.evaluate(async (h) => {
          const at = performance.now();
          location.hash = h;
          // The router answers hashchange; two frames later the new view has rendered.
          await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
          return at;
        }, url);
        await loaded(page);
        const drawn = Date.now() - start;
        await quiet(page);
        const served = await page.evaluate((m) => (window as unknown as Win).__served!.slice(m), mark);
        const paths = served.map((r) => r.path);
        // The route change lasts until the reads the page started have settled, not
        // only until its skeleton is drawn: a read that lands later still moves the page.
        // The app's poll, and every read after it (each view asks again), is no read of
        // the route change.
        const polled = served.findIndex((r) => r.path === POLL);
        const own = polled < 0 ? served : served.slice(0, polled);
        const settled = own.filter((r) => r.end).reduce((x, r) => Math.max(x, r.end - pageStart), 0);
        const took = Math.max(drawn, Math.round(settled));
        const slowest = served.filter((r) => r.end).reduce<Served | null>((x, r) => (!x || r.end - r.start > x.end - x.start ? r : x), null);
        const problems = [
          ...(await page.getByText(/Too many to draw/).count() ? ['refuses to draw: too many to draw'] : []),
          ...(await layoutProblems(page)),
          ...(await listProblems(page)),
          ...readProblems(paths),
        ];
        if (ASSERT && took > ROUTE_BUDGET[n] && KNOWN_SLOW[e.id]) {
          report.push(`${e.id}: over the ${ROUTE_BUDGET[n]} ms budget, a known exception: ${KNOWN_SLOW[e.id]}`);
        } else if (ASSERT && took > ROUTE_BUDGET[n]) {
          // Where the time went: each read, from the route change.
          const t = served[0]?.start ?? 0;
          const reads = served.map((r) => `${r.path} at ${Math.round(r.start - t)} to ${r.end ? Math.round(r.end - t) : '?'} ms`).join('; ');
          problems.push(`route change ${took} ms, budget ${ROUTE_BUDGET[n]} ms (${reads || 'no reads'})`);
        }
        if (n >= 10000) await page.screenshot({ path: join(shots, `${e.id}.png`), fullPage: true });
        await page.setViewportSize({ width: 390, height: 844 });
        await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
        const sideways = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        if (sideways > 1) problems.push(`the page scrolls sideways by ${sideways}px at 390px`);
        await page.setViewportSize({ width: 1440, height: 900 });
        report.push(`${e.id}: route change ${took} ms, ${paths.length} reads${slowest ? `, slowest ${slowest.path} ${Math.round(slowest.end - slowest.start)} ms` : ''}`);
        for (const p of problems) failures.push(`${e.id} (${url}): ${p}`);
      });
    }
    const timing = report.join('\n');
    console.log(timing);
    test.info().annotations.push({ type: 'timing', description: timing });
    expect(failures, failures.join('\n')).toEqual([]);
  });
}
