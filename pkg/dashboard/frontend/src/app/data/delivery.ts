// The delivery and operations facts (unified audit round 6, lane sources): the one selector surface the delivery views,
// the Stage page, the operations group and the data box read. Each read below is cached per snapshot in its read module
// (data/core.ts), so every surface asks the server once; views import their facts here, never the read modules or the
// raw client (facts.arch.test.ts, rule raw). A read the server answers for one call (a plan, an undo plan, an operation)
// goes through readOnce, the cached ask, so a dialog and the page behind it read one answer.
import { ask } from './core.ts';
// the ladders, the changes moving on them, today's work, the newest versions and the refusals
export { DLV_PART, PUB_PER, decisionChecklist, historyOf, holdWhy, lastModel, outcomeTone, pactoLine, pullRef, readCaller, readModel, readPublished, readRefusals, readToday, rejectNotes, runWord, stageExists, takeFocus, toYaml } from './api/delivery.ts';
export type { DecisionM, DeliveryPublished, DlvModel, Gate, Rung, Tok, Target, Ladder, Temp, StageM, NeedsYou, ClusterLabels } from './api/delivery.ts';
export { readDecision, readStage } from './api/decision.ts';
// the platform map and its editor (the one draft of the map a person edits before Review and publish)
export { blockFor, edAddEnvFrom, edDeleteEnv, edDeleteLadder, edDiff, edDropGate, edGraph, edLadderPath, edLadderRule, edLimit, edLoad, edMaxLifetime, edPlace, edRenameEnv, edRenameLadder, edRetireEnv, edRetireLadder, edRunsOn, edSave, edTryPath, edUnplace, gateEdit, gateLift, limitOf, limitWords, plcName, readClusterLabels, readClusterNames, readEnvOfferings, readMap, selMatch, slugName } from './api/arrives.ts';
export type { EdDraft, EdErr, EdRule, EditRule, LimKey, PlatformMap } from './api/arrives.ts';
export { NEW_RULE, approversOf, checkKinds, edCheck, edInsertStep, effectiveOf, envNameCheck, followsLine, ruleErr } from './api/build.ts';
export { ageWords, vulnRuleWords } from './api/vulns.ts';
// the Audit log's page of one object, the Stage operations and what each says
export { AUD_PER, STAGE_OPS_SAID, auditQuery, readAuditPage } from './api/ops.ts';
export { DAY2, ON_BOX, opApplies, stageOps, stageRelease, type StageState } from './stageOps.ts';
// the object a page names, its detail, its drawing, and the fleet's teams, environments and clusters
export { detail, loadIso, resolve } from './api/entity.ts';
export { readClusters, readEnvironments, readTeams } from './api/fleet.ts';
// a data box: its backups, restores and what a restore would start from
export { NO_PIT, addBackupHref, backupKind, boxWord, bucketHref, opBlocked, perEnvironment, pitDefault, recoveryOf, restoreChoices, restoreImpact, restoreRuns, runsIn, runsOf, runTally, showsBackups, storeStatus, type Backups, type DataBox, type Recovery } from './api/databox.ts';
export { isServiceDetail, type DeliveryPlan } from '../../lib/api.ts';

// readOnce: a one-call server read (a plan, an undo plan, an operation, a team, a data box's backups), cached per
// snapshot like every read, so the page and its dialog read one answer and a write (forget) reads it again
export const readOnce = ask;
// what a Stage's operations read about it (replicas, quota, point-in-time window)
export type Day2Facts = Awaited<ReturnType<typeof import('../../lib/api.ts').api.deliveryDay2Facts>>;
