/**
 * The Data sources diagram (#600 P31): kinds by role around Pacto, a zoom kept in the URL
 * that lists a kind's instances or a cluster's coverage, and Esc to zoom out.
 */
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import SourceMap from './SourceMap.svelte';

const sources = [
  { id: 'eu', kind: 'kubernetes', status: 'available', revisionCount: 1, targetCount: 2, lastSuccessfulSync: '2026-11-20T09:00:00Z', cluster: { id: 'u1', name: 'eu-prod' } },
  { id: 'us', kind: 'kubernetes', status: 'unavailable', revisionCount: 0, targetCount: 0, error: { code: 'SOURCE_UNREACHABLE', message: 'dial tcp: timeout' } },
  { id: 'tempo', kind: 'traces', status: 'partial', revisionCount: 0, targetCount: 0, cluster: { id: 'u1' } },
];
const clusters = [{ id: 'u1', name: 'eu-prod', status: 'available', targets: 2 }];

let c: ReturnType<typeof mount> | null = null;
let target: HTMLElement;
function render(focus = '') {
  location.hash = `#/fleet/sources${focus ? `?focus=${encodeURIComponent(focus)}` : ''}`;
  window.dispatchEvent(new HashChangeEvent('hashchange'));
  target = document.createElement('div');
  document.body.appendChild(target);
  c = mount(SourceMap, { target, props: { sources, clusters, focus } });
  flushSync();
}
afterEach(() => { if (c) unmount(c); c = null; target?.remove(); location.hash = ''; });

describe('SourceMap', () => {
  it('draws Pacto, the roles the sources play and the clusters, with a key and a summary', () => {
    render();
    expect(target.textContent).toContain('Pacto');
    expect(Array.from(target.querySelectorAll('[data-testid="source-map-role"] h3')).map((h) => h.textContent)).toEqual(['Clusters', 'Observability']);
    const k8s = target.querySelector('[data-testid="source-map-node"]') as HTMLAnchorElement;
    expect(k8s.textContent).toContain('1 unavailable · 1 available');
    expect(target.querySelector('[data-testid="source-map-cluster"]')?.getAttribute('href')).toBe('#/fleet/sources?focus=cluster%3Au1');
    expect(target.textContent).toContain('How to read this');
  });

  it('zooms to a kind: every instance with its last read, cluster and error, and the heading takes focus', async () => {
    render('kind:kubernetes');
    const items = Array.from(target.querySelectorAll('[data-testid="source-map-instance"]'));
    expect(items).toHaveLength(2);
    expect(items[0].querySelector('a')?.getAttribute('href')).toBe('#/fleet/sources/eu');
    expect(items[0].textContent).toContain('eu-prod');
    expect(items[1].textContent).toContain('SOURCE_UNREACHABLE');
    await tick(); await tick();
    expect(document.activeElement?.id).toBe('sm-zh');
    expect(target.querySelector('[data-testid="source-map-node"]')).toBeNull();
  });

  it('zooms to a cluster: what Pacto sees in it, role by role, unknown where nothing reads it', () => {
    render('cluster:u1');
    const rows = Array.from(target.querySelectorAll('[data-testid="source-map-coverage"] li')).map((li) => li.textContent?.replace(/\s+/g, ' ').trim());
    expect(rows).toContain('Clusters ✓available');
    expect(rows).toContain('Observability ▲partial');
    expect(rows).toContain('Evidence ?no source');
  });

  it('zooms out on Esc and on a click outside the card', () => {
    render('kind:traces');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(location.hash).toBe('#/fleet/sources');
    location.hash = '#/fleet/sources?focus=kind%3Atraces';
    (target.querySelector('[data-testid="source-map-zoom"]') as HTMLElement).click();
    expect(location.hash).toBe('#/fleet/sources');
  });
});
