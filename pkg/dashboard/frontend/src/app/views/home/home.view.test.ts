// Home on the server's answers (#600, phase M4): the tiles, the answer sentence and the rail read the fleet map and the
// attention list; a figure the server cannot answer says unknown, never zero or all clear.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ViewHome from './ViewHome.svelte';
import { FleetMapStore } from '../../data/api/map.ts';
import { mapAnswer } from '../../../lib/fleetMap/testkit.ts';
import type { FleetMapAnswer, ProductAttentionList } from '../../../lib/api.ts';
import { route } from '../../router.ts';

const meta = (completeness: string) => ({ schemaVersion: 'v1', snapshotId: 's1', asOf: '2026-11-22T09:40:00Z', completeness }) as never;
const attention = (over: Partial<ProductAttentionList> = {}): ProductAttentionList => ({ meta: meta('complete'), items: [], count: 0, total: 0, limit: 500, offset: 0, truncated: false, categories: [], severities: { errors: 0, warnings: 0, infos: 0, unknown: 0 }, ...over }) as ProductAttentionList;
const store = () => new FleetMapStore({ map: async () => mapAnswer(), nodes: async () => ({ nodes: [], edges: [], total: 0 }) as never });

describe('Home', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  const show = (map: FleetMapAnswer, att: ProductAttentionList, hash = '#/') => {
    const r = route(hash);
    app = mount(ViewHome, { target: document.body, props: { store: store(), map, attention: att, route: (r as Extract<typeof r, { kind: 'area' }>).route } });
    flushSync();
  };

  it('fills the tiles, the answer and the rail from the server', () => {
    const items = [{ severity: 'error', category: 'non-compliant', summary: 'runtime check fails', entity: { key: 'service:orders', kind: 'service', label: 'orders', href: '/fleet/services/orders' } }] as never;
    show(mapAnswer('s1', { match: { percent: 87, coverage: 60, completeness: 'complete', services: { matched: 8, expectedOnly: 1, observedOnly: 0, insufficient: 1 } } as never, totals: { services: 12, inferred: 2, externals: 3, groups: 2, folded: 0, ribbons: 0, targets: 0 } }), attention({ items, severities: { errors: 1, warnings: 2, infos: 0, unknown: 0 }, categories: [{ category: 'non-compliant', count: 3 }] }));
    expect(document.querySelector('#kpi-v')?.textContent).toBe('87%of what Pacto can observe');
    expect(document.querySelector('#svc-v')?.textContent).toBe('15');
    expect(document.querySelector('#svc-sub')?.textContent).toBe('10 declared, 2 inferred, 3 external');
    expect(document.querySelector('#answer')?.textContent).toMatch(/^Yes\. 1 error and 2 warnings need someone/);
    expect(document.querySelector('#rail-n')?.textContent).toBe('1 errors and warnings');
    expect(document.querySelector('.ritem .t bdi')?.textContent).toBe('orders');
  });

  it('says unknown when nothing is observable and never all clear on a partial view', () => {
    show(mapAnswer('s1', { match: undefined }), attention({ meta: meta('partial') }));
    expect(document.querySelector('#kpi-v')?.textContent).toMatch(/^Unknown/);
    expect(document.querySelector('#answer')?.textContent).not.toMatch(/All clear/);
    expect(document.querySelector('#answer')?.textContent).toMatch(/unknown/);
  });

  it('draws the full-screen map on #/graph with its title and exit button', () => {
    show(mapAnswer(), attention(), '#/graph');
    expect(document.querySelector('#title')?.textContent).toBe('Fleet map');
    expect(document.querySelector('#map-fs')?.textContent).toBe('← Exit full screen');
    expect(document.body.classList.contains('fs')).toBe(true);
  });
});
