// The facts allowlist of lane sources (see facts.arch.test.ts). Only lane sources edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SOURCES: Record<string, AllowEntry> = {
  'Frame.svelte': ['sources', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
  'kit/DelMenu.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'kit/entities.ts': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'kit/Prereqs.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'kit/Res.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'kit/TodoRail.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'RenderView.svelte': ['sources', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
  'Root.svelte': ['sources', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
  'views/entity/OpsGroup.svelte': ['sources', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/ViewDataBox.svelte': ['sources', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
};
