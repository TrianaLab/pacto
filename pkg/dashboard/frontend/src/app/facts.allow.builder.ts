// The facts allowlist of lane builder (see facts.arch.test.ts). Only lane builder edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

// R7 round 8: every builder file reads its facts through data/ and data/builder/ selectors; the list is empty and stays so
export const ALLOW_BUILDER: Record<string, AllowEntry> = {};
