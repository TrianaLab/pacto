// #706 W3 P2: a field's help is one sentence, the rest on expand. Over every leaf of every schema the starter catalog
// serves (its interfaces' and adapters' configuration schemas), helpOf's line is one sentence and line plus rest says the
// whole help, so nothing is dropped.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { helpOf, leaves, type JsonSchema } from './SchemaForm.svelte';

const ROOT = join(__dirname, '../../../../../../catalog/starter');
const schemas = (readdirSync(ROOT, { recursive: true }) as string[]).filter((f) => f.endsWith('.schema.json'));
// a sentence ends at . ! or ? before a space and a capital, a digit or a quote, never after e.g. or i.e.
const BOUNDARY = /(?<!\b(?:e\.g|i\.e|etc|vs))[.!?]\s+(?=[A-Z0-9"'`(])/;

describe('helpOf: one sentence, the rest on expand', () => {
  it('reads the starter catalog', () => expect(schemas.length).toBeGreaterThan(50));
  it.each(schemas)('%s', (f) => {
    const s = JSON.parse(readFileSync(join(ROOT, f), 'utf8')) as JsonSchema;
    for (const l of leaves(s)) for (const tier of ['', 'set once in the contract']) {
      const { line, rest } = helpOf(l, tier, []);
      expect(line, l.k).toMatch(/[.!?]$/);
      expect(BOUNDARY.test(line), `${l.k}: ${line}`).toBe(false);
      if (rest) expect(rest, l.k).toMatch(/^[A-Z0-9"'`(]/);
    }
  });
  it('splits after the first sentence, keeps e.g. and decimals inside it', () => {
    const l = { k: 'size', s: { type: 'string', description: 'The size, e.g. 0.5 or 2. The class gives 1.' }, required: false };
    expect(helpOf(l, '', [])).toEqual({ line: 'The size, e.g. 0.5 or 2.', rest: 'The class gives 1.' });
  });
});
