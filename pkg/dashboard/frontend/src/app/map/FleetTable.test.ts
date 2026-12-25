// The fleet drawing's Table view (#600 M16 phase 5): a server page at a time, so it pages at any size (5,000 rows here),
// searches through the address and lists a focused service's neighbourhood as it is.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import FleetTable from './FleetTable.svelte';
import { api } from '../../lib/api.ts';
import { forget } from '../data/core.ts';

const N = 5000;
const ALL = Array.from({ length: N }, (_, i) => ({ kind: 'service', key: `service:svc-${String(i).padStart(4, '0')}`, label: `svc-${String(i).padStart(4, '0')}`, href: '', owner: `team-${i % 40}`, domain: `d${i % 9}`, status: 'Compliant', version: '1.0.0', declaration: i % 10 ? 'declared' : 'inferred' }));
const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); forget(); location.hash = ''; });
const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const serve = () => vi.spyOn(api, 'fleetEntities').mockImplementation(async (q = {}) => {
  const hit = ALL.filter((e) => !q.text || e.label.includes(q.text));
  const off = q.offset ?? 0, lim = q.limit ?? 50;
  return { entities: hit.slice(off, off + lim), total: hit.length, count: Math.min(lim, hit.length - off), limit: lim, offset: off, truncated: false } as never;
});
const put = (props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(FleetTable, { target: d, props: props as never })); flushSync(); return d; };
const names = (d: Element) => [...d.querySelectorAll('tbody tr')].map((r) => r.querySelector('td')!.textContent!.trim());

describe('the fleet Table view', () => {
  it('pages 5,000 rows a server page at a time', async () => {
    const read = serve();
    location.hash = '#/?table=1';
    const d = put({ q: new URLSearchParams('table=1') });
    await settle();
    expect(names(d)).toHaveLength(50);
    expect(names(d)[0]).toBe('svc-0000');
    expect(d.querySelector('[data-total]')!.textContent, 'the rows this page holds; the pager says how many there are').toBe('The services of this page');
    expect(d.querySelector('[data-page="100"]'), 'the last page is one click away').not.toBeNull();
    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 50, offset: 0, sort: 'name' }));
    // inferred rows are muted, never a second list
    expect(d.querySelector('tbody tr')!.classList.contains('muted')).toBe(true);
    const last = put({ q: new URLSearchParams('table=1&tp=100') });
    await settle();
    expect(names(last)).toHaveLength(50);
    expect(names(last).at(-1)).toBe('svc-4999');
    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ offset: 4950 }));
  });

  it('searches through the address and the server', async () => {
    const read = serve();
    location.hash = '#/?table=1';
    const d = put({ q: new URLSearchParams('table=1&tq=svc-012') });
    await settle();
    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ text: 'svc-012' }));
    expect(d.querySelector('[data-total]')!.textContent).toBe('The services of this page');
    const input = d.querySelector<HTMLInputElement>('input[data-tq]')!;
    input.value = 'svc-4'; input.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toContain('tq=svc-4');
  });

  it('lists a focused service\'s neighbourhood as it is, and says an unread fleet is unknown', async () => {
    const near = [{ name: 'payments-service', kind: 'Service', team: '', domain: '', status: 'Unknown', version: '', href: '#/services/payments-service' }];
    const d = put({ q: new URLSearchParams(''), near });
    expect(names(d)).toEqual(['payments-service']);
    vi.spyOn(api, 'fleetEntities').mockRejectedValue(new Error('down'));
    const u = put({ q: new URLSearchParams('') });
    await settle();
    expect(u.querySelector('[role=alert]')!.textContent).toContain('unknown');
  });
});
