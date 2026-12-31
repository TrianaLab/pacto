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

// R18-10 (RC52): an address that names a service by its key (a registry path the search's server href carries) answers on
// the service's own name: search opened checkout at #/services/registry.pacto.demo%252Fstory%2Fcheckout and its page said
// "No Stage delivers registry.pacto.demo/story/checkout", asking its Stages of the path
import { api } from '../lib/api.ts';
import { forget } from './data/core.ts';
describe('a service reached by its key answers on its name (R18-10)', () => {
  it('#/services/<key> reads and canonicalises to #/services/checkout', async () => {
    const key = 'registry.pacto.demo%2Fstory/checkout';
    const ent = { kind: 'service', key, label: 'checkout', declaration: 'inferred' };
    vi.spyOn(api, 'fleetEntities').mockImplementation((async (q: { name?: string }) => ({ entities: q.name === key || q.name === 'checkout' ? [ent] : [], total: 1 })) as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ meta: { asOf: '' }, entity: ent, service: { contribution: { producer: 'story', ref: 'registry.pacto.demo/story/checkout', repository: 'registry.pacto.demo/story', keyId: 'k' } } } as never);
    try {
      const r: Route = { path: '/services/' + encodeURIComponent(key), seg: ['services', key], query: new URLSearchParams() };
      const { pages } = await AREAS.services();
      const p = pages.find((x) => x.match(r))!;
      const props = await p.load!(r);
      expect(props.name, 'the page names the service, never its key').toBe('checkout');
      expect(props.model.name).toBe('checkout');
      expect(p.canonical!(props, r)).toBe('#/services/checkout');
    } finally { vi.restoreAllMocks(); forget(); }
  });
});

// R18-10 (RC52): an unknown value of a parameter is said, never silently ignored: #/sources/connect?kind=bogus listed every
// kind with no word, and #/delivery?focus=env:nosuch opened a panel titled nosuch over the real environments
import { badValues } from './router.ts';
import { unknownFocus } from './data/urlParams.ts';
describe('an unknown parameter value is said (R18-10)', () => {
  it('Connect refuses a kind it does not connect', async () => {
    const r: Route = { path: '/sources/connect', seg: ['sources', 'connect'], query: new URLSearchParams('kind=bogus') };
    const p = (await AREAS.sources()).pages.find((x) => x.match(r))!;
    expect(badValues(p.values, r.query).map(([k]) => k)).toEqual(['kind']);
    expect(badValues(p.values, new URLSearchParams('kind=argocd'))).toEqual([]);
  });
  it('a focus naming no environment or ladder of the map is said; one it holds, or an unread map, is not', async () => {
    const m = async () => ({ rungs: [{ id: 'prod', name: 'prod' }], ladders: [{ id: 'main', name: 'main' }] });
    expect(await unknownFocus('/delivery', new URLSearchParams('focus=env:nosuch'), m)).toMatch(/no environment called nosuch/);
    expect(await unknownFocus('/build/path', new URLSearchParams('focus=ladder:nope'), m)).toMatch(/no ladder called nope/);
    expect(await unknownFocus('/delivery', new URLSearchParams('focus=env:prod'), m)).toBe('');
    expect(await unknownFocus('/delivery', new URLSearchParams('focus=env:nosuch'), async () => null)).toBe('');
    // an environment's zoom on one of its gates names the environment before /gate: (BuildPath's step links draw it)
    expect(await unknownFocus('/build/path', new URLSearchParams('focus=env:prod/gate:main:test>prod'), m)).toBe('');
    expect(await unknownFocus('/build/path', new URLSearchParams('focus=env:nosuch/gate:main:test>nosuch'), m)).toMatch(/no environment called nosuch,/);
  });
  // the check reads a focus with the page's own parse (mFocus), so every focus the page writes for a name the map holds is
  // a name the check holds: x-build-step's gate zoom (env:prod/gate:…) was refused as an environment "prod/gate:…"
  it('every focus the page writes for a held name is held, its zoom included', async () => {
    const m = async () => ({ rungs: [{ id: 'prod', name: 'prod' }, { id: 'edge-cluster/staging', name: 'edge-cluster/staging' }], ladders: [{ id: 'test>prod', name: 'main' }] });
    for (const env of ['prod', 'edge-cluster/staging']) for (const zoom of ['', '/gate:test>prod:test>prod', '/gate:a:b'])
      for (const path of ['/delivery', '/build/path']) expect(await unknownFocus(path, new URLSearchParams({ focus: `env:${env}${zoom}` }), m), `env:${env}${zoom} on ${path}`).toBe('');
    expect(await unknownFocus('/build/path', new URLSearchParams({ focus: 'ladder:test>prod' }), m)).toBe('');
    expect(await unknownFocus('/build/path', new URLSearchParams({ focus: 'env:nosuch/gate:a:b' }), m)).toMatch(/no environment called nosuch,/);
  });
  it('RenderView says it through the one notice', () => {
    expect(readFileSync(join(__dirname, 'RenderView.svelte'), 'utf8')).toMatch(/await unknownFocus\(r\.route\.path, r\.route\.query, focusNames\); if \(why\) refuse\('focus', why\)/);
  });
});
