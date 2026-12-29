// Maintainer finding 2026-12-29 (the Audit log's chain view): a digest ran out of its card and a title broke as
// "mfa-service@sha25 / 6:2ba7…". A digest, a reference or an id is drawn by the one component (kit/Identifier.svelte): it
// shortens the value in its middle, keeps it on one line inside its box and offers copy. R6-28 (raw-text.detector.test.ts)
// let these through: it read member expressions only (short(e.digest) is a call) and passed anything inside a mono or code
// element, where every digest was. This rule reads every component's markup through the Svelte parser: a text
// interpolation that renders a digest or reference (a digest, subject, ref or revision field, or a value through short()
// or shortHashes()) outside an <Identifier> fails, in mono or not. An attribute (a tooltip, an aria-label, a data- hook) is
// no text a person reads on the page; Identifier's own props are its value. No exemption list.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = __dirname;
// the fields that hold a digest or a reference, and the helpers that cut one short as text
const FIELDS = new Set(['digest', 'subject', 'intentDigest', 'newRevision', 'revisionDigest', 'pointer', 'ref', 'refDigest', 'record', 'repository', 'signerRepository']);
const CUT = new Set(['short', 'shortHashes']);
// methods whose answer is a yes, a no or a count, never the value drawn
const ASKS = new Set(['startsWith', 'endsWith', 'includes', 'test', 'some', 'every', 'indexOf']);
type E = { type: string; [k: string]: unknown };
// drawn(e): the expression draws a digest or reference as text: the field itself, a piece of it (split, slice) or a value
// through short()/shortHashes(), in the branch that is drawn (a condition's test, a function's argument and a yes/no
// method are not drawn)
function drawn(e: E | null | undefined): boolean {
  if (!e) return false;
  switch (e.type) {
    case 'MemberExpression': if (!e.computed && (e.property as { name?: string }).name === 'length') return false; return (!e.computed && FIELDS.has((e.property as { name?: string }).name ?? '')) || drawn(e.object as E);
    case 'ChainExpression': case 'TSNonNullExpression': case 'TSAsExpression': case 'ParenthesizedExpression': return drawn(e.expression as E);
    case 'ConditionalExpression': return drawn(e.consequent as E) || drawn(e.alternate as E);
    case 'LogicalExpression': return (e.operator !== '&&' && drawn(e.left as E)) || drawn(e.right as E);
    case 'BinaryExpression': return e.operator === '+' && (drawn(e.left as E) || drawn(e.right as E));
    case 'TemplateLiteral': return (e.expressions as E[]).some(drawn);
    case 'CallExpression': { const c = e.callee as E;
      if (c.type === 'Identifier' && CUT.has(c.name as string)) return true;
      if (c.type === 'MemberExpression' && !ASKS.has((c.property as { name?: string }).name ?? '')) return drawn(c.object as E);
      return false; }
    default: return false;
  }
}
type N = { type?: string; name?: string; start: number; end: number; expression?: E } & Record<string, unknown>;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
export function rawIds(src: string): string[] {
  const out: string[] = [];
  const walk = (n: unknown) => {
    if (!n || typeof n !== 'object') return;
    if (Array.isArray(n)) { for (const x of n) walk(x); return; }
    const node = n as N;
    if (node.type === 'Attribute' || node.type === 'SpreadAttribute' || node.type === 'Comment') return;
    if (node.type === 'Component' && node.name === 'Identifier') return;
    if (node.type === 'ExpressionTag') { if (drawn(node.expression)) out.push(src.slice(node.start, node.end).slice(0, 100)); return; }
    for (const [k, v] of Object.entries(node)) if (k !== 'parent' && k !== 'attributes' && v && typeof v === 'object') walk(v);
  };
  walk(parse(src, { modern: true }).fragment);
  return out;
}
it('the rule reads a digest drawn bare, in mono and through short(), and passes Identifier and attributes', () => {
  expect(rawIds('<code class="mono">{short(e.digest)}</code>')).toHaveLength(1);
  expect(rawIds('<span class="mono aud-dig">{e.digest}</span>')).toHaveLength(1);
  expect(rawIds('<b>{o.name}@{x.subject ?? ""}</b>')).toHaveLength(1);
  expect(rawIds('<p>{shortHashes(l.message)}</p>')).toHaveLength(1);
  expect(rawIds('<i>{h.ref.split("@")[1]}</i>')).toHaveLength(1);
  expect(rawIds('<Identifier full={e.digest} /><span title={e.digest} data-ev={e.digest}>{e.label}</span>{code.ref ? " · " : ""}{runWords(e.digest)}{c.ref.startsWith("oci://") ? "Published" : "Taken"}')).toEqual([]);
});
it('no component draws a digest or reference outside the one Identifier component', () => {
  const bad = files(APP).flatMap((f) => rawIds(readFileSync(f, 'utf8')).map((x) => `${relative(APP, f)}: ${x}`));
  expect(bad).toEqual([]);
}, 60_000);
// short() and shortHashes() cut a digest as text: the component shortens by layout, so neither is left to call
it('no module cuts a digest short as text: the component shortens it', () => {
  const kit = readFileSync(join(APP, 'kit', 'kit.ts'), 'utf8');
  expect(kit).not.toMatch(/export const short\b|export const shortHashes\b/);
});
