/**
 * Transport seam for the generated dashboard SDK.
 *
 * There is exactly ONE fetch implementation in the frontend, and it lives here.
 * The generated openapi-fetch client is configured with `dashboardFetch`, so every
 * backend call - live HTTP, the in-browser WASM demo, and the static `pacto doc`
 * export - flows through the same generated operation definitions and the same
 * request/response types (ADR-6).
 *
 *   generated SDK (openapi-fetch, typed from OpenAPI)
 *        -> dashboardFetch (this seam)
 *             -> static route table   (globalThis.__PACTO_STATIC__)
 *             -> real fetch()         (live HTTP; the WASM demo shims window.fetch)
 *
 * The static branch matches a request by its SEMANTICS - method, pathname,
 * normalized query parameters (order-independent) and, when a fixture is
 * body-sensitive, its request body - never by a raw URL string (requirement,
 * item 1). An operation with no matching fixture fails honestly with an HTTP 501
 * the facade turns into an ApiError, rather than a misleading 200 + null. Any quiet
 * offline degradation a static export wants (e.g. an empty services list, a null
 * cross-references answer) is an EXPLICIT fixture, not a universal fallback.
 */

import createClient from 'openapi-fetch';
import type { paths } from './generated/schema';
import { holdCancelled, holdSent, type HoldState } from '../app/data/interaction.ts';

/**
 * StaticRoute identifies the request semantics a fixture represents: the HTTP
 * method, the pathname, the normalized query parameters (order-independent), and -
 * only when the operation is body-sensitive - the request body. A fixture with no
 * `query` matches only a request with no query params; a fixture with no `body`
 * matches regardless of body (a body-insensitive operation).
 */
interface StaticRoute {
  method: string;
  path: string;
  query?: Record<string, string>;
  body?: unknown;
  response: unknown;
}

interface StaticExport {
  routes: StaticRoute[];
  service?: string;
}

function staticExport(): StaticExport | undefined {
  return (globalThis as unknown as { __PACTO_STATIC__?: StaticExport }).__PACTO_STATIC__;
}

const JSON_HEADERS = { 'content-type': 'application/json' } as const;

/** queryParams collapses a URL's search params into a plain record (last wins). */
function queryParams(url: URL): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of url.searchParams) out[k] = v;
  return out;
}

/** sameQuery compares two query records order-independently. */
function sameQuery(a: Record<string, string>, b: Record<string, string>): boolean {
  const ak = Object.keys(a);
  if (ak.length !== Object.keys(b).length) return false;
  return ak.every((k) => a[k] === b[k]);
}

/** canon recursively sorts object keys so body comparison is key-order-independent. */
function canon(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(canon);
  if (v && typeof v === 'object') {
    const o = v as Record<string, unknown>;
    return Object.fromEntries(Object.keys(o).sort().map((k) => [k, canon(o[k])]));
  }
  return v;
}

function deepEqual(a: unknown, b: unknown): boolean {
  return JSON.stringify(canon(a)) === JSON.stringify(canon(b));
}

function safeParse(body: string): unknown {
  if (body === '') return undefined;
  try {
    return JSON.parse(body);
  } catch {
    return body;
  }
}

/**
 * staticResponse answers a request from the static export's request-semantic route
 * table. A fixture matches when its method, pathname and normalized query all match
 * and - when the fixture is body-sensitive - its body deep-equals the request body.
 * An unmatched operation returns HTTP 501 so the facade fails honestly instead of
 * handing the UI a misleading 200 + null.
 */
function staticResponse(data: StaticExport, req: Request, body: string): Response {
  const url = new URL(req.url, 'http://static.local');
  const method = req.method.toUpperCase();
  const query = queryParams(url);
  const parsedBody = safeParse(body);
  const match = data.routes.find(
    (r) =>
      r.method.toUpperCase() === method &&
      r.path === url.pathname &&
      sameQuery(r.query ?? {}, query) &&
      (r.body === undefined || deepEqual(r.body, parsedBody)),
  );
  if (match) {
    return new Response(JSON.stringify(match.response), { status: 200, headers: JSON_HEADERS });
  }
  return new Response(
    JSON.stringify({ title: 'Unsupported operation', detail: `no static fixture for ${method} ${url.pathname}` }),
    { status: 501, headers: JSON_HEADERS },
  );
}

// Identical GETs in flight share one request: two figures of a page that read the same
// answer cost the server one read (#600 P34, one request per figure). Each caller reads
// its own clone. Only while in flight: a refresh after the answer lands asks again.
// Each sharer keeps its own abort: a caller's abort only detaches that caller, and the
// shared request aborts when the last sharer leaves.
interface Shared {
  response: Promise<Response>;
  controller: AbortController;
  sharers: number;
}
const inflight = new Map<string, Shared>();

function abortError(signal: AbortSignal): unknown {
  return signal.reason ?? new DOMException('The operation was aborted.', 'AbortError');
}

/** sharedGet joins (or starts) the in-flight read for the URL under the caller's own signal. */
function sharedGet(input: Request): Promise<Response> {
  const signal = input.signal;
  if (signal?.aborted) return Promise.reject(abortError(signal));
  const key = input.url;
  let shared = inflight.get(key);
  if (!shared) {
    const controller = new AbortController();
    const entry: Shared = {
      controller,
      sharers: 0,
      response: fetch(new Request(input, { signal: controller.signal })).finally(() => {
        if (inflight.get(key) === entry) inflight.delete(key);
      }),
    };
    inflight.set(key, entry);
    shared = entry;
  }
  const entry = shared;
  entry.sharers++;
  return new Promise<Response>((resolve, reject) => {
    let settled = false;
    const onAbort = () => {
      if (settled) return;
      settled = true;
      entry.sharers--;
      if (entry.sharers === 0 && inflight.get(key) === entry) {
        inflight.delete(key);
        entry.controller.abort(signal.reason);
      }
      reject(abortError(signal));
    };
    signal?.addEventListener('abort', onAbort, { once: true });
    entry.response.then(
      (res) => {
        if (settled) return;
        settled = true;
        signal?.removeEventListener('abort', onAbort);
        resolve(res.clone());
      },
      (err) => {
        if (settled) return;
        settled = true;
        signal?.removeEventListener('abort', onAbort);
        reject(err);
      },
    );
  });
}

/** assetReachable: whether the server still answers for one of the page's own assets (any status, a redeploy's 404
 * too); false only when the connection itself fails. The chunk-load rule asks it before it reloads the page. */
export async function assetReachable(url: string): Promise<boolean> {
  if (staticExport()) return true;
  try { await fetch(url, { method: 'HEAD', cache: 'no-store' }); return true; } catch { return false; }
}

/** assetStatus: the HTTP status the server answers for one of the page's assets now (0 when the request itself fails:
 * a blocked or dropped connection). The chunk-load rule asks it of the chunk that failed (V33), so a page reports the real
 * cause: gone (404/410), there, or unreachable. */
export async function assetStatus(url: string): Promise<number> {
  try { return (await fetch(url, { method: 'HEAD', cache: 'no-store' })).status; } catch { return 0; }
}

/**
 * SentRequest is the Request every generated call builds: the same Request, carrying its body as the text it was built
 * from (sentBody), so the WASM demo keeps a write the moment it is sent instead of after an asynchronous read (cold test
 * 12 C14).
 */
export class SentRequest extends Request {
  readonly sentBody: string | null;
  constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(input, init);
    this.sentBody = typeof init?.body === 'string' ? init.body : null;
  }
}

// the browser's own mark on a write Undo cancelled while the server held it: never a server refusal code
export const HOLD_CANCELLED = 'HoldCancelled';

/**
 * The one undo window (cold test 13 B1): every write that offers Undo is sent at once and the server holds it for its
 * window (dashboard.Holding), so leaving the page has nothing left to send. kit/acting.ts windowed sets holding.next
 * before it starts the write; the first write request after that carries X-Pacto-Hold and hands its hold id to next.
 * The server answers 202 at once; this seam then reads the hold until it is sent and answers the caller with what the
 * write itself answered, so a caller never sees the hold. A hold cancelled by Undo rejects with code HoldCancelled.
 */
export const holding: { next: ((id: string) => void) | null } = { next: null };
const holdCsrf = new Map<string, string>();
const holdUrl = (id: string) => new URL(`/api/holds/${encodeURIComponent(id)}`, baseUrl()).toString();
type Hold = { state: HoldState; until: number; status?: number; body?: string; contentType?: string };
const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));
async function readHold(id: string): Promise<Response> {
  for (;;) {
    const res = await fetch(holdUrl(id), { cache: 'no-store' });
    if (!res.ok) throw Object.assign(new Error(`the held write is lost: ${await res.text()}`), { code: 'HoldLost' });
    const h = (await res.json()) as Hold;
    if (holdCancelled(h)) { holdCsrf.delete(id); throw Object.assign(new Error('undone: nothing was sent'), { code: HOLD_CANCELLED }); }
    if (holdSent(h)) { holdCsrf.delete(id); return new Response(h.body || null, { status: h.status, headers: { 'Content-Type': h.contentType || 'application/json' } }); }
    await pause(Math.max(250, Math.min(1000, h.until - Date.now())));
  }
}
/** cancelHold is Undo inside the window: true when the server cancelled it, false when it was sent already. */
export async function cancelHold(id: string): Promise<boolean> {
  const csrf = holdCsrf.get(id);
  const res = await fetch(holdUrl(id), { method: 'DELETE', headers: csrf ? { 'X-Pacto-CSRF': csrf } : {} });
  if (res.status === 409) return false;
  if (!res.ok) throw new Error(await res.text());
  holdCsrf.delete(id);
  return true;
}
async function heldWrite(input: Request, onId: (id: string) => void): Promise<Response> {
  input.headers.set('X-Pacto-Hold', '1');
  // keepalive: a person who leaves the moment they click still sends it
  const res = await fetch(input, { keepalive: true });
  if (res.status !== 202) return res;
  const id = ((await res.clone().json().catch(() => null)) as { hold?: { id?: string } } | null)?.hold?.id;
  if (!id) return res;
  holdCsrf.set(id, input.headers.get('X-Pacto-CSRF') ?? '');
  onId(id);
  return readHold(id);
}

/** dashboardFetch is the single transport seam (see file header). */
export async function dashboardFetch(input: Request): Promise<Response> {
  const data = staticExport();
  if (data) {
    const method = input.method.toUpperCase();
    const body = method === 'GET' || method === 'HEAD' ? '' : await input.clone().text();
    return staticResponse(data, input, body);
  }
  if (input.method.toUpperCase() !== 'GET') {
    const onId = holding.next;
    if (!onId) return fetch(input);
    holding.next = null;
    return heldWrite(input, onId);
  }
  return sharedGet(input);
}

/**
 * baseUrl gives the generated client a VALID absolute origin for Request
 * construction in every environment: the page origin for live HTTP and the WASM
 * demo (same-origin, so requests hit the right server and the demo's window.fetch
 * shim still matches by pathname), and a sentinel for the file:// static export
 * (origin "null") where dashboardFetch short-circuits and only the request
 * semantics matter. It never changes which server a live request reaches.
 */
function baseUrl(): string {
  const origin = (globalThis as { location?: { origin?: string } }).location?.origin;
  return origin && origin !== 'null' ? origin : 'http://pacto.local';
}

/**
 * client is the generated, strongly typed dashboard API client. It owns every
 * backend URL, query serialization and request body from the OpenAPI contract;
 * handwritten code never reconstructs any of them.
 */
// Array query params go out comma-separated (`kinds=service,target`), the form the
// backend declares (`explode: false`) and validates item by item.
export const client = createClient<paths>({
  baseUrl: baseUrl(),
  fetch: dashboardFetch,
  Request: SentRequest,
  querySerializer: { array: { style: 'form', explode: false } },
});
