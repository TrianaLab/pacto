// Rule 5 (the slow-read toast, "1 new thing to do: Pacto read a change nobody on this page made"): an answer asked before
// the one a fact already holds is an older moment landing late. It replaces nothing and moves nothing (fact.svelte.ts land's
// order guard), so the To do's mover never fires for a read already out of date.
import { it, expect, vi, afterEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { resetCore } from './core.ts';
import { fact, onMoved, refreshFacts, type PageScope } from './fact.svelte.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); });
const tick = async () => { for (let i = 0; i < 3; i++) { await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } };
const ALL = {} as PageScope;
const answer = (total: number) => ({ facts: [{ key: 'todo.view', total, known: true, rows: [], unit: 'thing', scope: {}, asOf: '' }] });

it('an older answer landing after a newer one changes nothing and announces nothing', async () => {
  const pending: ((t: number) => void)[] = [];
  vi.spyOn(api, 'facts').mockImplementation(() => new Promise((ok) => pending.push((t) => ok(answer(t) as never))));
  const moves: [number, number][] = [];
  const off = onMoved((k, _s, was, now) => { if (k === 'todo.view') moves.push([was, now]); });
  fact('todo.view', ALL); await tick();
  pending.shift()!(18); await tick();
  refreshFacts('todo.'); await tick(); // a slow read, asked first
  const slow = pending.shift()!;
  refreshFacts('todo.'); await tick(); // its refresh, asked after it
  pending.shift()!(20); await tick();
  slow(19); await tick();
  const f = fact('todo.view', ALL);
  expect(f.state === 'known' ? f.total : undefined, 'the newer answer stays').toBe(20);
  expect(moves, 'one move, from the newer answer only').toEqual([[18, 20]]);
  off();
});
