// cold test 7 C1, W9 (B5): a gate the server serves with accept (only an Unknown) is pinned next to Approve with "I accept:
// <reason>", and Approve stays disabled until each is ticked; a gate that passes, one that fails, one that is not
// applicable and a person's approval the change waits for ask nothing. The ticked gates' served accepts are what the
// decision write sends
import { describe, it, expect, afterEach, vi } from 'vitest';
import { api } from '../../lib/api.ts';
import { mount, unmount, flushSync } from 'svelte';
import ActionConfirm from './ActionConfirm.svelte';
import { ui } from '../ui.svelte.ts';
import { checksIdle } from './fieldCheck.testkit.ts';
import { acceptedUnknowns } from '../data/delivery.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const checks = [
  { gate: 'waves', label: 'Progressive rollout', tri: "Can't tell", kind: 'Unknown', accept: true, accepts: [{ gate: 'waves', check: 'pacto.errorbudget' }], text: "Progressive rollout: Can't tell, at least 25% of the error budget remains. The approver accepts it in the Approve dialog", why: 'at least 25% of the error budget remains' },
  { gate: 'check', label: 'Contract', tri: 'OK', kind: 'Pass', text: 'Contract: OK' },
  { gate: 'vuln', label: 'Vulnerability check', tri: 'Problem', kind: 'Fail', text: 'Vulnerability check: 1 critical' },
  { gate: 'window', label: 'Change window', tri: "Can't tell", kind: 'NotApplicable', na: true, text: 'Change window: not here' },
  { gate: 'person', label: 'Approval', tri: "Can't tell", text: 'Approval: waits for a person', wait: true },
];
const put = (id: string) => { ui.dialog = { kind: 'x' } as never; const d = document.createElement('div'); document.body.append(d); app = mount(ActionConfirm, { target: d, props: { id, action: 'local', plan: { title: 'Approve: pw 1.10.0 into prod', plan: ['moves prod'], checks } as never } }); flushSync(); return d; };

describe('the confirm step accepts each gate it cannot tell', () => {
  it('pins one I accept box per unknown gate next to Approve and enables Approve once all are ticked', () => {
    const d = put('approve:payments/op-1');
    // cold test 8 C2: in the dialog's own flow, never in the sticky foot, and worded so 25% never reads as known
    expect(d.querySelector('.dlg-foot [data-accept-gate]')).toBeNull();
    const boxes = [...d.querySelectorAll<HTMLInputElement>('[data-accept-gate]')];
    expect(boxes.map((b) => b.dataset.acceptGate)).toEqual(['waves']);
    expect(d.querySelector('[data-accept] label')!.textContent!.trim()).toBe("Progressive rollout. Unknown: Pacto can't tell whether at least 25% of the error budget remains. Tick to accept the risk. The record names the check pacto.errorbudget.");
    const btn = d.querySelector<HTMLButtonElement>('[data-confirm]')!;
    expect(btn.disabled).toBe(true);
    expect(acceptedUnknowns.get('payments/op-1')).toEqual([]);
    boxes[0].click(); flushSync();
    expect(btn.disabled).toBe(false);
    expect(acceptedUnknowns.get('payments/op-1')).toEqual([{ gate: 'waves', check: 'pacto.errorbudget' }]);
  });
  // cold test 15 M6: the gates sit right after What will happen, above the facts, never below the fold behind the footer
  it('draws the gates before the facts', () => {
    ui.dialog = { kind: 'x' } as never; const d = document.createElement('div'); document.body.append(d);
    app = mount(ActionConfirm, { target: d, props: { id: 'approve:payments/op-1', action: 'local', plan: { title: 'Approve: pw', plan: ['moves prod'], checks, facts: [['Signer', 'alice']] } as never } }); flushSync();
    const gates = d.querySelector('.checklist')!, facts = d.querySelector('.dlg-facts')!;
    expect(gates.compareDocumentPosition(facts) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
  // R7-07 (RC50) with R6-19 (RC05): a Reject ticks no gate, but asks why: Reject stays off until the reason reads as one
  // R15-forms: the reason's verdict is the server's one reason rule (POST /api/field-check), answered as the server answers
  it('asks no gate on a Reject, only why, and Reject is on once the reason holds', async () => {
    const check = vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.value.trim() ? [] : [{ code: 'ReasonRequired', path: 'reason', message: 'say why you reject it: the record keeps it' }] }) as never);
    const d = put('hold:payments/op-1');
    await checksIdle(); flushSync();
    expect(d.querySelectorAll('[data-accept-gate]')).toHaveLength(0);
    const btn = d.querySelector<HTMLButtonElement>('[data-confirm]')!;
    expect(btn.disabled).toBe(true);
    const t = d.querySelector<HTMLTextAreaElement>('[data-reject-note]')!;
    t.value = 'readiness must reach 80 first'; t.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    await checksIdle(); for (let i = 0; i < 5; i++) await Promise.resolve(); flushSync();
    expect(check).toHaveBeenLastCalledWith({ rule: 'reason', what: 'why you reject it', value: 'readiness must reach 80 first', path: 'reason' });
    expect(btn.disabled).toBe(false);
    vi.restoreAllMocks();
  });
  // cold test 14 C4: the shared dialog opens at its top with its title focused, never on the Approve button at its foot
  it('opens at its top with the title focused', () => {
    const d = put('approve:payments/op-1');
    const dlg = d.querySelector<HTMLElement>('[role=dialog]')!;
    expect(document.activeElement).toBe(dlg.querySelector('h2'));
    expect(dlg.scrollTop).toBe(0);
  });
});

// cold test 16 C2: a dialog taller than the window casts a shadow over its foot while more of it is below, and none at the end
describe('the shared dialog body says when it scrolls', () => {
  it('marks more below until the reader reaches the end', () => {
    const d = put('approve:payments/op-1');
    const el = d.querySelector<HTMLElement>('.dlg')!;
    let top = 0;
    Object.defineProperty(el, 'scrollHeight', { configurable: true, get: () => 966 });
    Object.defineProperty(el, 'clientHeight', { configurable: true, get: () => 690 });
    Object.defineProperty(el, 'scrollTop', { configurable: true, get: () => top, set: (v: number) => { top = v; } });
    el.dispatchEvent(new Event('scroll'));
    expect(el.hasAttribute('data-more-below')).toBe(true);
    top = 276; el.dispatchEvent(new Event('scroll'));
    expect(el.hasAttribute('data-more-below')).toBe(false);
  });
});

// R17-27 (RC96): a confirm that removes something draws the one destructive style, never the green of a publish
describe('a destructive confirm', () => {
  it('draws Discard as danger and Approve as primary', () => {
    const d = put('discard:preview-1');
    expect(d.querySelector('[data-confirm]')!.className).toContain('danger');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    const e = put('approve:payments/op-1');
    expect(e.querySelector('[data-confirm]')!.className).toContain('primary');
  });
});
