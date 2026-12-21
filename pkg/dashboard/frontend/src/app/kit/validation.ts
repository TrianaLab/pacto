// One validation result per form (unified audit round 1, U05, RC05): the same result drives the inline message under each
// field, the enabled state of every action that uses the input (Copy, Review, Publish: each an Act or a Copyable given
// `why`) and the Review itself, which lists every reason the form would refuse later. A disabled action always shows its
// reason beside it (kit/Act.svelte). Every name rule says itself in one wording (nameWhy).
export type Rule = [field: string, failing: unknown, why: string];
export type Validation = { ok: boolean; why: string; of: (field: string) => string; reasons: { field: string; why: string }[] };

// validation: the first failing rule of each field is its message; why is the first of them all ('' when the form holds)
export function validation(rules: Rule[]): Validation {
  const reasons: { field: string; why: string }[] = [];
  for (const [field, failing, why] of rules) if (failing && !reasons.some((r) => r.field === field)) reasons.push({ field, why });
  return { ok: !reasons.length, why: reasons[0]?.why ?? '', of: (f) => reasons.find((r) => r.field === f)?.why ?? '', reasons };
}

// A Kubernetes name (a service, a cluster, an environment): lower-case letters, digits and dashes, starting and ending
// with a letter or digit, at most 63 characters. The one wording every form uses for it.
export const NAME_RULE = 'Use lower-case letters, digits and dashes, starting and ending with a letter or digit, at most 63 characters';
export const validName = (v: string) => /^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/.test(v);
export function nameWhy(v: string, what = 'a name'): string {
  const t = v.trim();
  if (!t) return `Give it ${what}.`;
  if (t.length > 63) return `${NAME_RULE}: this one has ${t.length}.`;
  return validName(t) ? '' : `${NAME_RULE}.`;
}
// shellArg: a value as one shell word, quoted when it holds anything a shell splits on, so a copied command never breaks
export const shellArg = (v: string) => (/^[A-Za-z0-9_./:=@%+-]+$/.test(v) ? v : `'${v.replace(/'/g, `'\\''`)}'`);
