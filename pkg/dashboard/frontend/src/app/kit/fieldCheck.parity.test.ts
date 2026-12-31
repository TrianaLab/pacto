// R15-09 (RC05): the client field validator and the server's plan check give the same verdict and reason for the same
// invalid input. testdata/fieldcheck-cases.json is what the plan check answers each input (Go regenerates and checks it:
// internal/app TestFieldCheckCasesAreThePlanCheck). Each form, given that answer, shows exactly that reason at the field,
// marks the field invalid and keeps its confirm off; given no refusal for the same input it shows none, so no form keeps
// a verdict of its own. The forms are not listed by hand: every component holding a verdict site (the verdict detector,
// kit/verdicts.testkit.ts) is a form, and each has an entry here that mounts it and a case (R15-forms, adversarial review).
// A form whose only rule is presence (required(), the one client rule) is tied to the server's ParameterRequired case and
// says its own required() words.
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
import EnvPanel from '../views/delivery/EnvPanel.svelte';
import LadderPanel from '../views/delivery/LadderPanel.svelte';
import GateDialog from '../views/delivery/GateDialog.svelte';
import IfaceFields from '../views/arrives/IfaceFields.svelte';
import ExceptionForm from '../views/arrives/ExceptionForm.svelte';
import Declare from './Declare.svelte';
import EntityPick from './EntityPick.svelte';
import SchemaForm, { plainRefusal, labelOf } from './SchemaForm.svelte';
import SignIn from '../SignIn.svelte';
import ImplEdit from '../views/arrives/ImplEdit.svelte';
import ImportCanonical from '../views/arrives/ImportCanonical.svelte';
import BlockName from '../views/arrives/BlockName.svelte';
import ServiceBuilder from '../views/arrives/ServiceBuilder.svelte';
import ExportChart from '../views/arrives/ExportChart.svelte';
import AudSaved from '../views/ops/AudSaved.svelte';
import CfView from '../views/arrives/CfView.svelte';
import { CF_GOALS, cfNew } from '../data/api/arrives.ts';
import { NEW_RULE } from '../data/delivery.ts';
import * as drafts from '../data/draftStore.ts';
import { appVerdicts, SRCDIR } from './verdicts.testkit.ts';
import FixFlow from './FixFlow.svelte';
import ImportCatalog from '../views/arrives/ImportCatalog.svelte';
import Adopt from '../views/ops/Adopt.svelte';
import Producers from '../views/ops/Producers.svelte';
import OfferDefaults from '../views/arrives/OfferDefaults.svelte';
import BuildAdvanced from '../views/arrives/BuildAdvanced.svelte';
import OwnerEdit from '../views/entity/OwnerEdit.svelte';
import CombineResult from '../views/arrives/CombineResult.svelte';
import { keepCombined } from '../data/builder/combine.ts';
import { refusalLine } from '../data/refusal.ts';
import { mapOf, edFrom } from '../data/api/arrives.ts';
import { checksIdle } from './fieldCheck.testkit.ts';

type Case = { name: string; form: string; input: Record<string, unknown>; code: string; path: string; message: string };
const CASES = JSON.parse(readFileSync(join(__dirname, 'testdata', 'fieldcheck-cases.json'), 'utf8')) as Case[];
Object.assign(testOwners, { payments: ['payments'] });

const apps: ReturnType<typeof mount>[] = [];
const sessionWas = session.data;
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; session.caller = null; session.data = sessionWas; document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); vi.useRealTimers(); resetPending(); sessionStorage.clear(); localStorage.clear(); });
const settle = async () => { for (let i = 0; i < 12; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const checked = async () => { await checksIdle(); await settle(); };

// what the form shows about the field the case names: its error text, its invalid mark and whether its confirm is off
type Seen = { said: string; invalid: boolean; confirmOff: boolean };

async function gate(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
  const g = document.createElement('div'); document.body.append(g);
  // R16-08: the rule of the case's gate type with its own fields (a change window's days and hours), never only an external
  // check's provider: every type's parameters go through the one plan check
  const r: EditRule = c.input.t ? { ...NEW_RULE[String(c.input.t)], ...c.input } as EditRule : { t: 'external', prov: String(c.input.prov ?? '') };
  apps.push(mount(GateRule, { target: g, props: { r, id: 'x' } }));
  // R17-07 (RC05): a rule says what the check refuses once the person changed something in it (a new rule waits for input)
  g.querySelector('[data-grule]')?.dispatchEvent(new Event('input', { bubbles: true }));
  await checked();
  // the Add to draft beside the rule reads the rule's one result (GateDialog): the form says it through use:form
  return { said: [...g.querySelectorAll('[role=alert], [role=status], .ferr')].map((e) => e.textContent?.trim()).filter(Boolean).join(' | '), invalid: !!g.querySelector(`[data-grule=${r.t}] [aria-invalid="true"]`), confirmOff: g.querySelector('[data-grule]')?.getAttribute('data-form') === 'refused' };
}

async function scale(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'deliveryOperation').mockResolvedValue({} as never);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [{ namespace: 'payments', stage: 'payments-prod', environment: 'prod', service: 'payments', frozen: false, paused: false }] } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentTiers: { prod: 'prod' }, environments: [{ service: 'payments', namespace: 'payments', environment: 'prod', stage: 'payments-prod', offers: [] }] } as never);
  vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', workload: 'Deployment payments', replicas: 3, quota: 'pods', pods: 40, podsUsed: 33, max: (c.input.max as number | null) ?? 1000, snapshots: [] } as never);
  vi.spyOn(api, 'deliveryPlan').mockResolvedValue((answer ? { predicted: 'Rejected', conflicts: [`${answer.code}: ${answer.message}`], refusals: [{ code: answer.code, path: answer.path, message: answer.message }] } : { predicted: 'Admitted', intentDigest: 'sha256:1', verdicts: [] }) as never);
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

// the server's field rules as POST /api/field-check answers the case's value at the case's field (or holds it); a check of
// another field of the same form (its owner, its version) holds
const ruled = (answer: Case | null) => vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: answer && (b.path ?? 'value') === answer.path ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] }) as never);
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
  location.hash = ''; await settle(); // the hashchange lands here, never closing the next form's dialog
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
  const at = answer?.message.startsWith('The default') || c.message.startsWith('The default') ? 'default' : 'name';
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
  vi.spyOn(api, 'deliveryPlan').mockResolvedValue((answer ? { predicted: 'Rejected', conflicts: [`${answer.code}: ${answer.message}`], refusals: [{ code: answer.code, path: answer.path, message: answer.message }] } : { predicted: 'Admitted', intentDigest: 'sha256:1', verdicts: [] }) as never);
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

const frame = () => apps.push(mount(Frame, { target: host(), props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
const inDialog = <T extends Element>(sel: string) => document.querySelector<T>(`[role=dialog] ${sel}`)!;
const disabled = (b: Element | null) => !!b && ((b as HTMLButtonElement).disabled || b.getAttribute('aria-disabled') === 'true');

// an outside system's claim: its owner team, by the server's entity rule (R17-12: a found offering is offered in the offer
// wizard, so the declaration drawer keeps no version field)
async function declare(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  frame();
  apps.push(mount(Declare, { target: host(), props: { serviceKey: 'service:stripe', name: 'stripe', kind: 'external system', auto: true } }));
  await checked();
  const f = inDialog<HTMLInputElement>('[data-declf="owner"]');
  typeIn(f, String(c.input.owner)); f.dispatchEvent(new Event('blur')); await checked();
  return { said: shownText(inDialog('.ferr')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(inDialog('[data-cf-review]')) };
}

// a field that names an entity, by the server's entity rule
async function entity(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  const g = host();
  apps.push(mount(EntityPick, { target: g, props: { kind: 'team', label: 'Owner', blank: true } }));
  await settle();
  const f = g.querySelector<HTMLInputElement>('[data-entity-pick="team"]')!;
  typeIn(f, String(c.input.value)); f.dispatchEvent(new Event('blur')); await checked();
  // it has no confirm of its own (a host hands its check in and gates on it, H3), so its refusal is the field's
  const invalid = f.getAttribute('aria-invalid') === 'true';
  return { said: shownText(g.querySelector('.ferr')), invalid, confirmOff: invalid };
}

// a block's values (SchemaForm, every values form): the block check its host runs, shown in words at the field. It has no
// confirm of its own (its host's flow plans the same values), so its refusal is the field's
async function schemaform(c: Case, answer: Case | null): Promise<Seen> {
  const g = host();
  apps.push(mount(SchemaForm, { target: g, props: { schema: { type: 'object', required: ['provider'], properties: { provider: { type: 'string' } } }, vals: { provider: String(c.input.provider) }, check: async () => (answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : []), eager: true } }));
  await checked();
  const f = g.querySelector<HTMLInputElement>('input[name="p.provider"]')!;
  const invalid = f.getAttribute('aria-invalid') === 'true';
  return { said: shownText(g.querySelector('[data-err="provider"]')), invalid, confirmOff: invalid };
}

// presence (required()): the token sign-in's token
async function signin(_c: Case, answer: Case | null): Promise<Seen> {
  session.data = { mode: 'shared', login: false, tokenLogin: true, signedIn: false } as typeof session.data;
  const g = host();
  apps.push(mount(SignIn, { target: g }));
  await settle();
  const f = g.querySelector<HTMLInputElement>('#signin-token')!;
  typeIn(f, answer ? '' : 'a-token'); leave(f); await settle();
  const why = g.querySelector('[data-form-why]');
  return { said: why?.isConnected ? why.textContent!.trim() : '', invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(g.querySelector('button[type=submit]')) };
}

// presence (required()): an offering's binding, a value its picked adapter requires; the plan judges every other value
async function impledit(_c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'interface', key: 'postgresql', label: 'postgresql', canonical: { adapters: ['acme/aws-rds'], offerings: [] } }] } as never);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('unread'));
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'adapter', name: 'aws-rds', ref: 'oci://r/aws-rds:2.0.0@sha256:z' }] } as never);
  vi.spyOn(api, 'blockGet').mockResolvedValue({ kind: 'adapter', name: 'aws-rds', ref: 'x', inputSchema: { type: 'object', required: ['region'], properties: { region: { type: 'string', 'x-pacto-owner': 'platform' } } } } as never);
  frame();
  const impl = { interface: { ref: 'oci://r/postgresql:1.0.0', name: 'postgresql', read: true, version: '1.0.0' }, adapters: [{ adapter: 'cloudnativepg', at: 'adapter', ref: 'oci://r/cnpg@sha256:a', conformance: { state: 'conformant' } }], resources: { total: 0, items: [] }, portability: { portable: 0, nonPortable: 0, items: [] } };
  apps.push(mount(ImplEdit, { target: host(), props: { impl, name: 'postgresql', bind: 'prod', users: 64, envs: ['test', 'prod'] } as never }));
  await settle();
  await vi.waitFor(() => expect(document.querySelectorAll('[role=dialog] [data-bind-pick] option').length).toBe(2));
  const pick = inDialog<HTMLSelectElement>('[data-bind-pick]');
  pick.value = 'oci://r/aws-rds:2.0.0@sha256:z'; pick.dispatchEvent(new Event('change', { bubbles: true })); await settle();
  await vi.waitFor(() => expect(document.querySelector('[role=dialog] input[name="b.region"]')).not.toBeNull());
  const f = inDialog<HTMLInputElement>('input[name="b.region"]');
  if (!answer) { typeIn(f, 'eu-west-1'); f.dispatchEvent(new Event('change', { bubbles: true })); }
  await settle();
  const said = document.querySelector('[role=dialog] [data-act-why]')?.textContent?.trim() ?? '';
  // the binding's one result names the missing value beside Plan: that is the field's mark
  return { said, invalid: !!said, confirmOff: disabled(inDialog('[data-cf-review]')) };
}

// an import's reference, by the server's ociRef rule
async function importref(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  frame();
  const g = host();
  apps.push(mount(ImportCanonical, { target: g, props: { kind: 'adapter' } }));
  g.querySelector<HTMLButtonElement>('[data-icopen]')!.click(); await settle();
  const f = inDialog<HTMLInputElement>('[data-icref]');
  typeIn(f, String(c.input.ref)); await checked();
  return { said: shownText(document.querySelector('[role=dialog] [data-icref-err]')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(inDialog('[data-cf-review]')) };
}

// the builder's rename of a block (BlockName), by the server's name rule given the names the drawing holds
// Combine blocks into one offering (CombineResult, #706 W3 P4): the composed offering's name is judged by the server's name rule
// (POST /api/field-check) at the field; nothing plans while it is refused
async function combine(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer); (sessionStorage.clear(), localStorage.clear());
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  keepCombined({ from: 'shop', name: 'shop-blocks', owner: 'payments', blocks: [], parts: [] });
  const g = host();
  apps.push(mount(CombineResult, { target: g }));
  await settle();
  const f = g.querySelector<HTMLInputElement>('[data-cmb="name"]')!;
  typeIn(f, String(c.input.name)); await checked();
  const invalid = f.getAttribute('aria-invalid') === 'true';
  return { said: shownText(g.querySelector('[data-cmb-bad]')), invalid, confirmOff: invalid };
}

async function rename(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  const onrename = vi.fn();
  const g = host();
  apps.push(mount(BlockName, { target: g, props: { name: 'cache', held: c.input.held as string[], onrename } }));
  const f = g.querySelector<HTMLInputElement>('[data-cb-name-input]')!;
  typeIn(f, String(c.input.name)); f.dispatchEvent(new Event('change', { bubbles: true })); await checked();
  return { said: shownText(g.querySelector('[data-cb-name-why]')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: !onrename.mock.calls.length };
}

// the builder (ServiceBuilder): a new service's start fields are judged by the kernel's plan of the drawing's changes, its
// live check (POST /api/block/plan), shown at the field; Review and publish plans the same changes, so its Publish waits on
// the same refusal
async function builderOn(start: string, answer: { code: string; path?: string; message: string } | null) {
  // every read the builder makes answers nothing, so it draws one environment and the starts of a new service
  for (const k of Object.keys(api) as (keyof typeof api)[]) if (typeof api[k] === 'function') (vi.spyOn(api, k as never) as unknown as { mockRejectedValue: (e: Error) => void }).mockRejectedValue(new Error('not read here'));
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [], environmentTiers: {} } as never);
  vi.spyOn(api, 'blockList').mockImplementation((async (q: { kind?: string }) => ({ blocks: q.kind === 'ladder' ? [{ kind: 'ladder', name: 'platform-map', values: { environments: [{ name: 'test' }] } }] : [] })) as never);
  vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
  vi.spyOn(api, 'blockPlan').mockImplementation((async (ch: { name?: string }) => ({ kind: 'service', name: ch.name, intentDigest: 'sha256:1', declarations: '', refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] })) as never);
  location.hash = '#/build/service';
  apps.push(mount(ServiceBuilder, { target: host(), props: { route: route('#/build/service') as unknown as Route } }));
  await settle();
  document.querySelector<HTMLButtonElement>(`[data-cb-start="${start}"]`)!.click();
  await settle(); await checksIdle(); await settle(); await checked();
}
async function builder(c: Case, answer: Case | null): Promise<Seen> {
  await builderOn(String(c.input.start), answer);
  const f = document.querySelector<HTMLInputElement>('[data-cb-workload]')!;
  // rule 7 pristine: nothing shows at the field as the start is picked; once the person leaves it, the refusal shows there
  expect(document.querySelector(`[data-cb-start-err="${c.input.start}"]`), 'pristine as picked').toBeNull();
  // the presence rule (required(), the one client rule): with no refusal to show, the person named the workload
  if (!answer) { typeIn(f, 'shop/Deployment/legacy-billing'); await settle(); await checksIdle(); await settle(); await checked(); }
  f.dispatchEvent(new FocusEvent('blur')); await settle();
  // an empty workload holds Review itself (never planned); a value the plan refuses holds its Publish
  const review = document.querySelector<HTMLButtonElement>('[data-cf-review]')!;
  const held = disabled(review);
  if (!held) { review.click(); await settle(); }
  const said = shownText(document.querySelector(`[data-cb-start-err="${c.input.start}"]`));
  const invalid = f.getAttribute('aria-invalid') === 'true';
  const seen = { said, invalid, confirmOff: held || disabled(document.querySelector('[data-cf-publish]')) };
  location.hash = ''; await settle(); // the hashchange lands here, never closing the next form's dialog
  return seen;
}

// Settings' Export as chart: where it is pushed, by the server's chartRepo rule
async function chartrepo(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  const g = host();
  apps.push(mount(ExportChart, { target: g, props: { clusters: ['hub'] } }));
  g.querySelector<HTMLInputElement>('input[name="xp-to"][value="oci"]')!.click(); flushSync();
  const f = g.querySelector<HTMLInputElement>('.xp-repo input')!;
  typeIn(f, String(c.input.repo)); await checked();
  g.querySelector<HTMLButtonElement>('[data-xp-go]')!.click(); flushSync();
  const err = g.querySelector('#xp-repo-e');
  return { said: err ? err.textContent!.trim() : '', invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: !g.querySelector('[role=status]') };
}

// a saved Audit log view's name, by the server's label rule given the names the other views hold
async function savedview(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  const onsave = vi.fn();
  const g = host();
  apps.push(mount(AudSaved, { target: g, props: { views: (c.input.held as string[]).map((n) => ({ n, h: `#/audit?q=${n}` })), auto: 'x', filtered: true, onsave } }));
  flushSync();
  const f = g.querySelector<HTMLInputElement>('[data-aud-name]')!;
  typeIn(f, String(c.input.name)); await checked();
  g.querySelector<HTMLButtonElement>('[data-aud-save]')!.click(); flushSync();
  return { said: shownText(g.querySelector('#aud-sv-why')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: !onsave.mock.calls.length };
}

// the create flow's name (CfView): a new offering under a name the catalog holds, by the server's name rule (new); a first
// publish with no owner is the plan's refusal on Review (survivor 2), linked to the step and field its path names
async function create(c: Case, answer: Case | null): Promise<Seen> {
  if (c.path === 'owner') return firstOwner(answer);
  ruled(answer);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  location.hash = '#/build/new?goal=offer&step=1';
  const cat = { offerings: [], offTotal: 0, inferredOff: 0, golden: [], gpTotal: 0, asOf: '2026-12-26T00:00:00Z', partial: false, limits: [] };
  const g = host();
  apps.push(mount(CfView, { target: g, props: { goal: CF_GOALS.find((x) => x[0] === 'offer')!, step: 1, cat: cat as never, releases: [{ cluster: 'hub', ns: 'data', name: 'xbucket', kind: 'helm', found: true }] as never, teams: ['payments'] } }));
  await settle();
  g.querySelector<HTMLButtonElement>('[data-cfpick="run|xbucket"]')!.click(); await settle();
  const f = g.querySelector<HTMLInputElement>('[data-cff="name"]')!;
  typeIn(f, String(c.input.name)); await checked();
  const seen = { said: shownText(g.querySelector('#cf-e-name')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(g.querySelector('[data-cfnext="1"]')) };
  location.hash = ''; await settle(); // the hashchange lands here, never closing the next form's dialog
  return seen;
}

async function firstOwner(answer: Case | null): Promise<Seen> {
  ruled(null);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  planned(answer, 'offering');
  const pick = { src: 'run', id: 'xbucket', title: 'xbucket', says: '', tag: '', start: { wrap: { kind: 'helm', name: 'xbucket', namespace: 'data' } }, params: [] };
  drafts.save('wizard', 'offer', { ...cfNew('offer'), name: 'xbucket', version: '0.1.0', owner: '', pick, tried: { 1: true, 2: true, 3: true } }, { base: { rev: '' }, source: 'run:xbucket' });
  location.hash = '#/build/new?goal=offer&step=4';
  const cat = { offerings: [], offTotal: 0, inferredOff: 0, golden: [], gpTotal: 0, asOf: '2026-12-26T00:00:00Z', partial: false, limits: [] };
  const g = host();
  apps.push(mount(CfView, { target: g, props: { goal: CF_GOALS.find((x) => x[0] === 'offer')!, step: 4, cat: cat as never, releases: [] as never, teams: ['payments'] } }));
  await checked(); await settle();
  const at = g.querySelector('[data-cfplanerr="owner"]');
  const seen = { said: at ? at.querySelector('[data-ferr]')!.textContent!.trim() : '', invalid: !!at, confirmOff: !g.querySelector('[data-cf-publish]') || disabled(g.querySelector('[data-cf-publish]')) };
  location.hash = ''; drafts.clear('wizard', 'offer'); await settle();
  return seen;
}

// a restore's point in time: the restore gate of the delivery plan the day-2 dialog's field check asks (pacto.restore)
async function pitr(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [{ namespace: 'payments', stage: 'payments-prod', environment: 'prod', service: 'payments', frozen: false, paused: false }] } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentTiers: { prod: 'prod' }, environments: [{ service: 'payments', namespace: 'payments', environment: 'prod', stage: 'payments-prod', offers: [] }] } as never);
  vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', workload: 'Deployment payments', replicas: 3, pointInTimeDays: 7, pointInTimeVia: 'cnpg', snapshots: [] } as never);
  vi.spyOn(api, 'deliveryPlan').mockResolvedValue((answer ? { predicted: 'Rejected', conflicts: [], verdicts: [{ gate: 'pacto.restore', result: 'Fail', message: answer.message, citation: { code: answer.code } }], refusals: [{ code: answer.code, path: answer.path, message: answer.message }] } : { predicted: 'Held', intentDigest: 'sha256:1', verdicts: [] }) as never);
  vi.spyOn(api, 'fleetBackups').mockResolvedValue({ restore: ['snapshot', 'pointInTime'], runs: [], range: { continuous: true, from: '2026-12-01T00:00:00Z' } } as never);
  frame();
  // a data box's page opens the restore (?op=restore), with nothing to restore but a moment
  const app = mount(OpsGroup, { target: host(), props: { svc: 'payments', env: 'prod', box: 'database', backup: 'nightly' } }); apps.push(app);
  await settle();
  (app as unknown as { openOp: (id: string) => void }).openOp('restore'); await settle();
  const f = inDialog<HTMLInputElement>('input[data-opf="pitr"]');
  typeIn(f, String(c.input.pitr).slice(0, 16)); await checked();
  const send = document.querySelector('[role=dialog] .actions .btn.primary');
  return { said: shownText(document.querySelector('[role=dialog] [data-pit-check]')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(send) };
}


// a plan answered for a write form whose fields reach the plan (H4): the case's refusal, or none
const planned = (answer: Case | null, kind: string) => vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind, declarations: 'x', intentDigest: answer ? '' : 'sha256:p', refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
// ChangeFlow's refusal list, in the one refusal renderer's words
const refusalSaid = (root: ParentNode) => [...root.querySelectorAll('[data-refusal] .t1')].map((e) => e.textContent!.replace(/^Problem: /, '').trim()).join(' | ');

// a finding's Fix: the range typed, by the plan of the same change (H4)
async function fixflow(c: Case, answer: Case | null): Promise<Seen> {
  session.data = { self: { agent: false, teams: ['orders'] }, mode: 'shared', signedIn: true, user: 'o@example.com', groups: ['team-orders'] } as typeof session.data;
  planned(answer, 'service'); vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ refusals: [] } as never);
  frame();
  const g = host();
  apps.push(mount(FixFlow, { target: g, props: { it: { fixKey: 'range:orders', category: 'out-of-range', code: 'OUT_OF_RANGE', entity: { label: 'orders', kind: 'service' }, service: 'orders', provider: { label: 'payments-api', kind: 'service' }, providerVersions: ['2.0.0'], accepts: '^1.0.0', fixRange: '^1.0.0 || ^2.0.0', owner: 'orders' } as never } }));
  flushSync(); g.querySelector<HTMLButtonElement>('[data-fix]')!.click(); await settle();
  const f = inDialog<HTMLInputElement>('[data-fix-to]');
  typeIn(f, String(c.input.to)); await checked();
  return { said: shownText(inDialog('#fix-to-e')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(inDialog('[data-cf-review]')) };
}

// Import a catalog: each field by the plan of the import (H4)
async function catalog(c: Case, answer: Case | null): Promise<Seen> {
  planned(answer, 'catalog'); vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  frame();
  const g = host();
  apps.push(mount(ImportCatalog, { target: g }));
  g.querySelector<HTMLButtonElement>('[data-catopen]')!.click(); await settle();
  await vi.waitFor(() => expect(document.querySelector('[role=dialog] [data-catf]')).not.toBeNull());
  for (const k of ['name', 'ref', 'identity', 'issuer']) typeIn(inDialog<HTMLInputElement>(`[data-catf="${k}"]`), String(c.input[k]));
  await checked();
  const at = c.path.replace(/^values\./, ''), f = inDialog<HTMLInputElement>(`[data-catf="${at}"]`);
  return { said: shownText(document.querySelector(`[role=dialog] [data-catf-err="${at}"]`)), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(inDialog('[data-cf-review]')) };
}

// Adopt: the step, by the adoption plan's answer on Review (H4)
async function adopt(_c: Case, answer: Case | null): Promise<Seen> {
  planned(answer, 'adoption');
  frame();
  const g = host();
  apps.push(mount(Adopt, { target: g, props: { kind: 'Kustomization', name: 'pay', namespace: 'flux-system', adopted: false } }));
  g.querySelector<HTMLButtonElement>('[data-adopt="Kustomization/pay"]')!.click(); await checked();
  const invalid = inDialog<HTMLSelectElement>('[data-adstep]').getAttribute('aria-invalid') === 'true';
  // an adoption is committed in Git, never published: its confirm is Review, which waits on the step's refusal
  const confirmOff = disabled(inDialog('[data-cf-review]'));
  return { said: shownText(document.querySelector('[role=dialog] [data-adstep-err]')), invalid, confirmOff };
}

// Install a producer: its package, by the install plan's answer on Review (H4)
async function producer(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { uid: 'h', name: 'hub' }, clusters: [] } as never);
  vi.spyOn(api, 'audit').mockResolvedValue({ events: [], total: 0 } as never);
  planned(answer, 'producer');
  frame();
  const g = host();
  apps.push(mount(Producers, { target: g })); await settle();
  const f = g.querySelector<HTMLInputElement>('[data-pi="ref"]')!;
  typeIn(f, String(c.input.ref)); await checked();
  const invalid = f.getAttribute('aria-invalid') === 'true';
  g.querySelector<HTMLButtonElement>('.prod-inst [data-cf-review]')!.click(); await settle();
  return { said: refusalSaid(g.querySelector('.prod-inst')!), invalid, confirmOff: disabled(g.querySelector('.prod-inst [data-cf-publish]')) };
}

// D2 (W3 P3): an offering's defaults and limits for teams (OverlayChoices, drawn by Edit defaults and Offer to teams'
// Choices), by the offering plan of the overlay as it is typed: the refusal at its field, Review waiting
async function overlay(c: Case, answer: Case | null): Promise<Seen> {
  vi.spyOn(api, 'blockGet').mockResolvedValue({ inputSchema: { type: 'object', properties: { [String(c.input.field)]: { type: 'integer', default: 10, maximum: 500 } } } } as never);
  planned(answer, 'offering');
  const g = host();
  const impl = { interface: { ref: 'oci://r/postgresql:1.0.0', name: 'postgresql', read: true }, adapters: [], resources: { total: 0, items: [] }, portability: { portable: 0, nonPortable: 0, items: [] } };
  apps.push(mount(OfferDefaults, { target: g, props: { impl: impl as never, name: 'pg' } })); await settle();
  g.querySelector<HTMLButtonElement>('[data-od-edit]')!.click(); await settle();
  const f = g.querySelector<HTMLInputElement>(`[data-ovc-default="${c.input.field}"]`)!;
  f.value = String(c.input.default); f.dispatchEvent(new Event('change', { bubbles: true })); await checked();
  return { said: shownText(g.querySelector(`[data-ovc-field="${c.input.field}"] [data-refusal]`)), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(g.querySelector('[data-cf-review]')) };
}

// the platform map as code: the typed declarations, by the map's plan as it is typed (H4); it has no confirm of its own
// (the unsaved changes bar publishes it), so its refusal is the field's
async function advanced(c: Case, answer: Case | null): Promise<Seen> {
  planned(answer, 'ladder');
  const r = route('#/build/advanced'); if (r.kind !== 'area') throw new Error('no area');
  const g = host();
  apps.push(mount(BuildAdvanced, { target: g, props: { route: r.route as Route, map: mapOf({ environments: [], environmentTiers: {}, asOf: '', completeness: 'complete' } as never) } }));
  await settle();
  const f = g.querySelector<HTMLTextAreaElement>('#cv-src')!;
  typeIn(f, String(c.input.src)); await checksIdle(); await settle();
  const invalid = f.getAttribute('aria-invalid') === 'true';
  return { said: [...g.querySelectorAll('#cv-errs li[data-code]')].map((e) => e.textContent!.replace(/^\s*✕\s*/, '').trim()).join(' | '), invalid, confirmOff: invalid };
}

// Change owner: every field by the plan of the one change as it is typed (H4): a domain beside a responsible person
async function ownerform(c: Case, answer: Case | null): Promise<Seen> {
  ruled(null); planned(answer, 'service');
  frame();
  const g = host();
  apps.push(mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments', domain: 'payments', contacts: [] } }));
  flushSync(); g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  typeIn(inDialog<HTMLInputElement>('[data-owf="domain"]'), String(c.input.domain));
  const f = inDialog<HTMLInputElement>('[data-owf="dri"]');
  typeIn(f, String(c.input.dri)); await checked();
  return { said: shownText(document.querySelector('[role=dialog] [data-owf-err="dri"]')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: disabled(inDialog('[data-cf-review]')) };
}

// the create flow's own chart (Your own > I have a chart): the reference, by the server's chartRef rule (POST /api/field-check)
async function chart(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  location.hash = '#/build/new?goal=offer&step=1';
  const cat = { offerings: [], offTotal: 0, inferredOff: 0, golden: [], gpTotal: 0, asOf: '2026-12-26T00:00:00Z', partial: false, limits: [] };
  const g = host();
  apps.push(mount(CfView, { target: g, props: { goal: CF_GOALS.find((x) => x[0] === 'offer')!, step: 1, cat: cat as never, releases: [] as never, teams: ['payments'] } }));
  await settle();
  g.querySelector<HTMLButtonElement>('[data-cftab="own"]')!.click(); await settle();
  g.querySelector<HTMLButtonElement>('[data-cfownmode="have"]')!.click(); await settle();
  const f = g.querySelector<HTMLInputElement>('[data-cff="ownRef"]')!;
  typeIn(f, String(c.input.ref)); await checked();
  const seen = { said: g.querySelector('#cf-own-r.ferr') ? shownText(g.querySelector('#cf-own-r')) : '', invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: !g.querySelector('[data-cfuseown]') };
  location.hash = ''; await settle(); // the hashchange lands here, never closing the next form's dialog
  return seen;
}

// R16-08 (RC05): a golden path's steps (CfView): the template you point to, and each later field, are judged by the plan
// of the draft as it is typed, so the step that sets the refused field keeps its Continue off and says the plan's reason
async function goldenpath(c: Case, answer: Case | null): Promise<Seen> {
  ruled(null);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'blockPlan').mockImplementation(async () => { if (answer) throw Object.assign(new ApiError(422, answer.message, answer.code), { path: answer.path }); return { kind: 'golden-path', declarations: 'x', intentDigest: 'sha256:p', refusals: [] } as never; });
  location.hash = '#/build/new?goal=golden-path&step=1';
  const cat = { offerings: [], offTotal: 0, inferredOff: 0, golden: [], gpTotal: 0, asOf: '2026-12-26T00:00:00Z', partial: false, limits: [] };
  const g = host();
  apps.push(mount(CfView, { target: g, props: { goal: CF_GOALS.find((x) => x[0] === 'golden-path')!, step: 1, cat: cat as never, releases: [] as never, teams: ['payments'] } }));
  await settle();
  g.querySelector<HTMLButtonElement>('[data-cftab="own"]')!.click(); await settle();
  const f = g.querySelector<HTMLInputElement>('[data-cff="gpRef"]')!;
  typeIn(f, String(c.input.ref)); await settle();
  g.querySelector<HTMLButtonElement>('[data-cfuseown]')!.click(); await checked();
  const next = g.querySelector('[data-cfnext="1"]');
  (next as HTMLButtonElement | null)?.click(); await settle();
  const seen = { said: shownText(g.querySelector('#cf-e-pick')), invalid: g.querySelector<HTMLInputElement>('[data-cff="gpRef"]')?.getAttribute('aria-invalid') === 'true', confirmOff: disabled(g.querySelector('[data-cfnext="1"]')) || !!g.querySelector('[data-cfstep="1"]') };
  location.hash = ''; drafts.clear('wizard', 'golden-path'); await settle();
  return seen;
}

// the platform map panels (EnvPanel, LadderPanel): each edit goes into the draft as made and each field shows the server's
// verdict on it, the field rule's (POST /api/field-check) or the platform map plan's at the ladder's path. They have no
// confirm of their own (the unsaved changes bar's Review plans the same draft), so a refusal is the field's
const PANEL_ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], asOf: '', completeness: 'complete',
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 0, provenance: 'declared', source: 'stages', segments: [{ from: 'dev', to: 'prod', gates: [] }] }] };
// the one refusal renderer's sentence (kit/Refusal, State refused) inside a field's refusal, its folded Code aside
const stateSaid = (root: Element | null) => [...(root?.querySelectorAll('[data-refusal]') ?? [])].map((e) => { const x = e.cloneNode(true) as Element; x.querySelector('[data-refusal-code]')?.remove(); return x.textContent!.trim(); }).join(' | ');
const panelReads = () => { vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], hidden: 0, pinned: false } as never); vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { uid: 'h', name: 'hub' }, clusters: [] } as never); vi.spyOn(api, 'audit').mockResolvedValue({ events: [], total: 0 } as never); };
async function envpanel(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer); panelReads(); (sessionStorage.clear(), localStorage.clear());
  const g = host();
  apps.push(mount(EnvPanel, { target: g, props: { id: 'dev', map: mapOf(PANEL_ENV as never), first: 'definition' } }));
  await settle();
  const f = g.querySelector<HTMLInputElement>(c.input.field === 'sel' ? '[data-led-sel="dev"]' : `[data-env-lim="dev|${String(c.input.field)}"]`)!;
  f.value = String(c.input.value); f.dispatchEvent(new Event('change', { bubbles: true })); await checked();
  const at = c.input.field === 'sel' ? 'sel' : `lim.${String(c.input.field)}`;
  const invalid = f.getAttribute('aria-invalid') === 'true';
  return { said: stateSaid(g.querySelector(`[data-ferr="${at}"]`)), invalid, confirmOff: invalid };
}
async function ladderpanel(c: Case, answer: Case | null): Promise<Seen> {
  ruled(answer); panelReads(); vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'ladder', declarations: 'x', intentDigest: 'sha256:p', refusals: [] } as never);
  (sessionStorage.clear(), localStorage.clear());
  const m = mapOf({ ...PANEL_ENV, ladders: [...PANEL_ENV.ladders, ...(c.input.held as string[]).map((n) => ({ ...PANEL_ENV.ladders[0], id: n, name: n }))] } as never);
  const g = host();
  apps.push(mount(LadderPanel, { target: g, props: { id: 'web', map: m, first: 'definition' } }));
  await settle();
  const f = g.querySelector<HTMLInputElement>('[data-ld-name="web"]')!;
  f.value = String(c.input.name); f.dispatchEvent(new Event('change', { bubbles: true })); await checked();
  const invalid = f.getAttribute('aria-invalid') === 'true';
  return { said: stateSaid(g.querySelector('[data-ferr="name"]')), invalid, confirmOff: invalid };
}

// a step's gates (GateDialog): a second gate of one kind on the step is the platform map plan's GateAlreadyOnStep at the
// step, shown under that ladder's gates; Add a gate waits on it
async function gatedialog(c: Case, answer: Case | null): Promise<Seen> {
  panelReads(); (sessionStorage.clear(), localStorage.clear());
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(PANEL_ENV as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'ladder', name: 'platform-map', declarations: 'x', intentDigest: 'sha256:p', refusals: answer ? [{ code: answer.code, path: answer.path, message: answer.message }] : [] } as never);
  const m = mapOf(PANEL_ENV as never), d = edFrom(m);
  const g = host();
  apps.push(mount(GateDialog, { target: g, props: { X: { rungs: m.rungs, ladders: m.ladders, toks: [], flat: false } as never, r: m.rungs[1], from: 'dev', lad: 'web', draft: d } }));
  await settle(); await checked();
  const f = g.querySelector<HTMLSelectElement>('[data-gsel]')!;
  f.value = String(c.input.kind); f.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
  const add = g.querySelector<HTMLButtonElement>('[data-gadd]')!;
  return { said: stateSaid(g.querySelector('[data-ferr="step:web"]')), invalid: f.getAttribute('aria-invalid') === 'true', confirmOff: add.disabled || add.getAttribute('aria-disabled') === 'true' };
}

// every form, the component file it mounts and how; presence: the form's only rule is required(), and these are its words
// words: a form that shows a refusal through the one refusal renderer (SchemaForm's plainRefusal) says the server's
// message in those words
type Entry = { file: string; run: (c: Case, a: Case | null) => Promise<Seen>; presence?: string; words?: (c: Case) => string };
const FORMS: Record<string, Entry> = {
  gate: { file: 'app/views/delivery/GateRule.svelte', run: gate },
  scale: { file: 'app/views/entity/OpsGroup.svelte', run: scale },
  freeze: { file: 'app/views/entity/OpsGroup.svelte', run: freeze },
  pitr: { file: 'app/views/entity/OpsGroup.svelte', run: pitr },
  route: { file: 'app/views/arrives/PublicAddress.svelte', run: publicAddress },
  connect: { file: 'app/views/ops/ViewConnect.svelte', run: connect },
  addcluster: { file: 'app/views/ops/ViewAddCluster.svelte', run: addcluster },
  reject: { file: 'app/kit/ActionConfirm.svelte', run: reject },
  vex: { file: 'app/views/arrives/VexForm.svelte', run: vex },
  agentaccess: { file: 'app/views/arrives/CfOther.svelte', run: agentaccess },
  envcreate: { file: 'app/views/delivery/EnvCreate.svelte', run: envcreate },
  envsel: { file: 'app/views/delivery/EnvCreate.svelte', run: envsel },
  iface: { file: 'app/views/arrives/IfaceFields.svelte', run: iface },
  exception: { file: 'app/views/arrives/ExceptionForm.svelte', run: exception },
  declare: { file: 'app/kit/Declare.svelte', run: declare },
  entity: { file: 'app/kit/EntityPick.svelte', run: entity },
  schemaform: { file: 'app/kit/SchemaForm.svelte', run: schemaform, words: (c) => plainRefusal(c, labelOf) },
  signin: { file: 'app/SignIn.svelte', run: signin, presence: 'Give the token to sign in with.' },
  impledit: { file: 'app/views/arrives/ImplEdit.svelte', run: impledit, presence: 'Give region.' },
  importref: { file: 'app/views/arrives/ImportCanonical.svelte', run: importref },
  rename: { file: 'app/views/arrives/BlockName.svelte', run: rename },
  combine: { file: 'app/views/arrives/CombineResult.svelte', run: combine },
  builder: { file: 'app/views/arrives/ServiceBuilder.svelte', run: builder },
  chartrepo: { file: 'app/views/arrives/ExportChart.svelte', run: chartrepo },
  savedview: { file: 'app/views/ops/AudSaved.svelte', run: savedview },
  create: { file: 'app/views/arrives/CfView.svelte', run: create },
  chart: { file: 'app/views/arrives/CfView.svelte', run: chart },
  goldenpath: { file: 'app/views/arrives/CfView.svelte', run: goldenpath },
  fix: { file: 'app/kit/FixFlow.svelte', run: fixflow },
  catalog: { file: 'app/views/arrives/ImportCatalog.svelte', run: catalog },
  adopt: { file: 'app/views/ops/Adopt.svelte', run: adopt },
  producer: { file: 'app/views/ops/Producers.svelte', run: producer, words: (c) => refusalLine(c) },
  overlay: { file: 'app/views/arrives/OverlayChoices.svelte', run: overlay, words: (c) => refusalLine(c) },
  defaults: { file: 'app/views/arrives/OfferDefaults.svelte', run: overlay, words: (c) => refusalLine(c) },
  advanced: { file: 'app/views/arrives/BuildAdvanced.svelte', run: advanced },
  owner: { file: 'app/views/entity/OwnerEdit.svelte', run: ownerform },
  envpanel: { file: 'app/views/delivery/EnvPanel.svelte', run: envpanel, words: (c) => refusalLine(c) },
  ladderpanel: { file: 'app/views/delivery/LadderPanel.svelte', run: ladderpanel, words: (c) => refusalLine(c) },
  gatedialog: { file: 'app/views/delivery/GateDialog.svelte', run: gatedialog, words: (c) => refusalLine(c) },
};

describe('the field validator is the plan check (R15-09)', () => {
  it('every editable form the verdict detector finds has an entry, and every entry a case (R15-forms)', () => {
    const { forms } = appVerdicts();
    expect(forms.length, 'the detector sees the editable forms').toBeGreaterThan(8);
    const mounted = new Set(Object.values(FORMS).map((e) => e.file));
    expect(forms.filter((f) => !mounted.has(f)), 'give each form an entry in FORMS that mounts it').toEqual([]);
    expect(Object.keys(FORMS).filter((k) => !CASES.some((c) => c.form === k)), 'give each entry a case in internal/app TestFieldCheckCasesAreThePlanCheck').toEqual([]);
    for (const c of CASES) expect(FORMS[c.form], c.form).toBeDefined();
    // a presence form is tied to the server's ParameterRequired, the one rule it keeps
    for (const [k, e] of Object.entries(FORMS)) if (e.presence) expect(CASES.filter((c) => c.form === k).map((c) => c.code), k).toEqual(['ParameterRequired']);
  }, 120_000);
  // R16-08 (RC05): every gate type the gate form gives fields to has its own case, so each type's parameters go through the
  // plan check and show at their field (a change window's days escaped while only an external check's provider had one)
  // the one rule of a start's named value (ServiceBuilder START_NEEDS): every start that names one (a workload, a folder, an
  // external system), left empty, says so at its field once left (pristine as picked), holds Try and Review with the reason
  // and is never listed as a refusal, whatever the plan answers (the walk found Review and Try planning an empty workload)
  for (const [k, sel, path] of [['workload', '[data-cb-workload]', 'start.workload'], ['repo', '[data-cb-dir]', 'start.scratch.dir'], ['external', '[data-cb-identity]', 'start.external.identity']] as const) {
    it(`builder: ${k === "external" ? "an" : "a"} ${k} start left empty holds Try and Review at its field, never as a refusal`, async () => {
      await builderOn(k, { code: 'ParameterRequired', path, message: 'Name it.' });
      expect(document.querySelector(`[data-cb-start-err]`), 'pristine as picked').toBeNull();
      expect(disabled(document.querySelector('[data-cf-review]')), 'Review waits').toBe(true);
      expect(disabled(document.querySelector('[data-cb-preview]')), 'Try waits').toBe(true);
      expect([...document.querySelectorAll('ul[role=alert] [data-code]')].map((e) => e.textContent), 'never a refusal of the list').toEqual([]);
      document.querySelector(sel)!.dispatchEvent(new FocusEvent('blur')); await settle();
      expect(shownText(document.querySelector(`[data-cb-start-err]`)), 'said at its field once left').not.toBe('');
    });
  }
  it('every gate type with fields of its own has a case (R16-08)', () => {
    const typed = new Set(CASES.filter((c) => c.form === 'gate').map((c) => String(c.input.t ?? 'external')));
    const withFields = Object.entries(NEW_RULE).filter(([, r]) => Object.keys(r).length > 1).map(([t]) => t);
    expect(withFields.length, 'the gate form offers types with fields').toBeGreaterThan(3);
    expect(withFields.filter((t) => !typed.has(t)), 'give each gate type a case in internal/app TestFieldCheckCasesAreThePlanCheck').toEqual([]);
  });
  for (const c of CASES) {
    it(`${c.form}: ${c.name}: the server's reason at the field, the confirm off`, async () => {
      const e = FORMS[c.form];
      const seen = await e.run(c, c);
      expect(seen.said, e.presence ? 'the presence rule\'s words' : 'the same reason the plan check gives').toBe(e.presence ?? e.words?.(c) ?? c.message);
      expect(seen.invalid, 'the field is marked invalid').toBe(true);
      expect(seen.confirmOff, 'the confirm waits').toBe(true);
    });
    it(`${c.form}: ${c.name}: no verdict of its own when the plan check finds none`, async () => {
      const seen = await FORMS[c.form].run(c, null);
      expect(seen.said, 'nothing the plan check did not say').toBe('');
      expect(seen.invalid).toBe(false);
    });
  }
});

// R17-07 (RC05): a new gate rule nobody touched says no refusal and marks no field, though the plan check refuses its
// empty values; the confirm still waits on that result
it('a new gate rule says nothing before input, and its confirm waits', async () => {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ refusals: [{ code: 'ParameterRequired', path: 'values.provider', message: 'Name the provider that signs the verdict.' }] } as never);
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(GateRule, { target: g, props: { r: { ...NEW_RULE.external } as EditRule, id: 'x' } }));
  await checked();
  expect([...g.querySelectorAll('.ferr')].map((e) => e.textContent?.trim()).filter(Boolean)).toEqual([]);
  expect(g.querySelector('[aria-invalid="true"]')).toBeNull();
  expect(g.querySelector('[data-grule]')?.getAttribute('data-form')).toBe('refused');
});
