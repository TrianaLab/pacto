// The facts layer (unified audit rounds 5 and 6, lane sources; RC03 RC02 RC06 RC10 RC12 RC13 RC23 RC33 RC34 RC38 RC46
// RC51 RC60 RC65 RC11 RC37 RC56). A domain fact (a count, a permission, a revision's state, a tally, a gate list, a metric,
// an event, an owner, a draft, a pending operation, a read's completeness) is computed once, in data/, behind one selector,
// from the one server read. This walks every source under src/app outside data/ and fails a file that:
//   raw      imports the raw client (data/api/*, lib/api.ts) or calls fetch itself, instead of a data/ selector;
//   perm     decides a permission itself (canChange, viewOnly, decide, access... from lib/session) instead of the one
//            permission selector (kit/acting.ts canAct, re-exported by data/facts.ts);
//   draft    keeps a draft in browser storage outside the one draft store (data/draftStore.ts);
//   tally    counts findings as failing (a "N findings fail" headline sums Can't tell into failing: complianceTally);
//   count    (R6-04, RC12) derives a count from API model rows itself: .filter(..).length, a summing .reduce, or a
//            .length/.size shown as a figure, in a file typed from data/api or lib/api models. A count comes from the
//            selector that also produces the rows it heads ({rows, total, unit, scope}, total computed server-side);
//   derive   (R6-03, RC06) infers one state from another: a ternary or a condition on a model's status, phase, state or
//            verdict word. A revision's per-environment state is read from data/status.ts, never inferred in a view;
//   helper   (R10, S0, RC12) calls a raw counting primitive (countOf, countWhere, sumOf) outside data/: a figure comes from a
//            named fact of the count registry (data/facts.registry.ts) that also answers the rows it heads;
//   auditq   (R10, R9-17, RC33) links an object's Audit log by a free-text search (withQ('#/audit', { q: name })) instead of
//            the exact object and digest (data/ax/events.ts objectAuditHref, recordHref);
//   await    (R6-08, RC60) renders a read's value with a raw {#await} in markup instead of the one read-state component
//            (kit/Waiting, kit/LoadError, kit/Empty through kit/resource.svelte.ts), so loading never claims a figure.
// No file is excused: there is no allowlist. data/ is judged too: every rule holds there as it does in a view, but the four
// whose job data/ is (raw, count, derive, helper: reading the server, counting its rows, mapping its states) hold in their
// data-layer form, once: a read, a count or a state inferred in one data/ module is never computed again in another
// (onceOffends), so one fact has one home.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
export type Rule = 'raw' | 'perm' | 'draft' | 'tally' | 'count' | 'derive' | 'await' | 'empty' | 'helper' | 'auditq';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === '__snapshots__' || f === 'testdata' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const all = files(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const);

const PERM = ['canChange', 'viewOnly', 'decide', 'access', 'changeBlocked', 'ownerOfKind', 'accessOf', 'typeAccess'];
// a type-only import is erased at build time, so it reads nothing: it never counts as reading the raw client
const imports = (s: string) => [...s.matchAll(/import\s+(type\s+)?\{([^}]*)\}\s+from\s+'([^']+)'/g)].map((m) => ({ typeOnly: !!m[1], names: m[2].split(',').map((x) => x.trim().replace(/^type\s+/, '').split(/\s+as\s+/)[0]), from: m[3] }));
// a file typed from the server's models: a value or a type from data/ (every selector answers model rows), lib/api or the
// generated schema. Reading the rows through a selector module does not make counting them in a view right.
const typedFromModels = (s: string) => /from\s+'[^']*(\/data\/|lib\/api(\.ts)?'|lib\/generated)/.test(s);
// a comment is cut until none is left, so a nested or broken <!-- never survives one pass (CodeQL js/incomplete-multi-character-sanitization)
const uncommented = (s: string) => { let t = s.replace(/\/\/.*$/gm, ''), u = ''; while (u !== t) { u = t; t = t.replace(/<!--[\s\S]*?-->/g, ''); } return t; };
// the read-state components draw the states themselves
const STATE_PARTS = new Set(['kit/Waiting.svelte', 'kit/LoadError.svelte', 'kit/Empty.svelte', 'kit/Res.svelte', 'kit/Missing.svelte', 'kit/Calm.svelte', 'kit/NotFound.svelte', 'kit/Chunk.svelte']);
// (R7-05, M3) a state inferred from a state: a condition on a model's status, phase, state, verdict, outcome or result
// word, a switch over one, an includes() over state words, two model states compared, or a comparison on a model's mode.
// (R8-04, M-S1) widened: a state word read for its truth (a ternary, &&, ||, !, {#if}, if), a ready/held/paused/frozen/
// pending field read as a condition ({#if}, if, a ternary, &&), and any model field choosing between two state words.
const W = 'status|phase|state|verdict|outcome|result|mode';
const B = 'ready|held|paused|frozen|pending';
const S = 'ready|running|held|paused|frozen|pending|waiting|approved|rejected|published|failed|passed|blocked|creating|requested|connected|disconnected|healthy|unhealthy|unknown|active|expired|done|draft|joined|silent|stale|ok|error|compliant|noncompliant|conformant|drifted|in sync|out of sync';
export const DERIVE: readonly RegExp[] = [
  new RegExp(String.raw`\.(?:${W})\s*[!=]==?\s*'[A-Za-z][\w-]*'`),
  new RegExp(String.raw`switch\s*\(\s*[\w.?]+\.(?:${W})\s*\)`),
  new RegExp(String.raw`\.includes\(\s*[\w.?]+\.(?:${W})\s*\)`),
  new RegExp(String.raw`\.(?:${W})\s*[!=]==?\s*[\w.?]+\.(?:${W})\b`),
  // a state word's truth choosing a state word (a fallback `x.status || 'Unknown'` passes the word on, it infers nothing)
  new RegExp(String.raw`\.(?:${W})\s*\?\s*'(?:${S})'`, 'i'),
  // a boolean state field read as a condition (`!!x.held` passes the fact on unchanged, so it is no condition)
  new RegExp(String.raw`\.(?:${B})\s*(?:\?(?![.?])|&&)`),
  new RegExp(String.raw`(?:\{#if\s+!?|\{:else if\s+!?|\bif\s*\(\s*!?)[\w.?]+\.(?:${B})\b(?!\s*[(.=?])`),
  new RegExp(String.raw`[\w.?]+\.\w+\s*\?\s*'(?:${S})'\s*:\s*'(?:${S})'`, 'i'),
];
// (R11, S1) the local functions a file defines, with their bodies (braces matched; an arrow's expression to its line end),
// so a count or a state hidden behind a local helper is judged where the helper is called
function defs(c: string): { name: string; body: string }[] {
  const out: { name: string; body: string }[] = [];
  for (const m of c.matchAll(/(?:function\s+(\w+)\s*\([^)]*\)[^{=]*\{|(?:const|let)\s+(\w+)\s*=\s*(?:\$derived\.by\(\s*)?\([^)]*\)\s*(?::\s*[\w<>[\]| ]+)?=>\s*(\{)?)/g)) {
    const name = m[1] ?? m[2], at = m.index + m[0].length;
    if (m[1] || m[3]) { let d = 1, i = at; for (; i < c.length && d; i++) d += c[i] === '{' ? 1 : c[i] === '}' ? -1 : 0; out.push({ name, body: c.slice(at, i) }); }
    else out.push({ name, body: c.slice(at, c.indexOf('\n', at) < 0 ? c.length : c.indexOf('\n', at)) });
  }
  return out;
}
// a figure drawn from a name: {n}, ${n}, plural(n, ..), or a call of it, {n(..)}, ${n(..)}, plural(n(..), ..)
// a markup figure ({n}) is read in the markup only: in a script a brace opens a block ({ edit(() => ..) }), never a figure
const markupOf = (c: string) => c.replace(/<script[\s\S]*?<\/script>/g, '');
const drawn = (c: string, n: string, call = false) => { const tail = call ? String.raw`\(` : String.raw`\s*[}),]`; return new RegExp(String.raw`(?:plural\(\s*|\$\{\s*)${n}${tail}`).test(c) || new RegExp(String.raw`(?<![=$\w.])\{\s*${n}${tail}`).test(/<script[\s>]/.test(c) ? markupOf(c) : c); };
export function offends(f: string, s: string): Rule[] {
  const out: Rule[] = [];
  const im = imports(s);
  const c = uncommented(s);
  if (im.some((i) => !i.typeOnly && ((/(^|\/)data\/api\/|(^|\/)api\/[A-Za-z]+\.ts$/.test(i.from) && !/\/kit\//.test(i.from)) || /(^|\/)lib\/api(\.ts)?$/.test(i.from))) || /(^|[^.\w])fetch\(/.test(s.replace(/\/\/.*$/gm, ''))) out.push('raw');
  if (f !== 'kit/acting.ts' && im.some((i) => /lib\/session/.test(i.from) && i.names.some((n) => PERM.includes(n)))) out.push('perm');
  if (/(localStorage|sessionStorage)\.(get|set|remove)Item\([^)]*draft/i.test(s) || (/(localStorage|sessionStorage)\.setItem\(/.test(s) && /const \w+ = '[^']*draft[^']*';/i.test(s))) out.push('draft');
  if (/'finding'\)\}\s*fail/.test(s)) out.push('tally');
  // a .ts module may count rows (a layout, a word count) only as a figure it shows: there only a filtered row count counts
  const filtered = /(?<!split\([^)]*\))\.filter\([^;\n]*?\)\.length\b/.test(c) || /\.filter\([^;]*?\)\s*\n\s*\.length\b/.test(c);
  // (R7-02, M3) a figure shown from rows: a summing reduce, a plural or a markup/template figure over .length/.size,
  // Object.keys(..).length, new Set(..).size, or a local $derived alias of one
  // (R8-01, M-S1) widened: a .map()/.flatMap()/.filter() chain's length, Object.values/entries length, a Set's size
  const LEN = String.raw`(?:[\w.?]+\.(?:length|size)|[\w.?]+\.(?:map|flatMap|filter)\([^;\n{}]*?\)\.length|Object\.(?:keys|values|entries)\([^;\n{}]*?\)\.length|new Set\([^;\n{}]*?\)\.size)`;
  const shown = /\.reduce\(\s*\(\s*\w+\s*,\s*\w+\s*\)\s*=>\s*\w+\s*\+/.test(c) || new RegExp(String.raw`plural\(\s*${LEN}`).test(c) || new RegExp(String.raw`(?<![=$])\{\s*${LEN}\s*([+-][^}]*)?\}`).test(c)
    || new RegExp(String.raw`\$\{\s*${LEN}\s*\}`).test(c) || new RegExp(String.raw`\$derived\(\s*${LEN}\s*\)`).test(c);
  const keyed = /Object\.(?:keys|values|entries)\([^;\n]*?\)\.length\s*[+-]|new Set\([^;\n]*?\)\.size\s*[+-]/.test(c);
  // (R8-01, M-S1) a count kept under a name: a const or $derived bound to a Set's size, a .map() chain's length or
  // Object.values/entries length, or a local helper whose body returns a .length/.size that a figure then calls
  const named = new RegExp(String.raw`(?:const|let)\s+\w+\s*=\s*(?:\$derived\(\s*)?(?:new Set\([^;\n]*?\)\.size|[\w.?]+\.(?:map|flatMap)\([^;\n]*?\)\.length|Object\.(?:values|entries)\([^;\n]*?\)\.length)`).test(c);
  const helpers = [...c.matchAll(/(?:function\s+(\w+)\s*\([^)]*\)[^{]*\{\s*return\s+[^;\n]*?\.(?:length|size)\s*;?\s*\}|const\s+(\w+)\s*=\s*\([^)]*\)\s*(?::\s*\w+\s*)?=>\s*[^;\n]*?\.(?:length|size)\s*[;\n])/g)].map((m) => m[1] ?? m[2]);
  const viaHelper = helpers.some((h) => new RegExp(String.raw`(?:plural\(\s*|(?<![=$])\{\s*|\$\{\s*)${h}\(`).test(c));
  // (R10, S0) a count kept under a local alias and shown: a const, let or $derived bound to X.length or X.size, then drawn
  // as {n}, ${n} or plural(n, ..)
  const aliases = [...c.matchAll(/(?:const|let)\s+(\w+)\s*=\s*(?:\$derived\(\s*)?[\w.?]+\.(?:length|size)\s*\)?\s*[;\n,]/g)].map((m) => m[1]);
  const viaAlias = aliases.some((n) => new RegExp(String.raw`(?:plural\(\s*|(?<![=$\w.])\{\s*|\$\{\s*)${n}\s*[}),]`).test(c));
  // (R11, S1) widened: Array.from(..).length shown; a reduce that counts with a ternary; a local function whose body counts
  // (a filtered length, a summing or counting reduce, a counter loop) called as a figure; a loop counter drawn as a figure
  const fromLen = new RegExp(String.raw`(?:plural\(\s*|(?<![=$])\{\s*|\$\{\s*|\$derived\(\s*|(?:const|let)\s+\w+\s*=\s*)Array\.from\([^;\n]*?\)\.length`).test(c);
  const COUNTS = /\.filter\([^;\n]*?\)\.length\b|\.reduce\(\s*\(\s*\w+\s*,\s*\w+\s*\)\s*=>\s*\(?[^;\n]*?(?:\w+\s*\+|\?\s*\w+\s*\+\s*1)|\b\w+\s*(?:\+\+|\+=\s*1\b)|Array\.from\([^;\n]*?\)\.length/;
  const tern = /\.reduce\(\s*\(\s*(\w+)\s*,\s*\w+\s*\)\s*=>\s*\(?[^;\n]*?\?\s*\1\s*\+\s*1\s*:\s*\1\b/.test(c);
  const counters = defs(c).filter((d) => COUNTS.test(d.body)).map((d) => d.name);
  const viaCounter = counters.some((h) => drawn(c, h, true));
  // a for header's index (for (let i = 0; ...)) steps through rows; it counts nothing a figure draws
  const loops = [...c.matchAll(/(?<!for\s*\(\s*)let\s+(\w+)\s*=\s*0\s*[;\n]/g)].map((m) => m[1]).filter((n) => new RegExp(String.raw`\b${n}\s*(?:\+\+|\+=\s*1\b)`).test(c));
  const viaLoop = loops.some((n) => drawn(c, n));
  if (typedFromModels(c) && (filtered || keyed || tern || (f.endsWith('.svelte') && (shown || named || viaHelper || viaAlias || fromLen || viaCounter || viaLoop)))) out.push('count');
  if (/\b(?:countOf|countWhere|sumOf)\(/.test(c)) out.push('helper');
  if (/withQ\(\s*'#\/audit'\s*,\s*\{\s*q:\s*[\w.?]+\s*\}\s*\)/.test(c)) out.push('auditq');
  // (R7-05, M3) a state inferred from a state: a condition on a model's status, phase, state, verdict, outcome or result
  // word, a switch over one, an includes() over state words, two model states compared, or a ternary on a model's mode
  // (R10, S0) widened: a model's state word read for its truth in a condition ({#if x.status}, if (x.phase &&)) infers a
  // state from another state as much as a comparison does
  // (R11, S1) widened: a state looked up from a model's state word in a table of state words, inline ({..}[m.phase]) or
  // named (const TONE = {running: 'ok'}; TONE[m.status]); a local function that returns a state word called with one
  const ST = String.raw`(?:status|phase|state|verdict|outcome|result)`;
  // a lookup keyed by a model's raw state word: an inline table, a table constant (UPPER_CASE, local or imported) or a local
  // object literal; .state is left out, the server already answers it in the dashboard's tone words
  const RAW = String.raw`(?:status|phase|verdict|outcome|result)`;
  const tables = [...c.matchAll(/(?:const|let)\s+(\w+)\s*(?::[^=]+)?=\s*\{/g)].map((m) => m[1]);
  const lookup = new RegExp(String.raw`(?:\}|\b[A-Z_][A-Za-z_]*)\s*\[\s*[\w.?]+\.${RAW}\s*\]`).test(c) || tables.some((t) => new RegExp(String.raw`\b${t}\s*\[\s*[\w.?]+\.${RAW}\s*\]`).test(c));
  const stateFns = defs(c).filter((d) => new RegExp(String.raw`(?:return\s+|=>\s*|:\s*)'(?:${S})'`, 'i').test(d.body) && /\b(?:switch|if|\?)/.test(d.body)).map((d) => d.name);
  const viaStateFn = stateFns.some((h) => new RegExp(String.raw`\b${h}\(\s*[\w.?]+\.${ST}\s*[),]`).test(c));
  const derive = DERIVE.some((r) => r.test(c)) || lookup || viaStateFn || new RegExp(String.raw`(?:\{#if\s+|\{:else if\s+|\bif\s*\(\s*)!?[\w.?]+\.(?:status|phase|state|verdict|outcome|result)\s*(?:\}|\)|&&|\|\|)`).test(c);
  // the read-state parts draw a read's own state (loading, error, empty), never a model's
  // (R10-14) kit/acting.ts is the one permission and applicability module: deciding a permission from a state is its job
  if (typedFromModels(c) && derive && !STATE_PARTS.has(f) && f !== 'kit/acting.ts') out.push('derive');
  if (!STATE_PARTS.has(f) && /\{#await\s/.test(c)) out.push('await');
  // (R7-25, RC60) an empty notice written by hand ("No service yet", "Nothing to review.") instead of kit/Empty, which
  // requires the cause and the fixing action; kit/Calm is the one known-empty line ("Nothing to fix." with its check mark)
  if (f.endsWith('.svelte') && !STATE_PARTS.has(f) && /(>|')\s*(No|Nothing) [a-z][^<'{]{3,60}(<|')/.test(c.replace(/<Calm[^>]*>[\s\S]*?<\/Calm>/g, ''))) out.push('empty');
  return out;
}

// the four rules whose job data/ is: in data/ they hold in their once form (onceOffends), never as in a view
const DATA_JOB: readonly Rule[] = ['raw', 'count', 'derive', 'helper'];
// onceOffends (raw, count, derive and helper in data/): a read of the server (api.<operation>), a count of rows (a filtered
// length, a summing reduce, a counting primitive) or a state inferred from a state word (DERIVE) written in two data/
// modules is one fact computed twice; the second module reads the first's selector instead. A read of the raw transport
// (fetch) is the client's alone (lib/api.ts): data/ reads through it.
// a boolean state field read as a condition (DERIVE's held/paused/frozen patterns) is judged with the condition it heads,
// so `r.held && r.wait` and `r.held && !r.hold` are two conditions, never one
const BOOL_FIELD = [5, 6];
const ONCE: readonly RegExp[] = [/(?<![\w$.?])[\w$.?]*\.filter\([^;\n]*?\)\.length\b/g, /\.reduce\(\s*\(\s*\w+\s*,\s*\w+\s*\)\s*=>\s*\w+\s*\+[^;\n,)]*/g, /\b(?:countOf|countWhere|sumOf)\([^;\n]*?\)/g, ...DERIVE.map((r, i) => new RegExp(String.raw`(?<![\w$.?])[\w$.?]*` + r.source + (BOOL_FIELD.includes(i) ? String.raw`[^;\n]{0,24}` : ''), r.flags.includes('g') ? r.flags : r.flags + 'g'))];
// the arrow's parameter is no part of the fact (rows.filter((r) => r.bad) and rows.filter((x) => x.bad) are one count)
const onceKey = (t: string) => { const p = /\(\s*\(?\s*([\w$]+)\s*\)?\s*=>/.exec(t)?.[1]; const u = t.replace(/\s+/g, ' '); return p ? u.replace(new RegExp(String.raw`\b${p}\b`, 'g'), '_') : u; };
export function onceOffends(src: readonly (readonly [string, string])[]): string[] {
  const homes = new Map<string, Set<string>>();
  const put = (k: string, f: string) => { if (!homes.has(k)) homes.set(k, new Set()); homes.get(k)!.add(f); };
  for (const [f, s] of src) {
    const c = uncommented(s);
    for (const r of ONCE) for (const m of c.matchAll(r)) put(onceKey(m[0]), f);
  }
  const raw = src.filter(([, s]) => /(^|[^.\w])fetch\(/.test(s.replace(/\/\/.*$/gm, ''))).map(([f]) => `${f}: calls fetch itself, outside the one client (lib/api.ts)`);
  return [...raw, ...[...homes].filter(([, fs]) => fs.size > 1).map(([k, fs]) => `${k}: computed in ${[...fs].sort().join(' and ')}`)];
}

describe('the facts layer: one selector per fact (lane sources, rounds 5 to 8)', () => {
  it('no file re-derives a fact: no view or component outside data/, and no data/ module breaks a rule (no allowlist)', () => {
    expect(all.some(([f]) => f.startsWith('data/')), 'data/ is judged').toBe(true);
    const bad = all.flatMap(([f, s]) => { const r = f.startsWith('data/') ? offends(f, s).filter((x) => !DATA_JOB.includes(x)) : offends(f, s); return r.length ? [`${f}: ${r.join(',')}`] : []; });
    expect(bad).toEqual([]);
  });
  it('data/ computes each read, count and state once: none of them a second time in another data/ module', () => {
    expect(onceOffends(all.filter(([f]) => f.startsWith('data/')))).toEqual([]);
  });
  it('the once check sees real code (seeded)', () => {
    const M = "import type { X } from './api/x.ts';\n";
    expect(onceOffends([['data/a.ts', M + "const n = rows.filter((r) => r.bad).length;"], ['data/b.ts', M + "const m = rows.filter((x) => x.bad).length;"]]).length, 'one count in two modules').toBe(1);
    expect(onceOffends([['data/a.ts', M + "const ok = it.status === 'affected';"], ['data/b.ts', M + "if (it.status === 'affected') go();"]]).length, 'one state in two modules').toBe(1);
    expect(onceOffends([['data/a.ts', "const r = await fetch('/api/fleet/overview');"]]).length, 'a read past the one client').toBe(1);
    expect(onceOffends([['data/a.ts', M + "const a = rows.filter((r) => r.bad).length; const b = rows.filter((r) => r.bad).length;"]]), 'twice in one module is one home').toEqual([]);
    expect(onceOffends([['data/a.ts', M + "const n = rows.filter((r) => r.bad).length;"], ['data/b.ts', M + "const n = rows.filter((r) => r.good).length;"]]), 'two counts').toEqual([]);
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(offends('views/x/A.svelte', "import { readX } from '../../data/api/entity.ts';")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { api } from '../../lib/api.ts';")).toContain('raw');
    expect(offends('views/x/a.ts', "import type { CfDraft } from '../../data/api/arrives.ts';")).not.toContain('raw');
    expect(offends('kit/a.ts', "import type { Session } from '../../lib/api.ts';"), 'a type of the client reads nothing').not.toContain('raw');
    expect(offends('views/x/A.svelte', "const r = await fetch('/api/x');")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { canChange } from '../../lib/session.svelte.ts';")).toContain('perm');
    expect(offends('kit/acting.ts', "import { canChange } from '../lib/session.svelte.ts';")).not.toContain('perm');
    expect(offends('views/x/A.svelte', "localStorage.setItem('my-draft', v)")).toContain('draft');
    expect(offends('views/x/a.ts', "const KEY = 'pacto-canvas-draft';\nlocalStorage.setItem(KEY, v)")).toContain('draft');
    expect(offends('views/x/A.svelte', "{plural(n, 'finding')} fail")).toContain('tally');
    expect(offends('views/x/A.svelte', "import { complianceTally } from '../../data/verdict.ts';")).toEqual([]);
    // count: a figure derived from model rows outside data/
    const M = "import type { ServiceModel } from '../../data/api/entity.ts';\n";
    expect(offends('views/x/A.svelte', M + 'const n = m.services.filter((s) => s.bad).length;')).toContain('count');
    expect(offends('views/x/A.svelte', M + 'const n = m.rows.reduce((a, r) => a + r.n, 0);')).toContain('count');
    expect(offends('views/x/a.ts', M + 'const area = rows.reduce((a, r) => a + r.v, 0);'), 'a layout sum in a module').not.toContain('count');
    expect(offends('views/x/a.ts', M + "const short = s.split(' ').filter(Boolean).length < 9;"), 'a word count').not.toContain('count');
    expect(offends('views/x/a.ts', M + 'const n = rows.filter((r) => r.bad).length;')).toContain('count');
    expect(offends('views/x/A.svelte', M + "<p>{plural(m.services.length, 'service')}</p>")).toContain('count');
    expect(offends('views/x/A.svelte', M + '<b>{m.items.length}</b>')).toContain('count');
    expect(offends('views/x/A.svelte', M + '<div data-n={cols.length}></div>'), 'an attribute is no figure').not.toContain('count');
    expect(offends('views/x/A.svelte', 'const n = words.filter((w) => w).length;'), 'not typed from the models').not.toContain('count');
    expect(offends('views/x/A.svelte', "import { readModel } from '../../data/delivery.ts';\nconst n = M.rungs.filter((r) => r.held).length;"), 'rows read through a selector module').toContain('count');
    expect(offends('views/x/A.svelte', M + "<b>{fig.total}</b> {plural(rows.total, 'service')}"), 'the selector total').not.toContain('count');
    // derive: a state inferred from a model's state word
    expect(offends('views/x/A.svelte', M + "const s = r.phase === 'Held' ? 'Approved' : 'Creating';")).toContain('derive');
    expect(offends('views/x/A.svelte', M + "if (op.status === 'Ready' && x) go();")).toContain('derive');
    expect(offends('views/x/A.svelte', M + 'const s = statusOf(r).said;')).not.toContain('derive');
    // (M3) count, widened: keys, sets, template figures, $derived aliases, a filter broken over lines
    expect(offends('views/x/A.svelte', M + '<b>{Object.keys(m.byEnv).length}</b>'), 'Object.keys(..).length shown').toContain('count');
    expect(offends('views/x/A.svelte', M + '<b>{new Set(m.rows.map((r) => r.env)).size}</b>'), 'new Set(..).size shown').toContain('count');
    expect(offends('views/x/A.svelte', M + 'const t = `${m.rows.length} services`;'), 'a template figure').toContain('count');
    expect(offends('views/x/A.svelte', M + 'const n = $derived(rows.length);'), 'a $derived alias').toContain('count');
    expect(offends('views/x/A.svelte', M + '<b>{a.length + b.length}</b>'), 'a sum of lengths').toContain('count');
    expect(offends('views/x/a.ts', M + 'const n = rows.filter((r) => r.bad)\n  .length;'), 'a filter broken over lines').toContain('count');
    expect(offends('views/x/a.ts', M + 'const n = Object.keys(m.byEnv).length + 1;'), 'a keyed sum in a module').toContain('count');
    expect(offends('views/x/A.svelte', M + '{#if rows.length}<ul></ul>{/if}'), 'a guard is no figure').not.toContain('count');
    // (M3) derive, widened: outcome/result words, any comparison, switch, includes over state words, two states compared, a mode ternary
    expect(offends('views/x/a.ts', M + "if (r.outcome === 'published') ok();"), 'an outcome word').toContain('derive');
    expect(offends('views/x/a.ts', M + "const bad = v.result !== 'Pass';"), 'a result comparison').toContain('derive');
    expect(offends('views/x/a.ts', M + 'switch (r.phase) { case 1: }'), 'a switch over a state').toContain('derive');
    expect(offends('views/x/a.ts', M + "const held = ['Held', 'Waiting'].includes(r.status);"), 'includes over state words').toContain('derive');
    expect(offends('views/x/a.ts', M + 'const same = a.state === b.state;'), 'two model states compared').toContain('derive');
    expect(offends('views/x/a.ts', M + "const w = r.mode === 'auto' ? 'Auto' : 'Manual';"), 'a mode ternary').toContain('derive');
    expect(offends('views/x/a.ts', "const w = r.status === 'x' ? 1 : 2;"), 'not typed from the models').not.toContain('derive');
    expect(offends('views/x/a.ts', M + "if (o[0] === 'restore') go();"), 'an operation name is no state').not.toContain('derive');
    // (R8-01, M-S1) count, widened again: a .map() chain's length, Object.values/entries, a named Set size, a local helper
    expect(offends('views/x/A.svelte', M + '<b>{m.rows.map((r) => r.env).length}</b>'), 'a .map() chain length shown').toContain('count');
    expect(offends('views/x/A.svelte', M + '<b>{Object.values(m.byEnv).length}</b>'), 'Object.values(..).length shown').toContain('count');
    expect(offends('views/x/A.svelte', M + 'const envs = new Set(m.rows.map((r) => r.env)).size;'), 'a Set size kept under a name').toContain('count');
    expect(offends('views/x/A.svelte', M + 'const envs = $derived(Object.entries(m.byEnv).length);'), 'a $derived Object.entries length').toContain('count');
    expect(offends('views/x/A.svelte', M + "const n = (xs: Row[]) => xs.length;\n<p>{plural(n(m.rows), 'row')}</p>"), 'a local helper').toContain('count');
    expect(offends('views/x/A.svelte', M + 'function many(xs: Row[]) { return xs.length; }\n<b>{many(m.rows)}</b>'), 'a local function').toContain('count');
    expect(offends('views/x/A.svelte', M + 'const n = (xs: Row[]) => xs.length;\n{#if n(rows) > 1}<ul></ul>{/if}'), 'a helper used as a guard').not.toContain('count');
    // (R8-04, M-S1) derive, widened again: a mode compared, a boolean state field as a condition, a field choosing two state words
    expect(offends('views/x/A.svelte', M + "{#if session.data.mode === 'shared'}<b></b>{/if}"), 'a mode compared').toContain('derive');
    expect(offends('views/x/A.svelte', M + '{#if r.held}<b>Held</b>{/if}'), 'a held field as a condition').toContain('derive');
    expect(offends('views/x/a.ts', M + 'const w = rows.filter((r) => !r.paused && r.ok);'), 'a paused field in a condition').toContain('derive');
    expect(offends('views/x/a.ts', M + "const w = r.frozen ? 'x' : 'y';"), 'a frozen ternary').toContain('derive');
    expect(offends('views/x/A.svelte', M + "<Sw status={s.verified ? 'ok' : 'unknown'} />"), 'a boolean choosing two state words').toContain('derive');
    expect(offends('views/x/A.svelte', M + "const s = r.status ? 'Ready' : 'Creating';"), 'a state word read for its truth').toContain('derive');
    expect(offends('views/x/A.svelte', M + "const s = r.status || 'Unknown';"), 'a fallback passes the word on').not.toContain('derive');
    expect(offends('views/x/A.svelte', M + 'const row = { held: !!r.held };'), 'a boolean passed on').not.toContain('derive');
    expect(offends('views/x/A.svelte', M + "const t = open ? 'Close' : 'Open';"), 'a UI toggle is no state').not.toContain('derive');
    // (R7-25) empty: a hand-written empty notice outside kit/Empty
    expect(offends('views/x/A.svelte', '<p class="more">No service uses it yet.</p>')).toContain('empty');
    expect(offends('views/x/A.svelte', "<p>{n ? '' : 'Nothing to review.'}</p>")).toContain('empty');
    expect(offends('views/x/A.svelte', '<Calm data-x="">Nothing to fix.</Calm>'), 'the known-empty line').not.toContain('empty');
    expect(offends('views/x/A.svelte', '<Empty title="No database yet" why="it keeps none" />'), 'kit/Empty carries it').not.toContain('empty');
    expect(offends('kit/Empty.svelte', '<p>No title given</p>'), 'the state part itself').not.toContain('empty');
    // (R10, S0) helper: a raw counting primitive outside data/; count via a local alias; a state word read for its truth
    expect(offends('views/x/A.svelte', M + 'const n = countWhere(m.rows, (r) => r.bad);'), 'countWhere in a view').toContain('helper');
    expect(offends('views/x/a.ts', 'const n = sumOf(rows, (r) => r.n);'), 'sumOf in a module').toContain('helper');
    expect(offends('views/x/A.svelte', M + '<b>{countOf(m.rows)}</b>'), 'countOf shown').toContain('helper');
    expect(offends('views/x/A.svelte', M + "<b>{fact('services', m.rows).total}</b>"), 'a registry fact').not.toContain('helper');
    expect(offends('views/x/A.svelte', M + 'const n = $derived(bad.length);\n<b>{n}</b>'), 'a $derived length alias shown').toContain('count');
    expect(offends('views/x/A.svelte', M + "const n = rows.length;\n<p>{plural(n, 'row')}</p>"), 'a const length alias in plural').toContain('count');
    expect(offends('views/x/A.svelte', M + 'const n = rows.length;\n{#if n > 2}<ul></ul>{/if}'), 'an alias used as a guard').not.toContain('count');
    expect(offends('views/x/A.svelte', M + '{#if r.status}<b>Ready</b>{/if}'), 'a state word read for its truth').toContain('derive');
    expect(offends('views/x/a.ts', M + 'if (op.phase && go) run();'), 'a phase in a condition').toContain('derive');
    expect(offends('views/x/A.svelte', M + '{#if r.statusText}<b></b>{/if}'), 'another field').not.toContain('derive');
    // (R10, R9-17) auditq: an object's Audit log linked by free text, never by the exact object
    expect(offends('views/x/A.svelte', "<a href={withQ('#/audit', { q: svc })}>See in Audit log</a>"), 'a free-text audit link').toContain('auditq');
    expect(offends('views/x/A.svelte', "<a href={objectAuditHref(svc, { digest: d })}>See in Audit log</a>"), 'the exact-object link').not.toContain('auditq');
    expect(offends('views/x/A.svelte', "<a href={withQ('#/audit', { q: res.digest, focus: res.digest })}>x</a>"), 'a record by its digest').not.toContain('auditq');
    // (R11, S1) count, widened: Array.from, a counting ternary reduce, a local counting function, a loop counter
    expect(offends('views/x/A.svelte', M + '<b>{Array.from(m.rows).length}</b>'), 'Array.from(..).length shown').toContain('count');
    expect(offends('views/x/a.ts', M + 'const n = rows.reduce((n, r) => (r.bad ? n + 1 : n), 0);'), 'a reduce counting with a ternary').toContain('count');
    expect(offends('views/x/A.svelte', M + 'function bad(xs: Row[]) { return xs.filter((x) => x.bad).length; }\n<b>{bad(m.rows)}</b>'), 'a local function counting').toContain('count');
    expect(offends('views/x/A.svelte', M + 'const bad = (xs: Row[]) => xs.map((x) => x.n).filter(Boolean).length;\n<p>{plural(bad(m.rows), \'row\')}</p>'), 'a .map().filter() chain in a helper').toContain('count');
    expect(offends('views/x/A.svelte', M + 'let n = 0;\nfor (const r of rows) if (r.bad) n++;\n<b>{n}</b>'), 'a loop counter shown').toContain('count');
    expect(offends('views/x/A.svelte', M + 'let n = 0;\nfor (const r of rows) n++;\n{#if n > 1}<ul></ul>{/if}'), 'a loop counter as a guard').not.toContain('count');
    expect(offends('views/x/A.svelte', M + 'for (let i = 0; i < 9; i++) await tick();\nconst k = `${i}`;'), 'a for header\'s index is no counter').not.toContain('count');
    expect(offends('views/x/A.svelte', M + 'function w(xs: Row[]) { return xs.map((x) => x.name).join(); }\n<b>{w(m.rows)}</b>'), 'a helper that counts nothing').not.toContain('count');
    // (R11, S1) derive, widened: a lookup table keyed by a raw state word, a local helper returning a state word
    expect(offends('views/x/a.ts', M + "const s = { running: 'ok', failed: 'error' }[m.phase];"), 'an inline lookup table').toContain('derive');
    expect(offends('views/x/a.ts', M + "const T = { running: 'ok', failed: 'error' };\nconst s = T[m.phase];"), 'a named local table').toContain('derive');
    expect(offends('views/x/a.ts', M + 'const s = TONE[m.status];'), 'a table constant').toContain('derive');
    expect(offends('views/x/a.ts', M + "function word(p: string) { switch (p) { case 'Running': return 'ready'; default: return 'unknown'; } }\nconst w = word(m.phase);"), 'a local state helper').toContain('derive');
    expect(offends('views/x/a.ts', M + 'const s = TONE[m.state];'), 'the server\'s own tone word').not.toContain('derive');
    expect(offends('views/x/a.ts', M + "function word(p: string) { return p.toUpperCase(); }\nconst w = word(m.phase);"), 'a helper that returns no state word').not.toContain('derive');
    // await: a raw read in markup, outside the read-state components
    expect(offends('views/x/A.svelte', '{#await readX() then v}{v.n}{/await}')).toContain('await');
    expect(offends('kit/Waiting.svelte', '{#await p}{/await}')).not.toContain('await');
  });
});
