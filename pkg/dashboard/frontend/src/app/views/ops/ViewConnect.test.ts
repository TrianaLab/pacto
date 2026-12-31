// The conformance table's form column for the applier overlap row (pkg/block/testdata/conformance.yaml, #600 M15r):
// Connect plans the source block through the kernel, and a Flux source over a namespace an Argo CD source already claims
// shows the plan's ApplierOverlap refusal with its code, with no Publish.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewConnect from './ViewConnect.svelte';
import { route } from '../../router.ts';
import { api, ApiError } from '../../../lib/api.ts';
import type { Route } from '../../router.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
// R15-forms: the field check (the source plan) answers after CHECK_MS, so a settle waits it out
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } await checksIdle(); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('shows the plan\'s ApplierOverlap refusal at the scope, with Review and publish closed', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'ApplierOverlap', path: 'values.namespace', message: 'argocd already applies eu-prod/payments' }] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/build/path/sources/connect?kind=flux&step=3&scl=eu-prod&sns=payments');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'source' }));
  // R15-forms: the field check is the same plan: its refusal holds the flow on Choices and says itself at the scope with
  // its code; nothing reaches Publish
  expect(g.querySelector('.pipe li.cur')!.textContent).toContain('Choices');
  expect(g.querySelector('#src-scl-e')!.getAttribute('data-code')).toBe('ApplierOverlap');
  expect(g.querySelector('#src-scl-e')!.textContent).toBe('argocd already applies eu-prod/payments');
  expect(document.querySelector('[data-cf-publish]')).toBeNull();
});

it('opens Review and publish only once the choices pass: the stepper says why and the address stays on Choices (path coverage, root cause 2)', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'ParameterRequired', path: 'values.url', message: 'Endpoint is required: give an https:// URL' }] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/build/path/sources/connect?kind=argocd&step=3');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  expect(g.querySelector('[data-refusal]'), 'no refusal page for a step that cannot open').toBeNull();
  expect(g.querySelector('.pipe li.cur')!.textContent).toContain('Choices');
  const rev = [...g.querySelectorAll('.pipe li')].at(-1)!;
  expect(rev.querySelector('a')).toBeNull();
  // R17-07 (RC05): an empty required field nobody left yet is the next step, never an error
  expect(rev.querySelector('[aria-disabled=true]')!.getAttribute('title')).toMatch(/^Fill in the \S+ to continue\.$/);
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBe('true');
});

it('says what an endpoint needs in words and keeps the refusal code in data-code (raw-code, path coverage)', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'ArgumentInvalid', path: 'values.url', message: 'Endpoint: use an https:// URL' }] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/build/path/sources/connect?kind=opencost&step=2&ep=ftp://nope');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  const e = g.querySelector('#src-ep-e')!;
  expect(e.getAttribute('data-code')).toBe('ArgumentInvalid');
  expect(e.textContent).toBe('Endpoint: use an https:// URL');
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
  const SECRET = { code: 'ArgumentInvalid', path: 'values.token.secretKeyRef.name', message: 'Secret reference: use a Secret name and key, as secret-name/key' };
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [SECRET] } as never);
  const g = await open('#/build/path/sources/connect?kind=argocd&step=2&ep=https://argo.example&auth=static');
  expect(g.querySelector('select[data-f="auth"]')).not.toBeNull();
  expect(g.querySelector('[data-f="as"]')).toBeNull();
  const next = g.querySelector('[data-next]')!;
  expect(next.getAttribute('aria-disabled')).toBe('true');
  expect(document.getElementById(next.getAttribute('aria-describedby')!)!.textContent).toContain('Secret reference');
  // the check is asked about the empty reference the read-as choice asks for
  expect(plan.mock.calls.at(-1)![0]).toMatchObject({ values: { token: { secretKeyRef: { name: '', key: '' } } } });
  plan.mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const sec = g.querySelector<HTMLInputElement>('[data-f="secret"]')!;
  sec.value = 'argocd-token/token'; sec.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBeNull();
  plan.mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'ArgumentInvalid', path: 'values.url', message: 'Endpoint: use an https:// URL' }] } as never);
  const ep = g.querySelector<HTMLInputElement>('[data-f="ep"]')!;
  ep.value = 'ftp://x'; ep.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(g.querySelector('#src-ep-e')!.textContent).toBe('Endpoint: use an https:// URL');
});
it('W16: Review lists the chosen values', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [], intentDigest: 'sha256:x' } as never);
  const g = await open('#/build/path/sources/connect?kind=argocd&step=3&ep=https://argo.example&scl=eu-prod&sns=payments');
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
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'argocd' }] } as never);
  const g = await open('#/build/path/sources/connect?kind=argocd&step=2&ep=https://argocd.example');
  const nm = g.querySelector<HTMLInputElement>('[data-f="name"]')!;
  expect(nm.value, 'proposed free of the names held').toBe('argocd-2');
  plan.mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'NameTaken', path: 'name', message: 'a source named argocd is already connected: name this one differently, or edit argocd from Data sources' }] } as never);
  nm.value = 'argocd'; nm.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(g.querySelector('#src-name-e')!.textContent).toContain('a source named argocd is already connected');
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBe('true');
});
// R5-12 (RC05): every link the form draws carries the live input: typing a valid endpoint turns Continue on, and its href
// and the step pill open Review with that endpoint, never the address before the typing
for (const [kind, f, val] of [['argocd', 'ep', 'https://argo.example'], ['cloud', 'ep', 'aws:123456789012']] as const) {
  it(`R5-12: ${kind}: Continue and the stepper carry the typed ${f}`, async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
    const g = await open(`#/build/path/sources/connect?kind=${kind}&step=2`);
    const ep = g.querySelector<HTMLInputElement>(`[data-f="${f}"]`)!;
    ep.value = val; ep.dispatchEvent(new Event('input', { bubbles: true })); await settle();
    const next = g.querySelector<HTMLAnchorElement>('[data-next]')!;
    expect(next.getAttribute('aria-disabled')).toBeNull();
    expect(new URLSearchParams(next.getAttribute('href')!.split('?')[1]).get(f)).toBe(val);
    const pill = [...g.querySelectorAll<HTMLAnchorElement>('.pipe li a')].at(-1);
    if (pill) expect(new URLSearchParams(pill.getAttribute('href')!.split('?')[1]).get(f)).toBe(val);
  });
}

// R7-30 (RC05), R15-forms: the property over every source kind the connect form draws: its endpoint field is named by the
// label the source schema gives it (a Cloud account is never called an endpoint), the label the source check's refusal
// names it by, and the refusal the check answers at that field shows there, with its code
import { SRC_DOC as DOCS, srcLabel } from './ops.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';
it.each(Object.entries(DOCS).filter(([, d]) => d.ep))('R7-30: %s names its endpoint field by its schema label and shows the check\'s refusal there', async (k, d) => {
  const key = d.ep === 'account' ? 'account' : d.ep!, label = srcLabel(d.type, key);
  const message = `${label}: use the shape the schema states`;
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'ArgumentInvalid', path: `values.${key}`, message }] } as never);
  const g = await open(`#/build/path/sources/connect?kind=${k}&step=2&ep=nope`);
  await checksIdle(); await settle();
  const fld = g.querySelector('[data-f="ep"]')!.closest('label')!;
  expect(fld.querySelector('span')!.textContent!.trim().startsWith(label)).toBe(true);
  if (key === 'account') expect(label).not.toMatch(/endpoint/i);
  expect(g.querySelector('#src-ep-e')!.textContent).toBe(message);
  expect(g.querySelector('#src-ep-e')!.getAttribute('data-code')).toBe('ArgumentInvalid');
});
it('R7-30: the allowed hosts are said beside the endpoint before anything is typed', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  vi.spyOn(api, 'blockList').mockImplementation(((q: { kind: string }) => Promise.resolve(q.kind === 'settings' ? { blocks: [{ name: 'settings', values: { sources: { allowedHosts: ['*.acme.com', 'argocd.internal:8443'] } } }] } : { blocks: [] })) as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/build/path/sources/connect?kind=argocd&step=2');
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
// R9-07 (RC05), R15-forms: whether a name is held and whether an applier overlaps are the source check's rules
// (pkg/block CheckSource: NameTaken, ApplierOverlap), never a copy of them here: the form proposes a free name, and shows
// each refusal the check answers at its field with its code, keeping Review and publish closed until it answers none
it('R9-07: the source check\'s name and overlap refusals show at their fields', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  const g = await openWith(srcArgo, '#/build/path/sources/connect?kind=argocd&step=2&ep=https://argocd.acme.example');
  await checksIdle(); await settle();
  expect(g.querySelector<HTMLInputElement>('[data-f="name"]')!.value).toBe('argocd-2');
  // a new connection asks the check as a create, so a held name is refused there
  expect(plan.mock.calls.at(-1)![0]).toMatchObject({ kind: 'source', name: 'argocd-2', action: 'create' });
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBeNull();
  plan.mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'NameTaken', path: 'name', message: 'a source named argocd is already connected: name this one differently, or edit argocd from Data sources' }, { code: 'ApplierOverlap', path: 'values.namespace', message: 'argocd argocd and argocd argo-prod both claim namespace * of cluster eu-prod: give each applier its own namespaces' }] } as never);
  const n = g.querySelector<HTMLInputElement>('[data-f="name"]')!;
  n.value = 'argocd'; n.dispatchEvent(new Event('input', { bubbles: true }));
  await checksIdle(); await settle();
  expect(g.querySelector('#src-name-e')!.getAttribute('data-code')).toBe('NameTaken');
  const e = g.querySelector('#src-scl-e')!;
  expect(e.hasAttribute('hidden')).toBe(false);
  expect(e.getAttribute('data-code')).toBe('ApplierOverlap');
  expect(e.textContent).toBe('argocd argocd and argocd argo-prod both claim namespace * of cluster eu-prod: give each applier its own namespaces');
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBe('true');
});
it('R8-16: the cloud steps follow the account the endpoint names and use the real cluster name, the reason beside the tabs', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const g = await openWith(src0, '#/build/path/sources/connect?kind=cloud&step=2&ep=aws:123456789012');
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

// R9-07, R15-forms: whether a scope is held, which one is free and which source holds it are the source plan's answer
// (pkg/block ScopesOf, asked with the scopes the form offers), from the instances it judges ApplierOverlap against: the
// form opens on the free scope, marks each held namespace "(taken)" and links the source that holds the scope it shows
const srcNs = { ...src0, providers: { meta: { sources: [{ id: 'k8s-eu', kind: 'kubernetes', status: 'available', namespaces: ['payments', 'shop'] }] }, providers: [] } };
const argoProdBlock = { name: 'argo-prod', values: { type: 'argocd', cluster: 'eu-prod', namespace: '*' } };
it('R9-07: opens on the scope the plan says is free, marks the held ones taken and links the source holding the shown one', async () => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [argoProdBlock] } as never);
  const held = [{ cluster: 'eu-prod', namespace: '*', by: 'argo-prod', type: 'argocd' }, { cluster: 'eu-prod', namespace: 'payments', by: 'argo-prod', type: 'argocd' }];
  const plan = vi.spyOn(api, 'blockPlan').mockImplementation((async (c: { values: { namespace?: string } }) => ({ kind: 'source', declarations: '', scopes: { held, free: { cluster: 'eu-prod', namespace: 'shop' } },
    refusals: c.values.namespace === 'payments' ? [{ code: 'ApplierOverlap', path: 'values.namespace', message: 'flux flux and argocd argo-prod both claim namespace payments of cluster eu-prod: give each applier its own namespaces' }] : [] })) as never);
  const g = await openWith(srcNs, '#/build/path/sources/connect?kind=flux&step=2');
  await settle();
  expect(plan.mock.calls.at(-1)![0]).toMatchObject({ scopes: { clusters: ['eu-prod'], namespaces: ['*', 'payments', 'shop'] } });
  expect(g.querySelector<HTMLSelectElement>('select[data-f="sns"]')!.value, 'the free scope the plan answers').toBe('shop');
  const said = (v: string) => g.querySelector(`select[data-f="sns"] option[value="${v}"]`)!.textContent;
  expect([said('*'), said('payments'), said('shop')]).toEqual(['every namespace (*) (taken)', 'payments (taken)', 'shop']);
  expect(g.querySelector('#src-scl-e')!.hasAttribute('hidden')).toBe(true);
  const sns = g.querySelector<HTMLSelectElement>('select[data-f="sns"]')!;
  sns.value = 'payments'; sns.dispatchEvent(new Event('change', { bubbles: true })); await settle();
  expect(g.querySelector('#src-scl-e')!.getAttribute('data-code')).toBe('ApplierOverlap');
  expect(g.querySelector('a[data-src-edit-over="argo-prod"]')!.getAttribute('href')).toMatch(/kind=argocd.*name=argo-prod.*edit=1/);
});
// R16-08 (RC05): a cluster the person chose opens on the free namespace the plan answers there, never on every namespace
// (*), which the overlap rule refuses while another applier holds any namespace of that cluster
it('R16-08: a chosen cluster opens on the namespace the plan says is free there', async () => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [argoProdBlock] } as never);
  const held = [{ cluster: 'eu-prod', namespace: '*', by: 'argo-prod', type: 'argocd' }, { cluster: 'eu-prod', namespace: 'payments', by: 'argo-prod', type: 'argocd' }];
  // as the server answers: a refused plan is a 422 whose body holds the plan beside its refusal (its scopes too)
  const msg = 'argocd argocd-2 and argocd argo-prod both claim namespace payments of cluster eu-prod: give each applier its own namespaces';
  const scopes = { held, free: { cluster: 'eu-prod', namespace: 'shop' } };
  vi.spyOn(api, 'blockPlan').mockImplementation((async (c: { values: { namespace?: string } }) => {
    if (c.values.namespace !== 'shop') throw Object.assign(new ApiError(422, msg, 'ApplierOverlap'), { path: 'values.namespace', blockPlan: { kind: 'source', scopes, refusals: [{ code: 'ApplierOverlap', path: 'values.namespace', message: msg }] } });
    return { kind: 'source', declarations: '{}', intentDigest: 'sha256:1', scopes, refusals: [] };
  }) as never);
  const g = await openWith(srcNs, '#/build/path/sources/connect?kind=argocd&step=2&scl=eu-prod');
  await settle();
  expect(g.querySelector<HTMLSelectElement>('select[data-f="sns"]')!.value, 'the free namespace of the chosen cluster').toBe('shop');
  expect(g.querySelector('#src-scl-e')!.hasAttribute('hidden'), 'the scope offered is one the overlap rule accepts').toBe(true);
});
// the class: the form never judges a scope from the sources it lists. Given published appliers that overlap but a plan
// that answers no holder, it marks nothing taken, refuses nothing and opens on the first scope
it('R15-forms: no scope is judged by the form: a plan that answers no holder leaves every scope free', async () => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [argoProdBlock] } as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const g = await openWith(srcNs, '#/build/path/sources/connect?kind=flux&step=2');
  await settle();
  expect([...g.querySelectorAll('select[data-f="sns"] option')].map((o) => o.textContent).join('|')).not.toContain('taken');
  expect(g.querySelector<HTMLSelectElement>('select[data-f="sns"]')!.value).toBe('*');
  expect(g.querySelector('#src-scl-e')!.hasAttribute('hidden')).toBe(true);
});
