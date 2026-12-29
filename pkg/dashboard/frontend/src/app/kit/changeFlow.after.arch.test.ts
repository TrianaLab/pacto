// What follows a change once it is sent is the plan's (root review 18, item 12): BlockPlan after, which the server
// decides by the permission check the publish runs (its review by the team it goes to as a draft, by a person who may
// sign, a service's delivery, or nothing more). No source under src/app builds that step itself: no next-step object
// coded review, deliver or none, and none of the server's sentences for them, so no page decides whether its change
// publishes or waits as a draft. Every non-test source is judged; nothing is left out.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const sources = (dir: string): string[] => readdirSync(dir).flatMap((n) => { const p = join(dir, n); return statSync(p).isDirectory() ? sources(p) : /\.(ts|svelte|js)$/.test(n) && !/\.(test|typetest|testkit)\./.test(n) ? [p] : []; });
const BUILT = [/\bcode:\s*'(review|deliver|none)'/, /Pacto names no step after this one/, /reviews it in their Review/, /A person who may sign accepts the draft/];

it('no source builds the step after a change: it is the plan\'s served after', () => {
  const files = sources(APP);
  expect(files.length).toBeGreaterThan(300);
  const hits = files.flatMap((f) => readFileSync(f, 'utf8').split('\n').flatMap((l, i) => BUILT.filter((re) => re.test(l)).map((re) => `${relative(APP, f)}:${i + 1}: ${re.source}`)));
  expect(hits).toEqual([]);
});
