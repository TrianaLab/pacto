// The object check (W30, RC24): every page that names an object by its address declares what is missing when the read
// finds none (Page.missing), and RenderView draws the one NotFound for it. This walks every page of every area, so a new
// page that takes an id without a check fails here, and every check answers a bogus id with a kind, the name and a way back.
import { describe, it, expect, vi } from 'vitest';
import { AREAS, type Route } from './router.ts';

vi.mock('../lib/api.ts', async (orig) => ({ ...(await orig<object>()) }));
const bogus = (path: string): Route => ({ path, seg: path.split('/').filter(Boolean), query: new URLSearchParams() });
// every address that names an object, one per kind; a new kind of object page joins this list
const OBJECTS = ['/services/nope', '/services/payments/v/9.9.9-bogus', '/services/payments/data/nope', '/teams/nope', '/people/nope', '/domains/nope', '/clusters/nope', '/externals/nope',
  '/targets/nope', '/offerings/requests/nope.nope', '/offerings/nope', '/golden-paths/nope', '/stages/nope/nope', '/delivery/decisions/nope', '/sources/nope', '/build/offer/nope', '/repositories/nope'];
// the pages that name an object and still draw the one NotFound themselves (ponytail: each moves onto Page.missing; the
// list only shrinks)
const OWN = new Set(['ViewStage', 'ViewDelivery', 'ViewSource', 'ViewOffering', 'ViewGoldenPath', 'ViewRepo', 'BuildOfferPage']);
const viewName = (v: unknown) => String((v as { name?: string }).name ?? '').replace(/^Proxy<|>$/g, '');

describe('every page that names an object checks it (W30, RC24)', () => {
  it.each(OBJECTS)('%s is checked by its page', async (path) => {
    const r = bogus(path);
    const area = (r.seg.length > 2 && AREAS[`${r.seg[0]}/*/${r.seg[2]}`]) || AREAS[r.seg[0]];
    const { pages } = await area();
    const p = pages.find((x) => x.match(r))!;
    expect(!!p.missing || OWN.has(viewName(p.view)), `${viewName(p.view)} declares no Page.missing`).toBe(true);
  });
  it.each([
    ['/services/nope', 'Service'], ['/services/payments/v/9.9.9-bogus', 'Service'], ['/teams/nope', 'Team'], ['/externals/nope', 'External system'],
    ['/services/payments/data/nope', 'Database'], ['/offerings/requests/nope.nope', 'Request'],
  ])('%s with nothing read is the one NotFound of a %s', async (path, kind) => {
    const r = bogus(path);
    const area = (r.seg.length > 2 && AREAS[`${r.seg[0]}/*/${r.seg[2]}`]) || AREAS[r.seg[0]];
    const { pages } = await area();
    const p = pages.find((x) => x.match(r))!;
    const props = { noun: kind.toLowerCase(), name: r.seg[1], svc: '', st: null, box: null };
    const m = p.missing?.(props, r);
    expect(m?.kind).toBe(kind);
    expect(m?.name).toBeTruthy();
    expect(m?.back?.[1] ?? '#/').toMatch(/^#\//);
  });
});

// R6-09 (RC52): an address that names an object is checked against the fleet's name index before its page reads, so a
// default record is never drawn for a name that does not exist (#/offerings/requests/nope.postgresql)
import { NAMED, namedBy, missingNamed } from './data/urlParams.ts';
describe('every route that names an object checks the name index first (R6-09, RC52)', () => {
  // each registered route, with an address that names nope (R7-10: Build a service from the golden path gp=nope too)
  const SAMPLE: Record<string, [string, string]> = { [String(NAMED.find(([re]) => re.test('/offerings/requests/x.y'))![0])]: ['/offerings/requests/nope.postgresql', ''], [String(NAMED.find(([re]) => re.test('/build/service'))![0])]: ['/build/service', 'gp=nope'], [String(NAMED.at(-1)![0])]: ['/metrics', 'svc=nope'] };
  it.each(NAMED.map(([re]) => [String(re)]))('%s: a name the fleet does not hold is the one NotFound, one it holds draws its page', async (re) => {
    expect(SAMPLE[re], `give ${re} a sample address here`).toBeTruthy();
    const [path, qs] = SAMPLE[re], q = () => new URLSearchParams(qs);
    const n = namedBy(path, q())!;
    expect(n.name).toBe('nope');
    const gone = await missingNamed(path, q(), async () => false);
    expect(gone?.kind).toBe(n.noun);
    expect(gone?.name, 'a request id is named whole, never cut at its dot (R12-28)').toBe(n.shown ?? 'nope');
    expect(gone?.back[1]).toMatch(/^#\//);
    expect(await missingNamed(path, q(), async () => true)).toBeNull();
  });
  // R12-12 (RC60): a scoped page (?svc=) names its service, checked before the page reads; a list of services is no name
  it('a service a page is scoped to is checked, on every route', async () => {
    for (const path of ['/metrics', '/metrics/runs', '/changes', '/delivery/history']) expect((await missingNamed(path, new URLSearchParams('svc=does-not-exist'), async () => false))?.kind, path).toBe('Service');
    expect(namedBy('/metrics', new URLSearchParams('svc=a,b'))).toBeNull();
    expect((await missingNamed('/offerings/requests/nope.nothing', new URLSearchParams(), async () => false))?.name).toBe('nope.nothing');
  });
  it('Build a service with no golden path names nothing', () => { expect(namedBy('/build/service', new URLSearchParams())).toBeNull(); });
  it('a request result opened right after its write reads its own state', async () => {
    expect(await missingNamed('/offerings/requests/new-svc.postgresql', new URLSearchParams('ref=x'), async () => false)).toBeNull();
    expect(await missingNamed('/offerings/requests/new-svc.postgresql', new URLSearchParams('draft=1'), async () => false)).toBeNull();
  });
  it('RenderView checks the name index before the page reads', () => {
    const src = readFileSync(join(__dirname, 'RenderView.svelte'), 'utf8');
    expect(src).toMatch(/const named = await missingNamed\(r\.route\.path, r\.route\.query\);\s*\n\s*const p = named \? \{\} : pg\?\.load/);
  });
});
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// R18-11 (RC60): a read that fails is never "not found": with every request refused, a page that checks its object
// either fails its load (RenderView draws the one failed state with Try again) or names nothing missing. A failed read of
// a service's revision drew "Database not found … Or create it: Add data" for a database that exists.
describe('a failed read is never not found (R18-11, RC60)', () => {
  it.each(OBJECTS)('%s with every read failing is the failed state', async (path) => {
    const r = bogus(path);
    const area = (r.seg.length > 2 && AREAS[`${r.seg[0]}/*/${r.seg[2]}`]) || AREAS[r.seg[0]];
    const { pages } = await area();
    const p = pages.find((x) => x.match(r))!;
    if (!p.missing || !p.load) return;
    vi.stubGlobal('fetch', () => Promise.reject(new TypeError('Failed to fetch')));
    try {
      const props = await p.load(r).then((x) => x, () => null);
      if (props) expect(p.missing(props, r), `${path}: a failed read drawn as not found`).toBeNull();
    } finally { vi.unstubAllGlobals(); }
  });
});
