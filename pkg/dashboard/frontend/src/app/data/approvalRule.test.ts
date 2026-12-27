// cold test 10 B5: the approval policy line is generated from the approval rule, the decision page lists who can approve
// with an Ask them action, and the decision page, the operation toast and the confirm dialog say the one rule.
import { teamOwnerKey } from '../../lib/team.ts';
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

vi.mock('./api/entity.ts', async (orig) => ({ ...(await orig<typeof import('./api/entity.ts')>()), resolve: async (_k: string, name: string) => ({ key: teamOwnerKey(name) }) }));
import { api } from '../../lib/api.ts';
import { approvalLine, teamsOf, approversOf, askSaid } from './approvalRule.ts';
import { ui } from '../ui.svelte.ts';
import { forget } from './core.ts';
import { decisionOf } from './api/decision.ts';
import { modelOf } from './api/delivery.ts';
import DlvDecision from '../views/delivery/DlvDecision.svelte';
import TodoRail from '../kit/TodoRail.svelte';
import { readInput, attentionOf } from './attention.svelte.ts';
import { session } from '../../lib/session.svelte.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); delete (globalThis as { __pactoPeople?: unknown }).__pactoPeople; });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const team = () => vi.spyOn(api, 'fleetTeam').mockImplementation(async (k: string) => ({ members: k === 'team:payments' ? [{ identity: 'alice@example.com', email: 'alice@example.com' }, { identity: 'sam@example.com', email: 'sam@example.com' }] : [] }) as never);

describe('the approval rule in words', () => {
  it('reads the teams asked from the floor, else the question, and words the rule for the asker or an agent', () => {
    expect(teamsOf(['payments'])).toEqual(['payments']);
    expect(teamsOf([], 'Restore hooks? Asked of: payments, payments-leads')).toEqual(['payments', 'payments-leads']);
    expect(teamsOf(null, 'Asked of: any person, because no team is declared.')).toEqual([]);
    expect(approvalLine(['payments'])).toBe('someone in team payments other than you approves');
    expect(approvalLine(['payments'], { agent: true })).toBe('someone in team payments other than the agent and the person it acts for approves');
    expect(approvalLine([], { asker: 'alice' })).toBe('a person other than alice approves');
    expect(approvalLine(['payments'], { asker: 'Pacto' })).toBe('someone in team payments approves');
  });
  it('lists every member of the teams asked but the asker, and Ask them says the request waits in their To decide (cold test 11 B4)', async () => {
    team();
    const who = await approversOf(['payments'], 'alice@example.com');
    expect(who).toEqual([{ name: 'sam@example.com', email: 'sam@example.com' }]);
    expect(askSaid(who)).toBe('Link copied. The request waits in To decide for sam@example.com, on their Home, until someone decides: send them the link.');
    expect(askSaid(who, '2026-12-21 18:00')).toBe('Link copied. The request waits in To decide for sam@example.com, on their Home, until 2026-12-21 18:00, when it expires if nobody decides: send them the link.');
  });
  it('reads the approvers from the people directory Switch person uses when the host has one (cold test 11 B4)', async () => {
    const fleet = team();
    (globalThis as { __pactoPeople?: unknown }).__pactoPeople = [['alice', 'Alice', 'team payments', 'alice@example.com', ['payments']], ['sam', 'Sam', 'team payments', 'sam@example.com', ['payments']], ['carol', 'Carol', 'team orders', 'carol@example.com', ['orders']], ['pay-agent', 'pay-agent', 'an agent', '', []]];
    expect(await approversOf(['payments'], 'alice@example.com')).toEqual([{ name: 'Sam', email: 'sam@example.com', id: 'sam' }]);
    expect(fleet).not.toHaveBeenCalled();
  });
  it('the decision of a request its asker may not decide says the rule, lists the approvers and offers Ask them', async () => {
    team();
    const ENV = { asOf: '2026-12-18T10:00:00Z', completeness: 'complete', moving: [], ladders: [], environments: [{ environment: 'prod', namespace: 'prod', service: 'hooks', stage: 'hooks' }] } as never;
    const A = { operation: { metadata: { namespace: 'prod', name: 'hooks-restore-1' }, spec: { type: 'delivery.pacto.trianalab.io/restore', stage: 'hooks', actor: { user: 'alice@example.com' } },
      status: { phase: 'Held', question: 'Restore hooks? Asked of: payments', plan: { verdicts: [] } } }, actions: ['cancel'], decisionRefusal: 'OwnChange', environment: 'prod' } as never;
    const D = decisionOf(A, modelOf(ENV, null), ENV, null);
    // R11-16 (RC02): the attention query (the delivery reads the Home reads) lists it in To decide
    waitsInTheQuery(true);
    const rule = approvalLine(['payments']);
    expect(D.waits).toBe(`Waiting until ${rule}.`);
    expect(D.asked).toEqual({ teams: ['payments'], line: rule, me: 'alice@example.com' });
    const d = document.createElement('div'); document.body.append(d);
    app = mount(DlvDecision, { target: d, props: { D, id: 'hooks-restore-1' } });
    await settle();
    expect(d.querySelector('[data-rule]')!.textContent).toBe('Someone in team payments other than you approves.');
    // cold test 16 C8: it says the request already waits on the approver's Home, and Ask names the one approver
    await vi.waitFor(() => expect(d.querySelector('[data-approvers]')!.textContent).not.toBe('Reading who can approve…')); // the entity layer loads with the first ask
    expect(d.querySelector('[data-approvers]')!.textContent).toBe("Who can approve: sam@example.com. It already waits on sam@example.com's Home, under To decide. Copy the link for sam@example.com");
    // Ask them never opens a mail client: it copies the decision link and says where the request waits
    const write = vi.fn(async () => {}); Object.assign(navigator, { clipboard: { writeText: write } });
    d.querySelector<HTMLButtonElement>('[data-ask-them]')!.click();
    await settle();
    expect(write).toHaveBeenCalledWith(expect.stringMatching(/hooks-restore-1/));
    expect(ui.toast).toBe('Link copied. The request waits in To decide for sam@example.com, on their Home, until someone decides: send them the link.');
    expect(d.textContent).not.toMatch(/agents may prepare/);
  });
  // R11-16 (RC02): one fixture, two surfaces, each through its own real code: the approvers' Home (readInput for team
  // payments, attentionOf, the To decide rail) and the decision page (decisionOf, Approvers, waitsInToDecide). The page says
  // it waits on their Home, and offers the link, exactly when their To decide lists it; a decision their Home does not list
  // (paused, stopped, replaced) never claims it is there
  it('says it waits on their Home exactly when the approvers\' own To decide lists it (R11-16)', async () => {
    team();
    const ENV = { asOf: '2026-12-18T10:00:00Z', completeness: 'complete', moving: [], ladders: [], environments: [{ environment: 'prod', namespace: 'prod', service: 'hooks', stage: 'hooks' }] } as never;
    const A = { operation: { metadata: { namespace: 'prod', name: 'hooks-restore-1' }, spec: { type: 'delivery.pacto.trianalab.io/restore', stage: 'hooks', actor: { user: 'alice@example.com' } },
      status: { phase: 'Held', question: 'Restore hooks? Asked of: payments', plan: { verdicts: [] } } }, actions: ['cancel'], decisionRefusal: 'OwnChange', environment: 'prod' } as never;
    for (const listed of [false, true]) {
      forget();
      waitsInTheQuery(listed);
      vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: [], total: 0 } as never);
      vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [], hidden: 0 } as never);
      // team payments holds the service hooks (its Home is not the empty one); no repository lacks CI
      vi.spyOn(api, 'fleetEntities').mockImplementation(async (q: { kinds?: readonly string[] | null } = {}) => ({ entities: [], total: q.kinds?.includes('service') ? 1 : 0 }) as never);
      // the approvers' Home: sam, on team payments, reads that team's To decide
      session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'sam@example.com', groups: ['team-payments'] } as never; session.loaded = true;
      const model = attentionOf(await readInput({ scope: 'teams', teams: 'team:payments' }, 'the payments team'));
      const h = document.createElement('div'); document.body.append(h);
      const home = mount(TodoRail, { target: h, props: { probs: [], model, decide: { items: model!.decide, ask: {} as never } } });
      flushSync();
      // the rail lists a page of the served todo.decide rows (offset and rows), read once it lands
      await settle();
      const onHome = !!h.querySelector('[data-att="prod/hooks-restore-1"]');
      unmount(home); h.remove();
      // the decision page, read by the asker alice
      session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
      const d = document.createElement('div'); document.body.append(d);
      app = mount(DlvDecision, { target: d, props: { D: decisionOf(A, modelOf(ENV, null), ENV, null), id: 'hooks-restore-1', team: 'payments' } });
      await vi.waitFor(() => expect(d.querySelector('[data-approvers]')!.textContent).not.toBe('Reading who can approve…'));
      await vi.waitFor(() => expect(d.querySelector('[data-ask-waits]')?.getAttribute('data-ask-waits') ?? '').toBe(onHome ? '' : 'no'));
      expect(onHome, `the fixture lists it (${listed}) and their Home reads it`).toBe(listed);
      expect(!!d.querySelector('[data-ask-them]'), `listed ${listed}`).toBe(onHome);
      expect(d.textContent!.includes('already waits on'), `listed ${listed}`).toBe(onHome);
      unmount(app); app = undefined; d.remove();
    }
    session.data = null; session.loaded = false;
  });
});

// the delivery reads the attention query is built from: the decision is on its way (inflight) for the teams asked, or not
function waitsInTheQuery(listed: boolean) {
  // (convergence round 4, item 10) the approvers' To decide is the served decisions.waiting of their team (pkg/facts), the rows
  // their Home draws: it lists the decision exactly when it waits there. sam, on team payments, may decide it, so his served
  // To decide (todo.decide, RC02: the rows his Home lists) is the same row
  vi.spyOn(api, 'facts').mockImplementation(async (q: { keys?: string } = {}) => ({ facts: String(q.keys ?? '').split(',').map((key) => (key === 'decisions.waiting' || key === 'todo.decide'
    ? { key, total: listed ? 1 : 0, known: true, rows: listed ? ['prod/hooks-restore-1 hooks ? prod'] : [], unit: 'decision', scope: {}, asOf: '' }
    : { key, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' })) }) as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ asOf: '2026-12-18T10:00:00Z', completeness: 'complete', environments: [{ environment: 'prod', namespace: 'prod', service: 'hooks', stage: 'hooks' }] } as never);
  vi.spyOn(api, 'deliveryInbox').mockResolvedValue({ held: [] } as never);
  vi.spyOn(api, 'deliveryInflight').mockResolvedValue({ decisions: listed ? [{ namespace: 'prod', name: 'hooks-restore-1', service: 'hooks', stage: 'hooks', type: 'delivery.pacto.trianalab.io/restore', question: 'Restore hooks? Asked of: payments', owners: ['payments'], mayDecide: false }] : [] } as never);
}
