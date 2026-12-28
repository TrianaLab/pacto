// R6-05 (RC10, convergence round 2 item 13): a step's gates come from the server: the chips a marker draws are the step's
// rows in the groups the server gave them (byGroup over SegmentGate.group; a draft's proposed gate apart and never counted), and the
// count its host says is the served ladder.checks (pkg/facts, TestStepFacts), never the chips' length.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import StepGates from './StepGates.svelte';
import { PROPOSED_STATE } from '../../data/verdict.ts';
import { byGroup, knownGates } from '../../data/delivery.ts';
import { serveFacts, settle } from '../../data/facts.testkit.ts';
import type { Gate, Rung } from '../../data/delivery.ts';

const TYPES = ['check', 'impact', 'readiness', 'vuln', 'person', 'window', 'waves', 'budget', 'soak', 'verify'];
const r = { id: 'prod', name: 'prod' } as Rung;
// each gate as served, its group given (the server's GateGroups); a proposed gate is the reader's draft's
const g = (type: string, platform: boolean, state = 'pass'): Gate => ({ type, label: type, state, rule: '', platform, block: platform ? `b-${type}` : '', group: state === PROPOSED_STATE ? 'proposed' : ['soak', 'verify'].includes(type) ? 'after' : platform ? 'platform' : 'services' } as unknown as Gate);
const cases = Array.from({ length: 1 << TYPES.length }, (_, m) => TYPES.filter((_, i) => m & (1 << i))).filter((_, i) => i % 7 === 0);
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('StepGates: the rows drawn, the served count said (R6-05)', () => {
  it.each(cases.flatMap((ts) => [[ts.join(',') || 'none', ts.map((t, i) => g(t, i % 3 !== 2))] as const, [`${ts.join(',')} with one proposed`, [...ts.map((t, i) => g(t, i % 3 !== 2)), g('window', true, PROPOSED_STATE)]] as const]))('%s', async (_n, gs) => {
    const sp = byGroup(gs);
    serveFacts({ 'ladder.checks': { total: 42, known: true, rows: [], unit: 'gate' }, 'ladder.checksPlatform': { total: 40, known: true, rows: [], unit: 'gate' }, 'ladder.checksServices': { total: 2, known: true, rows: [], unit: 'gate' } });
    app = mount(StepGates, { target: document.body, props: { gs: knownGates([...gs]), r, from: 'test', ladder: 'main' } });
    flushSync();
    await settle();
    const host = document.querySelector('[data-step-gates]')!;
    expect(host.getAttribute('data-step-gates'), 'the served count, whatever the chips').toBe('42');
    const after = host.querySelectorAll('.lm-after:not(.lm-proposed) [data-gate]').length;
    const proposed = host.querySelectorAll('.lm-proposed [data-gate]').length;
    expect(host.querySelectorAll('[data-gate]').length - after - proposed, 'the rows drawn').toBe(sp.platform.length + sp.services.length);
    expect(proposed, 'R6-02: a proposed gate is drawn apart').toBe(sp.proposed.length);
    expect(after).toBe(sp.after.length);
  });
  it('a step still read, or one Pacto cannot tell, is said so and never drawn as a step with no gate (RC60)', () => {
    for (const [st, said] of [['loading', '…'], ['unknown', 'gates unknown']] as const) {
      app = mount(StepGates, { target: document.body, props: { gs: { state: st }, r, from: 'test', ladder: 'main' } });
      flushSync();
      expect(document.querySelector('[data-step-gates-unread]')?.textContent).toBe(said);
      expect(document.querySelector('[data-gate]')).toBeNull();
      unmount(app); app = null; document.body.innerHTML = '';
    }
  });
});
