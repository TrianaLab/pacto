// R12-01 (RC85, unified audit round 12, lane facts): the facts client is stale-while-revalidate. Property, over every key
// the registry names and the permission fact: once a fact has a value, no refresh (a new snapshot from the live poll, a
// write's forget, follow()'s re-read, refreshFacts after acting) makes fact() return null or turn a known answer unknown,
// even when the refresh itself fails. Before this, every refresh emptied the store and person.may read null for one round
// trip, which the guards worded as view-only and "Pacto has not read which team owns it".
import { describe, it, expect, vi, afterEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { forget, resetCore } from './core.ts';
import { fact, factNow, factState, factsSettled, refreshFacts } from './fact.svelte.ts';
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
    for (const k of KEYS) expect(factState(fact(k, scopeOf(k))), `${k} before its first answer`).toBe('loading');
    await tick();
    for (const [name, refresh] of refreshes) for (const failing of [false, true]) {
      fail = failing;
      refresh();
      // synchronously after the refresh, and after its answer lands: never null, never unknown
      for (const k of KEYS) expect(factState(fact(k, scopeOf(k))), `${k} right after ${name}${failing ? ' (failing)' : ''}`).toBe('known');
      await tick();
      for (const k of KEYS) {
        const f = fact(k, scopeOf(k));
        expect(factState(f), `${k} after ${name}${failing ? ' (failing)' : ''}`).toBe('known');
        expect(!!f?.stale, `${k} is marked stale only after a failed refresh`).toBe(failing);
      }
    }
  });

  it('an awaiting reader waits for the answer of the new generation, never a stale one', async () => {
    let total = 1;
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => ({ facts: [{ key: String(keys), total, known: true, rows: [], unit: 'x', scope: {}, asOf: '' }] }) as never);
    expect((await factNow('todo.view')).total).toBe(1);
    total = 2;
    forget();
    expect(fact('todo.view')?.total).toBe(1);
    expect((await factNow('todo.view')).total).toBe(2);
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
    await factNow('todo.view');
    asked.length = 0;
    expect(factsSettled(parts), 'a total fresh beside a stale part is not settled').toBe(false);
    await tick();
    expect(asked, 'both are asked again, in one request').toEqual(['todo.decide,todo.view']);
    expect(factsSettled(parts)).toBe(true);
    expect(parts.map((k) => fact(k)?.total)).toEqual([2, 2]);
  });

  it('only resetCore empties the store', async () => {
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => ({ facts: [{ key: String(keys), total: 1, known: true, rows: [], unit: 'x', scope: {}, asOf: '' }] }) as never);
    await factNow('todo.view');
    resetCore();
    expect(fact('todo.view')).toBeNull();
  });
});
