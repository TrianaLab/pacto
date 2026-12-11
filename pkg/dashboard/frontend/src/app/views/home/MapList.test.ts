// Home's teams view explains an owner dispute: the OWNER_CONFLICT limitation names the owners that disagree, so the line
// under "Teams by attention" says why a service ranks under no team, as text (never markup from the API).
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import MapList from './MapList.svelte';
import { mapAnswer } from '../../../lib/fleetMap/testkit.ts';

const conflict = 'targets of orders-service are linked by tag (inferred) to revisions that declare different owners: commerce-team and team/commerce';
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('MapList teams', () => {
  it('names each owner dispute under the teams, as text', () => {
    location.hash = '#/?group=team';
    const map = mapAnswer('s', { groupBy: 'team', meta: { ...mapAnswer().meta, limitations: [{ code: 'OWNER_CONFLICT', source: 'fleet', message: conflict }, { code: 'OTHER', message: '<b>x</b>' }] } });
    app = mount(MapList, { target: document.body, props: { map, group: 'team', clusters: null } });
    flushSync();
    const lines = [...document.querySelectorAll('.ov-conflict')].map((p) => p.textContent?.trim());
    expect(lines).toEqual([`▲ ${conflict.replace(/^t/, 'T')}`]);
  });
  it('draws no line when nothing is disputed', () => {
    location.hash = '#/?group=team';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'team' }), group: 'team', clusters: null } });
    flushSync();
    expect(document.querySelector('.ov-conflict')).toBeNull();
  });
});

describe('MapList environments (M15l services P19)', () => {
  it('links each environment to its panel on the Delivery map, as every other grouping links its rows', () => {
    location.hash = '#/?group=env';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'environment' }), group: 'env', clusters: null } });
    flushSync();
    const as = [...document.querySelectorAll<HTMLAnchorElement>('#map-list ol.rows a.t1')];
    expect(as.length).toBeGreaterThan(0);
    for (const a of as) expect(a.getAttribute('href')).toBe(`#/delivery?focus=${encodeURIComponent('env:' + a.textContent)}`);
  });
});
