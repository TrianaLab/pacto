import { describe, it, expect, beforeEach, vi } from 'vitest';

const state = vi.fn(), discard = vi.fn();
vi.mock('../../lib/api.ts', () => ({ api: { blockPreviewState: (e: string) => state(e), blockPreviewDiscard: (r: string[], c?: string) => discard(r, c) }, ApiError: class extends Error {} }));
const { keepPreview, keptPreview, dropPreview, previewsOf, discardPreview } = await import('./previews.ts');

const pv = (service: string, environment: string, expires = '2026-12-14T18:00:00Z') => ({ service, environment, expires, changeSet: 'cs-1', refs: [`oci://r/${service}:1.9.0-preview.x@sha256:a`], changes: [] });
const NOW = +new Date('2026-12-14T16:00:00Z');

describe('the previews this browser started (cold test 1 B10, cold test 5 B3)', () => {
  beforeEach(() => { localStorage.clear(); state.mockReset(); });

  it('keeps a running preview per service until it is discarded, published or past its end', () => {
    keepPreview(pv('payments', 'preview-a'));
    keepPreview(pv('orders', 'preview-b'));
    expect(keptPreview('payments', NOW)?.environment).toBe('preview-a');
    // an Extend files the same preview again with its new end
    keepPreview(pv('payments', 'preview-a', '2026-12-14T20:00:00Z'));
    expect(keptPreview('payments', NOW)?.expires).toBe('2026-12-14T20:00:00Z');
    dropPreview('preview-a');
    expect(keptPreview('payments', NOW)).toBeNull();
    expect(keptPreview('orders', NOW)?.environment).toBe('preview-b');
    expect(keptPreview('orders', +new Date('2026-12-15T00:00:00Z')), 'past its end').toBeNull();
    expect(localStorage.getItem('pacto-previews'), 'and gone from the browser').toBeNull();
  });

  it('keeps one preview per service in this browser, so a reload or a new tab reads the same id and end (r5 B3)', () => {
    keepPreview(pv('payments', 'preview-a'));
    expect(JSON.parse(localStorage.getItem('pacto-previews') ?? '{}')).toMatchObject({ payments: { environment: 'preview-a', expires: '2026-12-14T18:00:00Z' } });
    expect(sessionStorage.getItem('pacto-previews')).toBeNull();
  });

  it("lists a service's preview for Where it runs, read again from the fleet; one that ended elsewhere leaves", async () => {
    keepPreview(pv('payments', 'preview-a'));
    state.mockResolvedValue({ expires: '2026-12-14T19:00:00Z', ready: true });
    expect(await previewsOf('payments', NOW)).toMatchObject([{ environment: 'preview-a', expires: '2026-12-14T19:00:00Z', ready: true }]);
    state.mockRejectedValue(new Error('down'));
    expect(await previewsOf('payments', NOW), 'an unread state keeps it, unknown').toMatchObject([{ environment: 'preview-a', ready: null }]);
    state.mockRejectedValue({ code: 'NotFound', message: 'gone' });
    expect(await previewsOf('payments', NOW)).toEqual([]);
    expect(keptPreview('payments', NOW)).toBeNull();
    keepPreview(pv('payments', 'preview-c'));
    state.mockResolvedValue(null);
    expect(await previewsOf('payments', NOW)).toEqual([]);
    expect(await previewsOf('nobody', NOW)).toEqual([]);
    localStorage.setItem('pacto-previews', '{nope');
    expect(keptPreview('payments', NOW)).toBeNull();
  });

  it('discards a preview by its id alone: the refs given, else the kept ones, else the fleet\'s (cold test 6, B4)', async () => {
    discard.mockReset(); discard.mockResolvedValue({});
    keepPreview(pv('payments', 'preview-a'));
    await discardPreview('preview-a');
    expect(discard).toHaveBeenLastCalledWith(['oci://r/payments:1.9.0-preview.x@sha256:a'], 'cs-1');
    expect(keptPreview('payments', NOW), 'and forgets it').toBeNull();
    state.mockResolvedValue({ refs: ['oci://r/x:1.0.0-preview.y@sha256:b'] });
    await discardPreview('preview-y');
    expect(discard).toHaveBeenLastCalledWith(['oci://r/x:1.0.0-preview.y@sha256:b'], undefined);
    state.mockResolvedValue({ refs: [] });
    await expect(discardPreview('preview-z')).rejects.toThrow('has ended or was discarded');
  });
});
