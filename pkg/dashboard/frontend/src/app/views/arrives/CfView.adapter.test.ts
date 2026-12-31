// R12-09 (RC05): the offer wizard's adapter values (goal=offer, step 3): filling every value the adapter needs turns Continue
// on as it is typed, and the footer stops asking for them; an empty one keeps Continue off, and Go to it focuses the empty
// field, never one already filled.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';
const AD = 'oci://reg/adapters/postgresql-aws-rds:1.1.0@sha256:bb';
const schema = { type: 'object', properties: { region: { type: 'string', 'x-pacto-owner': 'platform' }, securityGroups: { type: 'string', 'x-pacto-owner': 'platform' }, subnetGroup: { type: 'string', 'x-pacto-owner': 'platform' } } };
// the field check (POST /api/field-check: the name, the version, the owner) and the draft's plan as it is typed (R16-08:
// POST /api/block/plan) answer no refusal, as for values that hold
vi.mock('../../../lib/api.ts', () => ({ api: new Proxy({}, { get: (_t, k) => (k === 'blockGet' ? async () => ({ inputSchema: schema }) : k === 'fieldCheck' ? async () => ({ refusals: [] }) : k === 'blockPlan' ? async () => ({ kind: 'offering', intentDigest: 'sha256:p', refusals: [] }) : () => new Promise(() => {})) }) }));
vi.mock('../../data/api/canonical.ts', async (orig) => ({ ...(await orig<object>()), interfaceStart: async () => ({ ref: 'oci://reg/interfaces/postgresql:1.0.0@sha256:aa', adapters: [{ ref: AD, label: 'AWS RDS' }] }) }));
const { default: CfView } = await import('./CfView.svelte');
const { CF_GOALS, cfNew } = await import('../../data/api/arrives.ts');
const { save } = await import('../../data/draftStore.ts');

// a field check answers after CHECK_MS
const settle = async () => { await checksIdle(); for (let i = 0; i < 8; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('R12-09: Continue follows the adapter values as they are typed, and Go to it lands on the empty one', async () => {
  save('wizard', 'offer', { ...cfNew('offer'), name: 'pg-small', version: '0.1.0', owner: 'team-platform', pick: { src: 'iface', id: 'postgresql', title: 'PostgreSQL', params: [] } as never, ifaceRef: 'oci://reg/interfaces/postgresql:1.0.0@sha256:aa', adapters: { '': AD } }, { base: { rev: '' }, source: 'new' });
  location.hash = '#/build/new?goal=offer&step=3';
  app = mount(CfView, { target: document.body, props: { goal: CF_GOALS.find((x) => x[0] === 'offer')!, step: 3 } });
  await settle();
  const next = () => document.querySelector<HTMLElement>('[data-cfnext="3"]')!;
  const off = () => next().getAttribute('aria-disabled') === 'true' || (next() as HTMLButtonElement).disabled;
  expect(document.querySelector('[name="ad.region"]'), 'the adapter form draws').not.toBeNull();
  expect(off()).toBe(true);
  const type = async (k: string, v: string) => { const i = document.querySelector<HTMLInputElement>(`[name="ad.${k}"]`)!; i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); await settle(); };
  await type('region', 'eu-west-1');
  await type('securityGroups', 'sg-1234abcd');
  document.querySelector<HTMLButtonElement>('[data-cf-goto]')!.click();
  expect((document.activeElement as HTMLInputElement | null)?.name).toBe('ad.subnetGroup');
  await type('subnetGroup', 'db-subnets');
  expect(off(), 'every value typed: Continue is on').toBe(false);
  expect(document.querySelector('[data-cf-goto]')).toBeNull();
});

// R15-forms (a11y): the adapter every environment binds states its invalidity from the step's one validation result
// (required(), use:form), and what the step holds is kept in the one draft store as it is typed (H5: no opt-out), so moving between the
// wizard's steps asks nothing
it('the adapter select is aria-invalid from the step\'s one result, and moving between steps asks nothing', async () => {
  const { unsavedWhy } = await import('../../kit/keep.ts');
  const ask = vi.spyOn(window, 'confirm').mockReturnValue(false);
  save('wizard', 'offer', { ...cfNew('offer'), name: 'pg-small', version: '0.1.0', owner: 'team-platform', pick: { src: 'iface', id: 'postgresql', title: 'PostgreSQL', params: [] } as never, ifaceRef: 'oci://reg/interfaces/postgresql:1.0.0@sha256:aa', adapters: {} }, { base: { rev: '' }, source: 'new' });
  location.hash = '#/build/new?goal=offer&step=3';
  app = mount(CfView, { target: document.body, props: { goal: CF_GOALS.find((x) => x[0] === 'offer')!, step: 3 } });
  await settle();
  const sel = () => document.querySelector<HTMLSelectElement>('[data-cfadapter="default"]')!;
  expect(sel().getAttribute('aria-invalid'), 'nothing tried yet').toBeNull();
  sel().dispatchEvent(new FocusEvent('blur')); await settle();
  expect(sel().getAttribute('aria-invalid'), 'left with no adapter').toBe('true');
  expect(document.getElementById('cf-e-adapter')!.textContent).toContain('Give the adapter that builds postgresql in every environment.');
  sel().value = AD; sel().dispatchEvent(new Event('change', { bubbles: true })); await settle();
  expect(sel().getAttribute('aria-invalid')).toBeNull();
  const i = document.querySelector<HTMLInputElement>('[name="ad.region"]')!;
  i.focus(); i.value = 'eu-west-1'; i.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(unsavedWhy(), 'what the step holds is kept in the draft').toBe('');
  const from = location.href;
  history.replaceState(null, '', '#/build/new?goal=offer&step=2');
  window.dispatchEvent(new HashChangeEvent('hashchange', { oldURL: from, newURL: location.href }));
  expect(ask).not.toHaveBeenCalled();
  expect(location.hash).toBe('#/build/new?goal=offer&step=2');
  ask.mockRestore();
});
