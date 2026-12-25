// The verdict source (#600 M16 phase 1): one evaluation of findings and release checks for a service, a Stage or a
// decision. Every page that names a finding or a check reads it from here, so a finding has one name and one result
// everywhere (Home, the service, the Why? drawer, the Stage) and a decision's checklist is the confirm step's checklist.
// Pure: the data layer hands it what it read.
import { humanText } from '../kit/human.ts';
import { fails, passes } from './status.ts';
export { fails, passes };
import type { ProductAttentionList } from '../../lib/api.ts';
import { DIM, FAMILY, itemPk, svcOf, findingName } from './api/findings.ts';
import { GATE_ID, gateName } from '../kit/vocab.ts';
import { fact, type Fact } from './fact.svelte.ts';

type AttItem = NonNullable<ProductAttentionList['items']>[number];

// The three results a person reads: OK, Problem or Can't tell. Unknown is never positive and never a problem.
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
// (convergence round 2, item 13) a gate's evaluation (its result, measured value, threshold, whether it blocks) is the
// server's one evaluation per step and candidate (GET /api/delivery/steps, pkg/facts step.*); this module words it only.
// The vulnerability facts of a version, as the operation stores them:
export const SEVS = ['critical', 'high', 'medium', 'low', 'unknown'] as const;
export type Sev = (typeof SEVS)[number];
export type SevCounts = Partial<Record<Sev, number>>;
// version: the version the facts are of; status and reason: its scan state (vuln.Summary); open: its open findings by
// severity; other: the service's running version and its open findings, when it is a different version
export type VulnFacts = { version?: string; status?: string; reason?: string; open?: SevCounts | null; other?: { version: string; open: SevCounts } | null };
const GATE_DIMS: Record<string, string> = { 'pacto.readiness': 'readiness', 'pacto.runtime': 'runtime', 'pacto.contract': 'contract', 'pacto.health': 'health' };
export const gateDim = (gate: string) => GATE_DIMS[gate] ?? '';
// a gate's id in words: pacto.provisionTarget is the "provision target" gate
export const gateWords = (g: string) => g.replace(/^pacto\./, '').replace(/^errorbudget$/, 'error budget').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase();
// a promoter's question in words: a digest reads as the version (ver) and a gate id as its name, so
// 'pacto.errorbudget: 12% left' reads 'Error budget: 12% left'
export const questionWords = (q: string, ver = '') => q.replace(/sha256:[0-9a-f]{6,}/g, ver || 'this artifact')
  .replace(new RegExp(GATE_ID, 'g'), (_, g: string, at: number) => { const w = gateWords(g); return at === 0 || /[.?!]\s*$/.test(q.slice(0, at)) ? w[0].toUpperCase() + w.slice(1) : w; });
export const gateLabel = (g: string) => { const w = gateWords(g); return w[0].toUpperCase() + w.slice(1); };
// The release checks on a step (#600 M16 phase 5, convergence round 2 item 13): a check is the platform's when the platform
// map's YAML declares its gate block on the step; any other is one the services' Stages added (Gate.platform). Soak and
// verify judge a release after it lands, so they are no release check: they are listed apart (after). Their counts are
// served (pkg/facts ladder.checks*, step.checks*); splitChecks only partitions the rows a step draws, one gate per name.
export const AFTER_RELEASE = ['soak', 'verify'];
// R6-02 (RC03): a gate the reader's draft of the platform map adds (edGraph marks it 'draft, not published yet') is
// proposed, never live: it is listed apart, named, and never counted as a gate on the way in until it is published
export const PROPOSED_STATE = 'draft, not published yet';
export const proposedGate = (g: { state?: string }) => g.state === PROPOSED_STATE;
export function splitChecks<G extends { type?: string; block?: string; stages?: number; platform?: boolean; state?: string }>(gs: readonly G[]): { platform: G[]; services: G[]; after: G[]; proposed: G[] } {
  const pre = gs.filter((g) => !AFTER_RELEASE.includes(g.type ?? '') && !proposedGate(g));
  const svc = (g: G) => !(g.platform ?? !!g.block);
  // one gate per name, as changeGates draws its rows: two gate types a change reads as one gate (waves and an error budget,
  // both Progressive rollout) are one row, the platform's first
  const seen = new Set<string>();
  const once = (g: G) => { const n = gateName(g.type ?? ''); if (seen.has(n)) return false; seen.add(n); return true; };
  const platform = pre.filter((g) => !svc(g)).filter(once);
  return { platform, services: pre.filter(svc).filter(once), after: gs.filter((g) => AFTER_RELEASE.includes(g.type ?? '')), proposed: gs.filter(proposedGate) };
}
// a step's served check counts in words: '6 platform gates + 1 added by services', with the proposed gates of the reader's
// own draft named (a draft is this browser's, never counted): p and v are the served platform and services facts
export type CheckCount = { all: Fact | null; platform: Fact | null; services: Fact | null; text: string; said: string };
// all: the served total of the step's checks (ladder.checks, step.checks), never a sum of its parts
export function checkCountOf(all: Fact | null, p: Fact | null, v: Fact | null, proposed: readonly string[] = []): CheckCount {
  const n = (f: Fact | null) => (!f ? '…' : !f.known ? 'unknown' : String(f.total));
  const total = n(all);
  const base = !v?.total ? `${n(p)} platform ${p?.total === 1 ? 'gate' : 'gates'}` : p?.total ? `${n(p)} platform ${p.total === 1 ? 'gate' : 'gates'} + ${n(v)} added by services` : `${n(v)} ${v.total === 1 ? 'gate' : 'gates'} added by services`;
  return { all, platform: p, services: v, text: total, said: proposed.length ? `${base}; proposed and not published yet: ${proposed.join(', ')}` : base };
}
// ladderChecks: the served counts of one ladder step on the map (object <ladder>/<from>><to>)
export const ladderChecks = (ladder: string, from: string, to: string, proposed: readonly string[] = []): CheckCount => {
  const o = { object: `${ladder}/${from}>${to}` };
  return checkCountOf(fact('ladder.checks', o), fact('ladder.checksPlatform', o), fact('ladder.checksServices', o), proposed);
};
// stepChecks: the served counts, results and tone of one service's step into env (pkg/facts step.*, over GET
// /api/delivery/steps): every figure the strip, the Next line, the Stage and the decision page say about its gates
export type StepFacts = Record<'checks' | 'platform' | 'services' | 'failing' | 'waiting' | 'unknown' | 'notRun' | 'accepted' | 'passing' | 'tone', Fact | null>;
export function stepChecks(svc: string, env: string): StepFacts {
  const o = { object: `${svc}/${env}` };
  return { checks: fact('step.checks', o), platform: fact('step.checksPlatform', o), services: fact('step.checksServices', o), failing: fact('step.checksFailing', o), waiting: fact('step.checksWaiting', o),
    unknown: fact('step.checksUnknown', o), notRun: fact('step.checksNotRun', o), accepted: fact('step.checksAccepted', o), passing: fact('step.checksPassing', o), tone: fact('step.tone', o) };
}
// the step's one tone, served: warn, wait, unknown or ok ('unknown' until it is read)
export const stepTone = (f: StepFacts): 'warn' | 'wait' | 'unknown' | 'ok' => ((f.tone?.rows?.[0] as 'warn' | 'wait' | 'unknown' | 'ok' | undefined) ?? 'unknown');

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
// whoApprovesSaid (R4-11, RC10): what Who approves leaves to a person once the step's gates are read, from the same
// checks the next-promotion line reads, so "Everything goes on its own" never sits beside a promotion that waits for an
// Approval gate. '' when no gate on the way in asks a person.
export function whoApprovesSaid(cs: readonly Check[], env: string): string {
  const person = cs.filter((c) => c.gate === 'person' && stateOf(c) !== 'none');
  return person.length ? `The ${person.map((c) => c.label).join(' and ')} gate on the way into ${env} still asks a person: Who approves decides what moves on its own past the gates, never past that one.` : '';
}
// The gates of a change in words, from the served step facts (cold test 9 B1, convergence round 2 item 13): a gate that
// does not pass is named first (the failing fact's rows are their names), then a person's approval it waits for, one Pacto
// cannot tell, one not run yet and one a person accepted (never counted as a pass). The strip, the Next line and the Stage
// say it this way, so no page says '6 checks pass' over an accepted or failing gate.
// short: the pill's form (cold test 18, R18-43), counts with no gate names, so the ladder keeps one row
export function gatesWords(f: StepFacts, short = false): string {
  const n = (x: Fact | null) => (x?.known ? x.total : 0);
  if (!f.checks) return '…';
  if (!f.checks.known) return 'its gates are unknown';
  const names = (x: Fact | null) => (short || !x?.rows?.length ? '' : ` (${x.rows.map(gateLabel).join(', ')})`);
  const fail = n(f.failing), wait = n(f.waiting), unk = n(f.unknown), notRun = n(f.notRun), acc = n(f.accepted), pass = n(f.passing), all = n(f.checks);
  const parts = [
    ...(fail ? [`${fail === 1 ? 'one does' : `${fail} do`} not pass${names(f.failing)}`] : []),
    ...(wait ? [`${wait === 1 ? 'one waits' : `${wait} wait`} for a person`] : []),
    ...(unk ? [`${unk} Pacto cannot tell`] : []),
    ...(notRun ? [`${notRun === 1 ? 'one has' : `${notRun} have`} not run yet`] : []),
    ...(acc ? [`${acc} accepted${names(f.accepted)}`] : []),
  ];
  if (!parts.length) return `${all} ${all === 1 ? 'check passes' : 'checks pass'}`;
  return `${all} ${all === 1 ? 'check' : 'checks'}: ${[...parts, ...(pass ? [pass === 1 ? 'one passes' : `${pass} pass`] : [])].join(', ')}`;
}

// R5-08 (RC65): the one four-state tally, served (pkg/facts drill.problems, .warnings, .cantTell, .suggestions over one
// drill, object checks:<service>:<dimension>), so Can't tell is never counted as failing or as OK; tallyWords says it:
// "2 problems, 1 warning, 6 Pacto can't tell"; an empty tally says nothing
export type DrillTally = Record<'problems' | 'warnings' | 'cantTell' | 'suggestions', Fact | null>;
export const drillTally = (object: string): DrillTally => ({ problems: fact('drill.problems', { object }), warnings: fact('drill.warnings', { object }), cantTell: fact('drill.cantTell', { object }), suggestions: fact('drill.suggestions', { object }) });
export function tallyWords(t: DrillTally): string {
  const n = (f: Fact | null, one: string, many: string) => (f?.known && f.total ? `${f.total} ${f.total === 1 ? one : many}` : '');
  return [n(t.problems, 'problem', 'problems'), n(t.warnings, 'warning', 'warnings'), t.cantTell?.known && t.cantTell.total ? `${t.cantTell.total} Pacto can't tell` : '', n(t.suggestions, 'suggestion', 'suggestions')].filter(Boolean).join(', ');
}
