// One reader per fact row (RC12, lane factunion debt): a fact's row ('<key> <words>', '<svc>|<id>', a gate's query string)
// is read by data/factRows.ts alone, so a row format changes in one place. Judged by what the code does with a row, wherever
// it is: a value that IS a fact row (a FactList row or list snippet's parameter, an element of a fact's rows walked by a
// callback or a for..of, a fact read with fact() or factNow()) is never split, sliced, searched, matched or parsed outside
// data/factRows.ts; it is handed to a reader of that module (or used whole: a key, a label, an href part). No file and no
// folder is left out but the readers' own module.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.(test|typetest)\.ts$|\.d\.ts$/.test(f) ? [p] : []; });
const PARSE = '(?:split|slice|substring|substr|indexOf|lastIndexOf|match|matchAll|replace|replaceAll|startsWith|endsWith|search|charAt|trim)';
const esc = (x: string) => x.replace(/[$]/g, '\\$');

// rowScopes: each name a source binds to one fact row, with the source it is bound in (the snippet's body, the callback's,
// the loop's), so a name another value takes elsewhere in the file is never mistaken for a row
type Scope = { name: string; body: string };
const balanced = (src: string, open: number) => { let d = 0; for (let i = open; i < src.length; i++) { if (src[i] === '(' || src[i] === '{') d++; else if (src[i] === ')' || src[i] === '}') { d--; if (!d) return src.slice(open, i + 1); } } return src.slice(open); };
export function rowScopes(src: string): Scope[] {
  const out: Scope[] = [];
  // a FactList's row snippet parameter, and each element its list snippet's rows are walked as
  for (const m of src.matchAll(/\{#snippet\s+row\(\s*([A-Za-z_$][\w$]*)/g)) out.push({ name: m[1], body: src.slice(m.index, src.indexOf('{/snippet}', m.index) + 1 || undefined) });
  const lists = [...src.matchAll(/\{#snippet\s+list\(\s*([A-Za-z_$][\w$]*)/g)].map((m) => m[1]);
  // a fact read: a name bound to fact(..) or (await) factNow(..), or a fact's rows walked directly
  const facts = [...src.matchAll(/(?:const|let)\s+([A-Za-z_$][\w$]*)\s*=\s*(?:\$derived\()?(?:await\s+)?(?:fact|factNow)\(/g)].map((m) => m[1]);
  const recv = [...lists.map(esc), ...facts.map((f) => `${esc(f)}\\??\\.rows`), 'fact(?:Now)?\\([^)]*\\)\\??\\.rows'].join('|');
  for (const m of src.matchAll(new RegExp(`(?:${recv})\\s*\\.\\s*(?:map|forEach|filter|find|findIndex|some|every|flatMap|sort|toSorted)(\\()\\s*\\(?\\s*([A-Za-z_$][\\w$]*)`, 'g'))) out.push({ name: m[2], body: balanced(src, m.index + m[0].indexOf('(')) });
  for (const m of src.matchAll(new RegExp(`for\\s*\\(\\s*const\\s+([A-Za-z_$][\\w$]*)\\s+of\\s+(?:${recv})\\s*\\)`, 'g'))) { const b = src.indexOf('{', m.index + m[0].length); out.push({ name: m[1], body: balanced(src, b) }); }
  for (const m of src.matchAll(new RegExp(`\\{#each\\s+(?:${recv})\\s+as\\s+([A-Za-z_$][\\w$]*)`, 'g'))) out.push({ name: m[1], body: src.slice(m.index, src.indexOf('{/each}', m.index) + 1 || undefined) });
  // a row handed to a function of the file (verOf(x), rows.map(probOf)) is that function's parameter: its body is judged too
  for (let i = 0; i < out.length; i++) {
    const { name, body } = out[i];
    for (const c of body.matchAll(new RegExp(`(?<![\\w$.])([A-Za-z_$][\\w$]*)\\(\\s*${esc(name)}\\s*[,)]|\\.(?:map|filter|find|some|flatMap)\\(\\s*([A-Za-z_$][\\w$]*)\\s*\\)`, 'g'))) {
      const fn = c[1] ?? c[2];
      const d = new RegExp(`(?:const|let)\\s+${esc(fn)}\\s*=\\s*(?:\\$derived\\()?\\(\\s*([A-Za-z_$][\\w$]*)[^)]*\\)(?:\\s*:\\s*[^=]+)?\\s*=>`).exec(src);
      if (d && !out.some((o) => o.name === d[1] && o.body.startsWith(src.slice(d.index, d.index + 20)))) out.push({ name: d[1], body: src.slice(d.index, src.indexOf('\n', d.index + d[0].length) + 1 || undefined) });
    }
  }
  return out;
}

// parseOffences: each place a source parses a fact row itself
export function parseOffences(f: string, src: string): string[] {
  if (f === 'data/factRows.ts') return [];
  const out: string[] = [];
  for (const { name: n, body } of rowScopes(src)) {
    // a label cut for display (n.slice(0, 24)) is no parse; any other cut, split or search is
    for (const m of body.matchAll(new RegExp(`(?<![\\w$.])${esc(n)}\\s*\\.\\s*(?!slice\\(\\s*0\\s*,\\s*\\d+\\s*\\))${PARSE}\\(|new URLSearchParams\\(\\s*${esc(n)}\\s*\\)|JSON\\.parse\\(\\s*${esc(n)}\\s*\\)`, 'g'))) out.push(`${f}: ${m[0]} (a fact row read outside data/factRows.ts)`);
  }
  return [...new Set(out)];
}

describe('one reader per fact row (RC12)', () => {
  it('no file parses a fact row itself', () => {
    const every = files(APP).concat(files(join(APP, '..', 'lib'))).map((p) => [relative(APP, p), readFileSync(p, 'utf8')] as const);
    expect(every.flatMap(([f, s]) => parseOffences(f, s))).toEqual([]);
  });
  it('the rule catches the shapes it names', () => {
    expect(parseOffences('kit/PendingDrafts.svelte', `<FactList k="drafts.pending">{#snippet row(row)}{@const [rid, rkind] = row.split(' ')}<li>{rid}</li>{/snippet}</FactList>`)).toHaveLength(1);
    expect(parseOffences('views/x/A.svelte', `<FactList k="security.exceptions">{#snippet row(key)}{@const [svc, id] = key.split('|')}{/snippet}</FactList>`)).toHaveLength(1);
    expect(parseOffences('data/api/offerings.ts', `const f = await factNow('service.claims', {}); return f.rows.map((r) => r.split('\\t'));`)).toHaveLength(1);
    expect(parseOffences('views/x/A.svelte', `<FactList k="x">{#snippet list(rows)}{#each rows.map((r) => r.slice(1)) as x (x)}{x}{/each}{/snippet}</FactList>`)).toHaveLength(1);
    expect(parseOffences('views/x/A.svelte', `<script>const F = $derived(fact('x'));</script>{#each F.rows as r (r)}{new URLSearchParams(r).get('a')}{/each}`)).toHaveLength(1);
    expect(parseOffences('views/x/A.svelte', `<FactList k="x">{#snippet row(r)}{@const e = exceptionOfRow(r)}<a href="#/{r}" title={r.slice(0, 24)}>{e.svc}</a>{/snippet}</FactList>`)).toEqual([]);
    // a row handed to a parser of the component's own
    expect(parseOffences('views/changes/Versions.svelte', `<script>const verOf = (x: string) => { const [v] = x.split('\\t'); return v; };</script><FactList k="x">{#snippet row(x)}{@const r = verOf(x)}{r}{/snippet}</FactList>`)).toHaveLength(1);
  });
});
