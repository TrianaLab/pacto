import { describe, it, expect, afterEach } from 'vitest';
import { route, pageKey, viewKey, legacyHref, AREAS, type Area } from './router.ts';

const PORTED = { ...AREAS };

describe('the port router', () => {
  afterEach(() => { for (const k of Object.keys(AREAS)) delete AREAS[k]; Object.assign(AREAS, PORTED); });

  it('canonicalises an empty or broken address to Home', () => {
    for (const h of ['', '#', '#/undefined', '#null']) expect(route(h)).toEqual({ kind: 'redirect', to: '#/' });
  });

  it('lands the superseded #/fleet scheme on the mockup addresses', () => {
    expect(route('#/fleet/services/payments-service')).toEqual({ kind: 'redirect', to: '#/services/payments-service' });
    expect(route('#/fleet/graph')).toEqual({ kind: 'redirect', to: '#/graph' });
    expect(route('#/fleet')).toEqual({ kind: 'redirect', to: '#/' });
    expect(route('#/vulnerabilities')).toEqual({ kind: 'redirect', to: '#/?show=all&lens=security' });
  });

  it('shows the not-yet state with the same place on the current dashboard for an unported area', () => {
    const r = route('#/services/payments-service?tab=x');
    expect(r.kind).toBe('notyet');
    if (r.kind === 'notyet') {
      expect(r.legacy).toBe('./#/fleet/services/payments-service');
      expect(r.route.seg).toEqual(['services', 'payments-service']);
      expect(r.route.query.get('tab')).toBe('x');
    }
    expect(legacyHref('/delivery/history')).toBe('./#/delivery/history');
    expect(legacyHref('/')).toBe('./#/fleet');
  });

  it('resolves a ported area to its chunk, keyed by page', () => {
    const load = async () => ({ default: (() => {}) as unknown as Area['default'] });
    AREAS.delivery = load;
    const r = route('#/delivery/history?q=a');
    expect(r).toMatchObject({ kind: 'area', key: '/delivery', load });
  });

  it('routes the catalog to its area and lands a golden paths list on the Offerings tab', () => {
    expect(route('#/offerings?tab=golden-paths')).toMatchObject({ kind: 'area', key: '/offerings' });
    expect(route('#/golden-paths/http-service/create')).toMatchObject({ kind: 'area', key: '/golden-paths/http-service/create' });
    expect(route('#/golden-paths')).toEqual({ kind: 'redirect', to: '#/offerings?tab=golden-paths' });
    expect(route('#/fleet/golden-paths')).toEqual({ kind: 'redirect', to: '#/offerings?tab=golden-paths' });
  });

  it('keys a page without its pins and drill', () => {
    expect(pageKey('/delivery/stages/')).toBe('/delivery');
    expect(viewKey('#/services/a?pin=svc:b&drill=x&tab=c')).toBe('/services/a?tab=c');
  });
});
