// R11-03 (RC10, lane ax): one evaluation per step and candidate. The Stage page reads the decision page's own checks
// (stepEvaluation: the change waiting OR moving into the step, whoever decides it), the evaluation reads the recorded
// approvals and the step's pause, and a freeze or a pause is a state of the Stage, never a candidate a count adds.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { decisionChecklist } from '../api/delivery.ts';
import { candidateKey } from '../api/decision.ts';
import { nowCounts } from './delivery.ts';

const STEP = [{ type: 'person', state: 'holding', rule: 'A person from team payments approves', label: '', stages: 1 }, { type: 'check', state: 'clear', rule: 'The contract check passes', label: '', stages: 1 }];
const op = (status: object, hold?: object) => ({ ...(hold ? { hold } : {}), operation: { metadata: { namespace: 'prod', name: 'pay-1' }, spec: { type: 'promote', stage: 'pay', actor: { user: 'promoter' } }, status: { plan: { toVersion: '2.2.0', floor: { owners: ['payments'] } }, ...status } } }) as never;

describe('one evaluation per step and candidate (R11-03)', () => {
  it('a recorded approval reads approved while the change still moves, never "not run yet"', () => {
    const moving = decisionChecklist(op({ phase: 'Applying', approvals: [{ by: 'carol@acme.io', decision: 'approve', name: 'a' }] }), STEP);
    expect(moving[0].tri).toBe('OK');
    expect(moving[0].text).toMatch(/^Approval: approved by /);
  });
  it('a paused step asks nobody: its approval never reads "waits for a person"', () => {
    const paused = decisionChecklist(op({ phase: 'Held' }, { kind: 'paused', why: 'promoter not seen' }), STEP);
    expect(paused[0].text).toBe('Approval: nobody is asked while the Stage is paused');
    expect(paused.some((c) => /waits for a person/.test(c.text))).toBe(false);
    // a freeze keeps the decision offered (delivery_step.go blocks): the approval still waits
    expect(decisionChecklist(op({ phase: 'Held' }, { kind: 'frozen' }), STEP)[0].text).toMatch(/waits for a person/);
  });
  it('the Stage finds the candidate the decision page reads: the waiting one, else the moving one, else the row\'s hold', () => {
    const env = { environments: [{ service: 'pay', environment: 'prod', namespace: 'prod', stage: 'pay', heldOperation: 'pay-0' }], moving: [{ service: 'pay', environment: 'prod', namespace: 'prod', name: 'pay-2' }] } as never;
    expect(candidateKey('pay', 'prod', env, { held: [{ service: 'pay', namespace: 'prod', name: 'pay-3', stage: 'pay', environment: 'prod' }] } as never)).toBe('prod/pay-3');
    expect(candidateKey('pay', 'prod', env, { held: [] } as never)).toBe('prod/pay-2');
    expect(candidateKey('pay', 'prod', { environments: (env as { environments: unknown[] }).environments } as never, null)).toBe('prod/pay-0');
    expect(candidateKey('pay', 'test', env, null)).toBe('');
  });
  it('a freeze or a pause on the map is the Stage\'s state: no Waiting count adds it', () => {
    const tok = (key: string, hold?: 'frozen' | 'paused') => ({ key, st: 'held', ...(hold ? { hold } : {}) }) as never;
    const c = nowCounts({ toks: [tok('prod/pay-1'), tok('frozen:prod/orders', 'frozen'), tok('paused:prod/web', 'paused')], asked: [], movingTotal: 0 });
    expect(c.waiting.total).toBe(1);
  });
  it('no delivery view evaluates a step itself: gates come from stepEvaluation or the decision read', () => {
    const dir = join(__dirname, '../../views/delivery');
    for (const f of readdirSync(dir).filter((x) => x.endsWith('.svelte'))) {
      expect(readFileSync(join(dir, f), 'utf8'), `${f} calls decisionChecklist itself`).not.toMatch(/\bdecisionChecklist\(/);
    }
  });
});
