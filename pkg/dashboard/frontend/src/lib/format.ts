import { session } from './session.svelte.ts';
/** Shared formatting/classification helpers used across views. */

/** The badge class a status is drawn in. `reference` shares the info colours. */
export type StatusClass = 'ok' | 'warn' | 'err' | 'info' | 'neutral' | 'reference';

/**
 * Every compliance status: the one wording it is shown under and the one tone it is
 * drawn in, decided together.
 *
 * They were three tables — the badge class here, the legend tone in distributions.ts
 * and the node colour in graph.ts — and they disagreed. "Unknown" was a blue badge on a
 * row, an amber swatch in the legend above it and a grey node in the graph beside it:
 * one state, three colours, one screen. Unknown is neutral and drawn as the grey hatch
 * (isUnknownStatus): a target Pacto cannot evaluate is an open question, never a status
 * tone and never green, and the hatch keeps it from reading as the benign flat grey of
 * "Not evaluated", where nothing is running to evaluate.
 */
const STATUS_META: Record<string, { label: string; tone: StatusClass }> = {
  Compliant: { label: 'Compliant', tone: 'ok' },
  Warning: { label: 'Warning', tone: 'warn' },
  // Sentence case, matching the attention vocabulary these badges sit beside. The
  // Title-Case-With-Hyphens forms were transliterations of the wire enum, so one screen
  // could show "Not compliant" as a triage category and "Non-Compliant" as the badge on
  // the very service it was describing.
  NonCompliant: { label: 'Not compliant', tone: 'err' },
  Invalid: { label: 'Invalid', tone: 'err' },
  Unknown: { label: 'Unknown', tone: 'neutral' },
  Reference: { label: 'Reference', tone: 'reference' },
  NotEvaluated: { label: 'Not evaluated', tone: 'neutral' },
};

export function statusClass(status: string | undefined): StatusClass {
  return STATUS_META[status || '']?.tone || 'neutral';
}

// ── Counts ──

const COUNT = new Intl.NumberFormat('en-US');

/** formatCount groups a count's thousands, so 12431 reads 12,431. */
export function formatCount(n: number): string {
  return COUNT.format(n);
}

/**
 * plural is a figure with its noun in the matching form: "1 consumer", "2 consumers", "1,500 Stages" (the plural is
 * the singular plus "s" unless one is given). It counts nothing: the figure comes from a fact. The one definition
 * (app/kit/kit.ts re-exports it).
 */
// R12-38 (RC-minor): the regular English plural of a noun ("dependency" reads "dependencies", never "dependencys")
export const pluralOf = (one: string): string => (/[^aeiou]y$/i.test(one) ? one.slice(0, -1) + 'ies' : /(s|x|z|ch|sh)$/i.test(one) ? one + 'es' : one + 's');
export const plural = (n: number, one: string, many?: string): string => `${formatCount(n)} ${n === 1 ? one : many || pluralOf(one)}`;
/** agree (R13-38): the verb that agrees with a count read elsewhere (a fact's figure): agree(1, 'calls', 'call') is 'calls'. */
export const agree = (n: number | null | undefined, one: string, many: string): string => (n === 1 ? one : many);

/** actorWord: who acted, as a person reads it. Each Kubernetes service account (system:serviceaccount:<ns>:<name>) in
 * the text reads as the agent named <name>; the full identity stays for Details and tooltips. */
// Pacto's own controllers (pacto-operator-delivery and its siblings) read as Pacto (r4 M12).
// cold test 14 M7 and 15 C15: one user formatter. A person's display name comes from the people directory, which is the
// session's (the signed-in person's own name, as the header shows it); every other identity reads in full, never a name
// guessed from it (alice@northwind.example and alice@example.com are two people). The issuer prefix (oidc:) is no word.
// A host's own people directory (__pactoPeople) names the people it lists.
export const personName = (id: string): string => {
  const bare = id.replace(/^oidc:/, ''), d = session.data;
  if (d?.name && samePerson(d.user, id)) return d.name;
  // a host that signs people in itself publishes its people directory ([id, name, who, email, teams], the demo's Switch person)
  const dir = (globalThis as unknown as { __pactoPeople?: [string, string, string, string?][] }).__pactoPeople ?? [];
  return dir.find(([pid, , , email]) => samePerson(pid, id) || samePerson(email, id))?.[1] ?? bare;
};
// an identity's prefix is no part of its name (unified audit round 1, U24): oidc:<email> reads the person's name or email
// and agent:refunds-agent reads refunds-agent (agent)
// a CI identity (repo:acme/payments:ref:refs/heads/main) reads as its repository and branch, acme/payments (main)
export const actorWord = (who: string): string => who
  .replace(/\brepo:([^:\s]+):ref:(?:refs\/(?:heads|tags)\/)?([^\s,;)]+)/g, '$1 ($2)')
  .replace(/system:serviceaccount:[^:\s]+:([^\s,;]+)/g, (_, n: string) => (/^pacto-operator\b/.test(n) ? 'Pacto' : `${n} (agent)`))
  .replace(/(?:\boidc:)?[^\s,;:()]+@[^\s,;()]+/g, (x) => personName(x))
  .replace(/\b(?:oidc|github|email|user):([^\s,;]+)/g, '$1')
  .replace(/\bagent:([^\s,;]+)/g, '$1 (agent)');

/** zoneName: the reader's time zone as a time is written beside it, short ("CET", "GMT+1"), so a time of day always
 * names its zone (R4-14, RC34): "every day at 03:00 CET", never "your time". */
export const zoneName = (at = new Date()): string => {
  try { return new Intl.DateTimeFormat('en-US', { timeZoneName: 'short' }).formatToParts(at).find((x) => x.type === 'timeZoneName')?.value ?? 'UTC'; } catch { return 'UTC'; }
};

// ── durations (R10-34, RC34): every hour count, age and bucket age a page shows is written here (kit/kit.ts durText reads Go
// durations and seconds in units), so "168h" beside "7 days" or "3.4 h" beside "3.7 hours" cannot happen ──
/** Seconds as hours, one decimal under ten (every lead time rounds this way). */
export const hoursOf = (s: number): number => { const h = s / 3600; return h < 10 ? Math.round(h * 10) / 10 : Math.round(h); };
/** Seconds as an hour figure in words ("3.7 h"). */
export const hoursText = (s: number): string => `${hoursOf(s)} h`;
/** How long since an ISO time, in the largest whole unit ("12 min ago", "3 h ago", "2 d ago"); "never" with none. */
export function agoText(iso?: string, now = Date.now()): string {
  if (!iso) return 'never';
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  return s < 3600 ? `${Math.floor(s / 60)} min ago` : s < 86400 ? `${Math.round(s / 3600)} h ago` : `${Math.floor(s / 86400)} d ago`;
}
/** A chart bucket's age, newest last: weeks for weekly buckets, days for daily ones. */
export const bucketAgo = (back: number, weekly: boolean): string => (weekly ? (back === 0 ? 'This week' : `${back}w ago`) : back === 0 ? 'Today' : `${back}d ago`);

/** joinParts (R10-36): parts joined by one separator; an empty part drops with its separator, and a bare "unknown" part
 *  after a part that already says unknown drops too ("version unknown · unknown" reads "version unknown"). A string that
 *  was joined by hand is tidied the same way. */
export function joinParts(parts: readonly (string | null | undefined | false)[] | string, sep = ' · '): string {
  const xs = (typeof parts === 'string' ? parts.split(/\s*·\s*/) : parts).map((p) => (p || '').trim()).filter(Boolean);
  return xs.filter((p, i) => !(p.toLowerCase() === 'unknown' && xs.slice(0, i).some((q) => /\bunknown\b/i.test(q)))).join(sep);
}
// clip: a label cut to n characters for a narrow cell, its last two given to an ellipsis (the whole stays in its title)
export const clip = (s: string, n: number): string => (s.length > n ? s.slice(0, n - 2) + '…' : s);

// samePerson (RC46): the one identity comparison: two names of one person, whatever their case and whether the login
// prefix (oidc:) is written; an empty name is nobody. Who a draft is by, who signed a version and whose name reads "you"
// all ask it, so no two answers tell one person apart differently (drafts.identity.property.test.ts); any other comparison
// of a person's name is refused (samePerson.arch.test.ts).
const personKey = (id: string): string => id.trim().replace(/^oidc:/i, '').toLowerCase();
export const samePerson = (a: string | null | undefined, b: string | null | undefined): boolean => !!a && !!b && !!personKey(a) && personKey(a) === personKey(b);
// keptFor: a draft kept in this browser is the person's when it names them, or names nobody (kept before drafts named
// their person: whoever opens it takes it)
export const keptFor = (by: string | null | undefined, me: string): boolean => !by || samePerson(by, me);
