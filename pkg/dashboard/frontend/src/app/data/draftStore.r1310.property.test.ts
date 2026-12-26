// R13-10 (RC46, convergence): drafts never collide in one slot. Over every draft source and object, in any order and from
// several authors, after every step:
//   a draft reads back exactly its own content (never another source's or object's);
//   the drafts listed for an author (data/builder/drafts.ts localAt over every page) are exactly that author's records,
//   each once, so a count over them equals the list;
//   a send of a create flow (ASK_EFFECT sent) takes its local copy away, and a publish of a draft's object clears it;
//   the builder's new-service starts (views/arrives/canvas.ts blankCanvas + saveCanvas) never clear or overwrite another
//   new service's draft, which the From scratch then declare collision did when both shared one canvas id;
//   a person's own publish is remembered (ownPublished), another version is not.
import { describe, it, expect, beforeEach } from 'vitest';
import * as store from './draftStore.ts';
import { localAt } from './builder/drafts.ts';
import { blankCanvas, saveCanvas, loadCanvas, newDrafts, type Canvas } from '../views/arrives/canvas.ts';

beforeEach(() => localStorage.clear());
function rng(seed: number) { let s = seed >>> 0; return () => { s = (s * 1664525 + 1013904223) >>> 0; return s / 2 ** 32; }; }

const PEOPLE = ['alice@example.com', 'pat@example.com'];
// every draft source a page saves from: the create flows (one form per goal, its pick naming the object), the platform map
// and the builder's drawings of new and published services, each drawing its author's (canvas by)
type Src = { kind: string; name: string; source: string; target: store.Target; by?: string };
const SOURCES: Src[] = [
  { kind: 'wizard', name: 'offer', source: 'run:postgresql', target: { kind: 'offering', name: 'postgresql' } },
  { kind: 'wizard', name: 'offer', source: 'run:redis', target: { kind: 'offering', name: 'redis' } },
  { kind: 'wizard', name: 'golden-path', source: 'new', target: { kind: 'golden-path', name: 'http-service' } },
  { kind: 'wizard', name: 'agent', source: 'new', target: { kind: 'agent-access', name: 'pay-agent' } },
  { kind: 'platform-map', name: 'platform-map', source: 'map', target: { kind: 'ladder', name: 'platform-map' } },
  ...['payments-new-service', 'legacy-billing', 'payments-webhooks'].flatMap((o, i) => PEOPLE.map((by) => ({ kind: 'canvas', name: `${o}|${by}`, source: i === 2 ? '' : i ? 'workload:default/deployment/legacy-billing' : 'scratch', target: { kind: 'service', name: o }, by }))),
];

describe('R13-10: drafts stay apart for every source and object (RC46)', () => {
  for (let seed = 1; seed <= 25; seed++) it(`run ${seed}`, () => {
    localStorage.clear();
    const r = rng(seed), pick = <T,>(xs: readonly T[]) => xs[Math.floor(r() * xs.length)];
    // the oracle: what each source's draft last saved
    const want = new Map<Src, string>();
    for (let step = 0; step < 40; step++) {
      const s = pick(SOURCES), token = `t${seed}-${step}`, at = `run ${seed} step ${step}`;
      const op = r();
      if (op < 0.7) {
        const value = s.kind === 'canvas' ? { scope: s.target.name, by: s.by, nodes: [{ kind: 'service', name: s.target.name }], token } : { name: s.target.name, token };
        store.save(s.kind, s.name, value, { base: { rev: '' }, source: s.source, target: s.target });
        want.set(s, token);
      } else if (op < 0.85) {
        store.heard('blockDraftAsk', s.target, `p-${step}`);
        for (const w of [...want.keys()]) if (w.target.kind === s.target.kind && w.target.name === s.target.name && store.ASK_EFFECT[w.kind] === 'sent') want.delete(w);
        for (const x of store.all()) if (x.target.kind === s.target.kind && x.target.name === s.target.name) expect(store.ASK_EFFECT[x.kind], `${at}: a send leaves no local copy of a sent kind`).toBe('keep');
      } else {
        store.heard('blockPublish', s.target);
        for (const w of [...want.keys()]) if (w.target.kind === s.target.kind && w.target.name === s.target.name) want.delete(w);
        expect(store.all().filter((x) => x.target.kind === s.target.kind && x.target.name === s.target.name), `${at}: a publish clears`).toEqual([]);
      }
      // every kept draft holds what its own last save put in it, never another's
      const recs = store.all();
      expect(recs.length, `${at}: one record per draft`).toBe(want.size);
      for (const [w, token] of want) expect(store.read<{ token: string }>(w.kind, w.name, w.source)?.value.token, `${at}: ${w.kind} ${w.name} from ${w.source}`).toBe(token);
      // what each author is listed is their own drafts and the drafts no author owns, each once, never another author's
      for (const me of PEOPLE) {
        const pages = [...new Set([{ build: true }, { page: 'settings' }, ...SOURCES.map((x) => ({ kind: x.target.kind, name: x.target.name }))].map((x) => JSON.stringify(x)))].map((x) => JSON.parse(x) as { build?: boolean; page?: string; kind?: string; name?: string });
        const listed = pages.flatMap((w) => localAt(w, me).map((x) => x.key));
        for (const k of listed) { const by = (store.recordOf(k)?.value as { by?: string }).by; expect(!by || by === me, `${at}: ${me} is listed ${k}`).toBe(true); }
        const theirs = [...want.keys()].filter((w) => w.kind === 'canvas' && w.by === me);
        for (const w of theirs) expect(listed.some((k) => store.recordOf(k)?.name === w.name), `${at}: ${w.name} listed for its author`).toBe(true);
        for (const w of pages) { const ks = localAt(w, me).map((x) => x.key); expect(new Set(ks).size, `${at}: each draft once on a page`).toBe(ks.length); }
      }
    }
  });
});

describe('R13-10: a new service starts on a drawing of its own (blankCanvas)', () => {
  const svc = (c: Canvas, name: string, k: 'scratch' | 'workload') => { c.scope = name; c.nodes.push({ id: `n-${name}`, kind: 'service', name, start: k === 'scratch' ? { k } : { k, workload: `default/deployment/${name}` } } as Canvas['nodes'][number]); return c; };
  it('From scratch, then a declare start, keeps both drafts, each with its own content', () => {
    saveCanvas(svc(blankCanvas('test', 'alice@example.com'), 'payments-new-service', 'scratch'));
    saveCanvas(svc(blankCanvas('test', 'alice@example.com'), 'legacy-billing', 'workload'));
    expect(newDrafts('alice@example.com').sort()).toEqual(['legacy-billing', 'payments-new-service']);
    expect(loadCanvas('test', 'legacy-billing', 'alice@example.com').nodes.map((n) => n.name)).toEqual(['legacy-billing']);
    expect(loadCanvas('test', 'payments-new-service', 'alice@example.com').nodes.map((n) => n.name)).toEqual(['payments-new-service']);
  });
  it('a rename of the same drawing moves its draft (one record), never leaves the old one', () => {
    const c = svc(blankCanvas('test', 'alice@example.com'), 'payments-new-service', 'scratch');
    saveCanvas(c);
    c.scope = 'payments-api'; c.nodes[0].name = 'payments-api';
    saveCanvas(c);
    expect(newDrafts('alice@example.com')).toEqual(['payments-api']);
  });
  it('a draft first saved before its source was known is one record once the source is set', () => {
    const c = blankCanvas('test', 'alice@example.com');
    c.nodes.push({ id: 'n', kind: 'service', name: 'x-svc' } as Canvas['nodes'][number]);
    saveCanvas(c);
    c.scope = 'x-svc'; c.nodes[0].start = { k: 'scratch' };
    saveCanvas(c);
    expect(store.all().filter((r) => r.kind === 'canvas')).toHaveLength(1);
  });
});

describe('R13-10: your own publish is never a concurrent one (ownPublished)', () => {
  it('remembers the versions a publish of this person wrote, only those', () => {
    store.noteOwn({ kind: 'service', name: 'payments-worker' }, { ref: 'oci://reg/acme/payments-worker:1.6.0' });
    store.noteOwn({ kind: 'service', name: 'payments-worker' }, { steps: [{ name: 'payments-worker', ref: 'oci://reg/acme/payments-worker:1.7.0@sha256:ab' }, { name: 'other', ref: 'oci://reg/acme/other:9.0.0' }] });
    expect(store.ownPublished({ kind: 'service', name: 'payments-worker' }, '1.6.0')).toBe(true);
    expect(store.ownPublished({ kind: 'service', name: 'payments-worker' }, 'v1.7.0')).toBe(true);
    expect(store.ownPublished({ kind: 'service', name: 'payments-worker' }, '1.8.0')).toBe(false);
    expect(store.ownPublished({ kind: 'service', name: 'other' }, '9.0.0')).toBe(false);
  });
});
