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

// R4-36 (RC57): the control that copied confirms in place, so a copy inside a dialog (which covers the toast) still says so
import { copyText, ui } from '../ui.svelte.ts';
import { vi } from 'vitest';
// R7-16 (RC37): one confirmation per copy: the control that copied, never the toast too
it('the control that copied reads Copied for a moment and names what to a screen reader, with no second toast', async () => {
  vi.useFakeTimers();
  Object.assign(navigator, { clipboard: { writeText: async () => {} } });
  document.body.innerHTML = '<button id="c">Copy</button>';
  const b = document.getElementById('c')!; b.focus();
  const before = ui.toast;
  await copyText('pacto ci', 'Copied pacto ci');
  expect(b.hasAttribute('data-copied')).toBe(true);
  expect(ui.toast, 'no toast beside the in-place mark').toBe(before);
  expect(document.getElementById('copy-live')!.textContent).toBe('Copied pacto ci');
  vi.advanceTimersByTime(2100);
  expect(b.hasAttribute('data-copied')).toBe(false);
  vi.useRealTimers(); document.body.innerHTML = '';
});
it('the copied mark has a look', () => {
  expect(readFileSync(join(APP, 'styles/kit.css'), 'utf8')).toMatch(/\[data-copied\]::after\s*\{[^}]*Copied/);
});
it('a copy with no control to mark confirms in the toast', async () => {
  Object.assign(navigator, { clipboard: { writeText: async () => {} } });
  document.body.innerHTML = '';
  (document.activeElement as HTMLElement | null)?.blur?.();
  await copyText('pacto ci', 'Copied pacto ci again');
  expect(ui.toast).toBe('Copied pacto ci again');
});
