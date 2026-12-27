import { describe, it, expect } from 'vitest';
import { inRange, versionChecks, requiredChecks, addressChecks, referenceChecks, afterPublish, deliverOf, defaultsIn, nextSteps, backupChecks } from './review.ts';
import { changeItemsOf, missingOf, attachDefaults, attachesTo, type Canvas } from './canvas.ts';
import type { Off } from '../../data/api/offerings.ts';

const pg = { n: 'postgresql', v: '17.2.0', fam: 'database', tune: [{ k: 'version', kind: 'enum', vals: ['16', '17', '18'], def: '17', p: { path: 'version', required: true } }, { k: 'class', kind: 'enum', vals: ['small', 'medium'], p: { path: 'class', required: true } }] } as unknown as Off;
const route = { n: 'http-route', v: '1.0.0', fam: 'route', tune: [{ k: 'host', kind: 'any', p: { path: 'host', required: true } }, { k: 'path', kind: 'any', def: '/', p: { path: 'path' } }] } as unknown as Off;
const bk = { n: 'backup', v: '1.0.0', fam: 'backup', tune: [] } as unknown as Off;

describe('versions against the ranges a service accepts (r5 C19)', () => {
  it('reads caret, tilde, comparisons and bare majors', () => {
    expect(inRange('16', '^16.0.0')).toBe(true);
    expect(inRange('17', '^16.0.0')).toBe(false);
    expect(inRange('17.2.0', '>=16.0.0 <18.0.0')).toBe(true);
    expect(inRange('16.3.1', '~16.2.0')).toBe(false);
    expect(inRange('0.3.1', '^0.3.0')).toBe(true);
    expect(inRange('0.4.0', '^0.3.0')).toBe(false);
    expect(inRange('2.0.0', '^1.0.0 || ^2.0.0')).toBe(true);
    expect(inRange('17', ''), 'no range accepts anything').toBe(true);
    expect(inRange('17', 'latest'), 'a range it cannot read never warns').toBe(true);
  });
  it('a new block defaults to the highest version inside the accepted range', () => {
    expect(defaultsIn(pg).version).toBe('17');
    expect(defaultsIn(pg, '^16.0.0').version).toBe('16');
    expect(defaultsIn(pg, '>=18.0.0').version).toBe('18');
    expect(defaultsIn(pg, '^9.0.0').version, 'none inside: the default stays and the review says so').toBe('17');
  });
  it('a chosen version outside the range is a finding, and a block with no range none', () => {
    const c: Canvas = { env: 'test', nodes: [{ id: 's', kind: 'service', name: 'fee', start: { k: 'existing' }, pub: true }, { id: 'p', kind: 'offering', name: 'postgresql', offering: 'postgresql', values: { version: '17' } }], edges: [{ id: 'e', kind: 'claim', from: 's', to: 'p' }] };
    const [f] = versionChecks(c, [pg], { postgresql: '^16.0.0' }, 'fee');
    expect(f).toMatchObject({ code: 'VersionOutOfRange', text: 'postgresql uses version 17, which fee does not accept: it accepts postgresql ^16.0.0.', fix: 'Select postgresql and pick 16.' });
    expect(f.block, 'a warning: the service can still accept it').toBeFalsy();
    c.nodes[1].values = { version: '16' };
    expect(versionChecks(c, [pg], { postgresql: '^16.0.0' }, 'fee')).toEqual([]);
    expect(versionChecks(c, [pg], {}, 'fee')).toEqual([]);
    c.nodes[1].pub = true;
    c.nodes[1].values = { version: '17' };
    expect(versionChecks(c, [pg], { postgresql: '^16.0.0' }, 'fee'), 'a published block this change leaves alone is not checked again').toEqual([]);
  });
});

describe('required fields gate publishing for every block kind (r4 B3)', () => {
  it('each block with an empty required field is a problem that names it', () => {
    const c: Canvas = { env: 'test', nodes: [{ id: 'p', kind: 'offering', name: 'orders-db', offering: 'postgresql', values: { version: '16' } }, { id: 'r', kind: 'offering', name: 'web', offering: 'http-route', values: {} }], edges: [] };
    expect(requiredChecks(c, [pg, route])).toEqual([
      { code: 'ParameterRequired', block: true, text: 'orders-db needs its class before it can be published.', fix: 'Select orders-db and fill it in.' },
      { code: 'ParameterRequired', block: true, text: 'web needs its host before it can be published.', fix: 'Select web and fill it in.' },
    ]);
  });
});

describe('a field naming another block is checked at review (r5 C16)', () => {
  const pgRef = { ...pg, tune: [...pg.tune, { k: 'backup', kind: 'any', p: { path: 'backup', dependency: 'backup' } }] } as unknown as Off;
  it('a typed name that is no block of that kind in the service is a problem; one that is, is fine', () => {
    const c: Canvas = { env: 'test', nodes: [{ id: 's', kind: 'service', name: 'fee' }, { id: 'p', kind: 'offering', name: 'postgresql', offering: 'postgresql', values: { class: 'small', backup: 'nightly-backup' } }], edges: [{ id: 'e', kind: 'claim', from: 's', to: 'p' }] };
    expect(referenceChecks(c, [pgRef, bk])).toEqual([{ code: 'ParameterOutOfRange', block: true, text: "postgresql's backup names nightly-backup, and no backup called nightly-backup is in this service.", fix: 'Select postgresql and pick a backup from the list, or add one.' }]);
    c.nodes.push({ id: 'b', kind: 'offering', name: 'nightly-backup', offering: 'backup' }); c.edges.push({ id: 'e2', kind: 'claim', from: 's', to: 'b' });
    expect(referenceChecks(c, [pgRef, bk])).toEqual([]);
  });
});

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

describe('addressChecks (r5 B4)', () => {
  it('holds a route with no address in an environment, and leaves a gateway with no base domain to its own finding', () => {
    const r = addressChecks([{ name: 'The route to a through gw', lines: [{ env: 'test', host: '' }, { env: 'prod', host: 'a.example.io' }, { env: 'dev', host: '' }], noDomain: ['dev'] }]);
    expect(r).toHaveLength(1);
    expect(r[0]).toMatchObject({ code: 'ParameterRequired', block: true });
    expect(r[0].text).toContain('in test');
    expect(r[0].text).not.toContain('dev');
    expect(addressChecks([{ name: 'x', lines: [{ env: 'test', host: 'a.b' }], noDomain: [] }])).toEqual([]);
  });
});

// minor 6 (cold test 11): every builder review has its Next step, a route change too, not only one that adds a block
describe('nextSteps', () => {
  it('names the delivery for any change that moves the version', () => {
    const c = { nodes: [], edges: [] } as never;
    expect(nextSteps(c, [], { ver: '1.10.0', envs: ['test', 'prod'], svc: 'pw' })).toEqual([{ code: 'PROVISIONING_NONCONFORMANT', next: true, text: 'Follow pw 1.10.0 on its page as it is delivered.' }]);
    expect(nextSteps(c, [], { ver: '', envs: [], svc: 'pw' })).toEqual([]);
  });
});

describe('nextSteps (cold test 11 C2)', () => {
  it('names the blocks the service uses after the delivery, never one that goes on another block', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 's', kind: 'service', name: 'svc', pub: true }, { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql' }, { id: 'crt', kind: 'offering', name: 'certificate', offering: 'certificate' }],
      edges: [{ id: 'e1', kind: 'claim', from: 's', to: 'db' }, { id: 'e2', kind: 'claim', from: 's', to: 'crt' }, { id: 'a', kind: 'attach', from: 'crt', to: 'db' }] };
    const [n] = nextSteps(c, [], { ver: '1.2.0', envs: ['test'], svc: 'svc', svcId: 's' });
    expect(n.text).toBe('Once 1.2.0 runs, svc uses postgresql.');
  });
});

// cold test 15 C3: the change summary describes this change alone, and its risks show at Review, before the approval
describe('the change summary of Review (cold test 15 C3)', () => {
  const pgRef = { ...pg, tune: [...pg.tune, { k: 'backup', kind: 'any', p: { path: 'backup', dependency: 'backup' } }] } as unknown as Off;
  it('a gateway change never carries the restore line of a bucket an earlier version set', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 's', kind: 'service', name: 'svc', pub: true }, { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql', pub: true, values: { backupBucket: 'pg-bucket' } }], edges: [] };
    expect(nextSteps(c, [], { ver: '1.11.0', envs: ['test'], svc: 'svc', svcId: 's' })[0].text).toBe('Follow svc 1.11.0 on its page as it is delivered.');
    c.nodes[1].changed = true;
    expect(nextSteps(c, [], { ver: '1.11.0', envs: ['test'], svc: 'svc', svcId: 's' })[0].text).toContain('any moment');
  });
  it('a new block that takes a backup and has none says so, in the approve dialog\'s sentence', () => {
    const c: Canvas = { env: 'test', scope: 'svc', nodes: [{ id: 's', kind: 'service', name: 'svc', pub: true }, { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql', values: {} }], edges: [{ id: 'e', kind: 'claim', from: 's', to: 'db' }] };
    expect(backupChecks(c, [pgRef, bk], ['test', 'prod'])).toEqual([{ code: 'NoBackup', text: 'postgresql keeps no backup in test and prod: if its data is lost there, nothing can bring it back. Add a backup before it runs there.', fix: 'Select postgresql and add a backup.' }]);
    expect(backupChecks(c, [pgRef, bk], []), 'a service that runs nowhere yet').toEqual([]);
    // cold test 17 M3: on a published service the finding carries the approve dialog's Add a backup, as a link it opens
    expect(backupChecks(c, [pgRef, bk], ['test', 'prod'], 'pay')[0]).toMatchObject({ fix: 'Add a backup to postgresql', href: '#/services/pay?edit=1&env=test&focus=postgresql' });
    c.nodes.push({ id: 'b', kind: 'offering', name: 'postgresql-backup', offering: 'backup' }); c.edges.push({ id: 'a', kind: 'attach', from: 'b', to: 'db' });
    expect(backupChecks(c, [pgRef, bk], ['test'])).toEqual([]);
    expect(backupChecks({ ...c, edges: [], nodes: [c.nodes[0], { ...c.nodes[1], values: { backup: 'nightly' } }] }, [pgRef, bk], ['test'])).toEqual([]);
    expect(backupChecks(c, [pg, bk], ['test']), 'an offering that takes no backup').toEqual([]);
  });
});

// R18-26a (RC05 one preflight): Review says before the publish what the fleet flags after it, in the server's words
import { secretChecks, SECRET_UNREAD } from './review.ts';
import { readFileSync } from 'node:fs';
describe('the connection Secret the app must read (R18-26a)', () => {
  it('warns for every data block the change adds, never for an attachment, a backup or what is published', () => {
    const c: Canvas = { env: 'dev', nodes: [
      { id: 's', kind: 'service', name: 'pay', pub: true }, { id: 'db', kind: 'offering', name: 'cache', offering: 'cache' },
      { id: 'b', kind: 'offering', name: 'backup', offering: 'backup' }, { id: 'old', kind: 'offering', name: 'pg', offering: 'postgresql', pub: true },
      { id: 'crt', kind: 'offering', name: 'cert', offering: 'certificate' }],
    edges: [{ id: 'e1', kind: 'claim', from: 's', to: 'db' }, { id: 'e2', kind: 'claim', from: 's', to: 'b' }, { id: 'e3', kind: 'claim', from: 's', to: 'old', pub: true },
      { id: 'e4', kind: 'claim', from: 's', to: 'crt' }, { id: 'a1', kind: 'attach', from: 'crt', to: 'old' }] };
    let shown = '';
    const cs = secretChecks(c, [bk, { n: 'cache', fam: 'keyValue', tune: [] } as unknown as Off], 'pay', 's', (id) => (shown = id));
    expect(cs.map((x) => x.text)).toEqual([`pay's workload must read cache's connection Secret. Until a version of pay that reads it runs, Pacto flags "${SECRET_UNREAD}" on pay.`]);
    expect(cs[0].block, 'a warning, never a stop').toBeFalsy();
    cs[0].run?.(); expect(shown).toBe('e1');
    // a route gives the app no connection Secret of its own
    const r: Canvas = { env: 'dev', nodes: [{ id: 's', kind: 'service', name: 'pay', pub: true }, { id: 'rt', kind: 'offering', name: 'http-route', offering: 'http-route' }], edges: [{ id: 'e', kind: 'claim', from: 's', to: 'rt' }] };
    expect(secretChecks(r, [route], 'pay', 's')).toEqual([]);
  });
  it('names the finding exactly as the fleet raises it (pkg/finding words)', () => {
    expect(readFileSync(`${process.cwd()}/../../finding/words.go`, 'utf8')).toContain(`"PROVISIONING_NONCONFORMANT|${SECRET_UNREAD}"`);
  });
});

// R18-59: Review's action for an open prerequisite is the record's own action, the words kit/Prereqs shows on the page
import { prereqChecks } from './review.ts';
it('R18-59: Review asks the owning team in the words the service page uses (kit/Prereqs reads x.action)', () => {
  const p = { id: 'x', code: 'HostNeedsDnsRecord', block: 'route', text: 't', fix: 'f', state: 'open', action: 'Ask team-net for the DNS record', request: 'r', who: 'team-net' } as never;
  expect(prereqChecks([p])[0].act).toBe('Ask team-net for the DNS record');
});

// audit r3 W17 (RC09): a declared workload runs already: its next step never says it runs nowhere
it('says a declared workload is described as it runs, never that it runs nowhere (W17)', () => {
  const t = afterPublish({ ver: '0.1.0', envs: [], svc: 'legacy-billing', uses: [], backup: false, runsAs: 'shop/Deployment/legacy-billing' });
  expect(t).toBe('After publishing, legacy-billing is described as it runs (shop/Deployment/legacy-billing); nothing restarts.');
  expect(t).not.toMatch(/runs nowhere/);
});
