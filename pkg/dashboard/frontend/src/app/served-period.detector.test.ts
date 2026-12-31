// cold test W8 ("a draft they review.."): a served message carries its own closing period, so no template adds one after
// it; a page that needs one sentence reads it through kit/words.ts sentenced, which closes it once.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname);
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });

it('no template closes a served message with a period of its own', () => {
  const bad = files(SRC).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/\{[^{}]*(?:notPublishable|\.message|\.why|\.detail)\)?\}\.(?=[\s<"])/g)].map((m) => `${relative(SRC, f)}: ${m[0]}`));
  expect(bad).toEqual([]);
});
