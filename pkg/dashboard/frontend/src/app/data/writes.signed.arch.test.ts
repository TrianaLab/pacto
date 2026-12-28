// R17-12 (RC101): every write, an approval included, runs the way its registry entry says (data/flows/ops.ts via), and no
// write that signs a record bypasses the one Review and publish. The cluster approval was registered as a confirm but sent
// from its own modal with no Undo window, no Review and no fresh sign-in, while it "signs a record as you". This reads every
// module that sends a registered operation (send('<op>' / write('<op>')) and holds each send to its via:
//   changeflow  a write that signs (any verb but edit: a draft asked of the owning team signs nothing, the team that
//               reviews it publishes it through its own Review and publish) is sent by a module that asks the fresh sign-in
//               itself (freshSignIn, publishSigned), or whose every importer does (a helper of one Review and publish), or
//               that sends it only after its own Review and publish published (it renders <ChangeFlow> and reads the flow's
//               published result: the placements a confirmed platform map drops)
//   confirm     the module sends it inside the confirm's 10 s Undo window (windowed), or asks the fresh sign-in first
//   stage       the module sends it inside a Stage dialog's Undo window (windowed), or asks the fresh sign-in first
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative, dirname, resolve } from 'node:path';
import { OPS } from './flows/ops.ts';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !/\.(test|typetest)\.ts$/.test(f) ? [p] : []; });
const SRC = new Map(walk(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const));
const FRESH = /\b(freshSignIn|publishSigned)\b/;
const AFTER_PUBLISH = (s: string) => /<ChangeFlow\b/.test(s) && /\.published\b/.test(s);
const importers = (f: string) => [...SRC].filter(([g, s]) => [...s.matchAll(/from '(\.[^']+)'|import\('(\.[^']+)'\)/g)].some((m) => relative(APP, resolve(join(APP, dirname(g)), m[1] ?? m[2])) === f)).map(([g]) => g);

it('every write runs through the way its registry entry names, the fresh sign-in for every signed publish', () => {
  const bad: string[] = [];
  let sends = 0;
  for (const [f, s] of SRC) for (const m of s.matchAll(/\b(?:send|write)\('([a-zA-Z]+)'/g)) {
    const op = (OPS as Record<string, { via: string; verb: string }>)[m[1]];
    if (!op) continue;
    sends++;
    if (op.via === 'changeflow') {
      if (op.verb === 'edit') continue;
      const ok = FRESH.test(s) || AFTER_PUBLISH(s) || (importers(f).length > 0 && importers(f).every((g) => FRESH.test(SRC.get(g)!)));
      if (!ok) bad.push(`${f}: sends ${m[1]} (a Review and publish) without the fresh sign-in`);
    } else if (!/\bwindowed\(/.test(s) && !FRESH.test(s)) bad.push(`${f}: sends ${m[1]} (${op.via}) with neither its Undo window nor the fresh sign-in`);
  }
  expect(sends).toBeGreaterThan(10);
  expect(bad).toEqual([]);
});
