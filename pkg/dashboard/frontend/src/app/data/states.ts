// The server's state words (convergence round 2, coordinator decision: domain state comes from the server). What a state
// word of a server record means (an operation's Held, a gate result's accepted, a data box's Ready) is decided once, in Go
// (pkg/facts States), and mirrored here as lib/generated/states.json (pkg/dashboard TestStatesMirror fails a copy that
// drifts). No data/ module or view compares a record's state word to a literal (facts.arch.test.ts, rule derive): it asks
// this module what the server says the word means. A word the server does not list means nothing: tone unknown, no flag.
import STATES from '../../lib/generated/states.json' with { type: 'json' };

type Meaning = { tone?: string; word?: string; is?: string[]; rank?: number };
const T = STATES as Record<string, Record<string, Meaning>>;
export type StateField = keyof typeof STATES;

// meaningOf: what value of field means; '' is the record that names no value, '*' any value the server does not list
const meaningOf = (field: StateField, value: string | null | undefined): Meaning => {
  const f = T[field] ?? {};
  return f[value ?? ''] ?? (value ? f['*'] : undefined) ?? {};
};
// is: whether value of field means flag (held, done, ready...), as the server says
export const is = (field: StateField, value: string | null | undefined, flag: string): boolean => !!meaningOf(field, value).is?.includes(flag);
// prodEnv (R15-fields): whether the server calls an environment production (fleet.ProductionEnvironment, the one
// predicate): a name production goes by on its own (environment.name), or the tier the environments answer serves for it
// (environmentTiers, read through environment.tier); never a name compared here
export const prodEnv = (name: string | null | undefined, tiers?: Readonly<Record<string, string>> | null): boolean =>
  is('environment.name', name, 'production') || is('environment.tier', name ? tiers?.[name] : undefined, 'production');
// toneOf: the dashboard tone the server gives value of field (ok, warn, err, wait), 'unknown' when it gives none
export const toneOf = (field: StateField, value: string | null | undefined, fallback = 'unknown'): string => meaningOf(field, value).tone ?? fallback;
// wordOf: the word the server says value of field reads as, fallback when it says none
export const wordOf = (field: StateField, value: string | null | undefined, fallback = ''): string => meaningOf(field, value).word ?? fallback;
// valuesOf: every value the server words for field (the record's "" and the server's "*" left out): a list of the values a
// server enum holds, as its words are served
export const valuesOf = (field: StateField): string[] => Object.keys(T[field] ?? {}).filter((k) => k && k !== '*');
// rankOf: where value of field stands in the server's order, 1 the worst; a value with no rank ranks after every ranked one
export const rankOf = (field: StateField, value: string | null | undefined): number => meaningOf(field, value).rank ?? Number.MAX_SAFE_INTEGER;
// (RC06) a status tone as a reader sees it, the server's words for it (pkg/facts States): its glyph, its word in a sentence,
// the palette colour a drawing strokes it in, and a service's compliance word. An unlisted tone draws as unknown, never ok.
export const glyphOf = (tone: string | null | undefined, fallback = ''): string => wordOf('tone.glyph', tone, fallback);
export const toneSaid = (tone: string | null | undefined): string => wordOf('tone.said', tone);
export const toneColor = (tone: string | null | undefined): string => `var(--c-${wordOf('tone.palette', tone, 'neutral')})`;
export const toneWord = (tone: string | null | undefined): string => wordOf('compliance.tone', tone, 'Unknown');
// markOf: value of field as a mark, its tone and its word (a glyph or a short word), as the server says them
export const markOf = (field: StateField, value: string | null | undefined): [tone: string, word: string] => [toneOf(field, value), wordOf(field, value)];
