// RC23: the fleet a demo tab runs is parsed in one place, the browser demo's boot.js, which hands it to the page
// (window.__pactoFixture, read through bootParam.ts fixture). Two things hold it:
//   1. navigating never rebuilds the engine: boot.js runs here against a fake browser opened on a large fleet, and the
//      routes a person walks through are the addresses the page's own link writers make (withQ, hrefFor), a page's
//      attempt to write each fleet switch included; the engine's Web Worker is made once, with no reload. The switches
//      are boot.js's own list (FIXTURE_KEYS, read from its text), and each key boot.js's code reads (wherever it reads
//      it: at load, in a callback, in a fetch) is a host key the page never writes (urlParams.ts HOST_KEYS), so no link a
//      page writes can carry one into the hash and move the fleet;
//   2. no page source parses a fixture switch itself: the TypeScript compiler (svelte/compiler for a component) reads
//      every module and component under src, and any read of a fixture key (bootParam, or URLSearchParams get, has,
//      getAll, set, append, delete) fails, as does a bootParam whose key is no literal (a key list it loops over).
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative, resolve } from 'node:path';
import { runInNewContext } from 'node:vm';
import ts from 'typescript';
import { codeOf } from '../ast.testkit.ts';
import { HOST_KEYS } from './urlParams.ts';
import { withQ } from '../kit/kit.ts';
import { hrefFor } from '../router.ts';

const BOOT_PATH = process.env.PACTO_BOOT_JS || join(__dirname, '../../../../../../examples/demo/boot.js');
const BOOT = readFileSync(BOOT_PATH, 'utf8');
// the switches that pick a fleet, as boot.js names them (its FIXTURE_KEYS), read from its text
const FIXTURE_KEYS: string[] = JSON.parse(BOOT.match(/var FIXTURE_KEYS = (\[[^\]]*\]);/)?.[1] ?? '[]');
// BOOT_READS: every address key boot.js reads, read from its code: boot.js parses nothing from the address itself
// (bootParam.test.ts) and reads each switch through bootParam, the one reader (public/host.js). A key is the literal a
// call names, or each key of the list a callback's parameter walks (FIXTURE_KEYS.some(function (k) { bootParam(k) }));
// a key no reader can name (any other argument), the reader passed anywhere but a call and host.js's reader read under any
// name but its one binding (var bootParam = window.__pactoHostParam) are offences, so a key read late (in the worker's
// ready callback, in a played fetch) is a key here as much as one read while the script loads.
function bootReads(src: string): { keys: Set<string>; offences: string[] } {
  const sf = ts.createSourceFile('boot.js', src, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  const lists = new Map<string, string[]>(), keys = new Set<string>(), offences: string[] = [];
  const strs = (n: ts.Node) => (ts.isArrayLiteralExpression(n) && n.elements.every(ts.isStringLiteral) ? n.elements.map((e) => (e as ts.StringLiteral).text) : null);
  const index = (n: ts.Node) => { if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && strs(n.initializer)) lists.set(n.name.text, strs(n.initializer)!); ts.forEachChild(n, index); };
  index(sf);
  // walked: the keys a callback parameter takes, when the callback is handed to a method of a list of strings
  const walked = (id: ts.Identifier): string[] | null => {
    for (let p: ts.Node | undefined = id.parent; p; p = p.parent) {
      if ((ts.isFunctionExpression(p) || ts.isArrowFunction(p)) && p.parameters.some((x) => ts.isIdentifier(x.name) && x.name.text === id.text)) {
        const call = p.parent;
        if (ts.isCallExpression(call) && ts.isPropertyAccessExpression(call.expression) && ts.isIdentifier(call.expression.expression) && p.parameters[0].name.getText() === id.text) return lists.get(call.expression.expression.text) ?? null;
        return null;
      }
    }
    return null;
  };
  // the one binding of host.js's reader: var bootParam = window.__pactoHostParam
  const binding = (n: ts.Node) => ts.isPropertyAccessExpression(n.parent) && n.parent.name === n && ts.isVariableDeclaration(n.parent.parent) && n.parent.parent.initializer === n.parent && n.parent.parent.name.getText() === 'bootParam';
  // the expression a mention of the reader is part of, up to its call or declaration
  const use = (n: ts.Node): ts.Node => { let u = n.parent; while (ts.isPropertyAccessExpression(u) || ts.isElementAccessExpression(u)) { if (ts.isCallExpression(u.parent) || ts.isVariableDeclaration(u.parent)) return u.parent; u = u.parent; } return u; };
  const visit = (n: ts.Node) => {
    // host.js's reader read any other way (called directly, under another name) reads keys this list never sees
    if ((ts.isIdentifier(n) || ts.isStringLiteral(n)) && n.text === '__pactoHostParam' && !binding(n)) offences.push(`the reader under another name than bootParam: ${use(n).getText().slice(0, 80)}`);
    if (ts.isIdentifier(n) && n.text === 'bootParam' && !(ts.isVariableDeclaration(n.parent) && n.parent.name === n)) {
      const call = n.parent;
      if (!ts.isCallExpression(call) || call.expression !== n) offences.push(`the reader handed on: ${call.getText().slice(0, 80)}`);
      else {
        const a = call.arguments[0];
        const got = a && ts.isStringLiteral(a) ? [a.text] : a && ts.isIdentifier(a) ? walked(a) : null;
        if (got) got.forEach((k) => keys.add(k)); else offences.push(`a key no reader can name: ${call.getText().slice(0, 80)}`);
      }
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return { keys, offences };
}
const { keys: BOOT_READS, offences: BOOT_OFFENCES } = bootReads(BOOT);
const HOST = readFileSync(join(__dirname, '../../../public/host.js'), 'utf8');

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
    document: { currentScript: { src: new URL('boot.js?v=1', cur).href }, documentElement: { setAttribute: () => {} } },
    addEventListener: (t: string, f: (e: { type: string }) => void) => { (on[t] ??= []).push(f); },
    removeEventListener: () => {},
    dispatchEvent: (e: { type: string }) => { for (const f of on[e.type] ?? []) f(e); return true; },
  };
  win.window = win; win.self = win; win.globalThis = win;
  runInNewContext(HOST + '\n' + BOOT, win); // the page's first script, then boot.js (index.html)
  const go = (hash: string) => { cur = new URL(hash, cur); (win.dispatchEvent as (e: { type: string }) => void)({ type: 'hashchange' }); };
  return { counts, go, win, at: () => cur };
}

// the routes a person walks through, as the page's own link writers make them (hash only): five pages, then a page's
// attempt to write each key boot.js reads on its own address (withQ refuses a host key and says so on the console)
const quiet = <T,>(f: () => T): T => { const e = console.error; console.error = () => {}; try { return f(); } finally { console.error = e; } };
open('http://x/demo/#/');
const ROUTES = quiet(() => [hrefFor('/services'), hrefFor('/services/payments-api', { tab: 'history' }), hrefFor('/audit', { focus: 'sha256:ab', show: 'all' }), hrefFor('/delivery', { show: 'payments' }), hrefFor('/build/service', { drill: '1', from: '#/' }),
  ...[...BOOT_READS].map((k) => withQ('#/services', { [k]: 'long', tab: 'history' }))]);

describe('the keys boot.js reads (RC23)', () => {
  it('the reader names every key, read at load or late', () => {
    const r = bootReads('var L = ["a", "b"]; L.some(function (k) { return bootParam(k); }); w.onmessage = function () { bootParam("late"); }; function f(x) { bootParam(x); } var g = bootParam;');
    expect([...r.keys].sort()).toEqual(['a', 'b', 'late']);
    expect(r.offences).toEqual(['a key no reader can name: bootParam(x)', 'the reader handed on: g = bootParam']);
  });
  it('the reader is read under its one name: a direct call or another name for host.js\'s reader is an offence', () => {
    const r = bootReads('var bootParam = window.__pactoHostParam; window.__pactoHostParam("newkey"); var read = window.__pactoHostParam; read("x"); window["__pactoHostParam"]("y");');
    expect(r.keys.size).toBe(0);
    expect(r.offences).toEqual([
      'the reader under another name than bootParam: window.__pactoHostParam("newkey")',
      'the reader under another name than bootParam: read = window.__pactoHostParam',
      'the reader under another name than bootParam: window["__pactoHostParam"]("y")',
    ]);
    expect(bootReads('var bootParam = window.__pactoHostParam; bootParam("as");').offences).toEqual([]);
  });
  it('reads the keys boot.js reads only late: who the tab acts as (the worker is ready) and the played delay (a fetch)', () => {
    expect(BOOT_READS.has('as') && BOOT_READS.has('delay')).toBe(true);
  });
});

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
  it('every key boot.js reads is a host key no page writes, and every fleet switch is one it reads', () => {
    expect(BOOT_OFFENCES, 'boot.js reads every key by a name a reader can name').toEqual([]);
    expect(BOOT_READS.size, 'boot.js reads the address').toBeGreaterThan(5);
    expect([...BOOT_READS].filter((k) => !HOST_KEYS.includes(k)), 'urlParams.ts HOST_KEYS').toEqual([]);
    expect(FIXTURE_KEYS.filter((k) => !BOOT_READS.has(k)), 'boot.js FIXTURE_KEYS it never reads').toEqual([]);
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

// settled means known (fact-divergence rule 3): the empty organization (?state=empty, boot.js played) answers every fact
// the page asks for, known as the engine knows it, with zero rows: a fact the answer leaves out reads unknown
// (fact.svelte.ts), so emptying the answer's facts list itself drew "unknown waiting for you" on an empty Home
describe('the empty organization answers every fact, known and empty', () => {
  it('keeps each fact of a facts answer, zero rows and no value; the person\'s own facts as the engine reads them and the hub as the one cluster', async () => {
    const t = open('http://x/demo/?empty=1#/');
    const may = { key: 'person.may', known: true, total: 1, rows: ['allowed=true'], unit: 'answer', scope: {} };
    const engine = { facts: [{ key: 'services.declared', known: true, total: 7, rows: ['a', 'b'], more: true, value: 3, unit: 'service', scope: {} }, { key: 'metric.leadTime', known: false, total: 0, unit: 'hour', scope: {} }, may, { key: 'clusters.listed', known: true, total: 3, rows: ['hub', 'eu-1', 'edge'], unit: 'cluster', scope: {} }] };
    Object.assign(t.win, {
      __pactoReady: Promise.resolve(),
      __pactoServe: () => ({ status: 200, contentType: 'application/json', body: JSON.stringify(engine) }),
      Response: class { constructor(public body: string) {} },
    });
    const res = (await (t.win.fetch as (u: string) => Promise<{ body: string }>)('/api/facts?keys=services.declared,metric.leadTime,person.may,clusters.listed')) as { body: string };
    expect(JSON.parse(res.body).facts).toEqual([
      { key: 'services.declared', known: true, total: 0, rows: [], more: false, unit: 'service', scope: {} },
      { key: 'metric.leadTime', known: false, total: 0, rows: [], more: false, unit: 'hour', scope: {} },
      may,
      { key: 'clusters.listed', known: true, total: 1, rows: ['hub'], more: false, unit: 'cluster', scope: {} },
    ]);
  });
  it('answers every other read complete: each source of an empty organization answered, so nothing is partial', async () => {
    const t = open('http://x/demo/?empty=1#/');
    const engine = { completeness: 'partial', partial: true, envsPartial: true, items: [{ name: 'a' }], count: 3, percent: 40, nested: { completeness: 'partial', state: 'read' } };
    Object.assign(t.win, { __pactoReady: Promise.resolve(), __pactoServe: () => ({ status: 200, contentType: 'application/json', body: JSON.stringify(engine) }), Response: class { constructor(public body: string) {} } });
    const res = (await (t.win.fetch as (u: string) => Promise<{ body: string }>)('/api/fleet/map')) as { body: string };
    expect(JSON.parse(res.body)).toEqual({ completeness: 'complete', partial: false, envsPartial: false, items: [], count: 0, percent: null, nested: { completeness: 'complete', state: 'read' } });
  });
});
