// RC23: the fleet a demo tab runs is parsed in one place, the browser demo's boot.js, which hands it to the page
// (window.__pactoFixture, read through bootParam.ts fixture). Two things hold it:
//   1. navigating never rebuilds the engine: boot.js runs here against a fake browser opened on a large fleet, the
//      routes a person walks through change the hash, and the engine's Web Worker is made once, with no reload;
//   2. no page source parses a fixture switch itself: the TypeScript compiler (svelte/compiler for a component) reads
//      every module and component under src, and any read of a fixture key (bootParam, or URLSearchParams get, has,
//      getAll, set, append, delete) fails, as does a bootParam whose key is no literal (a key list it loops over).
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative, resolve } from 'node:path';
import { runInNewContext } from 'node:vm';
import ts from 'typescript';
import { codeOf } from '../ast.testkit.ts';

const BOOT_PATH = process.env.PACTO_BOOT_JS || join(__dirname, '../../../../../../examples/demo/boot.js');
const BOOT = readFileSync(BOOT_PATH, 'utf8');
// the switches that pick a fleet: boot.js FIXTURE_KEYS, held equal below
const FIXTURE_KEYS = ['scale', 'fixture', 'state', 'demo', 'empty', 'fail', 'names', 'long', 'cluster', 'org'];

// open: boot.js in a fake browser at href; go(hash) is a person following a link (the page writes only the hash)
function open(href: string) {
  let cur = new URL(href);
  const counts = { workers: 0, loads: 0 };
  const on: Record<string, ((e: { type: string }) => void)[]> = {};
  const store = () => { const m = new Map<string, string>(); return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, String(v)), removeItem: (k: string) => void m.delete(k), clear: () => m.clear() }; };
  const location = {
    get href() { return cur.href; }, get search() { return cur.search; }, get hash() { return cur.hash; }, get pathname() { return cur.pathname; },
    reload() { counts.loads++; }, replace() { counts.loads++; }, assign() { counts.loads++; },
  };
  class Worker { onmessage = null; onerror = null; constructor() { counts.workers++; } postMessage() {} terminate() {} }
  const win: Record<string, unknown> = {
    location, Worker, URL, URLSearchParams, Promise, Error, TypeError, RegExp, JSON, Math, Object, Array, String, Number, console,
    Date, setTimeout: () => 0, clearTimeout: () => {}, Event: class { constructor(public type: string) {} }, CustomEvent: class { constructor(public type: string) {} },
    Headers: class { forEach() {} }, Response: class {}, fetch: () => Promise.reject(new Error('no network')),
    localStorage: store(), sessionStorage: store(),
    history: { state: null, replaceState: (_s: unknown, _t: string, u: string) => { cur = new URL(u, cur); }, pushState: (_s: unknown, _t: string, u: string) => { cur = new URL(u, cur); } },
    document: { currentScript: { src: new URL('boot.js?v=1', cur).href } },
    addEventListener: (t: string, f: (e: { type: string }) => void) => { (on[t] ??= []).push(f); },
    removeEventListener: () => {},
    dispatchEvent: (e: { type: string }) => { for (const f of on[e.type] ?? []) f(e); return true; },
  };
  win.window = win; win.self = win; win.globalThis = win;
  runInNewContext(BOOT, win);
  const go = (hash: string) => { cur = new URL(hash, cur); (win.dispatchEvent as (e: { type: string }) => void)({ type: 'hashchange' }); };
  return { counts, go, win, at: () => cur };
}

// five routes a person walks through, as the page's own links write them (hash only, page and shell keys)
const ROUTES = ['#/services', '#/services/payments-api?tab=history', '#/audit?focus=sha256%3Aab&show=all', '#/delivery?show=payments', '#/build/service?drill=1&from=%23%2F'];

describe('navigating keeps the engine (RC23)', () => {
  it.each(['http://x/demo/?scale=1000#/', 'http://x/demo/#/?scale=1000', 'http://x/demo/?state=large#/', 'http://x/demo/?names=long#/services'])('%s: five routes, one engine, no reload', (href) => {
    const t = open(href);
    for (const r of ROUTES) t.go(r);
    expect(t.counts, 'one Web Worker for the tab, never a reload').toEqual({ workers: 1, loads: 0 });
    expect(t.at().search, 'the fleet stays in the address query').toMatch(/scale=|state=|names=/);
  });
  it('hands the page the fixture it parsed, the same on every route', () => {
    const t = open('http://x/demo/?scale=1000&live=0#/');
    const f = t.win.__pactoFixture as { id: string; scale: string; usual: string };
    expect(f).toMatchObject({ id: 'scale=1000', scale: '1000', usual: '?live=0' });
    for (const r of ROUTES) t.go(r);
    expect(t.win.__pactoFixture).toBe(f);
    expect(open('http://x/demo/#/').win.__pactoFixture, 'the usual fleet').toMatchObject({ id: '', scale: '' });
  });
  it('a fixture switch typed into the hash opens that fleet once, as a new address', () => {
    const t = open('http://x/demo/#/');
    t.go('#/services?scale=1000');
    expect(t.counts).toEqual({ workers: 1, loads: 1 });
  });
  it('boot.js names every fixture switch this test guards', () => {
    expect(JSON.parse(BOOT.match(/var FIXTURE_KEYS = (\[[^\]]*\]);/)?.[1] ?? '[]')).toEqual(FIXTURE_KEYS);
  });
});

// fixtureReads: every expression in src that reads a fixture switch from an address
export function fixtureReads(file: string, src: string): string[] {
  const sf = ts.createSourceFile(file, codeOf(file, src), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const out: string[] = [];
  const lit = (n: ts.Node | undefined) => (n && (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) ? n.text : null);
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n)) {
      const k = lit(n.arguments[0]);
      const callee = n.expression;
      const boot = ts.isIdentifier(callee) && callee.text === 'bootParam';
      const params = ts.isPropertyAccessExpression(callee) && /^(get|has|getAll|set|append|delete)$/.test(callee.name.text);
      if ((boot && (k == null || FIXTURE_KEYS.includes(k))) || (params && k != null && FIXTURE_KEYS.includes(k) && !/^(localStorage|sessionStorage|\w*[Mm]ap|\w*[Ss]et)$/.test(ts.isPropertyAccessExpression(callee) ? callee.expression.getText() : ''))) out.push(n.getText().replace(/\s+/g, ' ').slice(0, 100));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

describe('no page parses a fixture switch (RC23)', () => {
  it('the rule catches each way of reading one', () => {
    expect(fixtureReads('x.ts', "const s = bootParam('state', loc);")).not.toEqual([]);
    expect(fixtureReads('x.ts', 'for (const k of KEYS) bootParam(k, loc);')).not.toEqual([]);
    expect(fixtureReads('x.ts', "u.searchParams.delete('scale');")).not.toEqual([]);
    expect(fixtureReads('x.ts', "new URLSearchParams(location.search).get('names');")).not.toEqual([]);
    expect(fixtureReads('x.ts', "bootParam('live'); q.get('tab'); fixture().scale;")).toEqual([]);
  });
  it('no module or component under src reads one: it reads bootParam.ts fixture', () => {
    const SRC = resolve(__dirname, '..', '..');
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
    const files = walk(SRC).filter((f) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f));
    expect(files.length).toBeGreaterThan(400);
    const bad = files.flatMap((f) => fixtureReads(f, readFileSync(f, 'utf8')).map((x) => `${relative(SRC, f)}: ${x}`));
    expect(bad, 'read the fixture boot.js parsed (bootParam.ts fixture), never the address').toEqual([]);
  }, 120_000);
});
