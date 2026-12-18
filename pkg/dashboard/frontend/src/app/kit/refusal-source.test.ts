import { describe, expect, it } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';

// Flow audit B6: a refusal reads in words through kit/Refusal.svelte and keeps its code on data-code, never as text.
// This walks every view and fails on a code printed in a mono span. ponytail: a source scan, the lexicon e2e covers
// what renders. The builder's own file is listed until #671 moves it to the kit (a list that only shrinks).
const ROOT = path.resolve(__dirname, '..');
// ViewChanges keeps a limitation's code behind its Details fold, after the cause in words (cold test minor 5)
const ALLOWED: Record<string, number> = { 'views/arrives/ServiceBuilder.svelte': 2, 'views/changes/ViewChanges.svelte': 1 };
const CODE_AS_TEXT = /<(?:b|span|code) class="mono">\{[\w.?]*(?:\.code|\[0\])\}<\/(?:b|span|code)>/g;
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = path.join(d, f); return statSync(p).isDirectory() ? walk(p) : p.endsWith('.svelte') ? [p] : []; });

describe('refusal codes never render as text (flow audit B6)', () => {
  it('prints no refusal code in a mono span outside the listed files', () => {
    const found: Record<string, number> = {};
    for (const f of walk(ROOT)) { const n = (readFileSync(f, 'utf8').match(CODE_AS_TEXT) ?? []).length; if (n) found[path.relative(ROOT, f)] = n; }
    expect(found).toEqual(ALLOWED);
  }, 30000); // a source walk is slow on a loaded runner
});
