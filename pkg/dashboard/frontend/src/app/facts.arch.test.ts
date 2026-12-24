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
// ALLOW names every file that still offends, with its owner lane (the lane that owns its directory, laneOf) and why. A
// lane deletes its entries by moving the file onto the selectors; an entry that no longer offends fails too, so the list
// only shrinks. It must be empty at merge.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { execFileSync } from 'node:child_process';
import { ALLOW_BY_LANE, LANES, laneOf, type AllowEntry, type Lane, type Rule } from './facts.allow.ts';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === '__snapshots__' || f === 'testdata' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
// the allowlist files hold the rule names as text, so they are no source to judge
const all = files(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const).filter(([f]) => !f.startsWith('data/') && !/^facts\.allow\./.test(f));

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
const drawn = (c: string, n: string, call = false) => new RegExp(String.raw`(?:plural\(\s*|(?<![=$\w.])\{\s*|\$\{\s*)${n}${call ? String.raw`\(` : String.raw`\s*[}),]`}`).test(c);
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
  const loops = [...c.matchAll(/let\s+(\w+)\s*=\s*0\s*[;\n]/g)].map((m) => m[1]).filter((n) => new RegExp(String.raw`\b${n}\s*(?:\+\+|\+=\s*1\b)`).test(c));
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

// laneOf and LANES live in facts.allow.ts (the lane ownership of the round 11 split), so facts.figures.test.ts reads the
// same rule without importing this test.
export { laneOf, LANES } from './facts.allow.ts';
export type { Lane };

// the union of the per-lane files (facts.allow.<lane>.ts); a file named by two lanes fails below
export const ALLOW: Record<string, AllowEntry> = Object.assign({}, ...LANES.map((l) => ALLOW_BY_LANE[l]));
const allowCount = (): number => LANES.reduce((n, l) => n + Object.keys(ALLOW_BY_LANE[l]).length, 0);
// the entries a ref's allowlist holds (origin/main once #681 merges); null when that ref has no split allowlist yet
function countAt(ref: string): number | null {
  try {
    return LANES.reduce((n, l) => n + (execFileSync('git', ['show', `${ref}:pkg/dashboard/frontend/src/app/facts.allow.${l}.ts`], { cwd: APP, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).match(/^ {2}'[^']+': \['/gm)?.length ?? 0), 0);
  } catch { return null; }
}

describe('the facts layer: one selector per fact (lane sources, rounds 5 to 8)', () => {
  it('no view or component outside data/ re-derives a fact, unless it is on the allowlist', () => {
    const bad = all.flatMap(([f, s]) => { const r = offends(f, s).filter((x) => !(ALLOW[f]?.[2] ?? []).includes(x)); return r.length ? [`${f}: ${r.join(',')}`] : []; });
    expect(bad).toEqual([]);
  });
  it('every allowlist entry still offends (the list only shrinks)', () => {
    const src = new Map(all);
    const stale = Object.entries(ALLOW).flatMap(([f, [, , rules]]) => { const s = src.get(f); if (s === undefined) return [`${f}: gone`]; const now = offends(f, s); return rules.filter((r) => !now.includes(r)).map((r) => `${f}: ${r} no longer offends`); });
    expect(stale).toEqual([]);
  });
  it('every entry names the lane that owns its directory, and why, in that lane\'s file only', () => {
    for (const l of LANES) for (const [f, [lane, why]] of Object.entries(ALLOW_BY_LANE[l])) { expect(lane, f).toBe(laneOf(f)); expect(l, `${f} sits in facts.allow.${l}.ts`).toBe(lane); expect(why.length, f).toBeGreaterThan(10); }
    expect(Object.keys(ALLOW).length, 'a file named by two lanes').toBe(allowCount());
  });
  it('the ratchet: the allowlist never grows (facts.allow.count, and origin/main once it carries the split)', () => {
    const cap = Number(readFileSync(join(APP, 'facts.allow.count'), 'utf8').trim());
    expect(Number.isInteger(cap)).toBe(true);
    expect(allowCount(), 'adding an entry fails: migrate the file instead').toBeLessThanOrEqual(cap);
    const main = countAt('origin/main');
    if (main !== null) expect(allowCount(), 'more entries than origin/main').toBeLessThanOrEqual(main);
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
  it('laneOf names the lane of each directory (round 11 split)', () => {
    const want: Record<Lane, string[]> = {
      sources: ['kit/Fig.svelte', 'kit/Num.svelte', 'kit/Metrics.svelte', 'kit/homeFigs.ts', 'kit/Spark.svelte', 'kit/Waffle.svelte', 'kit/Treemap.svelte', 'kit/PagedList.svelte', 'kit/Pager.svelte', 'kit/CursorPager.svelte', 'kit/Legend.svelte', 'views/ops/ViewMetrics.svelte', 'views/ops/SrcHub.svelte', 'views/ops/SrcRepos.svelte', 'views/ops/ops.ts', 'views/ops/area.ts', 'views/ops/ViewRuns.svelte', 'views/ops/CostLens.svelte', 'views/entity/ViewCluster.svelte'],
      flows: ['kit/Timeline.svelte', 'kit/TimelineFilters.svelte', 'kit/AuditSection.svelte', 'kit/AudRow.svelte', 'kit/ChainOne.svelte', 'kit/ActionConfirm.svelte', 'kit/agentEntry.svelte.ts', 'kit/agentGuard.ts', 'AgentsDialog.svelte', 'views/ops/ViewAudit.svelte', 'views/ops/AudCard.svelte', 'views/ops/AudChain.svelte', 'views/ops/AudSaved.svelte', 'views/ops/AudStrip.svelte', 'views/offerings/ViewOffering.svelte', 'views/ops/ViewAddCluster.svelte', 'views/ops/ViewConnect.svelte', 'views/ops/SrcSetup.svelte', 'views/delivery/DlvDecision.svelte', 'views/delivery/EnvCreate.svelte', 'views/entity/ViewExternal.svelte', 'kit/validation.ts', 'kit/ChangeFlow.svelte'],
      ax: ['kit/human.ts', 'kit/vocab.ts', 'kit/words.ts', 'kit/labels.ts', 'kit/Term.svelte', 'kit/GlossTip.svelte', 'kit/LearnMore.svelte', 'GlossaryDialog.svelte', 'AgentPrompt.svelte', 'views/changes/ViewChanges.svelte', 'views/delivery/ViewStage.svelte', 'views/delivery/DlvHistoryView.svelte', 'views/entity/ViewTarget.svelte', 'views/entity/ViewContract.svelte', 'kit/prompts.ts', 'kit/LogView.svelte'],
      builder: ['kit/keep.ts', 'kit/doors.ts', 'kit/BuildLevel.svelte', 'views/arrives/ServiceBuilder.svelte', 'views/arrives/BuildPath.svelte', 'views/arrives/ViewVuln.svelte', 'iso/scenes.ts', 'kit/PendingDrafts.svelte'],
      shell: ['main.ts', 'Frame.svelte', 'Root.svelte', 'kit/acting.ts', 'kit/Empty.svelte', 'views/home/ViewHome.svelte', 'views/entity/ViewService.svelte', 'views/entity/ViewDataBox.svelte', 'views/entity/ViewPerson.svelte', 'PageHeader.svelte', 'map/FleetMap.svelte', 'map/focus.svelte.ts'],
    };
    for (const l of LANES) expect(want[l].filter((f) => laneOf(f) !== l), l).toEqual([]);
    // every named file exists, so a rename cannot leave the rule pointing at nothing
    const src = new Set(all.map(([f]) => f));
    expect(Object.values(want).flat().filter((f) => !src.has(f))).toEqual([]);
  });
});

// Round 12 (lane facts, R11-01, RC12): a figure of services by their worst severity or state (services.error,
// services.warning), of a list's total past its page, or of the fleet's services is a SERVED fact (pkg/facts), read with
// fact(key, scope). This walks every source under src/app, data/ included (the duplicates of rounds 6 to 11 moved there:
// domainStates, serviceSeverity, clusterServices, ownerModel's err/warn), and fails one that tallies by severity or state
// itself or counts a served key from rows; there is no allowlist.
const TALLY: readonly RegExp[] = [
  // a filtered length by a state or severity word: rows.filter((s) => s.state === 'err').length
  /\.filter\(\(?\w+\)?\s*=>\s*[\w.?]+\.(?:state|severity)\s*===\s*'(?:err|warn|error|warning)'\s*\)\s*\.length/,
  // a counting helper by one: countWhere(rows, (x) => x.severity === 'error')
  /(?:countWhere|whereFig)\([^;\n]*\.(?:state|severity)\s*===\s*'(?:err|warn|error|warning)'/,
  // a worst-severity rank kept per key: worst.set(k, Math.max(..., r)) over 'error' and 'warning'
  /severity\s*===\s*'error'\s*\?\s*2\s*:[^;\n]*'warning'\s*\?\s*1/,
];
export const tallies = (s: string) => TALLY.some((r) => r.test(s.replace(/\/\/.*$/gm, '')));
describe('served facts: no surface counts what the server counts (round 12, lane facts)', () => {
  const every = files(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const).filter(([f]) => f !== 'data/fact.svelte.ts' && !/^facts\.allow\./.test(f));
  it('nothing under src/app, data/ included, tallies services by severity or state', () => {
    expect(every.filter(([, s]) => tallies(s)).map(([f]) => f)).toEqual([]);
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(tallies("const err = services.filter((s) => s.state === 'err').length;")).toBe(true);
    expect(tallies("const n = countWhere(items, (x) => x.severity === 'error');")).toBe(true);
    expect(tallies("const r = f.severity === 'error' ? 2 : f.severity === 'warning' ? 1 : 0;")).toBe(true);
    expect(tallies("const E = fact('services.error', { domain: m.name }, 12);")).toBe(false);
  });
});
