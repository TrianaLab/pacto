import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

// One sentence, one place: a sentence the dashboard shows is written once (in kit/vocab.ts or the module that owns
// it) and imported wherever it is said, so a rewording reaches every page at once. This fails when the same
// sentence literal of 45 characters or more is written in two source files.
const SRC = join(process.cwd(), 'src'); // vitest runs from the frontend package root
const SENTENCE = /'([^'\n<>{}]{45,}\.)'|"([^"\n<>{}]{45,}\.)"|`([^`\n<>{}$]{45,}\.)`/g;

// Sentences still written twice, each with why. A stale entry fails as loudly as a new copy.
const ALLOWED: Record<string, string> = {
  'Stop before publishing: a person publishes the import with their own signature.': 'Build views on the open builder pull request (#671)',
  'A name is lower-case letters, digits and dashes, at most 63 characters.': 'Build views on the open builder pull request (#671)',
  'Run pacto_block_plan with the draft and fix every refusal at its field.': 'Build views on the open builder pull request (#671)',
  'Read the environments and ladders with pacto_delivery_environments.': 'Build views on the open builder pull request (#671)',
  'Plan the change with pacto_block_plan and fix every refusal code.': 'Build views on the open builder pull request (#671)',
  'Pacto could not read the interfaces: unknown, not none.': 'Build views on the open builder pull request (#671)',
  'Stop before pacto_block_publish: a person reviews.': 'Build views on the open builder pull request (#671)',
  'Fix the draft first: Pacto plans it once it is complete.': 'Build views on the open builder pull request (#671)',
  'Pacto plans the draft when you open this step.': 'Build views on the open builder pull request (#671)',
};

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = join(dir, e.name);
    if (e.isDirectory()) return e.name === 'generated' || e.name === 'testdata' ? [] : sources(p);
    return /\.(ts|svelte)$/.test(e.name) && !/\.(test|typetest)\.ts$/.test(e.name) ? [p] : [];
  });
}

it('writes every sentence once', () => {
  const where = new Map<string, Set<string>>();
  for (const f of sources(SRC)) {
    for (const m of readFileSync(f, 'utf8').matchAll(SENTENCE)) {
      const s = m[1] ?? m[2] ?? m[3];
      if (!where.has(s)) where.set(s, new Set());
      where.get(s)!.add(relative(SRC, f));
    }
  }
  const twice = [...where].filter(([, fs]) => fs.size > 1);
  expect(twice.filter(([s]) => !(s in ALLOWED)).map(([s, fs]) => `${s} (${[...fs].join(', ')})`)).toEqual([]);
  expect(Object.keys(ALLOWED).filter((s) => !twice.some(([t]) => t === s))).toEqual([]);
}, 30_000);
