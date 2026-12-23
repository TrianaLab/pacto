// Round 3 W04 (RC05), the class detector: a disabled control names what is missing next to it (kit/Act.svelte), never only
// in a hover title; and every form the round named reads one validation result (kit/validation.ts) for its message, its
// actions and its Review. The allowlist only shrinks: a file leaves it once its hover-only reasons are gone.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));
// files other lanes own that still say a reason only on hover; never add to it
const HOVER_ALLOW = new Set(['kit/ActionConfirm.svelte', 'views/arrives/AvailEdit.svelte', 'views/arrives/CfView.svelte', 'views/arrives/ImplEdit.svelte', 'views/arrives/ServiceBuilder.svelte']);

it('W04: no button says why it is disabled only in a hover title', () => {
  const hover = /<button[^>]*disabled=\{[^}]+\}[^>]*title=\{[^>]*>/;
  const bad = files.filter((f) => hover.test(f.src) && !HOVER_ALLOW.has(f.rel)).map((f) => f.rel);
  expect(bad, 'use kit/Act.svelte with why: the reason stands beside the control').toEqual([]);
  for (const a of HOVER_ALLOW) expect(hover.test(files.find((f) => f.rel === a)?.src ?? ''), `${a} is clean now: take it off the allowlist`).toBe(true);
});

it('W04: the forms the round named read one validation result', () => {
  const FORMS = ['views/ops/ViewAddCluster.svelte', 'views/ops/ViewConnect.svelte', 'views/arrives/ExceptionForm.svelte', 'views/delivery/EnvCreate.svelte', 'kit/EntityPick.svelte'];
  for (const rel of FORMS) expect(files.find((f) => f.rel === rel)!.src, rel).toMatch(/from '(\.\.\/)*(kit\/|\.\/)validation\.ts'/);
});
