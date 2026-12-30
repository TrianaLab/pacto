import { describe, it, expect, vi, beforeEach } from 'vitest';
import { isChunkError, pageFailure, retryOnce } from './chunkLoad.ts';
import { UPDATED_TEXT, DROPPED_TEXT } from '../data/errors.ts';

describe('chunk load rule (cold test 7, B2)', () => {
  beforeEach(() => sessionStorage.clear());
  it('recognises every browser wording and nothing else', () => {
    expect(isChunkError(new TypeError('Failed to fetch dynamically imported module: https://x/assets/entity-DXCW-HzO.js'))).toBe(true);
    expect(isChunkError(new TypeError('Importing a module script failed.'))).toBe(true);
    expect(isChunkError(new Error('error loading dynamically imported module'))).toBe(true);
    expect(isChunkError(new Error('Pacto did not answer'))).toBe(false);
  });
  it('reloads once silently, then says Pacto was updated, never the raw text', async () => {
    const reload = vi.fn();
    vi.stubGlobal('location', { ...location, reload });
    const e = new TypeError('Failed to fetch dynamically imported module: x.js');
    expect(await pageFailure(e)).toBeNull();
    expect(reload).toHaveBeenCalledTimes(1);
    expect(await pageFailure(e)).toEqual({ kind: 'updated', text: UPDATED_TEXT, act: 'Reload' });
    expect(reload).toHaveBeenCalledTimes(1);
    expect(await pageFailure(new Error('boom'))).toEqual({ kind: 'failed', text: 'Boom', act: 'Try again' });
    vi.unstubAllGlobals();
  });
  it('keeps the page when the connection dropped: no reload, the page says so', async () => {
    const reload = vi.fn();
    vi.stubGlobal('location', { ...location, reload });
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch'); }));
    const s = document.createElement('script'); s.type = 'module'; s.src = 'https://x/assets/index-A.js'; document.head.append(s);
    expect(await pageFailure(new TypeError('Failed to fetch dynamically imported module: x.js'))).toEqual({ kind: 'dropped', text: DROPPED_TEXT, act: 'Try again' });
    expect(reload).not.toHaveBeenCalled();
    s.remove(); vi.unstubAllGlobals();
  });
  // U25: a network drop is never blamed on an update, and each failure's action is the one its sentence names
  it('names the real cause and an action that matches it', async () => {
    const f = await pageFailure(new TypeError('Failed to fetch'));
    expect(f).toEqual({ kind: 'dropped', text: DROPPED_TEXT, act: 'Try again' });
    expect(f!.text).not.toMatch(/updated/i);
    expect(UPDATED_TEXT).toMatch(/Reload/);
  });
  it('V33: a blocked chunk is the connection, a chunk that answers is a plain failure; only a gone chunk is an update', async () => {
    const reload = vi.fn();
    vi.stubGlobal('location', { ...location, reload });
    const msg = 'Failed to fetch dynamically imported module: https://x/assets/entity-A.js';
    // blocked: the chunk's own request fails while the entry script answers
    vi.stubGlobal('fetch', vi.fn(async (u: string) => { if (String(u).includes('entity-A')) throw new TypeError('Failed to fetch'); return new Response('', { status: 200 }); }));
    expect((await pageFailure(new TypeError(msg)))!.kind).toBe('dropped');
    vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 200 })));
    expect((await pageFailure(new TypeError(msg)))!.kind, 'the file answers: no update to claim').toBe('failed');
    expect((await pageFailure(new TypeError(msg)))!.text).not.toContain('updated');
    vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 404 })));
    expect(await pageFailure(new TypeError(msg))).toBeNull();
    expect((await pageFailure(new TypeError(msg)))!.kind).toBe('updated');
    expect(reload).toHaveBeenCalledTimes(1);
    vi.unstubAllGlobals();
  });
});

describe('#706 M6: an area chunk is imported once more before the failure rule', () => {
  const gone = () => new TypeError('Failed to fetch dynamically imported module: https://x/assets/arrives-1.js');
  it('a chunk that fails once loads on the second import', async () => {
    const load = vi.fn().mockRejectedValueOnce(gone()).mockResolvedValueOnce('area');
    await expect(retryOnce(load)).resolves.toBe('area');
    expect(load).toHaveBeenCalledTimes(2);
  });
  it('a chunk that fails twice goes to pageFailure, imported exactly twice', async () => {
    const load = vi.fn().mockRejectedValue(gone());
    await expect(retryOnce(load)).rejects.toThrow(/dynamically imported module/);
    expect(load).toHaveBeenCalledTimes(2);
  });
  it('a failure that is no chunk error is never retried', async () => {
    const load = vi.fn().mockRejectedValue(new Error('Pacto did not answer'));
    await expect(retryOnce(load)).rejects.toThrow('Pacto did not answer');
    expect(load).toHaveBeenCalledTimes(1);
  });
});
