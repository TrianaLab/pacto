// A data box's page (#452 Lane M item 9; cold test 3, B3 and C7): its Backups heading says the schedule in words, and a
// box the version running in the environment does not have yet offers no Back up now or Restore: it says which version to
// deliver first and links to where delivery happens.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { att } from '../../data/attention.svelte.ts';
import ViewDataBox from './ViewDataBox.svelte';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const route = { path: '/services/payments/data/database', seg: ['services', 'payments', 'data', 'database'], query: new URLSearchParams() };
const policy = { offering: 'backup', configuration: 'nightly', schedule: '0 2 * * *', retention: '14d', kind: 'databaseNative' };
const page = (backups: Record<string, unknown>, envs = ['prod'], more: Record<string, unknown> = {}) => {
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [] } as never);
  const t = document.createElement('div'); document.body.append(t);
  apps.push(mount(ViewDataBox, { target: t, props: { route, box: { service: 'payments', name: 'database', offering: 'postgresql', ref: 'r', envs, backups: { service: 'payments', configuration: 'database', restore: ['snapshot'], runs: [], range: null, policy, ...backups } as never, ...more } } }));
  flushSync(); return t;
};

describe('a data box\'s page', () => {
  it('says the schedule in words before anything else, and the retention in days', () => {
    expect(page({}).querySelector('#db-bk-h')!.textContent).toBe('Backups nightly: every day at 02:00 UTC, kept 14 days');
  });
  it('offers no Back up now or Restore while the version that adds the box is not delivered, and says what to do', () => {
    const t = page({ environment: 'prod', notDelivered: { version: '1.9.0', running: '1.7.0' } });
    expect(t.querySelector<HTMLButtonElement>('[data-db-backup-now]')!.disabled).toBe(true);
    expect(t.querySelector<HTMLButtonElement>('[data-db-restore]')!.disabled).toBe(true);
    const a = t.querySelector<HTMLAnchorElement>('[data-db-deliver]')!;
    expect(a.textContent).toBe('Deliver 1.9.0 to prod first');
    expect(a.getAttribute('href')).toBe('#/stages/payments/prod');
    expect(t.querySelector('[data-db-notdelivered]')!.textContent).toContain('prod runs payments 1.7.0, which does not have database yet');
    expect(t.querySelector('[data-db-range]'), 'no range belongs to a box that does not run').toBeNull();
    expect(t.querySelector('[data-act-why]')!.textContent, 'the reason stands beside the closed buttons').toBe('Both wait until payments 1.9.0 runs in prod.');
    for (const s of ['[data-db-backup-now]', '[data-db-restore]']) expect(t.querySelector(s)!.getAttribute('aria-describedby'), 'each names it (kit/Act)').toBe(t.querySelector('[data-act-why]')!.id);
  });
  it('r4 C1: Deliver … first opens the decision waiting for that version, wherever it waits now', () => {
    att.input = { agent: false, label: 'x', findings: [], waits: [], drafts: [], ciGap: null, decisions: [
      { key: 'p/a', svc: 'payments', ver: '1.8.0', env: 'prod', type: '', title: '', why: '', href: '#/delivery/decisions/pay-1-8-0', acts: [] },
      { key: 't/b', svc: 'payments', ver: '1.9.0', env: 'test', type: '', title: '', why: '', href: '#/delivery/decisions/pay-1-9-0', acts: [] }] };
    try {
      const t = page({ environment: 'prod', notDelivered: { version: '1.9.0', running: '1.7.0' } });
      expect(t.querySelector('[data-db-deliver]')!.getAttribute('href')).toBe('#/delivery/decisions/pay-1-9-0');
    } finally { att.input = null; }
  });
  it('r4 C13: restore is chosen per environment: each environment it runs in is one click away', () => {
    const t = page({ environment: 'prod', notDelivered: { version: '1.9.0', running: '1.7.0' } }, ['test', 'prod']);
    const envs = [...t.querySelectorAll<HTMLAnchorElement>('[data-db-env]')];
    expect(envs.map((a) => a.textContent)).toEqual(['test', 'prod']);
    expect(envs[0].getAttribute('href')).toBe('#/services/payments/data/database?env=test');
    expect(envs[1].getAttribute('aria-current')).toBe('page');
  });
  it('r4 C13: only an environment where it cannot act is closed, with its reason beside it', () => {
    const t = page({ environment: 'test' }, ['test', 'prod'], { env: 'test', blocked: { prod: 'payments 1.9.0 does not run in prod yet' } });
    const [test, prod] = [...t.querySelectorAll<HTMLAnchorElement>('[data-db-env]')];
    expect(test.getAttribute('aria-disabled')).toBeNull();
    expect(prod.getAttribute('aria-disabled')).toBe('true');
    expect(t.querySelector(`#${prod.getAttribute('aria-describedby')}`)!.textContent).toBe('payments 1.9.0 does not run in prod yet');
    expect(t.querySelector<HTMLButtonElement>('[data-db-restore]')!.disabled, 'test, where it runs, restores').toBe(false);
  });
  it('r4 C12: says where it stands, what the app receives and what is attached to it, in plain words', () => {
    const t = page({}, ['test'], { attached: [{ name: 'tls', offering: 'certificate' }], status: { uses: true, owner: 'team platform', provisioning: [
      { environment: 'test', phase: 'Ready', secret: 'payments-db-conn', entry: 'database' }, { environment: 'test', phase: 'Failed', entry: 'other' }] } });
    const what = t.querySelector('.db-what')!.textContent!;
    expect(what).not.toMatch(/claimed|as its configuration/);
    expect(t.querySelector('[data-db-env-status="test"]')!.textContent).toMatch(/Ready.*payments receives its connection details in the Secret payments-db-conn/);
    expect(t.querySelectorAll('[data-db-env-status]'), 'only its own configuration').toHaveLength(1);
    expect(t.querySelector('[data-db-attached]')!.textContent).toBe('Attached to it: tls (certificate).');
  });
  it('r4 C12: with no report, says what stays unknown until the provider reports', () => {
    const t = page({}, ['test'], { status: { uses: true, owner: 'team platform', provisioning: [] } });
    expect(t.querySelector('[data-db-status-none]')!.textContent).toContain('whether it is ready');
  });
});
