// Flow audit round 1, lane L2: the entity pages count, word and gate what they show.
//   B4  a target's drawing carries its findings, so it never reads all fine beside a target that is not compliant
//   B6  a finding's or a limitation's code reads in words; the code stays on data-code
//   B8  the cluster page lists the services its count names
//   C1  Change owner shows only to who may change the owner
//   M6  the person page words a role and draws no empty side
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { session } from '../../../lib/session.svelte.ts';
import ViewTarget from './ViewTarget.svelte';
import ViewCluster from './ViewCluster.svelte';
import ViewPerson from './ViewPerson.svelte';
import OwnerEdit from './OwnerEdit.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; session.data = null; });
const draw = (C: never, props: Record<string, unknown>) => {
  const t = document.createElement('div'); document.body.append(t);
  apps.push(mount(C, { target: t, props })); flushSync(); return t;
};
const meta = { asOf: '2026-11-09T12:00:00Z', completeness: 'complete' };

describe('flow audit L2: entity pages', () => {
  it('B4, B6: a target that is not compliant draws its findings and names each code in words', () => {
    const t = draw(ViewTarget as never, { m: { name: 'orders-service', key: 'k/prod/Deployment/orders-service', tkind: 'Deployment', comp: 'NonCompliant', cluster: 'hub', ns: 'prod', service: 'orders-service', version: '1.2.0', revisionMatch: 'exact', meta,
      runtime: [{ key: 'replicas', value: '4' }], labels: [], evidenceAt: meta.asOf, source: '', coverage: null, stale: false, quarantined: false,
      limitations: [{ code: 'EVIDENCE_MISSING', message: 'no trace source' }],
      findings: [{ code: 'INTERFACE_PROTOCOL_MISMATCH', severity: 'error', path: 'interfaces.http', message: 'the http interface answers with another protocol' }] } });
    const text = t.textContent!;
    expect(text).not.toMatch(/NonCompliant|INTERFACE_PROTOCOL_MISMATCH|EVIDENCE_MISSING/);
    expect(text).toContain('Interface protocol mismatch');
    expect(t.querySelector('[data-code="INTERFACE_PROTOCOL_MISMATCH"]')).not.toBeNull();
    // the drawing's findings node: one node, in the worst finding's tone, that opens the list
    expect(text).toContain('1 finding');
  });

  it('B8: the cluster page lists the services its count names', () => {
    const t = draw(ViewCluster as never, { m: { kind: 'cluster', name: 'eu-prod', state: 'approved', status: 'available', role: 'member', asOf: meta.asOf, environments: [], meta, code: null, srcs: [],
      aud: { page: { events: [], total: 0 }, objs: ['eu-prod'], label: 'eu-prod' }, servicesTotal: 3, services: [{ name: 'orders', state: 'err' }, { name: 'billing', state: 'ok' }] } });
    expect(t.textContent).toContain('3 services run here.');
    const rows = [...t.querySelectorAll('#cl-svcs li a')].map((a) => a.getAttribute('href'));
    expect(rows).toEqual(['#/services/orders', '#/services/billing']);
    expect(t.querySelector('#cl-svcs')!.textContent).toContain('1 more service run here that this answer does not list.');
  });

  it('C1: Change owner shows only to who may change the owner', () => {
    session.data = { mode: 'shared', user: 'pat', name: 'Pat', groups: ['platform'] } as never;
    expect(draw(OwnerEdit as never, { name: 'sms-gateway', team: 'messaging' }).querySelector('[data-owedit]')).toBeNull();
    session.data = { mode: 'shared', user: 'mia', name: 'Mia', groups: ['messaging'] } as never;
    expect(draw(OwnerEdit as never, { name: 'sms-gateway', team: 'messaging' }).querySelector('[data-owedit]')).not.toBeNull();
    // with no team named, the platform team owns it, as the page's own Edit reads it
    expect(draw(OwnerEdit as never, { kind: 'offering', name: 'postgresql', team: '' }).querySelector('[data-owedit]')).toBeNull();
  });

  it('M6: the person page words a role and draws no side for decisions it has none of', () => {
    const t = draw(ViewPerson as never, { m: { id: 'james.wilson', code: null, probs: {}, ans: { meta, identity: 'james.wilson', decisions: [], teams: [{ label: 'payments', role: 'dri', provenance: 'declared', ownerKey: 'team:payments' }] } } });
    expect(t.textContent).not.toMatch(/\bdri\b/);
    expect(t.textContent).toContain('directly responsible');
    expect(t.textContent).not.toContain('Recent decisions');
    expect(t.textContent).toContain('No decision lately.');
  });
});
