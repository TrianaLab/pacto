// The facts allowlist of lane ax (see facts.arch.test.ts). Only lane ax edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_AX: Record<string, AllowEntry> = {
  'kit/prompts.ts': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/entity/ViewCluster.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  'views/entity/ViewContract.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  'views/entity/ViewTarget.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
};
