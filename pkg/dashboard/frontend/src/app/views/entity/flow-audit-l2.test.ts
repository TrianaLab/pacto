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
import { serveFacts, settle } from '../../data/facts.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; session.data = null; });
const draw = (C: never, props: Record<string, unknown>) => {
  const t = document.createElement('div'); document.body.append(t);
  apps.push(mount(C, { target: t, props })); flushSync(); return t;
};
const meta = { asOf: '2026-11-09T12:00:00Z', completeness: 'complete' };

describe('flow audit L2: entity pages', () => {
  it('B4, B6: a target that is not compliant draws its findings and names each code in words', async () => {
    // the target's counts are served (pkg/facts target.*)
    const { serveFacts, settle } = await import('../../data/facts.testkit.ts');
    serveFacts({ 'target.findings': { total: 1, known: true, rows: ['error INTERFACE_PROTOCOL_MISMATCH'], unit: 'finding' }, 'target.findingKinds': { total: 1, known: true, rows: ['INTERFACE_PROTOCOL_MISMATCH'], unit: 'kind' }, 'target.errors': { total: 1, known: true, rows: [], unit: 'error' } });
    const t = draw(ViewTarget as never, { m: { name: 'orders-service', key: 'k/prod/Deployment/orders-service', tkind: 'Deployment', comp: 'NonCompliant', cluster: 'hub', ns: 'prod', service: 'orders-service', version: '1.2.0', revisionMatch: 'exact', meta,
      runtime: [{ key: 'replicas', value: '4' }], labels: [], evidenceAt: meta.asOf, source: '', coverage: null, stale: false, quarantined: false,
      limitations: [{ code: 'EVIDENCE_MISSING', message: 'no trace source' }],
      findings: [{ code: 'INTERFACE_PROTOCOL_MISMATCH', severity: 'error', path: 'interfaces.http', message: 'the http interface answers with another protocol' }] } });
    await settle();
    const text = t.textContent!;
    expect(text).not.toMatch(/NonCompliant|INTERFACE_PROTOCOL_MISMATCH|EVIDENCE_MISSING/);
    expect(text).toContain('Interface protocol mismatch');
    expect(t.querySelector('[data-code="INTERFACE_PROTOCOL_MISMATCH"]')).not.toBeNull();
    // the drawing's findings node: one node, in the worst finding's tone, that opens the list
    expect(text).toContain('1 finding');
    // R6-15 (RC21): the finding names its concrete fix and opens it (the rule the drill's checks read), never only its words
    const fix = t.querySelector<HTMLAnchorElement>('[data-code="INTERFACE_PROTOCOL_MISMATCH"] a[data-fix]');
    expect(fix, 'the finding links its fix').not.toBeNull();
    expect(fix!.getAttribute('href')).not.toBe('#/services/orders-service?edit=1');
    expect(fix!.textContent).not.toMatch(/^Edit the contract of/);
  });

  it('B8: the cluster page lists the services its count names', async () => {
    serveFacts({ 'services||||9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34|': { total: 3, known: true, rows: ['orders', 'billing', 'ledger'], unit: 'service' } });
    const t = draw(ViewCluster as never, { m: { kind: 'cluster', name: 'eu-prod', uid: '9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34', state: 'approved', status: 'available', role: 'member', asOf: meta.asOf, environments: [], meta, code: null, srcs: [],
      aud: { page: { events: [], total: 0 }, objs: ['eu-prod'], label: 'eu-prod' }, services: [{ name: 'orders', state: 'err' }, { name: 'billing', state: 'ok' }] } });
    await settle();
    expect(t.querySelector('#cl-svcs-h')!.textContent).toContain('3 services');
    const rows = [...t.querySelectorAll('#cl-svcs li a')].map((a) => a.getAttribute('href'));
    // RC12: the list is the rows of the answer its count draws, a row the page's model does not hold included (never
    // "1 more service run here that this answer does not list")
    expect(rows).toEqual(['#/services/orders', '#/services/billing', '#/services/ledger']);
  });

  it('C1: Change owner changes for who may change the owner, and proposes for anyone else (builder round 10 C23)', () => {
    session.data = { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'pat', name: 'Pat', groups: ['platform'] } as never;
    expect(draw(OwnerEdit as never, { name: 'sms-gateway', team: 'messaging' }).querySelector('[data-owedit]')?.getAttribute('data-propose')).toBe('1');
    session.data = { self: { agent: false, teams: ['messaging'] }, mode: 'shared', signedIn: true, user: 'mia', name: 'Mia', groups: ['messaging'] } as never;
    expect(draw(OwnerEdit as never, { name: 'sms-gateway', team: 'messaging' }).querySelector('[data-owedit]')?.getAttribute('data-propose')).toBeNull();
  });

  it('M6: the person page words a role and draws no side for decisions it has none of', () => {
    const t = draw(ViewPerson as never, { m: { id: 'james.wilson', code: null, probs: {}, ans: { meta, identity: 'james.wilson', decisions: [], teams: [{ label: 'payments', role: 'dri', provenance: 'declared', ownerKey: 'team:payments' }], teamsMore: 2, said: 'Member of payments and 2 more teams.' } } });
    expect(t.textContent).not.toMatch(/\bdri\b/);
    expect(t.textContent).toContain('directly responsible');
    expect(t.textContent).not.toContain('Recent decisions');
    expect(t.textContent).toContain('Pacto records no decision of theirs lately.');
    // root review 18, item 13: the header and the drawing read the served sentence and rest count, never a slice of their own
    expect(t.textContent).toContain('Member of payments and 2 more teams.');
    expect(t.textContent).toContain('2 more teams');
  });
});
