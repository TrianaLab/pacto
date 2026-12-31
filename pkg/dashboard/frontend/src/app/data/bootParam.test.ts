import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { runInNewContext } from 'node:vm';
import ts from 'typescript';
import { bootParam } from './bootParam.ts';
import { HOST_KEYS } from './urlParams.ts';
import { codeOf } from '../ast.testkit.ts';

// RC23, U01: one reader of the host switches, public/host.js (__pactoHostParam), which the page loads first; the page's
// bootParam and the browser demo's boot.js both call it. A switch after the hash opens the same dashboard as one in the
// query. No other code parses a host switch from the address: boot.js reads nothing from the address itself, and no module
// or component under src reads a host key with get, has or getAll (whatever it reads them from), so there is no second
// parser whose aliases could read differently.
const HOST = readFileSync(join(__dirname, '../../../public/host.js'), 'utf8');
const BOOT = readFileSync(join(__dirname, '../../../../../../examples/demo/boot.js'), 'utf8');
// run: code in a fake page at loc, after host.js, with boot.js's own name for the reader
const run = (code: string, loc: { search: string; hash: string }, win: Record<string, unknown> = {}) => {
  const localStorage = { getItem: () => null, setItem: () => {} };
  const window: Record<string, unknown> = { location: loc, localStorage, ...win };
  return runInNewContext(`${HOST}; var bootParam = window.__pactoHostParam; ${code}`, { window, location: loc, localStorage, document: { documentElement: { setAttribute: () => {} } }, URLSearchParams });
};
const CASES: [{ search: string; hash: string }, string, string | null][] = [
  [{ search: '?live=0', hash: '#/' }, 'live', '0'],
  [{ search: '', hash: '#/?theme=dark' }, 'theme', 'dark'],
  [{ search: '', hash: '#/services/x?tab=a&live=0' }, 'live', '0'],
  [{ search: '?as=sam', hash: '#/?as=val' }, 'as', 'sam'],
  [{ search: '', hash: '#/' }, 'as', null],
];
describe('bootParam', () => {
  it.each(CASES)('%o %s', (loc, name, want) => expect(bootParam(name, loc)).toBe(want));
});

// addressReads: every read (get, has, getAll) of a key in src that parses the address itself: in boot.js any read of
// params built from the page's address (window.location, or a name assigned from it); in a page source any read of a host
// key, whatever it reads it from
export function addressReads(file: string, src: string, page: boolean): string[] {
  const code = codeOf(file, src), name = file.endsWith('.js') ? 'x.js' : 'x.ts';
  if (page) return pageReads(file, code);
  // the compiler's symbols tell a name assigned from the address from another of the same spelling (a parameter search)
  const host = ts.createCompilerHost({ allowJs: true, noLib: true });
  const get = host.getSourceFile;
  host.getSourceFile = (f, v, ...a) => (f === name ? ts.createSourceFile(f, code, v, true, name.endsWith('.js') ? ts.ScriptKind.JS : ts.ScriptKind.TS) : get(f, v, ...a));
  const prog = ts.createProgram([name], { allowJs: true, noLib: true, noResolve: true }, host);
  const sf = prog.getSourceFile(name)!, tc = prog.getTypeChecker();
  const fromAddress = new Set<ts.Symbol>(), out: string[] = [];
  const mentions = (n: ts.Node): boolean => {
    if (ts.isIdentifier(n)) { if (n.text === 'location') return true; const sym = tc.getSymbolAtLocation(n); return !!sym && fromAddress.has(sym); }
    return !!ts.forEachChild(n, (c) => mentions(c) || undefined);
  };
  const visit = (n: ts.Node) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && mentions(n.initializer)) { const sym = tc.getSymbolAtLocation(n.name); if (sym) fromAddress.add(sym); }
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && /^(get|has|getAll)$/.test(n.expression.name.text)) {
      if (mentions(n.expression.expression)) out.push(n.getText().replace(/\s+/g, ' ').slice(0, 100));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}
// pageReads: a page source's reads of a host key, whatever it reads them from, and any call of the reader but bootParam's
function pageReads(file: string, code: string): string[] {
  const sf = ts.createSourceFile(file, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS), out: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && /^(get|has|getAll)$/.test(n.expression.name.text)) {
      const a = n.arguments[0];
      if (a && (ts.isStringLiteral(a) || ts.isNoSubstitutionTemplateLiteral(a)) && HOST_KEYS.includes(a.text)) out.push(n.getText().replace(/\s+/g, ' ').slice(0, 100));
    }
    if (ts.isIdentifier(n) && n.text === '__pactoHostParam' && !file.endsWith('bootParam.ts')) out.push(`${n.parent.getText().slice(0, 100)}: the reader is bootParam's`);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

describe('one reader of the host switches (RC23)', () => {
  it('the rule catches each way of parsing one', () => {
    expect(addressReads('boot.js', 'var q = new URLSearchParams(window.location.search); q.has("frame");', false)).not.toEqual([]);
    expect(addressReads('boot.js', 'var h = window.location.hash; var p = new URLSearchParams(h.slice(1)); p.get(k);', false)).not.toEqual([]);
    expect(addressReads('boot.js', 'function f(search) { return new URLSearchParams(search).get("keys"); } bootParam("as");', false)).toEqual([]);
    expect(addressReads('x.ts', "const q = new URLSearchParams(s); q.get('story');", true)).not.toEqual([]);
    expect(addressReads('x.ts', "route.query.get('tab'); bootParam('live');", true)).toEqual([]);
    expect(addressReads('x.ts', "(window as any).__pactoHostParam('as');", true)).not.toEqual([]);
  }, 60_000);
  it('boot.js parses nothing from the address: it reads through host.js', () => {
    expect(BOOT).toMatch(/var bootParam = window\.__pactoHostParam;/);
    expect(addressReads('boot.js', BOOT, false)).toEqual([]);
  }, 60_000);
  it('no module or component under src reads a host key itself: it calls bootParam', () => {
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f) ? [p] : []; });
    const files = walk(join(__dirname, '../..'));
    expect(files.length).toBeGreaterThan(400);
    const bad = files.flatMap((f) => addressReads(f, readFileSync(f, 'utf8'), true).map((x) => `${relative(join(__dirname, '../..'), f)}: ${x}`));
    expect(bad).toEqual([]);
  }, 120_000);
});

// RC52: ?as= is an identity only when it names a person of the demo; a page's own ?as= (Read as) is never one
describe('boot.js identity', () => {
  const pick = (hash: string) => {
    const sel = BOOT.match(/ {10}var PEOPLE = \[[\s\S]*?var as = storyMode[^\n]*\n/)![0];
    return run(`var storyMode = false; ${sel}; [as, window.__pactoAsIgnored || '']`, { search: '', hash });
  };
  it.each([
    ['#/build/path/sources/connect?as=static', ['alice', 'static']],
    ['#/?as=pay-agent', ['pay-agent', '']],
    ['#/settings?as=viewer', ['alice', 'viewer']],
  ])('%s', (hash, want) => expect(pick(hash)).toEqual(want));
});

// R6-39 (RC72, RC23): one switch opens every state the audit plan names, with the older spellings landing on the same
// state; boot.js is its one parser (the page reads what it parsed: bootParam.ts fixture), and the README names every one
const DEMO_STATES = ['empty', 'loading', 'error', 'partial', 'large', 'long', 'restricted', 'stopped'];
describe('demoState', () => {
  const bootState = (loc: { search: string; hash: string }) => {
    const ds = BOOT.match(/function demoState\(\) \{[\s\S]*?\n  \}/)![0];
    return run(`${ds}; demoState()`, loc);
  };
  const STATES: [{ search: string; hash: string }, string][] = [
    ...DEMO_STATES.map((s) => [{ search: `?state=${s}`, hash: '#/' }, s] as [{ search: string; hash: string }, string]),
    [{ search: '', hash: '#/?state=empty' }, 'empty'],
    [{ search: '?empty=1', hash: '#/' }, 'empty'],
    [{ search: '?fail=1', hash: '#/' }, 'error'],
    [{ search: '?state=fail', hash: '#/' }, 'error'],
    [{ search: '?fixture=long', hash: '#/' }, 'long'],
    [{ search: '', hash: '#/services/x?names=long' }, 'long'], // R13-12: the spelling a person tries for long names
    // R14-09: the spellings the audit tried; a scale that empties a collection is the empty state
    [{ search: '?long=1', hash: '#/' }, 'long'],
    [{ search: '', hash: '#/offerings?fixture=P4' }, 'long'],
    [{ search: '?scale=offerings:0', hash: '#/' }, 'empty'],
    [{ search: '', hash: '#/?scale=services:0' }, 'empty'],
    [{ search: '?scale=services:40', hash: '#/' }, ''],
    [{ search: '?demo=error', hash: '#/' }, 'error'],
    [{ search: '?state=expired', hash: '#/' }, 'stopped'],
    [{ search: '', hash: '#/' }, ''],
  ];
  it.each(STATES)('%o is %s', (loc, want) => expect(bootState(loc)).toBe(want));
  it('boot.js plays each state: the fleet of large and long, the reads of empty, loading and error, val for restricted, the stopped decision', () => {
    expect(BOOT).toMatch(/FIXTURES = \{ long: "services:40,names:120,offerings:3", large: "1000" \}/);
    expect(BOOT).toMatch(/\["empty", "loading", "error", "partial"\]\.indexOf\(DEMO_STATE\)/);
    expect(BOOT).toMatch(/DEMO_STATE === "restricted" \? "val"/);
    expect(BOOT).toMatch(/DEMO_STATE === "stopped"/);
  });
  // R7-32: a tab that ran a story keeps it in sessionStorage; a state asked on a bare address opens that state, never the story
  it('a state or a scale on the address opens the dashboard, not the story the tab resumed', () => {
    const sm = BOOT.match(/var storyMode = \(function \(\) \{[\s\S]*?\n  \}\)\(\);/)![0];
    const keys = BOOT.match(/var FIXTURE_KEYS = \[[^\]]*\];/)![0];
    const story = (search: string) => run(`${keys}; ${sm}; storyMode`, { search, hash: '' }, { sessionStorage: { getItem: () => '{"frame":"see"}' } });
    expect(story(''), 'a bare address resumes the story').toBe(true);
    for (const q of ['?empty=1', '?fixture=long', '?demo=error', '?state=empty', '?scale=10']) expect(story(q), q).toBe(false);
  });
  it('the README documents every state', () => {
    const readme = readFileSync(join(__dirname, '../../../../../../examples/demo/README.md'), 'utf8');
    for (const s of DEMO_STATES) expect(readme, s).toContain(`?state=${s}`);
  });
});
