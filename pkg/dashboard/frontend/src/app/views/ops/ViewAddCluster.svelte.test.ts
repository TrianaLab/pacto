// unified audit round 1, U42 (RC37): Add a cluster lists each cluster once, and every command it shows is complete:
// for every member state and every typed name, no command a person may copy carries a <placeholder>.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ViewAddCluster from './ViewAddCluster.svelte';
import { route } from '../../router.ts';
import { session } from '../../../lib/session.svelte.ts';
import type { Route } from '../../router.ts';
import { api } from '../../../lib/api.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const at = (h: string) => { location.hash = h; return (route(h) as { route: Route }).route; };
const srcOf = (members: object[]) => ({ providers: { meta: { clusters: [] } }, clusters: { hub: { name: 'hub' }, repository: 'reg.example/pacto-targets', clusters: members, candidates: [{ name: 'ap-dev', displayName: 'ap-dev', source: 'argocd', match: 'unmatched' }, { name: 'eu-qa', source: 'flux', match: 'unmatched' }] } }) as never;

for (const [state, members] of [['none', []], ['pending', [{ uid: 'u-1', name: 'ap-dev', state: 'pending', keyID: 'abc' }]], ['joined', [{ uid: 'u-1', name: 'ap-dev', state: 'approved', status: 'available' }]]] as const) {
  for (const h of ['#/build/path/clusters/add', '#/build/path/clusters/add?how=found&cl=ap-dev', '#/build/path/clusters/add?nm=eu-staging']) {
    it(`${state} at ${h}`, () => {
      session.loaded = true;
      app = mount(ViewAddCluster, { target: document.body, props: { src: srcOf([...members]), install: { argocd: null, flux: null }, route: at(h) } });
      flushSync();
      for (const pre of document.querySelectorAll('pre.code')) expect(pre.textContent, pre.getAttribute('aria-label') ?? '').not.toMatch(/<[a-z][\w-]*>/i);
      const found = [...document.querySelectorAll('#ac-a ~ ul li .t1')].map((x) => x.textContent);
      expect(found.includes('ap-dev')).toBe(state === 'none');
      // R7-16 (RC37): the pending member is approved here, its one home: the lifecycle's Approve, never a link to another page
      if (state === 'pending' && h.includes('cl=ap-dev')) { expect(document.querySelector('.join-st [data-clact="approve"]')).not.toBeNull(); expect(document.querySelector('.join-st a[href^="#/clusters/"]')).toBeNull(); }
      // every member row opens: a pending one here, to approve it
      if (state === 'pending') expect(document.querySelector('[data-cl-approve-here="ap-dev"]')).not.toBeNull();
    });
  }
}

// round 3 W04/W05 (RC05, RC52): one validation result drives Copy and I ran it; nothing is prefilled; a name that arrives
// by the address replaces what was typed; a view-only person sees Approve off with its reason
// R15-forms: the name's verdict is the server's name rule (POST /api/field-check), answered here as the server answers
it('R5-12: an empty or invalid name draws no command, no Copy and no cluster calling home; the reason stands once, at the field', async () => {
  const check = vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.value === 'payments-asia-1' ? [] : [{ code: 'NameInvalid', path: b.path ?? 'value', message: `"${b.value}" is no cluster name: use lower-case letters, digits and dashes, starting and ending with a letter or digit` }] }) as never);
  session.loaded = true;
  app = mount(ViewAddCluster, { target: document.body, props: { src: srcOf([]), install: { argocd: null, flux: null }, route: at('#/build/path/clusters/add') } });
  flushSync();
  const inp = document.querySelector<HTMLInputElement>('[data-f="nm"]')!;
  const copy = () => document.querySelector<HTMLButtonElement>('[data-copy-install]');
  expect(inp.value).toBe('');
  expect(inp.placeholder).toBe('eu-staging');
  expect(copy()).toBeNull();
  expect(document.querySelector('[data-install-wait]')).not.toBeNull();
  for (const [val, ok] of [['Bad Name!', false], ['Payments Asia_1', false], ['payments-asia-1', true]] as const) {
    inp.value = val; inp.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    await checksIdle(); for (let i = 0; i < 5; i++) await Promise.resolve(); flushSync();
    expect(check).toHaveBeenLastCalledWith({ rule: 'name', what: 'cluster', value: val, path: 'nm', new: true });
    expect(!!copy(), val).toBe(ok);
    expect(!!document.querySelector('[data-install-cmd]'), val).toBe(ok);
    if (!ok) expect(document.body.textContent, val).not.toContain(`Once ${val} calls home`);
    if (!ok) {
      const msgs = [...document.querySelectorAll('.ferr:not([hidden]), [data-act-why], [data-form-why]')].map((x) => x.textContent?.trim()).filter((t) => t && /lower-case/.test(t));
      check.mock.calls.length; // the message is the server's, said once
      expect(msgs, val).toHaveLength(1);
    }
    if (ok) expect(document.querySelector('[aria-label="Member install command"]')!.textContent).toContain('--kube-context payments-asia-1 --namespace');
  }
  vi.restoreAllMocks();
});
it('W05: a name arriving by a hash change replaces the typed one', () => {
  session.loaded = true;
  const props = $state({ src: srcOf([]), install: { argocd: null, flux: null }, route: at('#/build/path/clusters/add') });
  app = mount(ViewAddCluster, { target: document.body, props });
  flushSync();
  const inp = document.querySelector<HTMLInputElement>('[data-f="nm"]')!;
  inp.value = 'typed-one'; inp.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  props.route = at('#/build/path/clusters/add?nm=from-link');
  flushSync();
  expect(document.querySelector<HTMLInputElement>('[data-f="nm"]')!.value).toBe('from-link');
});

// R6-27 (RC37): a cluster already in the fleet is not offered its install again; typing its name shows the server's name
// rule refusing it as taken (R15-forms: the hub's members are judged by the field check, never here)
it('R6-27: an installed member draws no install command, and its name typed again is flagged', async () => {
  session.loaded = true;
  const check = vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.value === 'ap-dev' ? [{ code: 'NameTaken', path: b.path ?? 'value', message: 'ap-dev already names another cluster: pick a new name' }] : [] }) as never);
  app = mount(ViewAddCluster, { target: document.body, props: { src: srcOf([{ uid: 'u-1', name: 'ap-dev', state: 'pending', keyID: 'abc' }]), install: { argocd: null, flux: null }, route: at('#/build/path/clusters/add?cl=ap-dev') } });
  flushSync();
  expect(document.querySelector<HTMLInputElement>('[data-f="nm"]')!.value).toBe('');
  expect(document.querySelector('[data-install-cmd]')).toBeNull();
  const inp = document.querySelector<HTMLInputElement>('[data-f="nm"]')!;
  inp.value = 'ap-dev'; inp.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(document.querySelector('[data-install-cmd]')).toBeNull();
  await checksIdle(); flushSync();
  expect(check).toHaveBeenLastCalledWith(expect.objectContaining({ rule: 'name', what: 'cluster', value: 'ap-dev', new: true }));
  expect(document.body.textContent).toContain('ap-dev already names another cluster');
  check.mockRestore();
});

// R13-03 (RC02): a stepper shows only real progress: a ?cl= address with no served join request (even a name no cluster
// has) ticks no step, so "Requested" is never claimed beside a Join nobody asked for
it('R13-03: ?cl= alone ticks no join step; a served pending member ticks Requested and Member installed', () => {
  session.loaded = true;
  app = mount(ViewAddCluster, { target: document.body, props: { src: srcOf([]), install: { argocd: null, flux: null }, route: at('#/build/path/clusters/add?cl=no-such') } });
  flushSync();
  const steps = () => [...document.querySelectorAll('.join-life li')].map((l) => l.textContent);
  expect(steps()).toEqual(['Requested', 'Member installed', 'Approved', 'Joined']);
  expect(document.querySelector('.join-life li[aria-current=step]')!.textContent).toBe('Requested');
  unmount(app); app = undefined; document.body.innerHTML = '';
  app = mount(ViewAddCluster, { target: document.body, props: { src: srcOf([{ uid: 'u-1', name: 'ap-dev', state: 'pending', keyID: 'abc' }]), install: { argocd: null, flux: null }, route: at('#/build/path/clusters/add?cl=ap-dev') } });
  flushSync();
  expect(steps()).toEqual(['✓ Requested', '✓ Member installed', 'Approved', 'Joined']);
});

// R11-30 (RC05): the member's name and the kubeconfig context helm installs into are two fields: empty context uses the
// name; a typed context goes into --kube-context and the approve-later sentence, never into the address
it('R11-30: the kubeconfig context is its own field, defaulting to the name and kept out of the address', async () => {
  session.loaded = true;
  vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
  app = mount(ViewAddCluster, { target: document.body, props: { src: srcOf([]), install: { argocd: null, flux: null }, route: at('#/build/path/clusters/add?nm=eu-staging') } });
  flushSync();
  await checksIdle(); for (let i = 0; i < 5; i++) await Promise.resolve(); flushSync();
  const cmd = () => document.querySelector('[data-install-cmd]')!.textContent;
  expect(cmd()).toContain('--kube-context eu-staging --namespace');
  const ctx = document.querySelector<HTMLInputElement>('[data-cl-ctx]')!;
  expect(ctx.hasAttribute('data-f')).toBe(false);
  ctx.value = 'kind-eu'; ctx.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(cmd()).toContain('--kube-context kind-eu --namespace');
  expect(document.querySelector('[data-approve-later]')!.textContent).toContain('kubeconfig context kind-eu; Pacto names the member eu-staging');
  expect(location.hash).not.toContain('kind-eu');
  vi.restoreAllMocks();
});

// rule 7 pristine (R18 facts combo empty): the name the page fills in from the cluster it waits on is checked as that
// cluster's own, never refused as taken by its own join before anything was typed
it('the cluster the page waits on fills the name without refusing it as taken', async () => {
  session.loaded = true;
  const check = vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.value === 'ap-dev' && b.new ? [{ code: 'NameTaken', path: b.path ?? 'value', message: 'Another cluster is called ap-dev already: pick a new name.' }] : [] }) as never);
  app = mount(ViewAddCluster, { target: document.body, props: { src: srcOf([]), install: { argocd: null, flux: null }, route: at('#/build/path/clusters/add?cl=ap-dev') } });
  flushSync(); await checksIdle(); flushSync();
  expect(check).toHaveBeenLastCalledWith(expect.objectContaining({ value: 'ap-dev' }));
  expect(check.mock.lastCall?.[0]).not.toHaveProperty('new');
  expect(document.querySelector('[data-f="nm"][aria-invalid="true"]')).toBeNull();
  expect(document.body.textContent).not.toContain('Another cluster is called ap-dev');
  check.mockRestore();
});
