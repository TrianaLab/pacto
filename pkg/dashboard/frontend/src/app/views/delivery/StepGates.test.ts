// R6-05, R11-03: a step's gate chips: the release gates once per type, a draft's proposed gates and the gates judged after
// release drawn apart; how many gates the step holds is the served step.gates of the step (pkg/facts), never a count of
// the chips, and a step whose fact is unread or unknown claims no figure.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import StepGates from './StepGates.svelte';
import { PROPOSED_STATE } from '../../data/verdict.ts';
import { serveFacts, settle } from '../../data/facts.testkit.ts';
import type { Gate, Rung } from '../../data/delivery.ts';

const r = { id: 'prod', name: 'prod' } as Rung;
const g = (type: string, state = 'pass'): Gate => ({ type, label: type, state, rule: '', platform: true, block: `b-${type}` } as unknown as Gate);
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });

describe('StepGates (R11-03)', () => {
  it('says the served step.gates and draws proposed and after-release gates apart', async () => {
    serveFacts({ 'step.gates|||||main/staging>prod': { total: 4, known: true, unit: 'gate', rows: ['b-check', 'b-impact', 'b-soak', 'b-x'] } });
    const gs = [g('check'), g('impact'), g('impact'), g('soak'), g('window', PROPOSED_STATE)];
    app = mount(StepGates, { target: document.body, props: { gs, r, step: 'main/staging>prod' } });
    flushSync();
    await settle();
    const host = document.querySelector('[data-step]')!;
    expect(host.getAttribute('data-step-gates'), 'the served total, never the 2 chips on the way in').toBe('4');
    expect(host.querySelectorAll('.lm-proposed [data-gate]').length).toBe(1);
    expect(host.querySelectorAll('.lm-after:not(.lm-proposed) [data-gate]').length).toBe(1);
    expect(host.querySelectorAll(':scope > [data-gate]').length, 'one chip per type').toBe(2);
  });
  it('claims no figure while unknown', async () => {
    serveFacts({});
    app = mount(StepGates, { target: document.body, props: { gs: [g('check')], r, step: 'main/staging>prod' } });
    await settle();
    expect(document.querySelector('[data-step]')!.hasAttribute('data-step-gates')).toBe(false);
  });
});
