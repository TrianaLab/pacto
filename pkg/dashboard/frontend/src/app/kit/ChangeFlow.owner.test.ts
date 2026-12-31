// The owner class, at the component (RC02, R13-01): a host that gives its Review and publish no owner prop but a flow made
// with one (createBlockFlow's owner: a removal menu's) has Publish asked of that owner. acting.owner.arch.test.ts admits
// such a caller as owned; this proves the component honours what the arch test admits. The object a removal names (an
// offering request "postgresql of pay") reads team platform by its kind, so a ChangeFlow that ignored its flow's owner
// refused payments' own person (audit.spec.ts:356).
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick, createRawSnippet } from 'svelte';
import ChangeFlow from './ChangeFlow.svelte';
import { createBlockFlow } from '../data/blockFlow.svelte.ts';
import { api } from '../../lib/api.ts';
import { resetPending } from '../data/write.ts';
import { session } from '../../lib/session.svelte.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); resetPending(); session.data = null; session.loaded = false; });
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const edit = createRawSnippet(() => ({ render: () => '<p>form</p>' }));

for (const [team, may] of [['payments', true], ['orders', false]] as const) it(`a ChangeFlow given only a flow owned by ${team} asks Publish of ${team}`, async () => {
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never; session.loaded = true;
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
  const flow = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: { 'dependencies.postgresql': null } }], { propose: () => '', owner: () => team });
  const d = document.createElement('div'); document.body.append(d);
  apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'offering request', name: 'postgresql of pay', home: '#/services/pay', edit, sentences: [{ text: 'Remove request postgresql of pay' }] } }));
  flushSync();
  d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  const pub = d.querySelector<HTMLButtonElement>('[data-cf-publish]')!;
  expect(pub.disabled, `alice of payments ${may ? 'publishes' : 'may not publish'} what ${team} owns`).toBe(!may);
  expect(d.textContent, 'never the kind owner the object reference reads').not.toMatch(/team platform/i);
  if (!may) expect(d.textContent).toMatch(/team orders/i);
});

// R16-11 (RC52): before the send nothing waits anywhere, so the review's next step offers no link out of it (See where it
// waits opened Data sources on a list that did not hold the change yet); the result's See the draft opens it once it waits
it('a review sent to another team offers no link to where it waits before it is sent', async () => {
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never; session.loaded = true;
  // the server decides the step after it (BlockPlan after): the review reads it as served
  vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ kind: 'source', name: 'argocd-2', declarations: 'x: 1\n', intentDigest: 'sha256:s', after: { code: 'review', team: 'platform', text: 'Team platform reviews it in their Review: nothing changes until they publish it.' } } as never);
  const flow = createBlockFlow(() => [{ kind: 'source', name: 'argocd-2' } as never], { propose: () => 'platform' });
  const d = document.createElement('div'); document.body.append(d);
  apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'source', name: 'argocd-2', home: '#/build/path/sources', edit, sentences: [{ text: 'Connect Argo CD as source argocd-2' }] } }));
  flushSync();
  d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(d.textContent).toContain('Team platform reviews it in their Review');
  expect([...d.querySelectorAll('a')].map((a) => a.textContent!.trim())).not.toContain('See where it waits');
});
