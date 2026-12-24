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
  const FORMS = ['views/ops/ViewAddCluster.svelte', 'views/ops/ViewConnect.svelte', 'views/arrives/ExceptionForm.svelte', 'views/delivery/EnvCreate.svelte', 'kit/EntityPick.svelte', 'views/arrives/CfOther.svelte'];
  for (const rel of FORMS) expect(files.find((f) => f.rel === rel)!.src, rel).toMatch(/from '(\.\.\/)*(kit\/|\.\/)validation\.ts'/);
});

// R5-12 (RC05), the live-input class: an action that carries what a form holds is rebuilt from the value as it is typed.
// The behaviour is asserted per form (ViewConnect.test.ts R5-12: Continue and the stepper carry the typed endpoint, for
// Argo CD and Cloud inventory; ViewAddCluster.svelte.test.ts R5-12: an invalid name draws no command; CfOther.svelte.test.ts
// R5-12: checks and Continue read one result; ExceptionForm: Expires is a native date field). This guard keeps the
// mechanism: a form that keeps typed values apart from the address (a live map) builds every link it draws from them.
it('R5-12: a form that keeps live values builds its links from them, never from the address alone', () => {
  for (const f of files.filter((x) => /let live = \$state</.test(x.src))) {
    const wq = f.src.match(/const wq = \$derived\.by\(\(\) => \{[^\n]*\}\);/)?.[0] ?? '';
    expect(wq, `${f.rel}: wq reads live`).toMatch(/live/);
  }
  const ex = files.find((x) => x.rel === 'views/arrives/ExceptionForm.svelte')!.src;
  // R9-36 (RC34): Expires is typed as the dashboard writes a day, never a native field in the browser's format
  expect(ex, 'Expires reads YYYY-MM-DD').toMatch(/<input type="text" inputmode="numeric" placeholder="YYYY-MM-DD"[^>]*data-excuntil/);
  const ac = files.find((x) => x.rel === 'views/ops/ViewAddCluster.svelte')!.src;
  expect(ac, 'the install command is drawn only while the name holds').toMatch(/\{#if v\.ok\}<p class="more">Run this from your own terminal/);
});

// R11-30 (RC05), the stale-message class: a component that keeps its field messages in a $state map (shown once the person
// tried the action) prunes them from the live input through stillFailing, so a message never outlives the input it was
// about. A new form with such a map that skips it fails here.
it('R11-30: a field-message map in $state is pruned by the live input (stillFailing)', () => {
  const maps = files.filter((f) => /let (?:err|errs|errors|fieldErrs?|msgs) = \$state<Record<string, string>>\(\{\}\)/.test(f.src));
  expect(maps.length, 'the class is found').toBeGreaterThan(0);
  expect(maps.filter((f) => !/stillFailing\(/.test(f.src)).map((f) => f.rel), 'prune it with stillFailing(prev, live)').toEqual([]);
});
