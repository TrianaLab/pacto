import { formatCount } from '../../../lib/format.ts';
// The advisory page (#600, M10c) on fleet-affected (515-S15): every revision an advisory reaches, read from the signed
// SBOMs, scans and VEX statements attached to its images, where it runs, its owner and its consumers; and the
// vulnerability gates the Stages declare, read from the delivery ladders. Nothing is seeded: a revision with no SBOM is
// an Unknown row, never safe, and a read that fails leaves the page unknown.
import { api } from '../../../lib/api.ts';
import type { ProductAffected, AffectedItem, DeliveryEnvironments } from '../../../lib/api.ts';
import { cached, soft } from '../core.ts';
import { is, wordOf } from '../states.ts';
import { readEnvironments } from './fleet.ts';
import { plural, durText, durSecs } from '../../kit/kit.ts';
import { fact, factSaid, type Fact } from '../fact.svelte.ts';

// Why an advisory's status is unknown, in words: the API's reason identifier read as a phrase (noSbom is "no SBOM"); a
// reason this list does not know keeps its identifier, so a new one is never hidden
export const reasonWords = (r?: string | null) => wordOf('vuln.reason', r, r ?? '');
// R7-35 (RC34): through the one duration formatter (durText), so a scan age reads in the units the server's rule reads
// ("7 days", never "168 hours" beside it)
export const ageWords = (d: string): string => (durSecs(d) === 0 ? 'under a second' : durText(d));
// A vulnerability gate's threshold in plain words, with what an unknown does, from the fields the server serves (RC10,
// pkg/facts GateThreshold): a severity or scan age the Stage leaves out is the installation's, said as such
export type VThreshold = { severity?: string; maxScanAge?: string };
export const sevWords = (th?: VThreshold) => th?.severity || "the installation's severity";
export const scanAgeWords = (th?: VThreshold) => (th?.maxScanAge ? ageWords(th.maxScanAge) : "the installation's scan age");
export const vulnWords = (th?: VThreshold): string =>
  `No confirmed vulnerability at or above ${sevWords(th)} unless a VEX statement or an exception covers it; no SBOM or a scan older than ${scanAgeWords(th)} reads Unknown and waits for a person.`;
// How old a scan was at the snapshot's time, in whole hours through durText ("1 day 6 hours old"); '' when either time is unknown or the scan is newer.
export function scanAge(last: string, asOf: string): string {
  const h = Math.floor((Date.parse(asOf) - Date.parse(last)) / 36e5);
  return Number.isFinite(h) && h >= 0 ? `${h ? durText(h * 3600) : 'under an hour'} old` : '';
}

export type { AffectedItem };
// One vulnerability gate on a ladder step: the environment it guards and its threshold (severity and scan age), as the
// Stages declare it; a field they leave out is the installation's, unknown here.
export type VGate = { into: string; th: VThreshold; rule: string };

// Every revision that carries the advisory (affected, under investigation or cleared by VEX), then the first 50 Unknown
// ones: a fleet with no SBOMs answers hundreds of Unknown rows, which must never push a carrier off the page. The table
// says how many Unknown revisions the read did not list.
export const readAffected = (id: string): Promise<ProductAffected | null> => soft(cached(`vuln:${id}`, () => Promise.all([
  api.fleetAffected(id, 500, ['affected', 'underInvestigation', 'notAffected']), api.fleetAffected(id, 50, ['unknown']),
]).then(([a, u]) => ({ ...a, items: [...(a.items ?? []), ...(u.items ?? [])], total: a.total + u.total }))));
export const readVGates = (): Promise<VGate[] | null> => soft(readEnvironments({}).then(vGatesOf));

// vGatesOf: each ladder step whose Stages declare gates.vulnerabilities, once per environment, with the threshold the
// server serves as fields (RC10, never read out of its rule)
export function vGatesOf(env: DeliveryEnvironments): VGate[] {
  const out: VGate[] = [];
  for (const l of env.ladders ?? []) for (const s of l.segments ?? []) for (const g of s.gates ?? []) {
    if ((g.type as string) !== 'vuln' || out.some((x) => x.into === s.to)) continue;
    out.push({ into: s.to, th: { severity: g.threshold?.severity, maxScanAge: g.threshold?.maxScanAge }, rule: g.rule });
  }
  return out;
}

// vexOf: one revision's state for the advisory, read once from its status word (every surface of an advisory reads it here)
const vex = (it: AffectedItem, flag: string) => is('affected.status', it.status, flag);
export const vexOf = (it: AffectedItem) => ({ found: !vex(it, 'notfound'), unknown: vex(it, 'unknown'), vex: vex(it, 'vex'), investigating: vex(it, 'investigating'), open: vex(it, 'open'), affected: vex(it, 'affected') });
// gateInto: the gate an advisory page judges at, the one into production, else the first a Stage declares
export const gateInto = (gates: readonly VGate[] | null) => (gates ?? []).find((g) => isProd(g.into)) ?? (gates ?? [])[0];
// readGateJudged: the running revisions that carry the advisory, each judged by the server at the gate's severity floor
// (pkg/vuln GateFor: the promotion gate's own judgement, its refusal code and why); no page judges the gate itself
export const readGateJudged = (id: string, g: VGate | undefined): Promise<ProductAffected | null> => (g ? soft(cached(`vulngate:${id}:${g.th.severity ?? ''}`, () =>
  api.fleetAffected(id, 50, ['affected', 'underInvestigation', 'unknown', 'notAffected'], { running: true, gate: true, minSeverity: g.th.severity as 'critical' | 'high' | 'medium' | 'low' | undefined }))) : Promise.resolve(null));

// gateRows: the gate strip, one box per service, each verdict the server's (AffectedItem.gate): its result, its refusal
// code and why; a revision the server has not judged reads unknown, never a pass
export const gateRows = (judged: ProductAffected | null) => perService(judged?.items ?? []).slice(0, 8)
  .map((it) => ({ it, v: it.gate?.result ?? 'unknown', code: it.gate?.code ?? '', why: it.gate?.message ?? 'Pacto has not judged it yet' }));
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
const open = (it: AffectedItem) => vexOf(it).open;
// perService: the first row of each service in the server's order (running first, then newest), so a service is one box
export const perService = (L: AffectedItem[]) => L.filter((it, i) => L.findIndex((x) => x.serviceKey === it.serviceKey) === i);

// vFacts (convergence round 2, item 17): an advisory's counts, every one served (pkg/facts cve.*: the services it affects,
// running, in production, not running, cleared by VEX, the owners to notify and the revisions Pacto cannot judge); cve.production
// is unknown when no target of an affected revision names its environment, never 0
export type VFacts = Record<'aff' | 'run' | 'prod' | 'elsewhere' | 'none' | 'vex' | 'unk' | 'owners', Fact>;
export const vFacts = (id: string): VFacts => {
  const o = { object: id };
  return { aff: fact('cve.affected', o), run: fact('cve.running', o), prod: fact('cve.production', o), elsewhere: fact('cve.runningElsewhere', o), none: fact('cve.idle', o), vex: fact('cve.vex', o), unk: fact('cve.unknown', o), owners: fact('cve.owners', o) };
};
// a served total in words beside its own unit word ('…' while read, 'unknown' when Pacto cannot tell)
// R12-38: through the one number formatter ('10,171', never '10171' beside '9,387')
export const nOf = (f: Fact): string => (f.state === 'loading' ? '…' : f.state !== 'known' ? 'unknown' : formatCount(f.total));
// vLine: the summary line over the served counts, in words
export function vLine(c: VFacts): string {
  // a clause is left out only when its count is known to be none: unknown and loading are said as such
  const none = (f: Fact) => f.state === 'known' && !f.total;
  return `${factSaid(c.aff)} affected, ${c.prod.state === 'known' || c.prod.state === 'loading' ? `${nOf(c.prod)} in production` : `${nOf(c.run)} running`}${none(c.vex) ? '' : `; ${nOf(c.vex)} not affected (VEX)`}${none(c.unk) ? '' : `; ${factSaid(c.unk)} Unknown (no SBOM or no fresh scan)`}`;
}
