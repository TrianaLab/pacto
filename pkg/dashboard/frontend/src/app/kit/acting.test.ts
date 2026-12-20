// The one undo window (cold test 13 B1): a write with Undo is sent at once and the server holds it for the window, so
// leaving needs no flush; Undo inside the window cancels it on the server, Undo after it takes the written action back.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { windowed } from './acting.ts';
import { holding, dashboardFetch, SentRequest } from '../../lib/transport.ts';

// a server with dashboard.Holding: holds every X-Pacto-Hold write, sends it when told, cancels it on DELETE
function holdingServer() {
  const holds = new Map<string, { state: string; body: string; until: number }>();
  const seen: Request[] = [];
  let n = 0;
  const f = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(input instanceof Request ? input.url : String(input));
    const method = (init?.method ?? (input instanceof Request ? input.method : 'GET')).toUpperCase();
    const m = url.pathname.match(/^\/api\/holds\/(.+)$/);
    if (m) {
      const h = holds.get(m[1]);
      if (!h) return new Response('gone', { status: 404 });
      if (method === 'DELETE') { if (h.state !== 'held') return Response.json(h, { status: 409 }); h.state = 'cancelled'; return Response.json(h); }
      return Response.json(h.state === 'sent' ? { ...h, status: 201, contentType: 'application/json' } : h);
    }
    if (input instanceof Request) seen.push(input);
    if (input instanceof Request && input.headers.get('X-Pacto-Hold')) {
      const id = `h${++n}`;
      holds.set(id, { state: 'held', body: '{"metadata":{"name":"op-1"}}', until: Date.now() });
      return Response.json({ hold: { id, until: Date.now() } }, { status: 202 });
    }
    return Response.json({ plain: true }, { status: 201 });
  });
  const send = (id: string) => { holds.get(id)!.state = 'sent'; };
  return { f, holds, seen, send };
}
const post = () => dashboardFetch(new SentRequest('http://x.local/api/delivery/operations', { method: 'POST', body: '{"a":1}' })).then((r) => r.json());

afterEach(() => { vi.restoreAllMocks(); holding.next = null; });

describe('the one undo window', () => {
  it('sends the write at once, keepalive, held on the server; the caller reads what the write answered once it is sent', async () => {
    const s = holdingServer();
    const done = vi.fn();
    windowed(post, { done });
    await vi.waitFor(() => expect(s.holds.size).toBe(1));
    expect(s.seen[0].headers.get('X-Pacto-Hold')).toBe('1');
    expect(s.f.mock.calls[0][1]).toEqual({ keepalive: true });
    expect(holding.next, 'the hook is taken by the one write').toBeNull();
    expect(done).not.toHaveBeenCalled();
    const refresh = vi.fn(); window.addEventListener('pacto:refresh', refresh);
    s.send('h1');
    await vi.waitFor(() => expect(done).toHaveBeenCalledWith({ metadata: { name: 'op-1' } }), { timeout: 3000 });
    expect(refresh, 'cold test 13 C10: every count reads again once it is written').toHaveBeenCalledTimes(1);
    window.removeEventListener('pacto:refresh', refresh);
  });

  it('Undo inside the window cancels it on the server: nothing is written and the page puts back what it showed', async () => {
    const s = holdingServer();
    const undoHeld = vi.fn(), undoWritten = vi.fn(async () => {}), fail = vi.fn(), done = vi.fn();
    const d = windowed(post, { undoHeld, undoWritten, fail, done });
    await d.undo!();
    expect(s.holds.get('h1')!.state).toBe('cancelled');
    expect(undoHeld).toHaveBeenCalled();
    expect(undoWritten).not.toHaveBeenCalled();
    await new Promise((r) => setTimeout(r, 400));
    expect(fail, 'a cancel is no failure').not.toHaveBeenCalled();
    expect(done).not.toHaveBeenCalled();
  });

  it('Undo after the window takes the written action back with what it answered', async () => {
    const s = holdingServer();
    const undoWritten = vi.fn(async () => {});
    const d = windowed(post, { undoWritten });
    await vi.waitFor(() => expect(s.holds.size).toBe(1));
    s.send('h1');
    await d.undo!();
    expect(undoWritten).toHaveBeenCalledWith({ metadata: { name: 'op-1' } });
  });

  it('a write that sends nothing held frees the hook, and a server without holds answers as itself', async () => {
    holdingServer();
    const fail = vi.fn();
    windowed(async () => { throw new Error('refused before it was sent'); }, { fail });
    await vi.waitFor(() => expect(fail).toHaveBeenCalled());
    expect(holding.next).toBeNull();
    // a plain write after it carries no hold
    expect(await post()).toEqual({ plain: true });
    const undoWritten = vi.fn(async () => {});
    vi.restoreAllMocks();
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(Response.json({ ok: 1 }, { status: 201 }));
    const d = windowed(post, { undoWritten });
    await d.undo!();
    expect(undoWritten, 'no hold: the written action is taken back').toHaveBeenCalledWith({ ok: 1 });
    expect(() => windowed(() => { throw new Error('sync'); }, { fail })).not.toThrow();
  });
});
