// cold test 13 C6: publishing a new version says it replaces the decision still waiting on an older one
import { it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick, createRawSnippet } from 'svelte';

vi.mock('../data/attention.svelte.ts', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../data/attention.svelte.ts')>()),
  attention: () => ({ decide: [
    { svc: 'pay', ver: '1.8.0', env: 'prod', acts: [['approve:ns/op-1', 'Approve']] },
    { svc: 'pay', ver: '1.7.0', env: 'test', acts: [['hold:ns/op-0', 'Reject']], newer: '1.8.0' },
    { svc: 'other', ver: '2.0.0', env: 'prod', acts: [['approve:ns/op-2', 'Approve']] },
  ] }),
}));
const { default: ChangeFlow } = await import('./ChangeFlow.svelte');
const { createBlockFlow } = await import('../data/blockFlow.svelte.ts');
const { api } = await import('../../lib/api.ts');

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('names the waiting decision a publish replaces, once, and only its own service\'s live one', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
  const flow = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: { 'service.summary': 's' } }]);
  const d = document.createElement('div'); document.body.append(d);
  apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'service', name: 'pay', home: '#/services/pay', edit: createRawSnippet(() => ({ render: () => '<p>form</p>' })), sentences: [{ text: 'Summary: s' }] } }));
  flushSync();
  d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(d.querySelector('[data-cf-replaces]')!.textContent).toBe('Publishing replaces the decision waiting on 1.8.0 to prod: it stays listed as replaced, with no Approve.');
});

// R17-08 (RC64): a removal's Review says the data it deletes, from the plan alone (plan.destroys), and says nothing of it
// when the plan names none
it('a removal says the data stores it deletes, from plan.destroys only', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'subscriptions', declarations: 'x: 1\n', intentDigest: 'sha256:r', destroys: [{ configuration: 'database', offering: 'postgresql' }, { configuration: 'reports', offering: 'postgresql' }] } as never);
  const flow = createBlockFlow(() => [{ kind: 'service', name: 'subscriptions', action: 'retire', version: '1.0.0' }]);
  const d = document.createElement('div'); document.body.append(d);
  apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'service', name: 'subscriptions', home: '#/services/subscriptions', edit: createRawSnippet(() => ({ render: () => '<p>form</p>' })), sentences: [{ text: 'Retire 1.0.0' }] } }));
  flushSync();
  d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(d.querySelector('[data-cf-destroys]')!.textContent).toBe('Removing it deletes the postgresql data of database and the postgresql data of reports: the data in them is gone once the removal is published.');
  // R18-07 (RC64): its primary control names what it does, Remove, drawn as the destructive action, never Publish
  const go = d.querySelector('[data-cf-publish]')!;
  expect(go.textContent).toMatch(/^Remove /);
  expect(go.className).toContain('danger');
});
it('a change whose plan names no data store says nothing it deletes', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
  const flow = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: { 'service.summary': 's' } }]);
  const d = document.createElement('div'); document.body.append(d);
  apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'service', name: 'pay', home: '#/services/pay', edit: createRawSnippet(() => ({ render: () => '<p>form</p>' })), sentences: [{ text: 'Summary: s' }] } }));
  flushSync();
  d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(d.querySelector('[data-cf-destroys]')).toBeNull();
});
