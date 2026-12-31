// R14-18 (RC64, class detector): a date or a time is picked in a native date field (type="date" or "datetime-local"),
// never a free-text box with a YYYY-MM-DD placeholder the person must type (the exception, the temporary environment and
// the History window each took a typed date).
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { openTags } from '../../arch.testkit.ts';

const SRC = join(__dirname, '..', '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });

describe('dates are picked in native date fields (R14-18)', () => {
  it('no input asks for a date typed against a format placeholder', () => {
    const bad = files(SRC).flatMap((p) => openTags(readFileSync(p, 'utf8'), 'input').filter((t) => /placeholder="YYYY-MM-DD/.test(t)).map((t) => `${relative(SRC, p)}: ${t.slice(0, 80)}`));
    expect(bad, 'use <input type="date"> (or datetime-local) with min and max').toEqual([]);
  }, 30_000);
});
