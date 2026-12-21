// The verdict source (#600 M16 phase 1): one evaluation of findings and release checks for a service, a Stage or a
// decision. Every page that names a finding or a check reads it from here, so a finding has one name and one result
// everywhere (Home, the service, the Why? drawer, the Stage) and a decision's checklist is the confirm step's checklist.
// Pure: the data layer hands it what it read.
import { humanText } from '../kit/human.ts';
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
    pk: itemPk(it), svc, dim, name, tri: findingTri(it), text: humanText(it.summary || it.label || name),
    owner: it.owner || it.entity?.owner || o.ownerOf?.(svc) || '',
    waits: o.waits?.find((w) => w.svc === svc && w.dim === dim) ?? null,
  };
}

// One release check as a checklist row: the gate, its result and the threshold that applies at this exact Stage.
export type GateVerdict = { gate: string; result: string; message?: string; cause?: string; citation?: { score?: number | string; minScore?: number | string; remaining?: number | string; min?: number | string; code?: string } };
// cold test 9 B1: every gate result is one record, and every page that names a gate (the decision page, its confirm step,
// the service's strip, the Next line and the Stage) draws it from this record, never from words of its own.
// state: pass, fail or unknown as the gate judged it; waiting for a person's approval; accepted by a person past a gate
// that did not pass or that Pacto could not read (never a pass)
export type GateState = 'pass' | 'fail' | 'unknown' | 'waiting' | 'accepted';
// wait: a person's approval the change waits for, neither a pass nor a problem (drawn ⧗)
// held: a failure a person may approve past (a known error budget below its gate's minimum, Verdict.Refuses in pkg/delivery)
// step: read from the step's gate state, the fleet's across its Stages, where this change has no verdict of its own
// why: the check's own reason, what the confirm step's accept line says (acceptLine)
// measured and threshold: the value the gate read and the one it needs, in words ('12%', 'at least 25%')
// said: the measured gate's sentence ('Only 12% of the error budget remains; this gate needs at least 25%')
// remedy: what makes it pass, in words (wait, re-check or the linked action); by: who accepted it
export type Check = { gate: string; label: string; tri: Tri; text: string; cause?: string; wait?: boolean; held?: boolean; step?: boolean; why?: string; state?: GateState; measured?: string; threshold?: string; said?: string; remedy?: string; by?: string; notRun?: boolean };
// the state of a check that predates the record: its tri and wait mark
export const stateOf = (c: Pick<Check, 'state' | 'tri' | 'wait'>): GateState => c.state ?? (c.wait ? 'waiting' : c.tri === 'OK' ? 'pass' : c.tri === 'Problem' ? 'fail' : 'unknown');
const TRI_STATE: Record<Tri, GateState> = { OK: 'pass', Problem: 'fail', "Can't tell": 'unknown' };
const num = (x: unknown) => (x == null || x === '' ? null : Number.isFinite(Number(x)) ? Number(x) : null);
// The error budget gate in the one wording every page uses: 'Only 12% of the error budget remains; this gate needs at
// least 25%'. An unread budget is unknown, never a pass; the remedy says what makes it pass.
export function budgetRecord(remaining: number | null, min: number): Pick<Check, 'tri' | 'state' | 'measured' | 'threshold' | 'remedy'> & { sentence: string } {
  const threshold = `at least ${min}%`;
  if (remaining == null) return { tri: "Can't tell", state: 'unknown', threshold, sentence: `Pacto cannot read how much of the error budget remains; this gate needs ${threshold}`,
    remedy: 'It passes once a source answers with the budget; until then a person can accept the unknown' };
  if (remaining < min) return { tri: 'Problem', state: 'fail', measured: `${remaining}%`, threshold, sentence: `Only ${remaining}% of the error budget remains; this gate needs ${threshold}`,
    remedy: `It passes on its own once ${threshold} of the budget remains again: Pacto reads it again at every re-check. To move now, a person approves past it` };
  return { tri: 'OK', state: 'pass', measured: `${remaining}%`, threshold, sentence: `${remaining}% of the error budget remains; this gate needs ${threshold}` };
}
// a readiness score against its minimum, in the same shape
function readinessRecord(score: number, min: number): Pick<Check, 'measured' | 'threshold' | 'remedy'> {
  const ok = score >= min;
  return { measured: `${score}`, threshold: `at least ${min}`, ...(ok ? {} : { remedy: 'It passes once the service declares what raises its readiness score: open its Readiness section' }) };
}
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
export function checkOf(v: GateVerdict, q = '', prose = (m: string) => m, label = gateLabel(v.gate)): Check {
  const tri = checkTri(v.result);
  const c = v.citation;
  // a measured gate reads its value against its threshold in the record's one wording (cold test 9 B1)
  const min = num(c?.min), sc = num(c?.score), msc = num(c?.minScore);
  // held: a known budget below its minimum fails, and a person may approve past it
  const held = v.result === 'Fail' && c?.code === 'ErrorBudgetLow' ? { held: true } : {};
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
export type CheckCount = { platform: number; services: number; text: string; said: string };
export const AFTER_RELEASE = ['soak', 'verify'];
export function splitChecks<G extends { type?: string; block?: string; stages?: number; platform?: boolean }>(gs: readonly G[]): { platform: G[]; services: G[]; after: G[] } {
  const pre = gs.filter((g) => !AFTER_RELEASE.includes(g.type ?? ''));
  const svc = (g: G) => !(g.platform ?? !!g.block);
  // one gate per name, as changeGates draws its rows (cold test 7 C1: "6 platform checks + 1" over 6 rows): two gate types
  // a change reads as one gate (waves and an error budget, both Progressive rollout) are one row, the platform's first, so
  // each list is what its count says (U11: drawn = counted)
  const seen = new Set<string>();
  const once = (g: G) => { const n = gateName(g.type ?? ''); if (seen.has(n)) return false; seen.add(n); return true; };
  const platform = pre.filter((g) => !svc(g)).filter(once);
  return { platform, services: pre.filter(svc).filter(once), after: gs.filter((g) => AFTER_RELEASE.includes(g.type ?? '')) };
}
export function checkCount(gs: readonly { type?: string; block?: string; stages?: number; platform?: boolean }[]): CheckCount {
  const { platform: p, services: v } = splitChecks(gs);
  const platform = p.length, services = v.length;
  // cold test 8: the step's mark is the one number of checks, never "6 +1"; said names the split
  return { platform, services, text: `${platform + services}`,
    said: platform || !services ? `${platform} platform ${platform === 1 ? 'gate' : 'gates'}${services ? ` + ${services} added by services` : ''}` : `${services} ${services === 1 ? 'gate' : 'gates'} added by services` };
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
// min: the readiness minimum this service's contract sets, when read; open: the service's open vulnerabilities, when read
// has: the readiness this service's version declares, when read; openBy: its open vulnerabilities by severity, when read
export type StepGate = { type: string; state: string; rule?: string; measured?: number; min?: number | null; open?: number | null; stages?: number; has?: number | null; openBy?: Partial<Record<'critical' | 'high' | 'medium' | 'low' | 'unknown', number>> | null };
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
export function changeGates(gs: readonly StepGate[], vs?: GateVerdict[] | null, q = '', prose = (m: string) => m): Check[] {
  const pre = gs.filter((g) => !AFTER_RELEASE.includes(g.type));
  if (!pre.length) return checklistOf(vs, q, prose);
  // the change's worst check of a gate type: a failure, then an unknown, then a pass
  const rank = (v: GateVerdict) => (v.result === 'Fail' ? 0 : v.result === 'Pass' ? 2 : 1);
  const own = (t: string) => (vs ?? []).filter((v) => verdictType(v.gate) === t).sort((a, b) => rank(a) - rank(b))[0];
  const rows = pre.map((g): Check => {
    const label = gateName(g.type), v = own(g.type);
    // cold test 15 M6: a check whose record names no value says the rule it was judged by ('Readiness minimum: OK, a
    // readiness of at least 80'), never a bare OK
    if (v) {
      const c = { ...checkOf(v, q, prose, label), gate: g.type }, r = ruleForChange(g.rule ?? '', g.min);
      const facts = g.type === 'readiness' && g.min != null && g.has != null ? `needs ${g.min}, has ${g.has}` : '';
      return c.measured == null && !c.why && (facts || r) && c.tri !== "Can't tell" ? { ...c, why: facts || lower(r), text: `${c.text}, ${facts || lower(r)}` } : c;
    }
    // a gate no Stage on the step runs has never judged anything: it reads not run yet, never OK (unified audit round 1,
    // U11, RC10), and it holds nothing
    if (g.stages === 0) return { gate: g.type, label, tri: "Can't tell", state: 'unknown', text: `${label}: not run yet, no Stage on this step runs it`, why: 'not run yet, no Stage on this step runs it', said: 'not run yet', step: true, notRun: true };
    const wait = g.type === 'person' && g.state === 'holding', tri = wait ? "Can't tell" : stateTri(g.state);
    const rule = ruleForChange(g.rule ?? '', g.min);
    // the error budget this change's Stage read reads as its value against the threshold (cold test 9 B1)
    const min = g.type === 'budget' ? num(rule.match(/(\d+)%/)?.[1]) : null;
    // step: the step's state, the fleet's across its Stages, with no verdict of this change
    if (min != null && g.measured != null) {
      const { sentence, ...rec } = budgetRecord(g.measured ?? null, min);
      return { gate: g.type, label, ...rec, text: `${label}: ${sentence}${rec.tri === "Can't tell" ? HOLDS : ''}`, why: lower(sentence), said: sentence, step: true };
    }
    // cold test 14 C14 and 16 C4: one gate renderer shows the value, the threshold and why it passed: a vulnerability check
    // that passes while the service has open findings says what is open and what it blocks on ("1 high open, blocks only on
    // critical"); a readiness check what the step needs against what the service has ("needs 80, has 85")
    const sev = (['critical', 'high', 'medium', 'low', 'unknown'] as const).filter((k) => g.openBy?.[k]);
    const at = rule.match(/at or above (\w+)/)?.[1] ?? 'critical';
    const below = g.type === 'vuln' && tri === 'OK' && (sev.length || g.open) ? `${sev.length ? andWords(sev.map((k) => `${g.openBy![k]} ${k}`)) : `${g.open}`} open, blocks only on ${at}` : '';
    const rdy = g.type === 'readiness' && g.min != null && g.has != null ? `needs ${g.min}, has ${g.has}` : '';
    const why = (below || rdy ? [below || rdy] : [rule ? lower(rule) : '']).filter(Boolean).join('; ');
    return { gate: g.type, label, tri, state: wait ? 'waiting' : TRI_STATE[tri], text: `${label}: ${wait ? 'waits for a person' : tri}${why ? ', ' + why : ''}${!wait && tri === "Can't tell" ? HOLDS : ''}`, step: true, ...(wait ? { wait } : {}), ...(why ? { why } : {}) };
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
  cs.some((c) => c.tri === 'Problem') ? 'warn' : cs.some((c) => c.wait) ? 'wait' : cs.some((c) => c.tri !== 'OK' && !c.notRun) ? 'unknown' : 'ok'; // a gate not run yet holds nothing (U11)
// The gates of a change in words, from their records (cold test 9 B1): a gate that does not pass is named first, then a
// person's approval it waits for, one Pacto cannot tell and one a person accepted (never counted as a pass). The service's
// strip, the Next line and the Stage say it this way, so no page says '6 checks pass' over an accepted or failing gate.
export function gatesSaid(cs: readonly Check[]): string {
  // a gate no Stage on the step runs yet is not run yet (U11, RC10), never one Pacto cannot tell; the strip names the gates
  // a person acts on (failing, accepted) and counts the rest, whose names sit in its title, so the chip stays one line
  const by = (st: GateState) => cs.filter((c) => !c.notRun && stateOf(c) === st);
  const fail = by('fail'), wait = by('waiting'), unk = by('unknown'), acc = by('accepted'), pass = by('pass'), notRun = cs.filter((c) => c.notRun);
  const n = cs.length, names = (xs: Check[]) => xs.map((c) => c.label).join(', ');
  const parts = [
    ...(fail.length ? [`${fail.length} ${fail.length === 1 ? 'does' : 'do'} not pass (${names(fail)})`] : []),
    ...(wait.length ? [`${wait.length === 1 ? 'one waits' : `${wait.length} wait`} for a person`] : []),
    ...(unk.length ? [`${unk.length} Pacto cannot tell`] : []),
    ...(notRun.length ? [`${notRun.length} ${notRun.length === 1 ? 'has' : 'have'} not run yet`] : []),
    ...(acc.length ? [`${acc.length} accepted${acc[0].by ? ' by ' + acc[0].by : ''} (${names(acc)})`] : []),
  ];
  if (!parts.length) return `${n} ${n === 1 ? 'check passes' : 'checks pass'}`;
  return `${n} ${n === 1 ? 'check' : 'checks'}: ${[...parts, ...(pass.length ? [`${pass.length} ${pass.length === 1 ? 'passes' : 'pass'}`] : [])].join(', ')}`;
}
