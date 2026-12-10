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

const open = async (type: string, env: typeof ENV = ENV) => {
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
  // Remove plans the whole published map the Build read gives (readMap), never the page's narrowed view
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(env as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  location.hash = '#/build/environments';
  apps.push(mount(AreaPage, { target: g, props: { pages, route: at('#/build/environments'), map: env === ENV ? map : mapOf(env as never) as NonNullable<PlatformMap> } }));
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
    // the address names the gate edited and the page to return to, never only the session (#600 M15l P8)
    expect(location.hash).toBe('#/build/new?goal=gate&step=2&edit=readiness&back=%23%2Fbuild%2Fenvironments');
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

  it('gives the vulnerability gate one place to change it, never a loop through Settings (#600 M15l P5)', async () => {
    const env = structuredClone(ENV);
    env.ladders[0].segments[0].gates.push({ type: 'vuln', rule: 'Refuses a finding at or above high; scans no older than 168h', state: 'clear', stages: 1 });
    {
      const dlg = await open('vuln', env);
      expect([...dlg.querySelectorAll('a')].map((a) => a.textContent)).not.toContain('Edit threshold');
      expect(dlg.querySelector('a[href^="#/settings"]')).toBeNull();
      expect(dlg.querySelector('[data-gedit]')).toBeNull();
      expect(dlg.textContent).toContain('spec.gates.vulnerabilities: change them in the service\'s delivery declaration');
    }
  });
});

// #600 M15l: a change held at the vulnerability gate links each advisory its refusal names to that advisory's exceptions
describe('the vulnerability gate verdicts', () => {
  it('link each advisory a refusal names to its exception drawer', async () => {
    const { default: GateDialog } = await import('./GateDialog.svelte');
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(ENV as never);
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
    const r = { id: 'prod', name: 'prod', source: '', prov: 'declared', ups: [], envs: [], ladders: [] };
    const tok = { id: 't', svc: 'pay', ver: '1.0.0', st: 'held', why: '1 vulnerabilities at or above high: CVE-2026-48213', k: 0, at: 'c', from: null, lad: '', pi: 0, you: false, key: 'held:pay', href: '' };
    const X = { rungs: [r], ladders: [], toks: [tok], flat: false };
    apps.push(mount(GateDialog, { target: document.body, props: { X: X as never, g: { type: 'vuln', label: 'vulnerabilities', state: 'holding', rule: 'No open vulnerability at or above high in a signed scan no older than 168h', stages: 1 }, r: r as never } }));
    await settle();
    const a = document.querySelector<HTMLAnchorElement>('[data-gexc="CVE-2026-48213"]')!;
    expect(a.getAttribute('href')).toBe('#/vulnerabilities/CVE-2026-48213?do=exception');
    expect(a.textContent).toBe('CVE-2026-48213: add an exception');
  });
});
