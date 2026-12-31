// The builder's reads (unified audit round 7, lane builder; RC03 RC51): every read the service builder, the canvas, the
// drawings and the platform map editors make goes through here, so no page of theirs talks to the raw client
// (facts.arch.test.ts 'raw'). The reads below are the ones only the builder makes; the rest are the data layer's own
// selectors and words, named here once for the builder.
import { api, type BlockChangeBody } from '../../../lib/api.ts';

// planChange: the server's plan of one change before anything is written
export const planBlock = (c: BlockChangeBody) => api.blockPlan(c);
// readBlock: one block (its document, or the detail asked)
export const readBlock = (...a: Parameters<typeof api.blockGet>) => api.blockGet(...a);
// listBlocks: the blocks of one kind, matching q
export const listBlocks = (...a: Parameters<typeof api.blockList>) => api.blockList(...a);
// readConnection: what connecting two blocks wires (the env a consumer reads, the secret it mounts)
export const readConnection = (...a: Parameters<typeof api.blockConnection>) => api.blockConnection(...a);
// cold test 12 C2 and 16 C1, R15-fields: the TLS record What the app receives draws (its variables, its mount and the
// snippet) is the server's (pkg/prereq TLSOf on GET /api/block/connection, the record the WorkloadNeedsTls finding names)
export type ServedTls = NonNullable<Awaited<ReturnType<typeof api.blockConnection>>['tls']>[number];
// readAttachments: what may attach to a block, from the catalog's data
export const readAttachments = (...a: Parameters<typeof api.blockAttachments>) => api.blockAttachments(...a);
// readPreviewState: a temporary environment's state (its revisions and its end)
export const readPreviewState = (...a: Parameters<typeof api.blockPreviewState>) => api.blockPreviewState(...a);
// readBackups: a data box's backup runs
export const readBackups = (...a: Parameters<typeof api.fleetBackups>) => api.fleetBackups(...a);
// readEntities: the fleet's entities of some kinds
export const readEntities = (...a: Parameters<typeof api.fleetEntities>) => api.fleetEntities(...a);

export { type BlockChangeBody, type BlockPlan, type BlockPreview } from '../../../lib/api.ts';
export { byEnvOrder, type Gate, type ClusterLabels } from '../api/delivery.ts';
export { edAvail, edDiff, edLoad, edSave, availIn, mapYaml, ladderChange, cfAcceptHref, cfGoalHref, edGraph, edCode, edSaveCode, edKey, cfHref, STARTER, STARTER_SRC, STARTER_LABEL, fromStarter, readMap, edFrom, edPending, edAsked, mapChanges, mapRefusals, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, slugName, OCIOPS, type EdDraft, type PlatformMap } from '../api/arrives.ts';
export { myServices, catalogWithFacts, offeringFacts, withFacts, offeringOwner, catalog, movesSaid, inputSchemaOf, slotsOf, withEntries, usersOf, configsOf, checkValues, requestResultHref, requestEdit, type Catalog, type Off, type OfferingPage, type Gp, type Tune } from '../api/offerings.ts';
export { readCanonical, adapterChoices, bindingEdit, bindingValues, platformFields, providedBy, scopeWords, choiceWord, confWords, type CanonicalPage, type Iface, type AdapterChoice, type Binding, type Implementation } from '../api/canonical.ts';
export { knownAccounts, type KnownAccount } from '../api/identity.ts';
export { shareable, catalogLabel } from '../api/settings.ts';
export { readTeams } from '../api/fleet.ts';
export { loadIso, serviceNames, teamDomain, type ServiceModel, type ServiceNames } from '../api/entity.ts';
export { boxesOf, prereqsFor, portsOf, boxHref, gatewayFacts, declaredOf, storesOf, runPlate, carriedBetween, carriesLine, restoreAllows, addBackupHref, type Store, type BoxRun } from '../api/databox.ts';
export { gpExpansion, declareSeed, workloadOfKey, foundAdopts, type DeclareSeed, type FoundAdopt } from '../api/build.ts';
// R9-10 (RC46): a create flow's draft is keyed to the source it builds from
export { cfRepick, cfSource, cfSteps, cfFoundWhere, runStripSaid } from '../api/arrives.ts';
export { writtenMapSaid } from '../flows/mapPatch.ts';
