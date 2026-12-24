// The delivery and operations facts (unified audit round 6, lane sources): the one selector surface the delivery views,
// the Stage page, the operations group and the data box read. Each read below is cached per snapshot in its read module
// (data/core.ts), so every surface asks the server once; views import their facts here, never the read modules or the
// raw client (facts.arch.test.ts, rule raw). A read the server answers for one call (a plan, an undo plan, an operation)
// goes through readOnce, the cached ask, so a dialog and the page behind it read one answer.
import { ask } from './core.ts';
// the ladders, the changes moving on them, today's work, the newest versions and the refusals
export { DLV_PART, PUB_PER, historyOf, holdWhy, lastModel, outcomeTone, pactoLine, pullRef, readCaller, readModel, readPublished, readRefusals, readToday, rejectNotes, runWord, stageExists, takeFocus, toYaml } from './api/delivery.ts';
export type { DecisionM, DeliveryPublished, DlvModel, Gate, Rung, Tok, Target, Ladder, Temp, StageM, NeedsYou, ClusterLabels } from './api/delivery.ts';
export { readDecision, readStage } from './api/decision.ts';
// the path to production as the server evaluates it, once per step and candidate (RC10)
export { readSteps, readStepOf, stepInto, checksOf, stepCount, stepSaid, stepKey, stepOfStage, stepHoldSaid, stepHeld } from './api/steps.ts';
export type { StepEvaluation } from './api/steps.ts';
// the platform map and its editor (the one draft of the map a person edits before Review and publish)
export { blockFor, edAddEnvFrom, edDeleteEnv, edDeleteLadder, edDiff, edDropGate, edGraph, edLadderPath, edLadderRule, edLimit, edLoad, edMaxLifetime, edPlace, edRenameEnv, edRenameLadder, edRetireEnv, edRetireLadder, edRunsOn, edSave, edTryPath, edUnplace, gateEdit, gateLift, limitOf, limitWords, plcName, readClusterLabels, readClusterNames, readEnvOfferings, readMap, selMatch, selOf, slugName } from './api/arrives.ts';
export type { EdDraft, EdErr, EdRule, EditRule, LimKey, PlatformMap } from './api/arrives.ts';
export { NEW_RULE, approversOf, checkKinds, edCheck, edInsertStep, effectiveOf, envNameCheck, followsLine, ruleErr } from './api/build.ts';
export { ageWords, vulnRuleWords } from './api/vulns.ts';
// the Audit log's page of one object, the Stage operations and what each says
export { AUD_PER, STAGE_OPS_SAID, auditQuery, readAuditPage } from './api/ops.ts';
export { DAY2, ON_BOX, opApplies, stageOps, stageRelease, type StageState } from './stageOps.ts';
// the object a page names, its detail, its drawing, and the fleet's teams, environments and clusters
export { detail, loadIso, resolve } from './api/entity.ts';
export { readClusters, readEnvironments, readTeams } from './api/fleet.ts';
// problemsOf lives here, never in data/facts.ts: kit/kit.ts and the boot import facts.ts, and Home's read (api/home.ts,
// with the entity read it pulls) would land in the first load (TestFirstLoadBudget)
export { problemsOf } from './api/home.ts';
// a data box: its backups, restores and what a restore would start from
export { NO_PIT, addBackupHref, backupKind, boxWord, bucketHref, opBlocked, perEnvironment, pitDefault, recoveryOf, restoreChoices, restoreImpact, restoreRuns, runsIn, runsOf, runTally, showsBackups, storeStatus, type Backups, type DataBox, type Recovery } from './api/databox.ts';
export { isServiceDetail, type DeliveryPlan } from '../../lib/api.ts';

// readOnce: a one-call server read (a plan, an undo plan, an operation, a team, a data box's backups), cached per
// snapshot like every read, so the page and its dialog read one answer and a write (forget) reads it again
export const readOnce = ask;
// what a Stage's operations read about it (replicas, quota, point-in-time window)
export type Day2Facts = Awaited<ReturnType<typeof import('../../lib/api.ts').api.deliveryDay2Facts>>;

// ── The delivery figures (R6-04, RC12): every count a delivery surface shows, computed here from the one read, each with its
// unit, so a station, its list row, its panel and its hover count one thing the same way. Views never count rows themselves.
type EnvLike = { st?: string };
type RungLike = { envs?: readonly EnvLike[] | null; svcs?: readonly string[] | null };
// a station: its targets, those to look at (held or unknown) and its Stages
export const rungFigs = (r: RungLike) => ({ targets: r.envs?.length ?? 0, attention: (r.envs ?? []).filter((e) => e.st === 'held' || e.st === 'unknown').length, stages: r.svcs?.length ?? 0 });
// the temporary environments: all, expiring within a day, expired
export const tempFigs = (temp: readonly { expired?: boolean; expires?: string }[], now = Date.now()) => ({ total: temp.length, soon: temp.filter((e) => !e.expired && !!e.expires && Date.parse(e.expires) - now <= 864e5).length, gone: temp.filter((e) => e.expired).length });
// the changes of one ladder on the map
export const ladderChanges = (toks: readonly { lad?: string }[], lid: string) => toks.filter((t) => t.lad === lid).length;
// a Stage's promotions: all, and those that failed or were refused
export const histFigs = <O>(hist: readonly { outcome: O }[], tone: (o: O) => string) => ({ total: hist.length, failed: hist.filter((h) => tone(h.outcome) === 'err').length });
// a list's rows as its heading counts them: the server's total when it pages, else every row it answered
export const rowsFig = (rows: readonly unknown[] | null | undefined, total?: number | null) => total ?? rows?.length ?? 0;

// ── The state words of a delivery record (R6-03, RC06): what a phase or a status means, decided here once, so no view
// infers one state from another
export const opHeld = (x: { phase?: string }) => x.phase === 'Held';
export const runOk = (r: { status?: string }) => r.status === 'succeeded';
export const gateHolding = (x: { state?: string }) => x.state === 'holding';
export const gateUnknown = (x: { state?: string }) => x.state === 'unknown';
// a request on a data box still on its way (provisioning, requested, deleting)
export const requestMoving = (p: { phase?: string }) => p.phase === 'Provisioning' || p.phase === 'Requested' || p.phase === 'Deleting';
// the clusters an environment runs on in a draft: the published placements it keeps, plus those the draft adds
export const placedFig = (places: readonly string[], unplace: readonly string[], add: readonly unknown[], plc: (t: string) => string) => places.filter((t) => !unplace.includes(plc(t))).length + add.length;
// a data box's run in one environment reads as a problem
export const runProblem = (r: { phase?: string }) => r.phase === 'Problem';
// a data box's run Pacto has no provider report of yet, and one whose service arrives there later
export const runUnreported = (r: { phase?: string }) => r.phase === 'unreported';
export const runArrives = (r: { phase?: string }) => r.phase === 'arrives';
// a plan's verdicts: one a person must answer (Unknown with a cited rule holds the operation), and the failing ones
type Verdicts = { verdicts?: readonly { result?: string; citation?: { code?: string } | null }[] | null } | null | undefined;
export const planHeld = (p: Verdicts) => (p?.verdicts ?? []).some((v) => v.result === 'Unknown' && !!v.citation?.code);
export const planFailed = <V extends { result?: string }>(p: { verdicts?: readonly V[] | null } | null | undefined): V[] => (p?.verdicts ?? []).filter((v) => v.result === 'Fail');
// the changes waiting at the gate of step a → b on ladder lid (k: b's index): a change of a ladder that does not take the
// step counts on the first ladder (own[0]) that does; waitingOnStep is every change waiting there, whatever its ladder
export const waitingAt = (toks: readonly { k?: number; at?: string; from?: string | null; lad?: string | null }[], k: number | undefined, own: readonly { id: string }[], lid: string, a: string) =>
  toks.filter((t) => t.k === k && t.at === 'c' && t.from === a && (t.lad === lid || (lid === own[0]?.id && !own.some((o) => o.id === t.lad)))).length;
export const waitingOnStep = (toks: readonly { k?: number; at?: string; from?: string | null }[], k: number | undefined, a: string) => toks.filter((t) => t.k === k && t.at === 'c' && t.from === a).length;
