// cold test 9 B1: the checklist draws each gate's record: a failing gate with what makes it pass, an accepted gate as
// accepted (never ✓), and a summary line that never counts either as a pass.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Checklist from './Checklist.svelte';
import type { Check } from '../data/verdict.ts';
import { serveFacts, settle } from '../data/facts.testkit.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('Checklist', () => {
  it('draws the record: remedy under a failing gate, accepted apart from a pass', async () => {
    // the record and the summary are the server's (GET /api/delivery/steps, pkg/facts step.*): the list draws them
    const checks: Check[] = [
      { gate: 'budget', label: 'Progressive rollout', tri: 'Problem', state: 'fail', text: 'Progressive rollout: Only 12% of the error budget remains; this gate needs at least 25%', remedy: 'It passes on its own once at least 25% of the budget remains again' },
      { gate: 'vuln', label: 'Vulnerability check', tri: 'OK', state: 'accepted', by: 'Alice', text: 'Vulnerability check: Pacto could not tell, accepted by Alice' },
      { gate: 'check', label: 'Contract check', tri: 'OK', state: 'pass', text: 'Contract check: OK' },
    ];
    const fact = (total: number, rows: string[] = []) => ({ total, known: true, rows, unit: 'gate' });
    serveFacts({ 'step.checks': fact(3), 'step.checksFailing': fact(1, ['budget']), 'step.checksAccepted': fact(1, ['vuln']), 'step.checksPassing': fact(1), 'step.checksWaiting': fact(0), 'step.checksUnknown': fact(0), 'step.checksNotRun': fact(0), 'step.checksNotHere': fact(0) });
    app = mount(Checklist, { target: document.body, props: { checks, step: 'payments/prod' } });
    flushSync();
    await settle();
    const rows = [...document.querySelectorAll('[data-check]')];
    expect(rows.map((r) => r.getAttribute('data-state'))).toEqual(['fail', 'accepted', 'pass']);
    expect(rows[0].querySelector('[data-check-remedy]')!.textContent).toMatch(/passes on its own once at least 25%/);
    expect(rows[1].querySelector('.g')!.textContent).not.toBe('✓');
    expect(document.querySelector('[data-gates-said]')!.textContent).toContain('3 gates: one does not pass (Budget), 1 accepted (Vuln), one passes');
  });
  it('keeps a check\'s failed call out of its words, in data-cause and the title (cold test 10 B4)', () => {
    app = mount(Checklist, { target: document.body, props: { checks: [{ gate: 'pacto.backup', label: 'Backup', tri: "Can't tell", text: "Backup: Can't tell, Pacto could not read the backup offering of configuration backup", cause: 'no embedded bundle' }] } });
    flushSync();
    const row = document.querySelector('[data-check]')!;
    expect(row.textContent).not.toContain('embedded');
    expect(row.getAttribute('data-cause')).toBe('no embedded bundle');
    expect(row.getAttribute('title')).toBe("Backup: Can't tell, Pacto could not read the backup offering of configuration backup · Cause: no embedded bundle");
  });
});
