import { describe, it, expect, vi, afterEach } from 'vitest';
import { api } from '../../../lib/api.ts';
import { boxRun, runPlate, statusLine, storesOf, readDataBox, runsOf, pitDefault, recoveryOf, NO_REPORT } from './databox.ts';
import { localStamp } from '../../kit/kit.ts';
import { forget } from '../core.ts';

// cold test 15 C2: one runtime status for a data block per environment, read by its page (readDataBox), the service's
// Data section and header (storesOf, statusLine) and the builder's drawing (runPlate), so they never disagree.
describe('boxRun', () => {
  it('says where a block stands from the one rule', () => {
    expect(boxRun('test', ['Ready'])).toEqual({ phase: 'Ready', tone: 'ok', words: 'Ready' });
    expect(boxRun('test', ['Ready', 'Failed']).phase, 'worst first').toBe('Problem');
    expect(boxRun('test', ['Provisioning']).words).toBe('Creating');
    expect(boxRun('test', ['Deleting']).words).toBe('Deleting');
    expect(boxRun('test', ['']), 'a report with no phase is no report, never Can\'t tell').toEqual({ phase: 'unreported', tone: 'wait', words: NO_REPORT });
    expect(boxRun('prod', ['Ready'], { version: '1.9.0' }), 'the version that has it does not run there yet').toEqual({ phase: 'arrives', tone: 'wait', words: 'not in prod yet (it comes with 1.9.0)' });
  });
  it('draws a Ready block as running and any other as what it waits for', () => {
    expect(runPlate(boxRun('test', ['Ready']))).toMatchObject({ state: 'ok', kl: '', live: 'Ready' });
    expect(runPlate(boxRun('test', []))).toMatchObject({ state: 'unknown', glyph: '⧗', kl: NO_REPORT, stw: 'No report yet', live: NO_REPORT });
    expect(runPlate(boxRun('test', ['Failed'])).state).toBe('attention');
    expect(runPlate(boxRun('prod', [], { version: '1.9.0' })).live, 'not there yet: nothing runs').toBe('');
  });
  it('cold test 15 M5: says environments that stand the same once', () => {
    const e = (env: string, status: string) => ({ env, status, tone: 'warn' as const });
    expect(statusLine({ status: '', envs: [e('test', 'Ready, no backup'), e('prod', 'Ready, no backup')] }, ['test', 'prod'])).toBe('Ready, no backup in test and prod');
    expect(statusLine({ status: '', envs: [e('test', NO_REPORT), e('prod', NO_REPORT)] })).toBe('no report yet from test and prod');
  });
});

describe('every surface reads one BoxRun', () => {
  afterEach(() => { vi.restoreAllMocks(); forget(); });
  const mockFleet = (prov: { environment: string; phase: string; secret?: string }[]) => {
    forget();
    vi.spyOn(api, 'fleetEntities').mockImplementation(async (q?: { kinds?: readonly string[] | null }) => (q?.kinds?.[0] === 'service' ? { entities: [{ label: 'payments-webhooks', key: 'svc-pw' }] } : { entities: [{ label: 'postgresql', key: 'off-pg', family: 'relational' }] }) as never);
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (k: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { publishedRevision: { key: 'rev-pw' } } }
      : k === 'offering' ? { entity: { kind: 'offering' }, offering: { consumers: { items: [{ consumer: { label: 'payments-webhooks' }, provisioning: prov.map((p) => ({ entry: 'postgresql', ...p })) }] } } }
      : { entity: { kind: 'revision' }, revision: { configurations: { items: [{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1' }] } } }) as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [{ service: 'payments-webhooks', environment: 'test' }, { service: 'payments-webhooks', environment: 'prod' }] } as never);
    vi.spyOn(api, 'fleetBackups').mockImplementation(async (_s: string, _c: string, env?: string) => ({ policy: { offering: 'backup', configuration: 'postgresql-backup' }, restore: ['snapshot'], runs: [], environment: env, ...(env === 'prod' ? { notDelivered: { version: '1.9.0', running: '1.7.0' } } : {}) }) as never);
  };
  for (const [name, prov] of [['delivered and Ready', [{ environment: 'test', phase: 'Ready', secret: 'pg-app' }]], ['delivered with no report yet', [{ environment: 'test', phase: '' }]]] as const) {
    it(`${name}: the page, the Data section and the drawing agree`, async () => {
      mockFleet([...prov]);
      const [stores, box] = await Promise.all([storesOf('payments-webhooks'), readDataBox('payments-webhooks', 'postgresql')]);
      for (const env of ['test', 'prod']) {
        const page = runsOf(box!).find((r) => r.env === env)!.run, section = stores![0].envs!.find((e) => e.env === env)!.run!;
        expect(page, `the page and the Data section in ${env}`).toEqual(section);
        // the drawing says the same words: the plate's tooltip, and its kind line until it is Ready
        expect(runPlate(page).stw.toLowerCase()).toBe(section.words.toLowerCase());
      }
      expect(statusLine(stores![0], ['test', 'prod']), 'the header line names prod as the page does').toContain('not in prod yet (it comes with 1.9.0)');
      expect(runsOf(box!).find((r) => r.env === 'prod')!.run.phase).toBe('arrives');
    });
  }
});

// cold test 15 C7: a point-in-time restore starts at the newest backup inside the window, else the latest moment
describe('pitDefault', () => {
  const now = new Date('2026-12-08T12:00:00Z'), rv = recoveryOf({ from: '2026-12-05T00:00:00Z', to: '2026-12-08T12:00:00Z', continuous: true, since: 'retention', days: 7 } as never, now);
  it('picks the newest finished backup inside the window', () => {
    const runs = [{ status: 'succeeded', at: '2026-12-06T02:00:00Z' }, { status: 'failed', at: '2026-12-07T02:00:00Z' }, { status: 'succeeded', at: '2026-12-01T02:00:00Z' }];
    expect(pitDefault(rv, runs)).toEqual({ value: localStamp('2026-12-06T02:00:00Z').replace(' ', 'T'), backup: localStamp('2026-12-06T02:00:00Z') });
    expect(pitDefault(rv, [{ taken: '2026-12-07T03:00:00Z' }]).backup, 'a backup listed by when it was taken').toBe(localStamp('2026-12-07T03:00:00Z'));
  });
  it('falls back to the latest moment, and offers none with no window', () => {
    expect(pitDefault(rv, [{ status: 'succeeded', at: '2026-12-01T02:00:00Z' }]), 'a backup before the window').toEqual({ value: rv.max, backup: '' });
    expect(pitDefault(recoveryOf(null), [])).toEqual({ value: '', backup: '' });
  });
});

// cold test 15 C6: a bucket a database records its changes in is an attachment of it, never a Data row of its own
describe('an attached bucket', () => {
  afterEach(() => { vi.restoreAllMocks(); forget(); });
  it('lists on the database it is attached to', async () => {
    forget();
    vi.spyOn(api, 'fleetEntities').mockImplementation(async (q?: { kinds?: readonly string[] | null; q?: string | null }) => (q?.kinds?.[0] === 'service' ? { entities: [{ label: 'pw', key: 'svc-pw' }] }
      : { entities: [{ label: 'postgresql', key: 'off-pg', family: 'relational' }, { label: 'bucket', key: 'off-bk', family: 'object' }] }) as never);
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (k: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { publishedRevision: { key: 'rev-pw' } } }
      : k === 'offering' ? { entity: { kind: 'offering' }, offering: { consumers: { items: [] } } }
      : { entity: { kind: 'revision' }, revision: { configurations: { items: [{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1', values: { items: [{ key: 'backupBucket', value: 'archive' }] } }, { name: 'archive', ref: 'oci://r/bucket:1@sha256:2' }] } } }) as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [{ service: 'pw', environment: 'test' }] } as never);
    vi.spyOn(api, 'fleetBackups').mockResolvedValue({ policy: null, restore: [], runs: [] } as never);
    const stores = await storesOf('pw');
    expect(stores!.map((s) => s.name)).toEqual(['postgresql']);
    expect(stores![0].attached).toEqual([{ name: 'archive', offering: 'bucket' }]);
  });
});

// cold test 18 R18-54/55 (RC06): a finished backup is evidence the box runs there: one short phrase per environment,
// never "no report yet" beside a backup
describe('a backed-up box with no provider report', () => {
  afterEach(() => { vi.restoreAllMocks(); forget(); });
  it('reads backed up, never no report yet, and no backup yet where none ran', async () => {
    forget();
    vi.spyOn(api, 'fleetEntities').mockImplementation(async (q?: { kinds?: readonly string[] | null }) => (q?.kinds?.[0] === 'service' ? { entities: [{ label: 'pw', key: 'svc-pw' }] } : { entities: [{ label: 'postgresql', key: 'off-pg', family: 'relational' }] }) as never);
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (k: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { publishedRevision: { key: 'rev-pw' } } }
      : k === 'offering' ? { entity: { kind: 'offering' }, offering: { consumers: { items: [] } } }
      : { entity: { kind: 'revision' }, revision: { configurations: { items: [{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1' }] } } }) as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [{ service: 'pw', environment: 'test' }, { service: 'pw', environment: 'prod' }] } as never);
    const policy = { configuration: 'nightly', offering: 'backup' };
    vi.spyOn(api, 'fleetBackups').mockImplementation(async (_s: string, _c: string, e?: string) => ({ environment: e, policy, restore: [], runs: e === 'test' ? [{ status: 'succeeded', at: '2026-11-09T13:09:00Z' }] : [] }) as never);
    const [st] = (await storesOf('pw'))!;
    const line = statusLine(st, ['test', 'prod']);
    expect(line).not.toMatch(/no report yet/);
    expect(line).toMatch(/^backed up .* in test, no backup yet in prod$/);
  });
});

// cold test 15 M7: a waiting line names what waits (a restore) and the person, never a lowercase login
describe('what waits', () => {
  it('names a restore asked for in an environment', async () => {
    const { waitsIn } = await import('./databox.ts');
    expect(waitsIn([{ name: 'postgresql', offering: 'postgresql', status: '', tone: 'ok', backed: true, askedIn: ['test'] }])).toEqual({ test: 'a restore of postgresql' });
    expect(waitsIn(null)).toEqual({});
  });
  it('names a person as the header does', async () => {
    const { personWord } = await import('../../kit/kit.ts');
    const { session } = await import('../../../lib/session.svelte.ts');
    // r14 M7 done safely: a name only from the people directory (the session's), never capitalised from the identity
    expect(personWord('alice@example.com', 'sam@example.com')).toBe('alice@example.com');
    expect(personWord('oidc:alice@northwind.example', 'sam@example.com')).toBe('alice@northwind.example');
    session.data = { name: 'Alice', user: 'alice@example.com' } as never;
    expect(personWord('oidc:alice@example.com', 'sam@example.com')).toBe('Alice');
    expect(personWord('alice@northwind.example', 'sam@example.com')).toBe('alice@northwind.example');
    session.data = null;
    expect(personWord('alice@example.com', 'alice@example.com')).toBe('you');
    expect(personWord('', 'x')).toBe('');
  });
});
