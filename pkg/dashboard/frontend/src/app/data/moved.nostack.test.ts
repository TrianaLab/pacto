// R16-12 (RC23): a move the host made (a promoter's step, the poll's new snapshot, a follow pass) never asks a read again
// while that read is still being answered. The browser demo's engine answers one read at a time; at x1000 a Metrics read
// outlasted the promoter's steps, every step asked every read again behind itself and the engine never caught up. A move
// re-reads what has answered; the reader's own write (forget) still re-reads everything.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { cached, forget, forgetMoved, resetCore, setSnapshot } from './core.ts';
import { fact, EVERY_TEAM } from './fact.svelte.ts';
import { forceTick } from './live.svelte.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); });
const tick = async () => { for (let i = 0; i < 3; i++) { await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } };

describe('a host move never stacks a read on itself (R16-12)', () => {
  it('keeps a cached read still being answered, and asks again what has answered', async () => {
    let answer!: (v: number) => void;
    const ask = vi.fn(() => new Promise<number>((ok) => { answer = ok; }));
    const first = cached('k', ask);
    for (const move of [forgetMoved, () => forceTick(true, false, true), () => { setSnapshot('s1'); setSnapshot('s2'); }]) {
      move();
      expect(cached('k', ask)).toBe(first);
    }
    expect(ask).toHaveBeenCalledTimes(1);
    answer(1);
    await first;
    forgetMoved();
    void cached('k', ask);
    expect(ask).toHaveBeenCalledTimes(2);
  });

  it("re-reads everything after the reader's own write, a read being answered included", () => {
    const ask = vi.fn(() => new Promise<number>(() => {}));
    void cached('k', ask);
    forget();
    void cached('k', ask);
    expect(ask).toHaveBeenCalledTimes(2);
  });

  it('keeps a fact still being asked through a move, and lands its answer', async () => {
    let answer!: () => void;
    const calls = vi.spyOn(api, 'facts').mockImplementation(({ keys }) => new Promise((ok) => {
      answer = () => ok({ facts: [{ key: String(keys), total: 2, known: true, rows: [], unit: 'x', scope: {}, asOf: '' }] } as never);
    }));
    expect(fact('metric.promotions', EVERY_TEAM).state).toBe('loading');
    await tick();
    forceTick(true, false, true);
    expect(fact('metric.promotions', EVERY_TEAM).state).toBe('loading');
    await tick();
    expect(calls).toHaveBeenCalledTimes(1);
    answer();
    await tick();
    const f = fact('metric.promotions', EVERY_TEAM);
    expect(f.state === 'known' && f.total).toBe(2);
  });
});
