import { describe, it, expect } from 'vitest';
import { afterPublish, deliverOf, nextSteps } from './review.ts';
import { changeItemsOf, missingOf, attachDefaults, attachesTo, type Canvas } from './canvas.ts';
import type { Off } from '../../data/api/offerings.ts';

const pg = { n: 'postgresql', v: '17.2.0', fam: 'database', tune: [{ k: 'version', kind: 'enum', vals: ['16', '17', '18'], def: '17', p: { path: 'version', required: true } }, { k: 'class', kind: 'enum', vals: ['small', 'medium'], p: { path: 'class', required: true } }] } as unknown as Off;

describe('an existing block says what it lacks as it opens (r5 C17)', () => {
  it('a published block this change does not write is still read for its empty required values', () => {
    const c: Canvas = { env: 'test', nodes: [{ id: 'p', kind: 'offering', name: 'postgresql', offering: 'postgresql', pub: true, values: {} }], edges: [] };
    expect(missingOf(c, [pg]), 'not written: no finding').toEqual([]);
    expect(missingOf(c, [pg], true).map((x) => x.keys)).toEqual([['class']]);
  });
});

describe('an attachable takes the values its target recommends (r5 C5, M1)', () => {
  const backup = { n: 'backup', fam: 'backup', tune: [{ k: 'method', kind: 'enum', vals: ['csiSnapshot', 'fileCopy', 'databaseNative'], def: 'csiSnapshot' }] } as unknown as Off;
  it('from the target catalog category or family, never a block name', () => {
    expect(attachDefaults(backup, { cat: 'database', fam: 'relational' })).toEqual({ method: 'databaseNative' });
    expect(attachDefaults(backup, { cat: 'storage', fam: 'object' })).toEqual({});
    expect(attachDefaults(backup, undefined)).toEqual({});
  });
  it('says the targets of an attachable with or', () => {
    expect(attachesTo('backup', [{ attachable: 'backup', target: 'bucket', input: 'x' }, { attachable: 'backup', target: 'postgresql', input: 'y' }])).toBe('bucket or postgresql');
  });
});

describe('the next step after publishing (r5 C2, R13-14 one delivery sentence)', () => {
  it('says only what follows once the version runs, never where it is delivered (deliverOf says that once)', () => {
    expect(afterPublish({ ver: '1.9.0', envs: ['test', 'prod'], svc: 'pw', uses: ['postgresql'], backup: true })).toBe('Once 1.9.0 runs, pw uses postgresql, backups start, a restore can return to one of its backups; without a backup bucket it restores only to a finished backup, not to any moment.');
    expect(afterPublish({ ver: '1.9.0', envs: ['test'], svc: 'pw', uses: ['cache'], backup: false })).toBe('Once 1.9.0 runs, pw uses cache.');
    expect(afterPublish({ ver: '1.9.0', envs: ['test'], svc: 'pw', uses: [], backup: true, bucket: true }), 'cold test 13 C14: with a bucket, any moment').toBe('Once 1.9.0 runs, backups start, a restore can return to one of its backups or to any moment since the bucket was set.');
    expect(afterPublish({ ver: '1.9.0', envs: ['test'], svc: 'pw', uses: [], backup: false })).toBe('Follow pw 1.9.0 on its page as it is delivered.');
    for (const envs of [[], ['test'], ['test', 'prod']]) expect(afterPublish({ ver: '1.9.0', envs, svc: 'pw', uses: [], backup: false }), 'no Stage is promised').not.toMatch(/approve|into test|runs nowhere|on its own/);
  });
  it('deliverOf: one sentence from the Stage records', () => {
    expect(deliverOf('fee-calculator', [], ['test'])).toBe('Publishing does not deliver it: no Stage delivers fee-calculator, so test keeps running what runs there now until a Stage delivers the new version.');
    expect(deliverOf('x', [], [])).toMatch(/runs nowhere until you choose where/);
    expect(deliverOf('x', ['test', 'prod'], ['test'], { test: 'own', prod: 'person' })).toBe('Publishing does not deliver it: it then moves into test on its own once its gates pass and waits for an approval into prod.');
  });
});

describe('the review sentences say what the diff changes (r5 C9, r4 C19)', () => {
  it('an edited published block says each field from its published value to the new one', () => {
    const c: Canvas = { env: 'test', nodes: [{ id: 's', kind: 'service', name: 'fee', start: { k: 'existing' }, pub: true }, { id: 'p', kind: 'offering', name: 'cache', offering: 'redis', pub: true, changed: true, values: { memoryMiB: '512', evictionPolicy: 'allkeys-lru' } }], edges: [{ id: 'e', kind: 'claim', from: 's', to: 'p', pub: true }] };
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru' } }).map((i) => i.text)).toEqual(['Changes memory of cache from 256 MiB to 512 MiB']);
    c.nodes[1].values = { memoryMiB: '512', evictionPolicy: 'noeviction' };
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru' } }).map((i) => i.text)).toEqual(['Changes cache: memory from 256 MiB to 512 MiB and eviction policy from least recently used keys first to nothing: writes fail when it is full']);
    c.nodes[1].values = { memoryMiB: '256', evictionPolicy: 'allkeys-lru', class: 'small' };
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru' } }).map((i) => i.text), 'a field it had no value for').toEqual(['Changes class of cache from not set to small']);
    expect(changeItemsOf(c, []).map((i) => i.text), 'published values not read yet').toEqual(['Changes the settings of cache']);
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru', class: 'small' } }).map((i) => i.text), 'no field differs: the names it is read under changed').toEqual(['Changes how fee reads cache']);
  });
});

// minor 6 (cold test 11): every builder review has its Next step, a route change too, not only one that adds a block
describe('nextSteps', () => {
  it('names the delivery for any change that moves the version', () => {
    const c = { nodes: [], edges: [] } as never;
    expect(nextSteps(c, [], { ver: '1.10.0', envs: ['test', 'prod'], svc: 'pw' })).toEqual([{ code: 'after-publish', text: 'Follow pw 1.10.0 on its page as it is delivered.' }]);
    expect(nextSteps(c, [], { ver: '', envs: [], svc: 'pw' })).toEqual([]);
  });
});

describe('nextSteps (cold test 11 C2)', () => {
  it('names the blocks the service uses after the delivery, never one that goes on another block', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 's', kind: 'service', name: 'svc', pub: true }, { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql' }, { id: 'crt', kind: 'offering', name: 'certificate', offering: 'certificate' }],
      edges: [{ id: 'e1', kind: 'claim', from: 's', to: 'db' }, { id: 'e2', kind: 'claim', from: 's', to: 'crt' }, { id: 'a', kind: 'attach', from: 'crt', to: 'db' }] };
    const [n] = nextSteps(c, [], { ver: '1.2.0', envs: ['test'], svc: 'svc', me: 's' });
    expect(n.text).toBe('Once 1.2.0 runs, svc uses postgresql.');
  });
});

// cold test 15 C3: the change summary describes this change alone, and its risks show at Review, before the approval
describe('the change summary of Review (cold test 15 C3)', () => {
  it('a gateway change never carries the restore line of a bucket an earlier version set', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 's', kind: 'service', name: 'svc', pub: true }, { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql', pub: true, values: { backupBucket: 'pg-bucket' } }], edges: [] };
    expect(nextSteps(c, [], { ver: '1.11.0', envs: ['test'], svc: 'svc', me: 's' })[0].text).toBe('Follow svc 1.11.0 on its page as it is delivered.');
    c.nodes[1].changed = true;
    expect(nextSteps(c, [], { ver: '1.11.0', envs: ['test'], svc: 'svc', me: 's' })[0].text).toContain('any moment');
  });
});

// audit r3 W17 (RC09): a declared workload runs already: its next step never says it runs nowhere
it('says a declared workload is described as it runs, never that it runs nowhere (W17)', () => {
  const t = afterPublish({ ver: '0.1.0', envs: [], svc: 'legacy-billing', uses: [], backup: false, runsAs: 'shop/Deployment/legacy-billing' });
  expect(t).toBe('After publishing, legacy-billing is described as it runs (shop/Deployment/legacy-billing); nothing restarts.');
  expect(t).not.toMatch(/runs nowhere/);
});
