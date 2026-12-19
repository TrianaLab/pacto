// cold test 10 B5: the approval policy line is generated from the approval rule, the decision page lists who can approve
// with an Ask them action, and the decision page, the operation toast and the confirm dialog say the one rule.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

vi.mock('./api/entity.ts', async (orig) => ({ ...(await orig<typeof import('./api/entity.ts')>()), resolve: async (_k: string, name: string) => ({ key: `team:${name}` }) }));
import { api } from '../../lib/api.ts';
import { approvalLine, teamsOf, approversOf, askHref } from './approvalRule.ts';
import { decisionOf } from './api/decision.ts';
import { modelOf } from './api/delivery.ts';
import DlvDecision from '../views/delivery/DlvDecision.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });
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
  it('lists every member of the teams asked but the asker, and Ask them mails them a link to the decision', async () => {
    team();
    const who = await approversOf(['payments'], 'alice@example.com');
    expect(who).toEqual([{ name: 'sam@example.com', email: 'sam@example.com' }]);
    expect(askHref(who, 'Restore hooks in prod', 'https://x/#/d')).toBe('mailto:sam@example.com?subject=Please%20approve%3A%20Restore%20hooks%20in%20prod&body=Restore%20hooks%20in%20prod%20waits%20for%20your%20approval%20in%20Pacto%3A%20https%3A%2F%2Fx%2F%23%2Fd');
  });
  it('the decision of a request its asker may not decide says the rule, lists the approvers and offers Ask them', async () => {
    team();
    const ENV = { asOf: '2026-12-18T10:00:00Z', completeness: 'complete', moving: [], ladders: [], environments: [{ environment: 'prod', namespace: 'prod', service: 'hooks', stage: 'hooks' }] } as never;
    const A = { operation: { metadata: { namespace: 'prod', name: 'hooks-restore-1' }, spec: { type: 'delivery.pacto.trianalab.io/restore', stage: 'hooks', actor: { user: 'alice@example.com' } },
      status: { phase: 'Held', question: 'Restore hooks? Asked of: payments', plan: { verdicts: [] } } }, actions: ['cancel'], decisionRefusal: 'OwnChange', environment: 'prod' } as never;
    const D = decisionOf(A, modelOf(ENV, null), ENV, null);
    const rule = approvalLine(['payments']);
    expect(D.waits).toBe(`Waiting until ${rule}.`);
    expect(D.asked).toEqual({ teams: ['payments'], line: rule, me: 'alice@example.com' });
    const d = document.createElement('div'); document.body.append(d);
    app = mount(DlvDecision, { target: d, props: { D, id: 'hooks-restore-1' } });
    await settle();
    expect(d.querySelector('[data-rule]')!.textContent).toBe('Someone in team payments other than you approves.');
    expect(d.querySelector('[data-approvers]')!.textContent).toMatch(/^Who can approve: sam@example\.com\. Ask them$/);
    expect(d.querySelector<HTMLAnchorElement>('[data-ask-them]')!.href).toMatch(/^mailto:sam@example\.com\?subject=Please%20approve%3A%20Restore%20hooks%20in%20prod&body=.*hooks-restore-1/);
    expect(d.textContent).not.toMatch(/agents may prepare/);
  });
});
