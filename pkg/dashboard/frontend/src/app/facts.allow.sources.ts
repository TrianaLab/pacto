// The facts allowlist of lane sources (see facts.arch.test.ts). Only lane sources edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SOURCES: Record<string, AllowEntry> = {
};
