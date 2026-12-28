// Round 3 W04 (RC05), the class detector: a disabled control names what is missing next to it (kit/Act.svelte), never only
// in a hover title; and every form the round named reads one validation result (kit/validation.ts) for its message, its
// actions and its Review. Every file is checked: there is no allowlist.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));

it('W04: no button says why it is disabled only in a hover title', () => {
  const hover = /<button[^>]*disabled=\{[^}]+\}[^>]*title=\{[^>]*>/;
  const bad = files.filter((f) => hover.test(f.src)).map((f) => f.rel);
  expect(bad, 'use kit/Act.svelte with why: the reason stands beside the control').toEqual([]);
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
  // R14-18 (RC64, supersedes R9-36): Expires is a native date field bounded to the days an exception may last, as the server
  // serves them (R15-forms: GET /api/field-rules exceptionDays)
  expect(ex, 'Expires is a native date field').toMatch(/<input type="date" min=\{day\(1\)\} max=\{RULES \? day\(RULES\.exceptionDays\) : undefined\}[^>]*data-excuntil/);
  const ac = files.find((x) => x.rel === 'views/ops/ViewAddCluster.svelte')!.src;
  expect(ac, 'the install command is drawn only while the name holds').toMatch(/\{#if v\.ok\}<p class="more">\{joinNo \? 'A person on team platform runs this from their terminal' : 'Run this from your own terminal'\}/);
});
