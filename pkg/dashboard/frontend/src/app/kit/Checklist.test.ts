// cold test 9 B1: the checklist draws each gate's record: a failing gate with what makes it pass, an accepted gate as
// accepted (never ✓), and a summary line that never counts either as a pass.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Checklist from './Checklist.svelte';
import { budgetRecord, type Check } from '../data/verdict.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('Checklist', () => {
  it('draws the record: remedy under a failing gate, accepted apart from a pass', () => {
    const { sentence, ...b } = budgetRecord(12, 25);
    const checks: Check[] = [
      { gate: 'budget', label: 'Progressive rollout', text: `Progressive rollout: ${sentence}`, ...b },
      { gate: 'vuln', label: 'Vulnerability check', tri: 'OK', state: 'accepted', by: 'Alice', text: 'Vulnerability check: Pacto could not tell, accepted by Alice' },
      { gate: 'check', label: 'Contract check', tri: 'OK', text: 'Contract check: OK' },
    ];
    app = mount(Checklist, { target: document.body, props: { checks } });
    flushSync();
    const rows = [...document.querySelectorAll('[data-check]')];
    expect(rows.map((r) => r.getAttribute('data-state'))).toEqual(['fail', 'accepted', 'pass']);
    expect(rows[0].querySelector('[data-check-remedy]')!.textContent).toMatch(/passes on its own once at least 25%/);
    expect(rows[1].querySelector('.g')!.textContent).not.toBe('✓');
    expect(document.querySelector('[data-gates-said]')!.textContent).toBe('3 checks: one does not pass (Progressive rollout), 1 accepted by Alice (Vulnerability check), one passes');
  });
  it('keeps a check\'s failed call out of its words, in data-cause and the title (cold test 10 B4)', () => {
    app = mount(Checklist, { target: document.body, props: { checks: [{ gate: 'pacto.backup', label: 'Backup', tri: "Can't tell", text: "Backup: Can't tell, Pacto could not read the backup offering of configuration backup", cause: 'no embedded bundle' }] } });
    flushSync();
    const row = document.querySelector('[data-check]')!;
    expect(row.textContent).not.toContain('embedded');
    expect([row.getAttribute('data-cause'), row.getAttribute('title')]).toEqual(['no embedded bundle', 'Cause: no embedded bundle']);
  });
});
