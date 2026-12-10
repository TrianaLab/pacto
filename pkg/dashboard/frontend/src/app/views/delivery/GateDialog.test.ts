// A gate on a step opens Edit gate and Remove gate (#600 M13c2): Edit prefills the create-a-gate form with its gate block
// and rule, Remove plans the platform map without it and then deletes the gate block nobody names any more.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import AreaPage from '../../testdata/AreaPage.svelte';
import { pages } from '../arrives/index.ts';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { mapOf, type PlatformMap } from '../../data/api/arrives.ts';
import { route as resolve, type Route } from '../../router.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; sessionStorage.clear(); forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const at = (hash: string) => { const r = resolve(hash); if (r.kind !== 'area') throw new Error(hash); return r.route as Route; };
const meta = { asOf: '2026-12-05T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages',
    segments: [{ from: 'dev', to: 'prod', stages: 1, gates: [{ type: 'readiness', rule: 'Declared readiness at least 80', state: 'clear', stages: 1 }, { type: 'check', rule: 'The contract check passes', state: 'clear', stages: 1 }] }] }] };
const map = mapOf(ENV as never) as NonNullable<PlatformMap>;
// the same map with the readiness gate set by a gate block of the published platform map
const ENVB = { ...ENV, ladders: [{ ...ENV.ladders[0], segments: [{ ...ENV.ladders[0].segments[0], gates: [{ ...ENV.ladders[0].segments[0].gates[0], block: 'min-80' }, ENV.ladders[0].segments[0].gates[1]] }] }] };

const open = async (type: string, env: typeof ENV = ENV, pol: unknown[] = []) => {
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
  // Remove plans the whole published map the Build read gives (readMap), never the page's narrowed view
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(env as never);
  vi.spyOn(api, 'blockList').mockImplementation(async (q) => ({ blocks: (q as { kind?: string }).kind === 'policy' ? pol : [], ...meta }) as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(AreaPage, { target: g, props: { pages, route: at('#/build/environments'), map: mapOf(env as never) } }));
  await settle();
  g.querySelector<HTMLButtonElement>(`[data-gate^="prod|${type}|"]`)!.click();
  await settle();
  return document.querySelector('[role=dialog]')!;
};

describe('a gate on a step', () => {
  it('opens Edit gate prefilled with its gate block and rule', async () => {
    const dlg = await open('readiness');
    const edit = dlg.querySelector<HTMLButtonElement>('[data-gedit]')!;
    expect(edit.textContent).toBe('Edit gate');
    edit.click();
    expect(JSON.parse(sessionStorage.getItem('pacto-cf-gate')!)).toEqual({ name: 'readiness', edit: 'readiness', seg: 'prod', segLad: 'web', rules: [{ t: 'readiness', min: 80 }] });
    expect(location.hash).toBe('#/build/new?goal=gate&step=2');
  });

  it('takes the gate off the step in the shared draft, published only by the one Review and publish (#600 M15l)', async () => {
    const plan = vi.spyOn(api, 'blockPlan');
    const publish = vi.spyOn(api, 'blockPublish');
    const dlg = await open('readiness', ENVB);
    await vi.waitFor(() => expect(dlg.querySelector('[data-gremove]')).not.toBeNull());
    dlg.querySelector<HTMLButtonElement>('[data-gremove]')!.click();
    await settle();
    expect(JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!).ladders[0].drop).toEqual({ 'dev>prod': ['readiness'] });
    expect(plan).not.toHaveBeenCalled(); expect(publish).not.toHaveBeenCalled();
    expect(document.querySelector('[role=dialog] [data-greview]')?.getAttribute('href')).toBe('#/build/environments?step=3');
  });

  it('opens Edit gate for every gate a block sets, with the block\'s own rule (#600 M15l)', async () => {
    const W = { ...ENV, ladders: [{ ...ENV.ladders[0], segments: [{ ...ENV.ladders[0].segments[0], gates: [{ type: 'window', rule: 'Set by the gate block office-hours', state: 'clear', stages: 0, block: 'office-hours' }] }] }] };
    const dlg = await open('window', W, [{ kind: 'policy', name: 'office-hours', values: { type: 'window', timezone: 'UTC', days: ['sat', 'sun'], hours: '09:00-17:00' } }]);
    await vi.waitFor(() => expect(dlg.querySelector('[data-gedit]')).not.toBeNull());
    dlg.querySelector<HTMLButtonElement>('[data-gedit]')!.click();
    expect(JSON.parse(sessionStorage.getItem('pacto-cf-gate')!).rules).toEqual([{ t: 'window', days: ['sat', 'sun'], hours: '09:00-17:00' }]);
  });

  it('says where a gate no block sets is changed, with no Edit or Remove', async () => {
    const dlg = await open('check');
    expect(dlg.querySelector('[data-gedit]')).toBeNull();
    expect(dlg.querySelector('[data-del]')).toBeNull();
    expect(dlg.textContent).toContain('no gate block sets it');
  });
});
