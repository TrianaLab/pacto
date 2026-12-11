import { describe, it, expect, vi, beforeEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { createBlockFlow, changing, isChanging } from './blockFlow.svelte.ts';

const plan = (d: string) => ({ intentDigest: d, declarations: d, refusals: [] }) as never;
describe('the block flow (frontend-07)', () => {
  beforeEach(() => vi.restoreAllMocks());

  it('a preview for the old input that answers after an edit is dropped, and publish sends the changes it planned', async () => {
    let name = 'a';
    let release!: (v: unknown) => void;
    vi.spyOn(api, 'blockPlan').mockImplementationOnce(() => new Promise((r) => (release = r)) as never).mockResolvedValueOnce(plan('sha256:new'));
    const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'r' } as never);
    const ev = vi.fn(); window.addEventListener('pacto:refresh', ev);
    const f = createBlockFlow(() => [{ kind: 'offering', name, values: { n: name } }] as never);
    const old = f.preview();
    name = 'b';
    await f.preview();
    release(plan('sha256:old'));
    await old;
    expect(f.plan?.intentDigest).toBe('sha256:new');
    name = 'c'; // an edit after the preview is not what was reviewed
    expect(await f.publish()).toBe(true);
    expect(pub).toHaveBeenCalledWith({ kind: 'offering', name: 'b', values: { n: 'b' }, intentDigest: 'sha256:new' });
    expect(ev).toHaveBeenCalledTimes(1);
    expect(f.ready).toBe(false);
  });

  it('names the refusals by block, keeps a call failure and never publishes without a digest', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValueOnce({ intentDigest: 'd1', refusals: [] } as never).mockRejectedValueOnce(new Error('down'));
    const pub = vi.spyOn(api, 'blockPublish');
    const f = createBlockFlow(() => [{ kind: 'ladder', name: 'map' }, { kind: 'placement', name: 'p' }] as never);
    await f.preview();
    expect(f.errs).toEqual([{ code: 'Unknown', message: 'placement p: down' }]);
    expect(f.ready).toBe(false);
    expect(await f.publish()).toBe(false);
    expect(pub).not.toHaveBeenCalled();
  });

  it('reads a draft that cannot plan as its refusal', async () => {
    const f = createBlockFlow(() => ({ code: 'BadYaml', message: 'line 3' }));
    await f.preview();
    expect(f.errs).toEqual([{ code: 'BadYaml', message: 'line 3' }]);
    expect(f.busy).toBe(false);
  });

  // Store test (#600 M16 phase 1, test c): no zone shows the old shape once the result reads Published. Until the block
  // list serves the published reference the flow has not published as far as any page is concerned, and the object reads
  // Changing; the pages re-read before the result appears.
  it('says Published only once the store serves the new revision, and marks the object Changing until then', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue(plan('sha256:d'));
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://reg/gates/prod-approval:2@sha256:new' } as never);
    let served = false;
    const seen: { published: number; changing: boolean }[] = [];
    const f = createBlockFlow(() => [{ kind: 'gate', name: 'prod-approval' }] as never);
    vi.spyOn(api, 'blockList').mockImplementation(async () => {
      seen.push({ published: f.published.length, changing: isChanging('gate', 'prod-approval') });
      return { blocks: [{ kind: 'gate', name: 'prod-approval', ref: served ? 'reg/gates/prod-approval:2@sha256:new' : 'reg/gates/prod-approval:1@sha256:old' }] } as never;
    });
    // a zone that re-reads on the refresh reads the new shape, and the result is not drawn yet
    const atRefresh: { published: number; ref: string }[] = [];
    const onRefresh = async () => { const published = f.published.length; const l = await api.blockList({ kind: 'gate' }); atRefresh.push({ published, ref: l.blocks![0].ref }); };
    window.addEventListener('pacto:refresh', onRefresh);
    await f.preview();
    setTimeout(() => (served = true), 600);
    expect(await f.publish()).toBe(true);
    window.removeEventListener('pacto:refresh', onRefresh);
    // while the old revision was served: never Published, always Changing
    const before = seen.filter((x) => x.changing);
    expect(before.length).toBeGreaterThan(1);
    expect(before.every((x) => x.published === 0)).toBe(true);
    expect(f.published.map((p) => p.ref)).toEqual(['oci://reg/gates/prod-approval:2@sha256:new']);
    expect(changing.keys).toEqual([]);
    await new Promise((r) => setTimeout(r, 0));
    expect(atRefresh[0]).toEqual({ published: 0, ref: 'reg/gates/prod-approval:2@sha256:new' });
  });
});
