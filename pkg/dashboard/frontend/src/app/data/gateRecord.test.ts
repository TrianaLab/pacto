// cold test 10 B1's agreement of the decision page, its dialog, the strip and the Stage is data/steps.surfaces.test.ts, on
// the server's one step evaluation (RC10); this file keeps the decision records that are no gate list.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { decisionOf } from './api/decision.ts';
import { decisionPlan, modelOf, setHeld } from './api/delivery.ts';
import DlvDecision from '../views/delivery/DlvDecision.svelte';
import ActionConfirm from '../kit/ActionConfirm.svelte';
import SvcLadder from '../views/entity/SvcLadder.svelte';
import { serveFacts } from './facts.testkit.ts';
import { ui } from '../ui.svelte.ts';

let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { for (const a of apps) unmount(a); apps = []; document.body.innerHTML = ''; });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const put = (C: any, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C, { target: d, props } as never)); return d; };
// the strip's words beside its mark
// the pill reads the short form (R18-43): the page's sentence with each gate-name list taken out; its title holds it whole
const unnamed = (t: string) => { let o = '', depth = 0; for (const ch of t) { if (ch === '(') depth++; if (!depth) o += ch; if (ch === ')') depth--; } return o.replace(/ +,/g, ',').replace(/ +$/, ''); };
const chipFull = (d: Element, page: Element) => { const t = d.querySelector('.lad-gate')!.getAttribute('title')!, p = page.querySelector('[data-gates-said]')!.textContent!; expect(t).toContain(p); return unnamed(p); };
const chipSaid = (d: Element) => { const c = d.querySelector('.lad-gate')!; return c.textContent!.replace(c.querySelector('.g')!.textContent!, '').trim(); };
const rows = (d: Element) => [...d.querySelectorAll('[data-check]')].map((li) => [li.getAttribute('data-check'), li.getAttribute('data-state'), li.querySelector('.t1')!.textContent!.trim()]);

// test → prod, where another service's Stage runs an error budget gate that holds (the step's budget gate is holding)
const STEP = [{ type: 'check', state: 'clear', rule: 'The contract check passes', stages: 2 }, { type: 'budget', state: 'holding', rule: 'At least 25% of the error budget remains', stages: 1 }, { type: 'person', state: 'holding', rule: 'A person from team payments approves', stages: 2 }];
const ENV = { asOf: '2026-12-18T10:00:00Z', completeness: 'complete', moving: [],
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['test', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'test', to: 'prod', stages: 2, gates: STEP }] }],
  environments: [{ environment: 'test', namespace: 'test', service: 'hooks', stage: 'hooks', version: '1.9.0' }, { environment: 'prod', namespace: 'prod', service: 'hooks', stage: 'hooks', version: '1.8.0', held: 1 }] } as never;
const op = (verdicts: object[], status: object = { phase: 'Held' }) => ({ operation: { metadata: { namespace: 'prod', name: 'hooks-1-9-0' }, spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'hooks', actor: { user: 'promoter' } },
  status: { plan: { toVersion: '1.9.0', verdicts, floor: { owners: ['payments'] } }, ...status } }, actions: ['approve', 'reject'], environment: 'prod' }) as never;
const strip = () => put(SvcLadder, { m: { name: 'hooks', version: '1.9.0', targets: [], dlv: { ladder: { id: 'web', name: 'web', path: ['test', 'prod'] }, rows: [{ env: 'test', cluster: 'c', held: false, unknown: false, ver: '1.9.0' }, { env: 'prod', cluster: 'c', held: true, unknown: false, ver: '1.8.0' }], from: 'stages', why: '' } } });

async function surfaces(A: never) {
  const M = modelOf(ENV, null);
  const page = put(DlvDecision, { D: decisionOf(A, M, ENV, null), id: 'hooks-1-9-0' });
  // the inbox read replaces the held list after the page read it (the round 10 cause): the dialog still says the same
  setHeld([{ namespace: 'prod', name: 'hooks-1-9-0', service: 'hooks', stage: 'hooks', toVersion: '1.9.0', to: 'prod', type: 'delivery.pacto.trianalab.io/promote', owners: ['payments'] }]);
  const sp = await decisionPlan('approve:prod/hooks-1-9-0', async () => A);
  ui.dialog = { kind: 'x' } as never;
  const dialog = put(ActionConfirm, { id: 'approve:prod/hooks-1-9-0', plan: sp, action: 'local' });
  const lad = strip();
  await settle();
  return { page, dialog, lad };
}

describe('cold test 10 B3: Withdraw has its own plan, and a withdrawn decision keeps its record', () => {
  const restore = (status: object) => ({ operation: { metadata: { namespace: 'prod', name: 'hooks-restore-1' }, spec: { type: 'delivery.pacto.trianalab.io/restore', stage: 'hooks', actor: { user: 'alice@example.com' } }, status }, actions: ['cancel'], decisionRefusal: 'OwnChange', environment: 'prod' }) as never;
  it('plans a restore request that never sat in the held list, titled as a question and confirmed with Withdraw', async () => {
    setHeld([]);
    const sp = await decisionPlan('withdraw:prod/hooks-restore-1', async () => restore({ phase: 'Held' }));
    expect(sp).toMatchObject({ title: 'Withdraw this restore request?', go: 'Withdraw', signed: true });
    expect(sp!.plan).toContain('Its decision keeps a record, as Withdrawn');
    ui.dialog = { kind: 'x' } as never;
    const d = put(ActionConfirm, { id: 'withdraw:prod/hooks-restore-1', plan: sp, action: 'local' });
    await settle();
    expect(d.querySelector('h2')!.textContent).toBe('Withdraw this restore request?');
    expect(d.querySelector('[data-confirm]')!.textContent).toBe('Withdraw');
    expect(d.textContent).not.toMatch(/has no plan/);
  });
  it('reads a request concluded Cancelled as Withdrawn, a finished state like the others', async () => {
    const D = decisionOf(restore({ phase: 'Concluded', outcome: 'Cancelled', reason: 'Cancelled: cancelled before the pointer moved', times: { finished: '2026-12-18T12:40:00Z' } }), modelOf(ENV, null), ENV, null);
    expect(D.withdrawn).toBe(true);
    expect(D.status).toMatch(/^Withdrawn at 2026-12-18 \d\d:40: nothing changed on the Stage\.$/);
    expect(D.acts).toEqual([]);
    const page = put(DlvDecision, { D, id: 'hooks-restore-1' });
    await settle();
    expect(page.querySelector('h1')!.textContent).toBe('Restore hooks in prod');
    expect(page.querySelector('.del-st')!.textContent).toContain('Withdrawn');
    expect(page.textContent).not.toMatch(/not found/i);
  });
});

describe('cold test 10 C10: a one-off operation is no promotion', () => {
  it('a restore draws no ladder and words its impact from its own target', async () => {
    const A = { operation: { metadata: { namespace: 'prod', name: 'hooks-restore-2' }, spec: { type: 'delivery.pacto.trianalab.io/restore', stage: 'hooks', actor: { user: 'alice@example.com' }, params: { restore: { configuration: 'postgresql' } } },
      status: { phase: 'Held', question: 'Asked of: payments', plan: { verdicts: [], floor: { human: true, owners: ['payments'] } } } }, actions: ['cancel'], decisionRefusal: 'OwnChange', environment: 'prod' } as never;
    const D = decisionOf(A, modelOf(ENV, null), ENV, null);
    expect(D.where).toEqual([]);
    expect(D.impact).toBe('Restore hooks in prod acts on postgresql; no version moves, so its consumers keep calling the version that runs.');
    expect(D.plan[0]).toBe('Restore hooks in prod runs once someone in team payments other than you approves');
    const page = put(DlvDecision, { D, id: 'hooks-restore-2' });
    await settle();
    expect(page.textContent).not.toContain('Where is it now?');
    // a promotion keeps its ladder
    expect(decisionOf(op([]), modelOf(ENV, null), ENV, null).where.map((s) => s.name)).toEqual(['test', 'prod']);
  });
});

// unified audit round 1, U12 (RC11): a day-2 operation is its own record type. For every day-2 type, the record page, the
// Audit log row and its kind read it as an operation in the past tense, never as a promotion with gates and Roll back.
describe('U12: every day-2 operation reads as an operation, never a promotion', async () => {
  const { actWord, audKind } = await import('./api/audit.ts');
  for (const [t, noun, past] of [['restart', 'Restart', 'restarted'], ['pause', 'Freeze', 'froze'], ['resume', 'Unfreeze', 'unfroze'], ['scale-override', 'Scale', 'scaled'], ['rotate-secret', 'Secret rotation', 'rotated the secret of']]) {
    it(`a ${t} record`, async () => {
      const A = { operation: { metadata: { namespace: 'prod', name: `hooks-${t}-50` }, spec: { type: `delivery.pacto.trianalab.io/${t}`, stage: 'hooks', actor: { user: 'oidc:alice@example.com' } },
        status: { phase: 'Concluded', outcome: 'Succeeded', verification: 'Unverified', plan: { verdicts: [{ gate: 'pacto.check', result: 'Fail' }] }, times: { finished: '2026-12-18T12:40:00Z' } } }, actions: [], environment: 'prod' } as never;
      const D = decisionOf(A, modelOf(ENV, null), ENV, null);
      expect(D.title).toBe(`${noun} of hooks in prod`);
      expect(D.status).toMatch(new RegExp(`: alice@example\\.com ${past} hooks in prod\\.$`));
      expect(D.status).not.toMatch(/moved into|unverified/);
      expect(D.checks).toEqual([]);
      expect(D.where).toEqual([]);
      expect(D.acts).toEqual([]);
      expect(actWord(t)).toBe(past);
      expect(audKind({ kind: 'application/vnd.pacto.decision.v1+json', action: t })).toBe('operation');
    });
  }
  it('a promotion stays a decision', () => {
    expect(actWord('promote')).toBe('promoted');
    expect(audKind({ kind: 'application/vnd.pacto.decision.v1+json', action: 'approved' })).toBe('decision');
  });
});

// cold test 17 C3: an environment card reads the open to-dos the runtime tile counts, so it never says plain compliant
// beside a tile that names a finding
describe('the ladder cards read the one finding list', () => {
  it('says the open to-dos beside the compliance of an environment, and nothing where none is open', async () => {
    // the cards are a page of the served service.environments (kit/FactList)
    serveFacts({ 'service.environments': { total: 2, known: true, rows: ['test', 'prod'], unit: 'environment' } });
    const d = put(SvcLadder, { m: { name: 'hooks', version: '1.9.0', targets: [], dlv: { ladder: { id: 'web', name: 'web', path: ['test', 'prod'], gates: {} }, rows: [{ env: 'test', cluster: 'c', held: false, unknown: false, ver: '1.9.0' }, { env: 'prod', cluster: 'c', held: false, unknown: false, ver: '1.8.0' }], from: 'stages', why: '' } }, todos: { test: '1 open to-do' } });
    await settle();
    expect(d.querySelector('[data-rung="test"]')!.textContent).toContain(', 1 open to-do');
    expect(d.querySelector('[data-rung="prod"]')!.textContent).not.toContain('open to-do');
  });
});
