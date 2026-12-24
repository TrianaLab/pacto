// The verdict source (#600 M16 phase 1): one evaluation of findings and release checks for a service, a Stage or a
// decision. Every page that names a finding or a check reads it from here, so a finding has one name and one result
// everywhere (Home, the service, the Why? drawer, the Stage) and a decision's checklist is the confirm step's checklist.
// Pure: the data layer hands it what it read.
import { humanText } from '../kit/human.ts';
import type { ProductAttentionList } from '../../lib/api.ts';
import { DIM, FAMILY, itemPk, svcOf, findingName } from './api/findings.ts';
import { GATE_ID, gateName } from '../kit/vocab.ts';

type AttItem = NonNullable<ProductAttentionList['items']>[number];

// The three results a person reads: OK, Problem or Can't tell. Unknown is never positive and never a problem.
// fails, passes: a gate verdict's result as the server answers it (every verdict list reads it here)
export const fails = (v: { result?: string }) => v.result === 'Fail';
export const passes = (v: { result?: string }) => v.result === 'Pass';
export type Tri = 'OK' | 'Problem' | "Can't tell";
// A mark's word (ok, warn, err, unknown) in the same three results, so a tile that draws ▲ or ✕ says Problem like the
// list beside it (cold test 5 C6), never "warnings" or "no".
export const SEV_WORD: Record<'ok' | 'warn' | 'err' | 'unknown', Tri> = { ok: 'OK', warn: 'Problem', err: 'Problem', unknown: "Can't tell" };
// R4-07 (RC21): a finding's label follows its severity: a warning reads Warning, never Problem like an error. Every edge,
// title and mark that names one finding's severity reads it here; SEV_WORD stays the three-word verdict of a dimension.
export const SEV_LABEL: Record<'ok' | 'warn' | 'err' | 'unknown', string> = { ok: 'OK', warn: 'Warning', err: 'Error', unknown: "Can't tell" };
export const sevPhrase = (s: 'ok' | 'warn' | 'err' | 'unknown') => (s === 'err' ? 'an error' : s === 'warn' ? 'a warning' : s === 'unknown' ? 'an unknown state' : 'no problem');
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
// why and href: the failing check in words ('Readiness 50, minimum 80: Problem') and the Stage it waits at, when the read names them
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
    pk: itemPk(it), svc, dim, name, tri: findingTri(it), text: humanText(findingName(it) || name),
    owner: it.owner || it.entity?.owner || o.ownerOf?.(svc) || '',
    waits: o.waits?.find((w) => w.svc === svc && w.dim === dim) ?? null,
  };
}

// One release check as a checklist row: the gate, its result and the threshold that applies at this exact Stage.
export type GateVerdict = { gate: string; result: string; message?: string; cause?: string; citation?: { score?: number | string; minScore?: number | string; remaining?: number | string; min?: number | string; code?: string; minSeverity?: string; maxScanAge?: string; ids?: string } };
// cold test 9 B1: every gate result is one record, and every page that names a gate (the decision page, its confirm step,
// the service's strip, the Next line and the Stage) draws it from this record, never from words of its own.
// state: pass, fail or unknown as the gate judged it; waiting for a person's approval; accepted by a person past a gate
// that did not pass or that Pacto could not read (never a pass)
// none: a gate the step runs on other Stages that this change's own Stage does not run (cold test 17 B1): never a pass,
// never a hold, drawn hollow
export type GateState = 'pass' | 'fail' | 'unknown' | 'waiting' | 'accepted' | 'none';
// wait: a person's approval the change waits for, neither a pass nor a problem (drawn ⧗)
// held: a failure a person may approve past (a known error budget below its gate's minimum, Verdict.Refuses in pkg/delivery)
// step: read from the step's gate state, the fleet's across its Stages, where this change has no verdict of its own
// why: the check's own reason, what the confirm step's accept line says (acceptLine)
// measured and threshold: the value the gate read and the one it needs, in words ('12%', 'at least 25%')
// said: the measured gate's sentence ('Only 12% of the error budget remains; this gate needs at least 25%')
// remedy: what makes it pass, in words (wait, re-check or the linked action); by: who accepted it
// blocking: the record's own observed value meets the gate's blocking threshold (cold test 17 B1); sealed() makes such a
// check fail unless a person accepted it, so no surface can draw it OK
export type Check = { gate: string; label: string; tri: Tri; text: string; cause?: string; wait?: boolean; held?: boolean; step?: boolean; why?: string; state?: GateState; measured?: string; threshold?: string; said?: string; remedy?: string; by?: string; notRun?: boolean; blocking?: boolean };
// the state of a check that predates the record: its tri and wait mark
export const stateOf = (c: Pick<Check, 'state' | 'tri' | 'wait'>): GateState => c.state ?? (c.wait ? 'waiting' : c.tri === 'OK' ? 'pass' : c.tri === 'Problem' ? 'fail' : 'unknown');
const TRI_STATE: Record<Tri, GateState> = { OK: 'pass', Problem: 'fail', "Can't tell": 'unknown' };
const num = (x: unknown) => (x == null || x === '' ? null : Number.isFinite(Number(x)) ? Number(x) : null);
// The error budget gate in the one wording every page uses: 'Only 12% of the error budget remains; this gate needs at
// least 25%'. An unread budget is unknown, never a pass; the remedy says what makes it pass.
export function budgetRecord(remaining: number | null, min: number): Pick<Check, 'tri' | 'state' | 'measured' | 'threshold' | 'remedy' | 'blocking'> & { sentence: string } {
  const threshold = `at least ${min}%`;
  if (remaining == null) return { tri: "Can't tell", state: 'unknown', threshold, sentence: `Pacto cannot read how much of the error budget remains; this gate needs ${threshold}`,
    remedy: 'It passes once a source answers with the budget; until then a person can accept the unknown' };
  if (remaining < min) return { tri: 'Problem', state: 'fail', blocking: true, measured: `${remaining}%`, threshold, sentence: `Only ${remaining}% of the error budget remains; this gate needs ${threshold}`,
    remedy: `It passes on its own once ${threshold} of the budget remains again: Pacto reads it again at every re-check. To move now, a person approves past it` };
  return { tri: 'OK', state: 'pass', measured: `${remaining}%`, threshold, sentence: `${remaining}% of the error budget remains; this gate needs ${threshold}` };
}
// a readiness score against its minimum, in the same shape
function readinessRecord(score: number, min: number): Pick<Check, 'measured' | 'threshold' | 'remedy' | 'blocking'> {
  const ok = score >= min;
  return { measured: `${score}`, threshold: `at least ${min}`, ...(ok ? {} : { blocking: true, remedy: 'It passes once the service declares what raises its readiness score: open its Readiness section' }) };
}
// cold test 17 B1: the vulnerability gate's ONE evaluation record. Its inputs are stored with the decision and never move:
// the verdict the promoter wrote for this change (its plan, kept on the operation), else the signed evidence of the exact
// version being promoted (its revision), never the service's running version. Every surface renders this record before
// and after approval, so the wording cannot change under a person. A critical in a different version is named as such
// ('1 critical open in 1.8.0, not in 1.9.0'); a stale or unsigned scan says so and is never a pass; otherwise an open
// vulnerability at or above the threshold fails the gate.
export const SEVS = ['critical', 'high', 'medium', 'low', 'unknown'] as const;
export type Sev = (typeof SEVS)[number];
export type SevCounts = Partial<Record<Sev, number>>;
// version: the version the facts are of; status and reason: its scan state (vuln.Summary); open: its open findings by
// severity; other: the service's running version and its open findings, when it is a different version
export type VulnFacts = { version?: string; status?: string; reason?: string; open?: SevCounts | null; other?: { version: string; open: SevCounts } | null };
// the open findings at or above min: an unknown severity meets every threshold (vuln.Severity.AtLeast)
export const atOrAbove = (open: SevCounts | null | undefined, min: string): number => {
  const i = SEVS.indexOf(min as Sev);
  return SEVS.filter((k, j) => k === 'unknown' || (i >= 0 && j <= i)).reduce((a, k) => a + (open?.[k] ?? 0), 0);
};
const sevWords = (open: SevCounts) => andWords(SEVS.filter((k) => open[k]).map((k) => `${open[k]} ${k}`));
// why a scan cannot clear a version, in words (vuln.Summary reason, the refusal codes the promoter cites)
const SCAN_WHY: Record<string, string> = { scanTooOld: 'its newest signed scan is older than the gate allows', ScanTooOld: 'its newest signed scan is older than the gate allows',
  evidenceUnsigned: 'its scan is not signed', EvidenceUnsigned: 'its scan is not signed', noSbom: 'it has no signed SBOM', notScanned: 'it has no signed scan',
  evidenceUnreadable: 'its evidence could not be read', sbomTooLarge: 'its SBOM is too large to read', indexIncomplete: 'its image index is incomplete' };
export function vulnRecord(o: { min: string; age?: string; verdict?: GateVerdict; facts?: VulnFacts | null; prose?: (m: string) => string }): (Pick<Check, 'tri' | 'state' | 'measured' | 'threshold' | 'remedy' | 'blocking'> & { sentence: string }) | null {
  const { min, verdict: v, facts: f } = o, ver = f?.version || 'this version', age = o.age ? ` no older than ${o.age}` : '';
  const threshold = `none at or above ${min}`;
  const elsewhere = f?.other && f.other.version !== f.version && atOrAbove(f.other.open, min) ? `; ${sevWords(f.other.open)} open in ${f.other.version}, not in ${ver}` : '';
  const unknown = (why: string) => ({ tri: "Can't tell" as Tri, state: 'unknown' as GateState, threshold, sentence: `Pacto cannot clear ${ver}: ${why}; this gate needs a signed scan${age} with ${threshold}`,
    remedy: 'It passes once a fresh signed scan of this version is attached; until then a person can accept the unknown' });
  const failing = (n: number, ids: string) => ({ tri: 'Problem' as Tri, state: 'fail' as GateState, blocking: true, measured: `${n} at or above ${min}`, threshold,
    sentence: `${n} open at or above ${min} in ${ver}${ids ? ` (${ids})` : ''}; this gate blocks at ${min}`,
    remedy: 'It passes once a version without them is published, or a signed VEX statement or exception covers them' });
  const passing = { tri: 'OK' as Tri, state: 'pass' as GateState, measured: `0 at or above ${min}`, threshold, sentence: `no open vulnerability at or above ${min} in the signed scan of ${ver}${age ? ',' + age : ''}${elsewhere}` };
  if (v) {
    // the promoter's own verdict for this change is the record: it is what the operation stores
    if (fails(v)) { const ids = v.citation?.ids ?? ''; const n = Number(v.message?.match(/(\d+) vulnerabilit/)?.[1] ?? 0) || ids.split(',').filter(Boolean).length || 1; return failing(n, ids.split(',').filter(Boolean).slice(0, 3).join(', ')); }
    if (passes(v)) return passing;
    const code = v.citation?.code ?? '';
    return unknown(SCAN_WHY[code] ?? (v.message ? lower((o.prose ?? ((m: string) => m))(v.message)) : 'its evidence was not read'));
  }
  if (!f || (!f.status && !f.open)) return null;
  const n = atOrAbove(f.open, min);
  if (n > 0) return failing(n, '');
  if (f.status === 'unknown') return unknown(SCAN_WHY[f.reason ?? ''] ?? 'it has no signed scan');
  return passing;
}
// the one rule every gate row passes through (cold test 17 B1): a record whose observed value meets its blocking threshold
// is never drawn OK, whatever produced it, unless a person accepted it past the gate
export const sealed = (c: Check): Check => (c.blocking && c.tri === 'OK' && c.state !== 'accepted' ? { ...c, tri: 'Problem', state: 'fail', text: c.text.replace(/: OK\b/, ': Problem') } : c);
const GATE_DIMS: Record<string, string> = { 'pacto.readiness': 'readiness', 'pacto.runtime': 'runtime', 'pacto.contract': 'contract', 'pacto.health': 'health' };
export const gateDim = (gate: string) => GATE_DIMS[gate] ?? '';
// a gate's id in words: pacto.provisionTarget is the "provision target" gate
export const gateWords = (g: string) => g.replace(/^pacto\./, '').replace(/^errorbudget$/, 'error budget').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase();
// a promoter's question in words: a digest reads as the version (ver) and a gate id as its name, so
// 'pacto.errorbudget: 12% left' reads 'Error budget: 12% left'
export const questionWords = (q: string, ver = '') => q.replace(/sha256:[0-9a-f]{6,}/g, ver || 'this artifact')
  .replace(new RegExp(GATE_ID, 'g'), (_, g: string, at: number) => { const w = gateWords(g); return at === 0 || /[.?!]\s*$/.test(q.slice(0, at)) ? w[0].toUpperCase() + w.slice(1) : w; });
export const gateLabel = (g: string) => { const w = gateWords(g); return w[0].toUpperCase() + w.slice(1); };
// a check Pacto cannot tell holds the change until a person accepts it: every Can't tell says where (cold test 6 C1,
// cold test 8 C2: in the Approve dialog, never a step of its own)
// cold test 16 C4: the text names the role that accepts, so a reader who may not approve is never sent to a dialog they
// cannot open
const HOLDS = '. The approver accepts it in the Approve dialog';
// the check's own words (the failed call behind it, its cause, kept beside them for the row's data-cause and title, cold
// test 10 B4): a readiness check reads its score against this Stage's minimum ("Readiness 50, minimum 80")
export function checkOf(v: GateVerdict, q = '', prose = (m: string) => m, label = gateLabel(v.gate), vf?: VulnFacts | null): Check { return sealed(checkRec(v, q, prose, label, vf)); }
function checkRec(v: GateVerdict, q: string, prose: (m: string) => string, label: string, vf?: VulnFacts | null): Check {
  const tri = checkTri(v.result);
  // cold test 17 B1: the vulnerability gate reads its one evaluation record, the promoter's verdict for this change
  if (v.gate === 'pacto.vulnerabilities') {
    const cit = v.citation;
    const r = vulnRecord({ min: cit?.minSeverity || 'critical', age: cit?.maxScanAge, verdict: v, facts: vf, prose })!;
    const { sentence, ...rec } = r;
    const lb = label === gateLabel(v.gate) ? gateName('vuln') : label;
    return { gate: v.gate, label: lb, ...rec, ...(v.cause ? { cause: v.cause } : {}), text: `${lb}: ${rec.tri}, ${sentence}${rec.tri === "Can't tell" ? HOLDS : ''}`, why: sentence, said: sentence };
  }
  const c = v.citation;
  // a measured gate reads its value against its threshold in the record's one wording (cold test 9 B1)
  const min = num(c?.min), sc = num(c?.score), msc = num(c?.minScore);
  // held: a known budget below its minimum fails, and a person may approve past it
  const held = fails(v) && c?.code === 'ErrorBudgetLow' ? { held: true } : {};
  const m = v.gate === 'pacto.errorbudget' && min != null ? budgetRecord(tri === "Can't tell" ? null : num(c?.remaining), min) : null;
  if (m) {
    const { sentence, ...rec } = m;
    return { gate: v.gate, label, ...rec, tri, state: TRI_STATE[tri], ...(v.cause ? { cause: v.cause } : {}), text: `${label}: ${sentence}${tri === "Can't tell" ? HOLDS : ''}`, why: lower(sentence), said: sentence, ...held };
  }
  // the score against the minimum reads "Readiness 100, minimum 90", never the gate's name ("Readiness minimum") before it
  const rd = v.gate === 'pacto.readiness' && sc != null && msc != null ? readinessRecord(sc, msc) : null;
  // U48: "Readiness 100 of 80" read as a fraction; the score and the minimum it is held to are named
  const head = rd ? `Readiness ${sc}, minimum ${msc}` : label;
  const why = v.message && v.message !== q ? prose(keyWords(v.message)) : tri === "Can't tell" ? (v.message ? prose(keyWords(v.message)) : 'the check gave no reason') : '';
  const rec = rd ? { measured: rd.measured, threshold: rd.threshold, ...(rd.remedy ? { remedy: rd.remedy } : {}) } : {};
  // cold test 16 C4: a known effect is a definite yes, never Can't tell: a restore replaces data, said as such, and the
  // approver accepts it
  if (v.gate === 'pacto.destructive' && v.result !== 'Pass' && v.result !== 'Fail') return { gate: v.gate, label, tri, state: TRI_STATE[tri], text: `${label}: yes, ${lower(v.message ? prose(keyWords(v.message)) : 'it replaces data')}${HOLDS}`, why: v.message ? prose(keyWords(v.message)) : 'it replaces data' };
  return { gate: v.gate, label, tri, state: TRI_STATE[tri], ...rec, ...(v.cause ? { cause: v.cause } : {}), text: `${head}: ${tri}${why ? ', ' + why : ''}${tri === "Can't tell" ? HOLDS : ''}`, ...(v.message ? { why: prose(keyWords(v.message)) } : {}), ...held };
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
// Stage and the service all say it through this. A check is the platform's when the platform map's YAML declares its gate
// block on the step; any other is one the services' Stages added, however many Stages run it (unified audit round 1, U11:
// one rule, so the counts match the YAML plus the Stages). The read marks it (Gate.platform); a gate it did not mark falls
// back to whether it names a block. Soak and verify judge a release after it lands, so they are no release check: they are
// listed apart (after) and never counted.
export type CheckCount = { platform: number; services: number; text: string; said: string; proposed?: number };
export const AFTER_RELEASE = ['soak', 'verify'];
// R6-02 (RC03): a gate the reader's draft of the platform map adds (edGraph marks it 'draft, not published yet') is
// proposed, never live: it is listed apart and never counted as a gate on the way in until it is published
export const PROPOSED_STATE = 'draft, not published yet';
export const proposedGate = (g: { state?: string }) => g.state === PROPOSED_STATE;
export function splitChecks<G extends { type?: string; block?: string; stages?: number; platform?: boolean; state?: string }>(gs: readonly G[]): { platform: G[]; services: G[]; after: G[] } {
  const pre = gs.filter((g) => !AFTER_RELEASE.includes(g.type ?? '') && !proposedGate(g));
  const svc = (g: G) => !(g.platform ?? !!g.block);
  // one gate per name, as changeGates draws its rows (cold test 7 C1: "6 platform checks + 1" over 6 rows): two gate types
  // a change reads as one gate (waves and an error budget, both Progressive rollout) are one row, the platform's first, so
  // each list is what its count says (U11: drawn = counted)
  const seen = new Set<string>();
  const once = (g: G) => { const n = gateName(g.type ?? ''); if (seen.has(n)) return false; seen.add(n); return true; };
  const platform = pre.filter((g) => !svc(g)).filter(once);
  return { platform, services: pre.filter(svc).filter(once), after: gs.filter((g) => AFTER_RELEASE.includes(g.type ?? '')) };
}
export function checkCount(gs: readonly { type?: string; block?: string; stages?: number; platform?: boolean; state?: string }[]): CheckCount {
  const { platform: p, services: v } = splitChecks(gs);
  const platform = p.length, services = v.length, proposed = gs.filter(proposedGate).length;
  // cold test 8: the step's mark is the one number of checks, never "6 +1"; said names the split
  const base = platform || !services ? `${platform} platform ${platform === 1 ? 'gate' : 'gates'}${services ? ` + ${services} added by services` : ''}` : `${services} ${services === 1 ? 'gate' : 'gates'} added by services`;
  return { platform, services, text: `${platform + services}`, proposed, said: proposed ? `${base}, ${proposed} proposed and not published yet` : base };
}
// stepGates (R6-05, RC10): the one evaluation of a step's gates that every map marker, step fold, environment panel,
// ladder panel, Stage page and gate dialog draws: the release gates once per name (rows, what count counts), then the
// gates that judge a release after it lands (after, listed apart and never counted). A drawing that draws rows and after
// and a heading that says count.text can no longer disagree ("6 platform gates" over 8 chips).
export function stepGates<G extends { type?: string; block?: string; stages?: number; platform?: boolean; state?: string }>(gs: readonly G[]): { rows: G[]; after: G[]; proposed: G[]; count: CheckCount } {
  const s = splitChecks(gs);
  return { rows: [...s.platform, ...s.services], after: s.after, proposed: gs.filter(proposedGate), count: checkCount(gs) };
}
// A step's mark on the platform map (U11): ◆ the gates the platform map declares, ◇ those services added on their Stages,
// each drawn only when there is one, so the mark says what the step's card lists under each heading
export const diamonds = (c: CheckCount): string => [c.platform || !c.services ? `◆ ${c.platform}` : '', c.services ? `◇ ${c.services}` : ''].filter(Boolean).join(' ');

// The gates that apply to a change (cold test 4 C3, cold test 5 C6): the one list the decision page, its confirm step, the
// service page's ladder strip and the Stage draw, counted by checkCount. The step's gates as the map reads them, release
// checks only (soak and verify judge a release after it lands), each named as every page names it (gateName) with its
// result: the change's own release check for that gate where its operation ran one, else the gate's state on the step; a
// person's approval it waits for reads as waiting. A release check the step draws no gate for (a check every promote runs)
// is listed only when it does not pass; with no step read (a flat organization) the operation's checks are the list.
// measured: the value this change's own Stage read for the gate (its error budget left), when it read one
// min: the readiness minimum this service's contract sets, when read; has: the readiness this service's version declares
// vuln: the vulnerability facts of the version this change promotes (vulnRecord); here: false when this change's own
// Stage does not run the gate (another Stage on the step does), its rule then saying so; stages: how many of the step's
// Stages run it (0: not run yet)
export type StepGate = { type: string; state: string; rule?: string; measured?: number; min?: number | null; stages?: number; has?: number | null; vuln?: VulnFacts | null; here?: boolean };
// the gate type a release check's gate draws as on a step: the server's gateTypeOfVerdict (pkg/dashboard delivery_ladders.go)
const VERDICT_TYPE: Record<string, string> = { 'pacto.contract': 'check', 'pacto.impact': 'impact', 'pacto.diff': 'impact', 'pacto.readiness': 'readiness', 'pacto.vulnerabilities': 'vuln',
  'pacto.errorbudget': 'budget', 'pacto.waves': 'waves', 'pacto.autonomy': 'person', 'pacto.runtime': 'verify', 'pacto.suites': 'verify' };
const verdictType = (g: string) => VERDICT_TYPE[g] ?? (g.startsWith('pacto.') ? '' : 'verify');
const lower = (x: string) => x[0].toLowerCase() + x.slice(1);
const andWords = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs.at(-1)}`);
// A step's gate rule is the fleet's ("(on 4 of 28 Stages)", "unknown on the 10 whose contract declares no readiness"): a
// change is one service at one Stage, so its gate reads the rule alone (cold test 6, C1)
// cold test 11 C22: a step whose Stages declare different minimums ("of 80 to 90, by Stage") reads, for one change, as
// the minimum this service's own contract sets, with the range only as what the step spans; min: that minimum, when read
// cold test 13 C9: one gate sentence template, the threshold as what this step needs ("this step needs readiness of at
// least 80"), never a range of Stages the person cannot place
export const ruleForChange = (rule: string, min?: number | null) => rule.replace(/ \(on \d+ of \d+ Stages\)$/, '').replace(/; unknown on the \d+ whose contract declares no readiness/, '')
  // cold test 14 C14: a step whose Stages differ never shows a range for one service: its own minimum, else the words for it
  .replace(/^The declared readiness meets its minimum score of (\d+)(?: to (\d+), by Stage)?/, (_, lo: string, hi?: string) => (min == null && hi ? 'this step needs the readiness minimum this service\'s contract sets' : `this step needs readiness of at least ${min ?? lo}`));
// a camelCase key in a server's message reads in words (flow audit B6): "meets minScore 90" reads "meets min score 90"
export const keyWords = (t: string) => t.replace(/\b[a-z][a-z0-9]*[A-Z][A-Za-z0-9]*\b/g, (k) => k.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase());
// self: the Stage the page is about (the Stage page): a gate no Stage on the step runs reads as that Stage not running it
// yet, never as a sentence about some other Stage (R6-05)
export function changeGates(gs: readonly StepGate[], vs?: GateVerdict[] | null, q = '', prose = (m: string) => m, self = ''): Check[] {
  const pre = gs.filter((g) => !AFTER_RELEASE.includes(g.type));
  if (!pre.length) return checklistOf(vs, q, prose);
  // the change's worst check of a gate type: a failure, then an unknown, then a pass
  const rank = (v: GateVerdict) => (fails(v) ? 0 : passes(v) ? 2 : 1);
  const own = (t: string) => (vs ?? []).filter((v) => verdictType(v.gate) === t).sort((a, b) => rank(a) - rank(b))[0];
  const rows = pre.map((g): Check => {
    const label = gateName(g.type), v = own(g.type), rule = ruleForChange(g.rule ?? '', g.min);
    // cold test 17 B1: a gate this change's own Stage does not run is never a pass: it reads why, hollow
    if (g.here === false) {
      const n = g.type === 'vuln' ? atOrAbove(g.vuln?.open, 'critical') : 0;
      const why = `${lower(rule || 'the Stage of this change does not run it')}${n ? `; ${sevWords(g.vuln!.open!)} open in ${g.vuln?.version || 'this version'}` : ''}`;
      return { gate: g.type, label, tri: 'OK', state: 'none', text: `${label}: not run here, ${why}`, why };
    }
    const rdy = g.type === 'readiness' && g.min != null && g.has != null ? { facts: `needs ${g.min}, has ${g.has}`, blocking: g.has < g.min } : null;
    // cold test 15 M6: a check whose record names no value says the rule it was judged by ('Readiness minimum: OK, a
    // readiness of at least 80'), never a bare OK
    if (v) {
      const c0: Check = { ...checkOf(v, q, prose, label, g.vuln), gate: g.type, ...(rdy?.blocking ? { blocking: true } : {}) };
      // round 3 W14 (RC10): a readiness below this service's minimum is a Problem on every surface, never "OK" beside a
      // To do that says it waits on readiness 50 below 80
      const c: Check = rdy?.blocking && c0.tri !== 'Problem' ? { ...c0, tri: 'Problem', state: 'fail', text: `${label}: Problem, ${rdy.facts}`, why: rdy.facts } : c0;
      return sealed(c.measured == null && !c.why && (rdy || rule) && c.tri !== "Can't tell" ? { ...c, why: rdy?.facts || lower(rule), text: `${c.text}, ${rdy?.facts || lower(rule)}` } : c);
    }
    // a gate no Stage on the step runs has never judged anything: it reads not run yet, never OK (unified audit round 1,
    // U11, RC10), and it holds nothing
    if (g.stages === 0) { const why = self ? `not run yet: the platform map sets it, and ${self} does not run it yet` : 'not run yet, no Stage on this step runs it'; return { gate: g.type, label, tri: "Can't tell", state: 'unknown', text: `${label}: ${why}`, why, said: 'not run yet', step: true, notRun: true }; }
    const wait = g.type === 'person' && g.state === 'holding', tri: Tri = wait ? "Can't tell" : rdy?.blocking ? 'Problem' : stateTri(g.state);
    // the error budget this change's Stage read reads as its value against the threshold (cold test 9 B1)
    const min = g.type === 'budget' ? num(rule.match(/(\d+)%/)?.[1]) : null;
    // step: the step's state, the fleet's across its Stages, with no verdict of this change
    if (min != null && g.measured != null) {
      const { sentence, ...rec } = budgetRecord(g.measured ?? null, min);
      return { gate: g.type, label, ...rec, text: `${label}: ${sentence}${rec.tri === "Can't tell" ? HOLDS : ''}`, why: lower(sentence), said: sentence, step: true };
    }
    // cold test 17 B1: before the promoter judged it, the vulnerability gate reads the record of the version it promotes
    const vr = g.type === 'vuln' ? vulnRecord({ min: rule.match(/at or above (\w+)/)?.[1] ?? 'critical', age: rule.match(/no older than (\S+)/)?.[1], facts: g.vuln }) : null;
    if (vr) { const { sentence, ...rec } = vr; return sealed({ gate: g.type, label, ...rec, text: `${label}: ${rec.tri}, ${sentence}${rec.tri === "Can't tell" ? HOLDS : ''}`, why: sentence, said: sentence, step: true }); }
    // cold test 16 C4: a readiness check says what the step needs against what the service has ("needs 80, has 85")
    const why = rdy?.facts || (rule ? lower(rule) : '');
    return sealed({ gate: g.type, label, tri, state: wait ? 'waiting' : TRI_STATE[tri], text: `${label}: ${wait ? 'waits for a person' : tri}${why ? ', ' + why : ''}${!wait && tri === "Can't tell" ? HOLDS : ''}`, step: true, ...(wait ? { wait } : {}), ...(why ? { why } : {}), ...(rdy?.blocking ? { blocking: true } : {}) });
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
  cs.some((c) => c.tri === 'Problem') ? 'warn' : cs.some((c) => c.wait) ? 'wait' : cs.some((c) => c.tri !== 'OK' || c.notRun) ? 'unknown' : 'ok'; // a gate not run yet is pending, never a pass mark (V19)
// What a next promotion would wait for (unified audit round 2, V19, RC10): every hold with its reason, a freeze first,
// then a person's approval a change waits for, then each gate that does not pass now. A gate on the step that has not run
// yet is pending, never a pass: it is listed as "not run yet". A gate this change's own Stage does not run (not run here)
// holds nothing. The Stage's line, its strip and every next-promotion sentence read this one list.
export function waitsFor(cs: readonly Check[], o: { frozen?: boolean; decision?: boolean; paused?: string } = {}): string[] {
  const gates = cs.filter((c) => c.notRun || (c.tri !== 'OK' && stateOf(c) !== 'none')).map((c) => (c.notRun ? `${c.label} (not run yet)` : c.label));
  return [...new Set([
    // round 3 W14 (RC10): a paused Stage holds every promotion until its promoter reads the Stage again, with why
    ...(o.paused ? [`Pacto to read the Stage again (${o.paused.replace(/[.\s]+$/, '')})`] : []),
    ...(o.frozen ? ['the freeze, until a person unfreezes the Stage'] : []),
    // R9-03: the approval a decision waits for is named once: by its gate when one is listed, else in words
    ...(o.decision && !cs.some((c) => c.wait || (c.gate === 'person' && gates.includes(c.label))) ? ["a person's approval"] : []),
    ...gates,
  ])];
}
// whoApprovesSaid (R4-11, RC10): what Who approves leaves to a person once the step's gates are read, from the same
// checks the next-promotion line reads, so "Everything goes on its own" never sits beside a promotion that waits for an
// Approval gate. '' when no gate on the way in asks a person.
export function whoApprovesSaid(cs: readonly Check[], env: string): string {
  const person = cs.filter((c) => c.gate === 'person' && stateOf(c) !== 'none');
  return person.length ? `The ${person.map((c) => c.label).join(' and ')} gate on the way into ${env} still asks a person: Who approves decides what moves on its own past the gates, never past that one.` : '';
}
// the next-promotion sentence from waitsFor: "nothing" only when every gate that runs here passes, and it says how many
export function nextPromotionSaid(cs: readonly Check[], o: { frozen?: boolean; decision?: boolean; paused?: string } = {}): string {
  const w = waitsFor(cs, o);
  if (w.length) return `Next promotion would wait for: ${w.length < 2 ? w[0] : `${w.slice(0, -1).join(', ')} and ${w.at(-1)}`}`;
  const pass = cs.filter((c) => stateOf(c) === 'pass').length;
  return `Next promotion would wait for: nothing${pass ? `: the ${pass === 1 ? 'gate' : `${pass} gates`} on the way in ${pass === 1 ? 'passes' : 'pass'}` : ': no gate on the way in'}`;
}
// The gates of a change in words, from their records (cold test 9 B1): a gate that does not pass is named first, then a
// person's approval it waits for, one Pacto cannot tell and one a person accepted (never counted as a pass). The service's
// strip, the Next line and the Stage say it this way, so no page says '6 checks pass' over an accepted or failing gate.
// short: the pill's form (cold test 18, R18-43), counts with no gate names, so the ladder keeps one row; its title holds the full form
export function gatesSaid(cs: readonly Check[], short = false): string {
  // a gate no Stage on the step runs yet is not run yet (U11, RC10), never one Pacto cannot tell; the strip names the gates
  // a person acts on (failing, accepted) and counts the rest, whose names sit in its title, so the chip stays one line
  const by = (st: GateState) => cs.filter((c) => !c.notRun && stateOf(c) === st);
  const fail = by('fail'), wait = by('waiting'), unk = by('unknown'), acc = by('accepted'), pass = by('pass'), none = by('none'), notRun = cs.filter((c) => c.notRun);
  const n = cs.length, names = (xs: Check[]) => xs.map((c) => c.label).join(', '), nm = (xs: Check[]) => (short ? '' : ` (${names(xs)})`);
  const parts = [
    ...(fail.length ? [`${fail.length === 1 ? 'one does' : `${fail.length} do`} not pass${nm(fail)}`] : []),
    ...(wait.length ? [`${wait.length === 1 ? 'one waits' : `${wait.length} wait`} for a person`] : []),
    ...(unk.length ? [`${unk.length} Pacto cannot tell`] : []),
    ...(notRun.length ? [`${notRun.length === 1 ? 'one has' : `${notRun.length} have`} not run yet`] : []),
    ...(acc.length ? [`${acc.length} accepted${acc[0].by && !short ? ' by ' + acc[0].by : ''}${nm(acc)}`] : []),
    ...(none.length ? [`${none.length === 1 ? 'one is' : `${none.length} are`} not run here${nm(none)}`] : []),
  ];
  if (!parts.length) return `${n} ${n === 1 ? 'check passes' : 'checks pass'}`;
  return `${n} ${n === 1 ? 'check' : 'checks'}: ${[...parts, ...(pass.length ? [pass.length === 1 ? 'one passes' : `${pass.length} pass`] : [])].join(', ')}`;
}

// R5-08 (RC65): the one four-state tally. Every count and headline that sums findings reads these buckets, so Can't
// tell is never counted as failing or as OK: problems (errors), warnings, can't tell and OK, and the one sentence for them.
export type Tally = { err: number; warn: number; unknown: number; ok: number };
export function complianceTally(items: Pick<AttItem, 'severity' | 'category'>[]): Tally {
  const t: Tally = { err: 0, warn: 0, unknown: 0, ok: 0 };
  for (const it of items) { if (findingTri(it) === 'OK') t.ok++; else t[sevOf(it)]++; }
  return t;
}
// tallySaid: "2 problems, 1 warning, 6 Pacto can't tell"; an empty tally says nothing
export function tallySaid(t: Tally): string {
  const n = (k: number, one: string, many: string) => (k ? `${k} ${k === 1 ? one : many}` : '');
  return [n(t.err, 'problem', 'problems'), n(t.warn, 'warning', 'warnings'), t.unknown ? `${t.unknown} Pacto can't tell` : '', n(t.ok, 'suggestion', 'suggestions')].filter(Boolean).join(', ');
}
