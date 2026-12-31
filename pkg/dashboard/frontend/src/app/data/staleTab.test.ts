// P2 (R4-02, RC59): every write of the browser demo is one change against the writes its tab holds (boot.js). For every
// registered write operation: tab A's write is kept; tab B, loaded before it, is refused with StaleTab and sends nothing,
// so it never writes over A's work; a tab loaded after it (a reload) writes. Two boots of the real boot.js share one
// localStorage here, as two tabs of one browser do.
import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { WRITE, type WriteOp } from './write.ts';

const ROOT = join(__dirname, '..', '..', '..', '..', '..', '..');
const boot = readFileSync(join(ROOT, 'examples', 'demo', 'boot.js'), 'utf8');
const apiSrc = readFileSync(join(__dirname, '..', '..', 'lib', 'api.ts'), 'utf8');

// the route an operation of lib/api.ts calls, its path parameters filled in
function routeOf(op: string): { method: string; path: string } {
  const body = apiSrc.slice(apiSrc.indexOf('export const api = {'));
  const at = body.search(new RegExp(`^ {2}${op}: `, 'm'));
  const m = /client\.(POST|PUT|PATCH|DELETE)\('([^']+)'/.exec(body.slice(at));
  return { method: m![1], path: m![2].replace(/\{[^}]+\}/g, 'x') };
}

// a fake engine: it is ready at once and answers every request 200
class FakeWorker {
  onmessage: ((e: { data: unknown }) => void) | null = null;
  sent: { op: string; args: unknown[] }[] = [];
  constructor() { queueMicrotask(() => this.onmessage?.({ data: { type: 'ready', deliveryKey: 'k' } })); }
  postMessage(m: { id: number; op: string; args: unknown[] }) {
    this.sent.push(m);
    queueMicrotask(() => this.onmessage?.({ data: { id: m.id, result: m.op === 'serve' ? { status: 200, body: '{}', contentType: 'application/json' } : null } }));
  }
  terminate() {}
}

type Tab = { fetch: typeof fetch; worker: FakeWorker };
// ponytail: each boot installs window globals (__pactoServe) the newest boot owns; the counts below sum every engine
const workers: FakeWorker[] = [];
async function openTab(): Promise<Tab> {
  (globalThis as unknown as { Worker: unknown }).Worker = class extends FakeWorker { constructor() { super(); workers.push(this); } };
  const real = window.fetch;
  new Function(boot)();
  const f = window.fetch;
  window.fetch = real;
  const worker = workers[workers.length - 1];
  await (window as unknown as { __pactoReady: Promise<unknown> }).__pactoReady;
  return { fetch: f, worker };
}
const served = (t: Tab) => t.worker.sent.filter((m) => m.op === 'serve' && (m.args[0] as string) !== 'GET').length;

describe('P2: a stale tab never writes (RC59)', () => {
  let saved: typeof fetch;
  beforeEach(() => { localStorage.clear(); saved = window.fetch; window.fetch = (async () => new Response('{}')) as typeof fetch; });
  afterEach(() => { window.fetch = saved; localStorage.clear(); });

  it.each(Object.keys(WRITE) as WriteOp[])('%s: the second tab is refused with StaleTab and offers Reload; a reloaded tab writes', async (op) => {
    const { method, path } = routeOf(op);
    const a = await openTab(), b = await openTab();
    const ra = await a.fetch(path, { method, body: '{}' });
    expect(ra.status, `${op} from the first tab`).toBe(200);
    let heard = 0;
    const on = () => heard++;
    window.addEventListener('pacto:stale', on);
    // (the globals boot.js installs, __pactoServe, are the newest tab's here: count what this request sends)
    const before = workers.reduce((n, w) => n + served({ fetch, worker: w }), 0);
    const rb = await b.fetch(path, { method, body: '{}' });
    window.removeEventListener('pacto:stale', on);
    expect(rb.status, `${op} from a tab that has not read the first tab's write`).toBe(409);
    expect(((await rb.json()) as { code: string }).code).toBe('StaleTab');
    expect(workers.reduce((n, w) => n + served({ fetch, worker: w }), 0) - before, 'the stale tab sent nothing to an engine').toBe(0);
    expect(heard).toBe(1);
    // the first tab's write is kept, the stale one is not
    expect(JSON.parse(localStorage.getItem('pacto.demo.writes')!).writes).toHaveLength(1);
    const c = await openTab();
    expect((await c.fetch(path, { method, body: '{}' })).status, 'a reloaded tab reads both and writes').toBe(200);
  });
});
