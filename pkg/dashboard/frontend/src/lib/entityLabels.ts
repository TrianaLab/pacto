/**
 * Pure, user-facing labels for the two identity dimensions and entity kinds.
 *
 * The dashboard replaces internal ontology with product language and, per
 * requirement H, distinguishes revision-match certainty from content
 * retrievability visibly. These are the ONE source of those labels/tones so a
 * component never hard-codes "exact" strings inconsistently.
 */

// ── relationship difference: see differenceLabel/differenceTone in lib/graphState.ts ──

// provenanceLabel names where a relationship's knowledge came from. The wire enum
// (pkg/fleet/neighborhood.go) has THREE values: a merged edge carries the combined
// "declared+observed", which had no case here and so printed as the raw wire token.
export function provenanceLabel(p: string | undefined): string {
  switch (p) {
    case 'declared': return 'Expected';
    case 'observed': return 'Observed';
    case 'declared+observed': return 'Expected and observed';
    case 'inferred': return 'Inferred';
    default: return p || '';
  }
}

// ── attention categories ─────────────────────────────────────────────────────
// The backend enum (pkg/fleet/product.go) is the wire truth; these are the words a
// first-time user reads.
export function attentionCategoryLabel(c: string | undefined): string {
  switch (c) {
    case 'non-compliant': return 'Not compliant';
    case 'unknown': return 'Compliance unknown';
    case 'stale': return 'Stale evidence';
    case 'invalid': return 'Invalid contract';
    case 'cross-environment': return 'Call across environments';
    case 'health': return 'Health check failing';
    case 'provisioning': return 'Resource provisioning';
    case 'readiness': return 'Readiness gate';
    case 'unresolved': return 'Unresolved revision';
    case 'out-of-range': return 'Version out of range';
    case 'lifecycle': return 'Deprecated provider';
    case 'undeclared': return 'Undeclared dependency';
    case 'golden-path': return 'Golden path running';
    case 'knowledge': return 'Knowledge gap';
    case 'unowned': return 'No declared owner';
    case 'cluster': return 'Member cluster';
    case 'adoption': return 'No CI connected';
    case 'vulnerability': return 'Open vulnerability';
    default: return c || 'Other';
  }
}

/** The cause each attention code names (pkg/fleet/health.go and knowledge.go). */
const ATTENTION_CAUSES: Record<string, string> = {
  COLLECTION_FAILED: 'The collector failed to read the evidence',
  HEALTH_FAILING: 'The health check is failing',
  EVIDENCE_STALE: "The evidence is older than the source's freshness window",
  OBSERVATION_UNSUPPORTED: 'This cannot be observed in this environment',
  EVIDENCE_INSUFFICIENT: 'The evidence cannot confirm or contradict the contract',
  EVIDENCE_MISSING: 'No evidence was collected',
  CONTRACT_UNREADABLE: 'No contract of this service could be read',
  INTERFACE_DOCS_UNREAD: 'The interface documents the contract names could not be read',
  SUMMARY_UNKNOWN: 'Sources report different summaries or none could be read',
  DOMAIN_UNKNOWN: 'Sources report different business domains or none could be read',
  PLACEMENT_UNKNOWN: 'Pacto cannot see every place this service runs',
  NO_SUMMARY: 'The contract declares no summary',
  NO_DOMAIN: 'The contract declares no business domain',
  NO_INTERFACE_DOCS: 'An interface declares no document',
  NOT_DEPLOYED: 'No source reports an operational target of this service',
  UNVERIFIED_CAPABILITY: 'An extension capability no evaluator or trusted producer checks',
  INFERRED_PROVIDER: 'A dependency range points at an inferred contract, so Pacto never checks it',
  CROSS_ENVIRONMENT_CALL: 'A workload in one environment calls a workload in another',
  CROSS_ENVIRONMENT_PREVIEW_CALL: 'A workload calls a workload in a preview environment',
  CLUSTER_ISSUER_DIFFERS: "Member clusters refuse this hub's sign-in tokens, so reads there use a group mapping",
  REPOSITORY_NO_CI: 'A declared service names this repository as its source and no CI publish from it was verified',
};
/** attentionCause words an attention item's code, or returns the code itself. */
export function attentionCause(code: string | undefined): string {
  return (code && ATTENTION_CAUSES[code]) || code || '';
}

// ── business domain and target environment ──────────────────────────────────
/** The businessDomain filter values for the services with no domain and for those
 *  whose domain Pacto cannot tell. Neither is a domain slug. */
export const NO_DOMAIN = '(none)';
