// An effect's later work reads no prop. A prop is its parent's getter: once the parent has moved on (the {#if} that drew
// this component no longer holds the value it narrowed), reading it throws. A callback an effect hands to then, catch,
// finally, setTimeout, setInterval, queueMicrotask or requestAnimationFrame runs after the effect, possibly after the
// component is gone, so it takes what it needs before it waits (const s = svc) and knows it is still current by its own
// cleanup (let on = true; … return () => { on = false; }), never by reading the prop again. LadderPanel's cycle check read
// its id after a plan answered, and the paths walk met "Cannot read properties of null (reading 'id')" when the + link
// left the ladder while the plan was on its way.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
type N = { type?: string; [k: string]: unknown };
// every node under n, skipping the names of a member and of an object key, which are no reads
const each = (n: unknown, f: (n: N) => void): void => {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { n.forEach((x) => each(x, f)); return; }
  const o = n as N; f(o);
  for (const [k, v] of Object.entries(o)) {
    if (k === 'parent' || k === 'metadata') continue;
    if (o.type === 'MemberExpression' && k === 'property' && !o.computed) continue;
    if (o.type === 'Property' && k === 'key' && !o.computed && !o.shorthand) continue;
    each(v, f);
  }
};
const LATER = new Set(['then', 'catch', 'finally']);
const TIMERS = new Set(['setTimeout', 'setInterval', 'queueMicrotask', 'requestAnimationFrame']);

// the props one component's later effect work reads, as file:line name
export function laterPropReads(src: string, rel: string): string[] {
  const ast = parse(src, { modern: true }) as unknown as { instance?: { content: unknown } };
  const props = new Set<string>();
  each(ast.instance?.content, (x) => {
    const init = x.init as N | undefined, id = x.id as N | undefined;
    if (x.type !== 'VariableDeclarator' || init?.type !== 'CallExpression' || (init.callee as N).name !== '$props' || id?.type !== 'ObjectPattern') return;
    for (const p of id.properties as N[]) { const v = (p.value as N)?.type === 'AssignmentPattern' ? ((p.value as N).left as N) : (p.value as N); if (v?.type === 'Identifier') props.add(v.name as string); }
  });
  const out: string[] = [];
  if (!props.size) return out;
  const line = (at: number) => src.slice(0, at).split('\n').length;
  each(ast.instance?.content, (x) => {
    const callee = x.callee as N | undefined;
    if (x.type !== 'CallExpression' || callee?.type !== 'Identifier' || !/^\$effect(\.pre)?$/.test(callee.name as string)) return;
    each(((x.arguments as N[])[0] as N)?.body, (c) => {
      const ce = c.callee as N | undefined;
      if (c.type !== 'CallExpression' || !ce) return;
      const later = (ce.type === 'MemberExpression' && LATER.has(((ce.property as N).name as string) ?? '')) || (ce.type === 'Identifier' && TIMERS.has(ce.name as string));
      if (!later) return;
      for (const a of c.arguments as N[]) if (/Function/.test(a.type ?? '')) each(a.body, (i) => { if (i.type === 'Identifier' && props.has(i.name as string)) out.push(`${rel}:${line(i.start as number)} ${i.name as string}`); });
    });
  });
  return out;
}

it('an effect\'s later work (then, a timer, a frame) reads no prop: it takes what it needs before it waits', () => {
  const bad = [...new Set(walk(APP).flatMap((f) => laterPropReads(readFileSync(f, 'utf8'), relative(APP, f))))];
  expect(bad, 'read the prop into a const before the wait, and know the answer is current by the effect\'s cleanup (let on = true … return () => { on = false; })').toEqual([]);
});

it('the rule sees a prop read after the wait, and passes one taken before it', () => {
  const hits = (script: string) => laterPropReads(`<script lang="ts">${script}</script>`, 'x.svelte').length;
  // the pre-fix cycle check of views/delivery/LadderPanel.svelte
  expect(hits("let { id, map } = $props(); $effect(() => { void plan().then((had) => edLadderPath(x, id, had)); });")).toBe(1);
  expect(hits("let { svc } = $props(); $effect(() => { const s = svc; read(s).then((r) => { if (s === svc) out = r; }); setTimeout(() => go(svc)); });")).toBe(2);
  expect(hits("let { svc } = $props(); $effect(() => { const s = svc; let on = true; read(s).then((r) => { if (on) out = r.svc; }); return () => { on = false; }; });")).toBe(0);
});
