// Every refusal the catalog holds reads in the UI as one cause and a next step a person takes here (W28, RC18 RC22):
// never its code, never the catalog's CLI next step in the sentence, never a generic "try again" with no target. This
// walks docs/refusal-reference.md (cmd/gendocs writes it from pkg/refusal), so a new code is checked as it lands.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { refusalSaid, refusalLine } from './refusal.ts';

const doc = readFileSync(join(__dirname, '..', '..', '..', '..', '..', '..', 'docs', 'refusal-reference.md'), 'utf8');
const rows = [...doc.matchAll(/^\| `([A-Za-z0-9_]+)` \| ([^|]+) \| ([^|]+) \|/gm)].map((m) => ({ code: m[1], meaning: m[2].trim(), next: m[3].replace(/`/g, '').trim() }));

describe('every catalog refusal reads in words with a UI next step', () => {
  it('reads the catalog', () => expect(rows.length).toBeGreaterThan(100));
  it.each(rows)('$code', ({ code, meaning, next }) => {
    const cli = next.startsWith('pacto ') ? next : undefined;
    const s = refusalSaid({ code, message: meaning, cli, path: 'values.size' });
    const line = refusalLine({ code, message: meaning, cli });
    for (const t of [s.cause, s.next.text, line]) {
      expect(t, 'no code in the words').not.toContain(code.length > 6 ? code : '\u0000');
      expect(t, 'no command in the words').not.toMatch(/(?<![\w/-])pacto (?:block|cluster|ci|fleet|mcp|publish|delivery|migrate)\b/);
    }
    expect(s.next.text.length, 'a next step').toBeGreaterThan(5);
    expect(s.next.text).not.toMatch(/^Correct it and try again|^Try again\.?$/);
  });
});
