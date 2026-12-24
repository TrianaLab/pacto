// R9-39 (minor, class detector): Svelte drops the whitespace at the start of a block, so "affected.{#if x} <span>Publishing"
// renders "affected.Publishing". A space a sentence needs after a block opens is written {' '}. This fails any .svelte
// file under src that writes text, a block opener and then a bare space before words or an element.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });
const TRIMMED = /(?<=[A-Za-z0-9.,:;)}])\{(?:#if|:else if|:else)[^}]*\} (?=[A-Za-z<])/g;

describe('a space after a block opens is never dropped (R9-39)', () => {
  it('no .svelte file relies on a leading space inside a block', () => {
    const bad = files(SRC).flatMap((p) => [...readFileSync(p, 'utf8').matchAll(TRIMMED)].map((m) => `${relative(SRC, p)}: ${m[0]}`));
    expect(bad, "write the space as {' '} right after the block opens").toEqual([]);
  }, 30_000);
});
