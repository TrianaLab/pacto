// R12-09 (RC05): the offer wizard's adapter values (goal=offer, step 3): filling every value the adapter needs turns Continue
// on as it is typed, and the footer stops asking for them; an empty one keeps Continue off, and Go to it focuses the empty
// field, never one already filled.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
const AD = 'oci://reg/adapters/postgresql-aws-rds:1.1.0@sha256:bb';
const schema = { type: 'object', properties: { region: { type: 'string', 'x-pacto-owner': 'platform' }, securityGroups: { type: 'string', 'x-pacto-owner': 'platform' }, subnetGroup: { type: 'string', 'x-pacto-owner': 'platform' } } };
// the field check (POST /api/field-check: the name, the version, the owner) answers no refusal, as for values that hold
vi.mock('../../../lib/api.ts', () => ({ api: new Proxy({}, { get: (_t, k) => (k === 'blockGet' ? async () => ({ inputSchema: schema }) : k === 'fieldCheck' ? async () => ({ refusals: [] }) : () => new Promise(() => {})) }) }));
vi.mock('../../data/api/canonical.ts', async (orig) => ({ ...(await orig<object>()), interfaceStart: async () => ({ ref: 'oci://reg/interfaces/postgresql:1.0.0@sha256:aa', adapters: [{ ref: AD, label: 'AWS RDS' }] }) }));
const { default: CfView } = await import('./CfView.svelte');
const { CF_GOALS, cfNew } = await import('../../data/api/arrives.ts');
const { save } = await import('../../data/draftStore.ts');

// a field check answers after CHECK_MS
const settle = async () => { await new Promise((r) => setTimeout(r, 260)); for (let i = 0; i < 8; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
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
