
// R5-22 (RC22) / R5-31 (RC63): a decision's facts never hold a raw code; why you may not decide is said once, in words
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
it('no decision fact carries the refusal code (R5-22)', () => {
  expect(readFileSync(`${process.cwd()}/src/app/data/api/decision.ts`, 'utf8')).not.toMatch(/facts\.push\(\['Your decision', refusal\]\)/);
});
