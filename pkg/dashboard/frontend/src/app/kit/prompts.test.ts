// The Agent prompt text, word for word: each case gives the spec builder its inputs (team, consumers, version,
// repository, payoff, plan), and the prompt has to be the one recorded in prompts.fixtures.json. The signed-in person,
// asOf and completeness are set to the recorded ones.
import { teamOwnerKey } from '../../lib/team.ts';
import { describe, it, expect, beforeEach } from 'vitest';
import fixtures from './prompts.fixtures.json';
import { apText, probSpec, readinessSpec, decSpec, fixAllSpec, envSpec, ownerPolicySpec, costSpec, emptySpec, actSpec, btnSpec, connJSON, promptCtx, agentTools, agtFor, type Problem } from './prompts.ts';
import { scope, inScope, scopeLabel, showParam } from './scope.ts';
import { contactLink } from './kit.ts';
import { CI_STEP } from './vocab.ts';
import { fromWire } from '../data/fact.svelte.ts';

const fx = fixtures as Record<string, { hash?: string; html: string }>;
const rec = (id: string) => JSON.parse(fx[id].html);
const P: Problem[] = [
  { v: { name: 'a<b', team: 't1', consumers: 2, version: '1.2.0' }, pk: 'checks:a<b:runtime', text: 'a<b runtime: 2 checks fail <now>', sev: 'err', dim: 'runtime' },
  { v: { name: 'c', team: 't2', consumers: 0, version: '2.0.0' }, pk: 'range:c:zz-none', text: 'c accepts zz-none ^1 but 2.0 runs', sev: 'warn', dim: 'deps' },
  { v: { name: 'f', consumers: 1, version: '1.0.0' }, pk: 'checks:f:contract', text: 'f contract: SCHEMA_TYPE at spec', sev: 'warn', dim: 'contract' },
  { v: { name: 'e', consumers: 1, version: '1.0.0' }, pk: 'checks:e:health', text: 'e health: no evidence', sev: 'unknown', dim: 'health' },
].map((p, i) => ({ ...p, payoff: rec('probspec-' + i).payoff, v: { ...p.v, repo: rec('probspec-' + i).repo } }));

beforeEach(() => {
  Object.assign(promptCtx, { actor: 'alice@acme.io', asOf: fx.asof.html, completeness: fx.comp.html });
  scope.mine = [{ label: fx.myteam.html, key: teamOwnerKey(fx.myteam.html) }];
  history.replaceState(null, '', '#/');
});

describe('Agent prompts match the recorded prompts word for word', () => {
  P.forEach((p, i) => it(`probSpec ${p.pk}`, () => expect(apText(probSpec(p))).toBe(rec('probspec-' + i).text)));

  it('probSpec of the attention list\'s range key, which names the service only, reads no undefined', () => {
    const t = apText(probSpec({ v: { name: 'c' }, pk: 'range:c', text: 'c calls ledger outside its range', sev: 'warn', dim: 'deps' } as Problem));
    expect(t).not.toMatch(/undefined/);
    expect(t).toContain("Make c's dependency out of range fit the version that runs");
  });
  it('probSpec of a held change', () => {
    const v = { name: 'h', team: 't', consumers: 3, version: '3.1.0' };
    expect(apText(probSpec({ v, pk: 'held:h', text: 'h 4.0.0 removes an operation 2 consumers call', sev: 'err', dim: 'deps', payoff: rec('probspec-held').payoff }))).toBe(rec('probspec-held').text);
  });
  it('readinessSpec', () => {
    expect(apText(readinessSpec({ name: 'r-1', team: 't', repo: rec('readiness').repo }, { score: 40, minScore: 70, expires: '2026-12-01' }))).toBe(rec('readiness').text);
    expect(apText(readinessSpec({ name: 'r', repo: rec('readiness-none').repo }, null))).toBe(rec('readiness-none').text);
  });
  it('decSpec of a decision a person takes', () => {
    expect(apText(decSpec({ title: 'Approve: raise <x>', ev: 'Three checks pass', why: 'You approve production placements for x and are not the author', act: 'approve:zzz', outcome: 'raise x' }))).toBe(rec('decspec').text);
  });
  it('fixAllSpec over problems and decisions, the biggest payoff first', () => {
    const pays = rec('fixall').payoffs;
    expect(apText(fixAllSpec('scope team-a', P.map((p, i) => ({ ...p, payoff: pays[i] })), [{ title: 'Approve: raise <x>', ev: 'ok', why: 'w', act: 'approve:zzz' }, { title: 'no act', ev: 'e', why: 'w' }],
      // the summary's figures are the served todo.fix and todo.decide of the scope (round 4, item 14)
      { fix: fromWire({ key: 'todo.fix', total: 4, known: true, rows: [], unit: 'problem', scope: {}, asOf: '' }), decide: fromWire({ key: 'todo.decide', total: 1, known: true, rows: [], unit: 'decision', scope: {}, asOf: '' }) }))).toBe(rec('fixall').text);
  });
  it('envSpec, renew and delete', () => {
    expect(apText(envSpec({ name: 's' }, { name: 'pr-1', lifetime: 'temporary', expires: '2026-12-01', expired: true, owner: { team: 't', dri: 'bob' } }))).toBe(rec('envspec').text);
    expect(apText(envSpec({ name: 's' }, { name: 'pr-1', lifetime: 'temporary', owner: {} }, true))).toBe(rec('envspec-del').text);
  });
  it('costSpec reads the cost through the real tool, read-only, and never estimates', () => {
    const t = apText(costSpec('the fleet by team', 'from OpenCost on prod · as of now', 'pacto fleet cost --by owner', 'pacto_fleet_cost {by: owner}'));
    expect(t).toContain('read-only scope');
    expect(t).toContain('Read the cost of the fleet by team from OpenCost through Pacto.');
    expect(t).toContain('pacto fleet cost --by owner\nThrough MCP: pacto_fleet_cost {by: owner}');
    expect(t).toContain('1. Read the cost through pacto_fleet_cost; quote the source');
  });
  it('ownerPolicySpec', () => expect(apText(ownerPolicySpec('team <a>'))).toBe(rec('ownerpolicy').text));
  it('emptySpec', () => {
    history.replaceState(null, '', fx.emptyspec.hash);
    expect(apText(emptySpec({ textContent: 'No repository   connected yet' })!)).toBe(rec('emptyspec').text);
    // One CI instruction everywhere: the repository prompt says what the repository page says, never the retired action.
    expect(rec('emptyspec').text).toContain(CI_STEP);
    expect(rec('emptyspec').text).not.toContain('pacto-actions');
    expect(emptySpec({ textContent: 'nothing here' })).toBeNull();
  });
  it('actSpec from the server plan', () => {
    expect(apText(actSpec('claim:ext-<a>', rec('actionspec-claim')))).toBe(rec('actspec-claim').text);
    expect(apText(actSpec('settings-rollback:7', rec('actionspec-settings')))).toBe(rec('actspec-settings').text);
  });
  it('connJSON', () => expect(connJSON('read-only', 'https://pacto.acme.io')).toBe(fx.connjson.html));
});

describe('what the API did not answer stays unknown', () => {
  it('says so instead of inventing asOf, completeness, the person or the team', () => {
    Object.assign(promptCtx, { actor: '', asOf: '', completeness: '' }); scope.mine = [];
    const t = apText(decSpec({ title: 'Approve: x', ev: 'e', why: 'You approve x', act: 'approve:x' }));
    expect(t).toContain('- As of: unknown');
    expect(t).toContain('- Completeness: unknown');
    expect(t).toContain('a person reads your draft');
    expect(t).not.toMatch(/acme|alice|payments/);
    expect(apText(fixAllSpec('scope', P))).toContain('## Next command\npacto fleet attention\n');
  });
  it('leaves out the caller count it does not know', () => {
    expect(apText(probSpec({ ...P[0], v: { name: 'a<b' } }))).toContain('- Owned by no owner\n');
  });
});

describe('agents and scope', () => {
  it('picks the area tools of a route', () => {
    agentTools.overview = [['pacto_fleet_status', 'w', 'read-only']]; agentTools.delivery = [['pacto_delivery_inbox', 'w', 'read-only']];
    expect(agtFor(['stages', 'x'])).toBe(agentTools.delivery);
    expect(agtFor(['unknown-area'])).toBe(agentTools.overview);
  });
  it('scopes Home to my team, to the teams in ?show= or to everything', () => {
    scope.mine = [{ label: 'pay', key: 'team:pay' }, { label: 'bill', key: 'team:bill' }];
    expect(scopeLabel()).toBe('Showing pay');
    expect(inScope({ team: 'pay' }) && !inScope({ team: 'bill' })).toBe(true);
    history.replaceState(null, '', '#/?show=bill,inst:eu');
    expect(showParam()).toBe('bill,inst:eu');
    expect(inScope({ team: 'bill' }) && !inScope({ team: 'pay' })).toBe(true);
    expect(scopeLabel()).toBe('Showing bill, eu');
    history.replaceState(null, '', '#/services');
    expect(scopeLabel()).toBe('Showing everything');
    history.replaceState(null, '', '#/'); scope.mine = [];
    expect(inScope({ team: 'x' })).toBe(true);
  });
  it('makes links only of safe contact addresses', () => {
    expect(contactLink({ type: 'email', value: 'pay@x.io' })).toEqual({ href: 'mailto:pay@x.io', label: 'pay@x.io' });
    expect(contactLink({ type: 'slack', value: 'https://x.slack.com/archives/C1', purpose: '#pay' })).toEqual({ href: 'https://x.slack.com/archives/C1', label: 'Slack #pay' });
    expect(contactLink({ type: 'slack', value: '#pay' })).toEqual({ href: undefined, label: 'Slack #pay' });
    expect(contactLink({ type: 'docs', value: 'javascript:alert(1)' }).href).toBeUndefined();
    expect(contactLink({ type: 'url', value: 'https://status.x.io', purpose: 'oncall' })).toEqual({ href: 'https://status.x.io', label: 'Docs' });
  });
});

// cold test 11 C18: a button's prompt evidence is the data the page put on it, never the text scraped around it
describe('btnSpec evidence', () => {
  it('reads data-ev and data-codes, else the title, else names the read to make; never the page text around it', () => {
    document.body.innerHTML = '<section><nav>Home›payments-webhooks</nav><h1>payments-webhooks</h1><button data-ev="1.9.0 waits for test: every gate passes" data-codes="GATE_HELD">Approve 1.9.0 into test</button><button title="Approve the next version">Approve 2.0.0 into prod</button><button>Approve 3.0.0 into prod</button></section>';
    const [a, b, c] = [...document.querySelectorAll('button')] as HTMLElement[];
    const sa = btnSpec(a)!, sb = btnSpec(b)!, sc = btnSpec(c)!;
    expect(sa.ev).toEqual(['1.9.0 waits for test: every gate passes']);
    expect(sa.codes).toEqual(['GATE_HELD']);
    expect(sb.ev).toEqual(['Approve the next version']);
    expect(sc.ev?.[0]).toMatch(/^Read it through MCP first: /);
    expect(JSON.stringify([sa.ev, sb.ev, sc.ev])).not.toContain('Home›');
    document.body.innerHTML = '';
  });
});
