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
