/**
 * Pacto Dashboard API facade over the generated OpenAPI SDK (ADR-6).
 *
 * Huma/OpenAPI is the single source of truth for the wire contract. This file adds
 * ONLY ergonomics: named methods, ApiError translation, product schema-version
 * validation, and a discriminated entity-detail union. It never builds an
 * `/api/...` URL, serializes a query string, or redeclares a request/response DTO -
 * the generated client (see ./transport) owns all of that. Every request shape and
 * every response type is DERIVED from the generated `operations`/`paths`, so a wire
 * change flows into the facade automatically; the only handwritten shapes are the
 * deliberate ergonomic refinements (array-valued `kinds`/`views`, entity-detail
 * narrowing). Every backend call goes through this facade, and the facade goes
 * through the generated client, so live HTTP, the WASM demo and the static export
 * share one transport.
 */

import type { operations, components, paths } from './generated/schema';
import { client, dashboardFetch } from './transport';
import { draftAuthors } from './session.svelte.ts';

export class ApiError extends Error {
  status: number;
  /** The stable refusal code a delivery answer carries (FreshLoginRequired,
   *  NotYourTeam and so on); empty for any other error. */
  code: string;
  /** The fresh plan a PlanStale refusal carries. */
  plan?: DeliveryPlan;
  /** On PlanStale, the bound field that alone explains the difference
   *  (reason, on-behalf-of person, both or cause); empty when something else moved. */
  differs: string;
  /** On a 409 for a target key that names targets in more than one cluster, the
   *  cluster-qualified keys to choose from, each with its label; empty otherwise. */
  candidates: { key: string; label: string }[] = [];
  /** The refusal's catalog shape (empty on any other error): the input it is
   *  about, the closest valid value, the next command and the MCP tool. */
  path = '';
  closest = '';
  cli = '';
  mcp = '';
  /** The contract configuration the refusal is about, by name, and the key inside its values (R15-fields). */
  configuration = '';
  field = '';
  /** On a removal refused because the block is in use: each place that uses it. */
  impact: string[] = [];
  /** On a refused block plan: the plan beside its refusals, the draft's declarations and files and its intent digest. */
  blockPlan?: BlockPlan;
  constructor(status: number, message: string, code = '', plan?: DeliveryPlan, differs = '') {
    super(message);
    this.status = status;
    this.name = 'ApiError';
    this.code = code;
    this.plan = plan;
    this.differs = differs;
  }
}

// ── generated response types (never redeclared) ──────────────────────────────
// Product responses are inline operation payloads; alias them from the generated
// operations so the facade and UI consume the generated wire types.
// Only operations that answer 200 with JSON: a create answers 201 and has no 200 entry,
// and a download answers another media type.
type OpsWith200 = {
  [K in keyof operations]: operations[K]['responses'] extends { 200: { content: { 'application/json': unknown } } } ? K : never;
}[keyof operations];
type JSON200<T extends OpsWith200> =
  operations[T]['responses'][200]['content']['application/json'];

export type ProductOverview = JSON200<'fleet-overview'>;
export type ProductEntityList = JSON200<'fleet-entities'>;
type RawEntityDetail = JSON200<'fleet-entity-detail'>;
// RC10: who calls a service is the served service.callers (pkg/facts Callers), each caller with how it reads; the
// detail's declared dependents are one part of it, so the client's view of a service detail has none to read as a
// caller set of its own (callers.one.arch.test.ts holds it with the real types)
export type ProductEntityDetail = Omit<RawEntityDetail, 'service'> & { service?: Omit<NonNullable<RawEntityDetail['service']>, 'dependents' | 'dependentsStatus'> };
export type ProductNeighborhood = JSON200<'fleet-neighborhood'>;
export type ProductAttentionList = JSON200<'fleet-attention'>;
export type ProductImpact = JSON200<'fleet-impact-post'>;
export type FleetMapAnswer = JSON200<'fleet-map'>;
export type FleetStatusAnswer = JSON200<'fleet-status'>;
// the figures by key and scope (pkg/facts): data/facts.svelte.ts is their one reader
export type FactsAnswer = JSON200<'get-facts'>;
export type FactsQuery = NonNullable<operations['get-facts']['parameters']['query']>;
export type FleetMapNodesPage = JSON200<'fleet-map-nodes'>;
export type FleetMapFocusAnswer = JSON200<'fleet-map-focus'>;
export type FeedAnswer = JSON200<'fleet-feed'>;
export type FeedEvent = NonNullable<FeedAnswer['events']>[number];
/** One service's contract history in one bounded window (#600 P21). */
export type HistoryWindow = JSON200<'fleet-history'>;
/** The diff from revision A to revision B, each change with the revision that made it. */
export type RevisionCompare = JSON200<'fleet-compare'>;
/** A team composed from contracts, the owner policy and signed records (#600 P8, P23). */
export type TeamAnswer = JSON200<'fleet-team'>;
/** A person's teams and a page of their recent decisions. */
export type PersonAnswer = JSON200<'fleet-person'>;
/** What accepting every proposed range of a service would sign, and the command that signs it. */
export type AcceptPlanAnswer = JSON200<'fleet-accept'>;
/** What carrying out an accept plan wrote, or why nothing was. */
export type AcceptExecuteAnswer = JSON200<'fleet-accept-execute'>;
type AcceptExecuteBody = operations['fleet-accept-execute']['requestBody']['content']['application/json'];
/** What declaring an inferred service would publish, the drafts waiting and what this person can do here. */
export type DeclareAnswer = JSON200<'fleet-declare'>;
/** What accepting a declaration plan wrote, or why nothing was. */
export type DeclareAcceptAnswer = JSON200<'fleet-declare-accept'>;
type DeclareBody = operations['fleet-declare']['requestBody']['content']['application/json'];
type DeclareAcceptBody = operations['fleet-declare-accept']['requestBody']['content']['application/json'];
/** A create plan from a golden path: what 0.1.0 would publish, the offerings it may set values on and who signs. */
export type CreateServiceAnswer = JSON200<'fleet-create-service'>;
/** What accepting a create plan wrote and the person's own handover, or why nothing was. */
export type CreateServiceAcceptAnswer = JSON200<'fleet-create-service-accept'>;
type CreateServiceBody = operations['fleet-create-service']['requestBody']['content']['application/json'];
export type BlockChangeBody = operations['block-plan']['requestBody']['content']['application/json'];
type BlockPublishBody = operations['block-publish']['requestBody']['content']['application/json'];
export type BlockPlan = components['schemas']['BlockPlan'];
export type ServiceErrorBudgets = components['schemas']['Fleet.ServiceErrorBudgets'];
export type BlockPublished = components['schemas']['BlockPublished'];
type BlockPublishSetBody = operations['block-publish-set']['requestBody']['content']['application/json'];
/** An ordered publish: every block in publish order under one change set id, and how each ended. */
export type BlockPublishedSet = components['schemas']['BlockPublishedSet'];
type BlockPreviewBody = operations['block-preview']['requestBody']['content']['application/json'];
/** A preview of reviewed service changes in a temporary environment of their own. */
export type BlockPreview = components['schemas']['Block.Preview'];
export type BlockList = components['schemas']['BlockList'];
/** One page of the pending agent drafts the viewer sees, and how many their view hides. */
export type BlockDraftList = components['schemas']['BlockDraftList'];
export type BlockDraftClosed = components['schemas']['BlockDraftClosed'];
export type BlockCheck = components['schemas']['BlockCheck'];
export type BlockCheckBody = operations['block-check']['requestBody']['content']['application/json'];
export type FieldCheckBody = operations['field-check']['requestBody']['content']['application/json'];
export type FieldCheck = components['schemas']['FieldCheck'];
export type VersionOrder = components['schemas']['VersionOrder'];
export type FieldRules = components['schemas']['FieldRules'];
export type RefusalWords = components['schemas']['RefusalWords'];
type CreateServiceAcceptBody = operations['fleet-create-service-accept']['requestBody']['content']['application/json'];
export type ProductRevisionDocument = JSON200<'fleet-revision-document'>;
export type ProductOfferingVersions = JSON200<'fleet-versions'>;
// RC13 (lane factunion): the window's figures a served metric fact counts (metric.clear, .blocked, .unverified, .changes,
// .promotions, .changeFailures, .leadTime) are not on the client's stats answer. A page reads them through fact() alone, so
// a tile and the answer beside it are never the fact and a stats total of one figure: the type is the guard, a read of
// totals.gates or delivery.promotions does not compile. The buckets (a figure per week, which no fact serves) stay.
// The totals keep only what is not a window count (the per-environment delivery rows): a total the server adds later is
// left out until a fact serves it, never read beside one (metric.breaking, .consumersProtected, .consumersUnchecked).
// RC13 (lane factunion debt): nor are the window's figures per bucket and per service. A bucket's gate verdicts are the
// served metric.verdictsByBucket and the services caught BREAKING metric.breakingByService, so a weekly bar and the tile
// above it, a services list and the BREAKING figure, read one definition: a bucket keeps its span and its coverage record
// (no fact serves those), a service row its name and its page.
// RC13 (lane factunion debt 2): nor the services the window counts. That list is capped (the first 25 by default), so a
// filter, a list or a count drawn from it misses every service past row 25 and says nothing of it: the services a page
// narrows to are the served services fact's rows, paged (kit/FactList).
type RawStats = JSON200<'get-stats'>;
export type ProductStats = Omit<RawStats, 'totals' | 'delivery' | 'buckets' | 'services'> & { totals?: Pick<NonNullable<RawStats['totals']>, 'environments'>; delivery: Pick<RawStats['delivery'], 'environments'>;
  buckets: Omit<NonNullable<RawStats['buckets']>[number], 'metrics'>[] | null };
export type AuditPage = JSON200<'get-audit'>;
export type AuditQuery = NonNullable<operations['get-audit']['parameters']['query']>;
export type AuditVerifyAnswer = JSON200<'verify-audit-event'>;
export type ProductStatsRecords = JSON200<'get-stats-records'>;
export type ProvidersResult = JSON200<'fleet-providers'>;
export type CostResult = JSON200<'fleet-cost'>;
export type FleetCostQuery = NonNullable<operations['fleet-cost']['parameters']['query']>;
export type ProductMeta = ProductOverview['meta'];
/** The member clusters of a hub: approved, pending and removed, with the counts a reader may not see. */
export type ClusterJoinList = components['schemas']['Delivery.ClusterJoinList'];
/** One block, or with detail one view of it (GET /api/block/get). */
export type BlockDetail = JSON200<'block-get'>;
/** What installing a producer takes per member, its cloud identity included (detail install). */
export type InstallDetail = NonNullable<BlockDetail['install']>;
/** One page of a block's field details from its kind's schema (detail schema). */
export type SchemaFields = NonNullable<BlockDetail['schemaFields']>;

// JSONBody / GetResponse / PostResponse derive an operation's 200 application/json
// body straight from the generated `paths`, keyed by the exact path a facade method
// calls. No dashboard backend operation is typed `unknown`: every method preserves
// its generated response type.
type JSONBody<R> = R extends { content: { 'application/json': infer T } } ? T : never;
type GetResponse<P extends keyof paths> =
  paths[P] extends { get: { responses: { 200: infer R } } } ? JSONBody<R> : never;
type CreatedResponse<P extends keyof paths> =
  paths[P] extends { post: { responses: { 201: infer R } } } ? JSONBody<R> : never;
type DeleteResponse<P extends keyof paths> =
  paths[P] extends { delete: { responses: { 200: infer R } } } ? JSONBody<R> : never;

/** Who the dashboard acts as: the identity mode and the signed-in person. */
export type Session = GetResponse<'/api/session'>;
export type MeAnswer = GetResponse<'/api/me'>;

// ── delivery wire types ──────────────────────────────────────────────────────
/** Who delivery classifies the caller as, with the published team rule. */
export type DeliveryCaller = GetResponse<'/api/delivery/caller'>;
export type DeliveryInbox = GetResponse<'/api/delivery/inbox'>;
export type DeliveryInflight = GetResponse<'/api/delivery/inflight'>;
export type DeliveryBreakGlass = GetResponse<'/api/delivery/breakglass'>;
export type DeliveryEnvironments = GetResponse<'/api/delivery/environments'>;
export type ProductAffected = components['schemas']['ProductAffected'];
export type AffectedItem = components['schemas']['Fleet.AffectedItem'];
export type AffectedGate = components['schemas']['Fleet.AffectedGate'];
export type DeliveryAutonomy = GetResponse<'/api/delivery/autonomy'>;
export type DeliveryPublished = GetResponse<'/api/delivery/published'>;
/** Which publishers each service accepts: the rule or signed policy, pins and signers waiting for a person. */
export type DeliveryTrust = GetResponse<'/api/delivery/trust'>;
export type DeliveryHistory = GetResponse<'/api/delivery/history'>;
export type DeliveryOperation = GetResponse<'/api/delivery/operations/{namespace}/{name}'>;
export type DeliveryBlame = GetResponse<'/api/delivery/blame'>;
export type DeliveryUndo = GetResponse<'/api/delivery/undo'>;
export type DeliveryRefusals = GetResponse<'/api/delivery/refusals'>;
/** Where one Stage stands against its newest candidate and what holds it back. */
export type DeliveryProgress = GetResponse<'/api/delivery/progress'>;
export type DeliverySteps = GetResponse<'/api/delivery/steps'>;
export type StepEvaluation = NonNullable<DeliverySteps['steps']>[number];
/** One artifact's way through a service's Stages: published, signed, then per Stage. */
export type DeliveryLifecycle = GetResponse<'/api/delivery/lifecycle'>;
/** One record of a Stage's stream, with its verdicts and whether its signature was checked. */
export type DeliveryRecord = GetResponse<'/api/delivery/record'>;
/** The paging and filter a long delivery list takes, from the generated query. */
export type DeliveryQuery<P extends keyof paths> =
  paths[P] extends { get: { parameters: { query?: infer Q } } } ? NonNullable<Q> : never;
export type AdoptionPage = components['schemas']['AdoptionPage'];
export type DeliveryPlan = components['schemas']['Delivery.PlanAnswer'];
export type DeliveryRequest = components['schemas']['Delivery.Request'];
export type DeliveryDecision = components['schemas']['DecideInputBody']['decision'];

// ── finite wire vocabularies (derived from generated enums, never hand-listed) ──
/** One canonical entity reference as the backend emits it, href and all. */
export type ProductEntityRef = NonNullable<ProductEntityList['entities']>[number];
export type EntityKind = ProductEntityRef['kind'];
export type KnowledgeView = NonNullable<ProductNeighborhood['views']>[number];

// ── product request shapes (derived from the generated operations) ────────────
// The wire query/body types come straight from the generated operations, so adding,
// changing or removing an OPTIONAL wire request field flows into the facade type
// automatically. The only field redeclared is the deliberate ergonomic refinement:
// `views` is an array here but a comma-joined string on the wire. Every other
// field is inherited, never repeated by hand.
type FleetEntitiesQuery = NonNullable<operations['fleet-entities']['parameters']['query']>;
type FleetNeighborhoodQuery = NonNullable<operations['fleet-neighborhood']['parameters']['query']>;
type FleetAttentionQuery = NonNullable<operations['fleet-attention']['parameters']['query']>;
type FleetVersionsQuery = operations['fleet-versions']['parameters']['query'];
type FleetMapQuery = NonNullable<operations['fleet-map']['parameters']['query']>;
type FleetFeedQuery = NonNullable<operations['fleet-feed']['parameters']['query']>;
export type FleetHistoryQuery = operations['fleet-history']['parameters']['query'];
type FleetCompareQuery = operations['fleet-compare']['parameters']['query'];
type FleetMapNodesQuery = operations['fleet-map-nodes']['parameters']['query'];
type FleetMapFocusQuery = operations['fleet-map-focus']['parameters']['query'];
type FleetImpactBody = NonNullable<operations['fleet-impact-post']['requestBody']>['content']['application/json'];

export type FleetEntitiesInput = FleetEntitiesQuery;
export type FleetNeighborhoodInput = Omit<FleetNeighborhoodQuery, 'views'> & { views?: KnowledgeView[] };
export type FleetAttentionInput = FleetAttentionQuery;
export type FleetImpactInput = FleetImpactBody;

// ── product schema-version compatibility ─────────────────────────────────────
export const PRODUCT_SCHEMA_VERSION = 'pacto.dev/fleet-product/v1';

export class SchemaCompatibilityError extends Error {
  expected: string;
  actual: string;
  constructor(actual: string) {
    super(
      `unsupported product schema version ${actual || '(none)'}: this dashboard expects ${PRODUCT_SCHEMA_VERSION}; reload the page or upgrade the dashboard`,
    );
    this.name = 'SchemaCompatibilityError';
    this.expected = PRODUCT_SCHEMA_VERSION;
    this.actual = actual;
  }
}

/** checkProductSchema throws SchemaCompatibilityError unless meta is compatible. */
export function checkProductSchema(meta: { schemaVersion?: string } | undefined): void {
  const v = meta?.schemaVersion ?? '';
  if (v !== PRODUCT_SCHEMA_VERSION) {
    throw new SchemaCompatibilityError(v);
  }
}

/**
 * ApiContractError signals that a well-formed HTTP response violated the product API
 * contract at runtime in a way the generated types cannot express - e.g. an
 * entity-detail whose kind and payload disagree. It is distinct from a version
 * mismatch (SchemaCompatibilityError) and a transport error (ApiError).
 */
export class ApiContractError extends Error {
  constructor(message: string) {
    super(`product API contract violation: ${message}`);
    this.name = 'ApiContractError';
  }
}

// ── entity-detail discriminated union (derived from the generated shape) ──────
// The generated ProductEntityDetail is a single object with all five payloads
// optional (Huma cannot express a nested-discriminator oneOf). These variant types
// REFER to the generated payload types (they never redeclare the payload schema)
// and add `?: never` exclusivity plus a kind-narrowed entity, so an object carrying
// zero payloads or more than one does not type-check. The type guards narrow from
// entity.kind, which TypeScript cannot do through the nested discriminant alone.
type Detail = ProductEntityDetail;
type DetailEntity = NonNullable<Detail['entity']>;

export type ServiceEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'service' };
  service: NonNullable<Detail['service']>;
  revision?: never;
  target?: never;
  owner?: never;
  source?: never;
  domain?: never;
  offering?: never;
  external?: never;
  repository?: never;
};
export type RevisionEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'revision' };
  revision: NonNullable<Detail['revision']>;
  service?: never;
  target?: never;
  owner?: never;
  source?: never;
  domain?: never;
  offering?: never;
  external?: never;
  repository?: never;
};
export type TargetEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'target' };
  target: NonNullable<Detail['target']>;
  service?: never;
  revision?: never;
  owner?: never;
  source?: never;
  domain?: never;
  offering?: never;
  external?: never;
  repository?: never;
};
export type OwnerEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'owner' };
  owner: NonNullable<Detail['owner']>;
  service?: never;
  revision?: never;
  target?: never;
  source?: never;
  domain?: never;
  offering?: never;
  external?: never;
  repository?: never;
};
export type SourceEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'source' };
  source: NonNullable<Detail['source']>;
  service?: never;
  revision?: never;
  target?: never;
  owner?: never;
  domain?: never;
  offering?: never;
  external?: never;
  repository?: never;
};
export type DomainEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'domain' };
  domain: NonNullable<Detail['domain']>;
  service?: never;
  revision?: never;
  target?: never;
  owner?: never;
  source?: never;
  offering?: never;
  external?: never;
  repository?: never;
};
export type OfferingEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'offering' };
  offering: NonNullable<Detail['offering']>;
  service?: never;
  revision?: never;
  target?: never;
  owner?: never;
  source?: never;
  domain?: never;
  external?: never;
  repository?: never;
};
export type ExternalEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'external' };
  external: NonNullable<Detail['external']>;
  service?: never;
  revision?: never;
  target?: never;
  owner?: never;
  source?: never;
  domain?: never;
  offering?: never;
  repository?: never;
};
export type RepositoryEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'repository' };
  repository: NonNullable<Detail['repository']>;
  service?: never;
  revision?: never;
  target?: never;
  owner?: never;
  source?: never;
  domain?: never;
  offering?: never;
  external?: never;
};
export type EnvironmentEntityDetail = Detail & {
  entity: DetailEntity & { kind: 'environment' };
  environment: NonNullable<Detail['environment']>;
  service?: never;
  revision?: never;
  target?: never;
  owner?: never;
  source?: never;
  domain?: never;
  offering?: never;
  external?: never;
};

/** NarrowedEntityDetail is the discriminated view of a ProductEntityDetail. */
export type NarrowedEntityDetail =
  | ServiceEntityDetail
  | RevisionEntityDetail
  | TargetEntityDetail
  | OwnerEntityDetail
  | SourceEntityDetail
  | DomainEntityDetail
  | OfferingEntityDetail
  | ExternalEntityDetail
  | RepositoryEntityDetail
  | EnvironmentEntityDetail;

export const isServiceDetail = (d: ProductEntityDetail): d is ServiceEntityDetail =>
  d.entity?.kind === 'service';
export const isRevisionDetail = (d: ProductEntityDetail): d is RevisionEntityDetail =>
  d.entity?.kind === 'revision';
export const isTargetDetail = (d: ProductEntityDetail): d is TargetEntityDetail =>
  d.entity?.kind === 'target';
export const isOwnerDetail = (d: ProductEntityDetail): d is OwnerEntityDetail =>
  d.entity?.kind === 'owner';
export const isDomainDetail = (d: ProductEntityDetail): d is DomainEntityDetail =>
  d.entity?.kind === 'domain';

// DETAIL_KINDS is the closed set of entity-detail payload discriminants; it doubles
// as the payload-field names (each kind's payload lives under the same key).
const DETAIL_KINDS = ['service', 'revision', 'target', 'owner', 'source', 'domain', 'offering', 'external', 'repository', 'environment'] as const;

/**
 * narrowEntityDetail validates the runtime invariant the generated broad shape
 * cannot enforce and returns the discriminated union the UI
 * consumes: the entity exists, its kind is one of the supported kinds, EXACTLY ONE
 * detail payload is present, that payload corresponds to the kind, and no
 * contradictory payload is present. Any violation is a typed ApiContractError. Every
 * payload TYPE stays derived from the generated schema; nothing is redeclared.
 */
export function narrowEntityDetail(raw: ProductEntityDetail): NarrowedEntityDetail {
  const entity = raw.entity;
  if (!entity || !entity.kind) {
    throw new ApiContractError('entity-detail response carries no entity');
  }
  const kind = entity.kind;
  if (!(DETAIL_KINDS as readonly string[]).includes(kind)) {
    throw new ApiContractError(`entity-detail response has unsupported kind ${JSON.stringify(kind)}`);
  }
  const present = DETAIL_KINDS.filter((k) => raw[k] != null);
  if (present.length !== 1) {
    throw new ApiContractError(
      `entity-detail response must carry exactly one payload, found ${present.length ? present.join(', ') : 'none'}`,
    );
  }
  if (present[0] !== kind) {
    throw new ApiContractError(`entity-detail response kind ${kind} does not match its payload ${present[0]}`);
  }
  return raw as NarrowedEntityDetail;
}

// ── transport helpers ────────────────────────────────────────────────────────

interface FetchResult<T> {
  data?: T;
  error?: unknown;
  response: Response;
}

function errorCode(error: unknown): { code: string; plan?: DeliveryPlan; differs?: string } {
  if (error && typeof error === 'object') {
    const e = error as { code?: string; plan?: DeliveryPlan; differs?: string };
    return { code: e.code ?? '', plan: e.plan, differs: e.differs };
  }
  return { code: '' };
}

// errorRefusal reads the refusal shape a delivery answer carries.
function errorRefusal(error: unknown): Pick<ApiError, 'path' | 'closest' | 'cli' | 'mcp' | 'configuration' | 'field'> {
  const e = (error && typeof error === 'object' ? error : {}) as Partial<Record<'path' | 'closest' | 'cli' | 'mcp' | 'configuration' | 'field', string>>;
  return { path: e.path ?? '', closest: e.closest ?? '', cli: e.cli ?? '', mcp: e.mcp ?? '', configuration: e.configuration ?? '', field: e.field ?? '' };
}

// errorCandidates reads the problem-details entries a 409 for an ambiguous target key
// carries: one {location: 'candidates', value: <key>, message: <label>} per target.
function errorCandidates(error: unknown): { key: string; label: string }[] {
  const errs = (error as { errors?: { location?: string; value?: unknown; message?: string }[] } | null)?.errors;
  if (!Array.isArray(errs)) return [];
  return errs
    .filter((e) => e?.location === 'candidates' && typeof e.value === 'string')
    .map((e) => ({ key: e.value as string, label: e.message ?? '' }));
}

// schemaField: the field a request the server's schema refused names (body. dropped), '' for any other error
function schemaField(error: unknown): string {
  const e = (error && typeof error === 'object' ? error : {}) as { detail?: string; errors?: { location?: string }[] };
  const f = e.detail === 'validation failed' ? e.errors?.find((x) => x?.location && x.location !== 'candidates') : undefined;
  return f ? f.location!.replace(/^body\./, '') : '';
}

function errorMessage(error: unknown, response: Response): string {
  if (error && typeof error === 'object') {
    const e = error as { detail?: string; title?: string; errors?: { location?: string; message?: string }[] };
    // a request the server's schema refused names the field it failed on, never a bare "validation failed" (cold test 6, B4)
    const f = e.detail === 'validation failed' ? e.errors?.find((x) => x?.location && x.location !== 'candidates') : undefined;
    if (f) return `Pacto refused the request at ${f.location!.replace(/^body\./, '')}: ${f.message ?? 'the value is not valid'}`;
    if (e.detail) return e.detail;
    if (e.title) return e.title;
  }
  if (typeof error === 'string' && error) return error;
  return response.statusText || `HTTP ${response.status}`;
}

/** unwrap turns a generated-client result into data, or throws a typed ApiError. */
async function unwrap<T>(p: Promise<FetchResult<T>>): Promise<T> {
  const { data, error, response } = await p;
  if (!response.ok || error !== undefined) {
    const { code, plan, differs } = errorCode(error);
    const err = new ApiError(response.status, errorMessage(error, response), code, plan, differs);
    err.candidates = errorCandidates(error);
    Object.assign(err, errorRefusal(error));
    // R17-07 (RC05): a value the request schema refused is a refusal at its field (ArgumentInvalid, the path it names), so
    // a form shows it at that field once the person typed there, never as a check that could not run
    const sf = schemaField(error);
    if (sf && !err.code) Object.assign(err, { code: 'ArgumentInvalid', path: err.path || sf });
    const impact = (error as { impact?: unknown } | null)?.impact;
    // each use a refused removal counts, as the plan's impact names it ({service, why})
    if (Array.isArray(impact)) err.impact = impact.flatMap((x) => (typeof (x as { service?: unknown } | null)?.service === 'string' ? [(x as { service: string }).service] : []));
    const bp = error as Partial<BlockPlan> | null;
    // a refused plan names its kind (a source refused for its scope has no declarations or digest, only its answer: R16-08)
    if (bp && typeof bp === 'object' && (typeof bp.intentDigest === 'string' || typeof bp.declarations === 'string' || typeof bp.kind === 'string')) err.blockPlan = bp as BlockPlan;
    throw err;
  }
  return (data ?? null) as T;
}

/** productGet/productPost validate the product schema version at the boundary. */
async function productGet<T extends { meta?: ProductMeta }>(p: Promise<FetchResult<T>>): Promise<T> {
  const res = await unwrap<T>(p);
  checkProductSchema(res?.meta);
  return res;
}

// The CSRF token every mutating request carries, read from the session. A
// signed-in browser holds a session cookie, and the server then asks for the
// token on every POST, PUT, PATCH and DELETE, not only on delivery ones.
let csrf = '';
async function csrfHeaders(): Promise<Record<string, string>> {
  if (!csrf) csrf = (await readSession().catch(() => null))?.csrf ?? '';
  return csrf ? { 'X-Pacto-CSRF': csrf } : {};
}

// One /api/session read at a time: the session store and a mutating call that
// needs the token while the store's read is in flight share the same request.
let reading: Promise<Session> | null = null;
function readSession(): Promise<Session> {
  reading ??= unwrap(client.GET('/api/session'))
    .then((s) => { csrf = s?.csrf ?? ''; return s; })
    .finally(() => { reading = null; });
  return reading;
}

// A mutating request kept unsent, so a refusal for a stale token can be retried.
const unsent = new WeakMap<Request, Request>();

client.use({
  async onRequest({ request }) {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      for (const [k, v] of Object.entries(await csrfHeaders())) request.headers.set(k, v);
      unsent.set(request, request.clone());
    }
    return request;
  },
  // Signing in again (in another tab too) issues a new session token, and the
  // server then refuses the one cached here. Read the session again and retry
  // once, only when it has a different token: any other 403 stands.
  async onResponse({ request, response }) {
    // A session that ended (expired, or signed out in another tab) turns the
    // API away: the page reads the session again and shows its sign-in screen.
    if (response.status === 401 && new URL(request.url).pathname !== '/api/session') {
      window.dispatchEvent(new Event('pacto:unauthorized'));
    }
    const retry = unsent.get(request);
    if (response.status !== 403 || !retry) return response;
    const sent = request.headers.get('X-Pacto-CSRF') ?? '';
    csrf = '';
    const fresh = (await csrfHeaders())['X-Pacto-CSRF'];
    if (!fresh || fresh === sent) return response;
    retry.headers.set('X-Pacto-CSRF', fresh);
    return dashboardFetch(retry);
  },
});

// ── the facade ───────────────────────────────────────────────────────────────
// Legacy endpoints preserve their GENERATED response types (never `unknown`); the
// legacy UI consuming them is untyped Svelte and is not part of this task, but the
// facade still carries the contract so a future typed consumer inherits it.

export const api = {
  health: (): Promise<GetResponse<'/health'>> => unwrap(client.GET('/health')),
  capabilities: (): Promise<GetResponse<'/api/capabilities'>> => unwrap(client.GET('/api/capabilities')),
  agentTools: (): Promise<GetResponse<'/api/agent-tools'>> => unwrap(client.GET('/api/agent-tools')),
  sources: (): Promise<GetResponse<'/api/sources'>> => unwrap(client.GET('/api/sources')),
  services: (): Promise<GetResponse<'/api/services'>> => unwrap(client.GET('/api/services')),
  service: (name: string): Promise<GetResponse<'/api/services/{name}'>> =>
    unwrap(client.GET('/api/services/{name}', { params: { path: { name } } })),
  serviceAtVersion: (name: string, version: string): Promise<GetResponse<'/api/services/{name}/versions/{version}'>> =>
    unwrap(client.GET('/api/services/{name}/versions/{version}', { params: { path: { name, version } } })),
  versions: (name: string): Promise<GetResponse<'/api/services/{name}/versions'>> =>
    unwrap(client.GET('/api/services/{name}/versions', { params: { path: { name } } })),
  serviceSources: (name: string): Promise<GetResponse<'/api/services/{name}/sources'>> =>
    unwrap(client.GET('/api/services/{name}/sources', { params: { path: { name } } })),
  dependents: (name: string): Promise<GetResponse<'/api/services/{name}/dependents'>> =>
    unwrap(client.GET('/api/services/{name}/dependents', { params: { path: { name } } })),
  crossRefs: (name: string): Promise<GetResponse<'/api/services/{name}/refs'>> =>
    unwrap(client.GET('/api/services/{name}/refs', { params: { path: { name } } })),
  graph: (): Promise<GetResponse<'/api/graph'>> => unwrap(client.GET('/api/graph')),
  diff: (fromName: string, fromVersion: string, toName: string, toVersion: string): Promise<GetResponse<'/api/diff'>> =>
    unwrap(client.GET('/api/diff', {
      params: { query: { from_name: fromName, from_version: fromVersion || '', to_name: toName, to_version: toVersion || '' } },
    })),

  // ── Product-oriented operational-graph APIs ──
  fleetOverview: (): Promise<ProductOverview> =>
    productGet(client.GET('/api/fleet/overview')),
  fleetProviders: (): Promise<ProvidersResult> =>
    productGet(client.GET('/api/fleet/providers')),
  /** The member clusters of this hub; null when this host reads no joins (404). */
  fleetClusters: async (): Promise<ClusterJoinList | null> => {
    try {
      return await unwrap(client.GET('/api/fleet/clusters'));
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) return null;
      throw e;
    }
  },
  /** What installing the producer ref pins takes per member, only cluster when set. */
  blockInstall: async (ref: string, cluster?: string): Promise<InstallDetail | undefined> =>
    (await unwrap(client.GET('/api/block/get', { params: { query: { ref, detail: 'install', cluster } } }))).install,
  /** One page of the field details of the block ref pins, narrowed to path. */
  blockSchemaFields: async (ref: string, path?: string, cursor?: string): Promise<SchemaFields | undefined> =>
    (await unwrap(client.GET('/api/block/get', { params: { query: { ref, detail: 'schema', path, cursor } } }))).schemaFields,
  /** The YAML that installs the Pacto chart on every member through the engine from. */
  fleetClusterInstall: (from: 'argocd' | 'flux'): Promise<string> =>
    unwrap(client.GET('/api/fleet/clusters/install', { params: { query: { from } }, parseAs: 'text' })),
  /** Every revision an advisory or package range affects: where it runs, its owner and its consumers. */
  fleetAffected: (query: string, pageSize = 200, status?: AffectedItem['status'][]): Promise<ProductAffected> =>
    unwrap(client.GET('/api/fleet/affected', { params: { query: { query, pageSize, status } } })),
  fleetEntities: (params: FleetEntitiesInput = {}): Promise<ProductEntityList> => {
    const { kinds, ...rest } = params;
    return productGet(client.GET('/api/fleet/entities', {
      params: { query: { ...rest, kinds: kinds?.length ? kinds : undefined } },
    }));
  },
  // reached: also read, as the caller, when each change of a service reached a Stage
  // (a delivery read the shared fleet answer never waits for).
  /** Each Stage's error budget of one service as the delivery promoter last read it, read as the caller (fleet-service-detail errorBudget). */
  fleetServiceBudgets: (key: string): Promise<ServiceErrorBudgets | undefined> =>
    unwrap(client.GET('/api/fleet/service', { params: { query: { key, errorBudget: true } } })).then((v) => v.errorBudgets),
  fleetEntityDetail: async (kind: EntityKind, key: string, opts: { reached?: boolean } = {}): Promise<NarrowedEntityDetail> => {
    const query = opts.reached ? { key, reached: true } : { key };
    const raw = await productGet(client.GET('/api/fleet/entities/{kind}', { params: { path: { kind }, query } }));
    return narrowEntityDetail(raw);
  },
  fleetNeighborhood: (params: FleetNeighborhoodInput): Promise<ProductNeighborhood> => {
    const { views, ...rest } = params;
    return productGet(client.GET('/api/fleet/neighborhood', {
      params: { query: { ...rest, views: views?.length ? views.join(',') : undefined } },
    }));
  },
  fleetMap: (params: FleetMapQuery = {}): Promise<FleetMapAnswer> =>
    productGet(client.GET('/api/fleet/map', { params: { query: params } })),
  fleetMapNodes: (params: FleetMapNodesQuery): Promise<FleetMapNodesPage> =>
    productGet(client.GET('/api/fleet/map/nodes', { params: { query: params } })),
  fleetMapFocus: (params: FleetMapFocusQuery): Promise<FleetMapFocusAnswer> =>
    productGet(client.GET('/api/fleet/map/focus', { params: { query: params } })),
  fleetStatus: (): Promise<FleetStatusAnswer> => unwrap(client.GET('/api/fleet/status')),
  facts: (params: FactsQuery): Promise<FactsAnswer> => unwrap(client.GET('/api/facts', { params: { query: params } })),
  /** Actual spend by one dimension, one figure per currency, as the cost sources read it. */
  fleetCost: (params: FleetCostQuery = {}): Promise<CostResult> =>
    unwrap<CostResult>(client.GET('/api/fleet/cost', { params: { query: params } })),
  fleetFeed: (params: FleetFeedQuery = {}): Promise<FeedAnswer> =>
    productGet(client.GET('/api/fleet/feed', { params: { query: params } })),
  fleetHistory: (params: FleetHistoryQuery): Promise<HistoryWindow> =>
    productGet(client.GET('/api/fleet/history', { params: { query: params } })),
  fleetCompare: (params: FleetCompareQuery): Promise<RevisionCompare> =>
    productGet(client.GET('/api/fleet/compare', { params: { query: params } })),
  /** The members, contacts, approval rights, held changes and relations of a team, by canonical owner key. */
  fleetTeam: (owner: string): Promise<TeamAnswer> =>
    productGet(client.GET('/api/fleet/team', { params: { query: { owner } } })),
  /** A person's teams and one page of the changes they made or decided on, newest first. */
  fleetPerson: (id: string, cursor = ''): Promise<PersonAnswer> =>
    productGet(client.GET('/api/fleet/people/{id}', { params: { path: { id }, query: cursor ? { cursor } : {} } })),
  fleetAttention: (params: FleetAttentionInput = {}): Promise<ProductAttentionList> =>
    productGet(client.GET('/api/fleet/attention', {
      params: { query: { ...params, staleOnly: params.staleOnly || undefined } },
    })),
  /** The versions of an offering's providers, each checked against range when it is set. */
  fleetVersions: (params: FleetVersionsQuery): Promise<ProductOfferingVersions> =>
    productGet(client.GET('/api/fleet/versions', { params: { query: params } })),
  fleetImpactByIdentity: (body: FleetImpactInput): Promise<ProductImpact> =>
    productGet(client.POST('/api/fleet/impact', { body })),
  /** The impact of a change between two contract references, either of which may be
   *  a revision no fleet source names yet (a proposal). */
  fleetImpactRefs: (old: string, next: string): Promise<JSON200<'fleet-impact'>> =>
    unwrap(client.GET('/api/fleet/impact', { params: { query: { old, new: next } } })),
  /** Plans "Accept all proposed ranges" for a service, or accepting one of its
   *  acceptance drafts: the plan, the exact pacto block plan service/<repository> command a person runs and
   *  what they can do with it here. The plan never signs and never writes. */
  fleetAccept: (serviceKey: string, fromDraft?: string): Promise<AcceptPlanAnswer> =>
    unwrap(client.POST('/api/fleet/accept', { body: fromDraft ? { serviceKey, fromDraft } : { serviceKey } })),
  /** Signs a reviewed accept plan, saves it as an acceptance draft or accepts a draft, by its intent digest. */
  fleetAcceptExecute: (body: AcceptExecuteBody): Promise<AcceptExecuteAnswer> =>
    unwrap(client.POST('/api/fleet/accept/execute', { body })),
  /** Plans declaring an inferred service, or accepting one of its drafts. It writes nothing. */
  fleetDeclare: (body: DeclareBody): Promise<DeclareAnswer> =>
    unwrap(client.POST('/api/fleet/declare', { body })),
  /** Signs a reviewed declaration plan, saves it as a draft or accepts a draft, by its intent digest. */
  fleetDeclareAccept: (body: DeclareAcceptBody): Promise<DeclareAcceptAnswer> =>
    unwrap(client.POST('/api/fleet/declare/accept', { body })),
  /** Lists the blocks the registry's organization index holds, one cursor page at a time. */
  blockList: (query: operations['block-list']['parameters']['query'] = {}): Promise<BlockList> =>
    unwrap(client.GET('/api/block/list', { params: { query } })),
  /** Reads one pinned block: its summary, or with detail one view (its setup steps for one provider, its schema, ...). */
  blockGet: (query: operations['block-get']['parameters']['query']): Promise<BlockDetail> =>
    unwrap(client.GET('/api/block/get', { params: { query } })),
  /** Checks the values a consumer gives a pinned block, once and per environment: one refusal per mistake. Writes nothing. */
  blockCheck: (body: BlockCheckBody): Promise<BlockCheck> =>
    unwrap(client.POST('/api/block/check', { body })),
  /** Judges one value by the field rule every write applies to it (a name, a reason): its refusal, or none. Writes nothing. */
  fieldCheck: (body: FieldCheckBody): Promise<FieldCheck> =>
    unwrap(client.POST('/api/field-check', { body })),
  /** Orders versions by semver precedence, newest first; what is not semver is left out. Writes nothing. */
  versionOrder: (versions: string[]): Promise<VersionOrder> =>
    unwrap(client.POST('/api/versions/order', { body: { versions } })),
  /** The field rules' bounds (a name's shape and length, a reason's length, an exception's last day) and the source types' field labels. */
  fieldRules: (): Promise<FieldRules> =>
    unwrap(client.GET('/api/field-rules')),
  /** The words a person reads for each refusal code with its own: the cause, the next step and where it leads (R15-fields). */
  refusalWords: (): Promise<RefusalWords> =>
    unwrap(client.GET('/api/refusal-words')),
  /** Plans a change to any block through the kernel: the exact declarations it would publish. It writes nothing. */
  blockPlan: (body: BlockChangeBody): Promise<BlockPlan> =>
    unwrap(client.POST('/api/block/plan', { body })),
  /** Publishes the plan a person reviewed, bound to its intent digest. */
  blockPublish: (body: BlockPublishBody): Promise<BlockPublished> =>
    unwrap(client.POST('/api/block/publish', { body })),
  /** Publishes several reviewed plans in dependency order under one change set; resumeFrom retries from a failed step. */
  blockPublishSet: (body: BlockPublishSetBody): Promise<BlockPublishedSet> =>
    unwrap(client.POST('/api/block/publish/set', { body })),
  /** Runs reviewed service changes in a temporary environment from an environment offering (vcluster by default). */
  blockPreview: (body: BlockPreviewBody): Promise<BlockPreview> =>
    unwrap(client.POST('/api/block/preview', { body })),
  /** Ends a preview: each preview revision publishes again without the preview's environment. With no refs, the server
   *  ends the ones that run environment now, or refuses NotFound when none does (R15-fields). */
  blockPreviewDiscard: (refs: string[], changeSet?: string, environment?: string): Promise<BlockPublishedSet> =>
    unwrap(client.POST('/api/block/preview/discard', { body: { ...(refs.length ? { refs } : {}), ...(changeSet ? { changeSet } : {}), ...(environment ? { environment } : {}) } })),
  /** Extends a preview to minutes from now: each preview revision publishes again with the later expires as the preview's next revision,
   *  and the environment stays. Extend or discard the refs the new steps answer next. */
  blockPreviewExtend: (refs: string[], minutes: number, changeSet?: string): Promise<JSON200<'block-preview-extend'>> =>
    unwrap(client.POST('/api/block/preview/extend', { body: { refs, minutes, ...(changeSet ? { changeSet } : {}) } })),
  /** A preview as it runs: its owner, expiry and seconds left, each box's state (a route's url) and each connection's ok. */
  blockPreviewState: (environment: string): Promise<JSON200<'block-preview-state'>> =>
    unwrap(client.GET('/api/block/preview/state', { params: { query: { environment } } })),
  /** The address of the live stream (GET /api/live/stream, Server-Sent Events), which EventSource reads itself. */
  liveStreamURL: (): string => location.origin + '/api/live/stream',
  /** What may attach to what, as the kernel's one rule answers it for every offering in your view: each pair names the
   *  attachable, the target (an offering, service or environment) and the input it lands on. */
  blockAttachments: (): Promise<JSON200<'block-attachments'>> => unwrap(client.GET('/api/block/attachments')),
  /** What a workload receives from an offering's connection Secret: each output key, the Secret key it comes from and
   *  the environment variable it lands in by default, in one environment (the default one when none is named). */
  // with service and configuration, the Secret answers the real name the claim gets (cold test 1, C2)
  // certificates: each certificate on the claim as name:host; the answer carries what each changes in the workload (R15-fields)
  blockConnection: (offering: string, environment?: string, claim?: { service: string; configuration: string }, certificates: readonly string[] = []): Promise<JSON200<'block-connection'>> =>
    unwrap(client.GET('/api/block/connection', { params: { query: { offering, ...(environment ? { environment } : {}), ...(claim?.service && claim.configuration ? claim : {}), ...(certificates.length ? { certificates: [...certificates] } : {}) } } })),
  /** A data box's backups: the policy attached to it, what its offering can restore, its runs and the range to return to. */
  fleetBackups: (service: string, configuration: string, environment?: string): Promise<JSON200<'fleet-backups'>> =>
    unwrap(client.GET('/api/fleet/backups', { params: { query: { service, configuration, ...(environment ? { environment } : {}) } } })),
  /** A published revision's prerequisites (revision: a digest, else the newest) in environments (none: where its targets run), by the one rule a
   *  service plan's prerequisites answer; delivered: it already runs there. */
  fleetPrerequisites: (service: string, o: { revision?: string; environments?: readonly string[]; delivered?: boolean } = {}): Promise<JSON200<'fleet-prerequisites'>> =>
    unwrap(client.GET('/api/fleet/prerequisites', { params: { query: { service, ...(o.revision ? { revision: o.revision } : {}), ...(o.environments?.length ? { environments: [...o.environments] } : {}), ...(o.delivered ? { delivered: true } : {}) } } })),
  /** The host a certificate on a block suggests (pkg/prereq CertHost), '' when none. */
  blockHostSuggestion: (q: { target: string; service: string; onService: boolean; issuer: string; domains: readonly string[]; issuers: readonly string[]; inCluster: boolean }): Promise<JSON200<'block-host-suggestion'>> =>
    unwrap(client.GET('/api/block/host-suggestion', { params: { query: { ...(q.target ? { target: q.target } : {}), ...(q.issuers.length ? { issuers: [...q.issuers] } : {}), ...(q.inCluster ? { inCluster: true } : {}), ...(q.service ? { service: q.service } : {}), ...(q.onService ? { onService: true } : {}), ...(q.issuer ? { issuer: q.issuer } : {}), ...(q.domains.length ? { domains: [...q.domains] } : {}) } } })),
  /** Whether a shared gateway is offered to a service that runs in environments: why not, or '' when it is (pkg/prereq SharedFit). */
  // service '': only what is read of the gateway (its certificates and base domains, pkg/prereq GatewayOf)
  fleetGatewayFit: (service: string, gateway: string, environments: readonly string[]): Promise<JSON200<'fleet-gateway-fit'>> =>
    unwrap(client.GET('/api/fleet/gateway-fit', { params: { query: { ...(service ? { service } : {}), gateway, ...(environments.length ? { environments: [...environments] } : {}) } } })),
  /** Lists the pending drafts agents planned over /mcp, newest first; each unsigned, never applied. */
  // every listing records each draft's author (draftAuthors), so Withdraw is asked of its author wherever it is drawn (R12-10)
  blockDrafts: (query: operations['block-drafts']['parameters']['query'] = {}): Promise<BlockDraftList> =>
    unwrap(client.GET('/api/block/drafts', { params: { query } })).then((l) => { for (const d of (l as BlockDraftList)?.drafts ?? []) draftAuthors.set(d.id, d.author); return l as BlockDraftList; }),
  /** Plans a pending draft again for the person, with the ticket of their signing login on a shared dashboard. */
  blockDraftPlan: (id: string): Promise<BlockPlan> => unwrap(client.POST('/api/block/drafts/plan', { body: { id } })),
  /** Publishes a pending draft, bound to its intent digest, signed by the person's fresh login on a shared dashboard. */
  blockDraftPublish: (id: string): Promise<BlockDraftClosed> => unwrap(client.POST('/api/block/drafts/publish', { body: { id } })),
  /** Asks for a change the person may not publish: planned and kept as a pending draft for a person who may. */
  blockDraftAsk: (body: BlockChangeBody): Promise<components['schemas']['BlockDraftView']> => unwrap(client.POST('/api/block/drafts/ask', { body })),
  // cold test 14 B1: the change planned as the ask would store it, on top of the person's open draft, with the published revision it diffs against
  blockDraftAskPlan: (body: BlockChangeBody): Promise<BlockPlan> => unwrap(client.POST('/api/block/drafts/ask/plan', { body })),
  /** Withdraws a pending draft, so nobody publishes it. */
  blockDraftWithdraw: (id: string): Promise<BlockDraftClosed> => unwrap(client.POST('/api/block/drafts/withdraw', { body: { id } })),
  /** Plans creating a service from a declared golden path. It writes nothing. */
  fleetCreateService: (body: CreateServiceBody): Promise<CreateServiceAnswer> =>
    unwrap(client.POST('/api/fleet/services', { body })),
  /** Publishes a reviewed create plan signed by the person, or saves it as a draft, by its intent digest. */
  fleetCreateServiceAccept: (body: CreateServiceAcceptBody): Promise<CreateServiceAcceptAnswer> =>
    unwrap(client.POST('/api/fleet/services/accept', { body })),
  /** Lazily reads ONE document body belonging to exactly this revision. Kept off
   *  the entity detail so a revision page stays bounded. */
  fleetRevisionDocument: (key: string, path: string): Promise<ProductRevisionDocument> =>
    productGet(client.GET('/api/fleet/revisions/document', { params: { query: { key, path } } })),

  // ── Metrics: Pacto's outcomes over time, read from the stats repository. ──
  stats: (query: operations['get-stats']['parameters']['query'] = {}): Promise<ProductStats> =>
    unwrap(client.GET('/api/stats', { params: { query } })),
  statsRecords: (query: operations['get-stats-records']['parameters']['query']): Promise<ProductStatsRecords> =>
    unwrap(client.GET('/api/stats/records', { params: { query } })),

  // ── Audit log: every artifact and referrer Pacto stored in the registries. ──
  audit: (query: AuditQuery = {}): Promise<AuditPage> =>
    unwrap(client.GET('/api/audit', { params: { query } })),
  /** Exactly the filters as NDJSON or CSV, every page, and its row count. */
  auditExport: async (query: AuditQuery, format: 'ndjson' | 'csv'): Promise<{ text: string; rows: number }> => {
    const { data, response } = await client.GET('/api/audit/export', { params: { query: { ...query, limit: undefined, cursor: undefined, format } as never }, parseAs: 'text' });
    if (!response.ok || typeof data !== 'string') throw new Error(`Exporting the Audit log failed (${response.status}).`);
    return { text: data, rows: Number(response.headers.get('X-Pacto-Rows') ?? 0) };
  },
  /** Re-reads one event from its registry: still there, and its verdict now. */
  auditVerify: (body: { registry: string; repository: string; digest: string; verdict: string }): Promise<AuditVerifyAnswer> =>
    unwrap(client.POST('/api/audit/verify', { body })),

  // ── Session: who the dashboard acts as and how people sign in. ──
  /** The identity mode and the signed-in person, as the API server names them. */
  session: (): Promise<Session> => readSession(),
  /** Who is looking and the teams that are theirs, each with why (never a team the reader chose). */
  me: (): Promise<MeAnswer> => unwrap(client.GET('/api/me')),
  /** Signs in with a pasted Kubernetes bearer token (POST /auth/token, outside the
   *  API). The server checks it with the cluster and keeps it in the session.
   *  `link` says the token came from a sign-in link, which the server accepts
   *  only as a token minted for the dashboard. */
  signInWithToken: async (token: string, opts: { link?: boolean } = {}): Promise<void> => {
    const res = await dashboardFetch(new Request(new URL('/auth/token', location.origin), {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(opts.link ? { token, link: true } : { token }),
    }));
    if (!res.ok) throw new ApiError(res.status, ((await res.text()) || res.statusText).trim());
  },
  /** Ends the session (POST /auth/logout, outside the API) and returns the identity
   *  provider's logout page when it has one. */
  signOut: async (): Promise<string> => {
    const res = await dashboardFetch(new Request(new URL('/auth/logout', location.origin), {
      method: 'POST', headers: await csrfHeaders(),
    }));
    if (!res.ok) throw new ApiError(res.status, (await res.text()) || res.statusText);
    csrf = '';
    const body = (await res.json().catch(() => ({}))) as { logoutURL?: string };
    return body.logoutURL ?? '';
  },

  // ── Delivery. Every call runs as the caller: the signed-in person, or the
  // kubeconfig user of a local dashboard. The apiserver decides. ──
  /** Who delivery classifies the caller as, and the published team rule. */
  deliveryCaller: (): Promise<DeliveryCaller> => unwrap(client.GET('/api/delivery/caller')),
  deliveryBreakGlass: (): Promise<DeliveryBreakGlass> => unwrap(client.GET('/api/delivery/breakglass')),
  // Home's Now strip: what moves through delivery now (#600 P37b).
  deliveryInflight: (query: DeliveryQuery<'/api/delivery/inflight'> = {}): Promise<DeliveryInflight> => unwrap(client.GET('/api/delivery/inflight', { params: { query } })),
  deliveryInbox: (query: DeliveryQuery<'/api/delivery/inbox'> = {}): Promise<DeliveryInbox> =>
    unwrap(client.GET('/api/delivery/inbox', { params: { query } })),
  deliveryEnvironments: (query: DeliveryQuery<'/api/delivery/environments'> = {}): Promise<DeliveryEnvironments> =>
    unwrap(client.GET('/api/delivery/environments', { params: { query } })),
  /** The declared adoptions the caller may list; a Fleet host serves it whatever the delivery capability. */
  deliveryAdoptions: (query: DeliveryQuery<'/api/delivery/adoptions'> = {}): Promise<AdoptionPage> =>
    unwrap(client.GET('/api/delivery/adoptions', { params: { query } })),
  deliveryAutonomy: (query: DeliveryQuery<'/api/delivery/autonomy'> = {}): Promise<DeliveryAutonomy> =>
    unwrap(client.GET('/api/delivery/autonomy', { params: { query } })),
  deliveryPublished: (query: DeliveryQuery<'/api/delivery/published'> = {}): Promise<DeliveryPublished> =>
    unwrap(client.GET('/api/delivery/published', { params: { query } })),
  deliveryTrust: (query: DeliveryQuery<'/api/delivery/trust'> = {}): Promise<DeliveryTrust> =>
    unwrap(client.GET('/api/delivery/trust', { params: { query } })),
  deliveryHistory: (namespace = '', stage = '', query: DeliveryQuery<'/api/delivery/history'> = {}): Promise<DeliveryHistory> =>
    unwrap(client.GET('/api/delivery/history', {
      params: { query: { ...query, namespace: namespace || undefined, stage: stage || undefined } },
    })),
  deliveryBlame: (namespace: string, stage: string, digest = '', cluster?: string): Promise<DeliveryBlame> =>
    unwrap(client.GET('/api/delivery/blame', { params: { query: { namespace, stage, digest: digest || undefined, cluster: cluster || undefined } } })),
  deliveryUndo: (namespace: string, name: string, stage = ''): Promise<DeliveryUndo> =>
    unwrap(client.GET('/api/delivery/undo', { params: { query: { namespace, name, stage: stage || undefined } } })),
  deliverySteps: (query: DeliveryQuery<'/api/delivery/steps'>): Promise<DeliverySteps> =>
    unwrap(client.GET('/api/delivery/steps', { params: { query } })),
  deliveryProgress: (namespace: string, stage: string, cluster?: string): Promise<DeliveryProgress> =>
    unwrap(client.GET('/api/delivery/progress', { params: { query: { namespace, stage, cluster: cluster || undefined } } })),
  deliveryLifecycle: (query: DeliveryQuery<'/api/delivery/lifecycle'>): Promise<DeliveryLifecycle> =>
    unwrap(client.GET('/api/delivery/lifecycle', { params: { query } })),
  deliveryRecord: (namespace: string, stage: string, id: string, cluster?: string): Promise<DeliveryRecord> =>
    unwrap(client.GET('/api/delivery/record', { params: { query: { namespace, stage, id, cluster: cluster || undefined } } })),
  deliveryRefusals: (): Promise<DeliveryRefusals> => unwrap(client.GET('/api/delivery/refusals')),
  deliveryOperation: (namespace: string, name: string): Promise<DeliveryOperation> =>
    unwrap(client.GET('/api/delivery/operations/{namespace}/{name}', { params: { path: { namespace, name } } })),
  deliveryPlan: (body: DeliveryRequest): Promise<DeliveryPlan> =>
    unwrap(client.POST('/api/delivery/plan', { body })),
  deliveryPropose: (body: DeliveryRequest): Promise<CreatedResponse<'/api/delivery/operations'>> =>
    unwrap(client.POST('/api/delivery/operations', { body })),
  deliveryDecide: (
    namespace: string, name: string, decision: DeliveryDecision, note = '',
  ): Promise<CreatedResponse<'/api/delivery/operations/{namespace}/{name}/decision'>> =>
    unwrap(client.POST('/api/delivery/operations/{namespace}/{name}/decision', {
      params: { path: { namespace, name } }, body: { decision, note: note || undefined },
    })),
  deliveryDay2Facts: (namespace: string, stage: string) =>
    unwrap(client.GET('/api/delivery/day2-facts', { params: { query: { namespace, stage } } })),
  deliveryLogs: (namespace: string, service: string, tail?: number) =>
    unwrap(client.GET('/api/delivery/logs', { params: { query: { namespace, service, ...(tail ? { tail } : {}) } } })),
  deliveryLadderConfirm: (proposalDigest: string): Promise<CreatedResponse<'/api/delivery/ladder/confirmation'>> =>
    unwrap(client.POST('/api/delivery/ladder/confirmation', { body: { proposalDigest } })),
  fleetClusterApprove: (uid: string, keyID: string, name?: string): Promise<CreatedResponse<'/api/fleet/clusters/{uid}/approval'>> =>
    unwrap(client.POST('/api/fleet/clusters/{uid}/approval', { params: { path: { uid } }, body: { keyID, ...(name ? { name } : {}) } })),
  deliveryCancel: (namespace: string, name: string): Promise<DeleteResponse<'/api/delivery/operations/{namespace}/{name}'>> =>
    unwrap(client.DELETE('/api/delivery/operations/{namespace}/{name}', {
      params: { path: { namespace, name } },
    })),
};
