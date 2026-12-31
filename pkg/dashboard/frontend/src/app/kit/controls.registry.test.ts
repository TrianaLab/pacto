// R17-27 (RC96): one name per control. Every action a control names has one label in the control registry (kit/words.ts W:
// Change owner, Take ownership, Discard draft, ...), and the spellings the audits retired are in RETIRED (dry.test.ts fails
// them). This fails a control (a button, an Act or a link) that writes a registry label as a literal instead of reading it
// from W, so the next page that renames its own copy ("Discard" beside "Discard draft") is caught before it diverges.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';
import { W } from './words.ts';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') ? [p] : []; });

type Node = { type: string; name?: string; data?: string; expression?: Node; value?: unknown; quasis?: { value: { cooked: string } }[]; expressions?: unknown[]; fragment?: { nodes: Node[] }; start: number; [k: string]: unknown };
// the text a control's children write as literals: a text, a string in braces ({'Discard draft'}) or a template with no
// expression; null when a child is anything else (a read of W, a variable, a block), which names no literal
const literalText = (nodes: Node[]): string | null => {
  let out = '';
  for (const n of nodes) {
    if (n.type === 'Text') out += n.data;
    else if (n.type === 'ExpressionTag' && n.expression?.type === 'Literal' && typeof n.expression.value === 'string') out += n.expression.value;
    else if (n.type === 'ExpressionTag' && n.expression?.type === 'TemplateLiteral' && !n.expression.expressions?.length) out += n.expression.quasis!.map((q) => q.value.cooked).join('');
    else if (n.type === 'RegularElement' && hidden(n)) continue; // a decoration no reader hears (the + of + New environment)
    else if (n.type !== 'Comment') return null;
  }
  return out.replace(/\s+/g, ' ').trim();
};
const hidden = (n: Node) => ((n.attributes ?? []) as { type: string; name: string; value: unknown }[]).some((a) => a.type === 'Attribute' && a.name === 'aria-hidden' && JSON.stringify(a.value).includes('"true"'));
const CONTROL = (n: Node) => (n.type === 'RegularElement' && (n.name === 'button' || n.name === 'a')) || (n.type === 'Component' && n.name === 'Act');
// every control (a button, a link or an Act, whatever its attributes hold: an action={{…}}, an onclick={() => …}) whose
// whole label is a literal, and every control handed as data with a literal label property, with where it starts, read
// off the parsed component (its markup and its scripts)
export const controlLabels = (src: string): { label: string; at: number }[] => {
  const out: { label: string; at: number }[] = [];
  const visit = (v: unknown): void => {
    if (Array.isArray(v)) { v.forEach(visit); return; }
    if (!v || typeof v !== 'object') return;
    const n = v as Node;
    if (CONTROL(n) && n.fragment) { const t = literalText(n.fragment.nodes); if (t) out.push({ label: t, at: n.start }); }
    // a control handed as data (Empty's act={{ label: 'New environment', href }}, a menu's items): its label property
    if (n.type === 'Property' && ((n.key as Node)?.name === 'label' || (n.key as Node)?.value === 'label') && (n.value as Node)?.type === 'Literal' && typeof (n.value as Node).value === 'string') out.push({ label: ((n.value as Node).value as string).trim(), at: n.start });
    for (const [k, x] of Object.entries(n)) if (k !== 'parent' && typeof x === 'object') visit(x);
  };
  const ast = parse(src, { modern: true }) as unknown as { fragment: unknown; instance?: unknown; module?: unknown };
  visit([ast.module, ast.instance, ast.fragment]);
  return out;
};
const LABELS = new Map(Object.entries(W).map(([k, l]) => [l as string, k]));

it('every control names a registered action by the registry, never by a literal of its own', () => {
  const bad: string[] = [];
  for (const f of walk(APP)) for (const { label } of controlLabels(readFileSync(f, 'utf8'))) if (LABELS.has(label)) bad.push(`${relative(APP, f)} writes "${label}": read W.${LABELS.get(label)}`);
  expect(bad).toEqual([]);
});

it('the detector fires on a literal control label, in braces or beside an expression prop, and never on a read of W', () => {
  const at = (src: string) => controlLabels(src).map((x) => x.label);
  expect(at('<button type="button" class="btn sm">Discard draft</button>')).toEqual(['Discard draft']);
  expect(at(`<Act action={{ owner: o, verb: 'edit' }} onclick={() => go(a > b)}>Change owner</Act>`)).toEqual(['Change owner']);
  expect(at(`<a href={h}>{'Take ownership'}</a><button>{\`Roll back\`}</button>`)).toEqual(['Take ownership', 'Roll back']);
  expect(at(`<a class="btn" href={h}><span aria-hidden="true">+</span>{' '}New environment</a>`)).toEqual(['New environment']);
  expect(at(`<Empty title="t" why="w" act={{ label: 'New environment', href: h }} /><script>const a = { label: 'Roll back' };</script>`)).toEqual(['Roll back', 'New environment']);
  expect(at('<button>{W.changeOwner}</button><Act action={x}>{label}</Act><a href={h}><b>Change owner</b></a>')).toEqual([]);
});

// R17-27 (RC96): a chip that looks pressable is one (a link, a button, a label of a control): a scope a page only states is a
// tag (the run records' scope chips were spans drawn as filter pills)
it('a filter chip (fchip) is a control, never a span that only states a scope', () => {
  const bad = walk(APP).filter((f) => /<(?:span|p|div|li)\b[^>]*class="[^"]*\bfchip\b/.test(readFileSync(f, 'utf8'))).map((f) => relative(APP, f));
  expect(bad).toEqual([]);
});
