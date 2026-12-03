/**
 * The contract page's version history (#600 P21): the pure models HistoryStrip,
 * HistorySteps, JumpTo and CompareView draw from the GET /api/fleet/history and
 * GET /api/fleet/compare answers. The server bins, folds and pages; the browser only
 * places marks and words, so 1000 revisions cost the page one window of steps.
 */
import type { HistoryWindow, RevisionCompare } from './api.ts';
import { countOf, formatCount } from './format.ts';

type Step = NonNullable<NonNullable<HistoryWindow['groups']>[number]['steps']>[number];
type Group = NonNullable<HistoryWindow['groups']>[number];
type Change = NonNullable<RevisionCompare['changes']>[number];

/** The most steps the open group puts in the page at once; the rest page. */
export const STEP_CAP = 50;
/** Unknown and potential marks keep at least this many pixels apart. */
export const UNKNOWN_GAP_PX = 12;
/** Major tick labels keep at least this many pixels apart. */
export const TICK_GAP_PX = 32;

/** CLASS is a step or mark class as a glyph, a tone and a word, never colour alone. */
export const CLASS: Record<string, { glyph: string; tone: 'ok' | 'warn' | 'err' | 'unknown' | 'neutral'; word: string }> = {
  initial: { glyph: '•', tone: 'neutral', word: 'first' },
  compatible: { glyph: '✓', tone: 'ok', word: 'compatible' },
  potential: { glyph: '▲', tone: 'warn', word: 'potentially breaking' },
  breaking: { glyph: '✕', tone: 'err', word: 'breaking' },
  held: { glyph: '▲', tone: 'warn', word: 'held' },
  unknown: { glyph: '?', tone: 'unknown', word: 'unknown' },
};
export const classOf = (c: string) => CLASS[c] ?? CLASS.unknown;

/** parseCompare reads ?compare=A..B; null when either side is missing. */
export function parseCompare(spec: string): { a: string; b: string } | null {
  const i = spec.indexOf('..');
  if (i <= 0 || i + 2 >= spec.length) return null;
  return { a: spec.slice(0, i), b: spec.slice(i + 2) };
}

/** refName is how a revision is named in a compare: its version, else its key. */
export const refName = (r: { version?: string; key: string }) => r.version || r.key;

const ms = (t?: string) => (t ? Date.parse(t) : NaN);
const day = (t?: string) => (t ? t.slice(0, 10) : '');
const major = (v?: string) => (v ?? '').split('.')[0];

export interface StripBar { i: number; x: number; w: number; h: number; breaking: number; unknown: number; held: number; n: number }
export interface StripMark { key: string; x: number; cls: string; version: string; reason: string }
export interface StripModel { bars: StripBar[]; ticks: { key: string; x: number; label: string; align: 'start' | 'middle' | 'end' }[]; marks: StripMark[]; running: { key: string; x: number; version: string; environment: string; targets: number }[]; start: number; end: number }

/** stripModel places the bins, the major ticks, the marks and the running versions
 *  on the span in percent of its width; width (px) thins the unknown and potential
 *  marks to one per UNKNOWN_GAP_PX, so a dense run reads as one "?". */
export function stripModel(w: HistoryWindow, width: number): StripModel {
  const bins = w.bins ?? [];
  const start = ms(bins[0]?.start);
  const end = ms(bins[bins.length - 1]?.end);
  const span = end - start;
  const xOf = (at?: string) => (span > 0 && at ? Math.min(100, Math.max(0, ((ms(at) - start) / span) * 100)) : NaN);
  const max = Math.max(1, ...bins.map((b) => b.revisions));
  const bw = bins.length ? 100 / bins.length : 0;
  const bars = bins.map((b, i) => ({ i, x: i * bw, w: bw, h: b.revisions / max, breaking: b.breaking ?? 0, unknown: b.unknown ?? 0, held: b.held ?? 0, n: b.revisions }));
  // A tick label keeps TICK_GAP_PX from the one before it, and the first and last sit
  // inside the strip instead of centred over its edge.
  let lastLabel = -Infinity;
  const ticks = (w.ticks ?? []).map((t) => ({ key: t.key, x: xOf(t.at), label: `v${major(t.version)}`, align: 'middle' as 'start' | 'middle' | 'end' }))
    .filter((t) => !Number.isNaN(t.x))
    .map((t) => {
      const px = (t.x / 100) * width;
      if (width > 0 && px - lastLabel < TICK_GAP_PX) return { ...t, label: '' };
      lastLabel = px;
      return { ...t, align: px < TICK_GAP_PX / 2 ? 'start' as const : px > width - TICK_GAP_PX / 2 ? 'end' as const : 'middle' as const };
    });
  const marks: StripMark[] = [];
  let lastSoft = -Infinity;
  const gap = width > 0 ? (UNKNOWN_GAP_PX / width) * 100 : 0;
  for (const m of [...(w.marks ?? [])].sort((p, q) => ms(p.at) - ms(q.at))) {
    const x = xOf(m.at);
    if (Number.isNaN(x)) continue;
    const soft = m.class === 'unknown' || m.class === 'potential';
    if (soft && x - lastSoft < gap) continue;
    if (soft) lastSoft = x;
    marks.push({ key: m.key, x, cls: m.class, version: m.version ?? '', reason: m.reason ?? '' });
  }
  const running = (w.running ?? []).map((r) => ({ key: r.key, x: xOf(r.at), version: r.version ?? '', environment: r.environment ?? '', targets: r.targets }));
  return { bars, ticks, marks, running, start, end };
}

/** stripSummary is the strip in words: the one sentence a screen reader hears. */
export function stripSummary(w: HistoryWindow): string {
  const bins = w.bins ?? [];
  const unknown = bins.reduce((n, b) => n + (b.unknown ?? 0), 0);
  const breaking = (w.marks ?? []).filter((m) => m.class === 'breaking').length;
  const held = (w.marks ?? []).filter((m) => m.class === 'held').length;
  const span = bins.length ? ` from ${day(bins[0].start)} to ${day(bins[bins.length - 1].end)}` : '';
  const parts = [countOf(w.ticks?.length ?? 0, 'major release'), `${formatCount(breaking)} breaking (✕)`];
  if (held) parts.push(`${formatCount(held)} held (▲)`);
  parts.push(`${formatCount(unknown)} unknown (?, drawn at most once per ${UNKNOWN_GAP_PX} px)`);
  const undated = w.undated ? ` ${countOf(w.undated, 'revision')} no source dated sit in no bar.` : '';
  return `${countOf(w.revisions, 'revision')}${span}: ${parts.join(', ')}.${undated}`;
}

/** binsOf is the bins a brush between two time stamps covers, as indices. */
export function binsOf(w: HistoryWindow, since: string, until: string): [number, number] | null {
  const bins = w.bins ?? [];
  if (!since || !until || !bins.length) return null;
  const s = ms(since), u = ms(until);
  const i = bins.findIndex((b) => ms(b.end) > s);
  let j = bins.length - 1;
  while (j > 0 && ms(bins[j].start) >= u) j--;
  return i < 0 || j < i ? null : [i, j];
}

/** spanOf is the time span bins i..j cover, the since and until a brush sends. */
export function spanOf(w: HistoryWindow, i: number, j: number): { since: string; until: string } {
  const bins = w.bins ?? [];
  const [a, b] = i <= j ? [i, j] : [j, i];
  return { since: bins[Math.max(0, a)]?.start ?? '', until: bins[Math.min(bins.length - 1, b)]?.end ?? '' };
}

/** stepCount is how many revisions a step stands for: a folded run holds several. */
export const stepCount = (s: Step) => s.folded || 1;

/** groupModel is one major and minor of the steps as its one-line row. */
export function groupModel(g: Group) {
  const steps = g.steps ?? [];
  const dates = steps.flatMap((s) => [s.at, s.through?.at]).filter(Boolean).map((t) => day(t)).sort();
  const n = steps.reduce((k, s) => k + stepCount(s), 0);
  const count = (c: string) => steps.filter((s) => s.class === c).length;
  const m = major(g.label);
  return {
    label: g.label,
    title: m && m !== g.label ? `${m}.x › ${g.label}` : g.label,
    words: countOf(n, 'revision'),
    from: dates[0] ?? '',
    to: dates[dates.length - 1] ?? '',
    breaking: count('breaking'),
    unknown: count('unknown') + count('potential'),
    held: count('held'),
  };
}

/** groupOf is the label of the group holding the revision key, '' when none does. */
export function groupOf(w: HistoryWindow | null, key: string): string {
  if (!w || !key) return '';
  return (w.groups ?? []).find((g) => (g.steps ?? []).some((s) => s.key === key))?.label ?? '';
}

/** flatSteps is the page's steps, newest first, in the order the keyboard walks. */
export const flatSteps = (w: HistoryWindow | null): Step[] => (w?.groups ?? []).flatMap((g) => g.steps ?? []);

/** orderPicks puts the older of two picked revisions first, so a compare reads forward. */
export function orderPicks(w: HistoryWindow | null, a: string, b: string): [string, string] {
  const steps = flatSteps(w);
  const ia = steps.findIndex((s) => refName(s) === a);
  const ib = steps.findIndex((s) => refName(s) === b);
  return ia >= 0 && ib >= 0 && ia < ib ? [b, a] : [a, b];
}

/** runningSide is the compare name of the revision production runs: an environment
 *  whose name says prod, else the first one any target runs; '' when none runs. */
export function runningSide(w: HistoryWindow | null): { spec: string; environment: string } {
  const running = (w?.running ?? []).filter((r) => r.environment);
  const env = running.find((r) => /prod/i.test(r.environment ?? '')) ?? running[0];
  return env ? { spec: `running:${env.environment}`, environment: env.environment ?? '' } : { spec: '', environment: '' };
}

/** The jump anchors: the revision each names, by version, or why it cannot jump. */
export function anchors(w: HistoryWindow | null): { id: string; label: string; jump: string; why: string }[] {
  const a = w?.anchors ?? {};
  const run = runningSide(w);
  const running = (w?.running ?? []).find((r) => `running:${r.environment}` === run.spec) ?? w?.running?.[0];
  const one = (id: string, label: string, ref: { version?: string } | undefined, none: string) => ({ id, label, jump: ref?.version ?? '', why: ref?.version ? '' : none });
  return [
    one('running', 'Running now', running, 'No target this view holds runs a revision of this service'),
    one('last-breaking', 'Last breaking', a.lastBreaking, 'No revision of this service is breaking'),
    one('first', 'First version', a.first, 'No revision is known'),
    one('since-visit', 'Since my last visit', a.sinceVisit, 'Nothing new since your last visit, or this is your first visit'),
  ];
}

export const CATEGORIES: { id: string; label: string }[] = [
  { id: 'operations', label: 'Operations' },
  { id: 'configuration', label: 'Configuration' },
  { id: 'dependencies', label: 'Dependencies' },
  { id: 'guarantees', label: 'Guarantees' },
  { id: 'lifecycle', label: 'Lifecycle' },
  { id: 'state', label: 'State' },
  { id: 'workload', label: 'Workload' },
  { id: 'environments', label: 'Environments' },
  { id: 'policies', label: 'Policies' },
  { id: 'other', label: 'Other' },
];

/** compareSections groups the changes by category in a fixed order; none names the
 *  categories with no change in one line. */
export function compareSections(c: RevisionCompare): { sections: { id: string; label: string; changes: Change[] }[]; none: string[] } {
  const by = new Map<string, Change[]>();
  for (const ch of c.changes ?? []) by.set(ch.category, [...(by.get(ch.category) ?? []), ch]);
  const sections = CATEGORIES.filter((k) => by.has(k.id)).map((k) => ({ ...k, changes: by.get(k.id)! }));
  const none = CATEGORIES.filter((k) => !by.has(k.id)).map((k) => k.label.toLowerCase());
  return { sections, none };
}

export const CHANGE_GLYPH: Record<string, string> = { added: '+', removed: '−', modified: '~' };
export const IMPACT: Record<string, { glyph: string; tone: 'ok' | 'warn' | 'err'; word: string }> = {
  BREAKING: { glyph: '✕', tone: 'err', word: 'breaking' },
  POTENTIAL_BREAKING: { glyph: '▲', tone: 'warn', word: 'potentially breaking' },
  NON_BREAKING: { glyph: '✓', tone: 'ok', word: 'compatible' },
};

/** compareSummary is the compare answer's one sentence. */
export function compareSummary(c: RevisionCompare): string {
  const changes = c.changes ?? [];
  const breaking = changes.filter((x) => x.classification === 'BREAKING').length;
  const unknown = changes.filter((x) => !x.introducedBy).length;
  const between = Math.max(0, c.steps);
  const parts = [`${countOf(between, 'revision')} walked between them`, `overall ${IMPACT[c.classification]?.word ?? 'unknown'}`, countOf(changes.length, 'change')];
  if (breaking) parts.push(`${formatCount(breaking)} breaking`);
  if (unknown) parts.push(`${formatCount(unknown)} with an unknown origin`);
  return `${parts.join(', ')}.`;
}
