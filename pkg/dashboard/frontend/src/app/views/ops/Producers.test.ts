// The producers Pacto installs: Install a producer and Edit plan the values set over the newest declaration and publish
// the plan reviewed; Remove plans the delete (#600 M13c2). A list Pacto could not read is unknown.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import Producers from './Producers.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const set = (el: HTMLInputElement | HTMLTextAreaElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); };
const frame = () => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  return g;
};
const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;

it('installs, edits and removes a producer through plans', async () => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'producer', name: 'cnpg', ref: 'r/producers/cnpg:1.0.0@sha256:a' }] } as never);
  vi.spyOn(api, 'blockGet').mockResolvedValue({ declarations: 'kind: Producer\nname: cnpg\n' } as never);
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'producer', declarations: 'kind: Producer\n', intentDigest: 'sha256:p', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'r/producers/cnpg:1.1.0', draft: false } as never);
  const g = frame();
  apps.push(mount(Producers, { target: g })); await settle();
  expect(g.textContent).toContain('cnpg');
  g.querySelector<HTMLButtonElement>('[data-predit="cnpg"]')!.click(); await settle();
  expect(q('details pre.code').textContent).toContain('name: cnpg');
  set(q<HTMLTextAreaElement>('[data-prf="values"]'), '{"package": "oci://r/cnpg:1.1.0"}'); flushSync();
  q<HTMLButtonElement>('[data-prplan]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'producer', name: 'cnpg', values: { package: 'oci://r/cnpg:1.1.0' } });
  q<HTMLButtonElement>('[data-prpub]').click(); await settle();
  expect(pub).toHaveBeenCalledWith({ kind: 'producer', name: 'cnpg', values: { package: 'oci://r/cnpg:1.1.0' }, intentDigest: 'sha256:p' });
  ui.dialog = null; flushSync();
  g.querySelector<HTMLButtonElement>('[data-prinstall]')!.click(); await settle();
  expect(q<HTMLButtonElement>('[data-prplan]').disabled).toBe(true);
  set(q<HTMLInputElement>('[data-prf="name"]'), 'aws'); flushSync();
  q<HTMLButtonElement>('[data-prplan]').click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'aws', values: { type: 'provider', package: '' } });
  ui.dialog = null; flushSync();
  g.querySelector<HTMLButtonElement>('[data-del="producer:cnpg"]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'cnpg', action: 'delete' });
});

it('says the producers are unknown when Pacto could not list them', async () => {
  vi.spyOn(api, 'blockList').mockRejectedValue(new Error('registry down'));
  const g = frame();
  apps.push(mount(Producers, { target: g })); await settle();
  expect(g.textContent).toContain('The producers Pacto installs are unknown: registry down.');
});
