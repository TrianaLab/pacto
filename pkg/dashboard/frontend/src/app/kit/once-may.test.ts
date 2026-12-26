// The class (journey UC-OFFER-REQUEST: Request a database added nothing): an address intent consumed once (?add=, an
// effect guarded by once.has and marked with once.add) refused on the permission while it was still loading, so the
// intent was dropped with "Pacto is still reading who may act on it". Every such effect that refuses on a permission
// (!can) waits for it in its guard (drawMay.loading or any .loading), so a loading answer is busy, never a refusal.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') ? [p] : []; });

it('a once-consumed address intent waits for the permission it refuses on', () => {
  const bad: string[] = []; let seen = 0;
  for (const f of walk(APP)) {
    const ls = readFileSync(f, 'utf8').split('\n');
    ls.forEach((l, i) => {
      if (!/once\.has\(/.test(l) || !/\breturn\b/.test(l)) return;
      const body = ls.slice(i, i + 12).join('\n').split(/\n\s*\}\);/)[0];
      if (!/once\.add\(/.test(body) || !/if \(!can\)|step\.k === 'refused'/.test(body)) return;
      seen++;
      // the guard waits (.loading), or the one intent rule does (addItem intentStep: a loading answer is { k: 'wait' })
      if (!/\.loading\b/.test(l) && !/if \(step\.k === 'wait'\) return;/.test(body)) bad.push(`${relative(APP, f)}:${i + 1}`);
    });
  }
  expect(seen, 'once-consumed intents that refuse on a permission').toBeGreaterThan(0);
  expect(bad, 'wait in the guard while the permission loads (.loading)').toEqual([]);
}, 60_000);
