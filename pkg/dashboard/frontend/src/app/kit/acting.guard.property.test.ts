// R12-10 (RC02, unified audit round 12, lane facts): property. Every registered confirm action (data/flows/ops.ts ACTS)
// on a raw data-act control is decided at render by the one permission result, for every persona and owner: the guard's
// enabled state is actMay's (the served person.may), a loading answer is busy and never refused, and the reason the
// control carries is that answer's. No control is decided at click time, so a new action cannot skip it.
import { describe, it, expect, afterEach } from 'vitest';
import { guardActs, actMay } from './acting.ts';
import { ACTS } from '../data/flows/ops.ts';
import { session, draftAuthors } from '../../lib/session.svelte.ts';

const PERSONAS = {
  alice: { mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] },
  val: { mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] },
  agent: { mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:claude', groups: [] },
} as const;
afterEach(() => { document.body.innerHTML = ''; session.data = null; session.loaded = false; });

describe('every data-act control is decided at render from person.may (R12-10)', () => {
  for (const [who, s] of Object.entries(PERSONAS)) for (const owner of ['payments', 'platform', 'alice@example.com']) it(`${who} on ${owner}'s objects`, () => {
    session.data = s as never; session.loaded = true;
    for (const p of Object.keys(ACTS)) {
      const id = `${p}ns/x`;
      document.body.innerHTML = `<button data-act="${id}" data-act-ref="team:${owner}">Go</button>`;
      guardActs(document);
      const b = document.querySelector('button')!, m = actMay(id, `team:${owner}`);
      expect(b.hidden, `${who} ${id}: hidden`).toBe(!!m.hidden);
      expect(b.disabled, `${who} ${id}: enabled is person.may's`).toBe(!m.allowed);
      if (!m.allowed) expect(b.title, `${who} ${id}: the reason is the answer's`).toBe(m.why);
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
  it('a draft is withdrawn by its author, whichever team owns its object', () => {
    session.data = PERSONAS.alice as never; session.loaded = true;
    draftAuthors.set('d-mine', 'alice@example.com'); draftAuthors.set('d-theirs', 'system:serviceaccount:agents:pay-agent');
    document.body.innerHTML = '<button data-act="draft-withdraw:d-mine" data-act-ref="team:platform">W</button><button data-act="draft-withdraw:d-theirs" data-act-ref="team:payments">W</button>';
    guardActs(document);
    const [mine, theirs] = document.querySelectorAll('button');
    expect(mine.disabled, 'her own draft on a platform object').toBe(false);
    expect(theirs.disabled, "an agent's draft on her own team's object").toBe(true);
    expect(theirs.title).toMatch(/who proposed it, can withdraw/);
  });
});
