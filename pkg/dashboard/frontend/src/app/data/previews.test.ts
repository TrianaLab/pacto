import { describe, it, expect, beforeEach, vi } from 'vitest';

const state = vi.fn(), discard = vi.fn();
vi.mock('../../lib/api.ts', () => ({ api: { blockPreviewState: (e: string) => state(e), blockPreviewDiscard: (r: string[], c?: string, e?: string) => discard(r, c, e) }, ApiError: class extends Error {} }));
const { keepPreview, keptPreview, dropPreview, previewsOf, onPreviews, startedHere, discardPreview, previewStatus, previewPhase } = await import('./previews.ts');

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

  // service-builder.spec C10: the service page drew its Try button before the builder started a preview (a view kept
  // alive across the hash change), so it listens: every change of the kept previews, and only a change, reads them again
  it('tells a page each time the kept previews change, never when a write changes nothing', () => {
    const fn = vi.fn(); const off = onPreviews(fn);
    keepPreview(pv('payments', 'preview-a')); expect(fn).toHaveBeenCalledTimes(1);
    keepPreview(pv('payments', 'preview-a')); expect(fn, 'the same preview filed again').toHaveBeenCalledTimes(1);
    dropPreview('preview-zzz'); expect(fn, 'nothing dropped').toHaveBeenCalledTimes(1);
    dropPreview('preview-a'); expect(fn).toHaveBeenCalledTimes(2);
    dispatchEvent(new StorageEvent('storage', { key: 'pacto-previews' })); expect(fn, 'another tab').toHaveBeenCalledTimes(3);
    off(); keepPreview(pv('orders', 'preview-b')); expect(fn, 'unsubscribed').toHaveBeenCalledTimes(3);
  });

  it('lists a preview this browser started before the fleet lists it, read back first, never one the fleet holds or that ended', async () => {
    keepPreview(pv('payments', 'preview-a'));
    keepPreview(pv('orders', 'preview-b'));
    keepPreview(pv('billing', 'preview-c'));
    state.mockImplementation(async (e: string) => (e === 'preview-c' ? null : { expires: '2026-12-14T19:00:00Z' }));
    expect(await startedHere(['preview-b'], NOW)).toEqual([{ name: 'preview-a', service: 'payments', expires: '2026-12-14T19:00:00Z' }]);
    expect(state).not.toHaveBeenCalledWith('preview-b');
  });

  it('keeps one preview per service in this browser, so a reload or a new tab reads the same id and end (r5 B3)', () => {
    keepPreview(pv('payments', 'preview-a'));
    expect(JSON.parse(localStorage.getItem('pacto-previews') ?? '{}')).toMatchObject({ payments: { environment: 'preview-a', expires: '2026-12-14T18:00:00Z' } });
    expect(sessionStorage.getItem('pacto-previews')).toBeNull();
  });

  it("lists a service's preview for Where it runs, read again from the fleet; one that ended elsewhere leaves", async () => {
    keepPreview(pv('payments', 'preview-a'));
    state.mockResolvedValue({ expires: '2026-12-14T19:00:00Z', ready: true, state: 'ready' });
    expect(await previewsOf('payments', NOW)).toMatchObject([{ environment: 'preview-a', expires: '2026-12-14T19:00:00Z', ready: true }]);
    // cold test 13 C19: once its changes are published as the newest version, the service page says so, never ready
    state.mockResolvedValue({ expires: '2026-12-14T19:00:00Z', ready: true, state: 'ready', boxes: [{ kind: 'service', service: 'payments', state: 'ready', version: '1.9.0-preview.a' }] });
    expect((await previewsOf('payments', NOW, '1.9.0'))[0].phase?.word).toBe('published as 1.9.0');
    expect((await previewsOf('payments', NOW, '1.8.0'))[0].phase?.word).toBe('ready');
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

  it('discards a preview by its id alone: the refs given, else the kept ones, else the server resolves them (cold test 6, B4, R15-fields)', async () => {
    discard.mockReset(); discard.mockResolvedValue({});
    // once discarded, the preview state names none of its revisions (the read-back, data/write.ts previewGone)
    state.mockResolvedValue({ refs: [] });
    keepPreview(pv('payments', 'preview-a'));
    await discardPreview('preview-a');
    expect(discard).toHaveBeenLastCalledWith(['oci://r/payments:1.9.0-preview.x@sha256:a'], 'cs-1', 'preview-a');
    expect(keptPreview('payments', NOW), 'and forgets it').toBeNull();
    // with no refs here, the environment goes to the server, which ends the revisions that run it now
    await discardPreview('preview-y');
    expect(discard).toHaveBeenLastCalledWith([], undefined, 'preview-y');
    // when none runs it, the refusal shown is the one the server answers, code and words as served
    const served = 'Pacto reads no revision that runs preview-z now: it has ended or was discarded';
    discard.mockRejectedValueOnce(Object.assign(new Error(served), { status: 404, code: 'NotFound' }));
    await expect(discardPreview('preview-z')).rejects.toMatchObject({ code: 'NotFound', message: served });
  });
});

describe('cold test 9 B2: the one preview status, from the readiness of its resources', () => {
  const box = (o: object) => ({ service: 'payments', kind: 'service', state: 'ready', ...o });
  it('is starting while any resource is, and names what it waits for and why each one waits', () => {
    const s = previewStatus({ environment: 'preview-a', ready: false, boxes: [box({ namespace: 'preview-a-payments' }), box({ kind: 'offering', configuration: 'cache', state: 'provisioning', why: 'the provider reports Provisioning' })], connections: [], refs: [], owner: '', ttlLeft: 0 } as never);
    expect(s.state).toBe('starting');
    expect(s.line).toBe('starting: waiting for cache');
    expect(s.resources[1]).toMatchObject({ name: 'cache', state: 'provisioning', why: 'the provider reports Provisioning' });
    // no route: the open action is its status and logs, with the log command of each service it runs
    expect(s.open).toEqual({ kind: 'status', label: 'Open status and logs' });
    expect(s.logs).toEqual(['kubectl -n preview-a-payments logs -l app.kubernetes.io/name=payments --tail=100']);
  });
  it('is ready only when the environment and every resource are, and opens the route when the change has one', () => {
    const s = previewStatus({ environment: 'preview-a', ready: true, state: 'ready', boxes: [box({}), box({ kind: 'offering', configuration: 'web', url: 'https://payments.preview-a.example/' })], connections: [], refs: [], owner: '', ttlLeft: 0 } as never);
    expect(s.state).toBe('ready');
    expect(s.open).toEqual({ kind: 'route', href: 'https://payments.preview-a.example/', label: 'Open app' });
    // every box ready but the environment not yet: still starting, never ready because it was just asked
    expect(previewStatus({ environment: 'preview-a', ready: false, boxes: [box({})], connections: [], refs: [], owner: '', ttlLeft: 0 } as never).state).toBe('starting');
  });
  it('names a failed resource and why', () => {
    const s = previewStatus({ environment: 'preview-a', ready: false, state: 'failed', boxes: [box({ state: 'failed', why: 'the target does not conform to its contract' })], connections: [], refs: [], owner: '', ttlLeft: 0 } as never);
    expect(s.state).toBe('failed');
    expect(s.line).toBe('payments failed: the target does not conform to its contract');
  });
});

// cold test 10 C8: what a preview's changes were published as is read from the fleet, so a reload keeps it
describe('previewPublished', () => {
  it('names the release a preview runs a prerelease of once it is the newest published', async () => {
    const { previewPublished } = await import('./previews.ts');
    const st = { boxes: [{ kind: 'service', service: 'svc', version: '1.9.0-preview.ab12' }] } as never;
    expect(previewPublished(st, 'svc', '1.9.0')).toBe('1.9.0');
    expect(previewPublished(st, 'svc', '1.8.0'), 'not published yet').toBe('');
    expect(previewPublished(st, 'other', '1.9.0')).toBe('');
    expect(previewPublished(null, 'svc', '1.9.0')).toBe('');
  });
});

describe('cold test 13 B1: Discard takes the one Undo window, held on the server', () => {
  it('sends the discard at once as a held write, and says it with Undo', async () => {
    const { discardHeld } = await import('./previews.ts');
    const { api } = await import('../../lib/api.ts');
    const { ui } = await import('../ui.svelte.ts');
    const { holding } = await import('../../lib/transport.ts');
    try {
      let held = false;
      state.mockReset(); // the preview's state answers nothing once discarded: the discard reads back as gone
      const gone = vi.spyOn(api, 'blockPreviewDiscard').mockImplementation(async () => { held = holding.next !== null; return {} as never; });
      vi.spyOn(api, 'blockPreviewState').mockRejectedValue(Object.assign(new Error('gone'), { status: 404 }));
      const done = vi.fn(), confirmed = vi.fn();
      // R8-08 (RC50): Discard opens the one confirm first: nothing is sent on the click
      await discardHeld('preview-a', ['oci://r/a:1.0.0-preview.a@sha256:1'], '', { done, confirmed });
      expect(gone, 'nothing sent before Confirm').not.toHaveBeenCalled();
      // R17-31 (RC102): nor is it under way (the row's "Discarding…") before Confirm
      expect(confirmed).not.toHaveBeenCalled();
      expect(ui.dialog).toMatchObject({ kind: 'act', id: 'discard:preview-a', plan: { title: 'Discard the temporary environment preview-a', go: 'Discard' } });
      const { confirmAct } = await import('../kit/acting.ts');
      await confirmAct('discard:preview-a', (ui.dialog as unknown as { plan: never }).plan);
      expect(ui.act?.msg).toBe('Discard the temporary environment preview-a');
      expect(confirmed).toHaveBeenCalledTimes(1);
      await vi.waitFor(() => expect(done).toHaveBeenCalled());
      expect(gone).toHaveBeenCalledWith(['oci://r/a:1.0.0-preview.a@sha256:1'], undefined, 'preview-a');
      expect(held, 'its request carries the hold').toBe(true);
    } finally { vi.restoreAllMocks(); }
  });
});

// cold test 11 C19: the drawing, the footer and the header read one phase, so a published preview never says try it
describe('previewPhase', () => {
  // each status carries the line previewStatus writes for it
  const st = (state: 'ready' | 'starting' | 'failed', line: string) => ({ state, line, resources: [], open: { kind: 'status', label: '' }, logs: [] }) as never;
  it('says published over ready once its changes are published', () => {
    expect(previewPhase('pv-a', st('ready', 'ready'), '1.9.0')).toMatchObject({ state: 'published', word: 'published as 1.9.0' });
    expect(previewPhase('pv-a', st('ready', 'ready'), '1.9.0').hint).not.toMatch(/try it/);
  });
  it('says requested, starting, ready or did not start from the status', () => {
    expect(previewPhase('pv-a', null, '').state).toBe('requested');
    expect(previewPhase('pv-a', st('starting', 'starting: waiting for cache'), '').hint).toBe('The temporary environment pv-a is starting: waiting for cache.');
    expect(previewPhase('pv-a', st('ready', 'ready'), '').hint).toMatch(/is ready: try it, then publish or discard it\.$/);
    expect(previewPhase('pv-a', st('failed', 'cache failed'), '')).toMatchObject({ state: 'failed', word: 'did not start', hint: 'The temporary environment pv-a did not start: cache failed.' });
  });
});
