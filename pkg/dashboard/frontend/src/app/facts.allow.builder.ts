// The facts allowlist of lane builder (see facts.arch.test.ts). Only lane builder edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

// R9 (M-S1): the widened derive rule caught iso/scenes.ts; lane builder deletes it by reading data/status.ts
export const ALLOW_BUILDER: Record<string, AllowEntry> = {
  'iso/scenes.ts': ['builder', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/arrives/ServiceBuilder.svelte': ['builder', 'R10 S0 widened count: shows a count kept under a local alias; reads a registry fact', ['count']],
};
