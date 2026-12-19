import { describe, it, expect } from 'vitest';
import { storeStatus, dataOfferings, domainsFrom, liveWord, attachmentsOf, dataSummary, restoreChoices, runsIn, perEnvironment, recoveryRefusal, recoveryWords, restoreImpact, showsBackups } from './databox.ts';
import { localStamp } from '../../kit/kit.ts';

// The Data row of a service page says where a box stands from the same lifecycle as its page (cold test 3, C3): a box
// the running version does not have yet is published and not delivered, never "no run yet".
describe('storeStatus', () => {
  const policy = { offering: 'backup', configuration: 'nightly' };
  it('says a box the running version lacks is published and not delivered', () => {
    expect(storeStatus({ policy, environment: 'test', notDelivered: { version: '1.9.0', running: '1.8.0' }, runs: [] } as never)).toEqual({ status: 'in 1.9.0, not delivered to test yet', tone: 'wait' });
  });
  it('words the backup of a box that runs', () => {
    expect(storeStatus(null)).toEqual({ status: 'no backup', tone: 'wait' });
    expect(storeStatus({ policy, runs: [] } as never)).toEqual({ status: 'backup policy, no run yet', tone: 'wait' });
    expect(storeStatus({ policy, runs: [{ status: 'failed' }] } as never)).toEqual({ status: 'last backup failed', tone: 'err' });
    expect(storeStatus({ policy, runs: [{ status: 'succeeded', at: '2026-12-14T02:00:00Z' }] } as never).tone).toBe('ok');
  });
});

// M11 (cold test 3): one rule for Uses versus Data. Data lists each database, cache or bucket with its backup; Uses lists
// everything else, so a data offering and the backup offering on it are never listed under Uses too.
describe('dataOfferings', () => {
  it('names the offerings the Data section lists: each store and the backup attached to it', () => {
    const s = (offering: string, backup: { name: string; offering: string } | null) => ({ name: offering, offering, status: '', tone: 'wait', backed: false, backup }) as never;
    expect([...dataOfferings([s('postgresql', { name: 'nightly', offering: 'backup' }), s('cache', null)])]).toEqual(['postgresql', 'backup', 'cache']);
  });
});

// r5 B4: a gateway's base domain in each environment, from a wildcard host it serves, set once or per environment
describe('domainsFrom', () => {
  const gw: { name: string; values: Record<string, string> }[] = [{ name: 'gateway', values: { class: 'public', 'listeners[0].hostname': '*.apps.example.io' } }, { name: 'gateway-tls', values: { host: 'apps.example.io' } }];
  it('reads the base domain set once for every environment', () => {
    expect(domainsFrom(gw, [], ['test', 'prod'])).toEqual({ test: 'apps.example.io', prod: 'apps.example.io' });
  });
  it("reads each environment's own where they disagree, and none where an environment serves no wildcard host", () => {
    const d = [{ configuration: 'gateway', path: 'listeners', values: { prod: [{ hostname: '*.apps.example.io' }], test: [{ hostname: '*.test.apps.example.io' }], dev: [{ hostname: 'dev.example.io' }] } }];
    expect(domainsFrom(gw, d, ['test', 'prod', 'dev'])).toEqual({ test: 'test.apps.example.io', prod: 'apps.example.io', dev: '' });
  });
  it('has no base domain for a gateway that serves no wildcard host', () => {
    expect(domainsFrom([{ name: 'gateway', values: { 'listeners[0].hostname': 'bookings.apps.example.io' } }], [], ['test'])).toEqual({ test: '' });
  });
});

// r4 C12: an attachment is shown on its target, and a data box says where it stands as its provider reports it
describe('attachments and live state', () => {
  it('lists every attachment of a store with the Data section, so Uses never lists a certificate on a database', () => {
    const st = { name: 'db', offering: 'postgresql', status: '', tone: 'ok' as const, backed: false, attached: [{ name: 'tls', offering: 'certificate' }] };
    expect(dataOfferings([st]).has('certificate')).toBe(true);
  });
  it('words the provider\'s phases worst first', () => {
    expect(liveWord(['Ready', 'Provisioning'])).toBe('Creating');
    expect(liveWord(['Ready', 'Failed'])).toBe('Problem');
    expect(liveWord(['Ready'])).toBe('Ready');
    expect(liveWord([])).toBe('');
  });
});

describe('attachmentsOf', () => {
  it('reads what attaches to what from the configurations whatever the kinds: a certificate on a route, a backup on a database', () => {
    const a = attachmentsOf([{ name: 'web', offering: 'http-route', uses: ['tls'] }, { name: 'tls', offering: 'certificate', uses: [] }, { name: 'db', offering: 'postgresql', uses: ['nightly'] }, { name: 'nightly', offering: 'backup', uses: [] }]);
    expect([...a.to]).toEqual([['http-route', ['tls']], ['postgresql', ['nightly']]]);
    expect([...a.on]).toEqual(['certificate', 'backup']);
  });
});

// cold test 10: the rules every surface of a data box reads
describe('the data box rules', () => {
  const st = (name: string, tone: 'ok' | 'err' | 'wait', status: string) => ({ name, offering: 'postgresql', backed: true, tone, status });
  it('says the data and backup status in the header, worst first (C12)', () => {
    expect(dataSummary(null)).toBeNull();
    expect(dataSummary([])).toBeNull();
    expect(dataSummary([st('db', 'ok', 'backed up today 02:00'), st('cache', 'err', 'last backup failed')])).toEqual({ text: 'cache last backup failed · db backed up today 02:00', tone: 'err' });
    expect(dataSummary(['a', 'b', 'c', 'd'].map((n) => st(n, 'ok', 'Ready')))!.text).toBe('a Ready · b Ready · c Ready · 1 more');
  });
  const log = { from: '2026-12-14T11:00:00Z', to: '2026-12-14T12:00:00Z', continuous: true, since: 'created', days: 7 } as const;
  it('offers what the backup inventory and the recovery record allow (B2, cold test 11 B3)', () => {
    expect(restoreChoices('db', null, log).from).toBe('');
    expect(restoreChoices('db', [{ status: 'succeeded' }], null)).toMatchObject({ backup: true, pit: false, from: 'snapshot' });
    expect(restoreChoices('db', [{ status: 'failed' }], log)).toMatchObject({ backup: false, pit: true, from: 'pitr' });
    expect(restoreChoices('db', [], { ...log, continuous: false }).why).toMatch(/no backup to restore from/);
  });
  // the cases pkg/fleet TestRecoveryRefusesMomentsOutsideTheRecord judges, so the dialog and the gate refuse the same moments
  it('refuses a moment outside the record as the restore gate does (cold test 11 B3)', () => {
    const at = (s: string) => new Date(s);
    expect(recoveryRefusal(log, at('2026-12-14T11:30:00Z'))).toBe('');
    expect(recoveryRefusal(log, at('2026-12-08T12:00:00Z'))).toBe(`The earliest moment it can return to is ${localStamp(log.from)}: the database did not exist before then.`);
    expect(recoveryRefusal(log, at('2026-12-14T12:30:00Z'))).toBe(`The latest moment it can return to is ${localStamp(log.to)}.`);
    expect(recoveryRefusal({ ...log, since: 'retention', days: 2 }, at('2026-12-01T00:00:00Z'))).toMatch(/its write-ahead log keeps 2 days\.$/);
    expect(recoveryRefusal({ ...log, continuous: false }, at('2026-12-14T11:30:00Z'))).toMatch(/only to one of its backups/);
    expect(recoveryRefusal(null, at('2026-12-14T11:30:00Z'))).toMatch(/nothing to restore from/);
    expect(recoveryRefusal(log, at(''))).toBe('Pick a moment.');
  });
  it('says the record in one sentence for the page and the dialog (cold test 11 B3)', () => {
    expect(recoveryWords(null)).toBe('');
    expect(recoveryWords(log)).toBe(`You can return to any moment from ${localStamp(log.from)} (when it was created) to now.`);
    expect(recoveryWords({ ...log, since: 'retention' })).toContain('7 days ago, as far back as its write-ahead log keeps');
    expect(recoveryWords({ from: '2026-12-12T02:00:00Z', to: '2026-12-14T02:00:00Z', continuous: false, since: 'backup' })).toMatch(/^You can return to one of its backups, from /);
  });
  it('a database with its own write-ahead log shows its record and is never "no backup" (cold test 11 B3)', () => {
    const own = { restore: ['pointInTime'], policy: null, runs: [], range: log } as never;
    expect(showsBackups(own)).toBe(true);
    expect(storeStatus(own)).toEqual({ status: `returns to any moment since ${localStamp(log.from)}`, tone: 'ok' });
    expect(showsBackups({ restore: ['pointInTime'], policy: null, runs: [], range: null } as never)).toBe(false);
  });
  it('words a restore from its target and mode, with no raw kinds (cold test 11 C11)', () => {
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'prod', snapshot: 's1' })).toBe('Restoring db from backup s1 replaces the data pay reads in prod. The current data is snapshotted before anything changes, so you can go back to it.');
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'prod', snapshot: 's1', consumers: '3 consumers' })).toContain('replaces the data pay reads in prod, so pay and its 3 consumers see the data as it was then.');
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'prod', consumers: 'its consumers' })).toContain('so pay and its consumers see');
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'prod', tns: 'prod-copy' })).toBe('A copy of db from the newest backup is restored into the new namespace prod-copy; what pay reads in prod is not touched.');
    expect(restoreImpact({ box: '', svc: 'pay', ns: '', at: '2026-12-14T11:30:00Z' })).toContain(`the data from the moment ${localStamp('2026-12-14T11:30:00Z')} replaces the data pay reads in its namespace`);
  });
  it('lists where the version that has it runs, one row per environment (C9, C16)', () => {
    expect(runsIn({ envs: ['test', 'prod'], blocked: { prod: 'x' } })).toEqual(['test']);
    expect(runsIn({ envs: ['test'] })).toEqual(['test']);
    expect(perEnvironment([{ environment: 'test', n: 1 }, { environment: 'test', n: 2 }, { environment: 'prod', n: 3 }])).toEqual([{ environment: 'test', n: 1 }, { environment: 'prod', n: 3 }]);
  });
});
