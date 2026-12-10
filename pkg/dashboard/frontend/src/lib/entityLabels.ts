/**
 * Pure, user-facing labels for the two identity dimensions and entity kinds.
 *
 * The dashboard replaces internal ontology with product language and, per
 * requirement H, distinguishes revision-match certainty from content
 * retrievability visibly. These are the ONE source of those labels/tones so a
 * component never hard-codes "exact" strings inconsistently.
 */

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

// ── business domain and target environment ──────────────────────────────────
/** The businessDomain filter values for the services with no domain and for those
 *  whose domain Pacto cannot tell. Neither is a domain slug. */
export const NO_DOMAIN = '(none)';
