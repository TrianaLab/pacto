// The facts allowlist of lane ax (see facts.arch.test.ts). Only lane ax edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_AX: Record<string, AllowEntry> = {
  'views/entity/ViewCluster.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/Producers.svelte': ['ax', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
  'views/ops/SrcHub.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/SrcRepos.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/ops/ViewSource.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
};
