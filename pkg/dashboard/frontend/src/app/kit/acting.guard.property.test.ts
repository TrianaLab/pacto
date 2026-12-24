// R9-05 (RC02), the property: every registered operation (data/flows/ops.ts OPS and the confirm dialogs ACTS) x every
// demo person (Alice and Sam on team payments, Val view-only, an agent) renders exactly what the one permission result
// says, decided before the flow opens: a raw data-act control (the acting guard), a row of Acts and the Fix. A refused one
// is disabled, never filled, and says why; an allowed one is enabled; nothing is sent for a refused one. A new operation
// is covered the moment it joins the registry.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Acts from './Acts.svelte';
import { actMay, guardActs, canAct, may, NO_OWNER_WHY } from './acting.ts';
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
      if (!m.allowed) { expect(b.title).toBe(m.why); expect(m.why).toBeTruthy(); if (m.why !== NO_OWNER_WHY) expect(['draft', 'access-request', 'contact']).toContain(m.ask); }
      // R11-16: on a shared dashboard an act whose owner the page does not name is offered to nobody
      if (!owner) expect(m.allowed, 'no owner, no enabled act').toBe(false);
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

// R10-14 (RC02): applicability is part of the one result. For every operation of both registries x every person x the
// states its object can be in, canAct (and actMay, which the acting guard and Acts read) hides an operation the state does
// not take for EVERYONE (Re-approve on an Available cluster, Withdraw on a change Pacto proposed), before the permission,
// and the acting guard hides its raw data-act control; any other operation is never hidden by a state.
import { APPLIES, appliesTo, ownWant } from './acting.ts';
const STATES = [{}, { phase: 'Available' }, { phase: 'Pending' }, { phase: 'Held' }, { phase: 'Approved' }, { by: 'pacto' }, { by: 'alice@example.com' }];
describe('an operation that does not apply to its object is hidden for everyone (R10-14)', () => {
  const ops = [...Object.keys(OPS), ...Object.keys(ACTS)];
  for (const who of Object.keys(PEOPLE) as (keyof typeof PEOPLE)[]) {
    it.each(ops)(`${who}: %s`, (op) => {
      as(who);
      for (const st of STATES) {
        const na = appliesTo(op, st);
        const id = op.endsWith(':') ? `${op}payments/orders-1` : op;
        const m = op.endsWith(':') ? actMay(id, 'payments', st) : canAct('payments', op, 'x', { state: st });
        expect(!!m.hidden, `${op} ${JSON.stringify(st)}`).toBe(!!na);
        if (na) { expect(m.allowed).toBe(false); expect(m.why).toBe(na); }
        if (op.endsWith(':')) {
          const b = document.body.appendChild(document.createElement('button'));
          b.dataset.act = id; b.dataset.actOwner = 'payments';
          if (st.phase) b.dataset.actPhase = st.phase;
          if (st.by) b.dataset.actBy = st.by;
          guardActs(document);
          expect(b.hidden, `${id} ${JSON.stringify(st)}`).toBe(!!na);
          b.remove();
        }
      }
    });
  }
  it('the cases the audit found are not applicable', () => {
    expect(appliesTo('fleetClusterApprove', { phase: 'Available' })).toMatch(/nothing to approve/);
    expect(appliesTo('fleetClusterApprove', { phase: 'Pending' })).toBe('');
    expect(appliesTo('withdraw:payments/x', { by: 'pacto' })).toMatch(/Pacto proposed/);
    expect(appliesTo('deliveryCancel', { by: 'pacto' })).toMatch(/Pacto proposed/);
    expect(Object.keys(APPLIES).every((k) => k in OPS || k in ACTS), 'every applicability rule names a registered operation').toBe(true);
  });
  it('view-only Val gets no New service door; a person on a team does (the sidebar reads the same result)', () => {
    as('val');
    expect(canAct((ownWant('create', 'a new service') as { owner: string }).owner, 'fleetCreateServiceAccept').ask).toBe('access-request');
    as('alice');
    expect(canAct('payments', 'fleetCreateServiceAccept').allowed).toBe(true);
    expect(readFileSync(join(__dirname, '..', 'Frame.svelte'), 'utf8')).toMatch(/\{#if newSvc\.ask !== 'access-request'\}<Act action=\{ownWant\('request', 'a new service'\)\} data-tip="New service"/);
    // the door itself asks the one permission result: view-only Val is denied it with the ask, a person on a team may
    as('val');
    expect(may(ownWant('request', 'a new service')).ask).toBe('access-request');
    as('alice');
    expect(may(ownWant('request', 'a new service')).allowed).toBe(true);
  });
  it('the builder and flows permission modules hold no logic of their own', () => {
    for (const f of ['../data/builder/perm.ts', '../data/flows/perm.ts']) {
      const src = readFileSync(join(__dirname, f), 'utf8').replace(/\/\/.*$/gm, '').trim();
      expect(src.split('\n').every((l) => /^export (\{|type \{)[^}]*\} from '/.test(l.trim())), f).toBe(true);
    }
  });
});

// R9-05, R11-16 (RC02): one rule for an action whose owner Pacto does not read. may, actMay, canAct, decision, mayDraft and
// a removal (DelMenu) answer the same for one person and object, whatever form says "no owner" ('', undefined, null).
describe('an owner Pacto does not read answers by one rule on every surface (R9-05, R11-16)', () => {
  const LOCAL = { mode: 'local', signedIn: true, user: 'me@example.com', groups: [] };
  for (const who of [...Object.keys(PEOPLE), 'local'] as (keyof typeof PEOPLE | 'local')[]) for (const none of ['', undefined, null]) {
    it(`${who}, owner ${JSON.stringify(none)}`, async () => {
      session.data = (who === 'local' ? LOCAL : PEOPLE[who]) as never; session.loaded = true;
      const { decision, mayDraft } = await import('./acting.ts');
      const base = may({ owner: none, verb: 'publish', what: 'it' });
      const answers = [may({ owner: none, verb: 'remove' }).allowed, actMay('approve:payments/orders-1', none).allowed, canAct(none, Object.keys(OPS)[0]).allowed, decision(none).mode === 'publish', base.allowed];
      expect(new Set(answers).size, answers.join(',')).toBe(1);
      if (who === 'local') expect(base.allowed).toBe(true);
      else if (who === 'val') expect(base.ask).toBe('access-request');
      else expect(base.why).toBe(NO_OWNER_WHY);
      // the builder never draws for a person it denies the action itself
      if (!base.allowed) expect(mayDraft(none).allowed).toBe(false);
    });
  }
});
