// unified audit round 1, U43 (RC38): who reads a team page finds themselves on it, marked you, by user or email.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import TeamCard from './TeamCard.svelte';
import { session } from '../../../lib/session.svelte.ts';
import { serveFacts, settle } from '../../data/facts.testkit.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; session.data = null; });

it('marks the reader you, once, by user or by email', async () => {
  // the members listed are the served team.members rows (RC12)
  serveFacts({ 'team.members': { total: 3, known: true, rows: ['james.wilson', 'alice@example.com', 'al'], unit: 'member' } });
  session.data = { user: 'oidc:alice@example.com', name: 'Alice' } as never;
  const ans = { members: [{ identity: 'james.wilson', role: 'dri' }, { identity: 'alice@example.com', role: 'member' }, { identity: 'al', email: 'ALICE@example.com', role: 'member' }] } as never;
  app = mount(TeamCard, { target: document.body, props: { team: 'payments', owner: 'team:payments', ans } });
  flushSync();
  await settle();
  expect([...document.querySelectorAll('.mrow2')].map((r) => !!r.querySelector('[data-you]'))).toEqual([false, true, true]);
});

// U43: an offering whose providers' owners disagree never says a contract names the team that decides when none does
it('says why the deciding team decides an offering in dispute', async () => {
  const { offeringOwner, offeringDecides } = await import('../../data/api/offerings.ts');
  const { deciderSaid } = await import('../../kit/kit.ts');
  const disputed = { owner: undefined, prov: 'declared' } as never;
  expect(offeringOwner(disputed)).toBe('platform');
  expect(deciderSaid(offeringOwner(disputed), offeringDecides(disputed) || undefined)).not.toMatch(/contract names/);
  const agreed = { owner: 'payments', prov: 'declared' } as never;
  expect(deciderSaid(offeringOwner(agreed), offeringDecides(agreed) || undefined)).toMatch(/contract names that team/);
});

// U10 (RC09): a cluster page lists what runs there that no contract describes, each by its name and what it is
it('reads a found workload label as its name and what it is, where', async () => {
  const { foundOf } = await import('../../data/api/entity.ts');
  expect(foundOf([{ label: 'k8s:5b0c6c3e/shop/Deployment/legacy-billing', secondary: 'Deployment', scope: 'shop' }, { label: 'ledger-sync' }])).toEqual([{ name: 'legacy-billing', what: 'Deployment in shop' }, { name: 'ledger-sync', what: '' }]);
});
