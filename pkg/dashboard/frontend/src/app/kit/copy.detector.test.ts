// W40 (unified audit round 3, RC57): every copy control confirms what it copied. The class detector: no file writes to the
// clipboard but ui.svelte.ts, every copyText names what it copied (only a prompt keeps the default 'Prompt copied'), and
// the one other clipboard caller (prereq.ts askTeam) says so in its toast. Share a catalog lists every catalog the
// installation reads, the starter catalog under the name other pages use.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { shareable, catalogLabel } from '../data/api/settings.ts';
import { STARTER_CATALOG, STARTER_LABEL } from '../data/api/arrives.ts';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(svelte|ts)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(dir, e.name)] : []));
const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));

it('every copy names what it copied', () => {
  expect(files.filter((f) => /clipboard\.writeText/.test(f.src) && f.rel !== 'ui.svelte.ts').map((f) => f.rel), 'copy through copyText').toEqual([]);
  const silent = files.flatMap((f) => [...f.src.matchAll(/copyText\(([^()]*(?:\([^()]*\))*[^()]*)\)/g)].filter((m) => !/,\s*[`'"]/.test(m[1]) && !/prompt|\.text\b|\btext\b/i.test(m[1])).map((m) => `${f.rel}: ${m[0]}`));
  expect(silent, 'pass copyText the words of what was copied').toEqual([]);
  expect(files.filter((f) => /copyRaw\(/.test(f.src) && !/ui\.svelte\.ts$/.test(f.rel)).every((f) => /toast\(`\$\{ok \? '[A-Z][a-z]+ copied'/.test(f.src))).toBe(true);
});

it('Share a catalog lists the starter catalog under the name other pages use, beside the imported ones', () => {
  const docs = shareable([{ name: 'acme-platform', ref: 'r/acme:1', identity: 'i', issuer: 's' }], '5.0.0');
  expect(docs.map((d) => catalogLabel(d.name))).toEqual(['acme-platform', STARTER_LABEL]);
  expect(docs.find((d) => d.name === STARTER_CATALOG)!.ref).toMatch(/:5\.0\.0$/);
});
