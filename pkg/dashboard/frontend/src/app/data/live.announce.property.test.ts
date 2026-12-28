// R14-20 (RC34, unified audit round 14, lane facts): property. N refreshes with nobody acting leave every figure where it
// is; when a refresh does move the reader's own To do (a move nobody on the page made), the move is said once, in a
// toast, and a move within the window of the reader's own write is never said as somebody else's.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { resetCore } from './core.ts';
import { EVERY_TEAM, fact, onMoved, refreshFacts } from './fact.svelte.ts';
import { announceMoved, markOwn, OWN_MS } from './live.svelte.ts';
import { scope } from '../kit/scope.ts';
import { ui } from '../ui.svelte.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); scope.mine = []; });
const tick = async () => { for (let i = 0; i < 3; i++) { await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } };

describe('the To do moves only with an announced event (R14-20)', () => {
  it('N refreshes of the same answer move nothing and say nothing', async () => {
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => ({ facts: String(keys).split(',').map((key) => ({ key, total: 18, known: true, rows: [], unit: 'to-do', scope: {}, asOf: '' })) }) as never);
    const moved: number[] = [];
    const off = onMoved((_k, _s, _w, n) => moved.push(n));
    const sc = { team: 'team:payments' };
    fact('todo.view', sc); await tick();
    for (let i = 0; i < 8; i++) { refreshFacts('todo.'); expect(((f) => (f.state === 'known' ? f.total : undefined))(fact('todo.view', sc))).toBe(18); await tick(); }
    expect(moved).toEqual([]);
    off();
  });
  it('a switch of person is no move: the new person\'s To do replacing the last one\'s says nothing (R16)', async () => {
    let total = 19;
    vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => ({ facts: String(keys).split(',').map((key) => ({ key, total, known: true, rows: [], unit: 'to-do', scope: {}, asOf: '' })) }) as never);
    const moved: number[] = [];
    const off = onMoved((_k, _s, _w, n) => moved.push(n));
    fact('todo.view', EVERY_TEAM); await tick();
    total = 0; dispatchEvent(new Event('pacto:identity')); refreshFacts('todo.'); fact('todo.view', EVERY_TEAM); await tick();
    expect(moved, 'Val\'s 0 replacing Alice\'s 19').toEqual([]);
    total = 1; refreshFacts('todo.'); fact('todo.view', EVERY_TEAM); await tick();
    expect(moved, 'a later move of the same person is still said').toEqual([1]);
    off();
  });
  it('a move of the reader\'s own To do is said once; one inside their own write\'s window is not', async () => {
    scope.mine = [{ label: 'payments', key: 'team:payments' }];
    const at = Date.now() + 10 * OWN_MS;
    expect(announceMoved('todo.view', { team: 'team:payments' }, 18, 19, at)).toMatch(/1 new thing to do: Pacto read a change nobody on this page made\. Your to-do is 19 now\./);
    expect(ui.toast).toMatch(/Your to-do is 19 now/);
    expect(announceMoved('todo.view', { team: 'team:media' }, 3, 4, at), 'another scope than the badge').toBe('');
    expect(announceMoved('todo.decide', { team: 'team:payments' }, 3, 4, at), 'a part, said by its sum').toBe('');
    markOwn(at);
    expect(announceMoved('todo.view', { team: 'team:payments' }, 19, 18, at + 1000), 'the reader\'s own write').toBe('');
  });
});
