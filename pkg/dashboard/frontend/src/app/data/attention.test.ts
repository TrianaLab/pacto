// ONE ATTENTION COUNT TEST (#600 M16 phase 1, test a): a property test over every demo persona and scope, run again after
// each scripted approve and publish. The Home badge, the Home headline, Decide + Fix + Review and the team page count are
// one number; Delivery's and the service page's items are parts of Home's; an acted item leaves every surface in the same
// render; a newer version replaces an older waiting decision; agents get no count.
import { session } from '../../lib/session.svelte.ts';
import { asRows } from './facts.testkit.ts';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import TodoRail from '../kit/TodoRail.svelte';
import HomeLead from '../views/home/HomeLead.svelte';
import { att, attention, badge, attentionOf as attentionOfServed, deliverHref, decisionsOf, draftsOf, markActed, nextOf, partOf, todoOf, teamLabel, keepKnown, type AttInput } from './attention.svelte.ts';
import { draftHref } from './api/drafts.ts';
import { servedAll, type AttRead } from '../../test-served.ts';
// every case hands the model the rows the server serves for what it read (src/test-served.ts), unless it says otherwise
const attentionOf = (i: AttRead) => attentionOfServed(servedAll(i));
// the rows the To do lists and counts (the served todo.* facts count the same rows on the server: pkg/facts todoAll)
const total = (A: { viewOnly?: boolean; known: { decide: boolean; fix: boolean }; items: { newer?: string }[] } | null | undefined): number | null => (!A ? null : A.viewOnly ? 0 : A.known.decide && A.known.fix ? A.items.filter((x) => !x.newer).length : null);

// the store holds what each case scripts; nothing reads the network behind it
vi.mock('./attention.svelte.ts', async (orig) => ({ ...(await orig<typeof import('./attention.svelte.ts')>()), refreshAttention: vi.fn(async () => {}) }));

// the demo's people (examples/story): their teams, and pay-agent, an agent
const PERSONAS = [
  { name: 'alice', teams: ['payments', 'payments-leads'], agent: false },
  { name: 'carol', teams: ['orders'], agent: false },
  { name: 'dana', teams: ['web'], agent: false },
  { name: 'pay-agent', teams: [], agent: true },
];
const TEAMS = ['payments', 'orders', 'web', 'platform'];
const PROMOTE = 'delivery.pacto.trianalab.io/promote';
const CATS = ['invalid', 'readiness', 'out-of-range', 'stale', 'health', 'non-compliant', 'unknown', 'unowned'];
const SEVS = ['error', 'warning', 'info'];

// a seeded generator, so a failure names the seed that made it
function rng(seed: number) { let s = seed >>> 0; return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 2 ** 32); }
type World = ReturnType<typeof world>;
function world(seed: number) {
  const r = rng(seed); const pick = <T,>(a: T[]) => a[Math.floor(r() * a.length)];
  const svcs = Array.from({ length: 12 }, (_, i) => ({ name: `svc-${i}`, team: TEAMS[i % TEAMS.length] }));
  const findings = Array.from({ length: 30 }, () => { const s = pick(svcs); return { code: 'X', category: pick(CATS), severity: pick(SEVS), service: s.name, summary: 'a finding', entity: { key: `service:${s.name}`, kind: 'service', label: s.name, owner: s.team } }; });
  // waiting changes: some promotions, a sign-off, an older version of one, assigned to someone by name or not
  const ops = Array.from({ length: 8 }, (_, i) => { const s = pick(svcs); return { namespace: 'prod', name: `op-${i}`, service: s.name, team: s.team, stage: s.name, to: 'prod', toVersion: `2.${i % 3}.0`, type: r() < 0.8 ? PROMOTE : 'delivery.pacto.trianalab.io/freeze', assignee: pick([...PERSONAS.map((p) => p.name), '']) }; });
  const drafts = Array.from({ length: Math.floor(r() * 3) }, (_, i) => ({ id: `d-${seed}-${i}`, kind: 'service', name: pick(svcs).name, author: 'claude', authorSource: 'reviewed', actorClass: r() < 0.5 ? 'agent' : 'person', intentDigest: 'sha256:a', createdAt: '', expiresAt: '' }));
  // a blocked step as the server's step evaluation answers it (GET /api/delivery/steps?blocked=true)
  const blocked = svcs.filter(() => r() < 0.2).map((s) => ({ service: s.name, environment: 'prod', namespace: 'prod', stage: s.name, candidate: '1.3.0', state: 'failing', gates: [{ type: 'readiness', in: true, result: 'fail', rule: 'readiness at least 80', reason: 'readiness 50 below its minimum 80' }] }) as never as import('./api/steps.ts').StepEvaluation);
  return { svcs, findings, ops, drafts, blocked, ci: Math.floor(r() * 3) };
}
// what the server answers for one scope (null: every team), as readInput reads it
async function inputOf(w: World, person: (typeof PERSONAS)[number], teams: string[] | null): Promise<AttInput> {
  const { waitsOf } = await import('./attention.svelte.ts');
  const inScope = (team: string) => !teams || teams.includes(team);
  const svcTeam = new Map(w.svcs.map((s) => [s.name, s.team]));
  return servedAll({
    agent: person.agent, label: teams ? teamLabel(teams) : 'all teams',
    findings: w.findings.filter((f) => inScope(f.entity.owner)) as never,
    waits: waitsOf(w.blocked.filter((b) => inScope(svcTeam.get(b.service)!))),
    decisions: decisionsOf({ decisions: w.ops.filter((o) => inScope(o.team)).map((o) => ({ ...o, mayDecide: o.assignee === person.name })) as never }, { held: w.ops.filter((o) => o.assignee === person.name) as never }),
    drafts: draftsOf({ drafts: w.drafts } as never, draftHref),
    ciGap: { n: w.ci, names: [] },
  });
}
// every surface's number for one input, as each draws it
function surfaces(input: AttInput, team: AttInput) {
  att.input = input;
  const A = attention();
  const target = document.body.appendChild(document.createElement('div'));
  const q = mount(TodoRail, { target, props: { probs: [] } });
  const h = mount(HomeLead, { target });
  flushSync();
  const read = () => ({
    A: attention(),
    badge: total(attention()) ?? null,
    headline: target.querySelector('#home-lead') && attention() ? +(target.querySelector('#home-n')?.textContent ?? 0) : null,
    rows: [...target.querySelectorAll('[data-att]')].map((e) => (e as HTMLElement).dataset.att!),
    team: total(attentionOf({ ...team, acted: new Set(att.acted) })) ?? null,
  });
  return { A, read, done: () => { unmount(q); unmount(h); target.remove(); } };
}

describe('the one attention count', () => {
  beforeEach(() => { att.input = null; att.own = null; att.acted = []; document.body.innerHTML = ''; });

  for (const person of PERSONAS) for (const scope of ['team', 'all'] as const) {
    it(`${person.name}, ${scope === 'team' ? 'their team' : 'all teams'}: badge = headline = Decide + Fix + Review = team page, before and after acting`, async () => {
      for (let seed = 1; seed <= 25; seed++) {
        att.acted = [];
        const w = world(seed * 97 + person.name.length);
        const teams = scope === 'team' ? (person.teams.length ? [person.teams[0]] : null) : null;
        const input = await inputOf(w, person, teams);
        const S = surfaces(input, input);
        try {
          let s = S.read();
          if (person.agent) {
            // agents get no count anywhere
            expect(s.A, `seed ${seed}`).toBeNull();
            expect(s.headline).toBeNull();
            continue;
          }
          const A = s.A!;
          expect(s.badge, `seed ${seed}`).toBe(total(A));
          // R12: Home's headline draws the served todo.view (pkg/facts); unserved here, it draws no number of its own
          expect(s.headline, `seed ${seed}`).toBe(0);
          // a replaced decision stays listed, marked, and counts nothing (cold test 12 C5, 15 C3)
          expect(A.decide.filter((x) => !x.newer).length + A.fix.length + A.review.length).toBe(total(A));
          expect(s.team, `seed ${seed}: the team page`).toBe(total(A));
          // one subject plus one action is one item, in exactly one group
          expect(new Set(A.items.filter((x) => !x.newer).map((x) => x.key)).size).toBe(total(A));
          // Decide is promotions only; Can't tell findings are never to do
          expect(A.decide.every((x) => !!x.newer || x.acts.length === 0 || x.acts[0][1] === 'Approve')).toBe(true);
          expect(A.fix.every((x) => !x.finding || x.finding.tri === 'Problem')).toBe(true);
          // the parts other pages list are parts of Home's
          const keys = new Set(A.items.map((x) => x.key));
          const dlvRows = decisionsOf(null, { held: w.ops.filter((o) => o.assignee === person.name) as never }).map((d) => ({ key: d.key }));
          for (const r of partOf([...dlvRows, ...input.drafts], A)) expect(keys.has(r.key), `seed ${seed}: Delivery's ${r.key}`).toBe(true);
          for (const v of w.svcs) for (const x of todoOf(A, v.name)) expect(keys.has(x.key)).toBe(true);
          // the queue draws every item it shows from the same answer (Fix shows its first three)
          for (const k of s.rows) expect(keys.has(k)).toBe(true);
          // scripted approve, then publish: the acted item leaves every surface in the same render
          for (const acted of [A.decide.find((x) => x.acts.length && !x.newer), A.review.find((x) => x.key.startsWith('draft:'))]) {
            if (!acted) continue;
            const before = total(s.A)!;
            markActed(acted.key);
            flushSync();
            s = S.read();
            expect(s.A!.items.some((x) => x.key === acted.key), `seed ${seed}: ${acted.key} left Home`).toBe(false);
            expect(s.rows).not.toContain(acted.key);
            expect(partOf([{ key: acted.key }], s.A)).toEqual([]);
            expect(todoOf(s.A, acted.svc).some((x) => x.key === acted.key)).toBe(false);
            expect([s.badge, s.team]).toEqual([before - 1, before - 1]);
          }
        } finally { S.done(); }
      }
    });
  }

  // W12 RC12: the drawn sum is never false, for a person who may act and for a view-only one (Val: "To decide 0 + Fix 46 +
  // Review 0 = 0"); every "a + b + c = n" the rail draws holds
  it('never draws a false sum, view-only included', async () => {
    for (let seed = 1; seed <= 15; seed++) for (const viewOnly of [false, true]) {
      const input = { ...(await inputOf(world(seed * 31), PERSONAS[0], null)), viewOnly };
      const S = surfaces(input, input);
      try {
        const t = document.querySelector('#mq-sum')?.textContent ?? '';
        expect(t, `seed ${seed}`).not.toBe('');
        // R12: the parts and the sum are the served todo.* (pkg/facts todoAll holds sum == parts); unserved, every part and
        // the total read … while on their way (unknown once Pacto cannot tell), never a sum of what answered
        const m = t.match(/^To decide (\d+) \+ (\d+) things? you can fix \+ Review (\d+) = (\d+)/);
        expect(m, `seed ${seed}: ${t}`).toBeNull();
        if (!viewOnly) expect(t, `seed ${seed}`).toMatch(/unknown|…/);
      } finally { S.done(); }
    }
  });
  // W11 RC32: the badge counts the reader's own scope whatever the page shows (27 stayed 27 on Everything, never 58)
  it('keeps the badge on the reader\'s own scope while the page shows everything', async () => {
    const own = await inputOf(world(7), PERSONAS[0], ['payments']), all = await inputOf(world(7), PERSONAS[0], null);
    att.input = all; att.own = own;
    expect(total(badge())).toBe(total(attentionOf(own)));
    expect(total(attention())).toBe(total(attentionOf(all)));
    att.own = null;
    expect(total(badge())).toBe(total(attention()));
  });
  // W11 RC32: while the own read is on its way, the badge says nothing rather than another scope's count
  it('never shows the page\'s count on the badge while the page shows another scope', async () => {
    const all = await inputOf(world(7), PERSONAS[0], null);
    att.input = all; att.sk = 'fleet:'; att.own = null; att.osk = 'teams:team:payments';
    expect(badge()).toBeNull();
    att.sk = 'teams:team:payments';
    expect(total(badge())).toBe(total(attention()));
    att.osk = undefined;
  });
  it('says why a change waits in words: a gate by its name, never its id, and no second Approve', () => {
    const [d] = decisionsOf(null, { held: [{ namespace: 'prod', name: 'op', service: 'carrier-gateway', stage: 'carrier-gateway-prod', toVersion: '3.2.0', type: PROMOTE,
      question: 'pacto.errorbudget: 12% left; this Stage asks for 25%. Approve 3.2.0?' }] as never });
    expect(d.title).toBe('Approve carrier-gateway 3.2.0 to prod');
    expect(d.why).toBe('Error budget: 12% left; this Stage asks for 25%');
  });
  it('lets a newer version replace an older waiting decision', () => {
    const d = (ver: string, name: string) => ({ key: `prod/${name}`, svc: 'payments-service', ver, env: 'prod', type: PROMOTE, title: '', why: '', href: '', acts: [] as [string, string][] });
    // which one the newer replaces is the server's (pkg/facts TestTodoDecideReplaced): its decisions.waiting keeps prod/b only
    const A = attentionOf({ agent: false, label: 'the payments team', findings: [], waits: [], decisions: [d('2.2.0', 'a'), d('2.2.1', 'b')], drafts: [], ciGap: null, decideRows: asRows('prod/b payments-service 2.2.1 prod') })!;
    // cold test 15 C3: the older one stays listed, marked replaced by the newer, with no Approve, and counts nothing
    expect(A.decide.map((x) => [x.key, x.newer ?? ''])).toEqual([['prod/b', ''], ['prod/a', '2.2.1']]);
    expect(total(A)).toBe(1);
  });

  it('r4 C1: To decide lists the person\'s own newest change first and marks a decision a newer version replaced', () => {
    const d = (svc: string, ver: string, env: string, why = 'Waiting for a person.') => ({ key: `${env}/${svc}-${ver}`, svc, ver, env, type: PROMOTE, title: `${svc} ${ver} → ${env}`, why, href: '', acts: [] as [string, string][] });
    const decisions = [d('pay-agent', '1.0.0', 'prod-eu'), d('payments-webhooks', '1.8.0', 'prod'), d('payments-service', '2.2.0', 'prod'), d('payments-ledger', '1.6.0', 'test'), d('carrier-gateway', '3.2.0', 'prod', 'Error budget: 12% left'), d('payments-webhooks', '1.9.0', 'test')];
    const A = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions, drafts: [], ciGap: null, mine: new Set(['payments-webhooks@1.9.0']), decideRows: asRows(...decisions.filter((x) => x.ver !== '1.8.0').map((x) => `${x.key} ${x.svc} ${x.ver} ${x.env}`)) })!;
    expect(A.decide.map((x) => `${x.svc} ${x.ver}`)).toEqual(['payments-webhooks 1.9.0', 'pay-agent 1.0.0', 'payments-service 2.2.0', 'payments-ledger 1.6.0', 'carrier-gateway 3.2.0', 'payments-webhooks 1.8.0']);
    expect(A.decide.find((x) => x.ver === '1.8.0')!.newer, 'the older decision says which version replaced it').toBe('1.9.0');
    expect(A.decide.find((x) => x.ver === '1.9.0')!.newer).toBeUndefined();
  });

  // cold test 13 C8: the order reads the server's proposer and waiting time, so it holds after a reload (no tab memory)
  it('lists the changes the person proposed first, then the newest, from what the server read', () => {
    const [h1, h2, h3] = decisionsOf(null, { held: [
      { namespace: 'prod', name: 'a', service: 'svc-a', stage: 's', toVersion: '1.0.0', type: PROMOTE, actor: 'bob', since: '2026-12-01T10:00:00Z' },
      { namespace: 'prod', name: 'b', service: 'svc-b', stage: 's', toVersion: '1.0.0', type: PROMOTE, actor: 'bob', since: '2026-12-03T10:00:00Z' },
      { namespace: 'prod', name: 'c', service: 'svc-c', stage: 's', toVersion: '1.0.0', type: PROMOTE, actor: 'Alice', since: '2026-11-01T10:00:00Z' }] } as never);
    expect([h1.by, h1.since]).toEqual(['bob', '2026-12-01T10:00:00Z']);
    const A = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [h1, h2, h3], drafts: [], ciGap: null, me: 'alice' })!;
    expect(A.decide.map((x) => x.svc)).toEqual(['svc-c', 'svc-b', 'svc-a']);
  });

  it('r12 C4 C18: Review lists only the drafts the person may publish, each titled by what it changes', () => {
    const d = (id: string, o: object) => ({ id, kind: 'offering', name: 'postgresql', author: 'alice@example.com', authorSource: 'reviewed', actorClass: 'person', intentDigest: '', createdAt: '', expiresAt: '', fields: ['allowedAccounts'], baseDigest: 'sha256:1', ...o });
    const r = draftsOf({ drafts: [d('a', { notPublishable: 'you planned this draft yourself' }), d('b', {})] } as never, () => '#');
    expect(r.map((x) => [x.key, x.title])).toEqual([['draft:b', 'Sign off: Change allowed accounts of offering postgresql']]);
  });

  it('r12 C5: a replaced decision offers no Approve and counts nothing; its Reject stays to dismiss it', () => {
    const d = (ver: string, env: string) => ({ key: `${env}/${ver}`, svc: 'payments-webhooks', ver, env, type: PROMOTE, title: '', why: 'Waiting for a person.', href: '',
      acts: [[`approve:${env}/${ver}`, 'Approve'], [`hold:${env}/${ver}`, 'Reject']] as [string, string][] });
    const A = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [d('1.8.0', 'prod'), d('1.9.0', 'test')], drafts: [], ciGap: null, decideRows: asRows('test/1.9.0 payments-webhooks 1.9.0 test') })!;
    const old = A.decide.find((x) => x.ver === '1.8.0')!;
    expect(old.acts).toEqual([['hold:prod/1.8.0', 'Reject']]);
    expect(A.decide.find((x) => x.ver === '1.9.0')!.acts.map(([id]) => id)).toEqual(['approve:test/1.9.0', 'hold:test/1.9.0']);
    expect(total(A)).toBe(1);
  });

  it('r4 C1: the version a link names opens the decision for that version, else its Stage page', () => {
    const dec = (ver: string, env: string) => ({ key: `${env}/${ver}`, svc: 'pay', ver, env, type: PROMOTE, title: '', why: '', href: `#/delivery/decisions/pay-${ver}-${env}`, acts: [] as [string, string][] });
    const A = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [dec('1.8.0', 'prod'), dec('1.9.0', 'test')], drafts: [], ciGap: null })!;
    expect(deliverHref(A, 'pay', '1.9.0', 'prod'), 'deliver 1.9.0 to prod: its decision, wherever it waits now').toBe('#/delivery/decisions/pay-1.9.0-test');
    expect(deliverHref(A, 'pay', '1.8.0', 'prod')).toBe('#/delivery/decisions/pay-1.8.0-prod');
    expect(deliverHref(A, 'pay', '2.0.0', 'prod'), 'no decision waits for it: its Stage page').toBe('#/stages/pay/prod');
  });

  it('r4 B1: after a publish, one next step: the decision waiting for the version, else its delivery ahead', () => {
    const dec = { key: 'test/a', svc: 'pay', ver: '1.9.0', env: 'test', type: PROMOTE, title: '', why: '', href: '#/delivery/d/a', acts: [['approve', 'Approve']] as [string, string][] };
    const A = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [dec], drafts: [], ciGap: null })!;
    expect(nextOf(A, 'pay', '1.9.0')).toEqual({ text: 'Next: approve 1.9.0 into test.', href: '#/delivery/d/a', act: 'Approve 1.9.0 into test', acts: true });
    expect(nextOf(A, 'pay')!.href, 'with no version, the first decision').toBe('#/delivery/d/a');
    expect(nextOf(A, 'pay', '2.0.0')!.text).toContain('Publishing does not deliver it');
    expect(nextOf(A, 'pay', '2.0.0')!.act).toBe('Follow 2.0.0 to production');
    expect(nextOf(null, 'pay')).toBeNull();
    const B = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [{ ...dec, acts: [] }], drafts: [], ciGap: null })!;
    expect(nextOf(B, 'pay', '1.9.0')!.text).toBe('Next: a person approves 1.9.0 into test.');
  });

  it('R18-39: the next step never offers a version older than one on its way, in the undo window or after it signs', () => {
    const acts = [['approve:x', 'Approve'], ['hold:x', 'Reject']] as [string, string][];
    const dec = (ver: string, env: string) => ({ key: `${env}/${ver}`, svc: 'pay', ver, env, type: PROMOTE, title: '', why: '', href: `#/d/${ver}-${env}`, acts });
    const base = { agent: false, label: 'x', findings: [], waits: [], drafts: [], ciGap: null };
    // 1.9.0 into test is approved in this tab and sits in its undo window: 1.8.0 into prod stays replaced and is never next
    const A = attentionOf({ ...base, decisions: [dec('1.8.0', 'prod'), dec('1.9.0', 'test')], acted: new Set(['test/1.9.0']), decideRows: asRows('test/1.9.0 pay 1.9.0 test') })!;
    expect(A.decide.find((x) => x.ver === '1.8.0')!.newer).toBe('1.9.0');
    const n = nextOf(A, 'pay')!;
    expect(n.act).toBe('Approving 1.9.0 into test…');
    expect(n.act + n.text).not.toContain('1.8.0');
    expect(total(A), 'the pending approval counts once: not at all, it is done').toBe(0);
    // the approval signed: its decision left the list before 1.9.0's prod decision appears; the Stage candidate still names 1.9.0
    // the server's decisions.waiting counts the Stage's candidate 1.9.0 too, so it leaves 1.8.0 out (TestTodoDecideReplaced)
    const B = attentionOf({ ...base, decisions: [dec('1.8.0', 'prod')], decideRows: [] })!;
    expect(nextOf(B, 'pay')?.act ?? '').not.toContain('1.8.0');
    expect(total(B), 'R18-31: signing moves no count: the replaced 1.8.0 never counts again').toBe(0);
    const C = attentionOf({ ...base, decisions: [dec('1.8.0', 'prod'), dec('1.9.0', 'prod')], decideRows: asRows('prod/1.9.0 pay 1.9.0 prod') })!;
    expect(nextOf(C, 'pay')!.act).toBe('Approve 1.9.0 into prod');
  });

  it('V09: a scope that holds no service lists and counts nothing, never another scope\'s to-dos', () => {
    const dec = { key: 'p/a', svc: 'pay', ver: '1.9.0', env: 'prod', type: PROMOTE, title: 'Approve pay 1.9.0 to prod', why: '', href: '#/d', acts: [['approve:p/a', 'Approve']] as [string, string][] };
    const A = attentionOf({ agent: false, label: 'the nosuchteam team', findings: [], waits: [], decisions: [dec], drafts: [], ciGap: null, empty: true })!;
    expect([total(A), A.items.length, A.empty]).toEqual([0, 0, true]);
  });

  it('an installation that holds no service is the organization\'s empty state, whatever team the reader is on', () => {
    const A = attentionOf({ agent: false, label: 'payments (your team)', findings: [], waits: [], decisions: [], drafts: [], ciGap: null, orgEmpty: true })!;
    expect([total(A), A.items.length, A.empty, A.orgEmpty]).toEqual([0, 0, true, true]);
    expect(attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [], drafts: [], ciGap: null })!.orgEmpty).toBeUndefined();
  });

  it('V03: a view-only person is counted nothing and never told a decision waits for them', () => {
    const dec = { key: 'p/a', svc: 'pay', ver: '1.9.0', env: 'prod', type: PROMOTE, title: 't', why: '', href: '#/d', acts: [['approve:p/a', 'Approve']] as [string, string][] };
    const f = { fixKey: 'checks:pay:readiness', code: 'X', category: 'readiness', severity: 'error', service: 'pay', summary: 'low', entity: { key: 'service:pay', kind: 'service', label: 'pay', owner: 'payments' } };
    // the server serves a view-only reader no decision (todo.decide) and the owners' Fix list (problems.open)
    const read = servedAll({ agent: false, viewOnly: true, label: 'x', findings: [f as never], waits: [], decisions: [dec], drafts: [], ciGap: null });
    const A = attentionOf({ ...read, served: { ...read.served, decide: [] } })!;
    expect(total(A)).toBe(0);
    expect(A.decide).toEqual([]);
    expect(A.fix.map((x) => x.svc)).toEqual(['pay']);
    expect(A.viewOnly).toBe(true);
  });

  it('cold test 14 C13: a service that runs nowhere gets choosing where as its next step, never a delivery to production', () => {
    const A = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [], drafts: [], ciGap: null })!;
    // R17-09 (RC21): the step lands at the reader's level: anyone but team platform is told who places it and reaches them
    const n = nextOf(A, 'new-svc', '0.1.0', [])!;
    expect(n.act).toBe('Ask team platform to place new-svc');
    expect(n.text).toBe('Next: team platform places new-svc on the Path to production. It runs nowhere until they do; ask them through their page.');
    expect(n.href).toBe('#/teams/platform');
    // cold test 17 M4: Review says "Publishing does not deliver it" once; the next step never repeats it
    expect(n.text).not.toContain('Publishing does not deliver');
    // a person on team platform places it on their own Path to production
    const was = session.data;
    session.data = { ...(was ?? {}), self: { ...(was?.self ?? {}), teams: ['platform'] } } as typeof session.data;
    expect(nextOf(A, 'new-svc', '', [])!.href, 'with no version too: a reload keeps it').toBe('#/build/path');
    expect(nextOf(A, 'new-svc', '', [])!.act).toBe('Place new-svc on the Path to production');
    session.data = was;
    expect(nextOf(A, 'pay', '', ['test']), 'it runs somewhere and nothing waits').toBeNull();
  });

  it('counts a waiting change once: Decide when a person can approve it, else the Fix that keeps it waiting', () => {
    const readiness = { fixKey: 'checks:chargebacks-service:readiness', code: 'X', category: 'readiness', severity: 'error', service: 'chargebacks-service', summary: 'readiness 50 below 80', entity: { key: 'service:chargebacks-service', kind: 'service', label: 'chargebacks-service', owner: 'payments' } } as never;
    const wait = { svc: 'chargebacks-service', ver: '1.3.0', env: 'prod', dim: 'readiness', why: 'Readiness 50, minimum 80: Problem', href: '' };
    const base = { agent: false, label: 'the payments team', findings: [readiness], waits: [wait], decisions: [], drafts: [], ciGap: null };
    const A = attentionOf(base)!;
    expect(total(A)).toBe(1);
    expect(A.fix[0].keeps).toBe('Keeps chargebacks-service 1.3.0 waiting at prod');
    expect(A.fix[0].finding!.owner).toBe('payments');
    const B = attentionOf({ ...base, findings: [], decisions: [{ key: 'prod/x', svc: 'chargebacks-service', ver: '1.3.0', env: 'prod', type: PROMOTE, title: '', why: '', href: '', acts: [] }] })!;
    expect([B.decide.length, B.fix.length]).toEqual([1, 0]);
  });

  it('says a group is unknown when its read failed, never empty', () => {
    const target = document.body.appendChild(document.createElement('div'));
    const A = attentionOf({ agent: false, label: 'the payments team', findings: [], waits: [], decisions: [], drafts: [], ciGap: null, known: { decide: false, fix: false } });
    const q = mount(TodoRail, { target, props: { probs: [], model: A } });
    flushSync();
    expect(target.textContent).toContain('the decisions are unknown');
    expect(target.textContent).toContain('what to fix is unknown');
    expect(target.textContent).not.toContain('Nothing to decide');
    unmount(q);
  });
});

// cold test 3, M21: the to-do badge flipped between 28 and 29: a read that failed for one poll dropped its items. A failed
// read keeps what the last poll of the same scope read, so only a real change moves the count.
describe('a read that fails keeps the last answer', () => {
  it('keeps the findings, the waiting changes and the CI gap a failed read would drop', () => {
    const f = { fixKey: 'checks:a:runtime', severity: 'error', category: 'non-compliant', summary: 's', entity: { key: 'service:a', kind: 'service', label: 'a' }, service: 'a' } as never;
    const prev: AttInput = servedAll({ agent: false, label: 't', findings: [f], waits: [], decisions: [], drafts: [], ciGap: { n: 2, names: asRows('x', 'y') }, known: { decide: true, fix: true } });
    const next: AttInput = { ...prev, findings: [], ciGap: null, known: { decide: true, fix: false }, served: { ...prev.served, fix: null } };
    const k = keepKnown(prev, next);
    expect(total(attentionOf(k))).toBe(total(attentionOf(prev)));
    expect(k.known).toEqual({ decide: true, fix: true });
    const real: AttInput = servedAll({ ...prev, served: undefined, findings: [], known: { decide: true, fix: true } });
    expect(total(attentionOf(keepKnown(prev, real))), 'an answered read moves the count').toBe(total(attentionOf(prev))! - 1);
  });
});

// cold test 7, B1: a restore that waits for a person is decided in the same To decide list as a promotion, even while a
// promotion of the same service waits in the same environment, and it is never anyone's "next step" after a publish
describe('a destructive operation waiting for a person', () => {
  it('joins To decide next to the promotion and is never superseded by it', () => {
    const inbox = { held: [
      { namespace: 'payments', name: 'restore-1', service: 'pw', stage: 'prod', type: 'delivery.pacto.trianalab.io/restore', question: 'DestructiveNeedsPerson' },
      { namespace: 'payments', name: 'promote-1', service: 'pw', stage: 'prod', type: PROMOTE, toVersion: '1.10.0' },
    ] } as never;
    const A = attentionOf({ agent: false, label: 't', findings: [], waits: [], decisions: decisionsOf(null, inbox, () => 'prod'), drafts: [], ciGap: null })!;
    expect(A.decide.map((x) => x.title)).toEqual(['Approve pw 1.10.0 to prod', 'Approve the restore of pw in prod']);
    expect(A.decide.every((x) => x.acts.length === 2), 'each carries Approve and Reject').toBe(true);
    expect(A.review).toEqual([]);
    expect(nextOf(A, 'pw')?.text).toContain('1.10.0');
  });
});

// cold test 11 C20: what publishing leaves to delivery, one sentence for Review and the next step
describe('deliverWords', () => {
  it('says what each Stage does with a new version, from its status, and never an approval a Stage does not ask for', async () => {
    const { deliverWords } = await import('./attention.svelte.ts');
    expect(deliverWords(['test', 'prod'], { test: 'person', prod: 'person' })).toBe('Publishing does not deliver it: it then waits for an approval into test and prod.');
    expect(deliverWords(['test', 'prod'], { test: 'own', prod: 'person' })).toBe('Publishing does not deliver it: it then moves into test on its own once its gates pass and waits for an approval into prod.');
    expect(deliverWords(['test', 'prod'], { test: 'nonbreaking', prod: 'gitops' })).toContain('moves into test on its own if it breaks no consumer');
    expect(deliverWords(['test', 'prod'], { test: 'nonbreaking', prod: 'gitops' })).toContain('reaches prod when GitOps delivers it');
    expect(deliverWords(['test', 'prod'])).not.toContain('approval');
    expect(deliverWords([])).toBe('Publishing does not deliver it: it runs nowhere until you choose where, and then each place you choose waits for an approval.');
    expect(deliverWords(null)).not.toContain('waits for an approval into');
  });
});

// cold test 16 C14: the Home badge moved 27, 28, 27, 29 with no word; each change of the count says what joined and what left
describe('the count says what changed', () => {
  it('names what was added and what is done or gone, by title', async () => {
    const { countChange } = await import('./attention.svelte.ts');
    const x = (key: string, title: string) => ({ key, title }) as never;
    expect(countChange([x('a', 'Approve pay 1.8.0 to prod')], [x('a', 'Approve pay 1.8.0 to prod')])).toBe('');
    expect(countChange([x('a', 'Approve pay 1.8.0 to prod')], [x('b', 'Approve pay 1.9.0 to prod'), x('p', 'Discard the temporary environment')]))
      .toBe('Added: Approve pay 1.9.0 to prod; Discard the temporary environment. Done or gone: Approve pay 1.8.0 to prod');
    expect(countChange([], [x('1', 'a'), x('2', 'b'), x('3', 'c'), x('4', 'd'), x('5', 'e')])).toBe('Added: a; b; c; and more');
  });
});

// r4 C1: To decide draws the served rows in DECIDE_ORDER (the model's), never the server's order, so the change the reader
// just published keeps leading once todo.decide lands; a replaced decision stays right after the newer one that ships it
import { inDecideOrder } from './attention.svelte.ts';
describe('inDecideOrder', () => {
  const it2 = (key: string, svc: string, ver: string, newer?: string) => ({ key, svc, ver, newer }) as never;
  it('orders the served rows as the model does and keeps a replaced row after its newer one', () => {
    const mine = it2('mine', 'pw', '1.9.0'), urgent = it2('urgent', 'pa', '1.0.0'), old = it2('old', 'pw', '1.8.0', '1.9.0'), extra = it2('extra', 'x', '1.0.0');
    const served = [urgent, extra, mine, old];
    expect(inDecideOrder(served, [mine, urgent]).map((x: { key: string }) => x.key)).toEqual(['mine', 'old', 'urgent', 'extra']);
    expect(inDecideOrder([old], [mine]).map((x: { key: string }) => x.key), 'a replaced row whose newer one is not listed still shows').toEqual(['old']);
  });
});

// R11-01: a found-running service in scope is a Review to-do that declares it (pkg/facts todoReview's review:found row):
// the only one opens its declare door, several Home's found-running lens, the count the row's own
describe('the found-running to-do', () => {
  const base = { agent: false, label: 'x', findings: [], waits: [], decisions: [], drafts: [], ciGap: null } as never as AttInput;
  const review = (row: string) => attentionOfServed({ ...base, served: { decide: [], fix: [], review: asRows(row) } })!.review;
  it('names the only service and opens its declare door', async () => {
    const { declareHref } = await import('./api/entity.ts');
    const [x] = review('review:found 1 k8s:c1%2Fshop%2FDeployment%2Fcart cart');
    expect(x).toMatchObject({ key: 'review:found', svc: 'cart', title: 'Declare cart, which Pacto found running with no contract', href: declareHref({ name: 'cart', key: 'k8s:c1%2Fshop%2FDeployment%2Fcart' }) });
  });
  it('counts several and opens the found-running lens', () => {
    const [x] = review('review:found 3');
    expect(x.title).toBe('Declare the services Pacto found running with no contract');
    expect(x.href).toContain('lens=inferred');
  });
});

// rule 7 landing: a next step says whether it asks an operation of its reader where it lands (data-next-role)
it('a next step acts only when it asks its reader to approve or place, never to look or to ask someone', () => {
  const A = attentionOf({ agent: false, label: 'x', findings: [], waits: [], decisions: [], drafts: [], ciGap: null })!;
  expect(nextOf(A, 'pay', '1.9.0')!.acts, 'follow a version to production').toBe(false);
  expect(nextOf(A, 'pay', '', [])!.acts, 'place it, or ask the platform team to').toBe(nextOf(A, 'pay', '', [])!.href === '#/build/path');
});
