// R6-28 (RC22) detector: a page's text never interpolates a raw API form (an object's kind, a finding code, a digest, a
// uid or a reference) bare: it reads through the one humanizer (kit/human.ts) or a word table, and a raw form stays only
// in a mono or code element (Code, Ask an agent). This walks the markup of every component through the Svelte parser.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = __dirname;
const RAW = new Set(['kind', 'digest', 'code', 'uid', 'ref']);
// files of other lanes that still offend, each fixed by its lane against this list (it only shrinks), and the Code
// dialog, whose job is the raw form
const OK: Record<string, string> = {
  'CodeDialog.svelte': 'the Code dialog shows the raw form by design',
  'kit/AudRow.svelte': 'lane sources: the record digest moves behind Code',
  'views/arrives/ViewRepo.svelte': 'lane flows: the run kind reads through human()',
  'views/ops/Producers.svelte': 'lane sources: the published reference moves behind Code',
  'views/ops/ViewSource.svelte': 'lane sources: the source kind reads through its word table',
};
type N = { type?: string; start: number; end: number; expression?: { type: string; computed?: boolean; property?: { name?: string } }; name?: string; attributes?: N[] } & Record<string, unknown>;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
function bare(n: unknown, anc: N[], src: string, out: string[]) {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { for (const x of n) bare(x, anc, src, out); return; }
  const node = n as N;
  if (node.type === 'ExpressionTag' && anc.every((a) => a.type !== 'Attribute')) {
    const e = node.expression!;
    const inCode = anc.some((a) => a.type === 'RegularElement' && a.attributes?.some((t) => t.name === 'class' && /mono|code/.test(src.slice(t.start, t.end))));
    if (e.type === 'MemberExpression' && !e.computed && RAW.has(e.property?.name ?? '') && !inCode) out.push(src.slice(node.start, node.end));
    return;
  }
  for (const [k, v] of Object.entries(node)) if (k !== 'parent' && v && typeof v === 'object') bare(v, [...anc, node], src, out);
}
it('no markup interpolates a raw API form outside human() (R6-28)', () => {
  const bad = files(APP).flatMap((f) => { const rel = relative(APP, f); if (OK[rel]) return []; const s = readFileSync(f, 'utf8'); const out: string[] = []; bare(parse(s, { modern: true }).fragment, [], s, out); return out.map((x) => `${rel}: ${x}`); });
  expect(bad).toEqual([]);
}, 60_000);
it('every exception still offends (the list only shrinks)', () => {
  for (const rel of Object.keys(OK)) { if (rel === 'CodeDialog.svelte') continue; const s = readFileSync(join(APP, rel), 'utf8'); const out: string[] = []; bare(parse(s, { modern: true }).fragment, [], s, out); expect(out.length, rel).toBeGreaterThan(0); }
}, 60_000);
