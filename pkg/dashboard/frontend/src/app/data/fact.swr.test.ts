// R12-01 (RC85, unified audit round 12, lane facts): the facts client is stale-while-revalidate. Property, over every key
// the registry names and the permission fact: once a fact has a value, no refresh (a new snapshot from the live poll, a
// write's forget, follow()'s re-read, refreshFacts after acting) makes fact() return null or turn a known answer unknown,
// even when the refresh itself fails. Before this, every refresh emptied the store and person.may read null for one round
// trip, which the guards worded as view-only and "Pacto has not read which team owns it".
import { describe, it, expect, vi, afterEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { forget, resetCore } from './core.ts';
import { fact, factNow, factsSettled, refreshFacts, type Fact, type PageScope } from './fact.svelte.ts';
// every team: a test reads the fleet's answer (data/api/home.ts EVERY_TEAM, without the scope store)
const ALL = {} as PageScope;
// the total of a known answer, undefined otherwise (a test's probe)
const knownTotal = (f: Fact) => (f.state === 'known' ? f.total : undefined);
import { forceTick } from './live.svelte.ts';
import { REGISTRY } from './facts.registry.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); });

const tick = async () => { for (let i = 0; i < 3; i++) { await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } };
const KEYS = [...Object.keys(REGISTRY), 'person.may'];
const scopeOf = (k: string) => (k === 'person.may' ? { object: 'team-payments|publish' } : {});
const refreshes: [string, () => void][] = [['forceTick(true)', () => forceTick(true)], ['forget()', () => forget()], ['refreshFacts', () => refreshFacts('')]];

describe('facts client: stale-while-revalidate (R12-01, RC85)', () => {
  it('every registered key keeps its value through every refresh, a failing one included', async () => {
    let n = 0, fail = false;
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => {
      if (fail) throw new Error('503 the refresh failed');
      n++;
      return { facts: String(keys).split(',').map((key) => ({ key, total: 3 + (n % 2), known: true, rows: ['a', 'b', 'c'], unit: 'thing', scope: {}, asOf: '' })) } as never;
    });
    for (const k of KEYS) expect(fact(k, scopeOf(k)).state, `${k} before its first answer`).toBe('loading');
    await tick();
    for (const [name, refresh] of refreshes) for (const failing of [false, true]) {
      fail = failing;
      refresh();
      // synchronously after the refresh, and after its answer lands: never null, never unknown
      for (const k of KEYS) expect(fact(k, scopeOf(k)).state, `${k} right after ${name}${failing ? ' (failing)' : ''}`).toBe('known');
      await tick();
      for (const k of KEYS) {
        const f = fact(k, scopeOf(k));
        expect(f.state, `${k} after ${name}${failing ? ' (failing)' : ''}`).toBe('known');
        expect(f.state === 'known' && !!f.stale, `${k} is marked stale only after a failed refresh`).toBe(failing);
      }
    }
  });

  it('an awaiting reader waits for the answer of the new generation, never a stale one', async () => {
    let total = 1;
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => ({ facts: [{ key: String(keys), total, known: true, rows: [], unit: 'x', scope: {}, asOf: '' }] }) as never);
    expect(knownTotal(await factNow('todo.view', ALL))).toBe(1);
    total = 2;
    forget();
    expect(knownTotal(fact('todo.view', ALL))).toBe(1);
    expect(knownTotal(await factNow('todo.view', ALL))).toBe(2);
  });

  it('a sum and its parts are drawn from one answer: a part fresh from another read is asked again with the rest (factsSettled)', async () => {
    const asked: string[] = [];
    let total = 1;
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => { asked.push(String(keys)); return { facts: String(keys).split(',').map((key) => ({ key, total, known: true, rows: [], unit: 'x', scope: {}, asOf: '' })) } as never; });
    const parts = ['todo.decide', 'todo.view'];
    for (const k of parts) await factNow(k);
    expect(factsSettled(parts)).toBe(true);
    // a write: every answer goes stale; the badge alone reads its total again before the page comes back
    total = 2; forget();
    await factNow('todo.view', ALL);
    asked.length = 0;
    expect(factsSettled(parts), 'a total fresh beside a stale part is not settled').toBe(false);
    await tick();
    expect(asked, 'both are asked again, in one request').toEqual(['todo.decide,todo.view']);
    expect(factsSettled(parts)).toBe(true);
    expect(parts.map((k) => knownTotal(fact(k)))).toEqual([2, 2]);
  });

  it('a figure and its list\'s page are one answer: the older one is asked again when the newer lands with another total (R16)', async () => {
    // the demo's clock moves delivery.moving between the Home read and the Delivery list's page ("Moving now 3" over 6 rows)
    let total = 3;
    const asked: string[] = [];
    vi.spyOn(api, 'facts').mockImplementation(async (q) => { asked.push(`${q.keys}@${(q as { rows?: number }).rows ?? ''}`); return { facts: [{ key: String(q.keys), total, known: true, rows: [], unit: 'change', scope: {}, asOf: '' }] } as never; });
    expect(knownTotal(await factNow('delivery.moving', ALL))).toBe(3);
    total = 4;
    expect(knownTotal(await factNow('delivery.moving', { ...ALL, offset: 0, rows: 24 }))).toBe(4);
    await tick();
    expect(knownTotal(fact('delivery.moving', ALL)), 'the heading reads the list\'s moment').toBe(4);
    // one round: the heading asked again chases nothing further, even while the clock keeps moving
    total = 5; asked.length = 0;
    await tick();
    expect(asked).toEqual([]);
    // an older answer landing never asks a newer one again
    expect(knownTotal(fact('delivery.moving', { ...ALL, offset: 0, rows: 24 }))).toBe(4);
  });

  it('only resetCore empties the store', async () => {
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => ({ facts: [{ key: String(keys), total: 1, known: true, rows: [], unit: 'x', scope: {}, asOf: '' }] }) as never);
    await factNow('todo.view', ALL);
    resetCore();
    expect(fact('todo.view', ALL).state).toBe('loading');
  });
});

// R13-01 (RC85, property): the round-13 lead. Every registered key, person.may by an object reference and object.owner, through
// every refresh path (a live tick, a soft clear, refreshFacts, a failed batch re-asked key by key, the server answering
// unknown for one round, a persona switch), keeps its last known value; and the permission every guard reads (kit/acting
// canAct by an ObjRef) is never refused, unknown or loading once it first answered. Before, the owner a page computed was
// part of the key (svc?.team ?? '' while the page re-read), so every 5 s poll turned person.may into a new, unread key.
describe('no surface turns a known fact unknown, refused or zero (R13-01, RC85)', () => {
  const REF_KEYS: [string, { object: string }][] = [['person.may', { object: '@service:fee-calculator|publish' }], ['object.owner', { object: 'service:fee-calculator' }], ['person.may', { object: '@external:stripe|own' }]];
  it('every key and every refresh path, the server answering unknown or failing included', async () => {
    const { canAct } = await import('../kit/acting.ts');
    const { session } = await import('../../lib/session.svelte.ts');
    const prev = (globalThis as { __pactoTestMay?: unknown }).__pactoTestMay;
    (globalThis as { __pactoTestMay?: unknown }).__pactoTestMay = undefined; // the real served fact, not the unit run's port
    try {
      let mode: 'ok' | 'fail' | 'unknown' | 'batchfail' = 'ok';
      vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => {
        const ks = String(keys).split(',');
        if (mode === 'fail' || (mode === 'batchfail' && ks.length > 1)) throw new Error('422 one key refused the batch');
        return { facts: ks.map((key) => (mode === 'unknown' ? { key, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' }
          : { key, total: 1, known: true, rows: [key === 'person.may' ? 'allowed=true&ask=&who=payments&why=change' : 'payments'], unit: 'thing', scope: {}, asOf: '' })) } as never;
      });
      const all = (): [string, object][] => [...KEYS.map((k): [string, object] => [k, scopeOf(k)]), ...REF_KEYS];
      for (const [k, s] of all()) fact(k, s);
      await tick();
      const PATHS: [string, () => void][] = [...refreshes, ['persona switch', () => { session.data = { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val', groups: [] } as never; forget(); }]];
      for (const [name, refresh] of PATHS) for (const m of ['ok', 'fail', 'unknown', 'batchfail'] as const) {
        mode = m;
        refresh();
        for (let round = 0; round < 2; round++) {
          for (const [k, s] of all()) expect(fact(k, s).state, `${k} ${JSON.stringify(s)} after ${name} (${m})`).toBe('known');
          const p = canAct('service:fee-calculator', 'blockPublish');
          expect([p.may, p.why], `canAct after ${name} (${m})`).toEqual(['allowed', '']);
          await tick();
        }
      }
    } finally { (globalThis as { __pactoTestMay?: unknown }).__pactoTestMay = prev; }
  });
});
