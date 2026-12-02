import { test, expect, type Page } from '@playwright/test';
import { mkdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { layoutProblems, loaded } from './layoutGate';

// Every view at real volume (#600 P34, issue amendment 2026-11-18; M11: the ported dashboard): the demo
// serves a generated fleet (?fleet=N, internal/fleetgen) and every route of the parity map
// (e2e-mockup/parity-map.yaml) opens on next.html after the engine is ready, the way a reader moves between
// pages. Per route: no "too many to draw" refusal, no G1 layout problem (overlaps, truncation without a
// title), no list drawn past 200 items (a list that can grow pages or aggregates), no page-level sideways
// scroll at 390px, at most one related read and no read asked twice (one request per figure), and the
// route change within its budget. Every PR runs 3000 in the scale leg (make test-browser PW_LEG=scale,
// alone on one worker); PACTO_LAYOUT_FULL=1 (nightly and the Version PR) adds 10000 and saves a screenshot
// of every route there. The engine's snapshot build in wasm is the demo engine, not the product path: it
// is logged, never asserted.
test.describe.configure({ mode: 'serial' });

const FULL = !!process.env.PACTO_LAYOUT_FULL;
const SIZES = FULL ? [3000, 10000] : [3000];
// Wall-clock budgets hold only where the spec runs alone.
const ASSERT = FULL || process.env.PW_LEG === 'scale';
// Route change after the engine is ready, in ms.
const ROUTE_BUDGET: Record<number, number> = { 3000: 1000, 10000: 2000 };
// The largest list a page may draw at once; past it, it pages, groups or virtualizes.
const MAX_ITEMS = 200;

interface RouteEntry { id: string; dashboard: string }
const PARITY = load(readFileSync(join(process.cwd(), 'e2e-mockup', 'parity-map.yaml'), 'utf8')) as { routes: RouteEntry[] };

// The parity routes whose address names the demo's entities, opened here on the generated fleet's own. A
// route not listed here opens at its parity-map address, which names no entity.
const NAMED: Record<string, string> = {
  service: '#/services/{service}',
  'service-changes': '#/services/{service}/changes',
  contract: '#/services/{service}/contract',
  revision: '#/services/{revService}/v/{revVersion}',
  compare: '#/services/{pairService}/contract?compare={oldVersion}..{newVersion}',
  target: '#/targets/{target}',
  external: '#/externals/{external}',
  'external-changes': '#/externals/{external}/changes',
  owner: '#/owners/{owner}',
  person: '#/people/{person}',
  cluster: '#/clusters/{cluster}',
  domain: '#/domains/{domain}',
  offering: '#/offerings/{offering}',
  'offering-create': '#/offerings/{offering}/create?step=1',
  source: '#/sources/{source}',
};
// Parity routes this spec does not open, each with why.
const NOT_HERE: Record<string, string> = {
  'home-drill': 'names one check of the demo story, which the generated fleet does not have',
  'service-inferred': 'the generated fleet declares every service it serves',
  'service-declare': 'the generated fleet declares every service it serves',
  repository: 'the generated fleet publishes from no repository',
  'offering-accept': 'the generated fleet infers no offering',
  'golden-path': 'the generated fleet ships no golden path',
  'golden-path-create': 'the generated fleet ships no golden path',
  'delivery-decision': 'names one decision of the demo story',
  stage: 'names one Stage of the demo story',
  'audit-chain': 'names one object of the demo story',
  vulnerability: 'names one advisory of the demo story',
};

// Routes whose route change may pass the budget, each with why. Every route fits today.
const KNOWN_SLOW: Record<string, string> = {};
// Layout problems the generated fleet's long names still cause, each with the follow-up that fixes it. A problem of a
// route listed here is reported, not failed; any other problem fails.
const KNOWN_LAYOUT: Record<string, string> = {
  contract: 'the version history figure overlaps a long service name with its version (#600 M11 follow-up)',
  owner: 'the owner figure overlaps a long team name with its suffix (#600 M11 follow-up)',
  person: 'the person figure overlaps a long identity with its domain (#600 M11 follow-up)',
  metrics: 'a KPI label that wraps to two lines overlaps its value (#600 M11 follow-up)',
};

// The reads after which every view may ask again: the live poll (src/app/data/live.svelte.ts) and the demo engine's
// pacto:refresh, which re-reads the page and the Delivery count (frame.svelte.ts loadInbox) as a new snapshot does.
const POLLS = new Set(['GET /api/fleet/overview', 'GET /api/delivery/inbox?limit=1']);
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

/** keys are the names of the generated fleet's entities the route addresses carry, read from the API. */
async function keys(page: Page): Promise<Record<string, string>> {
  return page.evaluate(async () => {
    const get = async (p: string) => { const r = await fetch(p); return r.ok ? r.json() : {}; };
    // an entity key is <kind>:<name>; the port's addresses carry the name
    const name = (key: string) => String(key || '').replace(/^[a-z-]+:/, '');
    const out: Record<string, string> = {};
    const first = async (kind: string) => name(((await get(`/api/fleet/entities?kinds=${kind}&limit=1`)).entities || [])[0]?.key || '');
    for (const k of ['service', 'target', 'source', 'domain', 'offering', 'external']) out[k] = await first(k);
    const owner = ((await get('/api/fleet/entities?kinds=owner&limit=1')).entities || [])[0]?.key || '';
    out.owner = name(owner);
    // Two revisions of one service, so the compare opens on an answer.
    const many = await get('/api/fleet/entities?kinds=revision&limit=500');
    const by = new Map<string, string[]>();
    for (const e of many.entities || []) {
      const [svc, ver] = name(e.key).split('@');
      if (svc && ver) by.set(svc, [...(by.get(svc) ?? []), ver]);
    }
    const one = [...by.entries()][0];
    if (one) [out.revService, out.revVersion] = [one[0], one[1][0]];
    const pair = [...by.entries()].find(([, vs]) => vs.length > 1);
    if (pair) [out.pairService, out.newVersion, out.oldVersion] = [pair[0], pair[1][0], pair[1][1]];
    const srcs = await get('/api/fleet/entities?kinds=source&limit=1');
    const c = (srcs.meta?.clusters || [])[0];
    out.cluster = c?.name || c?.id || '';
    const team = await get(`/api/fleet/team?owner=${encodeURIComponent(owner)}`);
    const m = (team.members || [])[0];
    out.person = m?.identity || m?.email || '';
    return out;
  });
}

/** listProblems names every list in main that draws more than MAX_ITEMS items at once. */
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
    if (POLLS.has(p)) { seen = new Set(); related = 0; continue; }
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
    await page.goto(`/next.html?fleet=${n}#/`);
    await page.evaluate(() => (window as unknown as Win).__pactoReady);
    const boot = Date.now() - t0;
    await loaded(page);
    const firstLoad = Date.now() - t0 - boot;
    const k = await keys(page);
    const shots = join('test-results', 'scale-views', String(n));
    if (n >= 10000) mkdirSync(shots, { recursive: true });

    const report: string[] = [`fleet=${n}: snapshot build and boot ${boot} ms, first load ${firstLoad} ms after ready`];
    const failures: string[] = [];
    for (const e of PARITY.routes) {
      if (NOT_HERE[e.id]) { report.push(`${e.id}: not opened (${NOT_HERE[e.id]})`); continue; }
      const tmpl = NAMED[e.id] ?? e.dashboard;
      const missing = [...tmpl.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).filter((name) => !k[name]);
      if (missing.length) { report.push(`${e.id}: skipped, the generated fleet has no ${missing.join(', ')}`); continue; }
      // a target's name is its path (cluster/namespace/kind/name), kept as path segments
      const url = tmpl.replace(/\{(\w+)\}/g, (_, name: string) => (name === 'target' ? k[name].split('/').map(encodeURIComponent).join('/') : encodeURIComponent(k[name])));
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
        const polled = served.findIndex((r) => POLLS.has(r.path));
        const own = polled < 0 ? served : served.slice(0, polled);
        const settled = own.filter((r) => r.end).reduce((x, r) => Math.max(x, r.end - pageStart), 0);
        const took = Math.max(drawn, Math.round(settled));
        const slowest = served.filter((r) => r.end).reduce<Served | null>((x, r) => (!x || r.end - r.start > x.end - x.start ? r : x), null);
        const problems = [
          ...(await page.getByText(/Too many to draw/).count() ? ['refuses to draw: too many to draw'] : []),
          // the G1 overlap and truncation rules; its type scale and gap rules are the retiring Svelte spec's, and the
          // approved mockup's own suite (e2e-mockup vqa) holds the port's typography
          ...(await layoutProblems(page)).filter((p) => !/^text under |px gap, under 8px/.test(p)),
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
        for (const p of problems) {
          if (KNOWN_LAYOUT[e.id] && /^text overlaps text/.test(p)) report.push(`${e.id}: ${p}, a known exception: ${KNOWN_LAYOUT[e.id]}`);
          else failures.push(`${e.id} (${url}): ${p}`);
        }
      });
    }
    const timing = report.join('\n');
    console.log(timing);
    test.info().annotations.push({ type: 'timing', description: timing });
    expect(failures, failures.join('\n')).toEqual([]);
  });
}
