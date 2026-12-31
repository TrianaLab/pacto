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
const put = (id: string, more: object = {}) => { ui.dialog = { kind: 'x' } as never; const d = document.createElement('div'); document.body.append(d); app = mount(ActionConfirm, { target: d, props: { id, action: 'local', plan: { title: 'Approve: pw 1.10.0 into prod', plan: ['moves prod'], checks, ...more } as never } }); flushSync(); return d; };

// W9 (B5): what a decision sends is every unknown the operation serves (sp.accepts, delivery.AcceptsFor), never only
// the ones a step gate draws: a check no gate draws (pacto.published) and a raise's person gate are rows of their own
describe('the confirm step sends every unknown the floor asks', () => {
  const served = [{ gate: 'waves', check: 'pacto.errorbudget' }, { check: 'pacto.published' }, { gate: 'person', check: 'pacto.autonomy' }];
  for (const id of ['approve:payments/op-2', 'accept:payments/op-2']) it(`${id.split(':')[0]}: one row per served unknown the gates do not stand for, and the write names all of them`, () => {
    const d = put(id, { accepts: served });
    const boxes = [...d.querySelectorAll<HTMLInputElement>('[data-accept-gate]')];
    expect(boxes.map((b) => b.dataset.acceptGate)).toEqual(['waves', 'unknown:/pacto.published', 'unknown:person/pacto.autonomy']);
    const btn = d.querySelector<HTMLButtonElement>('[data-confirm]')!;
    boxes[0].click(); flushSync();
    expect(btn.disabled).toBe(true);
    expect(acceptedUnknowns.get('payments/op-2')).toEqual([]);
    boxes.slice(1).forEach((b) => b.click()); flushSync();
    expect(btn.disabled).toBe(false);
    const sent = acceptedUnknowns.get('payments/op-2')!;
    const key = (u: { gate?: string; check: string }) => `${u.gate ?? ''}/${u.check}`;
    expect(sent.map(key).sort()).toEqual(served.map(key).sort());
  });
  it('draws the served warnings first, above What will happen', () => {
    const d = put('approve:payments/op-3', { warnings: [{ kind: 'advisory', severity: 'critical', text: '1 open vulnerability on 1.10.0: 1 critical', ids: ['CVE-2026-0001'] }] });
    const w = d.querySelector('[data-confirm-warnings]')!;
    expect(w.textContent).toContain('1 open vulnerability on 1.10.0: 1 critical');
    expect(w.querySelector('a')!.getAttribute('href')).toContain('CVE-2026-0001');
    expect(w.compareDocumentPosition(d.querySelector('h3')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});

// W9 cold approver: an unread vulnerability state the decision asks about is one of the unknowns it accepts (the served
// warning's accept), said in its own tick-box row with the warning's words and never again in the warnings above; the
// tick boxes come before every other section, so what Confirm waits for is in view when the dialog opens
describe('the confirm step accepts the unknown a warning asks', () => {
  it('lists the advisory unknown as an accept row first, and sends it', () => {
    const adv = { gate: 'vuln', check: 'pacto.advisory' };
    const text = 'Pacto cannot tell the open vulnerabilities on 2.2.0: no vulnerability evidence is attached to it. No vulnerability gate judges this change, so it does not stop it: approving it accepts this unknown';
    const d = put('approve:payments/op-9', { accepts: [{ gate: 'waves', check: 'pacto.errorbudget' }, adv], warnings: [{ kind: 'advisory', severity: 'unknown', text, accept: adv }] });
    expect(d.querySelector('[data-confirm-warnings]')).toBeNull();
    const row = d.querySelector('[data-accept-gate="unknown:vuln/pacto.advisory"]')!.closest('label')!;
    expect(row.textContent).toContain(`Unknown: ${text}.`);
    const fs = d.querySelector('[data-accept]')!;
    expect(fs.compareDocumentPosition(d.querySelector('h3')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    d.querySelectorAll<HTMLInputElement>('[data-accept-gate]').forEach((b) => b.click()); flushSync();
    expect(acceptedUnknowns.get('payments/op-9')).toContainEqual(adv);
    // W9 cold approver: the advisory row reads as the open vulnerabilities, never the vulnerability check gate the Stage
    // may not run
    expect(row.querySelector('b')!.textContent).toBe('Open vulnerabilities.');
  });
  // W9 cold approver (the class): whatever unknowns a decision asks, the dialog says every one must be accepted, points
  // at Reject, lists each served reason on its own line and never says a built-in check id or 'Unknown: Unknown:'
  it('asks for every unknown, lists the reasons and says no check id', () => {
    const reasons = ['callers in the clusters it could not read are not seen', 'a source of callers answered only in part'];
    const impact = { gate: 'impact', label: 'Impact check', tri: "Can't tell", kind: 'Unknown', accept: true, accepts: [{ gate: 'impact', check: 'pacto.impact' }], reasons, text: 'Impact check: Unknown: Pacto could not check every caller', why: 'Unknown: Pacto could not check every caller' };
    for (const accepts of [[], [{ check: 'pacto.published' }]]) {
      const d = put('approve:payments/op-7', { checks: [...checks, impact], accepts });
      const text = d.querySelector('[role=dialog]')!.textContent!;
      expect(text).not.toMatch(/\bpacto\.[a-z]/);
      expect(text).not.toContain('Unknown: Unknown:');
      expect(d.querySelector('[data-accept] legend')!.textContent).toBe('To approve, accept every unknown below; if you cannot accept one, Reject instead');
      expect([...d.querySelectorAll('[data-accept] [data-check-reasons] li')].map((l) => l.textContent)).toEqual(reasons);
      unmount(app!); app = undefined; document.body.innerHTML = '';
    }
  });
});

describe('the confirm step accepts each gate it cannot tell', () => {
  it('pins one I accept box per unknown gate next to Approve and enables Approve once all are ticked', () => {
    const d = put('approve:payments/op-1');
    // cold test 8 C2: in the dialog's own flow, never in the sticky foot, and worded so 25% never reads as known
    expect(d.querySelector('.dlg-foot [data-accept-gate]')).toBeNull();
    const boxes = [...d.querySelectorAll<HTMLInputElement>('[data-accept-gate]')];
    expect(boxes.map((b) => b.dataset.acceptGate)).toEqual(['waves']);
    expect(d.querySelector('[data-accept] label')!.textContent!.trim()).toBe("Progressive rollout. Unknown: Pacto can't tell whether at least 25% of the error budget remains. Tick to accept the risk.");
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
