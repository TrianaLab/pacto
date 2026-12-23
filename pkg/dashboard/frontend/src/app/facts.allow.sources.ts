// The facts allowlist of lane sources (see facts.arch.test.ts). Only lane sources edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SOURCES: Record<string, AllowEntry> = {
  'Frame.svelte': ['sources', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
  'kit/Prereqs.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'RenderView.svelte': ['sources', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
  'Root.svelte': ['sources', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
};
