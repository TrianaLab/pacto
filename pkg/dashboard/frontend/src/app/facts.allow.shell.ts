// The facts allowlist of lane shell (see facts.arch.test.ts). Only lane shell edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SHELL: Record<string, AllowEntry> = {
  'views/entity/SvcLadder.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/ViewInferred.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/ViewService.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/home/FedSection.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/home/RenderBelow.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
};
