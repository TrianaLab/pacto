// The flows' reads (unified audit round 6, lane flows; RC03 RC51): every read a write flow, wizard or form of Build,
// Settings, the catalog and the cluster and source forms makes goes through here, so no page outside data/ talks to the
// raw client (facts.arch.test.ts 'raw'). The reads below are the ones only the flows make; the rest are the data layer's
// own selectors, named here once for the flows.
import { api, type BlockChangeBody, type FieldCheckBody } from '../../../lib/api.ts';

// readBlock: one block (its document, or the detail asked: input_schema, setup)
export const readBlock = (q: Parameters<typeof api.blockGet>[0]) => api.blockGet(q);
// listBlocks: the blocks of one kind, matching q
export const listBlocks = (q: Parameters<typeof api.blockList>[0]) => api.blockList(q);
// planChange: the server's plan of a change before anything is written; a proposal plans as a draft for the owning team
export const planChange = (c: BlockChangeBody, proposing = false) => (proposing ? api.blockDraftAskPlan(c) : api.blockPlan(c));
// checkField (R15-forms): one value judged by a server field rule (POST /api/field-check: a name, a reason, a selector)
export const checkField = (body: FieldCheckBody) => api.fieldCheck(body);
// The newest settings declaration's values, which a form reads to state its rule before anything is typed (R7-30, R15-09:
// the plan check judges against the same declaration); null when it cannot be read
type SettingsValues = { sources?: { allowedHosts?: string[] }; delivery?: { gates?: { providers?: { name?: string }[] } } };
const readSettingsValues = () => api.blockList({ kind: 'settings', pageSize: 1 }).then((l) => ((l.blocks?.[0] as { values?: SettingsValues } | undefined)?.values ?? null), () => null);
// readAllowedHosts: the hosts a data source URL may name (sources.allowedHosts)
export const readAllowedHosts = () => readSettingsValues().then((v) => { const h = v?.sources?.allowedHosts; return Array.isArray(h) ? h : v ? [] : null; });
// readGateProviders: the providers an external gate or an error budget may name (delivery.gates.providers)
export const readGateProviders = () => readSettingsValues().then((v) => (v ? (v.delivery?.gates?.providers ?? []).map((p) => p.name ?? '').filter(Boolean) : null));
// readInbox: the delivery inbox (the path to production's ladder)
export const readInbox = (q: Parameters<typeof api.deliveryInbox>[0]) => api.deliveryInbox(q);

export { svcOf, itemPk } from '../api/findings.ts';
export { problemsOf } from '../api/home.ts';
export { type ProductAttentionList, type BlockDetail, type BlockChangeBody, type BlockPlan, type DeliveryInbox, type RepositoryEntityDetail, type ProductAffected } from '../../../lib/api.ts';
export { edLoad, edSave, edGraph, edNewLadder, edAskedDraft, edDiff, availIn, edAvail, type EdDraft, type PlatformMap, CF_STEPS, cfHref, cfDraftFor, slugName, CF_KINDS, cfKind, cfLoad, cfSave, cfKept, cfNew, cfFound, cfPickKey, cfStarters, cfTabs, cfStepOf, cfIfaces, cfOwnPick, cfChartPick, offerAcceptHref, cfRunPick, cfChange, cfYaml, type CfPick, type Release, repoPath, type RegistryData, type Repo, type RepoEvents, type Runs, callerWord, planWord, repoRows, badgeLine, CALLER_NEXT, readSettingsDecl, installSettingsActs, goalOf, readMap, readBuildPage, readCreatePage, readRegistryPage, readSettingsPage, readVulnPage, readRepoPage, fromStarter, STARTER_LABEL, cfAcceptHref, followsWords, starterNote } from '../api/arrives.ts';
export { type Catalog, isDeclared, type FoundCatalog, catalogWithFacts, offeringPage, goldenPathPage, myServices, type Off, sigWord, type GoldenPathPage, type InferredGoldenPath, offeringCode, offeringOwner, offeringDecides, requestHref, requestResultHref, usedByText, withFacts, worksIn, worksInText, type OfferingPage, offeringFacts, factsOf, teamOf, LIMIT, type Facts, REQUEST_STATES, requestAt, producesSecret, familyOf, type RequestStatus, requestablePage, requestStatus, myRequests, offeringRowsOf, goldenRowsOf, rowsRead } from '../api/offerings.ts';
export { ladderHrefOf, type Ladder, type MapLadder, type Rung, toYaml } from '../api/delivery.ts';
export { readInterfaces, interfaceStart, type Iface, type AdapterChoice, confOf, confWords, providedBy, kindLabel, type Implementation, type Provided, settingsWords, facetsOf, groupsOf, famLabel, readCanonical } from '../api/canonical.ts';
export { revOf, perService, type AffectedItem, ageWords, type VGate, vFacts, vLine, nOf, type VFacts, found, pkgOf, whereOf, reasonWords, scanAge, sevWords, scanAgeWords } from '../api/vulns.ts';
export { kindWord } from '../api/audit.ts';
export { SETG, SETI, setMatch, setValuesOf, setShow, setYaml, fieldMap, restOf, versionOf, valueAt, diffOf, type SetItem, type SetDecl, type BlockView } from '../api/settings.ts';
export { type Aud, loadIso, platformOrder } from '../api/entity.ts';
export { knownAccounts, accountWords, type KnownAccount } from '../api/identity.ts';
export { boxesOf, routesOf } from '../api/databox.ts';
export { foundClusters, clusterMembers, clusterName, type readSources } from '../api/ops.ts';
export { draftHref, readDrafts } from '../api/drafts.ts';
// #452 composable blocks: who may send to a service, the asks for access, a provision grouped under its heads
export { servingServices, askForAccess, accessAsks, keyLabel, domainLabels, type AccessNext, type Ask } from '../api/access.ts';
export { provisionGroups, configTitles } from '../api/composed.ts';
export { platformFields } from '../api/canonical.ts';
