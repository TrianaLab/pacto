// R12-02 (RC12, unified audit round 12, lane facts): property, over every part of the to-do rail (decide, fix, review) and
// every state of its served fact: "Nothing to …" is drawn only from a fact known at 0. A fact still loading reads as
// reading, an unknown one says so, and a known total whose rows a selection filtered out names the total; the heading is
// that same fact's total, never a forced 0. Before this, a loading or lens-filtered list read "✓ Nothing to do" under a
// non-zero figure (To decide 15 over "Nothing to decide").
import { servedAll } from '../../test-served.ts';
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount } from 'svelte';
import TodoRail from './TodoRail.svelte';
import { attentionOf, type AttInput } from '../data/attention.svelte.ts';
import { api } from '../../lib/api.ts';
import { resetCore } from '../data/core.ts';
import { settle } from '../data/facts.testkit.ts';

afterEach(() => { vi.restoreAllMocks(); resetCore(); document.body.innerHTML = ''; });
const input: AttInput = servedAll({ agent: false, label: 'the payments team', findings: [], waits: [], decisions: [], drafts: [], ciGap: null });
const PARTS = [['todo.decide', 'decide'], ['todo.fix', 'fix'], ['todo.review', 'review']] as const;
type State = 'loading' | 'unknown' | 'zero' | 'elsewhere';
const STATES: State[] = ['loading', 'unknown', 'zero', 'elsewhere'];

describe('to-do rail: an empty part reads its served fact (R12-02)', () => {
  for (const state of STATES) it(`every part, its fact ${state}`, async () => {
    vi.spyOn(api, 'facts').mockImplementation(({ keys }) => state === 'loading' ? new Promise(() => {}) : Promise.resolve({ facts: String(keys).split(',').map((key) => ({ key, unit: 'thing', scope: {}, asOf: '', rows: [], ...(state === 'unknown' ? { known: false, total: 0 } : state === 'zero' ? { known: true, total: 0 } : { known: true, total: 4 }) })) }) as never);
    // elsewhere: four wait in scope, and the node picked on the map holds none of them
    const app = mount(TodoRail, { target: document.body, props: { model: attentionOf(input), ...(state === 'elsewhere' ? { near: new Set(['other']) } : {}) } });
    await settle();
    for (const [, verb] of PARTS) {
      const calm = document.querySelector(`[data-todo-calm="${verb}"]`);
      expect(!!calm, `${verb}: "Nothing to ${verb}" only from a fact known at 0`).toBe(state === 'zero');
      expect(!!document.querySelector(`[data-todo-reading="${verb}"]`), `${verb} reads while loading`).toBe(state === 'loading');
      expect(!!document.querySelector(`[data-todo-unknown="${verb}"]`), `${verb} unknown`).toBe(state === 'unknown');
      if (state === 'elsewhere') expect(document.querySelector(`[data-todo-filtered="${verb}"]`)?.textContent).toMatch(/^4 things?( you can fix)? wait/);
    }
    unmount(app);
  });
});

// R18-04 (RC02): an entity page's problems wait for the object's owner, the served object.owner record, never the reader's
// own team: orders-service (owned by commerce) said "3 open problems wait for team payments" to Alice of payments
describe('to-do rail: the problems of an object wait for its owner (R18-04)', () => {
  it('names the owner record, never the reader\'s team', async () => {
    const totals: Record<string, [number, string[]]> = { 'problems.open': [3, []], 'todo.fix': [0, []], 'todo.decide': [0, []], 'todo.review': [0, []], 'todo.view': [0, []], 'object.owner': [1, ['commerce']] };
    vi.spyOn(api, 'facts').mockImplementation(({ keys }) => Promise.resolve({ facts: String(keys).split(',').map((key) => ({ key, unit: 'thing', scope: {}, asOf: '', known: true, total: totals[key]?.[0] ?? 0, rows: totals[key]?.[1] ?? [] })) }) as never);
    const app = mount(TodoRail, { target: document.body, props: { model: attentionOf(input), of: { name: 'orders-service in prod', scope: { service: 'orders-service', env: 'prod' }, keep: () => true } } });
    await settle();
    const said = document.body.textContent ?? '';
    expect(said).toMatch(/wait for team commerce/);
    expect(said).not.toMatch(/the payments team, who/);
    unmount(app);
  });
});
