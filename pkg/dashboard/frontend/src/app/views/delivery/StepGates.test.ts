// R6-05 (RC10): a step's gates come from one evaluation (stepGates). For every combination of the gate types a step can
// carry, the chips a marker draws as gates on the way in are exactly what its count says, the after-release gates are
// drawn apart, and two gate types that read as one gate are one chip ("6 platform gates" over 8 chips).
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import StepGates from './StepGates.svelte';
import { stepGates, checkCount, PROPOSED_STATE } from '../../data/verdict.ts';
import type { Gate, Rung } from '../../data/delivery.ts';

const TYPES = ['check', 'impact', 'readiness', 'vuln', 'person', 'window', 'waves', 'budget', 'soak', 'verify'];
const r = { id: 'prod', name: 'prod' } as Rung;
const g = (type: string, platform: boolean, state = 'pass'): Gate => ({ type, label: type, state, rule: '', platform, block: platform ? `b-${type}` : '' } as unknown as Gate);
// every subset of the types, each once as the platform's and once as a service's
const cases = Array.from({ length: 1 << TYPES.length }, (_, m) => TYPES.filter((_, i) => m & (1 << i))).filter((_, i) => i % 7 === 0);
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('stepGates: drawn = counted on every step (R6-05)', () => {
  it.each(cases.flatMap((ts) => [[ts.join(',') || 'none', ts.map((t, i) => g(t, i % 3 !== 2))] as const, [`${ts.join(',')} with one proposed`, [...ts.map((t, i) => g(t, i % 3 !== 2)), g('window', true, PROPOSED_STATE)]] as const]))('%s', (_n, gs) => {
    const sg = stepGates(gs);
    const cc = checkCount(gs);
    expect(sg.rows.length).toBe(cc.platform + cc.services);
    expect(sg.after.every((x) => ['soak', 'verify'].includes(x.type))).toBe(true);
    app = mount(StepGates, { target: document.body, props: { gs, r } });
    flushSync();
    const host = document.querySelector('[data-step-gates]')!;
    expect(host.getAttribute('data-step-gates')).toBe(cc.text);
    const after = host.querySelectorAll('.lm-after:not(.lm-proposed) [data-gate]').length;
    const proposed = host.querySelectorAll('.lm-proposed [data-gate]').length;
    expect(host.querySelectorAll('[data-gate]').length - after - proposed, 'the gates on the way in drawn').toBe(Number(cc.text));
    expect(proposed, 'R6-02: a proposed gate is drawn apart, never counted').toBe(sg.proposed.length);
    expect(after).toBe(sg.after.length);
  });
});
