// The gates on a step, edited in place (#600 M16 phase 9): Edit gate opens the rule prefilled with its gate block and rule,
// Add a check puts a new gate block on the step, Remove takes one off, all into the shared draft the unsaved changes bar
// publishes; nothing here plans or publishes on its own.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import AreaPage from '../../testdata/AreaPage.svelte';
import { pages } from '../arrives/index.ts';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { mapOf, gateLift, type PlatformMap } from '../../data/api/arrives.ts';
import { ruleWords } from '../../data/api/delivery.ts';
import { SETI } from '../../data/api/settings.ts';
import { route as resolve, type Route } from '../../router.ts';
import * as drafts from '../../data/draftStore.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear()); forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const at = (hash: string) => { const r = resolve(hash); if (r.kind !== 'area') throw new Error(hash); return r.route as Route; };
const meta = { asOf: '2026-12-05T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages',
    segments: [{ from: 'dev', to: 'prod', stages: 1, gates: [{ type: 'readiness', rule: 'Declared readiness at least 80', threshold: { minScore: 80 }, state: 'clear', stages: 1, group: 'services' }, { type: 'check', rule: 'The contract check passes', state: 'clear', stages: 1, group: 'services' }] }] }] };
const map = mapOf(ENV as never) as NonNullable<PlatformMap>;
// the same map with the readiness gate set by a gate block of the published platform map
const ENVB = { ...ENV, ladders: [{ ...ENV.ladders[0], segments: [{ ...ENV.ladders[0].segments[0], gates: [{ ...ENV.ladders[0].segments[0].gates[0], block: 'min-80', platform: true, group: 'platform' }, ENV.ladders[0].segments[0].gates[1]] }] }] };

const step = encodeURIComponent('env:prod/gate:web:dev>prod');
const open = async (type: string, env: typeof ENV = ENV, pol: unknown[] = []) => {
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(env as never);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'owner', key: 'platform', label: 'platform', services: 3 }, { kind: 'owner', key: 'payments', label: 'payments', services: 2 }], ...meta } as never);
  vi.spyOn(api, 'blockList').mockImplementation(async (q) => ({ blocks: (q as { kind?: string }).kind === 'policy' ? pol : [], ...meta }) as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  location.hash = '#/build/path?focus=' + step;
  apps.push(mount(AreaPage, { target: g, props: { pages, route: at(location.hash), map: mapOf(env as never), cat: null } }));
  await settle();
  if (type) { await vi.waitFor(() => expect(g.querySelector(`[data-gopen="web|${type}"]`)).not.toBeNull()); g.querySelector<HTMLButtonElement>(`[data-gopen="web|${type}"]`)!.click(); await settle(); }
  return g.querySelector<HTMLElement>('.mt-card')!;
};
const draft = () => (drafts.read('platform-map', 'platform')?.value ?? null) as ReturnType<typeof JSON.parse>;
// R15-09: Add to draft waits on the rule's field validator (busy while it runs, kit/Act), the plan check of its gate block, which answers no refusal here
const fine = () => vi.spyOn(api, 'blockPlan').mockResolvedValue({ refusals: [] } as never);
const saveWhenChecked = async (card: HTMLElement) => { const b = () => card.querySelector<HTMLButtonElement>('[data-gr-save]')!; await vi.waitFor(() => expect(b().disabled || b().getAttribute('aria-disabled') === 'true' || b().getAttribute('aria-busy') === 'true').toBe(false), { timeout: 3000 }); b().click(); await settle(); };

describe('a gate on a step', () => {
  it('opens Edit gate prefilled with its rule and puts the edit in the draft', async () => {
    const plan = fine();
    const card = await open('readiness');
    expect(card.querySelector('[data-geff="readiness"]')?.textContent).toBe('score 80');
    const edit = card.querySelector<HTMLButtonElement>('[data-gedit]')!;
    expect(edit.textContent).toBe('Edit gate');
    edit.click(); await settle();
    expect(card.querySelector<HTMLInputElement>('[data-grmin="g"]')!.value).toBe('80');
    await saveWhenChecked(card);
    expect(draft().pol).toEqual({ readiness: { type: 'readiness', minScore: 80 } });
    // only verdict reads planned: the gate block as typed (the rule's field validator) and the platform map draft (the
    // step's refusals, R15-forms), never a publish
    expect(plan.mock.calls.map(([c]) => (c as { kind: string }).kind)).toEqual(expect.arrayContaining(['policy']));
    expect(plan.mock.calls.every(([c]) => ['policy', 'ladder'].includes((c as { kind: string }).kind))).toBe(true);
  });

  it('takes the gate off the step in the shared draft, published only by the unsaved changes bar (#600 M15l)', async () => {
    const plan = vi.spyOn(api, 'blockPlan');
    const publish = vi.spyOn(api, 'blockPublish');
    const card = await open('readiness', ENVB);
    await vi.waitFor(() => expect(card.querySelector('[data-gremove]')).not.toBeNull());
    card.querySelector<HTMLButtonElement>('[data-gremove]')!.click();
    await settle();
    expect(draft().ladders[0].drop).toEqual({ 'dev>prod': ['readiness'] });
    expect(plan).not.toHaveBeenCalled(); expect(publish).not.toHaveBeenCalled();
    expect(document.querySelector('[data-bk-bar]')?.textContent).toContain('Unsaved changes');
  });

  it('opens Edit gate for every gate a block sets, with the block\'s own rule (#600 M15l)', async () => {
    const W = { ...ENV, ladders: [{ ...ENV.ladders[0], segments: [{ ...ENV.ladders[0].segments[0], gates: [{ type: 'window', rule: 'Set by the gate block office-hours', state: 'clear', stages: 0, block: 'office-hours', group: 'platform' }] }] }] };
    fine();
    const card = await open('window', W, [{ kind: 'policy', name: 'office-hours', values: { type: 'window', timezone: 'UTC', days: ['sat', 'sun'], hours: '09:00-17:00' } }]);
    await vi.waitFor(() => expect(card.querySelector('[data-gedit]')).not.toBeNull());
    card.querySelector<HTMLButtonElement>('[data-gedit]')!.click(); await settle();
    expect([...card.querySelectorAll<HTMLInputElement>('[data-grule="window"] input[type=checkbox]')].filter((c) => c.checked).length).toBe(2);
    await saveWhenChecked(card);
    expect(draft().pol['office-hours']).toMatchObject({ type: 'window', days: ['sat', 'sun'], hours: '09:00-17:00' });
  });

  it('says where a gate no block sets is changed, with no Edit or Remove', async () => {
    const card = await open('check');
    expect(card.querySelector('[data-gedit]')).toBeNull();
    expect(card.querySelector('[data-del]')).toBeNull();
    expect(card.textContent).toContain('no gate block sets it');
  });

  it('sends the vulnerability gate to the threshold every Stage may only tighten, in Settings (#600 M15p)', async () => {
    const env = structuredClone(ENV);
    env.ladders[0].segments[0].gates.push({ type: 'vuln', rule: 'Refuses a finding at or above high; scans no older than 168h', state: 'clear', stages: 1, group: 'services' });
    const card = await open('vuln', env);
    expect(card.querySelector('[data-gvset]')?.getAttribute('href')).toBe('#/settings?q=vulnerabilities');
    expect(SETI.map((i) => i.key)).toEqual(expect.arrayContaining(['vulnerabilities.severityThreshold', 'vulnerabilities.scanMaxAge']));
    expect(card.querySelector('[data-gedit]')).toBeNull();
    expect(card.textContent).toContain("may only tighten the installation's threshold and scan age");
  });

  it('sets a waves or error budget gate only the Stages set on the platform map, in place (#600 M15p)', async () => {
    const env = structuredClone(ENV);
    env.ladders[0].segments[0].gates.push({ type: 'budget', rule: 'At least 25% of the error budget remains', threshold: { budgetMin: 25 }, state: 'clear', stages: 1, group: 'services', blockKind: 'progressive' } as never);
    fine();
    const card = await open('budget', env);
    card.querySelector<HTMLButtonElement>('[data-glift]')!.click(); await settle();
    await saveWhenChecked(card);
    expect(draft().ladders[0].gates).toEqual({ 'dev>prod': ['progressive-into-prod'] });
    expect(draft().pol['progressive-into-prod']).toEqual({ type: 'progressive', waves: 1, budget: 25 });
    expect(gateLift({ type: 'waves', blockKind: 'progressive', threshold: { waves: 4 } }, 'prod')).toEqual({ name: 'progressive-into-prod', rule: { t: 'progressive', waves: '25,50,75,100', wait: '', budget: null } });
    expect(gateLift({ type: 'waves', blockKind: 'progressive', block: 'mine' }, 'prod')).toBeNull();
    // a budget the server does not serve starts empty, never a made-up 20%
    expect(gateLift({ type: 'budget', blockKind: 'progressive' }, 'prod')?.rule.budget).toBeNull();
  });

  it('adds an approval check from a team picked from the real teams, and names the kinds the step cannot take', async () => {
    // the platform map plan serves where each kind on each step stands (stepGates): the approval this draft adds is added
    vi.spyOn(api, 'blockPlan').mockImplementation(async (b) => ({ refusals: [], stepGates: JSON.stringify(b).includes('approval-into-prod') ? [{ ladder: 'web', step: 'dev>prod', kind: 'person', state: 'added' }] : [] }) as never);
    const card = await open('');
    expect([...card.querySelectorAll('[data-gwhy]')].map((x) => x.getAttribute('data-gwhy'))).toEqual(['vulnerability', 'check']);
    expect(card.querySelector('[data-gwhy="check"]')?.textContent).toContain('Every promotion runs it already');
    // R10-36: a kind the step cannot take reads its reason in the option once, with no stray full stop inside the brackets
    expect(card.querySelector<HTMLOptionElement>('[data-gsel="web|dev>prod"] option[value="check"]')?.textContent).toBe('Contract check (every promotion runs it already)');
    const sel = card.querySelector<HTMLSelectElement>('[data-gsel="web|dev>prod"]')!;
    expect(sel.querySelector<HTMLOptionElement>('option[value="readiness"]')!.disabled).toBe(false);
    sel.value = 'approval'; sel.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    card.querySelector<HTMLButtonElement>('[data-gadd="web|dev>prod"]')!.click(); await settle();
    const pick = card.querySelector<HTMLSelectElement>('[data-appr-pick]')!;
    await vi.waitFor(() => expect(pick.querySelector('option[value="platform"]')).not.toBeNull());
    pick.value = 'platform'; pick.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    await saveWhenChecked(card);
    expect(draft().pol['approval-into-prod']).toEqual({ type: 'approval', approvers: ['team:platform'], count: 1 });
    expect(draft().ladders[0].gates).toEqual({ 'dev>prod': ['approval-into-prod'] });
    // round 3 W04 (RC05): the kind now on the step keeps Add a gate off, its reason beside it, and no second form opens
    const add = () => card.querySelector<HTMLButtonElement>('[data-gadd="web|dev>prod"]')!;
    expect(add().disabled).toBe(true);
    expect(document.getElementById(add().getAttribute('aria-describedby')!)!.textContent).toBe('Pick a kind first.');
    const sel2 = card.querySelector<HTMLSelectElement>('[data-gsel="web|dev>prod"]')!;
    sel2.value = 'approval'; sel2.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    await vi.waitFor(() => expect(add().disabled).toBe(true)); // once the plan of the draft serves where approval stands
    expect(document.getElementById(add().getAttribute('aria-describedby')!)!.textContent).toContain('Already in your draft');
    expect(card.querySelectorAll('[data-gr-ed]').length).toBe(0);
  });
});

// #600 M15l: a change held at the vulnerability gate links each advisory its refusal names to that advisory's exceptions
describe('the vulnerability gate verdicts', () => {
  it('link each advisory a refusal names to its exception drawer', async () => {
    const { default: GateDialog } = await import('./GateDialog.svelte');
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(ENV as never);
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
    const r = { id: 'prod', name: 'prod', source: '', prov: 'declared', ups: [], envs: [], ladders: [] };
    const tok = { id: 't', svc: 'pay', ver: '1.0.0', st: 'held', why: '1 vulnerability at or above high: CVE-2026-48213', k: 0, at: 'c', from: null, lad: '', pi: 0, you: false, key: 'held:pay', href: '' };
    const X = { rungs: [r], ladders: [], toks: [tok], flat: false };
    apps.push(mount(GateDialog, { target: document.body, props: { X: X as never, g: { type: 'vuln', label: 'vulnerabilities', state: 'holding', rule: ruleWords('No open vulnerability at or above high in a signed scan no older than 168h'), threshold: { severity: 'high', maxScanAge: '168h' }, stages: 1 }, r: r as never } }));
    await settle();
    const a = document.querySelector<HTMLAnchorElement>('[data-gexc="CVE-2026-48213"]')!;
    expect(a.getAttribute('href')).toBe('#/vulnerabilities/CVE-2026-48213?do=exception');
    expect(a.textContent).toBe('CVE-2026-48213: add an exception');
  });
});

// U33 (RC29): a gate has one name on every page that adds, edits or counts one; its object is never a platform check, a
// release check or a check to add
import fs from 'fs';
import path from 'path';
describe('one name for a gate', () => {
  it('no page that builds the path calls the object a check', () => {
    const app = path.join(__dirname, '..', '..');
    const files = fs.readdirSync(app, { recursive: true }).map(String).filter((f) => f.endsWith('.svelte'));
    const hits = files.flatMap((f) => fs.readFileSync(path.join(app, f), 'utf8').split('\n').filter((l) => !/^\s*(\/\/|<!--)/.test(l) && /platform checks?\b|Add a check\b|\brelease checks?\b/.test(l)).map((l) => `${f}: ${l.trim().slice(0, 60)}`));
    expect(hits).toEqual([]);
  }, 30_000);
});
