// One modal rule (kit/modal.ts): an element that tells assistive technology it is modal (aria-modal) makes the page behind
// it inert through use:modal, the one primitive. The Review and publish drawer (kit/ChangeFlow) said aria-modal while the
// page behind it stayed in the tab order, because each modal surface made (or forgot) its own background inert.
import { it, expect, afterEach } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';
import { modal } from './modal.ts';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(svelte|ts)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
type N = { type?: string; name?: string; attributes?: N[] } & Record<string, unknown>;
// the elements of a component that say aria-modal without use:modal, each by its tag
export function unheld(src: string): string[] {
  const out: string[] = [];
  const visit = (n: unknown) => {
    if (!n || typeof n !== 'object') return;
    if (Array.isArray(n)) { n.forEach(visit); return; }
    const x = n as N;
    if ((x.type === 'RegularElement' || x.type === 'SvelteElement') && x.attributes?.some((a) => a.type === 'Attribute' && a.name === 'aria-modal')
      && !x.attributes.some((a) => a.type === 'UseDirective' && a.name === 'modal')) out.push(String(x.name));
    for (const [k, v] of Object.entries(x)) if (k !== 'parent' && v && typeof v === 'object') visit(v);
  };
  visit(parse(src, { modern: true }).fragment);
  return out;
}
// aria-modal written from script (setAttribute, ariaModal): a modal surface the rule cannot see
const scripted = (src: string) => /setAttribute\(\s*['"]aria-modal|\.ariaModal\s*=/.test(src);

it('the rule itself: the drawer as it was fails, held by use:modal it passes', () => {
  expect(unheld('<div class="drawer" role="dialog" aria-modal="true" aria-label={rev}><button onclick={() => flow.reset()}>✕</button></div>')).toEqual(['div']);
  expect(unheld('<aside role={sheet ? \'dialog\' : undefined} aria-modal={sheet ? \'true\' : undefined}>x</aside>')).toEqual(['aside']);
  expect(unheld('<div class="drawer" role="dialog" aria-modal="true" use:modal aria-label={rev}>x</div>')).toEqual([]);
  expect(scripted('el.setAttribute("aria-modal", "true")')).toBe(true);
});

it('every aria-modal element is held by the one modal primitive', () => {
  const files = walk(SRC);
  const held = files.filter((f) => f.endsWith('.svelte') && /\saria-modal=/.test(readFileSync(f, 'utf8')));
  expect(held.length, 'the dialogs, drawers, palette, drill and sheet').toBeGreaterThan(6);
  const bad = [
    ...held.flatMap((f) => unheld(readFileSync(f, 'utf8')).map((t) => `${relative(SRC, f)}: <${t} aria-modal> without use:modal`)),
    ...files.filter((f) => !f.endsWith('modal.ts') && scripted(readFileSync(f, 'utf8'))).map((f) => `${relative(SRC, f)}: aria-modal set from script`),
  ];
  expect(bad, 'make the page behind inert through kit/modal.ts').toEqual([]);
});

afterEach(() => { document.body.innerHTML = ''; });
const inert = (sel: string) => (document.querySelector(sel) as HTMLElement & { inert?: boolean }).inert === true;

it('a modal makes the page behind inert, keeps its backdrop and the live layers, and the last one opened is in use', async () => {
  document.body.innerHTML = '<div id="own" data-own-app></div><div id="shell-wrap"><header id="top"></header><main><p id="row">r</p><div class="drawer-bg"></div><div class="drawer" id="d"></div></main></div>'
    + '<div id="dlg-root"></div><div role="region" aria-label="Notifications"><div id="toast" role="status"></div></div><div id="tip" role="tooltip"></div>';
  const d = modal(document.getElementById('d')!);
  for (const s of ['#top', '#row', '#dlg-root']) expect(inert(s), s).toBe(true);
  for (const s of ['#shell-wrap', 'main', '.drawer-bg', '#d', '[role=region]', '#tip', '#own']) expect(inert(s), s).toBe(false);
  // a dialog over the drawer: the drawer goes inert with the page, and closing the dialog frees it again
  const g = document.createElement('div'); document.getElementById('dlg-root')!.append(g);
  g.innerHTML = '<span role="combobox" aria-controls="dlg-lb"></span>';
  const lb = document.createElement('span'); lb.id = 'dlg-lb'; document.body.append(lb);
  const dg = modal(g);
  expect([inert('#shell-wrap'), inert('#dlg-root')]).toEqual([true, false]);
  expect(inert('#dlg-lb'), 'a popup a control in the dialog owns, on its own layer outside it (kit/post.ts), stays live').toBe(false);
  document.getElementById('dlg-lb')!.remove();
  dg.destroy();
  expect([inert('#shell-wrap'), inert('#top'), inert('#dlg-root')]).toEqual([false, true, true]);
  // a sheet modal only while open
  const s = document.createElement('aside'); document.body.append(s);
  const sh = modal(s, false);
  expect(inert('#top')).toBe(true);
  sh.update(true);
  expect(inert('#shell-wrap')).toBe(true);
  sh.update(false); d.destroy();
  for (const x of ['#shell-wrap', '#top', '#row', '#dlg-root']) expect(inert(x), x).toBe(false);
});
