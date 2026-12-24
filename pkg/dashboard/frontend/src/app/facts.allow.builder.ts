// The facts allowlist of lane builder (see facts.arch.test.ts). Only lane builder edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

// R9 (M-S1): iso/scenes.ts reads its Stage and ladder states from data/status.ts (stageState, stageWaits, knownTone); R12: the
// builder's count entry was the detector reading a for header's index as a counter: no entry left
export const ALLOW_BUILDER: Record<string, AllowEntry> = {
};
