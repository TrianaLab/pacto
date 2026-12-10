import { describe, it, expect, afterEach } from 'vitest';
import { route, pageKey, viewKey, appHref, AREAS, type Area } from './router.ts';

const PORTED = { ...AREAS };

describe('the port router', () => {
  afterEach(() => { for (const k of Object.keys(AREAS)) delete AREAS[k]; Object.assign(AREAS, PORTED); });

  it('canonicalises an empty or broken address to Home', () => {
    for (const h of ['', '#', '#/undefined', '#null']) expect(route(h)).toEqual({ kind: 'redirect', to: '#/' });
  });

  it('lands the superseded #/fleet scheme on the dashboard addresses', () => {
    expect(route('#/fleet/services/payments-service')).toEqual({ kind: 'redirect', to: '#/services/payments-service' });
    expect(route('#/fleet/graph')).toEqual({ kind: 'redirect', to: '#/graph' });
    expect(route('#/fleet')).toEqual({ kind: 'redirect', to: '#/' });
    expect(route('#/vulnerabilities')).toEqual({ kind: 'redirect', to: '#/?show=all&lens=security' });
    // a bare catalog kind lands on its tab of Offerings (#600 M15l D11)
    expect(route('#/interfaces')).toEqual({ kind: 'redirect', to: '#/offerings?tab=interfaces' });
    expect(route('#/adapters/')).toEqual({ kind: 'redirect', to: '#/offerings?tab=adapters' });
    expect(route('#/fleet/services/a?tab=b')).toEqual({ kind: 'redirect', to: '#/services/a?tab=b' });
    expect(route('#/vulnerabilities?show=x&q=1')).toEqual({ kind: 'redirect', to: '#/?show=all&lens=security&q=1' });
    expect(route('#/fleet/vulnerabilities')).toEqual({ kind: 'redirect', to: '#/?show=all&lens=security' });
  });

  it('opens the part of the page an anchor after the address names (build-29)', () => {
    expect(route('#/settings#breakglass')).toEqual({ kind: 'redirect', to: '#/settings?open=breakglass' });
  });

  it('lands the old ?scope= links on the Showing filter', () => {
    expect(route('#/?group=team&only=1&scope=fleet')).toEqual({ kind: 'redirect', to: '#/?group=team&only=1&show=all' });
    expect(route('#/?scope=me&show=all')).toEqual({ kind: 'redirect', to: '#/' });
    expect(route('#/metrics?scope=team')).toEqual({ kind: 'redirect', to: '#/metrics' });
    expect(route('#/?scope=other').kind).not.toBe('redirect');
  });

  it('says nothing is at an address no area serves', () => {
    const r = route('#/nowhere/acme?tab=x');
    expect(r.kind).toBe('missing');
    if (r.kind === 'missing') {
      expect(r.route.seg).toEqual(['nowhere', 'acme']);
      expect(r.route.query.get('tab')).toBe('x');
    }
  });

  it('lands every old #/fleet address on the page that serves it now', () => {
    for (const [from, to] of [['#/fleet/targets/t1', '#/targets/t1'], ['#/fleet/people/alice', '#/people/alice'], ['#/fleet/clusters/eu', '#/clusters/eu'],
      ['#/fleet/repositories/r', '#/repositories/r'], ['#/fleet/feed', '#/feed'], ['#/fleet/impact?old=a', '#/changes?old=a'], ['#/fleet/revisions/x', '#/'], ['#/fleet/environments/e', '#/']])
      expect(route(from), from).toEqual({ kind: 'redirect', to });
  });

  it('resolves a ported area to its chunk, keyed by page', () => {
    const load = async (): Promise<Area> => ({ pages: [] });
    AREAS.delivery = load;
    const r = route('#/delivery/history?q=a');
    expect(r).toMatchObject({ kind: 'area', key: '/delivery', load });
  });

  it('resolves a sub-page of another area\'s entity to its own area first', () => {
    const own = async (): Promise<Area> => ({ pages: [] });
    const svc = async (): Promise<Area> => ({ pages: [] });
    AREAS.services = svc;
    AREAS['services/*/changes'] = own;
    expect(route('#/services/a/changes')).toMatchObject({ kind: 'area', load: own });
    expect(route('#/services/a/contract')).toMatchObject({ kind: 'area', load: svc });
    expect(route('#/services/a')).toMatchObject({ kind: 'area', load: svc });
  });

  it('routes the catalog to its area and lands a golden paths list on the Offerings tab', () => {
    expect(route('#/offerings?tab=golden-paths')).toMatchObject({ kind: 'area', key: '/offerings' });
    expect(route('#/golden-paths/http-service/create')).toMatchObject({ kind: 'area', key: '/golden-paths/http-service/create' });
    expect(route('#/golden-paths')).toEqual({ kind: 'redirect', to: '#/offerings?tab=golden-paths' });
    expect(route('#/fleet/golden-paths')).toEqual({ kind: 'redirect', to: '#/offerings?tab=golden-paths' });
    expect(route('#/fleet/golden-paths/http-service/create?x=1')).toEqual({ kind: 'redirect', to: '#/golden-paths/http-service/create?x=1' });
  });

  it('keys a page without its pins and drill', () => {
    expect(pageKey('/delivery/stages/')).toBe('/delivery');
    expect(viewKey('#/services/a?pin=svc:b&drill=x&tab=c')).toBe('/services/a?tab=c');
  });

  it('turns every server entity href into the app address, one way for every caller (frontend-09)', () => {
    for (const [from, to] of [
      ['/fleet/services/payments', '#/services/payments'], ['/fleet/externals/stripe', '#/externals/stripe'], ['/fleet/owners/team-a', '#/owners/team-a'],
      ['/fleet/domains/pay', '#/domains/pay'], ['/fleet/offerings/pg', '#/offerings/pg'], ['/fleet/sources/k8s-1', '#/sources/k8s-1'],
      ['/fleet/targets/eu%2Fpay%2Fapi', '#/targets/eu%2Fpay%2Fapi'], ['/fleet/repositories/r', '#/repositories/r'], ['/fleet/changes/pay?old=a', '#/changes/pay?old=a'],
      ['/fleet/revisions/x', '#/'], ['/fleet/environments/e', '#/'], ['/fleet/externals', '#/services?tab=externals'], ['/fleet/attention', '#/'],
      ['#/services/a', '#/services/a'], ['/services/a', '#/services/a'], ['', ''], [undefined, ''],
    ] as [string | undefined, string][]) expect(appHref(from), String(from)).toBe(to);
    expect(appHref('/fleet/revisions/x', { parentService: 'payments' })).toBe('#/services/payments');
    expect(route('#/fleet/externals/stripe')).toEqual({ kind: 'redirect', to: '#/externals/stripe' });
  });
});
