// R9-05 (RC02), the property: every registered operation (data/flows/ops.ts OPS and the confirm dialogs ACTS) x every
// demo person (Alice and Sam on team payments, Val view-only, an agent) renders exactly what the one permission result
// says, decided before the flow opens: a raw data-act control (the acting guard), a row of Acts and the Fix. A refused one
// is disabled, never filled, and says why; an allowed one is enabled; nothing is sent for a refused one. A new operation
// is covered the moment it joins the registry.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Acts from './Acts.svelte';
import { actMay, guardActs, canAct } from './acting.ts';
import { OPS, ACTS } from '../data/flows/ops.ts';
import { session } from '../../lib/session.svelte.ts';
import { api } from '../../lib/api.ts';

const PEOPLE = {
  alice: { mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] },
  sam: { mode: 'shared', signedIn: true, user: 'sam@example.com', groups: ['payments'] },
  val: { mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] },
  agent: { mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:pay-agent', groups: [] },
} as const;
// an id of every confirm dialog, by its prefix
const IDS = Object.keys(ACTS).map((p) => `${p}payments/orders-1`);
const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; session.data = null; session.loaded = false; vi.restoreAllMocks(); });
const as = (who: keyof typeof PEOPLE) => { session.data = PEOPLE[who] as never; session.loaded = true; };

describe('the acting guard decides every data-act control (R9-05)', () => {
  for (const who of Object.keys(PEOPLE) as (keyof typeof PEOPLE)[]) for (const owner of ['', 'payments', 'platform']) {
    it.each(IDS)(`${who}, owner '${owner}': %s`, (id) => {
      as(who);
      const b = document.body.appendChild(document.createElement('button'));
      b.dataset.act = id; if (owner) b.dataset.actOwner = owner;
      guardActs(document);
      const m = actMay(id, owner);
      expect(b.disabled).toBe(!m.allowed);
      if (!m.allowed) { expect(b.title).toBe(m.why); expect(m.why).toBeTruthy(); expect(['draft', 'access-request', 'contact']).toContain(m.ask); }
      // view-only people act on nothing, whoever owns it
      if (who === 'val') expect(m.allowed).toBe(false);
      // a person whose access changes is given the control back
      as('alice');
      guardActs(document);
      expect(b.disabled).toBe(!actMay(id, owner).allowed);
    });
  }
});

describe('Acts renders the one result per person (R9-05)', () => {
  for (const who of Object.keys(PEOPLE) as (keyof typeof PEOPLE)[]) {
    it(`${who}: every confirm dialog's button`, async () => {
      vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [] } as never);
      as(who);
      const d = document.body.appendChild(document.createElement('div'));
      apps.push(mount(Acts, { target: d, props: { acts: IDS.map((id): [string, string] => [id, id.split(':')[0]]), owner: 'payments' } }));
      for (let i = 0; i < 3; i++) await tick(); flushSync();
      for (const id of IDS) {
        const b = d.querySelector<HTMLButtonElement>(`button[data-act="${id}"]`)!;
        const m = actMay(id, 'payments');
        expect(b.disabled, id).toBe(!m.allowed);
        // a refused act is never the filled primary, and the row's reason (its first refused act's) stands beside it, with who can act
        if (!m.allowed) { expect(b.classList.contains('primary')).toBe(false); const why = d.querySelector(`[id="${b.getAttribute('aria-describedby')}"]`)!; expect(why.textContent).toContain(actMay(IDS.find((x) => !actMay(x, 'payments').allowed)!, 'payments').why); expect(why.querySelector('[data-who-can]')?.getAttribute('data-who-can')).toBe('payments'); }
      }
    });
  }
});

describe('every operation of the registry asks the one check (R9-05)', () => {
  it.each(Object.keys(OPS))('%s: Val is refused with the ask, Alice acts on her own team, the agent never decides', (op) => {
    as('val');
    expect(canAct('payments', op)).toMatchObject({ allowed: false, ask: 'access-request' });
    as('alice');
    expect(canAct('payments', op).allowed).toBe(true);
    as('agent');
    expect(canAct('payments', op).allowed).toBe(false);
  });
});

describe('the object state turns an operation off for everyone, after the permission (R9-05)', () => {
  it.each(Object.keys(OPS))('%s', (op) => {
    as('alice');
    expect(canAct('payments', op, 'x', { off: 'Emergency access is off in Settings.' })).toMatchObject({ allowed: false, why: 'Emergency access is off in Settings.' });
    as('val');
    expect(canAct('payments', op, 'x', { off: 'Emergency access is off in Settings.' })).toMatchObject({ allowed: false, ask: 'access-request' });
  });
});

// the mechanism stays installed: the app installs the acting guard at start, and it watches every data-act control of the
// page, so a raw data-act button any lane adds is decided before it is pressed
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
describe('the acting guard is the one gate of every data-act control (R9-05)', () => {
  it('main.ts installs it, and it observes data-act and data-act-owner', () => {
    expect(readFileSync(join(__dirname, '..', 'main.ts'), 'utf8')).toMatch(/installActing\(\)/);
    const src = readFileSync(join(__dirname, 'acting.ts'), 'utf8');
    expect(src).toMatch(/attributeFilter: \['data-act', 'data-act-owner'\]/);
    expect(src).toMatch(/guardActs\(document\)/);
  });
});
