// Work in flight never disables a control (crawl 18, golden-path start at 390): a disabled button drops focus and the
// click that lands on it, so a person (or the crawler) pressing it while a read or plan runs loses the press. A control that
// waits for work renders through kit/Act with busy: it stays enabled, says aria-busy, keeps a single click and runs it once
// free, and drops the second click of a double click. This walks every component's template (svelte/compiler) and fails a
// raw element whose disabled names an in-flight flag, and every module that sets .disabled from one imperatively.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(d, e.name)) : [join(d, e.name)]));
const files = [...walk(join(SRC, 'app')), ...walk(join(SRC, 'lib'))].filter((f) => !/\.(test|spec|typetest)\.ts$|\.d\.ts$/.test(f));
// the words a flag for work in flight goes by
const INFLIGHT = /^(busy|pending|saving|sending|submitting|loading|reading|working|inflight|running)$|Busy$|Pending$|InFlight$/i;

type Node = { type: string; name?: string; start: number; attributes?: { type: string; name: string; value: unknown }[]; [k: string]: unknown };
const idents = (n: unknown, out: string[] = []): string[] => {
  if (!n || typeof n !== 'object') return out;
  const o = n as Record<string, unknown>;
  if (o.type === 'Identifier' && typeof o.name === 'string') out.push(o.name);
  if (o.type === 'MemberExpression' && (o.property as { type?: string; name?: string })?.type === 'Identifier' && !o.computed) out.push((o.property as { name: string }).name);
  for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'loc' && v && typeof v === 'object') idents(v, out);
  return out;
};

it('no raw control is disabled because work is in flight: it renders through kit/Act with busy', () => {
  const bad: string[] = [];
  for (const f of files) {
    const src = readFileSync(f, 'utf8'), rel = relative(SRC, f);
    if (f.endsWith('.ts')) {
      for (const m of src.matchAll(/\.disabled\s*=([^;\n]*)/g)) if (m[1].split(/[^\w$]+/).some((w) => INFLIGHT.test(w))) bad.push(`${rel}: .disabled =${m[1]}`);
      continue;
    }
    if (!f.endsWith('.svelte')) continue;
    const visit = (n: unknown) => {
      if (!n || typeof n !== 'object') return;
      const node = n as Node;
      if (node.type === 'RegularElement') {
        const d = node.attributes?.find((a) => a.type === 'Attribute' && a.name === 'disabled');
        const hit = d && d.value !== true ? idents(d.value).find((w) => INFLIGHT.test(w)) : undefined;
        if (hit) bad.push(`${rel}: <${node.name}> disabled by ${hit} (line ${src.slice(0, node.start).split('\n').length})`);
      }
      for (const [k, v] of Object.entries(node)) if (k !== 'parent' && v && typeof v === 'object') Array.isArray(v) ? v.forEach(visit) : visit(v);
    };
    visit(parse(src, { modern: true }).fragment);
  }
  expect(bad).toEqual([]);
});

it('the rule sees a busy-disabled control', () => {
  const ast = parse('<button disabled={busy || !x}>Go</button><button disabled={!x}>Ok</button>', { modern: true });
  const els = (ast.fragment.nodes as unknown as Node[]).filter((n) => n.type === 'RegularElement');
  expect(els.map((e) => idents(e.attributes!.find((a) => a.name === 'disabled')!.value).some((w) => INFLIGHT.test(w)))).toEqual([true, false]);
});
