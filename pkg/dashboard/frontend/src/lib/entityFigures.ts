/**
 * The entity pages' figure models (SPEC 7, P4): pure functions from the entity detail
 * the server returned to the marks, rows and wires a figure draws. Every count comes
 * from a backend total or tally, never from counting a bounded preview, and nothing is
 * drawn that the record does not assert.
 */
import type { FigTone, GlyphName, WireDef, WireStyle } from './figure.ts';
import { MAX_STACK_LAYERS, sharePct } from './figure.ts';
import type { Step } from './narrate.ts';
import { stageName } from './behavior.ts';
import { countOf, formatCount } from './format.ts';
import { phaseGlyph, phaseTone, readyTone } from './provisioning.ts';

type Ref = { key?: string; label?: string; href?: string };

interface RailStation {
  key: string; label: string; sub: string; tone: FigTone; hatch?: boolean; glyph?: GlyphName | ''; reached: boolean;
}

/** One link of a chain of stations `f0`..`f{n-1}`, left to right, top to bottom in a column. */
const chainWire = (k: number, style: WireStyle, head = true): WireDef => ({
  id: `wf${k}`, from: `f${k}`, fs: 'r', to: `f${k + 1}`, ts: 'l', col: { fs: 'b', ts: 't' }, style, tone: 'neutral', head,
});

// ── Revision: where did validation stop? ───────────────────────────────────────────

type Stage = { name: string; status: string; reason?: string; unverified?: boolean };

function stageStation(st: Stage): RailStation {
  const label = stageName(st.name);
  const base = { key: st.name, label, reached: true };
  if (st.status === 'pass') return { ...base, tone: 'ok', glyph: 'ok', sub: 'passed' };
  if (st.status === 'fail') return { ...base, tone: 'err', glyph: 'err', sub: st.reason ? `failed: ${st.reason}` : 'failed' };
  if (st.unverified) return { ...base, tone: 'neutral', hatch: true, glyph: 'unknown', sub: st.reason ? `not verified: ${st.reason}` : 'not verified' };
  return { ...base, tone: 'neutral', hatch: true, glyph: '', sub: st.reason ? `not run: ${st.reason}` : 'not run' };
}

/**
 * validationModel is the revision's validation Rail: one station per stage in run order,
 * a not-run stage drawn hatched (not run is never a pass), the wire into a stage that did
 * not run dashed. The walk takes one step per station, not-run ones included (A1b), and
 * plays on its own only when a stage failed (A2).
 */
export function validationModel(stages: Stage[]) {
  const stations = stages.map(stageStation);
  const ran = (s: Stage) => s.status === 'pass' || s.status === 'fail';
  const wires = stations.slice(1).map((_, k) => chainWire(k, ran(stages[k + 1]) ? 'obs' : 'proj'));
  const steps: Step[] = stations.map((s, k) => ({
    cap: `${s.label}: ${s.sub}.`, dur: 120, hold: 30,
    show: [`[data-m="f${k}"]`, ...(k ? [`w:wf${k - 1}`] : [])], sig: k && wires[k - 1].style === 'obs' ? [`wf${k - 1}`] : [],
  }));
  const failed = stages.findIndex((s) => s.status === 'fail');
  const notRun = stages.filter((s) => !ran(s)).length;
  const allPassed = stages.length > 0 && stages.every((s) => s.status === 'pass');
  const summary = allPassed ? `Every check passed: ${countOf(stages.length, 'check')}.`
    : failed >= 0 ? `Validation stopped at ${stations[failed].label} (${stations[failed].sub}).${notRun ? ` ${countOf(notRun, 'check')} did not run or could not be verified; that is never a pass.` : ''}`
      : `${countOf(notRun, 'check')} did not run or could not be verified; that is never a pass.`;
  return {
    stations, wires, steps, summary,
    question: allPassed ? 'Did this revision pass every check?' : 'Where did validation stop?',
    autoplay: failed >= 0,
    key: { rail: stages.map((s) => `${s.name}:${s.status}`) },
    alt: stations.map((s) => `${s.label} ${s.sub}`).join(', '),
  };
}

// ── Revisions as a Stack ───────────────────────────────────────────────────────────

interface StackRow { a: string; ref: Ref | null; label: string; note: string; dash?: boolean; current?: boolean }

/** Wires from each layer's right corner to its row, and from the plinth to its row. */
const rowWires = (rows: { a: string; dash?: boolean }[]): WireDef[] => rows.map((r) => ({
  id: `w${r.a}`, from: r.a, fs: 'c', to: `l${r.a}`, ts: 'l', style: r.dash ? 'proj' : 'obs', tone: 'neutral',
}));

/**
 * serviceStackModel draws a service's revisions newest first (Revisions is the backend's
 * chronological preview): up to five layers, the current one in accent, and every older
 * revision folded into one plinth whose row links to the full history.
 */
export function serviceStackModel(revisions: { total?: number; items?: Ref[] } | undefined, currentKey: string, label: (r: Ref) => string, currentRef?: Ref | null) {
  const items = revisions?.items ?? [];
  const total = revisions?.total ?? items.length;
  const shown = items.slice(0, MAX_STACK_LAYERS);
  const earlier = Math.max(0, total - shown.length);
  const rows: StackRow[] = shown.map((r, k) => ({
    a: `r${k}`, ref: r, label: label(r), current: r.key === currentKey,
    note: r.key === currentKey ? 'current' : k === 0 ? 'newest' : '',
  }));
  const wires = rowWires(rows);
  if (earlier) wires.push({ id: 'wplinth', from: 'plinth', fs: 'c', to: 'lplinth', ts: 'l', style: 'obs', tone: 'neutral' });
  const newest = rows[0]?.label ?? '';
  const oldest = total === items.length && items.length ? label(items[items.length - 1]) : '';
  // The revision in use is named even when it is older than the layers drawn: then it
  // sits on the plinth, and the plinth's row says so.
  const current = currentRef ? label(currentRef) : '';
  const currentFolded = !!current && !rows.some((r) => r.current);
  return {
    rows, earlier, total, wires, newest, oldest, current, currentFolded,
    layers: rows.map((r) => ({ tone: r.current ? 'accent' : 'neutral', a: r.a, m: r.a })),
    alt: `${countOf(total, 'revision')}${newest ? `; the newest is ${newest}` : ''}${earlier ? `; ${formatCount(earlier)} earlier ones on the plinth` : ''}${currentFolded ? `, the current ${current} among them` : ''}.`,
  };
}

/**
 * revisionStackModel draws one revision between its neighbours: the next published
 * revision above (dashed), this one in accent, the previous one below (dashed). The
 * neighbours are the engine's adjacency; a revision without one draws none.
 */
export function revisionStackModel(self: Ref & { version?: string }, prev: Ref | null | undefined, next: Ref | null | undefined, label: (r: Ref) => string) {
  const rows: StackRow[] = [
    ...(next ? [{ a: 'n', ref: next, label: label(next), note: 'next', dash: true }] : []),
    { a: 'c', ref: null, label: self.version || label(self), note: 'this revision', current: true },
    ...(prev ? [{ a: 'pv', ref: prev, label: label(prev), note: 'previous', dash: true }] : []),
  ];
  return {
    rows, wires: rowWires(rows),
    layers: rows.map((r) => ({ tone: r.current ? 'accent' : 'neutral', dash: !!r.dash, a: r.a, m: r.a })),
    summary: `${prev ? `Previous ${label(prev)}.` : 'No previous revision.'} ${next ? `Next ${label(next)}.` : 'No newer revision.'}`,
    alt: rows.map((r) => `${r.note} ${r.label}`).join(', '),
  };
}

// ── Target: where it runs, and on what link ────────────────────────────────────────

/** SPEC 2.1: an exact match is observed, an inferred one projected, an ambiguous one dotted, none missing. */
const LINK_WIRE: Record<string, WireStyle> = { exact: 'obs', inferred: 'proj', ambiguous: 'stale', unresolved: 'broken' };
const LINK_WORDS: Record<string, string> = {
  exact: 'Its digest matches this revision: the link is observed.',
  inferred: 'Matched by name and version only: the link is inferred.',
  ambiguous: 'More than one revision matches: the link is ambiguous.',
  unresolved: 'No known revision matches: the link is missing.',
};

export function targetModel(linkState: string | undefined) {
  const style = LINK_WIRE[linkState ?? ''] ?? 'broken';
  return {
    style,
    words: LINK_WORDS[linkState ?? ''] ?? LINK_WORDS.unresolved,
    wires: [{ id: 'wlink', from: 'plinth', fs: 'c', to: 'rev', ts: 'l', col: { fs: 'b', ts: 't' }, style, tone: style === 'stale' ? 'warn' : 'neutral' } as WireDef],
  };
}

// ── Source: what it reports, and is it current ─────────────────────────────────────

const SOURCE_MARK: Record<string, { tone: FigTone; hatch?: boolean; glyph: GlyphName; style: WireStyle; words: string }> = {
  available: { tone: 'ok', glyph: 'ok', style: 'obs', words: 'current' },
  stale: { tone: 'warn', glyph: 'warn', style: 'stale', words: 'stale' },
  partial: { tone: 'neutral', hatch: true, glyph: 'unknown', style: 'stale', words: 'answered in part' },
  unavailable: { tone: 'err', glyph: 'err', style: 'broken', words: 'unavailable' },
};

export function sourceModel(health: string | undefined) {
  const m = SOURCE_MARK[health ?? ''] ?? { tone: 'neutral' as FigTone, hatch: true, glyph: 'unknown' as GlyphName, style: 'stale' as WireStyle, words: 'in an unknown state' };
  return {
    ...m,
    wires: [{ id: 'wsrc', from: 'src', fs: 'r', to: 'snap', ts: 'l', col: { fs: 'b', ts: 't' }, style: m.style, tone: m.tone === 'warn' ? 'warn' : 'neutral' } as WireDef],
  };
}

/** Sources about one revision: the ones the backend named, worst first, at most three. */
export const MAX_EVIDENCE_MARKS = 3;

/**
 * evidenceModel draws where the evidence about a revision comes from: each named source
 * wired into the revision in its state's style (an unavailable source's wire is broken,
 * and sends nothing), and the rest a "+N" count. Counts come from the backend tally
 * over every source, never from the named ones.
 */
export function evidenceModel(sources: { total?: number; items?: (Ref & { status?: string; secondary?: string })[] } | undefined, counts: { available?: number } | undefined) {
  const items = (sources?.items ?? []).slice(0, MAX_EVIDENCE_MARKS);
  const total = sources?.total ?? items.length;
  const marks = items.map((r, k) => ({ ref: r, a: `e${k}`, ...sourceModel(r.status) }));
  const more = total - marks.length;
  // The unnamed sources are solid only when every one of them is current; otherwise
  // dotted, so no source that is not current hides behind a solid wire.
  const restCurrent = (counts?.available ?? 0) - marks.filter((mk) => mk.ref.status === 'available').length === more;
  // Stacked in one column the wires would cross the sources under them, so the
  // vertical layout lists the sources instead.
  const when: WireDef['when'] = ['wide', 'mid', 'narrow'];
  const wires: WireDef[] = [
    ...marks.map((mk): WireDef => ({ id: `w${mk.a}`, from: mk.a, fs: 'r', to: 'rv', ts: 'l', when, style: mk.style, tone: mk.tone === 'warn' ? 'warn' : 'neutral' })),
    ...(more ? [{ id: 'wem', from: 'em', fs: 'r', to: 'rv', ts: 'l', when, style: restCurrent ? 'obs' : 'stale', tone: 'neutral' } as WireDef] : []),
  ];
  return { marks, more, total, wires, restCurrent };
}

// ── Offering: who provides it, who uses it, and is their request ready ─────────────

export interface PhaseTally { requested?: number; provisioning?: number; ready?: number; readyUnsigned?: number; failed?: number; deleting?: number; unknown?: number }

export interface PhaseStation { key: string; label: string; sub: string; tone: FigTone; hatch?: boolean; glyph: GlyphName | ''; n: number; share: string; consumers: number }

const PHASES: [Exclude<keyof PhaseTally, 'readyUnsigned'>, string, string, FigTone, GlyphName | '', boolean?][] = [
  ['requested', 'Requested', 'asked for, not started', 'info', 'progress'],
  ['provisioning', 'Provisioning', 'being created', 'info', 'progress'],
  ['ready', 'Ready', 'in use', 'ok', 'ok'],
  ['deleting', 'Deleting', 'being removed', 'info', 'none'],
  ['failed', 'Failed', 'did not become ready', 'err', 'err'],
  ['unknown', 'Not reported', 'no phase a provider reported can be trusted, so readiness is unknown', 'neutral', 'unknown', true],
];

/**
 * The provider marks: up to two named, or one and a "+N" count when there are more.
 * When requests have no reported phase, the Not reported station takes one of the
 * figure's 20 marks (G1), so the providers fold into a single mark: the one provider,
 * or a "+N" count of them all.
 */
export const MAX_PROVIDER_MARKS = 2;

/**
 * offeringModel draws the providers wired into the offering, and the offering's
 * requests (one per use, environment and entry) on the phase track: where they are now,
 * never how they moved, because providers report only the current phase (A6). A phase
 * with no request keeps its station, neutral, with 0. A station counts requests (C14:
 * one denominator, the hub's), and names apart the distinct consumers behind them,
 * the list its phase filter opens (T3): one consumer Ready in three environments is
 * three requests and one consumer.
 */
export function offeringModel(providers: { total?: number; items?: Ref[] }, phases: PhaseTally | undefined, phaseConsumers?: PhaseTally) {
  const items = providers.items ?? [];
  const total = providers.total ?? items.length;
  const cap = phases?.unknown ? 1 : MAX_PROVIDER_MARKS;
  const named = total > cap ? items.slice(0, cap - 1) : items.slice(0, cap);
  const more = total - named.length;
  const track = phaseTrack(phases, phaseConsumers);
  const marks = [...named.map((_, k) => `p${k}`), ...(more ? ['pm'] : [])];
  const wires: WireDef[] = [
    // Providers fan into the offering from above; the vertical layout lists them instead.
    ...marks.map((a): WireDef => ({ id: `w${a}`, from: a, fs: 'b', to: 'hub', ts: 't', style: 'obs', tone: 'neutral', when: NOT_COL })),
    ...track.wires,
  ];
  const summary = track.requests
    ? `Of ${countOf(track.requests, 'request')}, ${track.rest}`
    : 'No consumer has asked a provider for a resource yet.';
  return {
    named, more, total, requests: track.requests, stations: track.stations, wires, summary,
    alt: `${countOf(total, 'provider')}; ${summary}`,
  };
}

const NOT_COL: WireDef['when'] = ['wide', 'mid', 'narrow'];

/**
 * phaseTrack is the phase track both offering figures draw: one station per phase
 * with its request count, its share and the distinct consumers behind it, the wires
 * from the hub along the track (red into Failed only when something failed) and the
 * sentence that reads the tally after "Of N requests".
 */
export function phaseTrack(phases: PhaseTally | undefined, phaseConsumers?: PhaseTally) {
  const n = (k: keyof PhaseTally) => phases?.[k] ?? 0;
  const requests = PHASES.reduce((sum, [k]) => sum + n(k), 0);
  const unsigned = n('readyUnsigned');
  const stations: PhaseStation[] = PHASES.map(([key, label, sub, tone, glyph, hatch]) => {
    const c = n(key);
    // Only a signed Ready reads positive: with every Ready unsigned the station is info and draws no check.
    if (key === 'ready' && c) {
      tone = readyTone(c, unsigned);
      glyph = tone === 'ok' ? 'ok' : 'none';
      if (unsigned) sub = `${sub}; ${formatCount(unsigned)} unsigned`;
    }
    return { key, label, sub, n: c, share: sharePct(c, requests), consumers: phaseConsumers?.[key] ?? 0, tone: c ? tone : 'neutral', hatch: hatch && c > 0, glyph: c ? glyph : '' };
  });
  const wires: WireDef[] = [
    // A request moves from the hub onto the track, so the wire carries an arrowhead (C13b).
    { id: 'whub', from: 'hub', fs: 'r', to: 'ph-requested', ts: 'l', col: { fs: 'b', ts: 't' }, style: 'obs', tone: 'accent', head: true },
    ...(['requested', 'provisioning', 'ready'] as const).map((k, i): WireDef => ({
      id: `wt${i}`, from: `ph-${k}`, fs: 'r', to: `ph-${PHASES[i + 1][0]}`, ts: 'l', col: { fs: 'b', ts: 't' }, style: 'obs', tone: 'neutral', head: true,
    })),
    // Red only when something failed: an empty branch is not an alarm.
    { id: 'wfail', from: 'ph-provisioning-b', fs: 'c', to: 'ph-failed', ts: 't', style: 'obs', tone: n('failed') ? 'err' : 'neutral', head: true, when: NOT_COL },
  ];
  const progress = n('requested') + n('provisioning');
  const rest = `${formatCount(n('ready'))} ${n('ready') === 1 ? 'is' : 'are'} ready${unsigned ? ` (${formatCount(unsigned)} unsigned)` : ''}, ${formatCount(progress)} in progress, ${formatCount(n('failed'))} failed and ${formatCount(n('deleting'))} being removed; ${formatCount(n('unknown'))} ${n('unknown') === 1 ? 'has' : 'have'} no reported phase, so their readiness is unknown.`;
  return { requests, stations, wires, rest };
}

// ── Offering use: is this one request ready? ───────────────────────────────────────

export interface UseRequest { phase?: string; environment?: string; entry?: string; asOf?: string; verified?: boolean; suggestion?: string }

/**
 * useDetailModel is one request of an offering use on its rail: Requested →
 * Provisioning → Ready (or Failed), then Deleting when that is where it is. A provider
 * reports only the current phase (A6), so the narration is one step: the current
 * station appears with its reported time. Earlier stations are drawn at rest, for
 * their order only, and no signal runs. A request with no trusted phase is unknown:
 * every station hatched, no step.
 */
export function useDetailModel(req: UseRequest, when: string) {
  const phase = req.phase ?? 'Unknown';
  const names = ['Requested', 'Provisioning', phase === 'Failed' ? 'Failed' : 'Ready', ...(phase === 'Deleting' ? ['Deleting'] : [])];
  const cur = names.indexOf(phase);
  const verified = req.verified !== false;
  const stations: RailStation[] = names.map((label, k) => cur < 0
    ? { key: label, label, sub: 'unknown', tone: 'neutral', hatch: true, glyph: '', reached: false }
    : {
      key: label, label, reached: k <= cur,
      tone: k === cur ? phaseTone(phase, verified) : 'neutral', glyph: k === cur ? phaseGlyph(phase, verified) : '',
      sub: k === cur ? `last reported ${when}` : k < cur ? 'came before' : 'not reached',
    });
  const wires = stations.slice(1).map((_, k) => chainWire(k, k < cur ? 'obs' : 'proj'));
  const steps: Step[] = cur < 0 ? [] : [{ cap: `${phase}${phase === 'Ready' && !verified ? ' (unsigned)' : ''}: reported ${when}.`, dur: 240, show: [`[data-m="f${cur}"]`] }];
  const where = [req.environment, req.entry].filter(Boolean).join(' ');
  return {
    stations, wires, steps,
    key: { phase, where },
    summary: cur < 0
      ? 'The provider has not reported a phase Pacto can trust, so readiness is unknown.'
      : `The provider reported ${phase} ${when}. Earlier phases are drawn for their order only; the provider reports only the current one.${req.verified === false ? ' The report is not signed.' : ''}`,
    alt: `${where ? `${where}: ` : ''}${cur < 0 ? 'unknown' : `${phase}, reported ${when}`}.`,
  };
}

// ── Environment: where does this environment come from? ────────────────────────────

/** The environment parts the origin figure reads (Fleet.EnvironmentDetailData). */
export interface EnvOrigin {
  declarations?: { service?: Ref; revision?: Ref & { kind?: string }; lifetime?: string }[];
  offering?: Ref & { kind?: string };
  provisioning?: { phase: string; verified: boolean; reason?: string };
  cluster?: { name?: string; id?: string };
  join?: string;
}

/**
 * environmentModel is the environment's origin Rail: its declaration → the offering
 * revision it names → the composite the provider reports → the member cluster it
 * produced. A part the record does not assert is drawn hatched and not reached, and
 * the wire into it is projected, never observed. The declaration, offering and cluster
 * name what they open; the composite has no fleet kind, so the caller makes it open the
 * provisioning report.
 */
export function environmentModel(d: EnvOrigin) {
  const decl = d.declarations?.[0];
  const more = (d.declarations?.length ?? 0) - 1;
  const p = d.provisioning;
  const phaseKnown = !!p && p.phase !== 'Unknown';
  const joined = d.join === 'joined' && !!d.cluster;
  const stations: (RailStation & { ref?: Ref & { kind?: string } })[] = [
    decl
      ? { key: 'declaration', label: decl.service?.label ?? 'declaration', sub: `declares it${decl.lifetime === 'temporary' ? ', temporary' : ''}${more > 0 ? `, and ${more} more` : ''}`, tone: 'neutral', glyph: '', reached: true, ref: decl.revision }
      : { key: 'declaration', label: 'No declaration', sub: 'only observed running', tone: 'neutral', hatch: true, glyph: 'unknown', reached: false },
    d.offering
      ? { key: 'offering', label: d.offering.label ?? d.offering.key ?? 'offering', sub: 'the offering revision it names', tone: 'neutral', glyph: '', reached: true, ref: d.offering }
      : { key: 'offering', label: 'No offering', sub: decl ? 'none resolves in this snapshot' : 'no declaration names one', tone: 'neutral', hatch: true, glyph: 'unknown', reached: false },
    phaseKnown
      ? { key: 'composite', label: 'Composite', sub: `${p!.phase}${p!.verified ? '' : ' (unsigned)'}, as the provider reports`, tone: phaseTone(p!.phase, p!.verified), glyph: phaseGlyph(p!.phase, p!.verified), reached: true }
      : { key: 'composite', label: 'Composite', sub: p?.reason || 'no provider reported it', tone: 'neutral', hatch: true, glyph: 'unknown', reached: false },
    joined
      ? { key: 'cluster', label: d.cluster!.name || d.cluster!.id || 'cluster', sub: 'joined as a member', tone: 'ok', glyph: 'ok', reached: true }
      : { key: 'cluster', label: 'Member cluster', sub: d.join === 'waiting' ? 'Ready, waiting to join' : 'not joined', tone: 'neutral', hatch: true, glyph: d.join === 'waiting' ? 'progress' : 'unknown', reached: false },
  ];
  const wires = stations.slice(1).map((s, k) => chainWire(k, s.reached && stations[k].reached ? 'obs' : 'proj'));
  const last = stations.reduce((n, s, i) => (s.reached ? i : n), -1);
  const summary = joined
    ? `${decl?.service?.label ?? 'A service'} declares it, ${d.offering?.label ?? 'its offering'} produced it and its cluster ${d.cluster!.name || d.cluster!.id} joined as a member.`
    : last < 0 ? 'Nothing Pacto reads tells where this environment comes from.'
      : `It stops at ${stations[last].label}: ${stations[last + 1]?.sub ?? ''}.`;
  return { stations, wires, summary, alt: stations.map((s) => `${s.label}: ${s.sub}`).join('; ') + '.' };
}
