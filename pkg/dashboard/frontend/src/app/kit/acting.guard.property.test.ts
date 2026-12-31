// R12-10 (RC02, unified audit round 12, lane facts): property. Every registered confirm action (data/flows/ops.ts ACTS)
// on a raw data-act control is decided at render by the one permission result, for every persona and owner: the guard's
// enabled state is actMay's (the served person.may), a loading answer is busy and never refused, and the reason the
// control carries is that answer's. No control is decided at click time, so a new action cannot skip it.
import { teamOwnerKey } from '../../lib/team.ts';
import { describe, it, expect, afterEach } from 'vitest';
import { guardActs, actMay, when, type May } from './acting.ts';
// the answer read through when (RC85): allowed, and a refusal's ask ('' while allowed or loading)
const ok = (m: May) => when(m, { loading: false, allowed: true, refused: false });

import { ACTS } from '../data/flows/ops.ts';
import { session, draftAuthors } from '../../lib/session.svelte.ts';

const PERSONAS = {
  alice: { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] },
  val: { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] },
  agent: { self: { agent: true, teams: [] }, mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:claude', groups: [] },
} as const;
afterEach(() => { document.body.innerHTML = ''; session.data = null; session.loaded = false; });

describe('every data-act control is decided at render from person.may (R12-10)', () => {
  for (const [who, s] of Object.entries(PERSONAS)) for (const owner of ['payments', 'platform', 'alice@example.com']) it(`${who} on ${owner}'s objects`, () => {
    session.data = s as never; session.loaded = true;
    for (const p of Object.keys(ACTS)) {
      const id = `${p}ns/x`;
      document.body.innerHTML = `<button data-act="${id}" data-act-ref="${teamOwnerKey(owner)}">Go</button>`;
      guardActs(document);
      const b = document.querySelector('button')!, m = actMay(id, teamOwnerKey(owner));
      expect(b.hidden, `${who} ${id}: hidden`).toBe(when(m, { loading: false, allowed: false, refused: (r) => !!r.hidden }));
      expect(b.disabled, `${who} ${id}: enabled is person.may's`).toBe(!ok(m));
      if (!ok(m)) expect(b.title, `${who} ${id}: the reason is the answer's`).toBe(m.why);
    }
  });
  it('a permission still loading is busy, never a refusal', () => {
    session.data = PERSONAS.alice as never; session.loaded = false;
    document.body.innerHTML = '<button data-act="approve:ns/x" data-act-ref="team:payments">Go</button>';
    guardActs(document);
    const b = document.querySelector('button')!;
    expect([b.disabled, b.dataset.actGuard, b.getAttribute('aria-busy')]).toEqual([true, 'loading', 'true']);
    expect(b.title).not.toMatch(/view-only|has not read which team/);
    session.loaded = true;
    guardActs(document);
    expect([b.disabled, b.dataset.actGuard, b.getAttribute('aria-busy')]).toEqual([false, undefined, null]);
  });
  // R12-10: the proposer withdraws their own draft wherever its Withdraw is drawn (Build, Sources, Settings, Home's
  // Review), whichever team owns what it changes: the author is the listing's, never the control's owner
  it('a draft is withdrawn by its author, whichever team owns its object; an agent\'s also by the team that owns its object', () => {
    session.data = PERSONAS.alice as never; session.loaded = true;
    draftAuthors.set('d-mine', 'alice@example.com'); draftAuthors.set('d-agent', 'system:serviceaccount:agents:pay-agent');
    draftAuthors.set('d-bob', 'bob@acme.io'); draftAuthors.set('d-agent-orders', 'system:serviceaccount:agents:pay-agent');
    document.body.innerHTML = ['d-mine|team:platform', 'd-agent|team:payments', 'd-bob|team:payments', 'd-agent-orders|team:orders'].map((x) => `<button data-act="draft-withdraw:${x.split('|')[0]}" data-act-ref="${x.split('|')[1]}">W</button>`).join('');
    guardActs(document);
    const [mine, agent, bob, agentOrders] = document.querySelectorAll('button');
    expect(mine.disabled, 'her own draft on a platform object').toBe(false);
    expect(agent.disabled, "an agent's draft on her own team's object").toBe(false);
    expect(bob.disabled, "a person's draft on her own team's object").toBe(true);
    expect(bob.title).toMatch(/who proposed it, can withdraw/);
    expect(agentOrders.disabled, "an agent's draft on another team's object").toBe(true);
    expect(agentOrders.title).toMatch(/An agent proposed this draft, so team orders/);
  });
});
