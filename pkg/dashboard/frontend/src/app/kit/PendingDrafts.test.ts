// Pending drafts beside their object (#600 M15l services P8): the page a Needs-you draft row opens names the draft, with
// the same Review and publish and Withdraw.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import PendingDrafts from './PendingDrafts.svelte';
import { forget } from '../data/core.ts';
import { api } from '../../lib/api.ts';
import { serveFacts } from '../data/facts.testkit.ts';
import { BUILD_DRAFTS } from '../data/api/drafts.ts';

// the served drafts.pending of each object the tests mount, from the same drafts (RC12: the list is these rows)
const pending = (ds: readonly { id: string; kind: string; name: string }[] | readonly object[]) => {
  const xs = ds as readonly { id: string; kind: string; name: string }[];
  const at = (xs: readonly { id: string; kind: string; name: string }[]) => ({ total: xs.length, known: true, rows: xs.map((x) => `${x.id} ${x.kind} ${x.name}`), unit: 'draft' });
  const not = BUILD_DRAFTS.slice(1).split(',');
  serveFacts({ 'drafts.pending|||||service/pay': at(xs.filter((x) => x.kind === 'service' && x.name === 'pay')), 'drafts.pending|||||offering/postgresql': at(xs.filter((x) => x.kind === 'offering' && x.name === 'postgresql')), [`drafts.pending|||||${BUILD_DRAFTS}`]: at(xs.filter((x) => !not.includes(x.kind))) });
};

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
import { settle } from '../data/facts.testkit.ts';
const d = (id: string, kind: string, name: string) => ({ id, kind, name, author: 'agent-1', actorClass: 'agent', authorSource: 'token', createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-20T00:00:00Z' });
const list = { asOf: '2026-12-10T00:00:00Z', hidden: 0, drafts: [d('d1', 'service', 'pay'), d('d2', 'golden-path', 'http'), d('d3', 'policy', 'prod-gate')] };

it('lists the drafts of its object with Review and publish and Withdraw, and Build the kinds no page has', async () => {
  vi.spyOn(api, 'blockDrafts').mockResolvedValue(list as never); pending((list).drafts);
  const a = document.createElement('div'), b = document.createElement('div'); document.body.append(a, b);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }), mount(PendingDrafts, { target: b, props: { build: true } }));
  await settle();
  expect([...a.querySelectorAll('[data-act]')].map((x) => x.getAttribute('data-act'))).toEqual(['draft-publish:d1', 'draft-withdraw:d1']);
  // cold test 13 C26: the title names the draft; its id never shows
  expect(a.querySelector('[data-draft="d1"] .s')!.textContent).not.toContain('d1');
  // R7-09 (RC46): Build lists every build-area proposal (a golden path's too), so none sent from Build goes missing there
  expect([...b.querySelectorAll('[data-act^="draft-publish:"]')].map((x) => x.getAttribute('data-act'))).toEqual(['draft-publish:d2', 'draft-publish:d3']);
});

// R16-07 (RC46): the expiry names who acts on the draft (its owning team publishes it), never "a person signs it" to the
// person who just signed and sent it
it('says who publishes a pending draft before it lapses, never that a person signs it', async () => {
  const mineDraft = { ...d('d1', 'service', 'pay'), actorClass: 'person', author: 'alice', owner: 'payments' };
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ ...list, drafts: [mineDraft] } as never); pending([mineDraft]);
  const a = document.createElement('div'); document.body.append(a);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }));
  await settle();
  // text diet: the row says a draft and when it lapses; who publishes it before then is its tooltip
  const line = a.querySelector('[data-draft="d1"] .s')!.getAttribute('title')!;
  expect(line).not.toContain('signs it');
  expect(line).toMatch(/lapses on .+ unless team payments publishes it/);
});

it('draws nothing when nothing is pending or the drafts cannot be read', async () => {
  vi.spyOn(api, 'blockDrafts').mockRejectedValue(new Error('404'));
  const a = document.createElement('div'); document.body.append(a);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }));
  await settle();
  expect(a.querySelector('.pend-drafts')).toBeNull();
});

it('names an agent author as the agent, never its raw service account', async () => {
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ ...list, drafts: [{ ...d('d1', 'service', 'pay'), author: 'system:serviceaccount:agents:pay-agent' }] } as never); pending(({ ...list, drafts: [{ ...d('d1', 'service', 'pay'), author: 'system:serviceaccount:agents:pay-agent' }] }).drafts);
  const a = document.createElement('div'); document.body.append(a);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }));
  await settle();
  const tip = a.querySelector('[data-draft="d1"] .s')!.getAttribute('title')!;
  expect(tip).toContain('planned by pay-agent (agent)');
  expect(tip + a.textContent).not.toContain('system:serviceaccount');
});

// cold test 14 B1: the proposer opens their own draft (Review and publish is not theirs) and reads what it changes against
// the published revision, field by field, through the same planDeltas the reviewer's dialog shows
it('opens what a draft changes, field by field, for the person who proposed it', async () => {
  const mineDraft = { ...d('d1', 'offering', 'postgresql'), actorClass: 'person', author: 'alice', notPublishable: 'you planned this draft yourself', fields: ['adapter', 'allowedAccounts'], baseDigest: 'sha256:1' };
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ ...list, drafts: [mineDraft] } as never); pending(({ ...list, drafts: [mineDraft] }).drafts);
  vi.spyOn(api, 'blockDraftPlan').mockResolvedValue({ kind: 'offering', name: 'postgresql', declarations: 'v: 1\n', base: 'v: 1\n', changes: [{ key: 'adapter', from: 'oci://r/cloudnativepg:1.1.0@sha256:a', to: 'oci://r/awsRds:1.1.0@sha256:b' }, { key: 'allowedAccounts', from: '', to: '123456789012' }], files: { 'producers.yaml': 'adapter: oci://r/awsRds:1.1.0@sha256:b\n' } } as never);
  const { ui } = await import('../ui.svelte.ts');
  const Frame = (await import('../Frame.svelte')).default;
  const f = document.createElement('div'); document.body.append(f);
  apps.push(mount(Frame as never, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  const a = document.createElement('div'); document.body.append(a);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'offering', name: 'postgresql' } }));
  await settle();
  // cold test 15 M13: no disabled Review and publish: the reason line says who decides it
  expect(a.querySelector('[data-act="draft-publish:d1"]')).toBeNull();
  expect(a.querySelector('[data-not-publishable]')!.textContent).toBe('You planned this draft yourself.');
  a.querySelector<HTMLButtonElement>('[data-draft-see="d1"]')!.click();
  await settle();
  expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Change adapter and allowed accounts of offering postgresql' });
  expect(api.blockDraftPlan).toHaveBeenCalledWith('d1');
  const lines = () => [...document.querySelectorAll('[role=dialog] [data-delta]')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
  await vi.waitFor(() => expect(lines()).toEqual(['Default adapter: cloudnativepg 1.1.0 → awsRds 1.1.0', 'Allowed cloud accounts: not set → 123456789012']));
  // cold test 15 M14: each line is one inline run, so the row's flex gap never puts a space before its colon
  expect([...document.querySelectorAll('[role=dialog] [data-delta]')].every((l) => l.children.length === 1)).toBe(true);
  // the YAML stays behind Code (cold test 15 B2)
  expect(document.querySelector('[role=dialog] [data-draft-code] pre')!.textContent).toBe('adapter: oci://r/awsRds:1.1.0@sha256:b\n');
  expect(document.querySelector<HTMLDetailsElement>('[role=dialog] [data-draft-code]')!.open).toBe(false);
});

// R14-03 (RC02) and R14-32 (RC89): Withdraw is asked of the draft's author, so Alice withdraws her own draft and is offered
// no Withdraw on an agent's (never a disabled control saying another team proposed it); an agent's draft names the person it
// was written for; this tab's send the server lists no draft for is named apart, under no figure (R14-08, RC46)
it('offers Withdraw to the author only and names the person an agent drafted for', async () => {
  const g = globalThis as { __pactoTestMay?: (owner: string, verb: string, object: string) => string | null | undefined };
  const prev = g.__pactoTestMay;
  const asked: string[] = [];
  g.__pactoTestMay = (owner, verb, object) => {
    if (verb !== 'withdraw') return prev?.(owner, verb, object);
    asked.push(object);
    const by = object.split('|')[4] ?? '';
    return by === 'alice' ? 'allowed=true&why=change' : `allowed=false&why=author&who=${by}`;
  };
  try {
    const own = { ...d('d1', 'service', 'pay'), actorClass: 'person', author: 'alice', notPublishable: 'you planned this draft yourself' };
    const agent = { ...d('d2', 'service', 'pay'), author: 'pay-agent', onBehalfOf: 'alice' };
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ ...list, drafts: [own, agent] } as never); pending(({ ...list, drafts: [own, agent] }).drafts);
    const a = document.createElement('div'); document.body.append(a);
    apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }));
    await settle();
    expect(a.querySelector('[data-draft="d1"] [data-act="draft-withdraw:d1"]')?.getAttribute('data-act-by'), 'her own draft: Withdraw, asked of her').toBe('alice');
    expect(a.querySelector('[data-draft="d2"] [data-act="draft-withdraw:d2"]'), 'an agent\'s draft: no Withdraw she cannot use').toBeNull();
    expect(asked.some((o) => o.endsWith('|pay-agent')), 'the agent\'s draft is asked of its author').toBe(true);
    expect(a.querySelector('[data-draft="d2"] .s')!.getAttribute('title')).toMatch(/for alice/);
  } finally { g.__pactoTestMay = prev; }
});
