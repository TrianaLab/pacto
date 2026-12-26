// The conformance table's form column for the applier overlap row (pkg/block/testdata/conformance.yaml, #600 M15r):
// Connect plans the source block through the kernel, and a Flux source over a namespace an Argo CD source already claims
// shows the plan's ApplierOverlap refusal with its code, with no Publish.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewConnect from './ViewConnect.svelte';
import { route } from '../../router.ts';
import { api } from '../../../lib/api.ts';
import type { Route } from '../../router.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('shows the plan\'s ApplierOverlap refusal on Review and publish', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'ApplierOverlap', path: 'values.namespace', message: 'argocd already applies eu-prod/payments' }] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/sources/connect?kind=flux&step=3&scl=eu-prod&sns=payments');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'source' }));
  // the one Review and publish (ChangeFlow) says the refusal with its code and keeps Publish off beside it
  expect(document.querySelector('[data-tri="Problem"]')!.getAttribute('data-code')).toBe('ApplierOverlap');
  expect(document.querySelector<HTMLButtonElement>('[data-cf-publish]')!.disabled).toBe(true);
});

it('opens Review and publish only once the choices pass: the stepper says why and the address stays on Choices (path coverage, root cause 2)', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/sources/connect?kind=argocd&step=3');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  expect(g.querySelector('[data-refusal]'), 'no refusal page for a step that cannot open').toBeNull();
  expect(g.querySelector('.pipe li.cur')!.textContent).toContain('Choices');
  const rev = [...g.querySelectorAll('.pipe li')].at(-1)!;
  expect(rev.querySelector('a')).toBeNull();
  expect(rev.querySelector('[aria-disabled=true]')!.getAttribute('title')).toMatch(/^Fix this before you continue: /);
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBe('true');
});

it('says what an endpoint needs in words and keeps the refusal code in data-code (raw-code, path coverage)', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/sources/connect?kind=opencost&step=2&ep=ftp://nope');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  const e = g.querySelector('#src-ep-e')!;
  expect(e.getAttribute('data-code')).toBe('ParameterOutOfRange');
  expect(e.textContent).toBe('Endpoint: use an https:// URL.');
});

// round 3 W04/W05 (RC05, RC52): the conditional Secret reference counts, the check reads each key as typed, the read-as
// choice never writes the session's as=, and Review lists the chosen values
const src0 = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
const open = async (h: string) => {
  const r = route(h);
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src0 as never, route: r.route as Route } }));
  await settle();
  return g;
};
it('W04: an empty required Secret reference blocks Review and names itself; a typed endpoint is checked before blur', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const g = await open('#/sources/connect?kind=argocd&step=2&ep=https://argo.example&auth=static');
  expect(g.querySelector('select[data-f="auth"]')).not.toBeNull();
  expect(g.querySelector('[data-f="as"]')).toBeNull();
  const next = g.querySelector('[data-next]')!;
  expect(next.getAttribute('aria-disabled')).toBe('true');
  expect(document.getElementById(next.getAttribute('aria-describedby')!)!.textContent).toContain('Secret reference');
  const sec = g.querySelector<HTMLInputElement>('[data-f="secret"]')!;
  sec.value = 'argocd-token/token'; sec.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBeNull();
  const ep = g.querySelector<HTMLInputElement>('[data-f="ep"]')!;
  ep.value = 'ftp://x'; ep.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(g.querySelector('#src-ep-e')!.textContent).toBe('Endpoint: use an https:// URL.');
});
it('W16: Review lists the chosen values', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [], intentDigest: 'sha256:x' } as never);
  const g = await open('#/sources/connect?kind=argocd&step=3&ep=https://argo.example&scl=eu-prod&sns=payments');
  const chosen = document.querySelector('.cf-sents')!.textContent!;
  expect(chosen).toContain('https://argo.example');
  expect(chosen).toContain('namespace payments');
  // R6-12: one connection is one change, said once: one sentence, one What changes, one way back
  expect(document.querySelectorAll('.cf-sents li')).toHaveLength(1);
  expect(document.querySelector('[data-cf-publish]')!.textContent).toContain('source argo');
  expect(document.querySelector('[data-cf-publish]')!.textContent).not.toMatch(/\d changes/);
  expect([...document.querySelectorAll('h2,h3,h4')].filter((h) => h.textContent === 'What changes')).toHaveLength(1);
  expect(document.querySelector('a[data-cf-keep]')!.getAttribute('href')).toMatch(/step=2/);
  expect(g.querySelectorAll('.flow-nav')).toHaveLength(0);
});
// R6-27 (RC37): a connection is named on Choices; a name a connected source holds is flagged there, before Review
it('R6-27: a typed name a connected source holds is refused at its field', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'argocd' }] } as never);
  const g = await open('#/sources/connect?kind=argocd&step=2&ep=https://argocd.example');
  const nm = g.querySelector<HTMLInputElement>('[data-f="name"]')!;
  expect(nm.value, 'proposed free of the names held').toBe('argocd-2');
  nm.value = 'argocd'; nm.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(g.querySelector('#src-name-e')!.textContent).toContain('A source named argocd is already connected');
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBe('true');
});
// R5-12 (RC05): every link the form draws carries the live input: typing a valid endpoint turns Continue on, and its href
// and the step pill open Review with that endpoint, never the address before the typing
for (const [kind, f, val] of [['argocd', 'ep', 'https://argo.example'], ['cloud', 'ep', 'aws:123456789012']] as const) {
  it(`R5-12: ${kind}: Continue and the stepper carry the typed ${f}`, async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
    const g = await open(`#/sources/connect?kind=${kind}&step=2`);
    const ep = g.querySelector<HTMLInputElement>(`[data-f="${f}"]`)!;
    ep.value = val; ep.dispatchEvent(new Event('input', { bubbles: true })); await settle();
    const next = g.querySelector<HTMLAnchorElement>('[data-next]')!;
    expect(next.getAttribute('aria-disabled')).toBeNull();
    expect(new URLSearchParams(next.getAttribute('href')!.split('?')[1]).get(f)).toBe(val);
    const pill = [...g.querySelectorAll<HTMLAnchorElement>('.pipe li a')].at(-1);
    if (pill) expect(new URLSearchParams(pill.getAttribute('href')!.split('?')[1]).get(f)).toBe(val);
  });
}

// R7-30 (RC05), the property over every source kind the connect form draws: an empty or misshapen endpoint field is named
// by its own label in its message (a Cloud account is never called an endpoint), and the message clears on a valid value
import { SRC_DOC as DOCS, connectCheck as check, EP_LABEL as LABEL } from './ops.ts';
const VALID: Record<string, string> = { url: 'https://argocd.acme.com', issuer: 'https://idp.acme.com', ref: 'ghcr.io/acme', account: 'aws:123456789012' };
it.each(Object.entries(DOCS).filter(([, d]) => d.ep))('R7-30: %s names its endpoint field by its label, and clears on a valid value', (_k, d) => {
  const key = d.ep!;
  expect(check('', key)!.msg.startsWith(`${LABEL[key]}:`)).toBe(true);
  expect(check('nope', key)!.msg.startsWith(`${LABEL[key]}:`)).toBe(true);
  expect(check(VALID[key], key)).toBeNull();
  if (key === 'account') expect(check('', key)!.msg).not.toMatch(/endpoint/i);
});
it('R7-30: the allowed hosts are said beside the endpoint before anything is typed', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  vi.spyOn(api, 'blockList').mockImplementation(((q: { kind: string }) => Promise.resolve(q.kind === 'settings' ? { blocks: [{ name: 'settings', values: { sources: { allowedHosts: ['*.acme.com', 'argocd.internal:8443'] } } }] } : { blocks: [] })) as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/sources/connect?kind=argocd&step=2');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  expect(g.querySelector('[data-src-hosts]')!.textContent).toBe('*.acme.com, argocd.internal:8443');
  expect(g.querySelector('#src-ep-e')!.hasAttribute('hidden'), 'no error before a guess').toBe(true);
});

// R8-16 (RC05): one validation result from the live input and what exists. The installation's Argo CD (an applier Data
// sources lists) holds the name argocd and claims every namespace of the hub, so the form proposes a free name, refuses a
// second applier there beside the scope, and keeps Review and publish closed until the validation has no error.
const srcArgo = { ...src0, providers: { meta: { sources: [] }, providers: [{ name: 'argocd', cluster: 'eu-prod' }] }, caps: { installation: { delivery: { appliers: [{ manager: 'argocd', mode: 'pull', provenance: 'detected', source: '' }] } } } };
const openWith = async (s: unknown, h: string) => {
  const r = route(h);
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: s as never, route: r.route as Route } }));
  await settle();
  return g;
};
// R9-07 (RC05): the overlap is the server's rule over the applier SOURCES (pkg/block/source.go claimsSame), never an
// applier Pacto only detected on a cluster: the installation's own Argo CD refuses no scope, a published argocd source
// claiming every namespace of eu-prod refuses eu-prod beside the scope with a link to edit it
it('R9-07: a detected applier refuses no scope; a published applier source refuses its own scope, with Edit beside it', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const list = vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  const g = await openWith(srcArgo, '#/sources/connect?kind=argocd&step=2&ep=https://argocd.acme.example');
  expect(g.querySelector<HTMLInputElement>('[data-f="name"]')!.value).toBe('argocd-2');
  expect(g.querySelector('#src-scl-e')!.hasAttribute('hidden'), 'a detected applier claims no namespace').toBe(true);
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBeNull();
  // typing the taken name back is refused at the name
  const n = g.querySelector<HTMLInputElement>('[data-f="name"]')!;
  n.value = 'argocd'; n.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(g.querySelector('#src-name-e')!.getAttribute('data-code')).toBe('AlreadyExists');
  list.mockResolvedValue({ blocks: [{ name: 'argo-prod', values: { type: 'argocd', cluster: 'eu-prod', namespace: '*' } }] } as never);
  const h = await openWith(srcArgo, '#/sources/connect?kind=argocd&step=2&scl=eu-prod&ep=https://argocd.acme.example');
  const e = h.querySelector('#src-scl-e')!;
  expect(e.hasAttribute('hidden')).toBe(false);
  expect(e.getAttribute('data-code')).toBe('ApplierOverlap');
  expect(e.textContent).toMatch(/^argo-prod already applies on cluster eu-prod in every namespace: one applier per cluster and namespace/);
  expect(e.querySelector('a[data-src-edit-over="argo-prod"]')!.getAttribute('href')).toMatch(/edit=1/);
  expect(h.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBe('true');
});
it('R8-16: the cloud steps follow the account the endpoint names and use the real cluster name, the reason beside the tabs', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const g = await openWith(src0, '#/sources/connect?kind=cloud&step=2&ep=aws:123456789012');
  expect(g.querySelector('[data-su-prov="aws"]')!.getAttribute('aria-pressed')).toBe('true');
  // R9-07: the provider tab names the cloud: picking another writes its prefix into the account, so the block and the
  // commands name the same cloud
  expect(g.querySelector<HTMLButtonElement>('[data-su-prov="gcp"]')!.disabled).toBe(false);
  // round 10 CI (path-graph): Generic writes no prefix, so with a cloud's account it is disabled, never a press that does nothing
  expect(g.querySelector<HTMLButtonElement>('[data-su-prov="generic"]')!.disabled).toBe(true);
  expect(g.querySelector('[data-su-why]')!.textContent).toContain('aws:123456789012');
  const cmds = [...g.querySelectorAll('.su-steps pre')].map((x) => x.textContent).join('\n');
  expect(cmds).toContain('--cluster eu-prod');
  expect(cmds).not.toContain('--cluster hub ');
  expect(cmds).not.toContain('gcloud');
  // R10-15 (RC05): step 2 offers one way to finish, Review and publish: the plan command is folded under Or from a
  // terminal, never a step of the setup panel too
  expect(cmds).not.toContain('pacto block plan');
  expect(g.querySelector('[data-su-then]')!.textContent).toContain('Review and publish');
  expect(g.querySelector('details[data-src-cli]:not([open])')).not.toBeNull();
  g.querySelector<HTMLButtonElement>('[data-su-prov="gcp"]')!.click(); await settle();
  expect(g.querySelector<HTMLInputElement>('[data-f="ep"]')!.value).toBe('gcp:123456789012');
  expect([...g.querySelectorAll('.su-steps pre')].map((x) => x.textContent).join('\n')).toContain('gcloud');
});
