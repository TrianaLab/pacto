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
  const nm = g.querySelector<HTMLInputElement>('input[aria-required="true"]')!; nm.value = 'orders-api'; nm.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  const ta = g.querySelector<HTMLTextAreaElement>('[data-gpvars]')!;
  ta.value = 'replicas=9'; ta.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  g.querySelector<HTMLButtonElement>('[data-gpub]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ variables: { replicas: 9 } }));
  expect(g.querySelector('[data-refusal]')!.getAttribute('data-code')).toBe('ParameterOutOfRange');
  expect(g.querySelector('[data-refusal]')!.textContent, 'cold test 11: no raw code shown').not.toContain('ParameterOutOfRange');
  expect(accept).not.toHaveBeenCalled();
});

it('reads in plain words: required and optional fields, no unknown signature, what it comes with (cold test 2, C11)', async () => {
  const gp = { d: { entity: { key: 'acme/http-service', label: 'http-service', kind: 'service' }, service: { currentRevision: { version: '1.2.0' }, template: { signature: { status: 'unknown' }, requirements: { items: [{ offering: 'postgresql' }] } } } }, contract: '' };
  const r = route('#/golden-paths/http-service/create');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewCreateService, { target: g, props: { gp: gp as never, name: 'http-service', route: r.route as Route } }));
  await settle();
  const text = g.textContent ?? '';
  for (const w of ['signature Unknown', 'ladder', 'platform map', 'right to create']) expect(text, w).not.toContain(w);
  const labels = [...g.querySelectorAll('.form label > span')].map((x) => x.textContent?.trim());
  expect(labels).toEqual(expect.arrayContaining(['Name (required)', 'Repository (optional)']));
  const repo = [...g.querySelectorAll<HTMLInputElement>('.form input')].find((i) => i.closest('label')?.textContent?.includes('Repository'))!;
  expect(repo.placeholder).toMatch(/registry\.example\.com\/\S+\/orders-api/);
  // cold test 3, M24: the name starts empty with an example that reads as one, and the ladder note is no fourth column
  const nm = g.querySelector<HTMLInputElement>('input[aria-required="true"]')!;
  expect([nm.value, nm.placeholder]).toEqual(['', 'e.g. orders-api']);
  expect(g.querySelector('.form .gp-ladder'), 'the environments note sits under the form, not in its grid').toBeNull();
  expect(g.querySelector('.gp-ladder')).not.toBeNull();
  expect(g.querySelector('[data-gp-comes]')?.textContent).toMatch(/postgresql/);
});

it('C11: what the golden path comes with is an option the person sees and turns off before creating', async () => {
  const plan = vi.spyOn(api, 'fleetCreateService').mockResolvedValue({ refusal: { code: 'X', path: 'p', message: 'stop' }, refusals: [] } as never);
  const gp = { d: { entity: { key: 'acme/http-service', label: 'http-service', kind: 'service' }, service: { currentRevision: { version: '1.2.0' }, template: { requirements: { items: [{ offering: 'postgresql' }] } } } }, contract: '' };
  const r = route('#/golden-paths/http-service/create');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewCreateService, { target: g, props: { gp: gp as never, name: 'http-service', route: r.route as Route } }));
  await settle();
  const nm = g.querySelector<HTMLInputElement>('input[aria-required="true"]')!; nm.value = 'orders-api'; nm.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  const box = g.querySelector<HTMLInputElement>('[data-gp-comes] input[type=checkbox][data-gp-keep="postgresql"]')!;
  expect(box.checked, 'on by default').toBe(true);
  expect(box.closest('label')?.textContent).toContain('postgresql');
  g.querySelector<HTMLButtonElement>('[data-gpub]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith(expect.not.objectContaining({ without: expect.anything() }));
  box.click(); flushSync();
  g.querySelector<HTMLButtonElement>('[data-gpub]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith(expect.objectContaining({ without: ['postgresql'] }));
});

it('keeps Publish disabled with its reason beside it until the name is valid (path coverage, root cause 2)', async () => {
  const plan = vi.spyOn(api, 'fleetCreateService');
  const gp = { d: { entity: { key: 'acme/http-service', label: 'http-service', kind: 'service' }, service: { currentRevision: { version: '1.0.0' }, template: { requirements: { items: [] } } } }, contract: '' };
  const r = route('#/golden-paths/http-service/create');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewCreateService, { target: g, props: { gp: gp as never, name: 'http-service', route: r.route as Route } }));
  await settle();
  const pub = g.querySelector<HTMLButtonElement>('[data-gpub]')!;
  expect(pub.disabled).toBe(true);
  expect(document.getElementById(pub.getAttribute('aria-describedby')!)?.textContent).toBe('Name the new service');
  pub.click(); await settle();
  expect(plan).not.toHaveBeenCalled();
  const nm = g.querySelector<HTMLInputElement>('input[aria-required="true"]')!; nm.value = 'orders-api'; nm.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(pub.disabled).toBe(false);
  expect(pub.hasAttribute('aria-describedby')).toBe(false);
});
