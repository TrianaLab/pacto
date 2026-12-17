// The verdict source (#600 M16 phase 1): one evaluation of findings and release checks for a service, a Stage or a
// decision. Every page that names a finding or a check reads it from here, so a finding has one name and one result
// everywhere (Home, the service, the Why? drawer, the Stage) and a decision's checklist is the confirm step's checklist.
// Pure: the data layer hands it what it read.
import type { ProductAttentionList } from '../../lib/api.ts';
import { DIM, FAMILY, itemPk, svcOf } from './api/findings.ts';
import { GATE_ID, gateName } from '../kit/vocab.ts';

type AttItem = NonNullable<ProductAttentionList['items']>[number];

// The three results a person reads: OK, Problem or Can't tell. Unknown is never positive and never a problem.
export type Tri = 'OK' | 'Problem' | "Can't tell";
// A mark's word (ok, warn, err, unknown) in the same three results, so a tile that draws ▲ or ✕ says Problem like the
// list beside it (cold test 5 C6), never "warnings" or "no".
export const SEV_WORD: Record<'ok' | 'warn' | 'err' | 'unknown', Tri> = { ok: 'OK', warn: 'Problem', err: 'Problem', unknown: "Can't tell" };
export const TRI_TONE: Record<Tri, 'ok' | 'err' | 'unknown'> = { OK: 'ok', Problem: 'err', "Can't tell": 'unknown' };

// A release check's result: only a pass is OK and a failing check is always a Problem, never Can't tell.
export const checkTri = (result: string | undefined): Tri => (result === 'Pass' ? 'OK' : result === 'Fail' ? 'Problem' : "Can't tell");
// A step's check state as the platform map reads it (clear, holding, unknown).
export const stateTri = (state: string | undefined): Tri => (state === 'clear' ? 'OK' : state === 'holding' ? 'Problem' : "Can't tell");
// A finding's result: info is no problem; a finding that only says Pacto cannot confirm something (stale or unknown
// evidence) is Can't tell; every other error or warning is a Problem.
export const findingTri = (it: Pick<AttItem, 'severity' | 'category'>): Tri =>
  it.severity === 'info' ? 'OK' : FAMILY[it.category] === 'evidence' ? "Can't tell" : 'Problem';

// The mark a finding draws on every page (err, warn or unknown): a Can't tell finding is unknown whatever its severity,
// so Home, the service, the team, the Why? drawer and the Stage never disagree about it.
export const sevOf = (it: Pick<AttItem, 'severity' | 'category'>): 'err' | 'warn' | 'unknown' =>
  findingTri(it) !== 'Problem' ? 'unknown' : it.severity === 'error' ? 'err' : 'warn';

// A change the promoter will not move on: the service, the version, where it waits and the dimension that keeps it there.
// why and href: the failing check in words ('Readiness 50 of 80: Problem') and the Stage it waits at, when the read names them
export type Waits = { svc: string; ver: string; env: string; dim: string; why?: string; href?: string };
export const keepsText = (w?: Waits | null) => (w ? `Keeps ${w.svc}${w.ver ? ' ' + w.ver : ''} waiting at ${w.env}` : 'Not keeping a release waiting');

export type Finding = {
  pk: string; svc: string; dim: string;
  // the dimension's name, the same on every page (Readiness, Dependencies in range)
  name: string; tri: Tri; text: string;
  // who is asked to fix it: the finding's owner, else the service's owner; '' only when the service declares none
  owner: string;
  // the release it keeps waiting, or null
  waits: Waits | null;
};
const dimOf = (it: Pick<AttItem, 'category'>) => (DIM[it.category] ?? [it.category, it.category]);

// findingOf names one attention item the one way every page names it.
export function findingOf(it: AttItem, o: { ownerOf?: (svc: string) => string; waits?: Waits[] } = {}): Finding {
  const svc = svcOf(it) ?? '';
  const [dim, name] = dimOf(it);
  return {
    pk: itemPk(it), svc, dim, name, tri: findingTri(it), text: it.summary || it.label || name,
    owner: it.owner || it.entity?.owner || o.ownerOf?.(svc) || '',
    waits: o.waits?.find((w) => w.svc === svc && w.dim === dim) ?? null,
  };
}

// One release check as a checklist row: the gate, its result and the threshold that applies at this exact Stage.
export type GateVerdict = { gate: string; result: string; message?: string; cause?: string; citation?: { score?: number; minScore?: number } };
// wait: a person's approval the change waits for, neither a pass nor a problem (drawn ⧗)
// why: the check's own reason, what the confirm step's accept line says (acceptLine)
export type Check = { gate: string; label: string; tri: Tri; text: string; wait?: boolean; why?: string };
const GATE_DIMS: Record<string, string> = { 'pacto.readiness': 'readiness', 'pacto.runtime': 'runtime', 'pacto.contract': 'contract', 'pacto.health': 'health' };
export const gateDim = (gate: string) => GATE_DIMS[gate] ?? '';
// a gate's id in words: pacto.provisionTarget is the "provision target" gate
export const gateWords = (g: string) => g.replace(/^pacto\./, '').replace(/^errorbudget$/, 'error budget').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase();
// a promoter's question in words: a digest reads as the version (ver) and a gate id as its name, so
// 'pacto.errorbudget: 12% left' reads 'Error budget: 12% left'
export const questionWords = (q: string, ver = '') => q.replace(/sha256:[0-9a-f]{6,}/g, ver || 'this artifact')
  .replace(new RegExp(GATE_ID, 'g'), (_, g: string, at: number) => { const w = gateWords(g); return at === 0 || /[.?!]\s*$/.test(q.slice(0, at)) ? w[0].toUpperCase() + w.slice(1) : w; });
const gateLabel = (g: string) => { const w = gateWords(g); return w[0].toUpperCase() + w.slice(1); };
// a check Pacto cannot tell holds the change until a person accepts it: every Can't tell says where (cold test 6 C1,
// cold test 8 C2: in the Approve dialog, never a step of its own)
const HOLDS = '. You accept it in the Approve dialog';
// the check's own words: a readiness check reads its score against this Stage's minimum ("Readiness 50 of 80")
export function checkOf(v: GateVerdict, q = '', prose = (m: string) => m, label = gateLabel(v.gate)): Check {
  const tri = checkTri(v.result);
  const c = v.citation;
  // the score against the minimum reads "Readiness 100 of 90", never the gate's name ("Readiness minimum") before it
  const head = v.gate === 'pacto.readiness' && c?.score != null && c.minScore != null ? `Readiness ${c.score} of ${c.minScore}` : label;
  const why = v.message && v.message !== q ? prose(v.message) : tri === "Can't tell" ? (v.message ? prose(v.message) : 'the check gave no reason') : '';
  return { gate: v.gate, label, tri, text: `${head}: ${tri}${why ? ', ' + why : ''}${v.cause ? ` (cause: ${v.cause})` : ''}${tri === "Can't tell" ? HOLDS : ''}`, ...(v.message ? { why: prose(v.message) } : {}) };
}
// cold test 8 C2: the line a person ticks to accept a gate Pacto cannot tell or that fails, which never reads as if the
// threshold were known to hold: "Unknown: Pacto can't tell whether at least 25% of the error budget remains. Tick to accept the risk."
export function acceptLine(c: Check): string {
  const why = c.why?.replace(/\.$/, '');
  const said = c.tri === 'Problem' ? `Problem: ${why ?? 'the check failed'}` : why ? `Unknown: Pacto can't tell whether ${why}` : "Unknown: Pacto can't tell, and the check gave no reason";
  return `${said}. Tick to accept the risk.`;
}
// The checklist of a decision: the decision page and its confirm step both draw exactly this list.
export const checklistOf = (vs: GateVerdict[] | null | undefined, q = '', prose?: (m: string) => string): Check[] => (vs ?? []).map((v) => checkOf(v, q, prose));

// The verdict of one service, Stage or decision: its findings by dimension and its release checks, with one result.
export type Dimension = { dim: string; name: string; tri: Tri; findings: Finding[] };
export type Verdict = { kind: 'service' | 'stage' | 'decision'; name: string; tri: Tri; dims: Dimension[]; checks: Check[]; sentence: string };
const worst = (ts: Tri[]): Tri => (ts.includes('Problem') ? 'Problem' : ts.includes("Can't tell") ? "Can't tell" : 'OK');
export function verdict(s: { kind: Verdict['kind']; name: string; items?: AttItem[]; checks?: GateVerdict[]; q?: string; ownerOf?: (svc: string) => string; waits?: Waits[] }): Verdict {
  const fs = (s.items ?? []).filter((it) => it.severity !== 'info').map((it) => findingOf(it, s));
  const byDim = new Map<string, Dimension>();
  for (const f of fs) {
    const d = byDim.get(f.dim) ?? { dim: f.dim, name: f.name, tri: 'OK' as Tri, findings: [] };
    d.findings.push(f); d.tri = worst([d.tri, f.tri]); byDim.set(f.dim, d);
  }
  const checks = checklistOf(s.checks, s.q);
  // a failing check names its dimension Problem even when no finding is listed for it
  for (const c of checks) {
    const dim = gateDim(c.gate); if (!dim) continue;
    const d = byDim.get(dim) ?? { dim, name: (Object.values(DIM).find(([x]) => x === dim) ?? [dim, c.label])[1], tri: 'OK' as Tri, findings: [] };
    d.tri = worst([d.tri, c.tri]); byDim.set(dim, d);
  }
  const dims = [...byDim.values()];
  const tri = worst([...dims.map((d) => d.tri), ...checks.map((c) => c.tri)]);
  const probs = [...dims.filter((d) => d.tri === 'Problem').map((d) => d.name), ...checks.filter((c) => c.tri === 'Problem' && !gateDim(c.gate)).map((c) => c.label)];
  const unk = [...dims.filter((d) => d.tri === "Can't tell").map((d) => d.name), ...checks.filter((c) => c.tri === "Can't tell" && !gateDim(c.gate)).map((c) => c.label)];
  const sentence = tri === 'Problem' ? `Problem: ${probs.join(', ')}` : tri === "Can't tell" ? `Can't tell: ${unk.join(', ')}` : 'OK on every check Pacto reads';
  return { kind: s.kind, name: s.name, tri, dims, checks, sentence };
}

// One count rule for the release checks on a step (#600 M16 phase 5): the ladder strip, its popover, Build's diamond, the
// Stage and the service all say it through this. A check is the platform's when the platform map names its gate block or
// every Stage on the step runs it (the floor every service gets); a check only some of the step's Stages run is one their
// services added. The read counts that over the whole step (Gate.platform), so a page narrowed to one service or team says
// the step's count; a gate the read did not mark (a draft's) falls back to the Stages here, the most any of its checks runs
// on (the contract check runs on every Stage). Soak and verify judge a release after it lands, so they are no release
// check: they are listed apart (after) and never counted.
export type CheckCount = { platform: number; services: number; text: string; said: string };
export const AFTER_RELEASE = ['soak', 'verify'];
export function splitChecks<G extends { type?: string; block?: string; stages?: number; platform?: boolean }>(gs: readonly G[]): { platform: G[]; services: G[]; after: G[] } {
  const pre = gs.filter((g) => !AFTER_RELEASE.includes(g.type ?? ''));
  const all = Math.max(0, ...pre.map((g) => g.stages ?? 0));
  const svc = (g: G) => (g.platform === undefined ? !g.block && (g.stages ?? 0) < all : !g.platform);
  return { platform: pre.filter((g) => !svc(g)), services: pre.filter(svc), after: gs.filter((g) => AFTER_RELEASE.includes(g.type ?? '')) };
}
export function checkCount(gs: readonly { type?: string; block?: string; stages?: number; platform?: boolean }[]): CheckCount {
  const sp = splitChecks(gs);
  // one gate per name, as changeGates draws its rows (cold test 7 C1: "6 platform checks + 1" over 6 rows): two gate
  // types a change reads as one gate (waves and an error budget, both Progressive rollout) count once, the platform's first
  const names = new Set(sp.platform.map((g) => gateName(g.type ?? '')));
  const platform = names.size, services = new Set(sp.services.map((g) => gateName(g.type ?? '')).filter((n) => !names.has(n))).size;
  // cold test 8: the step's mark is the one number of checks, never "6 +1"; said names the split
  return { platform, services, text: `${platform + services}`,
    said: `${platform} platform ${platform === 1 ? 'check' : 'checks'}${services ? ` + ${services} added by services` : ''}` };
}

// The gates that apply to a change (cold test 4 C3, cold test 5 C6): the one list the decision page, its confirm step, the
// service page's ladder strip and the Stage draw, counted by checkCount. The step's gates as the map reads them, release
// checks only (soak and verify judge a release after it lands), each named as every page names it (gateName) with its
// result: the change's own release check for that gate where its operation ran one, else the gate's state on the step; a
// person's approval it waits for reads as waiting. A release check the step draws no gate for (a check every promote runs)
// is listed only when it does not pass; with no step read (a flat organization) the operation's checks are the list.
export type StepGate = { type: string; state: string; rule?: string };
// the gate type a release check's gate draws as on a step: the server's gateTypeOfVerdict (pkg/dashboard delivery_ladders.go)
const VERDICT_TYPE: Record<string, string> = { 'pacto.contract': 'check', 'pacto.impact': 'impact', 'pacto.diff': 'impact', 'pacto.readiness': 'readiness', 'pacto.vulnerabilities': 'vuln',
  'pacto.errorbudget': 'budget', 'pacto.waves': 'waves', 'pacto.autonomy': 'person', 'pacto.runtime': 'verify', 'pacto.suites': 'verify' };
const verdictType = (g: string) => VERDICT_TYPE[g] ?? (g.startsWith('pacto.') ? '' : 'verify');
const lower = (x: string) => x[0].toLowerCase() + x.slice(1);
// A step's gate rule is the fleet's ("(on 4 of 28 Stages)", "unknown on the 10 whose contract declares no readiness"): a
// change is one service at one Stage, so its gate reads the rule alone (cold test 6, C1)
export const ruleForChange = (rule: string) => rule.replace(/ \(on \d+ of \d+ Stages\)$/, '').replace(/; unknown on the \d+ whose contract declares no readiness/, '');
export function changeGates(gs: readonly StepGate[], vs?: GateVerdict[] | null, q = '', prose = (m: string) => m): Check[] {
  const pre = gs.filter((g) => !AFTER_RELEASE.includes(g.type));
  if (!pre.length) return checklistOf(vs, q, prose);
  // the change's worst check of a gate type: a failure, then an unknown, then a pass
  const rank = (v: GateVerdict) => (v.result === 'Fail' ? 0 : v.result === 'Pass' ? 2 : 1);
  const own = (t: string) => (vs ?? []).filter((v) => verdictType(v.gate) === t).sort((a, b) => rank(a) - rank(b))[0];
  const rows = pre.map((g): Check => {
    const label = gateName(g.type), v = own(g.type);
    if (v) return { ...checkOf(v, q, prose, label), gate: g.type };
    const wait = g.type === 'person' && g.state === 'holding', tri = wait ? "Can't tell" : stateTri(g.state);
    const rule = ruleForChange(g.rule ?? '');
    return { gate: g.type, label, tri, text: `${label}: ${wait ? 'waits for a person' : tri}${rule ? ', ' + lower(rule) : ''}${!wait && tri === "Can't tell" ? HOLDS : ''}`, ...(wait ? { wait } : {}), ...(rule ? { why: lower(rule) } : {}) };
  });
  const drawn = new Set(pre.map((g) => g.type));
  // one line per gate name: two gate types a change reads as one gate (waves and an error budget, both Progressive
  // rollout) draw once, at the worse result (cold test 6, C1)
  const worse = (c: Check) => (c.tri === 'Problem' ? 0 : c.tri === "Can't tell" ? 1 : 2);
  const one = new Map<string, Check>();
  for (const c of rows) { const had = one.get(c.label); if (!had || worse(c) < worse(had)) one.set(c.label, c); }
  return [...one.values(), ...(vs ?? []).filter((v) => v.result !== 'Pass' && !drawn.has(verdictType(v.gate))).map((v) => checkOf(v, q, prose))];
}
// the tone of a change's gates as one mark: a problem holds it, then a person's approval it waits for, then one Pacto
// cannot tell, else every gate passes
export const gatesTone = (cs: readonly Check[]): 'warn' | 'wait' | 'unknown' | 'ok' =>
  cs.some((c) => c.tri === 'Problem') ? 'warn' : cs.some((c) => c.wait) ? 'wait' : cs.some((c) => c.tri !== 'OK') ? 'unknown' : 'ok';
