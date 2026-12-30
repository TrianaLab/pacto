// The delivery and operations facts (unified audit round 6, lane sources): the one selector surface the delivery views,
// the Stage page, the operations group and the data box read. Each read below is cached per snapshot in its read module
// (data/core.ts), so every surface asks the server once; views import their facts here, never the read modules or the
// raw client (facts.arch.test.ts, rule raw). A read the server answers for one call (a plan, an undo plan, an operation)
// goes through readOnce, the cached ask, so a dialog and the page behind it read one answer.
import { ask } from './core.ts';
import { fails } from './status.ts';
import { is } from './states.ts';
// the ladders, the changes moving on them, today's work, the newest versions and the refusals
export { byGroup, DLV_PART, PUB_PER, lastModel, outcomeTone, pactoLine, pullRef, readCaller, readModel, readPublished, readRefusals, readToday, rejectNotes, acceptedUnknowns, runWord, stageExists, stepGates, knownGates, gatesOfStep, gatesSaid, takeFocus, toYaml, ruleWords, ruleSaid, type RuleWords } from './api/delivery.ts';
export type { DecisionM, DeliveryPublished, DlvModel, Gate, StepGatesRead, Rung, Tok, Target, Ladder, Temp, StageM, NeedsYou, ClusterLabels } from './api/delivery.ts';
export { readDecision, readStage } from './api/decision.ts';
// the path to production as the server evaluates it, once per step and candidate (RC10)
export { readSteps, readStepOf, stepInto, checksOf, stepSaid, stepKey, stepOfStage, stepHoldSaid, stepHeld } from './api/steps.ts';
export type { StepEvaluation } from './api/steps.ts';
// the platform map and its editor (the one draft of the map a person edits before Review and publish)
export { blockFor, edAddEnvFrom, edDeleteEnv, edDeleteLadder, edDiff, edDropGate, edGraph, edLadderPath, edLadderRule, edLimit, edLoad, edMaxLifetime, edPlace, edRenameEnv, edRenameLadder, edRetireEnv, edRetireLadder, edRunsOn, edSave, edUnplace, gateEdit, gateLift, limitOf, limitWords, mapRefusals, plcName, readClusterLabels, readClusterNames, readEnvOfferings, readMap, selMatch, selOf, slugName } from './api/arrives.ts';
export type { EdDraft, EdRule, EditRule, LimKey, PlatformMap } from './api/arrives.ts';
export { NEW_RULE, approversOf, checkKinds, edCheck, edInsertStep, effectiveOf, envNameCheck, followsLine, ruleValues, checkBlockName, type MapStepGate } from './api/build.ts';
export { vulnWords, sevWords, scanAgeWords } from './api/vulns.ts';
// the Audit log's page of one object, the Stage operations and what each says
export { AUD_PER, STAGE_OPS_SAID, auditQuery, readAuditPage } from './api/ops.ts';
export { DAY2, ON_BOX, opApplies, stageOps, stageRelease, stageStateOf, type StageState } from './stageOps.ts';
// the object a page names, its detail, its drawing, and the fleet's teams, environments and clusters
export { detail, loadIso, resolve } from './api/entity.ts';
export { readClusters, readEnvironments, readTeams } from './api/fleet.ts';
// problemsOf lives here, never in data/facts.ts: kit/kit.ts and the boot import facts.ts, and Home's read (api/home.ts,
// with the entity read it pulls) would land in the first load (TestFirstLoadBudget)
export { problemsOf } from './api/home.ts';
// a data box: its backups, restores and what a restore would start from
export { NO_PIT, addBackupHref, backupKind, boxWord, bucketHref, opBlocked, perEnvironment, pitDefault, recoveryOf, restoreChoices, restoreImpact, restoreRuns, runsIn, runsOf, showsBackups, storeStatus, type Backups, type DataBox, type Recovery } from './api/databox.ts';
export { isServiceDetail, type DeliveryPlan } from '../../lib/api.ts';

// readOnce: a one-call server read (a plan, an undo plan, an operation, a team, a data box's backups), cached per
// snapshot like every read, so the page and its dialog read one answer and a write (forget) reads it again
export const readOnce = ask;
// what a Stage's operations read about it (replicas, quota, point-in-time window)
export type Day2Facts = Awaited<ReturnType<typeof import('../../lib/api.ts').api.deliveryDay2Facts>>;

// ── The delivery figures (R6-04, RC12; convergence round 2, item 16): every count a delivery surface shows is served by
// pkg/facts (environment.attention, delivery.temporary*, stage.promotions*, step.waiting, gate.holdsNow) and read with
// fact(); nothing here counts the delivery read's rows.

// ── The state words of a delivery record (R6-03, RC06): what a phase or a status means, decided here once, so no view
// infers one state from another
export { opHeld } from './write.ts';
export { runOk, runArrives } from './builder/states.ts';
export const gateHolding = (x: { state?: string }) => is('gate.state', x.state, 'holding');
export const gateUnknown = (x: { state?: string }) => is('gate.state', x.state, 'unknown');
// a request on a data box still on its way (provisioning, requested, deleting)
export const requestMoving = (p: { phase?: string }) => is('provisioning.phase', p.phase, 'moving');
// the clusters an environment runs on in a draft: the published placements it keeps, plus those the draft adds
// a data box's run in one environment reads as a problem
export const runProblem = (r: { phase?: string }) => is('provisioning.phase', r.phase, 'problem');
// a data box's run Pacto has no provider report of yet, and one whose service arrives there later
export const runUnreported = (r: { phase?: string }) => is('provisioning.phase', r.phase, 'unreported');
// R9-05: whether Emergency access is off in the newest settings version (its send's off)
export { breakGlassOff } from './api/arrives.ts';
// the team that owns a service as the fleet names it (a temporary environment's Review and publish asks it)
export { ownerOfService } from './api/home.ts';
