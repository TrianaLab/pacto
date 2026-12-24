// The facts allowlist of lane sources (see facts.arch.test.ts). Only lane sources edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SOURCES: Record<string, AllowEntry> = {
  'Frame.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'Root.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/ViewCluster.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/Producers.svelte': ['sources', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
  'views/ops/SrcHub.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/SrcRepos.svelte': ['sources', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/ops/ViewSource.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
};
