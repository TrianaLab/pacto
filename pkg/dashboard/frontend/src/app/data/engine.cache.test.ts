// R11-10 (RC23): the demo's engine (examples/demo/engine.js) keeps app.wasm in Cache Storage under its content hash (?v=),
// so a reload or another profile never downloads it again, and a new build drops the older copy. engine.js runs here in a
// fake Web Worker (node:vm) with a fake Cache Storage, network and WebAssembly; e2e/stress.spec.ts holds it in a browser.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { runInNewContext } from 'node:vm';

const ENGINE = readFileSync(join(__dirname, '../../../../../../examples/demo/engine.js'), 'utf8');
type Res = { ok: boolean; status: number; headers: Headers; body: null; clone: () => Res };
const res = (): Res => { const r: Res = { ok: true, status: 200, headers: new Headers({ 'content-length': '4' }), body: null, clone: () => r }; return r; };

const store = new Map<string, Res>();
const caches = { open: async () => ({
  match: async (k: string) => store.get(k), put: async (k: string, r: Res) => { store.set(k, r); },
  keys: async () => [...store.keys()].map((url) => ({ url })), delete: async (k: { url: string }) => store.delete(k.url),
}) };
const settle = async () => { for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r)); };

async function boot(search: string): Promise<number> {
  let fetched = 0;
  const ctx: Record<string, unknown> = {
    location: { search, href: `https://demo.example/pacto/demo/engine.js${search}` }, URLSearchParams, URL, Headers, caches,
    importScripts: () => {}, postMessage: () => {}, console, addEventListener: () => {}, setTimeout,
    fetch: async () => { fetched++; return res(); },
    WebAssembly: { instantiateStreaming: async (p: Promise<Res>) => { await p; return { instance: {} }; }, instantiate: async () => ({ instance: {} }) },
    Go: class { importObject = {}; run() { return new Promise(() => {}); } },
  };
  ctx.self = ctx;
  runInNewContext(ENGINE, ctx);
  await settle();
  return fetched;
}

it('downloads app.wasm once per build, and a new build drops the older copy', async () => {
  expect(await boot('?v=aaa')).toBe(1);
  expect(await boot('?v=aaa'), 'a reload reads the kept engine').toBe(0);
  expect(await boot('?v=aaa&scale=10&cluster=observe'), 'another profile reads the same kept engine').toBe(0);
  expect(await boot('?v=bbb'), 'a new build downloads its engine').toBe(1);
  expect([...store.keys()]).toEqual(['https://demo.example/pacto/demo/app.wasm?v=bbb']);
});
