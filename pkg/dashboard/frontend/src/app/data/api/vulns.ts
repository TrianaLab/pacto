// The advisory page (#600, M10c) on fleet-affected (515-S15): every revision an advisory reaches, read from the signed
// SBOMs, scans and VEX statements attached to its images, where it runs, its owner and its consumers; and the
// vulnerability gates the Stages declare, read from the delivery ladders. Nothing is seeded: a revision with no SBOM is
// an Unknown row, never safe, and a read that fails leaves the page unknown.
import { api } from '../../../lib/api.ts';
import type { ProductAffected, AffectedItem, DeliveryEnvironments } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { plural } from '../../kit/kit.ts';

export type { AffectedItem };
// One vulnerability gate on a ladder step: the environment it guards, its threshold and scan age, as the Stages declare it.
export type VGate = { into: string; min: string; age: string; rule: string };
export type Verdict = { v: 'pass' | 'blocked' | 'unknown'; code: string; why: string };

const soft = <T>(p: Promise<T>): Promise<T | null> => p.catch(() => null);
// ponytail: one page of 200 revisions answers the page; the table says how many the advisory reaches past it
export const readAffected = (id: string): Promise<ProductAffected | null> => cached(`vuln:${id}`, () => soft(api.fleetAffected(id)));
export const readVGates = (): Promise<VGate[] | null> => cached('vuln:gates', () => soft(api.deliveryEnvironments({}).then(vGatesOf)));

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
  return { v: 'pass', code: '', why: it.status === 'notAffected' ? 'a VEX statement says the vulnerable code does not run' : it.coveredBy === 'exception' ? 'an approved exception covers it' : `below ${g.min}` };
}

export const pkgOf = (it: AffectedItem) => (it.packages ?? []).map((p) => `${p.name}${p.version ? ' ' + p.version : ''}`).join(', ');
export const revOf = (it: AffectedItem) => it.revision.version || it.revision.key.split('@').pop() || '';
export const isProd = (env?: string) => /prod/i.test(env ?? '');
// whereOf: where a revision runs, by environment; a revision no target runs is published, not deployed
export const whereOf = (it: AffectedItem) => (it.runsIn ?? []).length ? [...new Set((it.runsIn ?? []).map((r) => r.environment || r.cluster || r.target))].join(', ') : '';
// found: some revision carries the advisory (affected, under investigation or cleared by VEX); unknown rows alone say nothing
export const found = (a: ProductAffected) => a.summary.affected + a.summary.underInvestigation + a.summary.notAffected > 0;
const open = (it: AffectedItem) => it.status === 'affected' || it.status === 'underInvestigation';
// perService: the first row of each service in the server's order (running first, then newest), so a service is one box
export const perService = (L: AffectedItem[]) => L.filter((it, i) => L.findIndex((x) => x.serviceKey === it.serviceKey) === i);

export type Counts = { aff: number; prod: number; none: number; vex: number; unk: number; owners: string[] };
export function vCount(a: ProductAffected): Counts {
  const L = perService((a.items ?? []).filter((it) => it.status !== 'notFound'));
  const A = L.filter(open);
  return { aff: A.length, prod: A.filter((it) => (it.runsIn ?? []).some((r) => isProd(r.environment))).length, none: A.filter((it) => !(it.runsIn ?? []).length).length,
    vex: L.filter((it) => it.status === 'notAffected').length, unk: a.summary.unknown, owners: [...new Set(A.map((it) => it.owner).filter((o): o is string => !!o))] };
}
// vLine: the mockup's summary line over the answer
export function vLine(a: ProductAffected): string {
  const c = vCount(a);
  return `${plural(c.aff, 'service')} affected, ${c.prod} in production${c.vex ? `; ${c.vex} not affected (VEX)` : ''}${c.unk ? `; ${plural(c.unk, 'revision')} Unknown (no SBOM or no fresh scan)` : ''}`;
}
