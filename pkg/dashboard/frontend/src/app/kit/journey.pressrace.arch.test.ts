// The press-race rule: a journey never presses a control and then expects that same control disabled. A control a field
// check can hold is disabled as soon as the check answers (kit/validation.ts: every refusal but ParameterRequired holds at
// once), so a press that expects to be what disables it races the check: once the check wins, the click waits for an
// enabled button for its whole timeout (UC-BREAK-GLASS, run 52873661216). The journey asserts the hold, never a press.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const JOURNEYS = join(__dirname, '../../../e2e-functional/journeys');
const specs = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? specs(join(dir, e.name)) : e.name.endsWith('.spec.ts') ? [join(dir, e.name)] : []));

// each `await x.click()` whose next await statement expects x disabled, as file:line
export function pressRaces(src: string, rel: string): string[] {
  const out: string[] = [];
  const lines = src.split('\n');
  lines.forEach((l, i) => {
    const m = /await\s+([\w$.]+)\.click\(/.exec(l);
    if (!m) return;
    const next = lines.slice(i + 1).find((x) => /\bawait\b/.test(x) && !/^\s*\/\//.test(x)) ?? '';
    if (new RegExp(`expect\\(\\s*${m[1].replace(/[.$]/g, '\\$&')}\\b[^)]*\\)\\s*\\.toBeDisabled\\(`).test(next)) out.push(`${rel}:${i + 1}`);
  });
  return out;
}

it('no journey presses a control and then expects that same control disabled', () => {
  const bad = specs(JOURNEYS).flatMap((f) => pressRaces(readFileSync(f, 'utf8'), relative(JOURNEYS, f)));
  expect(bad).toEqual([]);
});

it('integrity: the pre-fix UC-BREAK-GLASS lines are found; a press then another control disabled is not', () => {
  expect(pressRaces(`    await go.click();\n    // a comment\n    await expect(go, 'no reason, no break-glass').toBeDisabled();`, 'd.spec.ts')).toEqual(['d.spec.ts:1']);
  expect(pressRaces(`    await go.click();\n    await expect(other).toBeDisabled();`, 'd.spec.ts')).toEqual([]);
});
