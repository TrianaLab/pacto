// R12-29 (RC32, unified audit round 12, lane facts): detector. Delivery draws one Showing chip, and every fact about an
// environment it reads (its Stages, services, targets, the changes into it and the decisions at its gates) takes the
// page's one Showing state, so a panel's heading and rows never list every team's services under "Showing: payments".
// A new read of these keys in views/delivery without the Showing scope fails here.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const KEYS = /fact\('(delivery\.targets|delivery\.envChanges|delivery\.stages|environment\.services|environment\.stages|gate\.holdsNow)'(,\s*[^\n]{0,40})?/g;
// A read of the platform's whole says so in its code with team: '' (EnvCreate proposes a new environment from another's
// Stages, every team's, not a page's Showing)
const SCOPED = /^,\s*\{\s*(\.\.\.shownSc\(\)|team:\s*''\s*,)/;

it('every environment fact Delivery reads carries the Showing scope', () => {
  const dir = join(__dirname);
  const bad: string[] = [];
  let seen = 0;
  for (const f of readdirSync(dir).filter((x) => x.endsWith('.svelte'))) {
    const s = readFileSync(join(dir, f), 'utf8');
    for (const m of s.matchAll(KEYS)) {
      seen++;
      if (!SCOPED.test(m[2] ?? '')) bad.push(`${f}: fact('${m[1]}'${m[2] ?? ''}`);
    }
  }
  expect(seen, 'the detector sees the reads it holds').toBeGreaterThan(10);
  expect(bad).toEqual([]);
});
