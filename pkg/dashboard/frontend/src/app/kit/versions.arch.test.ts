// R15-fields: the client compares, sorts, parses and steps no version. Which version is newer is the server's semver order
// (data/versions.ts newestFirst / newerIn over POST /api/versions/order, pkg/semver), and the range a fix writes is the one
// the server serves (fixRange, pkg/semver Widen), what the CLI and MCP name too. This walks every production .ts and
// .svelte file under the app and src/lib and fails on any client version arithmetic:
// - a numeric collation (localeCompare(..., { numeric: true }), Intl.Collator({ numeric })), the "semver-ish" string order;
// - a version split on dots and read as numbers (split('.') with Number, parseInt, Number.isInteger or a unary +);
// - a regular expression that reads a version: one that captures its number ((\d+)\.), matches a value from its start
//   (^\d+\. , ^v?\d+\. , ^(\d+\.) or takes the v prefix (v?\d+); a typography rule that only keeps a version whole on
//   one line (iso/geo.ts tokensOf, kit/focus.ts) reads none;
// - a version read as a number (parseInt(version), Number(x.version), +x.version);
// - a sort comparator that reads a version field, or a localeCompare on one.
// Test files may stub an order (a mock answering /api/versions/order): only production code is walked.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(ts|svelte)$/.test(e.name) ? [join(dir, e.name)] : []));
const production = (rel: string) => !/\.test\.|\.testkit\.|(^|\/)testdata\//.test(rel);

// comments say what a rule is, in words that may name the very patterns: they are no code
// a removal runs until nothing is left to remove, so a comment cut out of another never leaves one standing (<!-<!---->->)
const stripAll = (s: string, re: RegExp) => { for (let p = ''; p !== s; ) { p = s; s = s.replace(re, ''); } return s; };
const code = (src: string) => stripAll(stripAll(src, /<!--[\s\S]*?-->/g), /\/\*[\s\S]*?\*\//g).replace(/(^|[^:'"`\\])\/\/.*$/gm, '$1');

const RULES: [name: string, re: RegExp][] = [
  ['numeric collation', /localeCompare\([^\n]*numeric|Collator\([^\n]*numeric/],
  ['a version split on dots read as numbers', /split\(\s*(['"`])\\?\.\1\s*\)[^\n]{0,200}?(Number|parseInt|parseFloat|isInteger|[(\[,\s]\+[a-zA-Z_$])|(Number|parseInt|parseFloat)\([^\n]*split\(\s*(['"`])\\?\.\4/],
  ['a regex that reads a version', /\(\\d\+\)\\\.|\^\(?(v\\?\?)?\(?\\d\+\)?\\\.|\bv\?\(?\\d\+/],
  ['a version read as a number', /(parseInt|parseFloat|Number)\(\s*[\w$.?!]*?\b(version|ver)\b|(?<![\w$)\]'"`]\s*)\+[a-zA-Z_$][\w$.?!]*\.(version|ver)\b/i],
  ['a sort comparator over versions', /\.(sort|toSorted)\([^\n]*\.(version|ver)\b|\b(version|ver)\b[^\n]*\.localeCompare\(|localeCompare\([^\n)]*\b(version|ver)\b/i],
];

const hits = (rel: string, src: string): string[] =>
  code(src).split('\n').flatMap((l, i) => RULES.filter(([, re]) => re.test(l)).map(([name]) => `${rel}:${i + 1} ${name}: ${l.trim().slice(0, 140)}`));

it('the client compares, sorts, parses and steps no version: the server orders and widens them (R15-fields)', () => {
  const files = [...walk(join(SRC, 'app')), ...walk(join(SRC, 'lib'))].map((f) => relative(SRC, f).split('\\').join('/')).filter(production);
  expect(files.length, 'the guard walks the app').toBeGreaterThan(300);
  const found = files.flatMap((rel) => hits(rel, readFileSync(join(SRC, rel), 'utf8')));
  expect(found, 'order versions with data/versions.ts (newestFirst / newerIn) and write the served fixRange; never compare them here').toEqual([]);
}, 60_000);

it('each pattern fires, on the code it replaced and on its kin', () => {
  const fires = (src: string) => hits('probe.ts', src).length > 0;
  // the pre-fix lines, verbatim: data/fix.ts widen and data/api/canonical.ts choicesOf
  expect(fires("const widen = (from: string, v: string) => { const m = v.match(/^v?(\\d+)\\./); const r = m ? `^${m[1]}.0.0` : v; return from ? `${from} || ${r}` : r; };")).toBe(true);
  expect(fires('  return [...by.values()].sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }));')).toBe(true);
  // and the ones the guard found besides: kit/entities.ts nextVersion, kit/prompts.ts nextMajor, data/api/audit.ts audVer,
  // kit/docs.ts docsHref, views/arrives/canvas.ts callRange, lib/changeCheck.ts landedOf, ViewSettings' next version
  expect(fires("export const nextVersion = (newest?: string | null): string => { const [ma, mi, pa] = (newest ?? '').trim().split('.'); return pa && Number.isInteger(+ma) && Number.isInteger(+mi) ? `${+ma}.${+mi + 1}.0` : '1.0.0'; };")).toBe(true);
  expect(fires('const nextMajor = (v: Svc) => (v.version ? `${parseInt(v.version, 10) + 1}.0.0` : \'the next major version\');')).toBe(true);
  expect(fires('const ACT_SUFFIX = /^(\\d+\\.\\d+\\.\\d+)-(?:refused|requested|signed|approved|rejected|today)(?:-[\\w.-]+)?$/;')).toBe(true);
  expect(fires("return /^\\d+$/.test(n) ? `revision ${n}` : /^v?\\d+\\.\\d+/.test(t) ? t : '';")).toBe(true);
  expect(fires("  const v = /^\\d+\\.\\d+\\.\\d+$/.test(version) ? version : 'latest';")).toBe(true);
  expect(fires('  const m = /^v?(\\d+)\\.\\d+\\.\\d+/.exec(tag);')).toBe(true);
  expect(fires("svc: e.entity.parentService || label.replace(/ v?\\d+\\.\\d+\\.\\d+\\S*$/, ''),")).toBe(true);
  expect(fires('  const nextVer = $derived(Number(ver || 0) + 1);')).toBe(true);
  for (const src of [
    'const c = new Intl.Collator(undefined, { numeric: true });',
    "const [a, b] = v.split('.').map(Number);",
    "const n = parseInt(v.split('.')[0], 10);",
    'const ok = /^\\d+\\.\\d+\\.\\d+$/.test(v);',
    'const newer = Number(a.version) > Number(b.version);',
    'const d = +x.version - +y.version;',
    'rows.sort((a, b) => cmp(a.version, b.version));',
    'const s = a.version.localeCompare(b.version);',
  ]) expect(fires(src), src).toBe(true);
  // what is no version arithmetic stays quiet: a dotted path, a name order, a served order read, a comment naming a rule
  for (const src of [
    "const leaf = k.split('.').pop();",
    'xs.sort((a, b) => a.name.localeCompare(b.name));',
    'const i = order.indexOf(c.version);',
    '// never localeCompare(a, b, { numeric: true }) on versions',
    "const url = 'https://x'; const n = Number(count);",
    // a typography rule keeps a version on one line and decides nothing about it (kit/focus.ts, iso/geo.ts)
    "(t[i] === '.' ? /\\d/.test(t[i + 1] ?? '') : /\\d+\\.\\d+(\\.\\d+)?$/.test(t.slice(0, i)))",
    "s.match(/\\d+(?:\\.\\d+)+(?:-[0-9A-Za-z.]+)?[-_/ ]*|[^-_./ ]+[-_./ ]*|[-_./ ]+/g)",
  ]) expect(fires(src), src).toBe(false);
});
