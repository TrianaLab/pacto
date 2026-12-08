import { describe, it, expect, vi, beforeEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { createBlockFlow } from './blockFlow.svelte.ts';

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
});
