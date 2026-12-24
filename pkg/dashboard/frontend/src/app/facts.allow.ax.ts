// The facts allowlist of lane ax (see facts.arch.test.ts). Only lane ax edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_AX: Record<string, AllowEntry> = {
  'kit/prompts.ts': ['ax', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/changes/AggDiff.svelte': ['ax', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/changes/HistorySection.svelte': ['ax', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/changes/ViewChanges.svelte': ['ax', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/ViewContract.svelte': ['ax', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts; R10 S0 widened derive: reads a state word for its truth; reads data/status.ts', ['helper', 'derive']],
  'views/entity/ViewTarget.svelte': ['ax', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
};
