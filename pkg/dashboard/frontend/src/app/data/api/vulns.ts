// The advisory page (#600, M10c) on fleet-affected (515-S15): every revision an advisory reaches, read from the signed
// SBOMs, scans and VEX statements attached to its images, where it runs, its owner and its consumers; and the
// vulnerability gates the Stages declare, read from the delivery ladders. Nothing is seeded: a revision with no SBOM is
// an Unknown row, never safe, and a read that fails leaves the page unknown.
import { api } from '../../../lib/api.ts';
import type { ProductAffected, AffectedItem, DeliveryEnvironments } from '../../../lib/api.ts';
import { cached, soft } from '../core.ts';
import { readEnvironments } from './fleet.ts';
import { plural } from '../../kit/kit.ts';

// A scan age as a gate or the installation names it (a Go duration such as 168h or 72h30m), read in hours: 168 hours.
// Anything else stays as written.
// Why an advisory's status is unknown, in words: the API's reason identifier read as a phrase (noSbom is "no SBOM"); a
// reason this list does not know keeps its identifier, so a new one is never hidden
const REASON_WORDS: Record<string, string> = { noSbom: 'no SBOM', notScanned: 'not scanned', scanTooOld: 'scan too old', evidenceUnsigned: 'evidence unsigned', evidenceUnreadable: 'evidence unreadable', sbomTooLarge: 'SBOM too large', versionUnreadable: 'version unreadable', indexIncomplete: 'index incomplete' };
export const reasonWords = (r?: string | null) => (r ? REASON_WORDS[r] ?? r : 'no evidence');
export function ageWords(d: string): string {
  // a Go duration (1h0m0s, 90m, 1h30m15.5s, 45s) in words, its largest two parts (round 3 W09: never a raw 1h0m0s)
  const m = d.match(/^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+(?:\.\d+)?)s)?$/);
  if (!m || (!m[1] && !m[2] && !m[3])) return d;
  const h = +(m[1] ?? 0), mi = +(m[2] ?? 0), sec = Math.round(+(m[3] ?? 0));
  const parts = [h ? plural(h, 'hour') : '', mi ? plural(mi, 'minute') : '', !h && sec ? plural(sec, 'second') : ''].filter(Boolean);
  return parts.join(' ') || 'under a second';
}
// A vulnerability gate's rule in plain words, with what an unknown does; '' when the rule names no threshold and age.
export function vulnRuleWords(rule: string): string {
  const v = rule.match(/at or above (\S+) in a signed scan no older than (\S+)/);
  return v ? `No confirmed ${v[1]} vulnerability unless a VEX statement or an exception covers it; no SBOM or a scan older than ${ageWords(v[2])} reads Unknown and waits for a person.` : '';
}
// How old a scan was at the snapshot's time, in hours ("30 hours old"); '' when either time is unknown or the scan is newer.
export function scanAge(last: string, asOf: string): string {
  const h = Math.floor((Date.parse(asOf) - Date.parse(last)) / 36e5);
  return Number.isFinite(h) && h >= 0 ? `${plural(h, 'hour')} old` : '';
}

export type { AffectedItem };
// One vulnerability gate on a ladder step: the environment it guards, its threshold and scan age, as the Stages declare it.
export type VGate = { into: string; min: string; age: string; rule: string };
export type Verdict = { v: 'pass' | 'blocked' | 'unknown'; code: string; why: string };

// Every revision that carries the advisory (affected, under investigation or cleared by VEX), then the first 50 Unknown
// ones: a fleet with no SBOMs answers hundreds of Unknown rows, which must never push a carrier off the page. The table
// says how many Unknown revisions the read did not list.
export const readAffected = (id: string): Promise<ProductAffected | null> => soft(cached(`vuln:${id}`, () => Promise.all([
  api.fleetAffected(id, 500, ['affected', 'underInvestigation', 'notAffected']), api.fleetAffected(id, 50, ['unknown']),
]).then(([a, u]) => ({ ...a, items: [...(a.items ?? []), ...(u.items ?? [])], total: a.total + u.total }))));
export const readVGates = (): Promise<VGate[] | null> => soft(readEnvironments({}).then(vGatesOf));

// vGatesOf: each ladder step whose Stages declare gates.vulnerabilities, once per environment, from the rule the server
// writes ("No open vulnerability at or above <min> in a signed scan no older than <age>").
export function vGatesOf(env: DeliveryEnvironments): VGate[] {
  const out: VGate[] = [];
  for (const l of env.ladders ?? []) for (const s of l.segments ?? []) for (const g of s.gates ?? []) {
    if ((g.type as string) !== 'vuln' || out.some((x) => x.into === s.to)) continue;
    out.push({ into: s.to, min: g.rule.match(/at or above (\w+)/)?.[1] ?? 'unknown', age: g.rule.match(/no older than (\S+)/)?.[1] ?? '168h', rule: g.rule });
  }
  return out;
}

const SEV = ['critical', 'high', 'medium', 'low'];
// atLeast: a finding of unknown severity meets every threshold, as the promotion gate reads it
const atLeast = (s: string | undefined, min: string) => !s || s === 'unknown' || SEV.indexOf(s) <= SEV.indexOf(min);
// gateVerdict: what the Stage's vulnerability gate says about one revision for this advisory, with the refusal code
// an agent gets (VulnerabilityBlocksPromotion, ScanTooOld, EvidenceUnsigned, VulnerabilityUnknown)
export function gateVerdict(it: AffectedItem, g: VGate): Verdict {
  if (it.status === 'affected' && it.coveredBy !== 'exception' && atLeast(it.severity, g.min))
    return { v: 'blocked', code: 'VulnerabilityBlocksPromotion', why: `${pkgOf(it)} carries it (${it.severity ?? 'unknown severity'}); no VEX statement or exception covers it` };
  if (it.status === 'unknown') {
    const code = it.reason === 'scanTooOld' ? 'ScanTooOld' : it.reason === 'evidenceUnsigned' ? 'EvidenceUnsigned' : 'VulnerabilityUnknown';
    return { v: 'unknown', code, why: it.reason === 'noSbom' ? 'no SBOM, so Pacto cannot tell what it carries; waits for a person' : `${it.reason ?? 'unknown'}; waits for a person` };
  }
  return { v: 'pass', code: '', why: it.status === 'notAffected' ? 'a VEX statement says the vulnerable code does not run' : it.coveredBy === 'exception' ? 'covered by an exception' : `below ${g.min}` };
}

export const pkgOf = (it: AffectedItem) => (it.packages ?? []).map((p) => `${p.name}${p.version ? ' ' + p.version : ''}`).join(', ');
export const revOf = (it: AffectedItem) => it.revision.version || it.revision.key.split('@').pop() || '';
export const isProd = (env?: string) => /prod/i.test(env ?? '');
// whereOf: where a revision runs, by environment, else by the namespace in the target key (cluster/namespace/kind/name);
// a revision no target runs is published, not deployed
export function whereOf(it: AffectedItem): string {
  const R = it.runsIn ?? [];
  if (!R.length) return '';
  const at = [...new Set(R.map((r) => r.environment || r.target.split('/')[1] || r.target))];
  return `${plural(it.runsInTotal || R.length, 'target')}: ${at.slice(0, 3).join(', ')}${at.length > 3 ? ` and ${at.length - 3} more` : ''}`;
}
// found: some revision carries the advisory (affected, under investigation or cleared by VEX); unknown rows alone say nothing
export const found = (a: ProductAffected) => a.summary.affected + a.summary.underInvestigation + a.summary.notAffected > 0;
const open = (it: AffectedItem) => it.status === 'affected' || it.status === 'underInvestigation';
// perService: the first row of each service in the server's order (running first, then newest), so a service is one box
export const perService = (L: AffectedItem[]) => L.filter((it, i) => L.findIndex((x) => x.serviceKey === it.serviceKey) === i);

// prod is null when no target of an affected revision names its environment: production is then unknown, never 0
export type Counts = { aff: number; run: number; prod: number | null; none: number; vex: number; unk: number; owners: string[] };
export function vCount(a: ProductAffected): Counts {
  const L = perService((a.items ?? []).filter((it) => it.status !== 'notFound'));
  const A = L.filter(open);
  const known = A.some((it) => (it.runsIn ?? []).some((r) => r.environment));
  return { aff: A.length, run: A.filter((it) => (it.runsIn ?? []).length).length, prod: known ? A.filter((it) => (it.runsIn ?? []).some((r) => isProd(r.environment))).length : null, none: A.filter((it) => !(it.runsIn ?? []).length).length,
    vex: L.filter((it) => it.status === 'notAffected').length, unk: a.summary.unknown, owners: [...new Set(A.map((it) => it.owner).filter((o): o is string => !!o))] };
}
// vLine: the summary line over the answer
export function vLine(a: ProductAffected): string {
  const c = vCount(a);
  return `${plural(c.aff, 'service')} affected, ${c.prod == null ? `${c.run} running` : `${c.prod} in production`}${c.vex ? `; ${c.vex} not affected (VEX)` : ''}${c.unk ? `; ${plural(c.unk, 'revision')} Unknown (no SBOM or no fresh scan)` : ''}`;
}
