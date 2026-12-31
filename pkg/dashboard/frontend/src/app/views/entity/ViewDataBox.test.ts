// A data box's page (#452 Lane M item 9; cold test 3, B3 and C7): its Backups heading says the schedule in words, and a
// box the version running in the environment does not have yet offers no Back up now or Restore: it says which version to
// deliver first and links to where delivery happens.
import { servedAll } from '../../../test-served.ts';
import { describe, it, expect, afterEach, vi } from 'vitest';
import { cronWords } from '../../kit/cron.ts'; // cold test 16 C7: the schedule on the reader's clock
import { mount, unmount, flushSync } from 'svelte';
import { att } from '../../data/attention.svelte.ts';
import ViewDataBox, { REFRESH_MS } from './ViewDataBox.svelte';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const route: { path: string; seg: string[]; query: URLSearchParams } = { path: '/services/payments/data/database', seg: ['services', 'payments', 'data', 'database'], query: new URLSearchParams() };
const policy = { offering: 'backup', configuration: 'nightly', schedule: '0 2 * * *', retention: '14d', kind: 'databaseNative' };
const page = (backups: Record<string, unknown>, envs = ['prod'], more: Record<string, unknown> = {}, q = '') => {
  route.query = new URLSearchParams(q);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [] } as never);
  const t = document.createElement('div'); document.body.append(t);
  apps.push(mount(ViewDataBox, { target: t, props: { route, box: { service: 'payments', name: 'database', offering: 'postgresql', ref: 'r', envs, backups: { service: 'payments', configuration: 'database', restore: ['snapshot'], runs: [], range: null, policy, ...backups } as never, ...more } } }));
  flushSync(); return t;
};

describe('a data box\'s page', () => {
  // round 3 W13 (RC21): a failed run names why and the step that follows
  it('says why a backup run failed and offers the step that follows', async () => {
    // the failures since the newest success are served (pkg/facts databox.failedSinceSuccess, newest first: each its reason)
    const { serveFacts, settle } = await import('../../data/facts.testkit.ts');
    serveFacts({ 'databox.failedSinceSuccess': { total: 1, known: true, rows: ['the bucket refused the write.'], unit: 'run' }, 'databox.backupsKept': { total: 0, known: true, rows: [], unit: 'backup' } });
    const t = page({ runs: [{ name: 'r1', status: 'failed', at: '2026-11-01T02:00:00Z', kind: 'databaseNative', reason: 'the bucket refused the write.' }] }, ['prod'], {}, 'env=prod');
    await settle();
    const c = t.querySelector('[data-db-failed]')!;
    expect(c.textContent?.replace(/\s+/g, ' ')).toContain('1 run failed.');
    expect(c.getAttribute('title')).toBe('The last: the bucket refused the write');
    expect(c.querySelector('[data-db-failed-next]')).not.toBeNull();
  });
  it('says the schedule in words before anything else, and the retention in days', () => {
    expect(page({}).querySelector('#db-bk-h')!.textContent).toBe(`Backups nightly: ${cronWords('0 2 * * *')}, kept 14 days`);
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
    expect(t.querySelector('[data-act-why]')!.textContent, 'the reason stands beside the closed buttons').toBe('Deliver payments 1.9.0 to prod first: prod runs payments 1.7.0, which does not have database yet.');
    for (const s of ['[data-db-backup-now]', '[data-db-restore]']) expect(t.querySelector(s)!.getAttribute('aria-describedby'), 'each names it (kit/Act)').toBe(t.querySelector('[data-act-why]')!.id);
  });
  it('r4 C1: Deliver … first opens the decision waiting for that version, wherever it waits now', () => {
    att.input = servedAll({ agent: false, label: 'x', findings: [], waits: [], drafts: [], ciGap: null, decisions: [
      { key: 'p/a', svc: 'payments', ver: '1.8.0', env: 'prod', type: '', title: '', why: '', href: '#/delivery/decisions/pay-1-8-0', acts: [] },
      { key: 't/b', svc: 'payments', ver: '1.9.0', env: 'test', type: '', title: '', why: '', href: '#/delivery/decisions/pay-1-9-0', acts: [] }] });
    try {
      const t = page({ environment: 'prod', notDelivered: { version: '1.9.0', running: '1.7.0' } });
      expect(t.querySelector('[data-db-deliver]')!.getAttribute('href')).toBe('#/delivery/decisions/pay-1-9-0');
    } finally { att.input = null; }
  });
  it('r4 C13: restore is chosen per environment: each environment it runs in is one click away', async () => {
    const t = page({ environment: 'prod', notDelivered: { version: '1.9.0', running: '1.7.0' } }, ['test', 'prod']);
    const envs = [...t.querySelectorAll<HTMLAnchorElement>('[data-db-env]')];
    expect(envs.map((a) => a.textContent)).toEqual(['test', 'prod']);
    expect(envs[0].getAttribute('href')).toBe('#/services/payments/data/database?env=test');
    // cold test 11 C12: with several environments nothing is chosen for a destructive action until the person picks one
    expect(envs.map((a) => a.getAttribute('aria-current'))).toEqual([null, null]);
    const n = page({ environment: 'prod' }, ['test', 'prod']);
    expect(n.querySelector<HTMLButtonElement>('[data-db-restore]')!.disabled).toBe(true);
    expect(n.querySelector('#db-why')!.textContent).toContain('Choose where first');
    const p = page({ environment: 'prod', runs: [{ name: 'db-1', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-14T12:02:00Z', status: 'succeeded' }] }, ['test', 'prod'], {}, 'env=prod');
    expect([...p.querySelectorAll('[data-db-env]')].map((a) => a.getAttribute('aria-current'))).toEqual([null, 'true']);
    // R12-01: the owner is read before Restore is decided (loading, never refused meanwhile)
    await vi.waitFor(() => expect(p.querySelector<HTMLButtonElement>('[data-db-restore]')!.disabled).toBe(false));
    // cold test 17 M5: with no backup and no point in time, Restore… is disabled and says why
    const none = page({ environment: 'prod' }, ['prod'], {}, 'env=prod');
    expect(none.querySelector<HTMLButtonElement>('[data-db-restore]')!.disabled).toBe(true);
    expect(none.querySelector('#db-why')!.textContent).toContain('There is no backup to restore from');
  });
  it('cold test 10 C9, C16: lists only the environments where the version that has it runs, in the subtitle and the choice', async () => {
    const t = page({ environment: 'test', runs: [{ name: 'db-1', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-14T12:02:00Z', status: 'succeeded' }] }, ['test', 'prod', 'dev'], { env: 'test', blocked: { prod: 'payments 1.9.0 does not run in prod yet' } }, 'env=test');
    expect([...t.querySelectorAll('[data-db-env]')].map((a) => a.textContent), 'prod still runs an older version').toEqual(['test', 'dev']);
    expect(t.textContent).toContain('postgresql that payments uses, in test and dev.');
    await vi.waitFor(() => expect(t.querySelector<HTMLButtonElement>('[data-db-restore]')!.disabled, 'test, where it runs, restores').toBe(false));
  });
  it('cold test 10 C9: one status row per environment, however many reports name it', () => {
    const t = page({}, ['test', 'prod'], { status: { uses: true, owner: 'team platform', provisioning: [
      { environment: 'test', phase: 'Ready', secret: 'a', entry: 'database' }, { environment: 'test', phase: 'Ready', secret: 'a', entry: 'database' }, { environment: 'prod', phase: 'Provisioning', entry: 'database' }] } });
    expect([...t.querySelectorAll('[data-db-env-status]')].map((r) => r.getAttribute('data-db-env-status'))).toEqual(['test', 'prod']);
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
  it('r4 C12, cold test 15 C2: with no report, says so where it is delivered, from the one rule the Data section reads', () => {
    const t = page({}, ['test'], { status: { uses: true, owner: 'team platform', provisioning: [] } });
    const row = t.querySelector('[data-db-env-status="test"]')!;
    expect(row.getAttribute('data-db-run-phase')).toBe('unreported');
    expect(row.textContent).toMatch(/No report yet.*payments receives its connection details once its provider reports it/);
    expect(row.textContent, 'never Can\'t tell beside Ready on another surface').not.toContain("Can't tell");
    apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = '';
    expect(page({}, [], { status: { uses: true, owner: 'team platform', provisioning: [] } }).querySelector('[data-db-status-none]')!.textContent, 'delivered nowhere').toContain('whether it is ready');
  });
  it('cold test 11 B3: reads the recovery record: a database created minutes ago offers no week, and one with its own log and no policy offers Add a backup', () => {
    const range = { from: '2026-12-14T11:55:00Z', to: '2026-12-14T12:00:00Z', continuous: true, since: 'created', days: 7 };
    let t = page({ range }, ['prod']);
    expect(t.querySelector('[data-db-range]')!.textContent).toMatch(/\(when it started recording changes\) to now, \d{4}-\d\d-\d\d \d\d:\d\d \(.+\)\.$/);
    expect(t.querySelector('[data-db-backup-now]')).not.toBeNull();
    apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = '';
    t = page({ range, policy: null, restore: ['pointInTime'] }, ['prod']);
    expect(t.querySelector('[data-db-backups]'), 'its own log shows the section').not.toBeNull();
    expect(t.querySelector('[data-db-backup-now]'), 'Back up now needs a policy').toBeNull();
    expect(t.querySelector('[data-db-backups] [data-db-addbackup]')!.textContent).toBe('Add a backup');
    apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = '';
    t = page({}, ['prod']);
    expect(t.querySelector('[data-db-range-none]')!.textContent).toContain('without a backup bucket');
  });
  it('cold test 12 B3: a request that ended without running stays listed with how and why it ended', () => {
    const t = page({ ended: [{ namespace: 'prod', name: 'pw-restore-3', type: 'restore', phase: 'Concluded', by: 'alice@example.com', created: '2026-12-14T12:04:00Z', outcome: 'Superseded', reason: 'a newer restore replaces it', finished: '2026-12-14T12:10:00Z' }] }, ['prod']);
    const li = t.querySelector('[data-db-ended-op="Superseded"]')!;
    // r14 M7: a person who is not signed in reads in full, never a name guessed from the identity
    expect(li.textContent).toMatch(/^– Restore asked for by alice@example\.com .+ ago replaced .+ ago: a newer restore replaces it$/);
    expect(li.querySelector('a')!.getAttribute('href')).toContain('pw-restore-3');
  });
  it('cold test 12 C8: says what a restore can start from as the record has it, and links a point in time it cannot do to its fix', async () => {
    const { serveFacts, settle } = await import('../../data/facts.testkit.ts');
    serveFacts({ 'databox.backupsKept': { total: 1, known: true, rows: ['db-1302'], unit: 'backup' }, 'databox.failedSinceSuccess': { total: 0, known: true, rows: [], unit: 'run' } });
    let t = page({ restore: ['snapshot', 'pointInTime'], runs: [{ name: 'db-1302', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-14T12:02:00Z', status: 'succeeded' }] }, ['prod']);
    await settle();
    const said = t.querySelector('[data-db-restore-from]')!;
    expect(said.textContent).toBe('Restores from a backup (1 backup kept). Scheduled backups need no bucket. Point-in-time restore needs a backup bucket. Set a backup bucket on database.');
    expect(said.querySelector('a[data-db-pit-fix]')!.getAttribute('href')).toContain('focus=database');
    // text diet: a run row names the run; its kind in words is its tooltip
    expect(t.querySelector('[data-db-run="succeeded"]')!.textContent).toContain('db-1302');
    expect(t.querySelector('[data-db-run="succeeded"] .more[title]')!.getAttribute('title'), 'kinds in words').toBe('database backup');
    apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = '';
    serveFacts({ 'databox.backupsKept': { total: 0, known: true, rows: [], unit: 'backup' }, 'databox.failedSinceSuccess': { total: 0, known: true, rows: [], unit: 'run' } });
    t = page({ restore: ['snapshot', 'pointInTime'], range: { from: '2026-12-01T00:00:00Z', to: '2026-12-08T00:00:00Z', continuous: true, since: 'retention', days: 7 } }, ['prod']);
    await settle();
    expect(t.querySelector('[data-db-restore-from]')!.textContent).toBe('Restores from a backup (none has finished yet) or a point in time.');
  });
  it('cold test 11 C10: a backup asked for is a run until it is done, and the page reads itself again while it moves', () => {
    vi.useFakeTimers();
    try {
      const seen = vi.fn(); window.addEventListener('pacto:refresh', seen);
      const t = page({ pending: [{ namespace: 'prod', name: 'pw-backup', type: 'backup', phase: 'Running', by: 'alice@example.com', created: '2026-12-14T12:00:00Z' }] }, ['prod']);
      const run = t.querySelector('[data-db-run="pending"]')!;
      expect(run.textContent).toContain('Back up now by alice@example.com, running');
      expect(t.textContent, 'a pending backup is a run').not.toContain('no backup run of');
      expect(t.querySelector('[data-db-asked]'), 'restores stay apart').toBeNull();
      vi.advanceTimersByTime(REFRESH_MS);
      expect(seen).toHaveBeenCalledTimes(1);
      window.removeEventListener('pacto:refresh', seen);
    } finally { vi.useRealTimers(); }
  });
  it('cold test 11 C10: a settled page does not read itself again', () => {
    vi.useFakeTimers();
    try {
      const seen = vi.fn(); window.addEventListener('pacto:refresh', seen);
      page({}, ['prod']);
      vi.advanceTimersByTime(REFRESH_MS * 3);
      expect(seen).not.toHaveBeenCalled();
      window.removeEventListener('pacto:refresh', seen);
    } finally { vi.useRealTimers(); }
  });
});

describe('cold test 14 C7: Back up now updates the page live', () => {
  it('says the backup was sent at once, reads itself again until its record shows and leaves, then stops', async () => {
    const { OP_WRITTEN } = await import('./OpsGroup.svelte');
    const { FOLLOW_MS } = await import('./ViewDataBox.svelte');
    vi.useFakeTimers();
    try {
      const t = page({ environment: 'prod' });
      expect(t.querySelector('.db-runs')!.textContent).toContain('no backup run of');
      const seen = vi.fn(); window.addEventListener('pacto:refresh', seen);
      window.dispatchEvent(new CustomEvent(OP_WRITTEN, { detail: { name: 'payments-backup-1', type: 'backup' } }));
      flushSync();
      expect(t.querySelector('[data-db-run=sent]')!.textContent, 'a running state the moment it is written').toContain('Back up now: sent');
      expect(t.querySelector('.db-runs')!.textContent).not.toContain('no backup run of');
      vi.advanceTimersByTime(REFRESH_MS * 2);
      expect(seen, 'it reads itself again while it follows the operation').toHaveBeenCalledTimes(2);
      vi.advanceTimersByTime(FOLLOW_MS);
      flushSync();
      expect(t.querySelector('[data-db-run=sent]'), 'after FOLLOW_MS it stops following').toBeNull();
      seen.mockClear(); vi.advanceTimersByTime(REFRESH_MS * 2);
      expect(seen, 'and stops reading').not.toHaveBeenCalled();
      window.removeEventListener('pacto:refresh', seen);
    } finally { vi.useRealTimers(); }
  });
});

// R17-10 (RC99): an operation is drawn from the moment it is sent, held for its Undo window: the restore is listed as asked
// for at once (before, nothing showed until the window ended and its record was read), Undo takes it off again, and once
// written it reads as on its way until its record shows
describe('R17-10: a restore on its way is listed at once, and Undo takes it off', () => {
  it('draws the restore the moment it is sent, drops it on Undo, and keeps it once written', async () => {
    const { OP_WRITTEN } = await import('./OpsGroup.svelte');
    const t = page({ environment: 'prod' });
    expect(t.querySelector('[data-db-asked-op=sent]')).toBeNull();
    window.dispatchEvent(new CustomEvent(OP_WRITTEN, { detail: { name: '', type: 'restore' } }));
    flushSync();
    expect(t.querySelector('[data-db-asked-op=sent]')!.textContent).toContain('Restore asked for by you now');
    expect(t.querySelector('[data-db-asked-op=sent]')!.textContent).toContain('Undo');
    window.dispatchEvent(new CustomEvent(OP_WRITTEN, { detail: { name: '', type: 'restore', undone: true } }));
    flushSync();
    expect(t.querySelector('[data-db-asked-op=sent]'), 'Undo takes it off').toBeNull();
    window.dispatchEvent(new CustomEvent(OP_WRITTEN, { detail: { name: 'payments-restore-1', type: 'restore' } }));
    flushSync();
    expect(t.querySelector('[data-db-asked-op=sent]')!.textContent).toContain('Pacto is reading its record');
  });
});

// unified audit round 1, U40 (RC35): a restore offers the box's own kind of backup first, newest first, objects last
import { restoreRuns } from '../../data/api/databox.ts';
it('a restore preselects a backup of the box kind, never an objects backup while one exists', () => {
  const runs = [{ name: 'velero-new', kind: 'Backup.velero.io', taken: '2026-11-09T10:00:00Z' }, { name: 'db-old', kind: 'Backup.postgresql.cnpg.io', taken: '2026-11-07T10:00:00Z' }, { name: 'db-new', kind: 'Backup.postgresql.cnpg.io', taken: '2026-11-08T10:00:00Z' }, { name: 'snap', kind: 'VolumeSnapshot', taken: '2026-11-09T11:00:00Z' }];
  expect(restoreRuns(runs).map((r) => r.name)).toEqual(['db-new', 'db-old', 'snap', 'velero-new']);
  expect(restoreRuns([runs[0]]).map((r) => r.name)).toEqual(['velero-new']);
});

describe('cold test 15 M2: a followed operation ends its running toast', () => {
  it('says it is done once its record left or a new run landed', async () => {
    const { followed, doneWords } = await import('./ViewDataBox.svelte');
    expect(followed(false, true, false)).toBe('seen');
    expect(followed(true, false, false)).toBe('done');
    expect(followed(false, false, true)).toBe('done');
    expect(followed(true, true, false)).toBe('');
    expect(doneWords('backup', 'postgresql', 'test')).toBe('Backup of postgresql in test is done.');
    expect(doneWords('restore', 'postgresql', '')).toBe('Restore of postgresql is done.');
  });
});

// R11-08 (RC33): a data box's Audit section reads its events in every environment unless the person chose one: the box's
// fallback environment (its first) never filters the log, so events recorded with no environment are not hidden
describe('a data box\'s Audit section (R11-08)', () => {
  const auditHref = (t: HTMLElement) => new URLSearchParams(t.querySelector<HTMLAnchorElement>('.aud-all a')!.getAttribute('href')!.split('?')[1]);
  it('carries no environment the person did not choose', () => {
    vi.spyOn(api, 'audit').mockResolvedValue({ events: [], total: 0 } as never);
    expect(auditHref(page({ environment: 'prod' }, ['prod'])).has('env')).toBe(false);
  });
  it('carries the environment the person chose', () => {
    vi.spyOn(api, 'audit').mockResolvedValue({ events: [], total: 0 } as never);
    expect(auditHref(page({ environment: 'prod' }, ['prod'], {}, 'env=prod')).get('env')).toBe('prod');
  });
});
