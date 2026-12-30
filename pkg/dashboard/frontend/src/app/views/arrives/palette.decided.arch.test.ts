// One outcome per row of the Add list: what a row does is decided before the click, by what the list read to draw it, never
// by a read the click starts. A row whose click awaits a read first (placeOrRoute read whether the service was a gateway)
// does one of two things under one label, decided by how fast the read answers (path-graph 25: the copies of
// "a service new-service would call" reached two states). This test is the static half: the click handler of every Add-list
// row (data-cb-pal, data-cb-palsvc) in the Build views is synchronous: no async function, no await.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const DIR = __dirname;
type N = { type?: string; [k: string]: unknown };
const each = (n: unknown, f: (n: N) => void): void => {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { n.forEach((x) => each(x, f)); return; }
  f(n as N); for (const [k, v] of Object.entries(n)) if (k !== 'parent' && k !== 'metadata') each(v, f);
};

// the Add-list rows of one component's source whose click handler waits, as file:line
export function undecidedRows(src: string, rel: string): string[] {
  const ast = parse(src, { modern: true }) as unknown as { instance?: { content: unknown }; fragment: unknown };
  const fns = new Map<string, N>();
  each(ast.instance?.content, (n) => {
    if (n.type === 'FunctionDeclaration' && n.id) fns.set((n.id as { name: string }).name, n);
    const init = n.init as N | undefined;
    if (n.type === 'VariableDeclarator' && (n.id as N)?.type === 'Identifier' && /Function/.test(init?.type ?? '')) fns.set((n.id as { name: string }).name, init!);
  });
  // a handler waits when it is async (its effects come after an await), or when it only hands the click to a component
  // function that waits: a wrapper whose body is one call. A function that acts and then starts a read is no wait.
  const waits = (fn: N | undefined, seen = new Set<N>()): boolean => {
    if (!fn || seen.has(fn)) return false; seen.add(fn);
    if (fn.async) return true;
    let b = fn.body as N | undefined;
    if (b?.type === 'BlockStatement' && (b.body as N[]).length === 1 && (b.body as N[])[0].type === 'ExpressionStatement') b = (b.body as N[])[0].expression as N;
    const callee = b?.type === 'CallExpression' ? (b.callee as N) : undefined;
    return callee?.type === 'Identifier' && waits(fns.get((callee as { name: string }).name), seen);
  };
  const out: string[] = [];
  each(ast.fragment, (n) => {
    if (n.type !== 'RegularElement') return;
    const attrs = (n.attributes as N[] | undefined) ?? [];
    if (!attrs.some((a) => a.type === 'Attribute' && /^data-cb-pal(svc)?$/.test(a.name as string))) return;
    for (const a of attrs) {
      if (a.type !== 'Attribute' || a.name !== 'onclick') continue;
      const e = ((Array.isArray(a.value) ? a.value[0] : a.value) as N | undefined)?.expression as N | undefined; if (!e) continue;
      const fn = /Function/.test(e.type ?? '') ? e : e.type === 'Identifier' ? fns.get((e as { name: string }).name) : undefined;
      if (waits(fn)) out.push(`${rel}:${src.slice(0, n.start as number).split('\n').length}`);
    }
  });
  return out;
}

it('every Add-list row acts on what the list read to draw it: its click handler awaits nothing', () => {
  const files = readdirSync(DIR).filter((f) => f.endsWith('.svelte'));
  const bad = files.flatMap((f) => undecidedRows(readFileSync(join(DIR, f), 'utf8'), relative(DIR, join(DIR, f))));
  expect(bad, 'decide what the row does before it is drawn (hold the list until the read answers), never in the click').toEqual([]);
});

it('the scan flags a row whose click awaits a read, directly or through a function it calls, and passes a synchronous one', () => {
  const src = `<script lang="ts">
  const read = async (n: string) => n;
  async function placeOrRoute(n: string) { if (await read(n)) go(n); }
  function go(n: string) { return n; }
  const pick = (n: string) => placeOrRoute(n);
</script>
<button data-cb-palsvc="a" onclick={() => placeOrRoute('a')}>a</button>
<button data-cb-palsvc="b" onclick={() => pick('b')}>b</button>
<button data-cb-pal="c" onclick={() => go('c')}>c</button>
<button data-cb-pal="d" onclick={async () => { await read('d'); }}>d</button>`;
  expect(undecidedRows(src, 'X.svelte')).toEqual(['X.svelte:7', 'X.svelte:8', 'X.svelte:10']);
});
