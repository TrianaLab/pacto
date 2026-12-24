// The facts allowlist of lane shell (see facts.arch.test.ts). Only lane shell edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SHELL: Record<string, AllowEntry> = {
  'kit/Deltas.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'kit/Lbx.svelte': ['shell', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/entity/OwnerEdit.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'empty']],
  'views/entity/SecSection.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/SvcLadder.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/ViewDomain.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/entity/ViewInferred.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/entity/ViewOwner.svelte': ['shell', 'infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['derive', 'empty']],
  'views/entity/ViewPerson.svelte': ['shell', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/entity/ViewService.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['count', 'derive', 'empty']],
  'views/home/DrillCause.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/FedSection.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/home/MapList.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/OvFolds.svelte': ['shell', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/home/RenderBelow.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/home/RenderDrill.svelte': ['shell', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/home/SecLens.svelte': ['shell', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/home/ViewHome.svelte': ['shell', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
};
