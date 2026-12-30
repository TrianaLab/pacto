// #706 4.1, D12: Home's watch strip is one selector over registered facts, each counted on one home (one figure, one place)
import { it, expect } from 'vitest';
import { REGISTRY, homeOf, type FactKey } from '../facts.registry.ts';
import { WATCH, WATCH_SAID, homeWatch, firstRun, FIRST_RUN } from './home.ts';
import TASKS from '../../../lib/generated/tasks.json' with { type: 'json' };

it('watches only registered facts, each with a home and words, per persona', () => {
  for (const p of Object.keys(WATCH) as (keyof typeof WATCH)[]) {
    for (const k of homeWatch(p)) {
      expect(k in REGISTRY, `${p}: ${k} is no registered fact`).toBe(true);
      expect(homeOf(k as FactKey), `${p}: ${k} has no home`).toMatch(/^#\//);
      expect(WATCH_SAID[k], `${p}: ${k} has no words`).toBeTruthy();
    }
  }
  expect(homeWatch('platform')).toContain('drafts.review');
  expect(homeWatch('team')).toEqual(expect.arrayContaining(['services.error', 'services.warning']));
});

it('reads a first run off the declared services: at most two, unknown while unread', () => {
  expect([firstRun({ state: 'known', total: 0 }), firstRun({ state: 'known', total: 2 }), firstRun({ state: 'known', total: 3 }), firstRun({ state: 'loading' })]).toEqual([true, true, false, null]);
});

it("lists Home's first-run steps from the task registry rows marked home: first-run, in its order", () => {
  expect(FIRST_RUN.map((s) => s.name)).toEqual((TASKS as { name: string; home?: string }[]).filter((t) => t.home === 'first-run').map((t) => t.name));
  expect(FIRST_RUN.map((s) => s.name)).toEqual(['Create a service', 'Add Pacto to CI', 'Invite a teammate', 'Set a spending budget']);
});
