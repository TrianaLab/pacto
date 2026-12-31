import { guarded } from './keep.ts';
import { CHECKING } from './words.ts';
import { afterPress } from '../../lib/afterPress.ts';
// One validation result per form (unified audit round 1, U05, RC05): the same result drives the inline message under each
// field, the enabled state of every action that uses the input (Copy, Review, Publish: each an Act or a Identifier given
// `why`) and the Review itself, which lists every reason the form would refuse later. A disabled action always shows its
// reason beside it (kit/Act.svelte).
// pending: a required value not given yet (required()), which the pristine rule says as a hint, never a hold
export type Rule = [field: string, failing: unknown, why: string, pending?: boolean];
// the reason a form holds while its field check (kit/fieldCheck.svelte.ts) has not answered lives in kit/words.ts, so the
// shell's Act reads it without this module (TestFirstLoadBudget)
export { CHECKING };
// invalid: a field's aria-invalid, from the same result, once shown (left, typed in or tried) (fields.arch.test.ts: no field states its invalidity any other way)
export type Validation = { ok: boolean; why: string; of: (field: string) => string; invalid: (field: string, shown?: boolean) => 'true' | undefined; reasons: { field: string; why: string; pending?: boolean }[] };

// validation: the first failing rule of each field is its message; why is the first of them all ('' when the form holds)
export function validation(rules: Rule[]): Validation {
  const reasons: Validation['reasons'] = [];
  for (const [field, failing, why, pending] of rules) if (failing && !reasons.some((r) => r.field === field)) reasons.push(pending ? { field, why, pending } : { field, why });
  const of = (f: string) => reasons.find((r) => r.field === f)?.why ?? '';
  return { ok: !reasons.length, why: reasons[0]?.why ?? '', of, invalid: (f, shown = true) => (of(f) && shown ? 'true' : undefined), reasons };
}

// shellArg: a value as one shell word, quoted when it holds anything a shell splits on, so a copied command never breaks
export const shellArg = (v: string) => (/^[A-Za-z0-9_./:=@%+-]+$/.test(v) ? v : `'${v.replace(/'/g, `'\\''`)}'`);

// R15-forms (RC05): no rule on a value lives here. A name, a reason, a date or a selector is judged by the server's rule
// (pkg/validation, the plan checks), which each form shows through its field check (kit/fieldCheck.svelte.ts); the
// bounds a native hint states (a maxlength, a picker's last day, a schema pattern) come from the served field rules (GET /api/field-rules).
// shown: a message a field shows while the person types only once they left the field or tried the action (no "No team is
// called bil" mid-word); the action's enabled state reads the result at once either way
export const shown = (why: string, f: { touched?: boolean; tried?: boolean }) => (f.touched || f.tried ? why : '');
// pristine (r5 C18, owner decision 2026-12-30): the same rule over a plan's refusals. A required value not given yet (the
// server's ParameterRequired, pending) is a hint (role=status) until the person pressed the action that uses it; it never
// holds that action. Pressing it (press) with a pending value left marks the refusals standing then as tried, starts
// nothing (no drawer, no preview), and shown moves them into the alert. Every other refusal holds the action and is the
// alert at once. A refusal that appears after the press (another block added) starts as a hint again.
type Judged = { code?: string; path?: string; message?: string };
export const isPending = (r: Judged) => r.code === 'ParameterRequired';
const keyOf = (r: Judged) => `${r.code}\u0000${r.path ?? ''}\u0000${r.message ?? ''}`;
export function pristine<R extends Judged>(rs: readonly R[], tried: ReadonlySet<string>) {
  const holds = rs.filter((r) => !isPending(r)), pending = rs.filter(isPending);
  const on = (r: R) => !isPending(r) || tried.has(keyOf(r));
  return { holds, pending, alert: rs.filter(on), hint: rs.filter((r) => !on(r)) };
}
// holding: the words an action waits on, the first refusal that holds it (a pending value never does)
export const holding = (rs: readonly Judged[]) => rs.find((r) => !isPending(r))?.message ?? '';
// press: the one handler of an action under the pristine rule: the new tried set when a pending value is left (the action
// does not run), else the action runs and tried is kept
export function press(rs: readonly Judged[], tried: ReadonlySet<string>, act: () => unknown): ReadonlySet<string> {
  const pending = rs.filter(isPending);
  if (!pending.length) { act(); return tried; }
  return new Set([...tried, ...pending.map(keyOf)]);
}
// prefilled: a field that starts with a suggestion offers it as a placeholder, never as a value typing appends to
// ('eu-stagingPayments Asia #1'); a form uses the value when the field is left empty
export const valueOr = (typed: string, suggestion: string) => typed.trim() || suggestion;

// formResult (round 3 M3, RC05): the one result of a form, its required (and conditional) fields counted: a rule holds a
// required field that is empty or a conditional one whose condition holds and whose value is empty.
export const required = (field: string, value: unknown, what: string, when = true): Rule => [field, when && !String(value ?? '').trim(), `Give ${what}.`, true];
export const formResult = (rules: Rule[]): Validation => validation(rules);

// use:form={result}: the one way a form says its result. Every control inside that uses the input (a submit, a Copy, a
// Continue, a Review: marked data-form-uses, plus every submit button) is disabled while a refusal holds it, with the
// reason naming the field beside it (data-form-why, the first refusal), every field the result names is aria-invalid once
// shown, and a submit the result refuses is stopped. The pristine rule (pristine/press above) holds here too: a required
// value not given yet (required(), pending) never disables the action. It is a hint (role=status, data-pending) until
// the person presses the action, which then starts nothing and says it as the alert, its field brought into view.
// A form without use:form fails forms.lint.test.ts.
let forms = 0;
export function form(node: HTMLElement, v: Validation) {
  let cur = v, tried = false;
  // R13-13 (RC83): every form is guarded: what the person typed is never dropped by a close they did not confirm
  const guard = guarded(node, 'What you typed in this form');
  const touched = new Set<string>();
  const why = document.createElement('span');
  why.className = 'more'; why.dataset.formWhy = ''; why.id = `fw-${++forms}`;
  const apply = () => {
    node.dataset.form = cur.ok ? 'ok' : 'refused';
    const hold = cur.reasons.find((r) => !r.pending), held = !!hold || cur.why === CHECKING;
    const uses = [...node.querySelectorAll<HTMLButtonElement | HTMLAnchorElement>('[data-form-uses], button[type=submit]')];
    for (const u of uses) {
      if (u instanceof HTMLButtonElement) u.disabled = held;
      // a check still running is a moment's wait: the control says it is busy (aria-busy) while it holds
      if (cur.why === CHECKING) { u.setAttribute('aria-busy', 'true'); u.dataset.formChecking = ''; } else if ('formChecking' in u.dataset) { delete u.dataset.formChecking; u.removeAttribute('aria-busy'); }
      else if (held) u.setAttribute('aria-disabled', 'true'); else u.removeAttribute('aria-disabled');
      if (!cur.ok) u.setAttribute('aria-describedby', why.id); else if (u.getAttribute('aria-describedby') === why.id) u.removeAttribute('aria-describedby');
    }
    // a pending value left before any press is a hint; once pressed, or beside a hold, the reason is the alert
    const hint = !held && !tried && !cur.ok;
    why.textContent = hold?.why ?? cur.why;
    if (hint) { why.setAttribute('role', 'status'); why.dataset.pending = ''; } else { if (cur.ok || held) why.removeAttribute('role'); else why.setAttribute('role', 'alert'); delete why.dataset.pending; }
    const last = uses.at(-1);
    // R4-13 (RC05): each message once, at its field. When the field already shows the first refusal (its own message,
    // .ferr), the action points at that message instead of repeating it beside itself
    const atField = cur.ok ? null : [...node.querySelectorAll<HTMLElement>('.ferr')].find((e) => !e.hidden && e.textContent?.trim() === cur.why.trim());
    if (atField) {
      if (!atField.id) atField.id = `${why.id}-f`;
      for (const u of uses) u.setAttribute('aria-describedby', atField.id);
      why.remove();
    } else if (!cur.ok && last && why.previousElementSibling !== last) last.after(why);
    if (cur.ok) why.remove();
    // a field reads invalid only once the person left it or tried an action (kit/validation.ts shown): never mid-word
    for (const f of node.querySelectorAll<HTMLElement>('[data-field]')) { if (cur.of(f.dataset.field!) && (tried || touched.has(f.dataset.field!))) f.setAttribute('aria-invalid', 'true'); else f.removeAttribute('aria-invalid'); }
  };
  // R13-31 (RC05): a try that the result refuses brings the first refused field into view, so its message is never off-screen
  const reveal = () => { if (cur.ok) return; const f = node.querySelector<HTMLElement>(`[data-field="${CSS.escape(cur.reasons[0]?.field ?? '')}"]`); f?.scrollIntoView?.({ block: 'nearest' }); };
  const stop = (e: Event) => { tried = true; if (!cur.ok) { e.preventDefault(); e.stopImmediatePropagation(); } apply(); reveal(); };
  const left = (e: FocusEvent) => { const f = (e.target as HTMLElement).dataset?.field; if (f) afterPress(() => { touched.add(f); apply(); }); };
  // a link that uses the input never leaves while the form refuses
  const click = (e: MouseEvent) => { const a = (e.target as Element).closest?.('[data-form-uses]'); if (a) { tried = true; if (!cur.ok) e.preventDefault(); apply(); reveal(); } };
  node.addEventListener('submit', stop, true); node.addEventListener('click', click, true); node.addEventListener('focusout', left);
  // R4-13: the form says its result as the person types: the caller's result follows the input event (bind:value, oninput),
  // and apply runs after it, so no action waits for a Tab or a blur to read the value
  const typed = () => queueMicrotask(apply);
  node.addEventListener('input', typed);
  const mo = new MutationObserver(() => { mo.disconnect(); apply(); mo.observe(node, { childList: true, subtree: true }); });
  apply(); mo.observe(node, { childList: true, subtree: true });
  return {
    update(n: Validation) { cur = n; apply(); },
    destroy() { guard.destroy(); mo.disconnect(); why.remove(); node.removeEventListener('submit', stop, true); node.removeEventListener('click', click, true); node.removeEventListener('focusout', left); node.removeEventListener('input', typed); },
  };
}
