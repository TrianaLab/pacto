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
import type { components } from './generated/schema';
export type AttentionCategory = components['schemas']['ProductAttentionItem']['category'];
// Every category the server sends has words (a Record over the generated enum: a new category does not compile until it is
// named here); entityLabels.test.ts holds the two lists equal both ways against the OpenAPI copy of the Go enum.
export const ATTENTION_CATEGORY_LABEL: Record<AttentionCategory, string> = {
  'non-compliant': 'Not compliant', unknown: 'Compliance unknown', stale: 'Stale evidence', invalid: 'Invalid contract',
  'cross-environment': 'Call across environments', health: 'Health check failing', provisioning: 'Resource provisioning',
  readiness: 'Readiness gate', unresolved: 'Unresolved revision', 'out-of-range': 'Version out of range', lifecycle: 'Deprecated provider',
  undeclared: 'Undeclared dependency', 'golden-path': 'Golden path running', knowledge: 'Knowledge gap', unowned: 'No declared owner',
  cluster: 'Member cluster', adoption: 'No CI connected', vulnerability: 'Open vulnerability',
};
export function attentionCategoryLabel(c: string | undefined): string {
  return (c && ATTENTION_CATEGORY_LABEL[c as AttentionCategory]) || c || 'Other';
}

// ── business domain and target environment ──────────────────────────────────
/** The businessDomain filter values for the services with no domain and for those
 *  whose domain Pacto cannot tell. Neither is a domain slug. */
export const NO_DOMAIN = '(none)';
