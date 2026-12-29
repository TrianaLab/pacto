// A field check answers after its debounce (CHECK_MS) and the plan's turn, never after a guessed time: CfView.adapter.test.ts
// waited a fixed 260 ms for a 250 ms debounce and failed on a loaded runner. Every test of a form with a field check waits
// on the checks' own count (fieldCheck.testkit.ts checksIdle), or advances fake timers; none sleeps a real 200 ms or more.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.test\.ts$/.test(p) ? [p] : []; });
const checksFields = (src: string) => /CHECK_MS|field-check|field check|FieldCheck|checksIdle/i.test(src);
// a real sleep long enough to stand for a field check's answer
export const guessedWaits = (src: string) => src.split('\n').filter((l) => /setTimeout\(\s*\w+\s*,\s*([2-9]\d\d|\d{4,})\s*\)/.test(l) && !/advanceTimers/.test(l));

it('the rule itself: a guessed sleep fails, the checks\' own count passes', () => {
  expect(guessedWaits('await new Promise((r) => setTimeout(r, 260));')).toHaveLength(1);
  expect(guessedWaits('await checksIdle();')).toEqual([]);
  expect(guessedWaits('await new Promise((r) => setTimeout(r, 0));')).toEqual([]);
});

it('every test of a form with a field check waits on checksIdle, never a guessed time', () => {
  const files = walk(SRC).filter((f) => !f.endsWith('.arch.test.ts') && checksFields(readFileSync(f, 'utf8')));
  expect(files.length).toBeGreaterThan(10);
  const bad = files.flatMap((f) => guessedWaits(readFileSync(f, 'utf8')).map((l) => `${relative(SRC, f)}: ${l.trim().slice(0, 120)}`));
  expect(bad, 'await checksIdle() from kit/fieldCheck.testkit.ts').toEqual([]);
}, 60_000);
