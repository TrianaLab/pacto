import { wordOf } from '../app/data/states.ts';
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
// Every category the server sends has its words in the server's States (pkg/facts States attention.category, RC06);
// entityLabels.test.ts holds the two lists equal both ways against the OpenAPI copy of the Go enum.
export function attentionCategoryLabel(c: string | undefined): string {
  return (c && wordOf('attention.category', c)) || c || 'Other';
}
