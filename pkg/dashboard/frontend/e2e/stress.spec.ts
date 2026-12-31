import { test, expect, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { load } from 'js-yaml';
import { loaded, machineFactor } from './page';
import { overlapCheck } from './iso-overlap';
import { whitespaceCheck, oneOfEachFamily } from './whitespace';
import { itemPk } from '../src/app/data/api/findings';
import { HOMES, onHome } from '../e2e-functional/fact-divergence-lib.mjs';

// The cardinality stress harness (#600 M13b2, maintainer 2026-12-05): every route of the use-case catalog
// (e2e-functional/use-cases.yaml, opened at its e2e-functional/route-map.yaml address, the story's own names) at 1280x800,
// 1440 and 390, on the WASM demo grown by its one multiplier (?scale=, examples/demo/source_scale.go) at x1, x10, x100 and x1000.
// Per route and width:
//   - nothing overlaps, no text is clipped without an ellipsis and its full value on hover or focus, and the page never
//     scrolls sideways: the detector suite's own detectors (e2e-functional/vqa-detect.js), their
//     overlap, overflow and truncation families;
//   - no list draws more than MAX_ITEMS at once (it pages, groups or virtualises), and no read is asked twice;
//   - every read the server paged, whatever page size it asked, states its true total in a list's label (a limit=1 facts
//     read and an answer that holds its whole collection are not paged);
//   - the route draws within ROUTE_BUDGET at x100 and below where the spec runs alone (the scale leg on CI);
//   - no console error and no page error;
//   - nothing moves once the route reports drawn at 1280x800 (cumulative layout shift within SHIFT_BUDGET, #600 M16);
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
// 1280x800 first: the route draws there and its layout shift is measured there (#600 M16 phase 13); 1440x900 and 390
// hold the same geometry checks once it has drawn.
const WIDTHS = [{ width: 1280, height: 800 }, { width: 1440, height: 900 }, { width: 390, height: 844 }];
// The most a route's content may move after it reports drawn, as the browser's cumulative layout shift score.
const SHIFT_BUDGET = 0.05;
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
// and the fleet view on every Group by (#600 M15t): Home's 2D map, a service focused on Home in 3D and a service page in 3D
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
// pacto:moved is the demo promoter's step, which re-reads Home and Delivery (data/live.svelte.ts drawsMoves).
const POLLS = new Set(['GET /api/fleet/overview', 'GET /api/delivery/inbox?limit=1', 'EVENT pacto:refresh', 'EVENT pacto:moved']);
type Served = { path: string; start: number; end: number; total?: number; got?: number };
// walkKey: a paged read's path without its offset, so the pages of one walk share it
const walkKey = (p: string) => p.replace(/([?&])offset=\d+(&|$)/, (_, a, b) => (b ? a : '')).replace(/[?&]$/, '');
type Win = Window & { __pactoReady?: Promise<void>; __served?: Served[]; __shifts?: { t: number; v: number; src: string }[]; __vqa?: () => { cat: string; el: string; msg: string }[] };

/** Records every API path the app asks where boot.js routes it (Playwright never sees a wasm-served fetch), with the
 *  total a paged read states. */
// recordShifts keeps every layout shift no input caused, with its time and what moved (the first element and how far),
// so a route's shift after it drew can be summed and named.
function recordShifts() {
  const w = window as unknown as Win; w.__shifts = [];
  type Src = { node?: Node | null; previousRect: DOMRectReadOnly; currentRect: DOMRectReadOnly };
  const what = (x?: Src) => { const n = x?.node; if (!(n instanceof Element)) return ''; const r = (q: DOMRectReadOnly) => `${Math.round(q.x)},${Math.round(q.y)}`; return `${n.tagName.toLowerCase()}${n.id ? '#' + n.id : ''}${n.classList[0] ? '.' + n.classList[0] : ''} ${r(x!.previousRect)} -> ${r(x!.currentRect)}`; };
  new PerformanceObserver((l) => { for (const e of l.getEntries() as (PerformanceEntry & { value: number; hadRecentInput: boolean; sources?: Src[] })[]) if (!e.hadRecentInput) w.__shifts!.push({ t: e.startTime, v: e.value, src: what(e.sources?.[0]) }); }).observe({ type: 'layout-shift', buffered: true });
}

// SAYS: the headings and opening sentences in view, with their heights and the drill's width, to name what changed
// when a route moves after it drew
const SAYS = () => `[${document.querySelector('[role=dialog] .dstage')?.clientWidth ?? innerWidth}px] ` + [...document.querySelectorAll('main .view.on h1, [role=dialog] h2, [role=dialog] .lede')].map((e) => `${(e as HTMLElement).innerText.trim()} (${(e as HTMLElement).offsetHeight}px)`).join(' | ').slice(0, 400);

function recordServed() {
  const w = window as unknown as Win & { __pactoServe?: unknown };
  type Res = { status: number; body: string };
  type Serve = (...a: unknown[]) => Promise<Res>;
  let real: Serve | null = null;
  w.__served = [];
  for (const ev of ['pacto:refresh', 'pacto:moved']) window.addEventListener(ev, () => { const at = performance.now(); w.__served!.push({ path: `EVENT ${ev}`, start: at, end: at }); });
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
              // An answer whose items nest (a page of histories counting their records) holds its whole collection when
              // its first page's limit covers the total.
              const got = Math.max(0, ...Object.values(d ?? {}).filter(Array.isArray).map((x) => (x as unknown[]).length));
              const pg = d?.page ?? d?.meta;
              const whole = !pg?.offset && typeof pg?.limit === 'number' && pg.limit > 0 && t <= pg.limit;
              rec.got = got;
              if (typeof t === 'number' && t > got && !whole && !/[?&]limit=1(&|$)/.test(String(a[1]))) rec.total = t;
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
 *  demo's promoter refreshes every 9 s) owes only its newest answer.
 *  One figure, one place (maintainer 2026-12-29): a read of a population the fact registry homes (READ_KEY, pkg/facts
 *  homes.go through testdata/facts-homes.json) owes its total only at that home; any other page owes a shown link there
 *  that states no number (the Audit log section's Open in Audit log), never the total. */
// READ_KEY: the registry fact whose population a paged read lists, by its operation: the Audit log's events, the open
// findings, the services with a contract and the ones only found running
const READ_KEY: [RegExp, string][] = [[/^GET \/api\/audit\?/, 'audit.events'], [/^GET \/api\/fleet\/attention\?/, 'findings.open'],
  [/^GET \/api\/fleet\/entities\?(?=.*\bkinds=service\b).*\bdeclaration=declared\b/, 'services.declared'], [/^GET \/api\/fleet\/entities\?(?=.*\bkinds=service\b).*\bdeclaration=inferred\b/, 'services.inferred']];
const homeOfRead = (p: string): string => { const k = READ_KEY.find(([re]) => re.test(p))?.[1]; return k ? (HOMES as Record<string, string>)[k] ?? '' : ''; };

async function totalProblems(page: Page, mark: number): Promise<string[]> {
  const { labels, links, here, served } = await page.evaluate(({ m, sel }) => {
    const shown = (el: Element) => (el as HTMLElement).offsetParent !== null || el.closest('details') !== null;
    const out: string[] = [];
    // Chromium lays a closed fold's body out of view, so its innerText is empty: a fold's body is read as its text
    for (const el of document.querySelectorAll(sel)) if (shown(el)) out.push((el.closest('details:not([open])') ? el.textContent : (el as HTMLElement).innerText) ?? '');
    // a hidden element's label states nothing to anyone: only a shown element's aria-label counts
    for (const el of document.querySelectorAll('[aria-label]')) if (shown(el)) out.push(el.getAttribute('aria-label') ?? '');
    // the page's own links (never the sidebar's), each with whether it states a number
    const links = [...document.querySelectorAll('main a[href]')].filter(shown).map((a) => ({ href: a.getAttribute('href') ?? '', bare: !/\d/.test(a.textContent ?? '') }));
    return { labels: out, links, here: location.hash, served: (window as unknown as Win).__served!.slice(m) };
  }, { m: mark, sel: LABELS });
  const newest = new Map(served.filter((r) => r.end).map((r) => [r.path, r]));
  // A read the page walks page by page until it holds the whole total joins it onto what it draws, never listing a part:
  // the fleet map's group pages, Delivery's autonomy of every Stage. Its pages together hold the total, so no label owes it.
  const held = new Map<string, number>();
  for (const r of newest.values()) held.set(walkKey(r.path), (held.get(walkKey(r.path)) ?? 0) + (r.got ?? 0));
  const out: string[] = [];
  for (const r of newest.values()) {
    if (r.total === undefined || POLLS.has(r.path) || (held.get(walkKey(r.path)) ?? 0) >= r.total) continue;
    const n = r.total;
    const home = homeOfRead(r.path);
    if (home && !onHome(home, here)) {
      if (!links.some((l) => l.bare && onHome(home, l.href))) out.push(`${r.path} lists part of what ${home} counts, and no link there with no number leads to it`);
      continue;
    }
    const forms = [String(n), n.toLocaleString('en-US'), `${Math.round(n / 1000)}k`, `${(n / 1000).toFixed(1)}k`, `${Math.round(n / 1000)}K`, `${(n / 1000).toFixed(1)}K`];
    const whole = forms.map((f) => new RegExp(`(^|[^\\d.,:/-])${f.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![\\d]|[.,:/-]\\d)`));
    if (!labels.some((t) => whole.some((re) => re.test(t)))) out.push(`${r.path} answers a total of ${n} that no list label states`);
  }
  return [...new Set(out)];
}

/** quiet waits until every read has answered and the app asks nothing new for half a second. */
// (round 8 M5, RC12 RC06) every surface of one registered fact on a route shows the same value: the figures a heading,
// chip, badge and to-do sum draw (data-fig, scoped by data-fig-scope) and the per-environment status (data-st-env), at
// every scale level. A fact drawn twice with two values is the class R7-02 and R7-05 found by hand.
// (R12, lane facts) it also answers each fact of one named object (data-fact-of: a team, a domain, a Stage) with the value
// drawn, so the test holds one object's fact to one value across every route it visits (Home's ✕ for a team, its page's)
async function factProblems(page: Page, across?: Map<string, Map<string, string>>, route = ''): Promise<string[]> {
  const [problems, objects] = await page.evaluate(() => {
    const objects: [string, string][] = [];
    const shown = (el: Element) => { const r = (el as HTMLElement).getBoundingClientRect(); return r.width > 0 && r.height > 0; };
    const groups = new Map<string, Set<string>>();
    const add = (k: string, v: string) => { if (!groups.has(k)) groups.set(k, new Set()); groups.get(k)!.add(v); };
    for (const el of document.querySelectorAll('main [data-fig]')) {
      if (!shown(el)) continue;
      const v = (el.getAttribute('data-fig-value') ?? el.textContent ?? '').match(/\d[\d,.]*/)?.[0]?.replace(/,/g, '');
      if (v) add(`figure ${el.getAttribute('data-fig')} (${el.getAttribute('data-fig-scope') ?? 'no scope'})`, v);
    }
    // (round 10, S0) a registry fact, whichever part draws it (<Num fact>, a tab's count, figAttrs): one key per object
    // shows one number on the page, so a tab chip and the heading under it agree
    for (const el of document.querySelectorAll('main [data-fact]')) {
      if (!shown(el)) continue;
      const v = (el.getAttribute('data-fact-value') ?? el.getAttribute('data-fig-value') ?? el.textContent ?? '').match(/\d[\d,.]*/)?.[0]?.replace(/,/g, '');
      const sc = el.getAttribute('data-fig-scope') ?? '';
      // the fact's identity is its key over its object and its scope (data-fact-at), as fact-divergence rule 1 reads it:
      // services.error over each domain disc of Home's map is one fact per domain, never one page figure
      const at = el.getAttribute('data-fact-at') ?? '';
      const of = el.getAttribute('data-fact-of') ?? (sc.includes(':') ? sc.slice(sc.indexOf(':') + 1) : at && at !== '{}' ? at : 'page');
      if (v) add(`fact ${el.getAttribute('data-fact')} (${of})`, v);
      if (v && el.hasAttribute('data-fact-of')) objects.push([`${el.getAttribute('data-fact')} of ${el.getAttribute('data-fact-of')}`, v]);
    }
    for (const el of document.querySelectorAll('main [data-st-env][data-st-said]')) if (shown(el)) add(`status ${el.getAttribute('data-st-env')} of ${el.getAttribute('data-st-of') ?? ''}`, el.getAttribute('data-st-said')!);
    return [[...groups].filter(([, vs]) => vs.size > 1).map(([k, vs]) => `${k} shows ${[...vs].join(' and ')}: one fact, one value`), objects] as const;
  });
  const out = [...problems];
  if (across) for (const [k, v] of objects) {
    const seen = across.get(k) ?? new Map<string, string>();
    for (const [at, was] of seen) if (was !== v) out.push(`fact ${k} shows ${v} here and ${was} on ${at}: one object, one value on every route`);
    seen.set(route, v);
    across.set(k, seen);
  }
  return [...new Set(out)];
}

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

/** relaid waits until a resize has finished laying the page out: what measures its own width (bind:clientWidth, a
 *  ResizeObserver) lays out again a frame or more later, so the page height holds for three samples first. */
async function relaid(page: Page): Promise<void> {
  let last = -1;
  for (let same = 0, i = 0; same < 3 && i < 40; i++) {
    const h = await page.evaluate(() => new Promise<number>((r) => requestAnimationFrame(() => r(document.documentElement.scrollHeight))));
    same = h === last ? same + 1 : 0;
    last = h;
    await page.waitForTimeout(50); // the sampling interval, not a guess at an end
  }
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

const TIMEOUT: Record<number, number> = { 1: 1_200_000, 10: 1_200_000, 100: 1_800_000, 1000: 3_600_000 };

for (const level of LEVELS) {
  test(`every use-case route holds at x${level}`, async ({ page }) => {
    test.setTimeout(TIMEOUT[level] ?? 3_600_000);
    const errors: string[] = [];
    page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
    page.on('pageerror', (e) => errors.push(e.message));
    await page.setViewportSize(WIDTHS[0]);
    await page.addInitScript(recordServed);
    await page.addInitScript(recordShifts);
    await page.addInitScript(DETECT);
    const t0 = Date.now();
    await page.goto(`/index.html?live=0&scale=${level}#/`);
    await page.evaluate(() => (window as unknown as Win).__pactoReady);
    const boot = Date.now() - t0;
    // ROUTE_BUDGET is the reference machine's: a slower runner gets it widened by how much slower it runs (page.ts)
    const budget = Math.round(ROUTE_BUDGET * (await machineFactor(page, 'desktop')));
    await loaded(page);
    const report: string[] = [`x${level}: snapshot build and boot ${boot} ms`];
    const failures: string[] = [];
    const across = new Map<string, Map<string, string>>();
    for (const e of ROUTES.filter((r) => r !== FAN_IN || level > 1)) {
      await test.step(e.id, async () => {
        // the route before may still be reading: a live refresh during its geometry checks re-reads it in stages, and a
        // read it issues after this mark would be counted against this route
        await quiet(page);
        const mark = await page.evaluate(() => (window as unknown as Win).__served!.length);
        const errMark = errors.length;
        const start = Date.now();
        // the hash takes on the next frame: until then the route before still reads as drawn
        await page.evaluate((h) => new Promise((r) => { location.hash = h; requestAnimationFrame(() => requestAnimationFrame(r)); }), e.dashboard);
        let drawn = -1;
        let drawnAt = Infinity;
        let words = '';
        try {
          await loaded(page);
          drawn = Date.now() - start;
          // the render that ended the drawing paints on the next frame: what moves in that paint belongs to the drawing
          drawnAt = await page.evaluate(() => new Promise<number>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(performance.now())))));
          words = await page.evaluate(SAYS);
        } catch {
          failures.push(`${e.id} (${e.dashboard}): never finished drawing`);
        }
        await quiet(page);
        const served = await page.evaluate((m) => (window as unknown as Win).__served!.slice(m), mark);
        const totals = await totalProblems(page, mark);
        const problems = [
          ...(await geometryProblems(page, WIDTHS[0].width)),
          ...(await factProblems(page, across, e.id)),
          ...totals,
          ...readProblems(served),
        ];
        if (ASSERT && level <= 100 && drawn > budget) problems.push(`drew in ${drawn} ms, budget ${budget} ms (${ROUTE_BUDGET} ms on the reference machine)`);
        const moved = await page.evaluate((at) => (window as unknown as Win).__shifts!.filter((x) => x.t >= at), drawnAt);
        const shift = moved.reduce((n, x) => n + x.v, 0);
        if (shift > SHIFT_BUDGET) { const now = await page.evaluate(SAYS); problems.push(`moved after it drew at 1280x800: layout shift ${shift.toFixed(3)}, budget ${SHIFT_BUDGET} (${moved.map((x) => x.src).filter(Boolean).slice(0, 3).join('; ')})${now !== words ? `; its words changed from "${words}" to "${now}"` : `; its words stayed "${words}"`}`); }
        for (const w of WIDTHS.slice(1)) {
          await page.setViewportSize(w);
          await relaid(page);
          problems.push(...(await geometryProblems(page, w.width)));
        }
        await page.setViewportSize(WIDTHS[0]);
        // one more hop, where the drawing offers it, holds the same checks
        const far = page.locator('main .view.on .iso-stage [data-iso-far]').first();
        if (ISO.includes(e) && (await far.count())) { await far.click(); problems.push(...(await geometryProblems(page, WIDTHS[0].width)).map((p) => `one more hop: ${p}`)); await far.click(); }
        problems.push(...errors.slice(errMark).map((m) => `console error: ${m.slice(0, 200)}`));
        report.push(`${e.id}: drawn in ${drawn} ms, ${served.length} reads`);
        for (const p of problems) failures.push(`${e.id} (${e.dashboard}): ${p}`);
      });
    }
    // Why? at this size: one drill per finding family, at both widths
    await test.step('drills', async () => {
      await page.evaluate(() => { location.hash = '#/'; });
      await loaded(page);
      for (const it of await oneOfEachFamily(page)) {
        const key = itemPk(it);
        await page.evaluate((k) => { location.hash = `#/?drill=${encodeURIComponent(k)}`; }, key);
        try { await expect(page.locator('.drill .lede').first()).toBeVisible({ timeout: 15_000 }); } catch { failures.push(`drill ${key}: never opened`); continue; }
        await quiet(page);
        const problems = [...(await geometryProblems(page, WIDTHS[0].width))];
        for (const w of WIDTHS.slice(1)) {
          await page.setViewportSize(w);
          problems.push(...(await geometryProblems(page, w.width)));
        }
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

// R11-10 (RC23): the engine is content-addressed (app.wasm?v=<its hash>) and kept in Cache Storage (examples/demo engine.js
// engineFetch), so a reload, or opening another profile (?scale=), never downloads the engine over the network again.
test('a reload and another profile reuse the kept engine: app.wasm comes over the network once', async ({ page }) => {
  test.setTimeout(300_000);
  let fetched = 0;
  page.on('requestfinished', (r) => { if (/\/app\.wasm(\?|$)/.test(r.url()) && !r.url().startsWith('blob:')) fetched++; });
  await page.goto('/#/');
  await loaded(page);
  await expect.poll(() => fetched, { timeout: 120_000 }).toBe(1);
  // engine.js keeps the engine after it answers (its Cache Storage write is not awaited, 45 MB on a slow disk): a reload
  // before the write ends downloads it again by design, so the reload waits until this browser holds it.
  await expect.poll(() => page.evaluate(async () => (await (await caches.open('pacto-engine')).keys()).length), { timeout: 60_000 }).toBe(1);
  await page.reload();
  await loaded(page);
  await page.goto('/?scale=10#/sources');
  await loaded(page);
  expect(fetched, 'app.wasm downloaded again after the first load').toBe(1);
});

// The fleet map at real sizes (509-S12, AC12; #600 M11, M15t): the story grown by N generated services (?scale=services:N)
// and the full-screen 2D map (#/?full=1) draws it: no refusal, the Groups level asks for no node page and the map paints;
// then the story's fan-in service's 3D neighbourhood (the detail level of one service) passes the isometric checks.
// The first paint after ready and the p95 frame while zooming are asserted within their budgets where the spec runs
// alone; PACTO_LAYOUT_FULL=1 adds 10000. The engine's snapshot build in wasm is logged, never asserted.
const MAP_SIZES = FULL ? [400, 3000, 10000] : [400, 3000];
// First paint after ready and p95 frame while zooming, in ms.
const MAP_BUDGET: Record<number, { paint: number; frame: number }> = { 3000: { paint: 1500, frame: 20 }, 10000: { paint: 3000, frame: 33 } };
type Stat = { n: number; p50: number; p95: number; max: number } | null;
type Hooks = { bench: (frames?: number) => { all: Stat; byLevel: Stat[] } | null };
type MapWin = Win & { __perf?: Hooks };

for (const n of MAP_SIZES) {
  test(`the map draws the story grown by ${n} generated services`, async ({ page }) => {
    test.setTimeout(900_000);
    await page.addInitScript(recordServed);
    const t0 = Date.now();
    // show=all: Home otherwise shows the Showing team only (#600 M16), never the generated fleet
    await page.goto(`/index.html?scale=services:${n}#/?show=all&full=1`);
    await page.evaluate(() => (window as unknown as Win).__pactoReady);
    const ready = Date.now();
    await page.waitForFunction(() => performance.getEntriesByName('fleetmap:first-draw', 'measure').length > 0, null, { timeout: 120_000 });
    const paint = Date.now() - ready;
    // Where the first paint went: the engine's answer to the map read, the read and parse in the page, the first draw.
    const where = await page.evaluate(() => {
      const w = window as unknown as Win;
      const m = (name: string) => performance.getEntriesByName(name, 'measure')[0]?.duration ?? -1;
      const map = w.__served!.find((s) => s.path.startsWith('GET /api/fleet/map?') || s.path === 'GET /api/fleet/map');
      const before = map ? w.__served!.filter((s) => s.start < map.start && s.end > map.start).map((s) => `${s.path.split('?')[0]} ${Math.round(s.end - s.start)} ms`) : [];
      return { serve: map ? Math.round(map.end - map.start) : -1, fetch: Math.round(m('fleetmap:fetch')), draw: Math.round(m('fleetmap:first-draw')), queued: before };
    });
    const wrap = page.locator('#mapwrap');
    await expect(wrap.getByRole('alert'), 'the map never refuses a fleet').toHaveCount(0);
    await expect(wrap.locator('canvas#cv')).toBeVisible();
    const lvl = async () => Number(await wrap.locator('#ladder [aria-current="step"]').getAttribute('data-l'));
    const nodePages = () => page.evaluate(() => (window as unknown as Win).__served!.filter((s) => s.path.startsWith('GET /api/fleet/map/nodes')).length);
    const fit = await lvl();
    if (n >= 3000) expect(fit, `${n} services fit at the Groups level`).toBe(0);
    if (fit === 0) expect(await nodePages(), 'the Groups level asks for no node page').toBe(0);
    // Zoom in about the centre, through Services and Names, the way a reader does.
    await wrap.locator('canvas#cv').scrollIntoViewIfNeeded();
    const box = (await wrap.locator('canvas#cv').boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    // the wheel zooms the map once the person is in it (cold test 8 B1)
    await wrap.locator('canvas#cv').focus();
    for (let i = 0; i < 24; i++) {
      await page.mouse.wheel(0, -120);
      await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => r(null))));
    }
    await expect.poll(lvl, { message: 'zooming in leaves the Groups level' }).toBeGreaterThan(0);
    await expect.poll(nodePages, { message: 'past the Groups level the groups in view load their nodes' }).toBeGreaterThan(0);
    const b = await page.evaluate(() => (window as unknown as MapWin).__perf!.bench(48));
    // one service's detail level: its 3D neighbourhood, focused from the 2D map, passes the isometric checks
    await page.evaluate(() => { location.hash = '#/?show=all&full=1&focus=api-gateway'; });
    const st = wrap.locator('.graph > .iso-stage');
    await expect(st.locator('svg.iso-svg .iso-n').first()).toBeAttached({ timeout: 120_000 });
    const iso = (await overlapCheck(page)).problems;
    expect(iso, iso.join('\n')).toEqual([]);
    const p95 = b?.all?.p95 ?? 0;
    const timing = `services:${n}: snapshot build and boot ${ready - t0} ms, first map paint ${paint} ms after ready (map serve ${where.serve} ms, read and parse ${where.fetch} ms, first draw ${where.draw} ms, in flight before it: ${where.queued.join(', ') || 'none'}), zoom p95 frame ${p95.toFixed(1)} ms`;
    console.log(timing);
    test.info().annotations.push({ type: 'timing', description: timing });
    const budget = MAP_BUDGET[n];
    if (ASSERT && budget) {
      // the budgets are the reference machine's, widened on a slower runner as the route budget is (page.ts)
      const k = await machineFactor(page, 'desktop');
      expect(paint, `first map paint at ${n} services`).toBeLessThanOrEqual(budget.paint * k);
      expect(p95, `p95 frame while zooming at ${n} services`).toBeLessThanOrEqual(budget.frame * k);
    }
  });
}
