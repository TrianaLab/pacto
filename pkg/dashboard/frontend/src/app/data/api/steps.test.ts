// delivery.spec UC-PROMOTE (copy-lint camel-case): a decision page drew a gate's reason as the server wrote it, "declared
// readiness 100 meets minScore 80". Every row checksOf makes says its keys in words, whichever surface draws it.
import { it, expect } from 'vitest';
import { checksOf } from './steps.ts';
import type { StepEvaluation } from '../../../lib/api.ts';

it('a gate reason reads its keys in words in every row a step draws', () => {
  const s = { environment: 'prod', gates: [{ in: true, type: 'readiness', name: '', result: 'passed', reason: "declared readiness 100 meets the gate's minScore 80" }] } as unknown as StepEvaluation;
  const [c] = checksOf(s);
  expect(c.why).toBe("declared readiness 100 meets the gate's min score 80");
  expect(c.text).toMatch(/: declared readiness 100 meets the gate's min score 80$/);
  expect(`${c.text} ${c.why}`).not.toMatch(/\b[a-z]+[A-Z]\w*/);
});
