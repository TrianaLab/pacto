import { describe, it, expect } from 'vitest';
import { storeTone, keepsNoBackup, backupFindings, storeStatus, dataOfferings, domainsFrom, liveWord, attachmentsOf, dataSummary, restoreChoices, runsIn, perEnvironment, recoveryRefusal, recoveryWords, recoveryOf, timeZone, restoreImpact, showsBackups, backupStatus, boxLabel, kindWord, restoreRuns } from './databox.ts';
import { localStamp } from '../../kit/kit.ts';

// The Data row of a service page says where a box stands from the same lifecycle as its page (cold test 3, C3): a box
// the running version does not have yet is published and not delivered, never "no run yet".
describe('storeStatus', () => {
  const policy = { offering: 'backup', configuration: 'nightly' };
  it('says a box the running version lacks is published and not delivered', () => {
    expect(storeStatus({ policy, environment: 'test', notDelivered: { version: '1.9.0', running: '1.8.0' }, runs: [] } as never)).toEqual({ status: 'not in test yet (it comes with 1.9.0)', tone: 'wait' });
  });
  it('words the backup of a box that runs', () => {
    expect(storeStatus(null), 'unread: unknown, never "no backup"').toEqual({ status: '', tone: 'wait' });
    expect(storeStatus({ policy: null, restore: ['snapshot'], runs: [], noBackup: true } as never), 'cold test 14 C5: a missing backup warns').toEqual({ status: 'no backup', tone: 'warn' });
    expect(storeStatus({ policy: null, restore: [], runs: [] } as never), 'cold test 12 C7: a cache that keeps no backup says nothing of one').toEqual({ status: '', tone: 'ok' });
    expect(storeStatus({ policy, runs: [] } as never)).toEqual({ status: 'no backup yet', tone: 'wait' });
    expect(storeStatus({ policy, runs: [], pending: [{ type: 'backup' }] } as never), 'a backup asked for is on its way').toEqual({ status: 'backup asked for, not done yet', tone: 'wait' });
    expect(storeStatus({ policy, runs: [{ status: 'failed' }] } as never)).toEqual({ status: 'last backup failed', tone: 'err' });
    expect(storeStatus({ policy, runs: [{ status: 'succeeded', at: '2026-12-14T02:00:00Z' }] } as never).tone).toBe('ok');
  });
});

// cold test 12 C8: the summary reads every environment the box runs in, so a backup the page lists in prod is never "no
// run yet" because test has none; with several environments it names the one it is about
describe('backupStatus', () => {
  const policy = { offering: 'backup', configuration: 'nightly' };
  it('lets the newest backup of any environment speak, then a failed one', () => {
    const none = { policy, runs: [] } as never, done = (at: string) => ({ policy, runs: [{ status: 'succeeded', at }] }) as never;
    expect(backupStatus([['test', none], ['prod', done('2026-12-14T13:02:00Z')]])).toEqual({ status: `backed up ${localStamp('2026-12-14T13:02:00Z')} in prod`, tone: 'ok' });
    expect(backupStatus([['test', done('2026-12-14T10:00:00Z')], ['prod', done('2026-12-14T13:02:00Z')]]).status).toContain('in prod');
    expect(backupStatus([['test', none], ['prod', { policy, runs: [{ status: 'failed' }] } as never]])).toEqual({ status: 'last backup failed in prod', tone: 'err' });
    expect(backupStatus([['', none]])).toEqual({ status: 'no backup yet', tone: 'wait' });
    expect(backupStatus([])).toEqual({ status: '', tone: 'wait' });
  });
  it('names a box once in a label, never "postgresql postgresql" (cold test 12 C9)', () => {
    expect(boxLabel({ name: 'postgresql', offering: 'postgresql', kind: 'database' })).toBe('postgresql database');
    expect(boxLabel({ name: 'database', offering: 'postgresql', kind: 'database' })).toBe('postgresql database');
    expect(boxLabel({ name: 'reports', offering: 'postgresql', kind: 'database' })).toBe('postgresql database reports');
    expect(kindWord('keyValue')).toBe('cache');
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
    expect(dataSummary([st('db', 'ok', 'backed up today 02:00'), st('cache', 'err', 'last backup failed')])).toEqual({ text: 'cache: last backup failed · db: backed up today 02:00', tone: 'err' });
    expect(dataSummary(['a', 'b', 'c', 'd'].map((n) => st(n, 'ok', 'Ready')))!.text).toBe('a: Ready · b: Ready · c: Ready · 1 more data store');
  });
  const log = { from: '2026-12-14T11:00:00Z', to: '2026-12-14T12:00:00Z', continuous: true, since: 'created', days: 7 } as const;
  it('offers what the backup inventory and the recovery record allow (B2, cold test 11 B3)', () => {
    expect(restoreChoices('db', null, log).from).toBe('');
    expect(restoreChoices('db', [{ status: 'succeeded' }], null)).toMatchObject({ backup: true, pit: false, from: 'snapshot' });
    expect(restoreChoices('db', [{ status: 'failed' }], log)).toMatchObject({ backup: false, pit: true, from: 'pitr' });
    expect(restoreChoices('db', [], { ...log, continuous: false }).why).toMatch(/no backup to restore from/);
  });
  // the cases pkg/fleet TestRecoveryRefusesMomentsOutsideTheRecord judges, so the dialog and the gate refuse the same moments
  const now = new Date('2026-12-14T12:00:40Z'), tz = timeZone();
  it('refuses a moment outside the record as the restore gate does, inclusive at both ends (cold test 11 B3, 12 B1)', () => {
    const at = (s: string) => new Date(s);
    expect(recoveryRefusal(log, at('2026-12-14T11:30:00Z'), now)).toBe('');
    expect(recoveryRefusal(log, at(log.from), now), 'the earliest moment itself').toBe('');
    expect(recoveryRefusal(log, at('2026-12-14T12:00:00Z'), now), 'now, to the minute').toBe('');
    expect(recoveryRefusal(log, at('2026-12-08T12:00:00Z'), now)).toBe(`The earliest moment it can return to is ${localStamp(log.from)} (${tz}): it recorded no changes before then.`);
    expect(recoveryRefusal(log, at('2026-12-14T12:30:00Z'), now)).toBe(`The latest moment it can return to is now, ${localStamp('2026-12-14T12:00:00Z')} (${tz}).`);
    expect(recoveryRefusal({ ...log, since: 'retention', days: 2 }, at('2026-12-01T00:00:00Z'), now)).toMatch(/it keeps changes for 2 days\.$/);
    expect(recoveryRefusal({ ...log, continuous: false }, at('2026-12-14T11:30:00Z'))).toMatch(/only to one of its backups/);
    expect(recoveryRefusal(null, at('2026-12-14T11:30:00Z'))).toMatch(/nothing to restore from/);
    expect(recoveryRefusal(log, at(''), now)).toBe('Pick a moment.');
  });
  it('says the record in one sentence for the page and the dialog, in the field\'s time zone (cold test 11 B3, 12 B1)', () => {
    expect(recoveryWords(null)).toBe('');
    expect(recoveryWords(log, now)).toBe(`You can return to any moment from ${localStamp(log.from)} (when it started recording changes) to now, ${localStamp('2026-12-14T12:00:00Z')} (${tz}).`);
    expect(recoveryWords({ ...log, since: 'retention' }, now)).toContain('7 days ago, as far back as it keeps changes');
    expect(recoveryWords({ from: '2026-12-12T02:00:00Z', to: '2026-12-14T02:00:00Z', continuous: false, since: 'backup' })).toMatch(/^You can return to one of its backups, from /);
  });
  it('cold test 12 B1: the record reaches now while it is read, and a database created seconds ago has nothing to return to yet', () => {
    // read at 12:00 with to = 12:00, looked at again at 12:20: the latest moment is 12:20, never the moment it was read
    const later = new Date('2026-12-14T12:20:10Z');
    expect(recoveryOf(log, later).max).toBe(localStamp('2026-12-14T12:20:00Z').replace(' ', 'T'));
    expect(recoveryRefusal(log, new Date('2026-12-14T12:15:00Z'), later)).toBe('');
    const young = { ...log, from: '2026-12-14T12:00:05Z', to: '2026-12-14T12:00:40Z' };
    const rv = recoveryOf(young, now);
    expect([rv.empty, rv.pitWhy, rv.summary]).toEqual([true, 'nothing to return to yet', 'nothing to return to yet']);
    expect(rv.words).toMatch(/^Nothing to return to yet: /);
    expect(restoreChoices('db', [], young, now)).toMatchObject({ pit: false, from: '' });
    // a minute later the first whole minute is there, and both ends of it are accepted
    const minute = new Date('2026-12-14T12:01:00Z'), r2 = recoveryOf(young, minute);
    expect([r2.empty, r2.min, r2.max]).toEqual([false, localStamp('2026-12-14T12:01:00Z').replace(' ', 'T'), localStamp('2026-12-14T12:01:00Z').replace(' ', 'T')]);
    expect(r2.refusal(minute)).toBe('');
  });
  it('cold test 12 B1: every surface reads the one record and agrees (card, summary, header, dialog option, field bounds and check)', () => {
    for (const [r, at] of [[log, now], [{ ...log, from: '2026-12-14T12:00:05Z' }, now], [{ ...log, continuous: false, since: 'backup' }, now], [null, now]] as const) {
      const rv = recoveryOf(r, at), b = { restore: ['pointInTime', 'snapshot'], policy: null, runs: [], range: r } as never;
      const store = storeStatus(b, at), choice = restoreChoices('db', [], r, at);
      // the option is offered exactly when the field has a minute to accept, and the summary says the same thing
      expect(choice.pit, JSON.stringify(r)).toBe(rv.kind === 'moments' && !rv.empty);
      if (rv.kind === 'moments') expect(store.status).toBe(rv.summary);
      const head = dataSummary([{ name: 'db', offering: 'postgresql', backed: true, ...store }]);
      expect(head?.text).toBe(`db: ${store.status}`);
      // the field's own bounds are accepted by the check, a minute past either end is refused
      if (choice.pit) {
        const lo = new Date(rv.min!), hi = new Date(rv.max!);
        expect([rv.refusal(lo), rv.refusal(hi)]).toEqual(['', '']);
        expect(rv.refusal(new Date(+lo - 6e4))).not.toBe('');
        expect(rv.refusal(new Date(+hi + 2 * 6e4))).not.toBe('');
      }
    }
  });
  it('a database with its own write-ahead log shows its record and is never "no backup" (cold test 11 B3)', () => {
    const own = { restore: ['pointInTime'], policy: null, runs: [], range: log } as never;
    expect(showsBackups(own)).toBe(true);
    expect(storeStatus(own)).toEqual({ status: `returns to any moment since ${localStamp(log.from)}`, tone: 'ok' });
    expect(showsBackups({ restore: ['pointInTime'], policy: null, runs: [], range: null } as never)).toBe(false);
  });
  it('orders backups by how closely they hold the box, newest first within each kind (unified audit U40)', () => {
    const runs = [{ name: 'ns-daily', kind: 'Backup.velero.io' }, { name: 'snap', kind: 'VolumeSnapshot' }, { name: 'db-2', kind: 'Backup.postgresql.cnpg.io' }, { name: 'db-1', kind: 'Backup.postgresql.cnpg.io' }, { name: 'other' }];
    expect(restoreRuns(runs).map((r) => r.name)).toEqual(['db-2', 'db-1', 'snap', 'other', 'ns-daily']);
  });
  it('words a restore from its target and mode, with no raw kinds (cold test 11 C11)', () => {
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'pay-prod', where: 'prod', snapshot: 's1' })).toBe('Restoring db from backup s1 replaces the data pay reads in prod. The current data is snapshotted before anything changes, so you can go back to it.');
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'pay-prod', where: 'prod', snapshot: 's1', consumers: '3 consumers' })).toContain('replaces the data pay reads in prod, so it and its 3 consumers see the data as it was then.');
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'prod', consumers: 'its consumers' })).toContain('so it and its consumers see');
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'pay-prod', where: 'prod', tns: 'prod-copy' })).toBe('A copy of db from the backup you pick is restored apart, into prod-copy; what pay reads in prod is not touched.');
    const once = restoreImpact({ box: 'database', svc: 'subscriptions', ns: 'subscriptions', where: 'subscriptions', snapshot: 's1', consumers: 'none' });
    expect(once.match(/subscriptions/g), 'U40: the service is named once').toHaveLength(1);
    expect(restoreImpact({ box: '', svc: 'pay', ns: '', at: '2026-12-14T11:30:00Z' })).toContain(`the data from the moment ${localStamp('2026-12-14T11:30:00Z')} replaces the data pay reads.`);
    // cold test 16 M4: the sentence names the environment, never the namespace
    expect(restoreImpact({ box: 'db', svc: 'pay', ns: 'pay-prod', where: 'prod' })).not.toContain('pay-prod');
  });
  it('lists where the version that has it runs, one row per environment (C9, C16)', () => {
    expect(runsIn({ envs: ['test', 'prod'], blocked: { prod: 'x' } })).toEqual(['test']);
    expect(runsIn({ envs: ['test'] })).toEqual(['test']);
    expect(perEnvironment([{ environment: 'test', n: 1 }, { environment: 'test', n: 2 }, { environment: 'prod', n: 3 }])).toEqual([{ environment: 'test', n: 1 }, { environment: 'prod', n: 3 }]);
  });
});

describe('cold test 14 C5: one status-to-icon map, and a missing backup is a warning', () => {
  it('Ready is green, a missing or failed backup speaks over it, a backup on its way never does', () => {
    expect(storeTone('Ready', { status: 'no backup', tone: 'warn' })).toBe('warn');
    expect(storeTone('Ready', { status: 'no backup yet', tone: 'wait' })).toBe('ok');
    expect(storeTone('Ready', { status: '', tone: 'ok' })).toBe('ok');
    expect(storeTone('Ready', { status: 'last backup failed', tone: 'err' })).toBe('err');
    expect(storeTone('Problem', { status: '', tone: 'ok' })).toBe('err');
    expect(storeTone('Creating', { status: '', tone: 'ok' })).toBe('wait');
    expect(storeTone('', { status: '', tone: 'wait' })).toBe('wait');
  });
  it('a box keeps no backup when its offering keeps backups and nothing is attached, even before its version arrives', () => {
    expect(keepsNoBackup({ policy: null, restore: ['snapshot'], noBackup: true } as never), 'the server\'s one rule decides').toBe(true);
    expect(keepsNoBackup({ policy: null, restore: ['snapshot'], noBackup: true, notDelivered: { version: '1.9.0', running: '1.8.0' } } as never)).toBe(true);
    expect(keepsNoBackup({ policy: null, restore: ['snapshot'] } as never), 'a bucket or a policy keeps it off').toBe(false);
    expect(keepsNoBackup(null), 'unread is unknown').toBe(false);
  });
  it('one finding per store names every environment, or the one asked for', () => {
    const s = [{ name: 'pg', offering: 'postgresql', status: '', tone: 'warn' as const, backed: false, noBackupIn: ['test', 'prod'] }];
    expect(backupFindings('svc', s).map((f) => f.text)).toEqual(['pg keeps no backup in test and prod: if its data is lost there, nothing can bring it back. Add a backup before it runs there.']);
    expect(backupFindings('svc', s, 'prod')[0]).toMatchObject({ envs: ['prod'], href: '#/services/svc?edit=1&env=prod&focus=pg' });
    expect(backupFindings('svc', s, 'dev')).toEqual([]);
  });
});

describe('cold test 14 M8: one backup reads as one moment', () => {
  it('never says from 13:14 to 13:14', () => {
    const at = '2026-12-14T13:14:00Z';
    expect(recoveryOf({ continuous: false, from: at, to: at } as never).words).toBe(`You can return to its one backup, taken at ${localStamp(at)} (${timeZone()}).`);
    expect(recoveryOf({ continuous: false, from: '2026-12-13T02:00:00Z', to: at } as never).words).toMatch(/^You can return to one of its backups, from /);
  });
});

describe('cold test 14 C9: a box arrives with the newest version', () => {
  it('names the version it was added in apart, on the store status and its line', async () => {
    const { arrivesWords, statusLine } = await import('./databox.ts');
    expect(arrivesWords('1.10.0', '1.9.0')).toBe('added in 1.9.0, it comes with 1.10.0');
    expect(arrivesWords('1.10.0')).toBe('it comes with 1.10.0');
    expect(storeStatus({ policy: null, restore: ['snapshot'], environment: 'prod', notDelivered: { version: '1.10.0', added: '1.9.0', running: '1.8.0' } } as never).status).toBe('not in prod yet (added in 1.9.0, it comes with 1.10.0)');
    expect(statusLine({ status: '', envs: [{ env: 'prod', status: '', tone: 'wait', arrives: '1.10.0', added: '1.9.0' }] })).toBe('not in prod yet (added in 1.9.0, it comes with 1.10.0)');
  });
});

// U06 (RC06): a box whose backups succeed runs, so it never reads Can't tell beside them
import { boxWord } from './databox.ts';
describe('boxWord', () => {
  it('reads the provider first, then what the backups prove', () => {
    expect(boxWord('Ready', null)).toEqual(['ok', 'Ready']);
    expect(boxWord('', { runs: [{ status: 'succeeded' }] } as never)).toEqual(['ok', 'Running: its backups succeed']);
    expect(boxWord('', { runs: [{ status: 'failed' }] } as never)).toEqual(['unknown', "Can't tell"]);
    expect(boxWord('', { runs: [{ status: 'failed' }, { status: 'succeeded' }] } as never)).toEqual(['unknown', "Can't tell"]);
  });
});

// cold test 18 R18-26b: a delivered change that waits on a report never reads Done
describe('the done line of a delivery that waits (R18-26b)', () => {
  it('starts Delivered and names what it waits on', async () => {
    const { deliveredStatus } = await import('./decision.ts');
    const { waitingSaid } = await import('./databox.ts');
    const said = deliveredStatus('Done at 13:09: pay 1.9.0 moved into prod, verified.', waitingSaid([{ name: 'cache', why: 'no report yet' }]));
    expect(said).toBe('Delivered at 13:09: pay 1.9.0 moved into prod; waiting for cache to report (no report yet).');
    expect(said).not.toMatch(/Done/);
    expect(deliveredStatus('Done at 13:09: pay 1.9.0 moved into prod, verified.', '')).toMatch(/^Done/);
  });
});
