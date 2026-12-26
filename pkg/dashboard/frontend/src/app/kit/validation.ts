import { guarded } from './keep.ts';
// One validation result per form (unified audit round 1, U05, RC05): the same result drives the inline message under each
// field, the enabled state of every action that uses the input (Copy, Review, Publish: each an Act or a Copyable given
// `why`) and the Review itself, which lists every reason the form would refuse later. A disabled action always shows its
// reason beside it (kit/Act.svelte). Every name rule says itself in one wording (nameWhy).
export type Rule = [field: string, failing: unknown, why: string];
// invalid: a field's aria-invalid, from the same result, once shown (left, typed in or tried) (fields.arch.test.ts: no field states its invalidity any other way)
export type Validation = { ok: boolean; why: string; of: (field: string) => string; invalid: (field: string, shown?: boolean) => 'true' | undefined; reasons: { field: string; why: string }[] };

// validation: the first failing rule of each field is its message; why is the first of them all ('' when the form holds)
export function validation(rules: Rule[]): Validation {
  const reasons: { field: string; why: string }[] = [];
  for (const [field, failing, why] of rules) if (failing && !reasons.some((r) => r.field === field)) reasons.push({ field, why });
  const of = (f: string) => reasons.find((r) => r.field === f)?.why ?? '';
  return { ok: !reasons.length, why: reasons[0]?.why ?? '', of, invalid: (f, shown = true) => (of(f) && shown ? 'true' : undefined), reasons };
}

// A Kubernetes name (a service, a cluster, an environment): lower-case letters, digits and dashes, starting and ending
// with a letter or digit, at most 63 characters. The one wording every form uses for it.
export const NAME_RULE = 'Use lower-case letters, digits and dashes, starting and ending with a letter or digit, at most 63 characters';
export const NAME_PATTERN = '^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$';
export const validName = (v: string) => new RegExp(NAME_PATTERN).test(v);
export function nameWhy(v: string, what = 'a name'): string {
  const t = v.trim();
  if (!t) return `Give it ${what}.`;
  // R10-15 (RC05): a name past the limit is told the limit itself, never the whole format rule it otherwise meets
  if (t.length > 63) return 'Use at most 63 characters.';
  return validName(t) ? '' : `${NAME_RULE}.`;
}
// shellArg: a value as one shell word, quoted when it holds anything a shell splits on, so a copied command never breaks
export const shellArg = (v: string) => (/^[A-Za-z0-9_./:=@%+-]+$/.test(v) ? v : `'${v.replace(/'/g, `'\\''`)}'`);

// Round 2 V04 (RC05): the shared rules the forms got wrong, each one wording for every form.
// taken: a name matches another exactly, never by prefix ('staging2' is no 'staging')
export const taken = (v: string, names: readonly string[]) => { const t = v.trim().toLowerCase(); return !!t && names.some((n) => n.toLowerCase() === t); };
export const takenWhy = (v: string, names: readonly string[], what = 'name') => (taken(v, names) ? `${v.trim()} is taken: choose another ${what}.` : '');
// dateWhy: a date typed as YYYY-MM-DD that exists, and (future) is after today; '' when it holds
export function dateWhy(v: string, o: { future?: boolean; today?: string } = {}): string {
  const t = v.trim();
  if (!t) return 'Give a date as YYYY-MM-DD.';
  const m = t.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  const d = m ? new Date(Date.UTC(+m[1], +m[2] - 1, +m[3])) : null;
  if (!m || !d || d.getUTCMonth() !== +m[2] - 1 || d.getUTCDate() !== +m[3]) return `Use YYYY-MM-DD, such as 2027-01-31: “${t}” is no date.`;
  if (o.future && t <= (o.today ?? new Date().toISOString().slice(0, 10))) return 'Choose a date after today.';
  return '';
}
// R6-19 (RC05): a reason a record keeps (an exception, a rejection, a withdrawal) says why in words: one wording and one
// minimum for every reason input, so a one-character reason is refused where it is typed, never recorded
export const REASON_MIN = 10;
export function reasonWhy(v: string, ask = 'Say why'): string {
  const t = v.trim();
  if (!t) return `${ask}.`;
  return t.length < REASON_MIN ? `${ask} in a few words: at least ${REASON_MIN} characters.` : '';
}
// pickedDateWhy: a date from a native date picker (its value is YYYY-MM-DD whatever the picker shows), so the message
// names the picker, never a format the person never typed
export function pickedDateWhy(v: string, o: { future?: boolean; today?: string } = {}): string {
  if (!v.trim()) return 'Pick a date.';
  const w = dateWhy(v, o);
  return w.startsWith('Use YYYY-MM-DD') ? 'Pick a date from the calendar.' : w;
}
// shown: a message a field shows while the person types only once they left the field or tried the action (no "No team is
// called bil" mid-word); the action's enabled state reads the result at once either way
export const shown = (why: string, f: { touched?: boolean; tried?: boolean }) => (f.touched || f.tried ? why : '');
// prefilled: a field that starts with a suggestion offers it as a placeholder, never as a value typing appends to
// ('eu-stagingPayments Asia #1'); a form uses the value when the field is left empty
export const valueOr = (typed: string, suggestion: string) => typed.trim() || suggestion;

// formResult (round 3 M3, RC05): the one result of a form, its required (and conditional) fields counted: a rule holds a
// required field that is empty or a conditional one whose condition holds and whose value is empty.
export const required = (field: string, value: unknown, what: string, when = true): Rule => [field, when && !String(value ?? '').trim(), `Give ${what}.`];
export const formResult = (rules: Rule[]): Validation => validation(rules);

// use:form={result}: the one way a form says its result. Every control inside that uses the input (a submit, a Copy, a
// Continue, a Review: marked data-form-uses, plus every submit button) is disabled while the result refuses, with the
// reason naming the field beside it (data-form-why, the first refusal), every field the result names is aria-invalid, and
// a submit is stopped. A form without use:form fails forms.lint.test.ts.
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
    const uses = [...node.querySelectorAll<HTMLButtonElement | HTMLAnchorElement>('[data-form-uses], button[type=submit]')];
    for (const u of uses) {
      if (u instanceof HTMLButtonElement) u.disabled = !cur.ok || u.dataset.formBusy === 'true';
      else if (!cur.ok) u.setAttribute('aria-disabled', 'true'); else u.removeAttribute('aria-disabled');
      if (!cur.ok) u.setAttribute('aria-describedby', why.id); else if (u.getAttribute('aria-describedby') === why.id) u.removeAttribute('aria-describedby');
    }
    why.textContent = cur.why;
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
  const left = (e: FocusEvent) => { const f = (e.target as HTMLElement).dataset?.field; if (f) { touched.add(f); apply(); } };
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
