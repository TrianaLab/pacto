// The facts allowlist of lane flows (see facts.arch.test.ts). Only lane flows edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_FLOWS: Record<string, AllowEntry> = {
  'views/delivery/DlvDecision.svelte': ['flows', 'R10 R9-17: links the Audit log by a free-text search; reads data/ax/events.ts objectAuditHref (exact object and digest)', ['auditq']],
  'views/offerings/ViewRequestResult.svelte': ['flows', 'R10 R9-17: links the Audit log by a free-text search; reads data/ax/events.ts objectAuditHref (exact object and digest)', ['auditq']],
};
