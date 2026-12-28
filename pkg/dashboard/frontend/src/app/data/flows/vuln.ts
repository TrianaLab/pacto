// R7-02 (RC12, RC06): one advisory's facts, computed once from the fleet-affected answer. Every figure the advisory page
// says (Affected, not affected by VEX, Unknown, consumers, owners) is a {rows, total} the page reads, so a heading never
// counts a VEX "not affected" service as affected, and every Unknown figure is the answer's one count of revisions with no
// SBOM or no fresh scan (summary.unknown), never the 3 a group shows or the rows of one page. A revision's state word,
// tone and group are read here (vState), never inferred in the view.
import type { Fact } from '../fact.svelte.ts';
import { perService, reasonWords, whereOf, revOf, vexOf, type AffectedItem } from '../api/vulns.ts';
import type { ProductAffected, AffectedGate } from '../../../lib/api.ts';
import { sameOwner, uniqueOwners } from '../../../lib/team.ts';

export type Rows<T> = { rows: T[]; total: number };
const rows = <T>(r: T[], total = r.length): Rows<T> => ({ rows: r, total });
export type Consumer = { name: string; owner: string; via: string; _muted?: boolean };

// vState: one revision's state as every part of the page says it
export type VState = { unknown: boolean; vex: boolean; open: boolean; word: string; sw: string; tone: string; group: string; ring: 'unknown' | 'notAffected' | 'affected'; where: 'none' | 'production' | 'running' };
export function vState(it: AffectedItem): VState {
  const R = it.runsIn ?? [], prod = !!it.production;
  const { unknown, vex, open, investigating } = vexOf(it);
  const tone = unknown ? 'unknown' : vex ? 'none' : prod ? 'err' : 'warn';
  const word = unknown ? `Unknown (${reasonWords(it.reason)})` : vex ? 'not affected (VEX)' : investigating ? 'under investigation' : 'affected';
  const group = vex ? 'Not affected (VEX)' : unknown ? `Unknown: ${reasonWords(it.reason)}` : !R.length ? 'Published, not deployed' : prod ? 'In production' : 'Running';
  return { unknown, vex, open, word, sw: vex ? 'ok' : unknown ? 'unknown' : tone, tone, group, ring: unknown ? 'unknown' : vex ? 'notAffected' : 'affected', where: !R.length ? 'none' : prod ? 'production' : 'running' };
}

// the groups the revisions list: Runs in production, Runs in <environment>, Not running, Not affected (VEX), then Unknown
// by why; an Unknown group shows its first 3 and says when it holds more (no client count: the totals are the served facts)
// exceptable: the revisions an exception may cover: affected, neither VEX not affected nor still under investigation
export const exceptable = (items: readonly AffectedItem[]) => items.filter((it) => !vexOf(it).vex && !vexOf(it).investigating);
export type VGroup = { label: string; items: AffectedItem[]; said: string };
function groupsOf(S: AffectedItem[], unk: AffectedItem[]): VGroup[] {
  const m = new Map<string, { items: AffectedItem[]; more: boolean }>();
  const put = (k: string, it: AffectedItem, cap = Infinity) => { const g = m.get(k) ?? { items: [], more: false }; if (g.items.length < cap) g.items.push(it); else g.more = true; m.set(k, g); };
  for (const it of S) { const R = it.runsIn ?? []; put(vexOf(it).vex ? 'Not affected (VEX)' : !R.length ? 'Not running' : it.production ? 'Runs in production' : `Runs in ${R[0].environment || R[0].target.split('/')[1] || R[0].target}`, it); }
  for (const it of perService(unk)) put(`Unknown: ${reasonWords(it.reason)}`, it, 3);
  const rank = (k: string) => (k === 'Runs in production' ? 0 : k.startsWith('Runs in ') ? 1 : k === 'Not running' ? 2 : k.startsWith('Not affected') ? 3 : 4);
  return [...m].sort((a, b) => rank(a[0]) - rank(b[0])).map(([label, g]) => ({ label, items: g.items, said: g.more ? 'the first three shown' : '' }));
}

export type VulnFacts = {
  // every listed revision (notFound dropped), and the ones Pacto read a verdict for
  all: Rows<AffectedItem>; hits: AffectedItem[];
  // one box per service: affected or under investigation, VEX not affected, and the Unknown revisions (total: the answer's)
  services: Rows<AffectedItem>; affected: Rows<AffectedItem>; vex: Rows<AffectedItem>; unknown: Rows<AffectedItem>;
  consumers: Rows<Consumer>; owners: Rows<string>; groups: VGroup[];
  // the revisions past this page the answer counts
  more: number;
  // one box per service that runs somewhere (the gate strip judges these)
  running: AffectedItem[];
};
export function vulnFacts(adv: ProductAffected | null): VulnFacts {
  const L = (adv?.items ?? []).filter((it) => vexOf(it).found);
  const hits = L.filter((it) => !vexOf(it).unknown), unk = L.filter((it) => vexOf(it).unknown);
  const S = perService(hits), A = S.filter((it) => vState(it).open), V = S.filter((it) => vexOf(it).vex);
  // the consumers are the server's (summary.dependents, counted by summary.consumers: fact cve.consumers), never re-derived
  // from one page of revisions
  const deps: Consumer[] = (adv?.summary.dependents ?? []).map((x) => ({ name: x.service.slice(x.service.lastIndexOf('/') + 1), owner: x.owner ?? '', via: x.via ?? '' }));
  const owners = uniqueOwners(A.map((it) => it.owner).filter((o): o is string => !!o));
  return { all: rows(L), hits, services: rows(S), affected: rows(A), vex: rows(V), unknown: rows(unk, Math.max(adv?.summary.unknown ?? 0, unk.length)), consumers: rows(deps, Math.max(adv?.summary.consumers ?? 0, deps.length)), owners: rows(owners), groups: groupsOf(S, unk), running: perService(L.filter((it) => !!it.runsIn?.length)), more: Math.max(0, (adv?.total ?? 0) - L.length) };
}

// what one owner is told: their affected revisions and where each runs
export const ownerRevisions = (f: VulnFacts, owner: string) => f.affected.rows.filter((it) => sameOwner(it.owner, owner)).map((it) => `${it.service} ${revOf(it)} (${whereOf(it) || 'published, not deployed'})`).join(', ');
// the heading of the revisions list, in the answer's own counts
export function vulnHeading(f: VulnFacts): string {
  const s = (n: number, w: string) => `${n} ${w}${n === 1 ? '' : 's'}`;
  return [`${s(f.affected.total, 'service')} affected`, ...(f.vex.total ? [`${f.vex.total} not affected (VEX)`] : []), ...(f.unknown.total ? [`${s(f.unknown.total, 'revision')} Unknown`] : [])].join(' · ');
}

// the counts bar under the figure: each known segment's count (n) and drawn width (w: Unknown at most 3 wide), over max
// a count Pacto cannot tell or is still reading has no segment (the bar draws only what it knows; the line words the rest)
export type Seg = { n: number; w: number; cls: string; t: string };
// c: the advisory's served counts (pkg/facts cve.*); the widths only lay them out
export function vulnBar(c: Record<'prod' | 'elsewhere' | 'none' | 'vex' | 'unk', Fact> | null): { segs: Seg[]; max: number } {
  if (!c) return { segs: [], max: 1 };
  const parts: [Fact, string, string, number][] = [[c.prod, 'vl-prod', 'in production', Infinity], [c.elsewhere, 'vl-stg', c.prod.state !== 'known' && c.prod.state !== 'loading' ? 'running, environment unknown' : 'running elsewhere', Infinity], [c.none, 'vl-none', 'not running', Infinity], [c.vex, 'vl-vex', 'not affected (VEX)', Infinity], [c.unk, 'vl-unk', 'Unknown', 3]];
  const segs = parts.flatMap(([f, cls, t, cap]) => (f.state === 'known' ? [f] : []).map((k): Seg => ({ n: k.total, w: Math.min(k.total, cap), cls, t })));
  // the bar's scale: its segments' widths end to end (a layout value, never a figure)
  let w = 0; for (const x of segs) w += x.w;
  return { segs, max: Math.max(1, w) };
}

// R15-fields: the gate strip renders the served verdicts (pkg/delivery VulnerabilityVerdict, the promotion gate's own
// rule) of the running revisions; it shows the environment of the first gate the server marks production, else the first
export type GateRow = { it: AffectedItem; g: AffectedGate };
export function gateStrip(running: readonly AffectedItem[]): { env: AffectedGate | null; rows: GateRow[] } {
  const all = running.flatMap((it) => it.gates ?? []);
  const env = all.find((g) => g.production) ?? all[0] ?? null;
  const rows = running.slice(0, 8).flatMap((it) => (it.gates ?? []).filter((g) => g.environment === env?.environment).map((g) => ({ it, g })));
  return { env, rows };
}

// the records in force on one advisory's revisions, with their count: one exception per service (it covers every
// revision of the service the advisory lists, named in revs), and each VEX statement on a revision
export function exceptionsInForce(items: readonly AffectedItem[]): Rows<AffectedItem & { revs: string[] }> {
  return rows(perService(items.filter((it) => it.exception)).map((it) => ({ ...it, revs: items.filter((x) => x.serviceKey === it.serviceKey && x.exception).map(revOf) })));
}
export const vexInForce = (items: readonly AffectedItem[]): Rows<AffectedItem> => rows(items.filter((it) => it.vex));
