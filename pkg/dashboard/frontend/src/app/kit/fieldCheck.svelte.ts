// The one field validator (R15-09, RC05): the server's plan check, run as the person types (debounced CHECK_MS), never a
// client copy of its rules. Each refusal shows at the field its path names, and the form's one validation result
// (kit/validation.ts, use:form) carries it to every control that uses the input. A check that has not answered yet, one
// that failed and a name the server could not resolve block the confirm like any refusal: nothing unchecked reads ready.
// Every editable form takes its field errors from here (fields.arch.test.ts); SchemaForm runs the same one.
import { ApiError, refusalOf, whyText } from '../data/errors.ts';
import { subjectHref } from '../data/refusal.ts';
import type { FieldCheckBody } from '../../lib/api.ts';
import { checkField } from '../data/flows/reads.ts';
import { validation, CHECKING, type Rule, type Validation } from './validation.ts';
import { holdCheck } from '../data/checks.ts';

// subject: what the refusal is about (service:<name> on a new name a service holds already, #706 B9), which the form offers to open
export type FieldRefusal = { code: string; path?: string; message: string; subject?: string };
// the plan check of the values held now: the refusals it answers ([] when the values hold)
export type PlanCheck = () => Promise<FieldRefusal[]>;
export const CHECK_MS = 250;
// CHECKING lives in validation.ts, which says a form busy while its check runs
export { CHECKING } from './validation.ts';
export const unchecked = (why: string) => `Pacto could not check these values (${why}), so they cannot be used yet.`;

// A refusal the plan answered as an error (a 4xx carrying its code) is that refusal; anything else is a check that failed.
async function answer(plan: PlanCheck): Promise<{ refusals: FieldRefusal[] } | { failed: string }> {
  try { return { refusals: await plan() }; } catch (e) {
    if (e instanceof ApiError && e.code) { const r = refusalOf(e); return { refusals: [{ code: r.code, path: r.path, message: r.message }] }; }
    return { failed: whyText(e) };
  }
}

// ruleCheck (R15-forms): the check of one value by a server field rule (POST /api/field-check: a name, a reason, a
// selector, a version, a reference, a label, an entity Pacto reads), the rule every write applies, at the form's field
// path; for a form whose own write plans nothing first. held: the names a draft the person edits holds already (the server
// refuses one of them as taken); new: the value names a new one of what, so the server refuses a name it reads for that kind
// (what only the server reads, it reads itself)
export const ruleCheck = (rule: FieldCheckBody['rule'], what: string, value: string, path: string, o: { held?: readonly string[]; new?: boolean } = {}): PlanCheck => () =>
  checkField({ rule, what, value, path, ...(o.held?.length ? { held: [...o.held] } : {}), ...(o.new ? { new: true } : {}) }).then((r) => r.refusals ?? []);

// refusalsAt: the refusals a check answered that a form shows at one field (field maps a refusal's path to the form's
// field key): the one narrowing of an answer, so every refusal shows at exactly one place and none is dropped (FieldCheck.at)
export const refusalsAt = <R extends { path?: string }>(refusals: readonly R[], field: (path: string) => string, f: string): R[] => refusals.filter((r) => field(r.path ?? '') === f);

// fieldResult: one field's result from the refusals the check answered at it (SchemaForm's), so the field states its
// invalidity through the same result API as a form
export const fieldResult = (field: string, refusals: readonly { message: string }[]): Validation => validation(refusals.map((r): Rule => [field, true, r.message]));

export class FieldCheck {
  // the refusals the check last answered (null before its first answer), and pending while it has not answered the values
  // held now: the last answer stays drawn until the next one lands, so no field's error flickers while another is typed
  refusals = $state<FieldRefusal[] | null>(null);
  failed = $state('');
  #pending = $state(true);
  #seq = 0;
  // job reads the values (tracked) and returns the plan check of exactly those, or null when there is nothing to check yet;
  // field maps a refusal's path to the form's field key ('' for one that names no field of the form)
  constructor(job: () => PlanCheck | null, private field: (path: string) => string = (p) => p) {
    $effect(() => {
      const plan = job(), my = ++this.#seq;
      if (!plan) { this.refusals = []; this.failed = ''; this.#pending = false; return; }
      this.#pending = true;
      const done = holdCheck();
      const t = setTimeout(() => void answer(plan).then((a) => { done(); if (my !== this.#seq) return; this.#pending = false; if ('failed' in a) { this.failed = a.failed; this.refusals = []; } else { this.failed = ''; this.refusals = a.refusals; } }), CHECK_MS);
      return () => { clearTimeout(t); done(); };
    });
  }
  get pending() { return this.#pending; }
  // answered: the check has answered once. A re-check (new values, or new data a background refresh brought) keeps the last
  // answer drawn until the next lands (R17-11, RC106): a form, drawer or sign-in waits on the first answer only, never
  // leaves the page while a re-check runs
  get answered() { return this.refusals !== null; }
  // the refusals at one field
  at(f: string): FieldRefusal[] { return refusalsAt(this.refusals ?? [], this.field, f); }
  of(f: string): string { return this.at(f)[0]?.message ?? ''; }
  // openOf (#706 B9): the page of what the refusal at one field names (a new name a service already holds), '' for none
  openOf(f: string): string { return subjectHref(this.at(f)[0] ?? {}); }
  invalid(f: string, shown = true): 'true' | undefined { return this.of(f) && shown ? 'true' : undefined; }
  // the form's one validation result: every refusal at its field, and a check still running or failed as the form's own
  get result(): Validation { return validation(this.rules); }
  get rules(): Rule[] { return [['', this.pending, CHECKING], ...this.refused]; }
  // refused: what the check answered so far (its refusals, a check that failed), without one still running: for a confirm
  // that runs the server's plan of the same values itself (Review), so a check in flight is no reason to wait on it there
  get refused(): Rule[] {
    return [['', !!this.failed, unchecked(this.failed)], ...(this.refusals ?? []).map((r): Rule => [this.field(r.path ?? ''), true, r.message])];
  }
}
