// R15-09 (RC05): the client field validator and the server's plan check give the same verdict and reason for the same
// invalid input. testdata/fieldcheck-cases.json is what the plan check answers each input (Go regenerates and checks it:
// internal/app TestFieldCheckCasesAreThePlanCheck). Each form, given that answer, shows exactly that reason at the field,
// marks the field invalid and keeps its confirm off; given no refusal for the same input it shows none, so no form keeps
// a verdict of its own.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { api } from '../../lib/api.ts';
import { forget } from '../data/core.ts';
import { ui } from '../ui.svelte.ts';
import { session } from '../../lib/session.svelte.ts';
import { resetPending } from '../data/write.ts';
import { testOwners } from '../../test-may.ts';
import GateRule from '../views/delivery/GateRule.svelte';
import Frame from '../Frame.svelte';
import OpsGroup from '../views/entity/OpsGroup.svelte';
import type { EditRule } from '../data/api/arrives.ts';
import PublicAddress from '../views/arrives/PublicAddress.svelte';
import { planBlock } from '../data/builder/reads.ts';
import { createBlockFlow } from '../data/blockFlow.svelte.ts';
import { ApiError } from '../../lib/api.ts';
import ViewConnect from '../views/ops/ViewConnect.svelte';
import { route, type Route } from '../router.ts';
import { SRC_DOC, srcField } from '../views/ops/ops.ts';
import ViewAddCluster from '../views/ops/ViewAddCluster.svelte';
import ActionConfirm from './ActionConfirm.svelte';
import VexForm from '../views/arrives/VexForm.svelte';
import CfOther from '../views/arrives/CfOther.svelte';
import EnvCreate from '../views/delivery/EnvCreate.svelte';
import IfaceFields from '../views/arrives/IfaceFields.svelte';
import ExceptionForm from '../views/arrives/ExceptionForm.svelte';

type Case = { name: string; form: string; input: Record<string, unknown>; code: string; path: string; message: string };
const CASES = JSON.parse(readFileSync(join(__dirname, 'testdata', 'fieldcheck-cases.json'), 'utf8')) as Case[];
Object.assign(testOwners, { payments: ['payments'] });

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; session.caller = null; document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); vi.useRealTimers(); resetPending(); });
const settle = async () => { for (let i = 0; i < 12; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const checked = async () => { await new Promise((r) => setTimeout(r, 300)); await settle(); };

// what the form shows about the field the case names: its error text, its invalid mark and whether its confirm is off
type Seen = { said: string; invalid: boolean; confirmOff: boolean };

async function gate(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
  const g = document.createElement('div'); document.body.append(g);
  const r: EditRule = { t: 'external', prov: String(c.input.prov ?? '') };
  apps.push(mount(GateRule, { target: g, props: { r, id: 'x' } }));
  await checked();
  const field = g.querySelector<HTMLInputElement>('[data-grule=external] input')!;
  // the Add to draft beside the rule reads the rule's one result (GateDialog): the form says it through use:form
  return { said: [...g.querySelectorAll('[role=alert], [role=status], .ferr')].map((e) => e.textContent?.trim()).filter(Boolean).join(' | '), invalid: field.getAttribute('aria-invalid') === 'true', confirmOff: g.querySelector('[data-grule]')?.getAttribute('data-form') === 'refused' };
}

async function scale(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'deliveryOperation').mockResolvedValue({} as never);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [{ namespace: 'payments', stage: 'payments-prod', environment: 'prod', service: 'payments', frozen: false, paused: false }] } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentTiers: { prod: 'prod' }, environments: [{ service: 'payments', namespace: 'payments', environment: 'prod', stage: 'payments-prod', offers: [] }] } as never);
  vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', workload: 'Deployment payments', replicas: 3, quota: 'pods', pods: 40, podsUsed: 33, max: (c.input.max as number | null) ?? 1000, snapshots: [] } as never);
  vi.spyOn(api, 'deliveryPlan').mockResolvedValue((answer ? { predicted: 'Rejected', conflicts: [`${answer.code}: ${answer.message}`] } : { predicted: 'Admitted', intentDigest: 'sha256:1', verdicts: [] }) as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(OpsGroup, { target: g, props: { svc: 'payments' } }));
  await settle();
  g.querySelector<HTMLButtonElement>('[data-op^="scale-override|"]')!.click();
  await settle();
  const dlg = document.querySelector('[role=dialog]')!;
  const reason = dlg.querySelector<HTMLInputElement>('[data-opf=reason]');
  if (reason) { reason.value = 'the sale tonight'; reason.dispatchEvent(new Event('input', { bubbles: true })); }
  const field = dlg.querySelector<HTMLInputElement>('input[data-opf=replicas]')!;
  field.value = String(c.input.replicas); field.dispatchEvent(new Event('input', { bubbles: true }));
  await checked();
  const send = dlg.querySelector<HTMLButtonElement>('.actions .btn.primary');
  return { said: [...dlg.querySelectorAll('.ferr, [role=alert]')].map((e) => e.textContent?.trim()).filter(Boolean).join(' | '), invalid: field.getAttribute('aria-invalid') === 'true', confirmOff: !!send && (send.disabled || send.getAttribute('aria-disabled') === 'true') };
}

// R15-hosts: the builder's public address (PublicAddress) checks the service's change with the server's plan as it is typed;
// its confirm is the builder's publish, whose flow plans the same change (createBlockFlow), so it waits on the same refusal
async function publicAddress(c: Case, answer: Case | null): Promise<Seen> {
  const refused = () => Object.assign(new ApiError(422, answer!.message, answer!.code), { path: answer!.path });
  vi.spyOn(api, 'blockPlan').mockImplementation(async () => { if (answer) throw refused(); return { intentDigest: 'sha256:1', refusals: [] } as never; });
  const change = { kind: 'service', name: 'web', origin: 'canvas', edit: { set_environment_values: [{ environment: 'staging', configuration: 'route', values: { host: c.input.host } }] } } as never;
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(PublicAddress, { target: g, props: { lines: [{ env: 'staging', host: String(c.input.host) }], gw: 'edge', onset: () => {}, check: () => () => planBlock(change).then((p) => p.refusals ?? []) } }));
  await checked();
  const flow = createBlockFlow(() => [change]);
  await flow.preview();
  const field = g.querySelector<HTMLInputElement>('[data-cb-addr] input')!;
  return { said: [...g.querySelectorAll('[role=alert], .ferr')].map((e) => e.textContent?.trim()).filter(Boolean).join(' | '), invalid: field.getAttribute('aria-invalid') === 'true', confirmOff: !flow.ready };
}

// a field is left, as a person moving on leaves it: a missing value is said once the field was left
const leave = (el: Element | null) => el?.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));

async function connect(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  const { kind, ...q } = c.input as Record<string, string>;
  const r = route(`#/sources/connect?${new URLSearchParams({ kind, step: '2', ...q })}`);
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await checked();
  const f = srcField(SRC_DOC[kind], c.path), field = g.querySelector(`[data-f="${f}"]`)!;
  leave(field); await settle();
  const err = f === 'name' ? g.querySelector('#src-name-e') : f === 'ep' ? g.querySelector('#src-ep-e') : field.closest('label')?.querySelector('.ferr');
  return { said: err && !err.hasAttribute('hidden') ? err.textContent!.trim() : '', invalid: field.getAttribute('aria-invalid') === 'true', confirmOff: g.querySelector('[data-next]')?.getAttribute('aria-disabled') === 'true' };
}

// the server's field rules as POST /api/field-check answers the case's value (or holds it)
const ruled = (answer: Case | null) => vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
const typeIn = (el: HTMLInputElement | HTMLTextAreaElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); };
const host = () => { const g = document.createElement('div'); document.body.append(g); return g; };
const shownText = (e: Element | null | undefined) => (e && !e.hasAttribute('hidden') ? e.textContent!.trim() : '');

async function addcluster(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  const r = route('#/sources/add-cluster'); if (r.kind !== 'area') throw new Error('no area');
  const g = host();
  apps.push(mount(ViewAddCluster, { target: g, props: { src: { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'hub' }, clusters: [], candidates: [], repository: 'reg.example/pacto-targets' }, caps: null } as never, install: { argocd: null, flux: null }, route: r.route as Route } }));
  const f = g.querySelector<HTMLInputElement>('[data-f="nm"]')!;
  typeIn(f, String(c.input.name)); await checked();
  return { said: shownText(g.querySelector('#cl-e')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: !g.querySelector('[data-copy-install]') };
}

async function reject(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  ui.dialog = { kind: 'x' } as never;
  const g = host();
  apps.push(mount(ActionConfirm, { target: g, props: { id: 'hold:payments/op-1', action: 'local', plan: { title: 'Reject: pw', plan: ['holds prod'], checks: [] } as never } }));
  const f = g.querySelector<HTMLTextAreaElement>('[data-reject-note]')!;
  typeIn(f, String(c.input.reason)); f.dispatchEvent(new FocusEvent('blur')); await checked();
  // the empty reason is said by the Reject's reason beside it, a typed one at the field
  const said = shownText(g.querySelector('#rej-e')) || (g.querySelector<HTMLButtonElement>('[data-confirm]')!.disabled ? g.querySelector('[data-act-why]')?.textContent?.trim() ?? '' : '');
  return { said, invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: g.querySelector<HTMLButtonElement>('[data-confirm]')!.disabled };
}

async function vex(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  const g = host();
  apps.push(mount(VexForm, { target: g, props: { id: 'CVE-1', items: [{ service: 'pay', serviceKey: 'pay', revision: { key: 'pay@1.0.0', version: '1.0.0' }, targets: [] }] } as never }));
  await settle();
  const f = g.querySelector<HTMLTextAreaElement>('[data-vexwhy]')!;
  typeIn(f, String(c.input.why)); leave(f); await checked();
  return { said: shownText(g.querySelector('#vex-why-e')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: g.querySelector<HTMLButtonElement>('[data-vexdl]')!.disabled };
}

async function agentaccess(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  location.hash = '#/build/new?goal=agent&step=1';
  const g = host();
  apps.push(mount(CfOther, { target: g, props: { goal: 'agent', kind: 'agent-access', step: 1, map: null, rail: null as never } }));
  await settle();
  const f = g.querySelector<HTMLInputElement>('[data-cff="name"]')!;
  typeIn(f, String(c.input.name)); await checked();
  const seen = { said: shownText(g.querySelector('#cf-e-name')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: g.querySelector<HTMLButtonElement>('[data-cfnext="1"]')!.disabled };
  location.hash = '';
  return seen;
}

async function envcreate(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  const g = host();
  apps.push(mount(EnvCreate, { target: g, props: { map: { rungs: [], ladders: [], gates: [], asOf: '', completeness: 'complete' } as never, draft: { envs: [], ladders: [] } as never, onedit: () => {} } }));
  await settle();
  const f = g.querySelector<HTMLInputElement>('[data-envc-name]')!;
  typeIn(f, String(c.input.name)); await checked();
  return { said: g.querySelector('#envc-nh [data-code]')?.textContent?.trim() ?? '', invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: g.querySelector<HTMLButtonElement>('[data-envc-add]')!.disabled };
}

async function envsel(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  const g = host();
  apps.push(mount(EnvCreate, { target: g, props: { map: { rungs: [], ladders: [], gates: [], asOf: '', completeness: 'complete' } as never, draft: { envs: [], ladders: [] } as never, onedit: () => {} } }));
  await settle();
  typeIn(g.querySelector<HTMLInputElement>('[data-envc-name]')!, 'pr-42');
  const f = g.querySelector<HTMLInputElement>('[data-envc-sel]')!;
  typeIn(f, String(c.input.sel)); leave(f); await checked();
  const add = g.querySelector<HTMLButtonElement>('[data-envc-add]')!;
  return { said: add.disabled ? document.getElementById(add.getAttribute('aria-describedby') ?? '')?.textContent?.trim() ?? '' : '', invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: add.disabled };
}

async function iface(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'interface', declarations: 'x', intentDigest: 'sha256:i', refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
  const g = host();
  apps.push(mount(IfaceFields, { target: g, props: { name: 'cache' } }));
  await settle();
  typeIn(g.querySelector<HTMLInputElement>('[data-iff="name"]')!, String(c.input.name));
  typeIn(g.querySelector<HTMLInputElement>('[data-iff="default"]')!, String(c.input.default));
  await checked();
  const at = answer?.message.startsWith('the default') || c.message.startsWith('the default') ? 'default' : 'name';
  const f = g.querySelector<HTMLInputElement>(`[data-iff="${at}"]`)!;
  return { said: shownText(g.querySelector(at === 'name' ? '#iff-bad' : '#iff-bad-d')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: g.querySelector<HTMLButtonElement>('[data-cf-review]')!.disabled };
}

async function exception(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o', refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
  const g = host();
  apps.push(mount(ExceptionForm, { target: g, props: { id: 'CVE-1', items: [{ service: 'pay', serviceKey: 'pay', revision: { key: 'pay@1.0.0', version: '1.0.0' }, targets: [] }] as never, asOf: '2026-12-26T00:00:00Z' } }));
  await settle();
  const until = g.querySelector<HTMLInputElement>('[data-excuntil]')!, reason = g.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  typeIn(until, String(c.input.until)); typeIn(reason, String(c.input.reason)); await checked();
  const at = c.path === '--until' ? 'until' : 'reason', f = at === 'until' ? until : reason;
  const rev = g.querySelector<HTMLButtonElement>('[data-cf-review]')!;
  // a reason left empty is said by Review's reason, a typed value at its field
  const said = shownText(g.querySelector(`#exc-${at}-e`)) || (rev.disabled ? document.getElementById(rev.getAttribute('aria-describedby') ?? '')?.textContent?.trim() ?? '' : '');
  return { said, invalid: f.getAttribute('aria-invalid') === 'true' || (at === 'reason' && !reason.value.trim() && rev.disabled), confirmOff: rev.disabled };
}

async function freeze(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [{ namespace: 'payments', stage: 'payments-prod', environment: 'prod', service: 'payments', frozen: false, paused: false }] } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentTiers: { prod: 'prod' }, environments: [{ service: 'payments', namespace: 'payments', environment: 'prod', stage: 'payments-prod', offers: [] }] } as never);
  vi.spyOn(api, 'deliveryPlan').mockResolvedValue((answer ? { predicted: 'Rejected', conflicts: [`${answer.code}: ${answer.message}`] } : { predicted: 'Admitted', intentDigest: 'sha256:1', verdicts: [] }) as never);
  const f0 = host(), g = host();
  apps.push(mount(Frame, { target: f0, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(OpsGroup, { target: g, props: { svc: 'payments' } }));
  await settle();
  g.querySelector<HTMLButtonElement>('[data-op^="pause|"]')!.click();
  await settle();
  const dlg = document.querySelector('[role=dialog]')!;
  const field = dlg.querySelector<HTMLInputElement>('input[data-opf=reason]')!;
  typeIn(field, String(c.input.reason)); field.dispatchEvent(new FocusEvent('blur')); await checked();
  const send = dlg.querySelector<HTMLButtonElement>('.actions .btn.primary');
  return { said: dlg.querySelector('[data-ferr="reason"]')?.textContent?.trim() ?? '', invalid: field.getAttribute('aria-invalid') === 'true', confirmOff: !!send && (send.disabled || send.getAttribute('aria-disabled') === 'true') };
}

const FORMS: Record<string, (c: Case, a: Case | null) => Promise<Seen>> = { gate, scale, route: publicAddress, connect, addcluster, reject, vex, agentaccess, envcreate, envsel, iface, exception, freeze };

describe('the field validator is the plan check (R15-09)', () => {
  it('covers every form the cases name', () => { expect(CASES.length).toBeGreaterThan(3); for (const c of CASES) expect(FORMS[c.form], c.form).toBeTypeOf('function'); });
  for (const c of CASES) {
    it(`${c.form}: ${c.name}: the server's reason at the field, the confirm off`, async () => {
      const seen = await FORMS[c.form](c, c);
      expect(seen.said, 'the same reason the plan check gives').toBe(c.message);
      expect(seen.invalid, 'the field is marked invalid').toBe(true);
      expect(seen.confirmOff, 'the confirm waits').toBe(true);
    });
    it(`${c.form}: ${c.name}: no verdict of its own when the plan check finds none`, async () => {
      const seen = await FORMS[c.form](c, null);
      expect(seen.said, 'nothing the plan check did not say').toBe('');
      expect(seen.invalid).toBe(false);
    });
  }
});
