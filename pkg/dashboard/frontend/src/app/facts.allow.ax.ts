// The facts allowlist of lane ax (see facts.arch.test.ts). Only lane ax edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_AX: Record<string, AllowEntry> = {
  'kit/AuditSection.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'kit/ChainOne.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'kit/TimelineFilters.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/changes/HistorySection.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/changes/ViewChanges.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/delivery/DlvHistoryView.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/delivery/DlvNow.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  'views/delivery/DlvPublished.svelte': ['ax', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
  'views/delivery/EnvPanel.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/delivery/GateDialog.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/delivery/GateRule.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/delivery/LadderPanel.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/delivery/ViewStage.svelte': ['ax', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
  'views/delivery/delivery.ts': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/ViewContract.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/entity/ViewTarget.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/ops/AudCard.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/AudChain.svelte': ['ax', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
  'views/ops/AudStrip.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/ops/CostLens.svelte': ['ax', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/HomeFigs.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/ops/TouchedLens.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/ops/ViewAudit.svelte': ['ax', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
  'views/ops/ViewMetrics.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/ops/ViewRuns.svelte': ['ax', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
};
