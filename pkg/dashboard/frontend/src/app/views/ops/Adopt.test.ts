// A touched Application, Kustomization or HelmRelease: an observed one plans Adopt, an adopted one plans another step or
// hands off its release in Git (#600 M13c2).
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import Adopt from './Adopt.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
const mountIt = (adopted: boolean) => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(Adopt, { target: g, props: { kind: 'Kustomization', name: 'pay', namespace: 'flux-system', adopted } }));
  flushSync();
  return g;
};

it('plans adopting an observed object at the gate', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'adoption', declarations: 'pacto.trianalab.io/gate: impact\n', refusals: [] } as never);
  mountIt(false).querySelector<HTMLButtonElement>('[data-adopt="Kustomization/pay"]')!.click(); await settle();
  q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'adoption', name: 'pay', values: { kind: 'Kustomization', namespace: 'flux-system', step: 'gate' } });
  expect(q('pre.code').textContent).toContain('gate: impact');
  expect(q('[data-cf-who]').textContent, 'it ends in Git').toContain('Pacto publishes no adoption');
  expect(document.querySelector('[role=dialog] [data-cf-publish]'), 'nothing publishes').toBeNull();
});

it('changes the step of an adopted object and hands off its release', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'adoption', declarations: 'x', refusals: [] } as never);
  const g = mountIt(true);
  g.querySelector<HTMLButtonElement>('[data-adedit]')!.click(); await settle();
  const sel = q<HTMLSelectElement>('[data-adstep]'); sel.value = 'oci'; sel.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
  q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'adoption', name: 'pay', values: { kind: 'Kustomization', namespace: 'flux-system', step: 'oci' } });
  ui.dialog = null; flushSync();
  g.querySelector<HTMLButtonElement>('[data-adrelease]')!.click(); await settle();
  expect(q('.lede').textContent).toContain('remove the annotations');
  expect(q<HTMLAnchorElement>('[data-adfollow]').getAttribute('href')).toBe('#/delivery');
});
