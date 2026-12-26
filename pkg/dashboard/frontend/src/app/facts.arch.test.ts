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
// There is no allowlist and no folder left out (round 12, lane facts; convergence round 2, items 9 to 11; round 4, item 7):
// every file, data/ and the client included, typed from the models or not, is judged by every rule (count, derive, tally,
// perm, draft, await, auditq, empty) and by the counting-body rule (helper, judged by what a function's body does, never by
// its name: in data/ any counting body, elsewhere one whose count the file or an importer draws as a figure). Only raw is a boundary rule by
// definition: it says a file outside the client and its selectors reads the server through them, so it judges those files.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative, posix } from 'node:path';
export type Rule = 'raw' | 'perm' | 'draft' | 'tally' | 'count' | 'derive' | 'await' | 'empty' | 'helper' | 'auditq';

const APP = __dirname;
const LIB = join(APP, '..', 'lib');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.(test|typetest)\.ts$/.test(f) && !/(^|\/)testkit\.ts$/.test(f) ? [p] : []; });
// (R12, lane facts) every source under src/app AND src/lib (the fleet map's drawing and modes, the formatters, the headline):
// a figure drawn from lib is judged as one drawn from a view. No folder and no file is left out (generated and test data included).
// The data layer is the selectors (src/app/data) and the client they read through (lib/api.ts, its transport and the
// session store): what every other file must not import or re-derive, judged by the selector rules below.
const every = [...files(APP), ...files(LIB)].map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const);
// the client and its selectors: what the raw rule's boundary is (every other rule judges them like any file). The client is
// judged by what its code does: a lib module that reaches the server (fetch, the generated client, or the transport it builds)
const reachesServer = (s: string) => /(^|[^.\w])fetch\(|\bcreateClient\(|from\s+'\.\/transport'/.test(s.replace(/\/\/.*$/gm, ''));
const inData = (f: string, s: string) => f.startsWith('data/') || (f.startsWith('../lib/') && reachesServer(s));
const all = every;
const dataFiles = every.filter(([f, s]) => inData(f, s));

const PERM = ['canChange', 'viewOnly', 'decide', 'access', 'changeBlocked', 'ownerOfKind', 'accessOf', 'typeAccess'];
// a type-only import is erased at build time, so it reads nothing: it never counts as reading the raw client
const imports = (s: string) => [...s.matchAll(/import\s+(type\s+)?\{([^}]*)\}\s+from\s+'([^']+)'/g)].map((m) => ({ typeOnly: !!m[1], names: m[2].split(',').map((x) => x.trim().replace(/^type\s+/, '').split(/\s+as\s+/)[0]), from: m[3] }));
// a file typed from the server's models: a value or a type from data/ (every selector answers model rows), lib/api or the
// generated schema. Reading the rows through a selector module does not make counting them in a view right.
// a lib module reads the models by a relative path: ./api, ../api, ./generated/…, or the fleet map's lens types (./lens)
const typedFromModels = (s: string) => /from\s+'[^']*(\/data\/|lib\/api(\.ts)?'|lib\/generated)/.test(s) || /from\s+'(?:\.\.?\/)+(?:api|generated)\/[^']+'/.test(s) || /from\s+'(?:\.\.?\/)+(?:api|fleetMap\/lens|lens)(?:\.ts)?'/.test(s);
// (convergence round 3, item 13) a module that imports the models by a relative path into api/ or generated/ ('../api/
// delivery.ts', './api/foo.ts', './generated/schema.ts') is typed from them: that form was read as untyped before and let
// most of data/ through the count and derive rules
const judged = (_f: string, s: string) => typedFromModels(s);
// a comment is cut until none is left, so a nested or broken <!-- never survives one pass (CodeQL js/incomplete-multi-character-sanitization)
const uncommented = (s: string) => { let t = s.replace(/\/\/.*$/gm, ''), u = ''; while (u !== t) { u = t; t = t.replace(/<!--[\s\S]*?-->/g, ''); } return t; };
// (R7-05, M3) a state inferred from a state: a condition on a model's status, phase, state, verdict, outcome or result
// word, a switch over one, an includes() over state words, two model states compared, or a comparison on a model's mode.
// (R8-04, M-S1) widened: a state word read for its truth (a ternary, &&, ||, !, {#if}, if), a ready/held/paused/frozen/
// pending field read as a condition ({#if}, if, a ternary, &&), and any model field choosing between two state words.
const W = 'status|phase|state|verdict|outcome|result|mode';
const B = 'ready|held|paused|frozen|pending';
const S = 'ready|running|held|paused|frozen|pending|waiting|approved|rejected|published|failed|passed|blocked|creating|requested|connected|disconnected|healthy|unhealthy|unknown|active|expired|done|draft|joined|silent|stale|ok|error|compliant|noncompliant|conformant|drifted|in sync|out of sync';
export const DERIVE: readonly RegExp[] = [
  // a fact's own state (data/fact.svelte.ts: loading, unknown or known, words no model state uses) is read to narrow the
  // union, never inferred from another state: comparing it to 'known' or 'loading' is no derivation
  new RegExp(String.raw`\.(?:${W})\s*[!=]==?\s*'(?!(?:known|loading)')[A-Za-z][\w-]*'`),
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
  // (convergence round 2, item 11) a generic (<T>) or async arrow is a local function too
  // a parameter list may hold a function type ((x: T) => string): one level of parentheses inside it
  // (convergence round 4, item 8) a declared return type that is an object literal (`): { rows: T[]; total: number } {`)
  // is skipped, braces balanced, before the body brace is taken: the body, not the type, is what is judged
  for (const m of c.matchAll(/(?:function\s+(\w+)\s*(?:<[^>()]*>)?\s*\((?:[^()]|\([^()]*\))*\)\s*(?::\s*(?:\{(?:[^{}]|\{[^{}]*\})*\}|[^{=]*?)\s*)?\{|(?:const|let)\s+(\w+)\s*=\s*(?:async\s*)?(?:\$derived\.by\(\s*)?(?:<[^>()]*>)?\((?:[^()]|\([^()]*\))*\)\s*(?::\s*(?:\{(?:[^{}]|\{[^{}]*\})*\}\s*|[\w<>[\]| ]+))?=>\s*(\{)?)/g)) {
    const name = m[1] ?? m[2], at = m.index + m[0].length;
    if (m[1] || m[3]) { let d = 1, i = at; for (; i < c.length && d; i++) d += c[i] === '{' ? 1 : c[i] === '}' ? -1 : 0; out.push({ name, body: c.slice(at, i) }); }
    else out.push({ name, body: c.slice(at, c.indexOf('\n', at) < 0 ? c.length : c.indexOf('\n', at)) });
  }
  return out;
}
// a figure drawn from a name: {n}, ${n}, plural(n, ..), or a call of it, {n(..)}, ${n(..)}, plural(n(..), ..)
// (R12) a statement block's brace (after `)`, `=>`, else or try) opens code, never a figure in markup
const drawn = (c: string, n: string, call = false) => new RegExp(String.raw`(?:plural\(\s*|(?<![=$\w.]|\)\s*|=>\s*|else\s*|try\s*)\{\s*|\$\{\s*)${n}${call ? String.raw`\(` : String.raw`\s*[}),]`}`).test(c);
// (convergence round 2, item 11) helper, judged by the body: a function, under any name, whose body counts rows for a figure
// (a filtered length, a summing or counting reduce, Array.from(..).length, or a helper that answers a list's length), so
// renaming nWhere, nSum, tallyBy, rowCount or a *Figs selector never evades it. A counter that only numbers an id (seq++,
// a uniquifying n++) answers no figure, so a bare increment is no count here; movedCounts and the count rule catch one drawn.
const COUNT_BODY = /\.filter\(\(?[\w, ]*\)?\s*=>[^;\n]*?\)\.length\b|\.filter\(\w+\)\.length\b|\.reduce\(\s*\(\s*\w+\s*,\s*\w+\s*\)\s*=>\s*\(?[^;\n]*?(?:\w+\s*\+|\?\s*\w+\s*\+\s*1)|Array\.from\([^;\n]*?\)\.length|^\s*\(?\s*[\w.?]+\??\.length\s*(?:\?\?\s*0)?\s*\)?\s*;?\s*$|plural\(\s*[\w.?]+\??\.length\b|\.set\([^;\n]*\(\s*[\w.]+\.get\([^;\n]*\)\s*\?\?\s*0\s*\)\s*\+\s*1/m;
export const countingFns = (s: string): string[] => defs(uncommented(s)).filter((d) => COUNT_BODY.test(d.body.replace(/for\s*\([^)]*\)/g, ''))).map((d) => d.name);
export const HELPER = { test: (s: string) => countingFns(s).length > 0 };
export const offendsData = (s: string): Rule[] => (HELPER.test(s) ? ['helper'] : []);
// movedCounts: each component or lib file that imports, from a data/ module, a function whose body counts rows, and draws
// its result as a figure ({f(..)}, ${f(..)}, plural(f(..), ..))
const COUNTING = /\.filter\([^;\n]*?\)\.length\b|\.reduce\(\s*\(\s*\w+\s*,\s*\w+\s*\)\s*=>\s*\(?[^;\n]*?(?:\w+\s*\+|\?\s*\w+\s*\+\s*1)|\b\w+\s*(?:\+\+|\+=\s*1\b)|Array\.from\([^;\n]*?\)\.length/;
// an import's module, resolved against the importing file (both relative to src/app), so a counter is matched in the
// module it is imported from, never in another module that defines a function of the same name
const resolve = (f: string, from: string) => { const p = posix.normalize(posix.join(posix.dirname(f), from)); return /\.(ts|svelte)$/.test(p) ? [p] : [p + '.ts', p + '.svelte', p + '/index.ts']; };
export function movedCounts(data: readonly (readonly [string, string])[], views: readonly (readonly [string, string])[]): string[] {
  const counters = new Set(data.flatMap(([f, s]) => defs(uncommented(s)).filter((d) => COUNTING.test(d.body.replace(/for\s*\([^)]*\)/g, ''))).map((d) => `${f}#${d.name}`)));
  // a name re-exported (export { n } from './m') is followed to the module that defines it
  const src = new Map([...data, ...views, ...every]);
  const home = (f: string, from: string, n: string, hops = 0): string | undefined => { for (const m of resolve(f, from)) { if (counters.has(`${m}#${n}`)) return m; const t = src.get(m); if (t && hops < 8) for (const r of t.matchAll(/export\s*\{([^}]*)\}\s*from\s*'([^']+)'/g)) { const ns = r[1].split(',').map((x) => x.trim().replace(/^type\s+/, '').split(/\s+as\s+/)); const hit = ns.find((x) => (x[1] ?? x[0]) === n); if (hit) { const at = home(m, r[2], hit[0], hops + 1); if (at) return at; } } } return undefined; };
  return views.flatMap(([f, s]) => { const c = uncommented(s); return imports(s).filter((i) => !i.typeOnly && /^\./.test(i.from)).flatMap((i) => i.names.flatMap((n) => { const at = home(f, i.from, n); return at && drawn(c, n, true) ? [`${f}: ${n} (${at})`] : []; })); });
}
export function offends(f: string, s: string): Rule[] {
  const out: Rule[] = [];
  const im = imports(s);
  const c = uncommented(s);
  if (!inData(f, s) && (im.some((i) => !i.typeOnly && ((/(^|\/)data\/api\/|(^|\/)api\/[A-Za-z]+\.ts$/.test(i.from) && !/\/kit\//.test(i.from)) || /(^|\/)lib\/api(\.ts)?$/.test(i.from))) || /(^|[^.\w])fetch\(/.test(s.replace(/\/\/.*$/gm, '')))) out.push('raw');
  if (im.some((i) => /lib\/session/.test(i.from) && i.names.some((n) => PERM.includes(n)))) out.push('perm');
  if (/(localStorage|sessionStorage)\.(get|set|remove)Item\([^)]*draft/i.test(s) || (/(localStorage|sessionStorage)\.setItem\(/.test(s) && /const \w+ = '[^']*draft[^']*';/i.test(s))) out.push('draft');
  if (/'finding'\)\}\s*fail/.test(s)) out.push('tally');
  // a .ts module may count rows (a layout, a word count) only as a figure it shows: there only a filtered row count counts
  // (round 4, item 7) a filtered length compared (`> 1`, `=== 0`) is a guard, no figure
  const filtered = /(?<!split\([^)]*\))\.filter\([^;\n]*?\)\.length\b(?!\s*(?:[<>]=?|[!=]==?))/.test(c) || /\.filter\([^;]*?\)\s*\n\s*\.length\b(?!\s*(?:[<>]=?|[!=]==?))/.test(c);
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
  // (convergence round 4, item 7) every file is judged, typed from the models or not, and a .ts module's plural(x.length)
  // or `${x.length}` figure is a figure as much as a component's
  const tsShown = new RegExp(String.raw`plural\(\s*${LEN}`).test(c) || new RegExp(String.raw`\$\{\s*${LEN}\s*\}`).test(c);
  if (filtered || keyed || tern || tsShown || (f.endsWith('.svelte') && (shown || named || viaHelper || viaAlias || fromLen || viaCounter || viaLoop))) out.push('count');
  // helper, in every file (round 4, item 7): in data/ any counting body; elsewhere a counting body whose result the file
  // draws as a figure (a layout's column count or a hash loop draws none); movedCounts judges one an importer draws
  if (inData(f, s) ? HELPER.test(s) : countingFns(s).some((n) => drawn(c, n, true))) out.push('helper');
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
  if (judged(f, c) && derive) out.push('derive');
  if (/\{#await\s/.test(c)) out.push('await');
  // (R7-25, RC60) an empty notice written by hand ("No service yet", "Nothing to review.") instead of kit/Empty, which
  // requires the cause and the fixing action; kit/Calm is the one known-empty line ("Nothing to fix." with its check mark)
  if (f.endsWith('.svelte') && /(>|')\s*(No|Nothing) [a-z][^<'{]{3,60}(<|')/.test(c.replace(/<Calm[^>]*>[\s\S]*?<\/Calm>/g, ''))) out.push('empty');
  return out;
}

// (convergence round 2, coordinator decision) domain state comes from the server; the client's own interaction state (a
// write in flight, its Undo hold as the HTTP layer polls it, a paused poll) is no domain fact. It lives in ONE declared
// module, data/interaction.ts, judged by every rule above like any file, and held to its boundary here: it imports nothing
// (no model, no client, no state word table), and every function it exports reads only the interaction states it declares
// (export type <Name>State), so it cannot read or combine a domain field. A domain state word is read from the server's
// state words (data/states.ts, pkg/facts States) or the server's own record, never decided here.
export const INTERACTION = 'data/interaction.ts';
export function interactionBreaks(s: string): string[] {
  const c = uncommented(s), out: string[] = [];
  if (/^\s*import\b/m.test(c)) out.push('import');
  const states = [...c.matchAll(/export type (\w+State)\b/g)].map((m) => m[1]);
  for (const m of c.matchAll(/export const (\w+)\s*=\s*\(([^)]*)\)\s*(?::[^=]+)?=>/g)) if (m[2].trim() && !states.some((t) => new RegExp(String.raw`:\s*(?:\{[^}]*\b${t}\b[^}]*\}|${t})\s*$`).test(m[2].trim()))) out.push(m[1]);
  for (const m of c.matchAll(/export (?:function|let|var|class)\s+(\w+)/g)) out.push(m[1]);
  return out;
}
describe('interaction state: one declared module that reads no domain field (convergence round 2)', () => {
  it('data/interaction.ts exists, imports nothing and exports only readers of its own interaction states', () => {
    const src = every.find(([f]) => f === INTERACTION)?.[1];
    expect(src, INTERACTION).toBeDefined();
    expect(interactionBreaks(src!)).toEqual([]);
  });
  it('the boundary catches a module that reads a model or a domain field (seeded)', () => {
    const ok = "export type PendingState = 'waits' | 'sending';\nexport const waits = (p: { state: PendingState }) => p.state === 'waits';";
    expect(interactionBreaks(ok)).toEqual([]);
    expect(interactionBreaks("import type { Op } from '../../lib/api.ts';\n" + ok), 'a model import').toEqual(['import']);
    expect(interactionBreaks(ok + "\nexport const held = (s: { phase?: string }) => s.phase === 'Held';"), 'a domain field').toEqual(['held']);
    expect(interactionBreaks(ok + "\nexport function held(s: { phase?: string }) { return s.phase === 'Held'; }"), 'a function export').toEqual(['held']);
  });
});

describe('the facts layer: one selector per fact, nothing excused (rounds 5 to 12)', () => {
  it('no view, component or lib module outside the data layer re-derives a fact', () => {
    const bad = all.flatMap(([f, s]) => { const r = offends(f, s); return r.length ? [`${f}: ${r.join(',')}`] : []; });
    expect(bad).toEqual([]);
  });
  it('no data-layer module keeps a generic counting helper (a duplicate count moved into data/ fails too)', () => {
    expect(dataFiles.flatMap(([f, s]) => (offendsData(s).length ? [f] : []))).toEqual([]);
  });
  // (round 13, lane facts) data/ is judged by what its functions do, not by their names: a function a data/ module defines
  // whose body counts rows (a filtered length, a summing or counting reduce, a counter loop) and that a component or lib
  // module imports and draws as a figure is a count moved into data/, whatever it is called
  it('no component draws a figure a data/ function counted (a counting helper renamed or moved into data/)', () => {
    expect(movedCounts(dataFiles, all)).toEqual([]);
  });
  // (round 4, item 7) and none draws a figure any module's function counted: a kit or lib helper is judged like data/'s
  it('no file draws a figure another module\'s function counted', () => {
    expect(movedCounts(all, all)).toEqual([]);
  });
  it('the moved-count detector catches a renamed helper (seeded)', () => {
    const data = [['data/x.ts', 'export const tally = (rows: R[]) => rows.filter((r) => r.bad).length;\nexport const name = (r: R) => r.n;']] as const;
    expect(movedCounts(data, [['views/A.svelte', "import { tally } from '../data/x.ts';\n<b>{tally(rows)}</b>"]])).toEqual(['views/A.svelte: tally (data/x.ts)']);
    expect(movedCounts(data, [['views/A.svelte', "import { name } from '../data/x.ts';\n<b>{name(r)}</b>"]])).toEqual([]);
    expect(movedCounts(data, [['views/A.svelte', "import { tally } from '../kit/y.ts';\n<b>{tally(rows)}</b>"]]), 'a same-named function of another module').toEqual([]);
    expect(movedCounts(data, [['views/A.svelte', "import { tally } from '../data/x.ts';\n{#if tally(rows)}<b></b>{/if}"]]), 'a guard').toEqual([]);
  });
  it('a relative import into api/ or generated/ makes a module typed from the models (round 3, item 13)', () => {
    for (const from of ['../api/delivery.ts', './api/foo.ts', '../../data/api/x.ts', './generated/schema.ts', '../api/x'])
      expect(offends('data/x.ts', `import type { M } from '${from}';\nconst s = r.phase === 'Held' ? 'a' : 'b';`), from).toContain('derive');
    expect(offends('data/ax/delivery.ts', "import type { DlvModel } from '../api/delivery.ts';\nconst n = M.toks.filter((t) => t.held).length;"), 'the R11 hole').toContain('count');
  });
  it('walks src/lib too, with the lib modules\' own model imports', () => {
    expect(every.some(([f]) => f === '../lib/fleetMap/render.ts') && every.some(([f]) => f === '../lib/fleetMap/modes.ts')).toBe(true);
    expect(all.some(([f]) => f === '../lib/fleetMap/render.ts')).toBe(true);
    expect(offends('../lib/fleetMap/x.ts', "import type { MapGroup } from './lens';\nconst n = gs.filter((g) => g.bad).length;")).toContain('count');
    expect(offends('../lib/x.ts', "import type { Stats } from './api.ts';\nconst n = xs.filter((x) => x.bad).length;")).toContain('count');
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(offends('views/x/A.svelte', "import { readX } from '../../data/api/entity.ts';")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { api } from '../../lib/api.ts';")).toContain('raw');
    expect(offends('views/x/a.ts', "import type { CfDraft } from '../../data/api/arrives.ts';")).not.toContain('raw');
    expect(offends('kit/a.ts', "import type { Session } from '../../lib/api.ts';"), 'a type of the client reads nothing').not.toContain('raw');
    expect(offends('views/x/A.svelte', "const r = await fetch('/api/x');")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { canChange } from '../../lib/session.svelte.ts';")).toContain('perm');
    expect(offends('kit/acting.ts', "import { canChange } from '../lib/session.svelte.ts';"), 'no file is excused, kit/acting.ts included').toContain('perm');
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
    expect(offends('views/x/A.svelte', 'const n = words.filter((w) => w).length;'), 'every file is judged, typed from the models or not (round 4, item 7)').toContain('count');
    expect(offends('kit/a.ts', "const t = plural(rows.length, 'problem');"), 'plural(x.length) in a .ts module').toContain('count');
    expect(offends('kit/a.ts', 'const dup = rows.filter((r) => r.k === k).length > 1;'), 'a filtered length compared is a guard').not.toContain('count');
    expect(offends('kit/a.ts', 'const t = `${rows.length} warnings`;'), '`${x.length}` in a .ts module').toContain('count');
    expect(offends('views/x/A.svelte', 'const n = (xs: R[]) => xs.filter((r) => r.bad).length;\n<b>{n(rows)}</b>'), 'a counting body outside data/ drawn (round 4, item 7)').toContain('helper');
    expect(offends('kit/a.ts', 'const cols = (xs: R[]) => xs.filter((r) => r.wide).length;\nconst w = 100 / cols(rows);'), 'a layout count draws no figure').not.toContain('helper');
    // (round 4, item 8) a return type that is an object literal is skipped; the body behind it is judged (found.ts's signature)
    expect(countingFns("export function bringInRest<T extends { n: string; xrd: boolean }>(listed: readonly { id: string }[], inferred: readonly T[], waiting: ReadonlyMap<string, string> = new Map()): { rows: T[]; total: number; said: string } {\n  const rows = inferred.filter((o) => !waiting.has(o.n));\n  const made = rows.filter((o) => o.xrd).length;\n  return { rows, total: rows.length, said: `${made}` };\n}"), 'found.ts').toEqual(['bringInRest']);
    expect(countingFns("const f = (xs: R[]): { n: number } => ({ n: xs.filter((x) => x.bad).length });"), 'an arrow with an object return type').toEqual(['f']);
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
    expect(offends('kit/Empty.svelte', '<p>No title given</p>'), 'no file is excused, kit/Empty included').toContain('empty');
    // (R10, S0) helper: a raw counting primitive outside data/; count via a local alias; a state word read for its truth
    // (item 11) a counting helper is judged by its body in data/ (offendsData below); in a view its figure is the count rule's
    expect(offends('data/x.ts', 'export const anyName = <T>(rows: T[], p: (x: T) => boolean) => rows.filter(p).length;'), 'a counting body in data/').toContain('helper');
    expect(offends('views/x/A.svelte', M + 'const n = (xs: Row[]) => xs.filter((r) => r.bad).length;\n<b>{n(m.rows)}</b>'), 'a counting helper drawn in a view').toContain('count');
    expect(offends('views/x/A.svelte', M + "<b>{fact('services', m.rows).total}</b>"), 'a registry fact').not.toContain('helper');
    expect(offendsData("export const listSaid = <T>(rows: T[], one: string) => plural(rows.length, one);"), 'a helper defined in data/').toEqual(['helper']);
    // (item 11) judged by the body, never by the name: the helpers of rounds 10 and 11 under any name
    expect(offendsData("const nWhere = <T>(rows: readonly T[], p: (x: T) => unknown) => (rows ?? []).filter(p).length;"), 'nWhere').toEqual(['helper']);
    expect(offendsData("const anyName = <T>(rows: readonly T[], f: (x: T) => number) => (rows ?? []).reduce((a, x) => a + (f(x) ?? 0), 0);"), 'nSum renamed').toEqual(['helper']);
    expect(offendsData("export const rowCount = (rows: readonly unknown[] | null) => (rows?.length ?? 0);"), 'rowCount').toEqual(['helper']);
    expect(offendsData("export function tallyBy<T>(rows: readonly T[], k: (x: T) => string) {\n  const n = new Map<string, number>();\n  for (const x of rows) n.set(k(x), (n.get(k(x)) ?? 0) + 1);\n  return rows.map((it) => ({ it, n: n.get(k(it))! }));\n}"), 'tallyBy').toEqual(['helper']);
    expect(offendsData("export const svcFigs = (m: M) => ({ comp: (c: string) => m.targets.filter((t) => t.comp === c).length });"), 'a *Figs selector').toEqual(['helper']);
    expect(offendsData("let seq = 0;\nexport const next = () => `op-${seq++}`;"), 'an id counter is no figure').toEqual([]);
    expect(offendsData("const F = fact('todo.view', sc);"), 'a served fact').toEqual([]);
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
    expect(offends('views/x/A.svelte', M + 'let n = 0;\nconst edit = (f: () => void) => { f(); n++; };\nif (d) { edit(() => go()); }'), 'a counting helper called in a statement block').not.toContain('count');
    // (R11, S1) derive, widened: a lookup table keyed by a raw state word, a local helper returning a state word
    expect(offends('views/x/a.ts', M + "const s = { running: 'ok', failed: 'error' }[m.phase];"), 'an inline lookup table').toContain('derive');
    expect(offends('views/x/a.ts', M + "const T = { running: 'ok', failed: 'error' };\nconst s = T[m.phase];"), 'a named local table').toContain('derive');
    expect(offends('views/x/a.ts', M + 'const s = TONE[m.status];'), 'a table constant').toContain('derive');
    expect(offends('views/x/a.ts', M + "function word(p: string) { switch (p) { case 'Running': return 'ready'; default: return 'unknown'; } }\nconst w = word(m.phase);"), 'a local state helper').toContain('derive');
    expect(offends('views/x/a.ts', M + 'const s = TONE[m.state];'), 'the server\'s own tone word').not.toContain('derive');
    expect(offends('views/x/a.ts', M + "function word(p: string) { return p.toUpperCase(); }\nconst w = word(m.phase);"), 'a helper that returns no state word').not.toContain('derive');
    // await: a raw read in markup, outside the read-state components
    expect(offends('views/x/A.svelte', '{#await readX() then v}{v.n}{/await}')).toContain('await');
    expect(offends('kit/Waiting.svelte', '{#await p}{/await}'), 'no file is excused, the read-state parts included').toContain('await');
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
  it('nothing under src/app or src/lib, the data layer included, tallies services by severity or state', () => {
    expect(every.filter(([, s]) => tallies(s)).map(([f]) => f)).toEqual([]);
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(tallies("const err = services.filter((s) => s.state === 'err').length;")).toBe(true);
    expect(tallies("const n = countWhere(items, (x) => x.severity === 'error');")).toBe(true);
    expect(tallies("const r = f.severity === 'error' ? 2 : f.severity === 'warning' ? 1 : 0;")).toBe(true);
    expect(tallies("const E = fact('services.error', { domain: m.name });")).toBe(false);
  });
});

// (convergence round 1, frontend-data, item 1) fact(key, scope) takes no rows: one key and scope is one answer on every
// surface, and the server's default page of rows comes back in each. This walks every source under src/app and src/lib,
// data/ and the facts client included, and fails any call of fact( with a third argument.
export function factCalls3(s: string): string[] {
  const out: string[] = [];
  const re = /(?<![\w.$])fact\(/g;
  for (let m = re.exec(s); m; m = re.exec(s)) {
    let i = m.index + 5, d = 0, commas = 0;
    for (; i < s.length; i++) {
      const ch = s[i];
      if (ch === "'" || ch === '"' || ch === '`') { const q = ch; for (i++; i < s.length && s[i] !== q; i++) if (s[i] === '\\') i++; continue; }
      if ('([{'.includes(ch)) d++;
      else if (')]}'.includes(ch)) { if (!d) break; d--; } else if (ch === ',' && !d) commas++;
    }
    if (commas >= 2) out.push(s.slice(m.index, i + 1));
  }
  return out;
}
const sources = [...files(APP), ...files(LIB)].map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const);
describe('fact(key, scope): no rows argument (convergence round 1)', () => {
  it('no file under src/app or src/lib calls fact( with three arguments', () => {
    expect(sources.flatMap(([f, s]) => factCalls3(uncommented(s)).map((c) => `${f}: ${c}`))).toEqual([]);
  });
  it('the detector catches a third argument (seeded)', () => {
    expect(factCalls3("const F = fact('todo.view', sc, 0);")).toHaveLength(1);
    expect(factCalls3("const F = fact('x', { object: `${a}, ${b}` }, rows);")).toHaveLength(1);
    expect(factCalls3("const F = fact('x', { object: f(a, b) });")).toHaveLength(0);
    expect(factCalls3("const F = fact(k ? 'a' : 'b', homeScope());")).toHaveLength(0);
  });
});
