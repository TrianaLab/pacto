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
async function route(c: Case, answer: Case | null): Promise<Seen> {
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

const FORMS: Record<string, (c: Case, a: Case | null) => Promise<Seen>> = { gate, scale, route };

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
