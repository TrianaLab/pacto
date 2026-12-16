import { describe, it, expect } from 'vitest';
import { storeStatus, dataOfferings, liveWord, attachmentsOf } from './databox.ts';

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
