// The product DRY audit, delivery group (#600 M15l, P1-P19): one surface per object, one flow per action, one term per
// concept. Each case fails on the tree before the fix.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { mount, unmount, flushSync, tick } from 'svelte';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import EnvPanel from './EnvPanel.svelte';
import MapReview from '../arrives/MapReview.svelte';
import { session } from '../../../lib/session.svelte.ts';
import { ladderHref, targetWhy } from './delivery.ts';
import { envHref } from '../../kit/kit.ts';
import { gateName, GATE_WORDS, MAP_WORDS, NEW_LADDER } from '../../kit/vocab.ts';
import { PAL_ACTIONS } from '../../palette.ts';
import { gateLabel } from '../../data/api/delivery.ts';
import * as drafts from '../../data/draftStore.ts';
import {
  mapOf, edFrom, edGraph, edDiff, mapDoc, edPlace, edUnplace, edPlacements, edLimit, edMaxLifetime, edAddEnvFrom, edDropGate,
  gateEdit, cfGoalHref, CF_GOALS, type PlatformMap,
} from '../../data/api/arrives.ts';

const APP = join(__dirname, '../..');
const src = (f: string) => readFileSync(join(APP, f), 'utf8');
const meta = { asOf: '2026-12-10T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'dev', to: 'prod', gates: [{ type: 'readiness', rule: 'Declared readiness at least 80', state: 'clear', stages: 1 }] }] }] };
// the published platform map with what the read alone does not carry: limits, interfaces and the cap on temporary environments
const DOC = { maxLifetime: '14d', environments: [{ name: 'dev' }, { name: 'prod', upstreams: ['dev'], interfaces: { postgresql: 'pg' }, limits: { defaultDeny: true, nodeSelector: { pool: 'a' }, resourceQuota: { hard: { 'requests.cpu': '8' } } } }], ladders: [] };
const map = (): NonNullable<PlatformMap> => ({ ...mapOf(ENV as never), doc: DOC });

describe('one flow for every edit of the platform map (P1, P2, P3, P9)', () => {
  it('P1: a placement added or removed is a draft edit planned with the ladders, never a publish of its own', () => {
    const m = map(); const d = edFrom(m);
    expect(edPlace(d, 'prod', 'eu-1', [])).toBeNull();
    expect(edPlace(d, 'prod', 'eu-1', [])?.[0]).toBe('AlreadyExists');
    expect(edUnplace(d, 'prod', 'prod-eu-2')).toBeNull();
    expect(edPlacements(d, () => [])).toEqual([{ kind: 'placement', name: 'prod-eu-1', values: { environment: 'prod', target: { cluster: 'eu-1', namespace: 'prod' } } }]);
    expect(edDiff(m, d)).toEqual(expect.arrayContaining(['Place prod on cluster eu-1, namespace prod', 'Remove placement prod-eu-2']));
    // a placement the draft removed comes back with Keep it; one it added leaves the draft
    expect(edPlace(d, 'prod', 'eu-2', [], { name: 'prod-eu-2' })).toBeNull(); expect(d.envs[1].unplace).toEqual([]);
    expect(edUnplace(d, 'prod', 'prod-eu-1')).toBeNull(); expect(d.envs[1].place).toEqual([]);
    const panel = src('views/delivery/EnvPanel.svelte');
    expect(panel).not.toMatch(/api\.block(Plan|Publish)\(/);
    // the one DelMenu here plans a temporary environment's edit of its service contract (#600 M15p), never a platform map edit
    expect(panel.replace('{#if !t.expired}<DelMenu sm items={[ex]} owner={t.team} />{/if}<DelMenu sm items={[dl]} owner={t.team} />', '')).not.toContain('<DelMenu');
  });

  it('P2: Build publishes nothing of its own; the one Review and publish carries the one Publish the platform map', () => {
    for (const f of ['views/arrives/ViewBuild.svelte', 'views/arrives/BuildPath.svelte']) { const b = src(f); expect(b, f).not.toMatch(/flow\.publish\(|Publish the map|data-cvpublish/); expect(b, f).toContain('<MapReview'); }
    expect(src('views/arrives/MapReview.svelte')).not.toContain('Publish the ladders');
    expect(MAP_WORDS.publish).toBe('Publish the platform map');
  });

  it('P3, P4: the create-an-environment form writes one entry of the shared draft, its limits kept and published as written', () => {
    const m = map(); const d = edFrom(m);
    expect(edAddEnvFrom(d, { name: 'staging', limits: { defaultDeny: false }, joins: { web: 'dev' }, cluster: 'eu-1', ns: 'staging' })).toBeNull();
    const e = d.envs.find((x) => x.name === 'staging')!;
    expect(d.ladders[0].path).toEqual(['dev', e.id, 'prod']);
    expect(edPlacements(d, () => [])).toEqual([{ kind: 'placement', name: 'staging', values: { environment: 'staging', target: { cluster: 'eu-1', namespace: 'staging' } } }]);
    const doc = mapDoc(edGraph(m, d), d) as { environments: Record<string, unknown>[]; maxLifetime?: string };
    expect(doc.environments.find((x) => x.name === 'staging')).toEqual({ name: 'staging', limits: { defaultDeny: false } });
    expect(edAddEnvFrom(d, { name: 'staging', joins: {} })?.[0]).toBe('NameTaken');
    expect(src('views/arrives/CfOther.svelte')).not.toMatch(/kind: 'ladder'|kind: 'placement'|edAddEnvFrom/);
  });

  it('P4: publishing any change keeps what the draft does not touch, and the panel edits the limits in the draft', () => {
    const m = map(); const d = edFrom(m);
    // before: every publish dropped the published limits, interfaces and maxLifetime
    const doc = mapDoc(edGraph(m, d), d) as { environments: Record<string, unknown>[]; maxLifetime?: string };
    expect(doc.maxLifetime).toBe('14d');
    expect(doc.environments[1]).toMatchObject({ name: 'prod', interfaces: { postgresql: 'pg' }, limits: { defaultDeny: true, nodeSelector: { pool: 'a' } } });
    expect(edLimit(d, 'prod', 'cpu', 'lots')?.[0]).toBe('ParameterOutOfRange');
    expect(edLimit(d, 'prod', 'cpu', '16')).toBeNull();
    expect(edLimit(d, 'prod', 'deny', false)).toBeNull();
    const after = (mapDoc(edGraph(m, d), d) as { environments: { limits: Record<string, unknown> }[] }).environments[1].limits;
    expect(after).toEqual({ defaultDeny: false, nodeSelector: { pool: 'a' }, resourceQuota: { hard: { 'requests.cpu': '16' } } });
    expect(edDiff(m, d).some((l) => l.startsWith('Limits of prod: 16 CPU'))).toBe(true);
  });

  it('P9: removing an offering from an environment edits the draft, as adding one does', () => {
    const build = src('views/arrives/BuildPath.svelte');
    expect(build).not.toMatch(/dm\?\.open\(|planOf\(/);
    expect(build).toContain('setAvail(r, n2, false)');
  });
});

describe('gates: one step view, every gate editable, one name per type (P5, P6, P7, P12, P18, P19)', () => {
  it('P5, P12: a gate goes on and off a step only in the gate panel, into the shared draft', () => {
    const m = map(); const d = edFrom(m);
    d.ladders[0].gates = { 'dev>prod': ['office-hours'] };
    expect(edGraph({ ...m, blocks: { 'office-hours': 'window' } }, d).ladders[0].gates['dev>prod'].map((g) => [g.type, g.block])).toEqual([['readiness', undefined], ['window', 'office-hours']]);
    expect((mapDoc(edGraph({ ...m, blocks: { 'office-hours': 'window' } }, d), d).ladders as { gates: Record<string, string[]> }[])[0].gates['dev>prod']).toContain('office-hours');
    expect(edDropGate(d, 'web', 'dev>prod', 'window', 'office-hours')).toBeNull();
    expect(edDiff(m, d)).toEqual([]);
    for (const f of ['views/arrives/BuildPath.svelte', 'views/delivery/LadderPanel.svelte', 'views/delivery/EnvPanel.svelte', 'views/delivery/EnvCreate.svelte']) expect(src(f), f).not.toMatch(/\bed(AddGate|DropGate)\(|gateRemoval/);
    expect(src('views/delivery/GateDialog.svelte')).not.toMatch(/api\.block(Plan|Publish)|gateRemoval/);
    expect(src('data/api/settings.ts')).not.toContain("href: '#/build', link: 'The gates on the Build map'");
  });

  it('P6: every gate type the form creates opens in Edit gate with the block\'s own rule', () => {
    expect(gateEdit({ type: 'window', rule: 'Set by the gate block w', block: 'w' }, { type: 'window', timezone: 'UTC', days: ['sat'], hours: '09:00-17:00' })?.rule).toEqual({ t: 'window', days: ['sat'], hours: '09:00-17:00' });
    expect(gateEdit({ type: 'policy', rule: '', block: 'pci' }, { type: 'policy', bundle: 'oci://r/p@sha256:' + 'a'.repeat(64) })?.rule).toEqual({ t: 'policy', bundle: 'oci://r/p@sha256:' + 'a'.repeat(64) });
    expect(gateEdit({ type: 'external', rule: '', block: 'scan' }, { type: 'external', provider: 'security-scan' })?.rule).toEqual({ t: 'external', prov: 'security-scan' });
    expect(gateEdit({ type: 'runtime', rule: '', block: 'rt' }, { type: 'runtime' })?.rule).toEqual({ t: 'runtime' });
    // an approval keeps its approvers, never resets them
    expect(gateEdit({ type: 'person', rule: '', block: 'two' }, { type: 'approval', approvers: ['team:sre', 'role:lead'], count: 2 })?.rule).toEqual({ t: 'approval', n: 2, who: 'team:sre, role:lead' });
    expect(gateEdit({ type: 'waves', rule: '', block: 'rollout' }, { type: 'progressive', waves: 3, sizes: ['10%', '50%'], wait: '5m', budget: 20 })?.rule).toEqual({ t: 'progressive', waves: '10,50,100', wait: '5m', budget: 20 });
    // a vulnerability gate is each Stage's: the step offers it disabled with the reason
    expect(src('data/api/build.ts')).toContain("kind: 'vulnerability', type: 'vuln'");
    expect(src('views/delivery/GateDialog.svelte')).not.toContain('Edit threshold');
  });

  it('P7, P19: one name per gate type on every surface, and one name for the document and its publish', () => {
    expect(gateName('waves')).toBe('Progressive rollout');
    expect(gateName('progressive')).toBe(gateName('waves'));
    expect(gateName('budget')).toBe(gateName('waves'));
    expect(gateName('approval')).toBe(gateName('person'));
    expect(gateLabel('person', 'one approver')).toBe(GATE_WORDS.person.short);
    expect(src('views/arrives/BuildPath.svelte')).not.toMatch(/Who approves what|'Production gate'|GATE_N/);
    expect(src('views/delivery/GateRule.svelte')).not.toMatch(/\['progressive', 'Progressive'\]/);
    expect(src('views/delivery/ViewStage.svelte')).not.toContain('>Error budget: {S.budget}');
    expect(src('views/delivery/EnvPanel.svelte')).toContain('{MAP_WORDS.retire}');
    expect(MAP_WORDS.retire).toBe('Take off every ladder');
  });

});

describe('every action where users look for it (P8, P11, P13, P14, P15, P16, P17)', () => {
  it('P8: temporary environments have one surface, and the create form writes no lifetime it cannot keep', () => {
    const m = map(); const d = edFrom(m);
    expect(edMaxLifetime(d, '3 weeks')?.[0]).toBe('ParameterOutOfRange');
    expect(edMaxLifetime(d, '7d')).toBeNull();
    expect((mapDoc(edGraph(m, d), d) as { maxLifetime?: string }).maxLifetime).toBe('7d');
    expect(edDiff(m, d)).toContain('Temporary environments run at most 7d');
    expect(src('views/delivery/EnvCreate.svelte')).not.toMatch(/data-cff="temp"|d\.temp/);
    expect(src('views/arrives/BuildAdvanced.svelte')).toContain("h: '#/build/path?focus=env:temporary'");
  });

  it('P11: an environment has one address, linked from every mention and the palette', () => {
    expect(envHref('prod')).toBe('#/delivery?focus=env%3Aprod');
    expect(src('views/home/MapList.svelte')).toContain('href={envHref(nm(g))}');
    expect(src('views/entity/ViewCluster.svelte')).toContain('href={envHref(e)}');
    expect(src('views/ops/SrcHub.svelte')).toContain('href={envHref(e.name!)}');
    expect(PAL_ACTIONS.map((a) => a.h)).toEqual(expect.arrayContaining(['#/build/path?focus=new:env', NEW_LADDER]));
  });

  it('P13: one New ladder action, on Path to production, the Create menu and the palette', () => {
    expect(CF_GOALS.some(([g]) => g === 'ladder')).toBe(true);
    expect(cfGoalHref('ladder')).toBe(NEW_LADDER);
    expect(NEW_LADDER).toBe('#/build/path?new=ladder');
    expect(src('views/arrives/BuildPath.svelte')).toContain("if (n === 'ladder') untrack(newLadder)");
  });

  // R4-33 (RC37): the cluster page is the member lifecycle's one home; the Data sources zoom links to it
  it('P10: one member lifecycle, on the cluster page; the Data sources zoom links there with no actions of its own', () => {
    expect(src('views/entity/ViewCluster.svelte')).toContain('<MemberActs');
    expect(src('views/ops/SrcHub.svelte')).not.toContain('<MemberActs');
    expect(src('views/ops/SrcHub.svelte')).toContain('data-cluster-home');
    for (const f of ['views/entity/ViewCluster.svelte', 'views/ops/SrcHub.svelte']) expect(src(f), f).not.toMatch(/approveCommand|removeCommand|fleetClusterApprove|memberDel\(/);
    expect(src('views/ops/ViewAddCluster.svelte')).not.toMatch(/memberDel\(|approve: name/);
    const acts = src('views/ops/MemberActs.svelte');
    expect(acts).toMatch(/send\('fleetClusterApprove', /); expect(acts).toContain('approveCommand('); expect(acts).toContain('memberDel(');
  });

  it('P14: Follows the ladder opens that ladder', () => {
    expect(ladderHref('web')).toBe('#/delivery?focus=ladder%3Aweb');
  });

  it('P15: no link leads to a Stages list that does not exist', () => {
    for (const f of ['views/delivery/ViewStage.svelte', 'views/arrives/ViewBuild.svelte', 'views/arrives/BuildPath.svelte']) expect(src(f), f).not.toContain("'#/delivery/stages'");
  });

  it('P17: the Why dialog leads to where an inferred placement is confirmed, never to an address that ignores it', () => {
    const w = targetWhy({ name: 't', st: 'current', why: '', group: 'cluster c', place: { source: 'inferred-from', provenance: 'inferred', evidence: '', confirmedBy: '' } } as never);
    expect(w?.by).toContain('Confirm placement decision');
    expect(w?.by).not.toContain('on the cluster');
    expect(src('views/delivery/EnvChip.svelte')).not.toContain('focus=targets');
  });
});

describe('the environment panel (P1, P4, P16)', () => {
  const apps: ReturnType<typeof mount>[] = [];
  afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear()); forget(); vi.restoreAllMocks(); });
  const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };

  it('adds a placement and edits a limit in the draft, and borrows no service for Operations', async () => {
    vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [{ name: 'eu-1', uid: 'u1', state: 'approved' }], ...meta } as never);
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
    const plan = vi.spyOn(api, 'blockPlan'); const publish = vi.spyOn(api, 'blockPublish');
    const m = map();
    const X = { rungs: m.rungs, ladders: m.ladders, flat: false, toks: [] };
    const host = document.createElement('div'); document.body.append(host);
    apps.push(mount(EnvPanel, { target: host, props: { id: 'prod', X: X as never, map: m, first: 'definition' } }));
    await settle();
    expect(host.querySelector('.ops')).toBeNull();
    expect(src('views/delivery/EnvPanel.svelte')).not.toContain('OpsGroup');
    expect(host.querySelector('.envp-lim summary')?.textContent).toContain('8 CPU');
    host.querySelector<HTMLButtonElement>('[data-plc-add="prod"]')!.click(); flushSync();
    const lim = host.querySelector<HTMLInputElement>('[data-env-lim="prod|pods"]')!;
    lim.value = '50'; lim.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    const d = drafts.read<ReturnType<typeof JSON.parse>>('platform-map', 'platform')!.value;
    expect(d.envs.find((e: { id: string }) => e.id === 'prod')).toMatchObject({ place: [{ name: 'prod-hub', cluster: 'hub', ns: 'prod' }], doc: { limits: { resourceQuota: { hard: { 'requests.cpu': '8', pods: '50' } } } } });
    expect(plan).not.toHaveBeenCalled(); expect(publish).not.toHaveBeenCalled();
    expect(host.querySelector('[data-env-review]')).toBeNull();
  });
});

describe('the unsaved changes bar for who may not publish the platform map (M16 phase 9)', () => {
  const apps: ReturnType<typeof mount>[] = [];
  afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear()); forget(); vi.restoreAllMocks(); session.data = null; });
  const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
  const draft = () => { const m = map(); const d = edFrom(m); expect(edMaxLifetime(d, '7d')).toBeNull(); return { m, d }; };

  it('a person without the right asks for the draft, which waits in the platform team\'s Review, and never publishes', async () => {
    // the owner of a kind is the server's (the session's kindOwners, as pkg/dashboard TestSessionKindOwners writes them)
    const { kindOwners } = JSON.parse(readFileSync(join(__dirname, '../../../../../testdata/kind-owners.json'), 'utf8'));
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'], kindOwners } as never;
    vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
    const ask = vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({} as never); const publish = vi.spyOn(api, 'blockPublish');
    const { m, d } = draft();
    const host = document.createElement('div'); document.body.append(host);
    apps.push(mount(MapReview, { target: host, props: { map: m, draft: d, onedit: () => {}, code: null } }));
    await settle();
    // R5-04 (RC50): the ask opens the one Review and publish, whose verb sends the planned change to team platform
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'ladder', name: 'platform-map', declarations: 'x: 1', intentDigest: 'sha256:m', refusals: [] } as never);
    vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ kind: 'ladder', name: 'platform-map', declarations: 'x: 1', intentDigest: 'sha256:m', refusals: [] } as never);
    host.querySelector<HTMLButtonElement>('[data-cf-review]')!.click();
    await settle();
    const send = document.querySelector<HTMLButtonElement>('[data-cf-drawer] [data-cf-publish]')!;
    expect(send.textContent).toMatch(/^Send to team platform for review/);
    send.click();
    await settle(); await settle();
    await vi.waitFor(() => expect(host.querySelector('[data-bk-asked]')?.textContent).toBe("Proposed. It waits in team platform's Review."));
    expect(ask).toHaveBeenCalled(); expect(ask.mock.calls.some(([c]) => c.kind === 'ladder' && c.name === 'platform-map')).toBe(true);
    expect(publish).not.toHaveBeenCalled();
  });

  it('an agent reads that agents propose, with no ask and no publish', async () => {
    session.data = { self: { agent: true, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:pay-agent', groups: ['team-platform'] } as never;
    vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
    const { m, d } = draft();
    const host = document.createElement('div'); document.body.append(host);
    apps.push(mount(MapReview, { target: host, props: { map: m, draft: d, onedit: () => {}, code: null } }));
    await settle();
    expect(host.querySelector('[data-ask], [data-cf-publish]')).toBeNull();
    expect(host.textContent).toContain('Agents propose');
  });
});
