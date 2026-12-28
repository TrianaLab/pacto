// The ax lane's reads (unified audit round 6, lane ax; RC03 RC13 RC33): every read the Audit log, History, Metrics, the
// run records, Changes and the Data sources views make goes through here, so no page outside data/ talks to the raw
// client (facts.arch.test.ts 'raw'). The reads below are the ones only these views make; the rest are the data layer's
// own selectors and words, named here once for them.
import { api } from '../../../lib/api.ts';

// readLogs: the newest log lines of one service's workload in one namespace
export const readLogs = (ns: string, svc: string) => api.deliveryLogs(ns, svc);
// readEntityDetail: one entity's page answer (a revision's, for the compare view)
export const readEntityDetail = (...a: Parameters<typeof api.fleetEntityDetail>) => api.fleetEntityDetail(...a);
// readBlock: one block (its document, or the detail asked: install, code)
export const readBlock = (q: Parameters<typeof api.blockGet>[0]) => api.blockGet(q);
// listBlocks: the blocks of one kind, or every object Pacto touches (touched)
export const listBlocks = (q: Parameters<typeof api.blockList>[0]) => api.blockList(q);
// planBlock: the server's plan of a change before anything is written
export const planBlock = (c: Parameters<typeof api.blockPlan>[0]) => api.blockPlan(c);
export type LogsAnswer = Awaited<ReturnType<typeof api.deliveryLogs>>;

export { AUD_SIGS, AUD_SEARCH_COVERS, actionWords, actorShort, audOutcome, audKind, audObjHref, audObject, audSigOf, audVer, audWhen, audWhere, chainObjs, kindWord, onBehalf, outsidePlan, proposalHref, readAuditAbout, auditAboutFilters, sameDecision, type ChainObj } from '../api/audit.ts';
export { AUD_FILTERS, AUD_KEYS, AUD_PER, AUD_RANGES, COST_BY, ENV_UNKNOWN, KIND_OF, METRICS, RUN_PER, SRC_GROUPS, auditFilters, auditQuery, clusterMembers, costBy, costMonthSaid, costWindow, crossplaneBare, exportAudit, foundClusters, readAudit, readAuditPage, readAuditWide, readClusterInstall, readCost, readEvidence, readRuns, readSources, readStats, scopeLifted, srcGap, srcModel, verifyAudit, windowOf, windowSince, windowWords, type AudFilter, type AuditEvent, type AuditPage, type Cost, type Metric, type RunRecord, type SrcData, type SrcInst, type SrcKind, type Stats, type StatsRecords } from '../api/ops.ts';
export { audAbout, loadCluster, serviceCode, type Aud } from '../api/entity.ts';
export { COMPARE_VIEW, compareHref, compareToken, remember, suggest, suggestNow, tallyOf, verdictOf, type Consumer, type EventKind, type HistoryRead, type Rev, type Suggestion, type Svc, type Tally } from '../api/changes.ts';
export { readClusters, readTeams } from '../api/fleet.ts';
export { fleetMapRead } from '../api/map.ts';
export { reposOf, scopeQuery, type ReposAnswer } from '../api/home.ts';
export { keyName } from '../api/findings.ts';
export { accountOf, withAccount } from '../api/identity.ts';
export { ageWords, reasonWords } from '../api/vulns.ts';
export { clusterRows, foundOf } from '../api/sources.ts';
export { callerWord, planWord } from '../api/arrives.ts';
