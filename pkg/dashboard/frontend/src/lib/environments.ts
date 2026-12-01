/**
 * The environment page's words (515-S13): pure functions from the environment detail
 * the server returned to the status strip, the attention rows and the expiry line.
 * Unknown is never drawn as a pass, and every word comes from a field the record
 * carries.
 */
import type { components } from './generated/schema';
import type { GlyphName } from './figure.ts';
import { phaseGlyph, phaseTone } from './provisioning.ts';
import { timeLabel } from './delivery.ts';

export type EnvironmentDetail = components['schemas']['Fleet.EnvironmentDetailData'];
export type EnvironmentTarget = components['schemas']['Fleet.EnvironmentTarget'];

type Tone = 'ok' | 'err' | 'warn' | 'info' | 'neutral';

/** One part of the status strip: declared, provisioned, joined or ready. */
export interface StatusPart { key: 'declared' | 'provisioned' | 'joined' | 'ready'; label: string; word: string; tone: Tone; glyph: GlyphName; hatch: boolean }

const READY: Record<string, { word: string; tone: Tone; glyph: GlyphName }> = {
  ready: { word: 'ready', tone: 'ok', glyph: 'ok' },
  'not-ready': { word: 'not ready', tone: 'err', glyph: 'err' },
  unknown: { word: 'unknown', tone: 'neutral', glyph: 'unknown' },
};
const JOIN: Record<string, { word: string; tone: Tone; glyph: GlyphName }> = {
  joined: { word: 'joined', tone: 'ok', glyph: 'ok' },
  waiting: { word: 'waiting to join', tone: 'info', glyph: 'progress' },
  unknown: { word: 'unknown', tone: 'neutral', glyph: 'unknown' },
};

/**
 * statusParts is the strip: declared, provisioned, joined and ready, in that order. An
 * environment no offering produces has only the first part (nothing provisions it), and
 * every part Pacto cannot tell is unknown, hatched, never a pass.
 */
export function statusParts(d: EnvironmentDetail): StatusPart[] {
  const n = d.declarations?.length ?? 0;
  const parts: StatusPart[] = [{ key: 'declared', label: 'Declared', word: n ? `by ${n} ${n === 1 ? 'service' : 'services'}` : 'only observed', tone: n ? 'ok' : 'neutral', glyph: n ? 'ok' : 'none', hatch: false }];
  if (!d.provisioning) return parts;
  const p = d.provisioning;
  const unknown = (key: StatusPart['key'], label: string): StatusPart => ({ key, label, word: 'unknown', tone: 'neutral', glyph: 'unknown', hatch: true });
  const tone = phaseTone(p.phase, p.verified);
  parts.push(p.phase === 'Unknown' ? unknown('provisioned', 'Provisioned')
    : { key: 'provisioned', label: 'Provisioned', word: p.phase.toLowerCase() + (p.verified ? '' : ' (unsigned)'), tone: tone === 'info' ? 'info' : tone, glyph: phaseGlyph(p.phase, p.verified), hatch: false });
  const j = JOIN[d.join ?? 'unknown'];
  parts.push(d.join === 'unknown' || !d.join ? unknown('joined', 'Joined') : { key: 'joined', label: 'Joined', ...j, hatch: false });
  const r = READY[d.ready ?? 'unknown'];
  parts.push(d.ready === 'unknown' || !d.ready ? unknown('ready', 'Ready') : { key: 'ready', label: 'Ready', ...r, hatch: false });
  return parts;
}

/** worstReason is the reason of the worst part in words: why it is not ready, or why provisioning says what it says. */
export function worstReason(d: EnvironmentDetail): string {
  return d.readyReason || d.provisioning?.reason || '';
}

/** requestedBy names who asked for the environment: the publisher of the first declaring revision, and how many more. */
export function requestedBy(d: EnvironmentDetail): string {
  const pubs = [...new Set((d.declarations ?? []).map((x) => x.publisher).filter(Boolean))];
  if (!pubs.length) return '';
  return pubs.length === 1 ? pubs[0] : `${pubs[0]} and ${pubs.length - 1} more`;
}

/** expiryLine says when a temporary environment ends and that Pacto then retires it; empty for none. */
export function expiryLine(d: EnvironmentDetail): string {
  const temp = (d.declarations ?? []).filter((x) => x.lifetime === 'temporary' && x.expires);
  if (!temp.length) return '';
  if (temp.every((x) => x.expired)) return 'Expired: every declaration passed its expiry, so Pacto retires it (inferred against this answer\'s time).';
  // ponytail: RFC 3339 strings in one zone sort as times; parse them if declarations mix zones.
  const last = temp.map((x) => x.expires!).sort().at(-1)!;
  return `Expires ${timeLabel(last)}, then retired.`;
}

/** One attention row: a problem, its glyph and which drill it opens. */
export interface AttentionRow { key: string; text: string; tone: Tone; glyph: GlyphName }

/**
 * attention is what needs a person on this page, worst first: readiness that does not
 * pass, a cluster that has not joined, an unavailable or unknown offering target and an
 * expired declaration. Each row opens the drill: the report it rests on (in) and the
 * services placed there (out).
 */
export function attention(d: EnvironmentDetail): AttentionRow[] {
  const out: AttentionRow[] = [];
  if (d.ready === 'not-ready') out.push({ key: 'ready', text: `Not ready: ${d.readyReason || 'the provider reports a problem'}`, tone: 'err', glyph: 'err' });
  else if (d.ready === 'unknown') out.push({ key: 'ready', text: `Readiness unknown: ${d.readyReason || 'nothing tells'}. Deliveries wait.`, tone: 'neutral', glyph: 'unknown' });
  if (d.join === 'waiting') out.push({ key: 'join', text: 'The provider reports the cluster Ready and it has not joined as a member yet.', tone: 'info', glyph: 'progress' });
  for (const t of d.targets?.items ?? []) {
    if (t.state === 'unavailable') out.push({ key: `target-${t.name}`, text: `Target ${t.name} unavailable: ${t.code ? `${t.code}, ` : ''}${t.reason}`, tone: 'err', glyph: 'err' });
    else if (t.state === 'unknown') out.push({ key: `target-${t.name}`, text: `Target ${t.name} unknown: ${t.reason}`, tone: 'neutral', glyph: 'unknown' });
  }
  if ((d.declarations ?? []).some((x) => x.expired)) out.push({ key: 'expired', text: 'A declaration passed its expiry.', tone: 'warn', glyph: 'warn' });
  return out;
}

const TARGET: Record<string, { word: string; tone: Tone; glyph: GlyphName }> = {
  available: { word: 'available', tone: 'ok', glyph: 'ok' },
  risk: { word: 'risk: static keys', tone: 'warn', glyph: 'warn' },
  unavailable: { word: 'unavailable', tone: 'err', glyph: 'err' },
  unknown: { word: 'unknown', tone: 'neutral', glyph: 'unknown' },
};

/** targetState is the words, tone and glyph of an offering target's state; risk says it is a risk. */
export function targetState(state: string): { word: string; tone: Tone; glyph: GlyphName } {
  return TARGET[state] ?? TARGET.unknown;
}

/** targetTip is a target's ProviderConfig, code and next step, for its tip. */
export function targetTip(t: EnvironmentTarget): string {
  return [`ProviderConfig ${t.providerConfig}.`, t.reason ? `${t.reason}.` : '', t.code ? `Code ${t.code}.` : '', t.next ? `Next: ${t.next}.` : ''].filter(Boolean).join(' ');
}

/** providerConfigName is the ProviderConfig's own name, the last segment of <apiVersion>/<kind>/<name>. */
export function providerConfigName(ref: string): string {
  return ref.slice(ref.lastIndexOf('/') + 1);
}
