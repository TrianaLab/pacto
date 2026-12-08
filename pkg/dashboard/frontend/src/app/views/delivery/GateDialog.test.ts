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

const open = async (type: string) => {
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
  // Remove plans the whole published map the Build read gives (readMap), never the page's narrowed view
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(ENV as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(AreaPage, { target: g, props: { pages, route: at('#/build/environments'), map } }));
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

  it('removes the gate from the step, then deletes the gate block no step names', async () => {
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'ladder', intentDigest: 'sha256:i', declarations: 'ladders: []' } as never);
    const publish = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/x:1', draft: true } as never);
    const dlg = await open('readiness');
    dlg.querySelector<HTMLButtonElement>('[data-del^="gate:"]')!.click();
    await settle();
    const del = document.querySelector('[role=dialog]')!;
    expect(del.textContent).toContain('it leaves web: dev → prod');
    expect(del.textContent).toContain('the gate block readiness is deleted once no step names it');
    const ladder = plan.mock.calls[0][0] as { kind: string; values: { ladders: { gates?: Record<string, string[]> }[] } };
    expect(ladder.kind).toBe('ladder');
    expect(ladder.values.ladders[0].gates?.['dev>prod']).toEqual(['check']);
    del.querySelector<HTMLButtonElement>('[data-act^="del:gate:"]')!.click();
    await settle();
    expect(plan.mock.calls[1][0]).toEqual({ kind: 'policy', name: 'readiness', action: 'delete' });
    expect(publish.mock.calls.map((c) => c[0].kind)).toEqual(['ladder', 'policy']);
  });

  it('says where a gate no block sets is changed, with no Edit or Remove', async () => {
    const dlg = await open('check');
    expect(dlg.querySelector('[data-gedit]')).toBeNull();
    expect(dlg.querySelector('[data-del]')).toBeNull();
    expect(dlg.textContent).toContain('no gate block sets it');
  });
});
