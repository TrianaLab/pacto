// M4 (unified audit round 3, RC46): the one draft store. Every registered draft kind is driven through edit, ask, edit and
// publish: both edits are kept, the unsaved count is the edits not yet asked, the summary diffs against the base, and the
// publish of its target clears it. A draft over a newer base is re-based keeping its edits, or refused. No other file keeps
// a draft in localStorage or sessionStorage.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import * as drafts from './draftStore.ts';
import { write, resetPending, ALREADY_CODE } from './write.ts';
import { api } from '../../lib/api.ts';

type V = { items: string[] };
const diff = (a: V | null, b: V) => b.items.filter((x) => !(a?.items ?? []).includes(x)).map((x) => `adds ${x}`);
beforeEach(() => { localStorage.clear(); resetPending(); vi.restoreAllMocks(); });

describe('the one draft store (M4)', () => {
  it('every draft kind says what an ask does to it (R6-10)', () => expect(Object.keys(drafts.ASK_EFFECT).sort()).toEqual(Object.keys(drafts.DRAFT_KINDS).sort()));
  it.each(Object.keys(drafts.DRAFT_KINDS))('%s: edit, ask, edit keeps both edits; unsaved is what was not asked; publishing its target clears it', async (kind) => {
    const name = kind === 'wizard' ? 'offer' : kind === 'canvas' ? 'orders' : 'platform';
    const base = { items: ['a'] };
    drafts.save<V>(kind, name, { items: ['a', 'b'], ...{ name: 'queue' } } as V, { base: { rev: 'r1', value: base }, source: '' });
    expect(drafts.unsaved<V>(kind, name, diff)).toEqual(['adds b']);
    // R6-10: the same edit made twice is held once: one entry, one unsaved change
    drafts.save<V>(kind, name, { items: ['a', 'b'], ...{ name: 'queue' } } as V, { base: { rev: '' }, source: '' });
    expect(drafts.all().filter((r) => r.kind === kind)).toHaveLength(1);
    expect(drafts.unsaved<V>(kind, name, diff)).toEqual(['adds b']);
    const t = drafts.read(kind, name)!.target;
    // the ask goes through the one write path, which tells the store
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'd1', kind: t.kind, name: t.name } as never);
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd1' }] } as never);
    await write('blockDraftAsk', { kind: t.kind, name: t.name } as never);
    expect(drafts.unsaved<V>(kind, name, diff), 'nothing unsaved once asked').toEqual([]);
    // R6-10 (RC46): a draft the proposal now holds leaves this browser, linked to the proposal it produced
    if (drafts.ASK_EFFECT[kind] === 'sent') { expect(drafts.read(kind, name), 'sent: no unsaved bar invites a second send').toBeNull(); expect(drafts.lastSent(t)).toBe('d1'); return; }
    expect(drafts.read(kind, name)!.proposal, 'kept: linked to the proposal it produced').toBe('d1');
    drafts.save<V>(kind, name, { items: ['a', 'b', 'c'], ...{ name: 'queue' } } as V, { base: { rev: '' }, source: '' });
    const r = drafts.read<V>(kind, name)!;
    expect(r.value.items, 'the second edit keeps the first').toEqual(['a', 'b', 'c']);
    expect(drafts.unsaved<V>(kind, name, diff), 'only the edit after the ask').toEqual(['adds c']);
    expect(diff(r.base, r.value), 'the summary diffs against the base').toEqual(['adds b', 'adds c']);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: `reg/${t.name}:1.0.0`, draft: false } as never);
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: t.name, ref: `reg/${t.name}:1.0.0` }] } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { label: `${t.name} 1.0.0` } } } as never);
    await write('blockPublish', { kind: t.kind, name: t.name, intentDigest: 'd' } as never);
    expect(drafts.read(kind, name), 'a publish of its target clears it').toBeNull();
  });

  // R10-34 (RC34): every draft kind keeps the time it was started through later edits, so "Started" and "Kept since" never
  // move with an edit
  it.each(Object.keys(drafts.DRAFT_KINDS))('%s: the start time never moves with a later edit', (kind) => {
    vi.useFakeTimers({ now: Date.parse('2026-12-24T13:01:00Z') });
    try {
      drafts.save<V>(kind, 'started', { items: ['a'] } as V, { base: { rev: 'r1', value: { items: [] } as V }, source: '' });
      const first = drafts.startedAt(drafts.read(kind, 'started')!);
      vi.setSystemTime(Date.parse('2026-12-24T13:03:00Z'));
      drafts.save<V>(kind, 'started', { items: ['a', 'b'] } as V, { base: { rev: '' }, source: '' });
      const r = drafts.read(kind, 'started')!;
      expect(drafts.startedAt(r)).toBe(first);
      expect(r.at).toBeGreaterThan(first);
    } finally { vi.useRealTimers(); }
  });
  it('a draft over a newer published base is re-based keeping every edit, or refused when it cannot be', () => {
    drafts.save<V>('platform-map', 'platform', { items: ['a', 'b'] }, { base: { rev: 'r1', value: { items: ['a'] } }, source: '' });
    const keep = (from: V, d: V, to: V): V => ({ items: [...new Set([...to.items, ...d.items.filter((x) => !from.items.includes(x))])] });
    expect(drafts.open<V>('platform-map', 'platform', { rev: 'r2', value: { items: ['a', 'z'] } }, keep)).toEqual({ value: { items: ['a', 'z', 'b'] }, state: 'rebased' });
    expect(drafts.read<V>('platform-map', 'platform')!.rev).toBe('r2');
    expect(drafts.open<V>('platform-map', 'platform', { rev: 'r3', value: { items: [] } }, () => null).state).toBe('refused');
    expect(drafts.read<V>('platform-map', 'platform')!.stale).toBe(true);
  });
});

// the architecture rule: drafts live only in data/draftStore.ts. Every other file that touches web storage is listed
// with what it keeps, which is never a draft; a new one fails until it uses the store or says why it keeps no draft.
const KEEPS_NO_DRAFT: Record<string, string> = {
  'app/kit/chunkLoad.ts': 'a reload guard',
  'app/kit/SetupPanel.svelte': 'the provider a person picked',
  'app/kit/keep.ts': 'a drawing\'s camera',
  'app/HomeSkel.svelte': 'whether Home was seen',
  'app/Palette.svelte': 'recent searches',
  'app/data/freshSignIn.ts': 'a sign-in in progress',
  'app/data/signedWrite.ts': 'the inputs of a write that left for its sign-in, resumed on return',
  'app/kit/Declare.svelte': 'whether a signed write was kept for its sign-in (signedWrite)',
  'app/data/frame.svelte.ts': 'the person the demo acts as',
  'app/data/attention.svelte.ts': 'which to-dos were shown',
  'app/kit/drill.ts': 'where a drill was followed from, so its way back returns there (R4-18)',
  'app/data/previews.ts': 'running temporary environments, which are published',
  'app/data/mine.ts': 'what this person published, for ordering',
  'app/data/write.ts': 'pending writes',
  'app/data/draftStore.ts': 'the drafts',
  'app/views/arrives/ServiceBuilder.svelte': 'when a preview started',
  'app/views/arrives/ViewBuild.svelte': 'a hidden hint',
  'app/views/delivery/delivery.ts': 'view preferences',
  'app/views/delivery/MetroCore.svelte': 'a hint seen',
  'app/views/ops/ViewAudit.svelte': 'saved Audit views, which are filters',
  'app/views/ops/SrcSetup.svelte': 'setup preferences',
  'app/Frame.svelte': 'theme and navigation preferences',
  'lib/changeCheck.ts': 'recent services',
  'lib/signInLink.ts': 'a sign-in link in progress',
  'lib/lastVisit.ts': 'the last visit',
  'test-setup.ts': 'it empties the store before each test',
  'story/StoryApp.svelte': 'the story\'s place, which is no change',
  // R5-14: the canvas draft itself lives in draftStore kind canvas; canvas.ts keeps only where a person dragged each box
  'app/views/arrives/canvas.ts': 'the box positions a person dragged, which are no change',
};
function files(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => { const p = join(dir, n); return statSync(p).isDirectory() ? (n === 'generated' ? [] : files(p)) : /\.(ts|svelte)$/.test(n) && !/\.(test|spec|typetest)\.ts$/.test(n) ? [p] : []; });
}
// convergence round 1, item 11 (RC46): a draft is stored under its object, its source and its base revision, so a draft of
// the same object from another source is a second draft beside the first: the start lists both, neither replaces the other
describe('a draft is keyed by object, source and base (item 11)', () => {
  it('a save from another source keeps the stored draft and adds a second; shadowed and onObject list both', () => {
    const t = { kind: 'offering', name: 'pg' };
    drafts.save('wizard', 'offer', { name: 'pg', items: ['a'] }, { base: { rev: '' }, source: 'run:postgresql', target: t });
    drafts.save('wizard', 'offer', { name: 'pg', items: ['b'] }, { base: { rev: '' }, source: 'iface:sql', target: t });
    expect(drafts.read('wizard', 'offer', 'run:postgresql')?.value).toEqual({ name: 'pg', items: ['a'] });
    expect(drafts.read('wizard', 'offer', 'iface:sql')?.value).toEqual({ name: 'pg', items: ['b'] });
    expect(drafts.shadowed('wizard', t).map((r) => r.source).sort()).toEqual(['iface:sql', 'run:postgresql']);
    expect(drafts.onObject(t)).toHaveLength(2);
    drafts.clear('wizard', 'offer', 'iface:sql');
    expect(drafts.onObject(t).map((r) => r.source)).toEqual(['run:postgresql']);
  });
  it('a rebase moves the draft to its new base, leaving no copy under the old one', () => {
    drafts.save('platform-map', 'platform', { items: ['a', 'x'] }, { base: { rev: 'r1', value: { items: ['a'] } }, source: 'map' });
    drafts.open<V>('platform-map', 'platform', { rev: 'r2', value: { items: ['a', 'b'] } }, (_f, d, to) => ({ items: [...new Set([...to.items, ...d.items])] }));
    expect(drafts.all().filter((r) => r.kind === 'platform-map').map((r) => r.rev)).toEqual(['r2']);
  });
  it('a draft stored under kind:name alone is moved in once', () => {
    localStorage.setItem('pacto.draft:canvas:orders', JSON.stringify({ kind: 'canvas', name: 'orders', target: { kind: 'service', name: 'orders' }, rev: 'r1', base: null, value: { nodes: [] }, asked: null, at: 1, source: 'canvas' }));
    expect(drafts.read('canvas', 'orders')?.rev).toBe('r1');
    expect(localStorage.getItem('pacto.draft:canvas:orders')).toBeNull();
  });
});

describe('drafts live only in the draft store (M4 architecture)', () => {
  it('no file but the listed ones touches localStorage or sessionStorage', () => {
    const src = join(__dirname, '..', '..');
    const bad = files(src).map((f) => relative(src, f)).filter((rel) => /\b(local|session)Storage\b/.test(readFileSync(join(src, rel), 'utf8').replace(/\/\/.*$/gm, '')) && !KEEPS_NO_DRAFT[rel]);
    expect(bad, 'keep a draft through data/draftStore.ts, or list the file with what it keeps').toEqual([]);
  });
});

// P3 (R4-03, RC46): a draft is its object's and revision's; one edit is one change; every write clears exactly its draft
describe('P3: a draft belongs to the object and revision it edits', () => {
  it('every draft is keyed kind:name@baseRevision, and a builder reads only the drafts of its own object', () => {
    drafts.save('canvas', 'orders', { nodes: [] }, { base: { rev: 'orders@1.2.0' }, source: '' });
    drafts.save('platform-map', 'platform', { envs: [] }, { base: { rev: 'm1' }, source: '' });
    const recs = drafts.all();
    expect(recs.map(drafts.keyOf).sort()).toEqual(['ladder:platform-map@m1', 'service:orders@orders@1.2.0']);
    expect(recs.filter((r) => drafts.mine(r, { kind: 'service', name: 'payments-service' })), 'the payments builder sees neither').toEqual([]);
    expect(recs.filter((r) => drafts.mine(r, { kind: 'service', name: 'orders' })).map((r) => r.kind)).toEqual(['canvas']);
  });

  it.each(Object.keys(drafts.DRAFT_EFFECT))('%s clears or marks exactly the draft of the object it writes, and no other', (op) => {
    drafts.save('canvas', 'orders', { items: ['a'] }, { base: { rev: 'r' }, source: '' });
    drafts.save('canvas', 'refunds', { items: ['b'] }, { base: { rev: 'r' }, source: '' });
    drafts.heard(op, { kind: 'service', name: 'orders' });
    const fx = drafts.DRAFT_EFFECT[op as keyof typeof drafts.DRAFT_EFFECT], sent = fx === 'asked' && drafts.ASK_EFFECT.canvas === 'sent';
    expect(!!drafts.read('canvas', 'orders'), `${op}: its own draft`).toBe(fx !== 'clear' && !sent);
    expect(drafts.read('canvas', 'orders')?.asked != null, `${op}: asked`).toBe(fx === 'asked' && !sent);
    expect(drafts.read('canvas', 'refunds')?.asked, `${op}: another object's draft is untouched`).toBeNull();
  });

  it('one gate added on a step is one change, its check part of it (never two)', async () => {
    const { edDiff } = await import('./api/arrives.ts');
    const { edCheck } = await import('./api/build.ts');
    const m = { rungs: [{ id: 'test', name: 'test' }, { id: 'prod', name: 'prod' }], ladders: [{ id: 'l', name: 'default', path: ['test', 'prod'], gates: {} }], blocks: {} } as never;
    const x = { envs: [{ id: 'test', name: 'test' }, { id: 'prod', name: 'prod' }], ladders: [{ id: 'l', name: 'default', path: ['test', 'prod'] }] };
    expect(edCheck(m, x as never, 'l', 'test>prod', { t: 'window', days: ['mon'], hours: '09-17' } as never)).toBeNull();
    expect(edDiff(m, x as never)).toHaveLength(1);
  });

  it('the service builder never reads or writes the shared platform map draft: its availability edits live in its own draft', () => {
    const sb = readFileSync(join(__dirname, '..', 'views', 'arrives', 'ServiceBuilder.svelte'), 'utf8');
    expect(sb.match(/\bed(Load|Save|Asked|SaveCode)\(/g), 'ServiceBuilder reads another object\'s draft').toBeNull();
  });
});

// R7-09 (RC46): a sent change leaves the bar and the wizard, and nothing can be sent twice. For every registered draft kind
// (every writer of the store saves one of them: the scan below fails a writer of an unregistered kind), an ask through the
// one write path drops it from the unsaved count and from what a wizard or builder restores, a page saving the state it
// sent does not bring it back, and the proposal's time stays the time it was sent, whenever it is read.
describe('R7-09: a sent change leaves the bar and the wizard (RC46)', () => {
  it('every writer of the draft store writes a registered kind', () => {
    const src = join(__dirname, '..', '..');
    const kinds = new Set<string>();
    for (const rel of files(src).map((f) => relative(src, f)).filter((r) => r !== 'app/data/draftStore.ts')) {
      const s = readFileSync(join(src, rel), 'utf8');
      for (const m of s.matchAll(/drafts\.(?:save|replace|clear)(?:<[^>]*>)?\(\s*'([^']+)'/g)) kinds.add(m[1]);
      for (const m of s.matchAll(/const (?:ED|CODE) = \['([^']+)'/g)) kinds.add(m[1]);
    }
    expect([...kinds].filter((k) => !drafts.DRAFT_KINDS[k]), 'a draft kind the store does not register').toEqual([]);
    expect(kinds.size, 'the scan finds the writers').toBeGreaterThan(1);
  });
  it.each(Object.keys(drafts.DRAFT_KINDS))('%s: sent once, gone from the bar and the wizard, never sent twice, its time fixed', async (kind) => {
    const name = kind === 'wizard' ? 'offer' : kind === 'canvas' ? 'orders' : 'platform';
    const v = { items: ['a', 'b'], name: 'events-queue', scope: 'orders' } as V;
    drafts.save<V>(kind, name, v, { base: { rev: 'r1', value: { items: ['a'] } }, source: '' });
    const t = drafts.read(kind, name)!.target;
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'p1', kind: t.kind, name: t.name } as never);
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'p1', kind: t.kind, name: t.name }] } as never);
    const t0 = Date.now();
    await write('blockDraftAsk', { kind: t.kind, name: t.name } as never);
    // the bar: nothing unsaved; the wizard or builder: nothing to restore with Continue enabled
    expect(drafts.unsaved<V>(kind, name, diff), 'the unsaved count drops it').toEqual([]);
    const sentK = drafts.ASK_EFFECT[kind] === 'sent';
    if (sentK) expect(drafts.read(kind, name), 'a wizard reopened starts again').toBeNull();
    // a page still holding the sent state saves it again: it does not come back
    drafts.save<V>(kind, name, v, { base: { rev: '' }, source: '' });
    expect(drafts.unsaved<V>(kind, name, diff), 'a second send has nothing to send').toEqual([]);
    if (sentK) expect(drafts.read(kind, name)).toBeNull();
    // the proposal's time is when it was sent, the same on every read (its deadline is fixed from it)
    const at = sentK ? drafts.sentOf(t)!.at : drafts.read(kind, name)!.proposedAt!;
    expect(at).toBeGreaterThanOrEqual(t0);
    await new Promise((r) => setTimeout(r, 5));
    // asking the same again while it waits is refused by the one write path, with a link to the one waiting
    const again = await write('blockDraftAsk', { kind: t.kind, name: t.name } as never).then(() => null, (e: { code?: string }) => e.code);
    expect(again, 'a second send is refused').toBe(ALREADY_CODE);
    expect(sentK ? drafts.sentOf(t)!.at : drafts.read(kind, name)!.proposedAt, 'the time does not move').toBe(at);
    expect(drafts.lastSent(t) || drafts.read(kind, name)?.proposal, 'linked to its proposal').toBe('p1');
    // an edit after the send is new work
    drafts.save<V>(kind, name, { ...v, items: ['a', 'b', 'c'] }, { base: { rev: '' }, source: '' });
    expect(drafts.unsaved<V>(kind, name, diff)).toEqual(sentK ? ['adds a', 'adds b', 'adds c'] : ['adds c']);
  });
  it('a publish or a withdrawal of the proposal lets the same state be drafted again', () => {
    drafts.save('wizard', 'offer', { name: 'q', items: [] }, { base: { rev: '' }, source: '' });
    drafts.sent('wizard', 'offer', 'p2');
    drafts.heard('blockDraftWithdraw', { kind: 'offering', name: 'q' });
    expect(drafts.sentOf({ kind: 'offering', name: 'q' })).toBeNull();
    drafts.save('wizard', 'offer', { name: 'q', items: [] }, { base: { rev: '' }, source: '' });
    expect(drafts.read('wizard', 'offer')).not.toBeNull();
  });
});

// R8-06 (RC46, REPEAT of R7-09): for every registered draft kind, a draft is keyed to its object, base revision and fleet;
// another fleet never reads it (no replay); a start that would hide it offers it back first (shadowed); its object's page
// finds it (onObject); it is gone once sent; and it is counted once.
describe('R8-06: a draft is its object\'s, its base\'s and its fleet\'s (RC46)', () => {
  const at = (search: string) => { history.replaceState(null, '', `/${search}#/build/service`); };
  beforeEach(() => at(''));
  it.each(Object.keys(drafts.DRAFT_KINDS))('%s: keyed to base and fleet, refused on another fleet, offered back, on its object, gone after send, counted once', async (kind) => {
    const name = kind === 'wizard' ? 'offer' : kind === 'canvas' ? 'cv1' : 'platform';
    const v = { items: ['a'], name: 'events-queue', scope: 'refund-api' } as V;
    drafts.save<V>(kind, name, v, { base: { rev: 'r1', value: { items: [] } }, source: '' });
    const r = drafts.read(kind, name)!, t = r.target;
    expect(drafts.keyOf(r), 'keyed to its object and base').toBe(`${t.kind}:${t.name}@r1`);
    expect(r.fleet, 'filed under the fleet it was made in').toBe('');
    // another fleet (the demo's scale fleet) never reads it, so it is never replayed onto that fleet's objects
    // RC23: the fleet is the fixture boot.js parsed (bootParam.ts fixture), never an address the page parses itself
    const G = globalThis as { __pactoFixture?: { id: string; scale: string; usual: string } };
    G.__pactoFixture = { id: 'scale=1000', scale: '1000', usual: '' };
    expect(drafts.fleetId()).toBe('scale=1000');
    expect(drafts.read(kind, name), 'refused on another fleet').toBeNull();
    expect(drafts.all(), 'not listed on another fleet').toEqual([]);
    expect(drafts.onObject(t), 'its object on another fleet shows none').toEqual([]);
    drafts.save<V>(kind, name, { ...v, items: ['z'] }, { base: { rev: 's1' }, source: '' });
    expect(drafts.read<V>(kind, name)!.value.items, 'that fleet keeps its own').toEqual(['z']);
    delete G.__pactoFixture;
    expect(drafts.read<V>(kind, name)!.value.items, 'the first fleet\'s draft is untouched').toEqual(['a']);
    // a start for the same object offers the draft back first, never replaces it silently
    expect(drafts.shadowed(kind, t).map((x) => x.name), 'offered back before a start replaces it').toEqual([name]);
    // its object's page lists it
    expect(drafts.onObject(t).map((x) => x.name), 'visible on its object').toEqual([name]);
    // counted once
    expect(drafts.all().filter((x) => x.kind === kind), 'counted once').toHaveLength(1);
    // gone after send (or, for a kept draft, nothing left unsaved)
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'p9', kind: t.kind, name: t.name } as never);
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'p9', kind: t.kind, name: t.name }] } as never);
    await write('blockDraftAsk', { kind: t.kind, name: t.name } as never);
    if (drafts.ASK_EFFECT[kind] === 'sent') expect(drafts.onObject(t), 'gone after send').toEqual([]);
    else expect(drafts.unsaved<V>(kind, name, diff), 'nothing unsaved after send').toEqual([]);
  });
  it('a new object\'s draft (made on no revision) is offered back to any new start of its kind', () => {
    drafts.save('canvas', 'cv-new', { nodes: [], scope: 'refund-api' }, { base: { rev: '' }, source: '' });
    drafts.save('canvas', 'cv-old', { nodes: [], scope: 'orders' }, { base: { rev: 'orders@1.0.0' }, source: '' });
    expect(drafts.shadowed('canvas').map((r) => r.name), 'only the unpublished one').toEqual(['cv-new']);
  });
});

// R9-06 (RC75): every draft kind is plain data at the store boundary. A draft saved from reactive state (a Proxy, which
// structuredClone refuses as it refuses Svelte's $state) reads back, opens and replaces as data structuredClone takes.
describe('R9-06: a draft is plain data (RC75)', () => {
  beforeEach(() => localStorage.clear());
  const proxied = (v: Record<string, unknown>) => new Proxy({ ...v, nested: new Proxy({ a: [1, 2] }, {}) }, {});
  it.each(Object.keys(drafts.DRAFT_KINDS))('a %s draft round-trips through structuredClone', (kind) => {
    const v = proxied({ name: 'x', scope: 'orders', nodes: [] });
    expect(() => structuredClone(v)).toThrow();
    const r = drafts.save(kind, 'x', v, { base: { rev: 'r1', value: proxied({ name: 'x' }) }, source: '' });
    expect(() => structuredClone(r)).not.toThrow();
    expect(() => structuredClone(drafts.read(kind, 'x'))).not.toThrow();
    expect(() => structuredClone(drafts.open(kind, 'x', { rev: 'r1', value: {} }).value)).not.toThrow();
    drafts.replace(kind, 'x', { rev: 'r1', value: v, base: v, asked: null, source: '' });
    expect(() => structuredClone(drafts.all())).not.toThrow();
  });
});
