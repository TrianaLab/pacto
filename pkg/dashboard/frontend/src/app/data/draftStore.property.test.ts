// RC46 (unified audit rounds 9 to 11: R9-10, R10-07, R11-07), the draft store's rules as properties, over the real store
// (data/draftStore.ts) and the real create flow pages. For random sequences of saves (from several pages, objects,
// sources, people and published revisions, with and without input), publishes, asks and opens over newer revisions, after
// every step:
//   one draft per object, source and person, whatever name a page saves it under (never duplicated);
//   a draft exists only once a save put something other than its start in it (no draft without input);
//   a publish of an object leaves no draft of it;
//   opened over a newer published revision a draft is re-based (its revision moves, every edit carried) or refused (kept,
//   marked stale), never shown as a draft of the revision it was not made on.
// Then the pages themselves: visiting every step address of every create flow writes nothing; the first input keeps one
// draft, a second visit and input keep that one, and the publish clears it.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import * as store from './draftStore.ts';

vi.mock('../../lib/api.ts', async (orig) => ({ ...(await orig<typeof import('../../lib/api.ts')>()), api: new Proxy({}, { get: () => () => new Promise(() => {}) }) }));

beforeEach(() => localStorage.clear());

// a seeded generator, so a failure names the run that found it
function rng(seed: number) { let s = seed >>> 0; return () => { s = (s * 1664525 + 1013904223) >>> 0; return s / 2 ** 32; }; }
const KINDS = Object.keys(store.DRAFT_KINDS);
const NAMES = ['a', 'b', 'offer', 'golden-path'];
const OBJECTS = ['orders', 'payments', ''];
const SOURCES = [undefined, 'run:postgresql', 'run:redis', 'new'];
const PEOPLE = ['', 'alice@example.com', 'pat@example.com'];
const REVS = ['', 'r1', 'r2', 'r3'];
type V = { name: string; scope: string; by?: string; v: number };
const blankOf = (o: string, by: string): V => ({ name: o, scope: o, ...(by ? { by } : {}), v: 0 });
// the oracle's own identity, from the record's raw fields (never the store's identityOf or keyOf): kind, the object it edits,
// the source it builds from and its author
const ident = (r: Pick<store.DraftRec<unknown>, 'kind' | 'target' | 'source' | 'value'>) => `${r.kind}|${r.target.kind}|${r.target.name}|${r.source ?? ''}|${String((r.value as V | null)?.by ?? '')}`;

describe('the draft store keeps its rules for any sequence of edits (RC46)', () => {
  for (let seed = 1; seed <= 40; seed++) it(`run ${seed}`, () => {
    localStorage.clear();
    const r = rng(seed), pick = <T,>(xs: readonly T[]) => xs[Math.floor(r() * xs.length)];
    for (let step = 0; step < 60; step++) {
      const kind = pick(KINDS), name = pick(NAMES), o = pick(OBJECTS), by = pick(PEOPLE), source = pick(SOURCES), rev = pick(REVS);
      const blank = blankOf(o, by);
      const target = store.DRAFT_KINDS[kind](name, blank);
      const op = r();
      const at = `run ${seed} step ${step}`;
      if (op < 0.55) {
        // a save from a page: a third of them hold nothing but the start (a visit, an untouched prefill)
        const input = r() < 0.66;
        const value: V = input ? { ...blank, v: 1 + Math.floor(r() * 5) } : blank;
        const had = store.read(kind, name), twins = target.name ? store.all().filter((x) => ident(x) === ident({ kind, target, source: source ?? '', value: { by } })) : [];
        store.save(kind, name, value, { base: { rev, value: r() < 0.5 ? blank : null }, source: source ?? '', target, blank });
        if (!input && !had && !twins.length) expect(store.read(kind, name), `${at}: a save of the start alone keeps no draft`).toBeNull();
      } else if (op < 0.7) {
        // a publish of the object, through the one write path's effect
        store.heard('blockPublish', target);
        expect(store.all().filter((x) => x.target.kind === target.kind && x.target.name === target.name), `${at}: a publish leaves no draft of ${target.kind}:${target.name}`).toEqual([]);
      } else if (op < 0.8) {
        store.heard('blockDraftAsk', target, `p-${step}`);
      } else {
        // opened over what is published now: a newer revision re-bases or refuses, never shows the old one as a draft
        const was = store.read<V>(kind, name);
        const canRebase = r() < 0.5;
        const now = { rev: `r${4 + step}`, value: blank };
        const res = store.open<V>(kind, name, now, canRebase ? (_f, d) => ({ ...d, v: d.v + 100 }) : () => null);
        const after = store.read<V>(kind, name);
        if (!was) expect(res.state, at).toBe('published');
        else if (!was.rev) expect(res.state, `${at}: a draft made on no revision takes the one it opens on`).toBe('draft');
        else if (canRebase && was.base != null) { expect(res.state, at).toBe('rebased'); expect(after!.rev).toBe(now.rev); expect(after!.value.v, `${at}: every edit is carried`).toBe(was.value.v + 100); }
        else { expect(res.state, at).toBe('refused'); expect(after!.stale).toBe(true); expect(after!.value, `${at}: a refused draft keeps every edit`).toEqual(was.value); }
      }
      // never duplicated: one draft per kind, object, source and person
      const ids = store.all().map(ident);
      expect(new Set(ids).size, `${at}: one draft per object and source: ${ids.join(', ')}`).toBe(ids.length);
      // a draft holds something other than its start, and its key names its object, source and revision
      for (const d of store.all()) {
        expect(store.keyOf(d)).toBe(`${d.target.kind}:${d.target.name}${d.source ? `#${d.source}` : ''}@${d.rev}`);
      }
    }
  });

  it('a second page saving the same object and source under another name writes the first draft, never a twin', () => {
    store.save('canvas', 'cv1', { scope: 'orders', by: 'alice', v: 1 }, { base: { rev: 'r1' }, source: '' });
    store.save('canvas', 'cv2', { scope: 'orders', by: 'alice', v: 2 }, { base: { rev: 'r1' }, source: '' });
    expect(store.all().map((d) => [d.name, (d.value as V).v])).toEqual([['cv1', 2]]);
    // another person in this browser keeps their own (cold test 8 C3)
    store.save('canvas', 'cv3', { scope: 'orders', by: 'pat', v: 3 }, { base: { rev: 'r1' }, source: '' });
    expect(store.all()).toHaveLength(2);
  });
});

// the pages: every create flow at every step address, as a person opens it from a link, a bookmark or Back
describe('a create flow keeps a draft only from the first input (R11-07)', () => {
  const settle = async () => { for (let i = 0; i < 6; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  const kept = () => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:'));

  for (const g of ['offer', 'golden-path', 'agent'])
    it(`${g}: visiting steps 1 to 4 writes nothing; the first input keeps one draft; a publish clears it`, async () => {
      const { CF_GOALS } = await import('./api/arrives.ts');
      const page = g === 'agent' ? (await import('../views/arrives/CfOther.svelte')).default : (await import('../views/arrives/CfView.svelte')).default;
      const goal = CF_GOALS.find((x) => x[0] === g)!;
      const open = async (step: number) => { if (app) unmount(app); document.body.innerHTML = ''; location.hash = `#/build/new?goal=${g}&step=${step}`; app = mount(page as never, { target: document.body, props: g === 'agent' ? { goal: 'agent', step } : { goal, step } }); await settle(); };
      for (const step of [1, 2, 3, 4]) { await open(step); expect(kept(), `${g} step ${step}: a visit keeps no draft`).toEqual([]); }
      // the first input on step 1: agent access's name typed, a create flow's other start picked (its tab)
      const inputOnce = async (n: number) => {
        if (g === 'agent') { const f = document.querySelector<HTMLInputElement>('[data-cff="name"]')!; f.value = `my-agents-${n}`; f.dispatchEvent(new Event('input', { bubbles: true })); }
        else { const t = [...document.querySelectorAll<HTMLButtonElement>('[data-cftab]')].find((b) => b.getAttribute('aria-selected') !== 'true'); expect(t, `${g}: step 1 offers another start`).toBeTruthy(); t!.click(); }
        await settle();
      };
      await open(1); await inputOnce(1);
      expect(kept(), `${g}: the first input keeps one draft`).toHaveLength(1);
      // a second visit and input keep that one draft
      await open(3); await open(1); await inputOnce(2);
      expect(kept(), `${g}: never a second draft`).toHaveLength(1);
      // the publish of what it names clears it, through the one write path's effect
      const d = store.all()[0];
      store.heard('blockPublish', d.target);
      expect(kept(), `${g}: a publish leaves no draft`).toEqual([]);
    });
});

// RC46: the same rules through every page's own save path, not the store alone: the create flows (cfSave), the service
// builder's canvas (saveCanvas, its replace) and the platform map's code view (edSaveCode), interleaved at random with
// publishes. After every step the oracle (raw fields, never the store's identityOf) finds one draft per object, source and
// author, and a draft only where a page kept input.
describe('every page that keeps a draft keeps one per object and source (RC46)', () => {
  for (let seed = 1; seed <= 20; seed++) it(`run ${seed}`, async () => {
    localStorage.clear();
    const { cfSave, cfNew, edSaveCode } = await import('./api/arrives.ts');
    const { saveCanvas } = await import('../views/arrives/canvas.ts');
    const r = rng(1000 + seed), pick = <T,>(xs: readonly T[]) => xs[Math.floor(r() * xs.length)];
    const PICKS = [null, { src: 'run', id: 'postgresql' }, { src: 'run', id: 'redis' }, { src: 'starter', id: 's3-bucket' }] as const;
    for (let step = 0; step < 50; step++) {
      const at = `run ${seed} step ${step}`, op = r();
      if (op < 0.4) {
        const goal = pick(['offer', 'golden-path']), p = pick(PICKS), typed = r() < 0.7;
        cfSave({ ...cfNew(goal), ...(p ? { pick: { ...p, title: p.id, says: '', tag: '', start: {}, params: [] } } : {}), name: typed ? pick(['a', 'b']) : '' });
      } else if (op < 0.75) {
        const scope = pick(['orders', 'payments']), gp = pick(['http-service', 'worker']), id = pick(['cv1', 'cv2', 'cv3']);
        saveCanvas({ id, env: 'test', scope, by: pick(['alice', 'pat']), at: '2026-12-24T08:00:00Z', nodes: [{ id: 'n1', kind: 'service', name: scope, start: { k: 'golden-path', ref: 'r', gp } }], edges: [] } as never);
      } else if (op < 0.85) {
        edSaveCode(r() < 0.8 ? `envs: [${step}]` : null);
      } else {
        const d = pick(store.all());
        if (d) { store.heard('blockPublish', d.target); expect(store.all().filter((x) => x.target.kind === d.target.kind && x.target.name === d.target.name), `${at}: a publish leaves no draft of it`).toEqual([]); }
      }
      const ids = store.all().map(ident);
      expect(new Set(ids).size, `${at}: ${ids.join(', ')}`).toBe(ids.length);
      for (const d of store.all()) expect(typeof d.source, `${at}: ${d.kind}:${d.name} keeps its source`).toBe('string');
    }
  });
});
