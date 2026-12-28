// RC10 (round 11): data/ is where a fact is read, never a second place it is worked out. The server's step evaluation
// (GET /api/delivery/steps) says what holds a step (StepEvaluation.next, held, frozen, paused), how many gates a change
// passes on the way in (counts.in, each gate's in) and how many teams approved (the person gate's reason). This walks
// every source under data/ (and the rest of src/app) and fails a file that works one of those out again: a hold sentence
// written from a Stage row, a regex over the promoter's reason, a set of held conditions, an after-release gate filter,
// or the approved teams counted against the owners. Each class has a seeded case below.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const code = (s: string) => s.replace(/\/\/.*$/gm, '');
export const SECOND_FORMATTER: readonly [string, RegExp][] = [
  ['a hold sentence from a Stage row (the step says it: StepEvaluation.next)', /`(?:paused|frozen)(?:: | by )[^`]*\$\{/],
  ['a regex over the promoter\'s hold reason (the step says it: StepEvaluation.next)', /\.match\(\/\^\(\[a-z0-9\]/],
  ['a set of the conditions that hold a step (the step says it: held)', /new Set\(\[\s*'paused',\s*'failed',\s*'frozen'/],
  ['an after-release gate filter (the step marks it: each gate\'s in, counts.in)', /!\w+\.after\s*\|\|/],
  ['the approved teams counted against the owners (the person gate\'s reason says it)', /approvedTeams[^\n]*\.length[^\n]*owners/],
];
const offends = (s: string) => SECOND_FORMATTER.filter(([, re]) => re.test(code(s))).map(([w]) => w);

describe('no second formatter of a step fact, data/ included (RC10)', () => {
  it('no source works out a hold, a held condition, a gate count or an approval count the server step answers', () => {
    const bad = files(APP).map((f) => [relative(APP, f), offends(readFileSync(f, 'utf8'))] as const).filter(([, w]) => w.length);
    expect(bad.map(([f, w]) => `${f}: ${w.join('; ')}`)).toEqual([]);
  });
  it('catches each class (seeded cases)', () => {
    expect(offends('const why = `paused: Pacto in ${c} has not reported`;')).toHaveLength(1);
    expect(offends('const m = t.match(/^([a-z0-9][a-z0-9.-]*-\\d+)/);')).toHaveLength(1);
    expect(offends("const HELD = new Set(['paused', 'failed', 'frozen', 'autohold']);")).toHaveLength(1);
    expect(offends('gs.filter((g) => !g.after || x.has(g.result))')).toHaveLength(1);
    expect(offends('`${(s.approvedTeams ?? []).length} of ${plan.floor.owners.length}`')).toHaveLength(1);
    expect(offends('const why = s.next;')).toHaveLength(0);
  });
});
