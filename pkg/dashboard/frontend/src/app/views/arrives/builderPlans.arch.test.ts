import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// r17 C1: the builder's panel read the prerequisites from Review's plan only, so right after a certificate went on the
// database it said nothing of the workload change until Review was pressed, while the plan the builder runs as the person
// edits (probe) already held it. One rule picks the plan every answer reads: plansNow, Review's once it ran, else probe's.
const src = readFileSync(join(__dirname, 'ServiceBuilder.svelte'), 'utf8');
describe('the builder reads every plan answer from one plan (plansNow)', () => {
  it('chooses Review\'s plan or the edit-time plan in one place', () => {
    expect(src.match(/flow\.plans\.length \? flow\.plans : probe\.plans/g) ?? [], 'the choice is made once').toHaveLength(1);
    expect(src).toMatch(/const plansNow = \$derived\.by\(\(\) => \(flow\.plans\.length \? flow\.plans : probe\.plans\)\)/);
  });
  it('takes the prerequisites, notes and resolves a panel shows from it, never from Review\'s plan alone', () => {
    expect(src).toMatch(/const planned = \$derived\(plansNow\./);
    expect(src, 'no answer is read off flow.plans by flatMap: it would wait for Review').not.toMatch(/flow\.plans\.flatMap\(/);
  });
});
