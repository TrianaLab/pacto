// R7-02 (RC12), the property: over every mix of states, the advisory's Affected count never holds a VEX "not affected"
// service, and every Unknown figure the page says is the answer's one count (summary.unknown), never the 3 a group shows
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { vulnFacts, vState, vulnBar } from './vuln.ts';
import ViewVuln from '../../views/arrives/ViewVuln.svelte';
import { fromWire } from '../fact.svelte.ts';

const item = (service: string, status: string, env = 'prod', reason?: string) => ({ service, serviceKey: 'service:' + service, status, reason, revision: { key: `${service}@1.0.0`, version: '1.0.0' }, runsIn: env ? [{ environment: env, target: `c/${env}/Deployment/${service}`, cluster: 'c' }] : [], runsInTotal: env ? 1 : 0, owner: 'team-' + service, consumers: { items: [], total: 0 }, packages: [{ name: 'openssl', version: '3.0.1' }], severity: 'high' });
const adv = (items: ReturnType<typeof item>[], unknown: number) => ({ asOf: '2026-12-23T10:00:00Z', completeness: 'complete', total: items.length, items, summary: { affected: items.filter((i) => i.status === 'affected').length, underInvestigation: 0, notAffected: items.filter((i) => i.status === 'notAffected').length, unknown } }) as never;

describe('vulnFacts', () => {
  const mixes: [string, ReturnType<typeof item>[], number][] = [
    ['3 affected and 1 VEX', [item('a', 'affected'), item('b', 'affected', 'staging'), item('c', 'affected', ''), item('d', 'notAffected')], 0],
    ['affected, VEX and 400 unknown with 4 on the page', [item('a', 'affected'), item('d', 'notAffected'), ...['u1', 'u2', 'u3', 'u4'].map((s) => item(s, 'unknown', 'prod', 'noSbom'))], 400],
  ];
  it.each(mixes)('%s', (_n, items, unknown) => {
    const a = adv(items, unknown);
    const f = vulnFacts(a);
    expect(f.affected.total).toBe(items.filter((i) => i.status === 'affected').length);
    expect(f.affected.rows.some((it) => vState(it).vex)).toBe(false);
    expect(f.unknown.total).toBe(Math.max(unknown, items.filter((i) => i.status === 'unknown').length));
    for (const g of f.groups.filter((x) => x.label.startsWith('Unknown'))) expect(g.items.length).toBeLessThanOrEqual(3);
    const F = (total: number) => fromWire({ key: '', total, known: true, rows: [], unit: 'service', scope: {}, asOf: '' });
    const b = vulnBar({ prod: F(1), elsewhere: F(1), none: F(1), vex: F(1), unk: F(unknown) });
    expect(b.segs.find((s) => s.cls === 'vl-unk')!.n, 'the bar lays out the served Unknown figure').toBe(unknown);
  });
  it('the page says one Affected figure and one Unknown figure', () => {
    location.hash = '#/vulnerabilities/CVE-2026-48213';
    const a = adv([item('a', 'affected'), item('b', 'affected'), item('c', 'affected', ''), item('d', 'notAffected'), ...['u1', 'u2', 'u3', 'u4'].map((s) => item(s, 'unknown', 'prod', 'noSbom'))], 400);
    const d = document.createElement('div'); document.body.append(d);
    const app = mount(ViewVuln, { target: d, props: { id: 'CVE-2026-48213', adv: a, gates: [] } });
    flushSync();
    // one figure, one place (2026-12-29): the revisions list no longer heads itself with a second, mixed-unit count
    expect(d.querySelector('[data-vheading]')).toBeNull();
    const unk = [...d.textContent!.matchAll(/(\d+) (?:revisions? )?Unknown\b/g)].map((m) => m[1]);
    // the only Unknown count the page may say is the answer's own (the legend's served figure, once read)
    expect([...new Set(unk)].every((x) => x === '400')).toBe(true);
    unmount(app);
  });
});
afterEach(() => { document.body.innerHTML = ''; });

// R17-08 (RC64): an exception's record covers every affected revision of its service; Exceptions in force names each of
// them, as its Result did ("revisions 1.1.0, 1.2.0"), so the drawer is given every revision, never one row per service
import { exceptable, exceptionsInForce } from './vuln.ts';
it('Exceptions in force names every revision the exception covers', () => {
  const rev = (v: string) => ({ ...item('rec', 'affected'), revision: { key: `rec@${v}`, version: v }, exception: { id: 'CVE-1', until: '2026-11-23', signer: 'Alice', reason: 'r' } });
  const F = vulnFacts({ items: [rev('1.2.0'), rev('1.1.0')], total: 2, summary: {} } as never);
  expect(exceptionsInForce(exceptable(F.hits)).rows[0].revs).toEqual(['1.2.0', '1.1.0']);
  expect(exceptionsInForce(exceptable(F.affected.rows)).rows[0].revs, 'one row per service loses a revision').toEqual(['1.2.0']);
});
