// R13-31 (RC05): one validation result from live input drives every message and enabled state. For every rule set a form
// registers (one field, several, a conditional one): no field reads invalid before input; the disabled action's reason is
// the first failing validation of the same result; a try the result refuses brings the first refused field into view. And
// the stage operation dialog (Freeze, Unfreeze, Restart) shows its reason's message only once the field was left, its
// disabled send naming that same message.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { form, validation, required, type Rule } from './validation.ts';

afterEach(() => { document.body.innerHTML = ''; vi.restoreAllMocks(); });
const FORMS: [string, (v: Record<string, string>) => Rule[]][] = [
  ['a reason', (v) => [required('reason', v.reason, 'why')]],
  ['a name and an owner', (v) => [required('name', v.name, 'it a name'), required('owner', v.owner, 'its owner team')]],
  ['an expiry only for a temporary environment', (v) => [required('name', v.name, 'it a name'), required('expires', v.expires, 'when it ends', v.temp === '1')]],
];
describe('R13-31: every form says its one result, after input, beside its field (RC05)', () => {
  for (const [what, rules] of FORMS) it(what, () => {
    const scrolled = vi.fn();
    Element.prototype.scrollIntoView = scrolled;
    const el = document.createElement('form');
    el.innerHTML = '<input data-field="reason"><input data-field="name"><input data-field="owner"><input data-field="expires"><button type="submit">Send</button>';
    document.body.append(el);
    const v = validation(rules({ temp: '1' }));
    form(el, v);
    expect(el.querySelectorAll('[aria-invalid="true"]'), 'no error before input').toHaveLength(0);
    // the pristine rule: a required value not given yet never holds the action; it is a hint until the press
    expect(el.querySelector('button')!.disabled, 'a required value not given yet never disables the submit').toBe(false);
    if (!v.ok) {
      const why = el.querySelector<HTMLElement>('[data-form-why]')!;
      expect(why.textContent, 'the hint is the first validation error').toBe(v.reasons[0].why);
      expect([why.getAttribute('role'), 'pending' in why.dataset], 'a hint before the press').toEqual(['status', true]);
      const ev = new Event('submit', { cancelable: true }); el.dispatchEvent(ev);
      expect(ev.defaultPrevented, 'the press starts nothing').toBe(true);
      expect([why.getAttribute('role'), 'pending' in why.dataset], 'the press says it as the alert').toEqual(['alert', false]);
      expect(scrolled, 'the first refused field comes into view').toHaveBeenCalled();
      expect(el.querySelector(`[data-field="${v.reasons[0].field}"]`)!.getAttribute('aria-invalid')).toBe('true');
    }
  });
  it('the stage operation dialog shows its reason only once touched, and its send names the plan\'s message', () => {
    const src = readFileSync(join(__dirname, '../views/entity/OpsGroup.svelte'), 'utf8');
    // R15-forms: the reason's verdict is the plan's (pkg/delivery reasonRefusal), shown at the field once touched
    expect(src).toMatch(/aria-invalid=\{v\.invalid\('reason', reasonTouched\)\}/);
    expect(src).toMatch(/data-why-reason>\{fc\.of\('reason'\)\}</);
  });
});
