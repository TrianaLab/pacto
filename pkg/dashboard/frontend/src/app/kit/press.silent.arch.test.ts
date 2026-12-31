// The did-nothing rule: a press never ends in silence. Every press shows a visible effect: it navigates, changes the
// DOM in or near the control, moves the focus, says something in a status line or toast, or is held with its reason
// (kit/Act why). At runtime the path walk (e2e-functional/path-graph.mjs "nothing happened") and the crawl (eff none)
// judge that. This test is the static half. A click or submit handler whose first statement is
// `if (…) return;` ends the press with nothing shown. Such a branch says why before it returns (say, toast, a status
// state), or the control is not drawn in that state and the guard goes.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
type N = { type?: string; [k: string]: unknown };
const each = (n: unknown, f: (n: N) => void): void => {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { n.forEach((x) => each(x, f)); return; }
  f(n as N); for (const [k, v] of Object.entries(n)) if (k !== 'parent' && k !== 'metadata') each(v, f);
};
const bareReturn = (s: N | undefined): boolean => !!s && ((s.type === 'ReturnStatement' && !s.argument) || (s.type === 'BlockStatement' && (s.body as N[]).length === 1 && bareReturn((s.body as N[])[0])));

// a control a person presses: a button, link, summary or input, an element with a widget role, or a component (kit/Act and
// the like). A container's click (the builder stage's ground click, delegated from the drawing) is no press of its own
const ROLE = /^(button|link|menuitem|menuitemradio|menuitemcheckbox|tab|option|radio|checkbox|switch)$/;
const control = (n: N): boolean => n.type === 'Component' || (n.type === 'RegularElement' && (/^(button|a|summary|input|select|form)$/.test(n.name as string)
  || ((n.attributes as N[] | undefined) ?? []).some((a) => a.type === 'Attribute' && a.name === 'role' && Array.isArray(a.value) && ROLE.test(((a.value as N[])[0]?.data as string) ?? ''))));

// the presses of one component's source whose first statement returns in silence, as file:line
export function silentPresses(src: string, rel: string): string[] {
  const ast = parse(src, { modern: true }) as unknown as { instance?: { content: unknown }; fragment: unknown };
  const fns = new Map<string, N>();
  each(ast.instance?.content, (n) => {
    if (n.type === 'FunctionDeclaration' && n.id) fns.set((n.id as { name: string }).name, n);
    const init = n.init as N | undefined;
    if (n.type === 'VariableDeclarator' && (n.id as N)?.type === 'Identifier' && /Function/.test(init?.type ?? '')) fns.set((n.id as { name: string }).name, init!);
  });
  const out: string[] = [];
  each(ast.fragment, (n) => {
    if (!control(n)) return;
    for (const a of (n.attributes as N[] | undefined) ?? []) {
      if (a.type !== 'Attribute' || !/^on(click|submit)$/.test(a.name as string)) continue;
      const v = (Array.isArray(a.value) ? a.value[0] : a.value) as N | undefined; const e = v?.expression as N | undefined; if (!e) continue;
      const fn = /Function/.test(e.type ?? '') ? e : e.type === 'Identifier' ? fns.get((e as { name: string }).name) : undefined;
      const body = fn?.body as N | undefined; if (body?.type !== 'BlockStatement') continue;
      const first = (body.body as N[])[0];
      if (first?.type === 'IfStatement' && bareReturn(first.consequent as N)) out.push(`${rel}:${src.slice(0, first.start as number).split('\n').length}`);
    }
  });
  return out;
}

it('no press handler returns in silence before it does anything', () => {
  const bad = walk(APP).flatMap((f) => silentPresses(readFileSync(f, 'utf8'), relative(APP, f).split('\\').join('/')));
  expect(bad, 'say why before the return (say, toast, a status line), or do not draw the control in that state').toEqual([]);
});

it('the scan finds a silent guard in a named, an inline and a submit handler and on a widget role, and passes one that says why and a container\'s click', () => {
  const src = `<script lang="ts">
  let x = $state(''); const say = (m: string) => m;
  function add() { if (!x) return; x = ''; }
  const ok = () => { if (!x) { say('Type it first.'); return; } x = ''; };
</script>
<button onclick={add}>Add</button><button onclick={() => { if (!x) { return; } x = 'a'; }}>Set</button><form onsubmit={(e) => { if (!x) return; e.preventDefault(); }}></form><button onclick={ok}>Ok</button>
<div onclick={() => { if (!x) return; x = ''; }}></div><span role="button" onclick={() => { if (!x) return; x = ''; }}></span>`;
  expect(silentPresses(src, 't.svelte')).toEqual(['t.svelte:3', 't.svelte:6', 't.svelte:6', 't.svelte:7']);
});
