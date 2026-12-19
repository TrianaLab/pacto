// planFields (builder round 9, B6): one shared rule for every dialog that plans. A value the plan says it requires
// (ParameterRequired at a path) is a field on the screen that raised it: the dialog names the paths its own fields set
// (drawn), and each required path none of them sets becomes a field here, labelled from its path, its value written into
// the change at that path. The plan is the input schema that decides: a dialog never needs to know every field an
// adapter or a producer may require.
import type { Refusal } from '../data/errors.ts';

export type PlanField = { path: string; label: string; hint: string };
// the codes that say a value is missing at their path
const MISSING = new Set(['ParameterRequired']);

// fieldLabel: a path as a field's label, its last segment in words (adapterValues.region -> Region, roleArn -> Role arn)
export function fieldLabel(path: string): string {
  const w = (path.split('.').filter(Boolean).at(-1) ?? path).replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/[_-]+/g, ' ').toLowerCase();
  return w.charAt(0).toUpperCase() + w.slice(1);
}

// planFields: the fields a dialog adds, one per required path no drawn field sets, plus each one already holding a value
// (a field never disappears while it holds what the person typed), in the order the plan named them
export function planFields(refusals: readonly Refusal[], drawn: readonly string[], values: Readonly<Record<string, string>>): PlanField[] {
  const out: PlanField[] = [];
  const add = (path: string, hint: string) => { if (!drawn.includes(path) && !out.some((f) => f.path === path)) out.push({ path, label: fieldLabel(path), hint }); };
  for (const r of refusals) if (MISSING.has(r.code) && r.path) add(r.path, r.message);
  for (const p of Object.keys(values)) add(p, '');
  return out;
}

// filled: the values the person typed, each at its path, empty ones left out
export const filled = (values: Readonly<Record<string, string>>): Record<string, string> => Object.fromEntries(Object.entries(values).map(([k, v]) => [k, v.trim()]).filter(([, v]) => v));

// shownElsewhere: the refusals a dialog still words itself, without the ones a plan field now carries
export const unfielded = (refusals: readonly Refusal[], fields: readonly PlanField[]): Refusal[] => refusals.filter((r) => !(MISSING.has(r.code) && fields.some((f) => f.path === r.path)));

// refusalsOf: every refusal of one plan call, the thrown one first, each with its path
export const refusalsOf = (plan: { refusals?: { code: string; message: string; path?: string; cli?: string }[] | null } | null, thrown: Refusal | null): Refusal[] =>
  [...(thrown ? [thrown] : []), ...(plan?.refusals ?? []).map((r) => ({ code: r.code, message: r.message, ...(r.path ? { path: r.path } : {}), ...(r.cli ? { cli: r.cli } : {}) }))];
