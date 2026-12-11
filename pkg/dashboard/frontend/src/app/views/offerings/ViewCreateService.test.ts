// The conformance table's form column for the template variable out of range row (pkg/block/testdata/conformance.yaml,
// #600 M15r): Create service sends the template variables typed under Template variables, and the plan's
// ParameterOutOfRange refusal shows with its code; nothing is written.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewCreateService from './ViewCreateService.svelte';
import { route } from '../../router.ts';
import { api } from '../../../lib/api.ts';
import type { Route } from '../../router.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('sends the template variables and shows the plan\'s ParameterOutOfRange refusal', async () => {
  const plan = vi.spyOn(api, 'fleetCreateService').mockResolvedValue({ refusal: { code: 'ParameterOutOfRange', path: 'variables.replicas', message: 'replicas 9 is above the maximum 5' }, refusals: [] } as never);
  const accept = vi.spyOn(api, 'fleetCreateServiceAccept');
  const gp = { d: { entity: { key: 'acme/http-service', label: 'http-service', kind: 'service' }, service: { currentRevision: { version: '1.0.0' }, template: { requirements: { items: [] } } } }, contract: '' };
  const r = route('#/golden-paths/http-service/create');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewCreateService, { target: g, props: { gp: gp as never, name: 'http-service', route: r.route as Route } }));
  await settle();
  const ta = g.querySelector<HTMLTextAreaElement>('[data-gpvars]')!;
  ta.value = 'replicas=9'; ta.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  g.querySelector<HTMLButtonElement>('[data-gpub]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ variables: { replicas: 9 } }));
  expect(g.querySelector('[role=alert] b.mono')!.textContent).toBe('ParameterOutOfRange');
  expect(accept).not.toHaveBeenCalled();
});
