// Builder round 9, B6: plans demanded values the screen had no field for (changing the adapter to awsRds required
// adapterValues.region; the cloud identity's plan asked for a package). The shared rule (kit/planFields.ts): every
// ParameterRequired path a plan returns maps to a field on the screen that raised it, and a derived preview (the
// generated policy) re-renders from the form's current values.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../Frame.svelte';
import ImplEdit from '../views/arrives/ImplEdit.svelte';
import Producers from '../views/ops/Producers.svelte';
import { ui } from '../ui.svelte.ts';
import { api } from '../../lib/api.ts';
import { planFields, fieldLabel, filled, unfielded, refusalsOf } from './planFields.ts';
import { accountOf, withAccount } from '../data/api/identity.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const at = (C: never, props: Record<string, unknown> = {}) => { const t = document.createElement('div'); document.body.append(t); apps.push(mount(C, { target: t, props })); flushSync(); return t; };
const frame = () => at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
const type = (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };
const required = (path: string) => ({ code: 'ParameterRequired', path, message: `set ${path}` });

it('turns each required path no field sets into a field, labelled from its path', () => {
  const r = [required('adapterValues.region'), required('adapter'), { code: 'ParameterOutOfRange', path: 'adapterValues.size', message: 'too big' }];
  expect(planFields(r, ['adapter'], {})).toEqual([{ path: 'adapterValues.region', label: 'Region', hint: 'set adapterValues.region' }]);
  // a field holding what the person typed stays after the refusal clears
  expect(planFields([], ['adapter'], { 'adapterValues.region': 'eu-west-1' }).map((f) => f.path)).toEqual(['adapterValues.region']);
  expect([fieldLabel('adapters.prod.values.subnetGroup'), fieldLabel('package'), fieldLabel('role_arn')]).toEqual(['Subnet group', 'Package', 'Role arn']);
  expect(filled({ a: ' x ', b: '  ' })).toEqual({ a: 'x' });
  expect(unfielded(r, planFields(r, ['adapter'], {})).map((x) => x.path)).toEqual(['adapter', 'adapterValues.size']);
  expect(refusalsOf({ refusals: [{ code: 'C', message: 'm', path: 'p' }] }, { code: 'T', message: 't' })).toEqual([{ code: 'T', message: 't' }, { code: 'C', message: 'm', path: 'p' }]);
});

const impl = { interface: { ref: 'oci://r/postgresql:1.0.0', name: 'postgresql', read: true, version: '1.0.0' }, adapters: [{ adapter: 'cloudnativepg', at: 'adapter', ref: 'oci://r/cnpg@sha256:a', conformance: { state: 'conformant' } }], resources: { total: 0, items: [] }, portability: { portable: 0, nonPortable: 0, items: [] } };

// every dialog that plans, each with a ParameterRequired at a path it draws no field for: the field shows up on that screen
it('maps every ParameterRequired path a plan returns to a field on the screen that raised it', async () => {
  for (const path of ['adapterValues.region', 'adapters.prod.values.subnetGroup', 'adapterValues.securityGroups']) {
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValueOnce({ kind: 'offering', declarations: '', refusals: [required(path)] } as never)
      .mockResolvedValueOnce({ kind: 'offering', declarations: 'x', intentDigest: 'sha256:b', refusals: [] } as never);
    frame();
    const t = at(ImplEdit as never, { impl, name: 'postgresql' });
    t.querySelector<HTMLButtonElement>('[data-bind-edit="default"]')!.click(); await settle();
    type(document.querySelector<HTMLInputElement>('[role=dialog] [data-bind-ref="default"]')!, 'oci://r/aws-rds@sha256:a');
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.click(); await settle();
    const f = document.querySelector<HTMLInputElement>(`[role=dialog] [data-path="${path}"]`);
    expect(f, `${path} has a field in Change the adapter`).not.toBeNull();
    expect(document.querySelector('[role=dialog] .callout.err'), 'the refusal reads as the field, not as a code').toBeNull();
    type(f!, 'eu-west-1');
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.click(); await settle();
    expect(plan).toHaveBeenLastCalledWith({ kind: 'offering', name: 'postgresql', edit: { adapter: 'oci://r/aws-rds@sha256:a', [path]: 'eu-west-1' } });
    expect(document.querySelector('[role=dialog] [data-cf-publish]')).not.toBeNull();
    apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks();
  }
});

const DET = { producer: 'r/producers/aws:1.0.0@sha256:a', name: 'provider-aws', version: '1.0.0', type: 'provider', package: 'xpkg.upbound.io/upbound/provider-aws@sha256:b', signer: 'oidc:alice@x', usedBy: ['postgresql'], level: 'platform', asOf: '', completeness: 'complete',
  clusters: [{ member: 'hub', state: 'installed', next: '', prompt: '', identity: { member: 'hub', cloud: 'aws', source: 'IRSA', account: '123456789012', principal: 'arn:aws:iam::123456789012:role/p', policy: { Statement: [{ Resource: 'arn:aws:rds:eu-west-1:123456789012:db:*' }] }, providerConfig: 'kind: ProviderConfig', snippets: { Terraform: '', CLI: '', Export: '' }, check: 'pacto block test' } }] };

it('draws the field the identity plan requires, and the policy follows the Role ARN as typed', async () => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'producer', name: 'provider-aws', ref: DET.producer }] } as never);
  vi.spyOn(api, 'blockGet').mockResolvedValue({ install: DET } as never);
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { uid: 'h', name: 'hub' }, clusters: [] } as never);
  vi.spyOn(api, 'audit').mockResolvedValue({ events: [], total: 0 } as never);
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValueOnce({ kind: 'producer', declarations: '', refusals: [required('package')] } as never)
    .mockResolvedValueOnce({ kind: 'producer', declarations: 'kind: Producer', intentDigest: 'sha256:p', refusals: [] } as never);
  frame();
  const g = at(Producers as never); await settle();
  expect(g.querySelector('.ci-pol')!.getAttribute('data-ci-account')).toBe('123456789012');
  type(g.querySelector<HTMLInputElement>('[data-ci="arn"]')!, 'arn:aws:iam::999999999999:role/p');
  g.querySelector<HTMLButtonElement>('.ci-pol [data-code]')!.click();
  const policy = ui.dialog?.kind === 'code' ? ui.dialog.code.files[0].text : '';
  expect(policy, 'the policy sits behind Code').toContain('arn:aws:rds:eu-west-1:999999999999:db:*');
  expect(policy).not.toContain('123456789012');
  ui.dialog = null;
  g.querySelector<HTMLButtonElement>('.ci-box [data-cf-review]')!.click(); await settle();
  const f = g.querySelector<HTMLInputElement>('[data-path="package"]');
  expect(f, 'the plan asked for a package: the identity section draws its field').not.toBeNull();
  type(f!, DET.package);
  g.querySelector<HTMLButtonElement>('.ci-box [data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'provider-aws', values: { package: DET.package, identity: [{ member: 'hub', cloud: 'aws', source: 'IRSA', principal: 'arn:aws:iam::999999999999:role/p' }] } });
  expect([accountOf('arn:aws:iam::210987654321:role/x'), accountOf('sa@p.iam.gserviceaccount.com'), withAccount({ a: '1-1' }, '1', '2'), withAccount({ a: 1 }, '', '2')]).toEqual(['210987654321', '', { a: '2-2' }, { a: 1 }]);
});
