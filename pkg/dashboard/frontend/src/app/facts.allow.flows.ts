// The facts allowlist of lane flows (see facts.arch.test.ts). Only lane flows edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_FLOWS: Record<string, AllowEntry> = {
  'kit/ChangeFlow.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/arrives/BuildPath.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/arrives/CfOther.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/arrives/CfView.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/arrives/ExceptionForm.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/arrives/VexForm.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/arrives/ViewRegistry.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/arrives/ViewRepo.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/arrives/ViewSettings.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/arrives/ViewVuln.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/entity/ViewExternal.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/offerings/Impl.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/offerings/Shape.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/offerings/ViewChooser.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/offerings/ViewGoldenPath.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/offerings/ViewMyRequests.svelte': ['flows', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/offerings/ViewOffering.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  'views/offerings/ViewOfferings.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/offerings/ViewRequestResult.svelte': ['flows', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/ViewAddCluster.svelte': ['flows', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/ops/ViewConnect.svelte': ['flows', 'infers one state from another; reads data/status.ts', ['derive']],
};
