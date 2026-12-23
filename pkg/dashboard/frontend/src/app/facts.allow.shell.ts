// The facts allowlist of lane shell (see facts.arch.test.ts). Only lane shell edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SHELL: Record<string, AllowEntry> = {
  'kit/homeFigs.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'kit/SchemaForm.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'map/FleetMap.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
  'map/FleetTable.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'map/focus.svelte.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'map/QSuggest.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'PageHeader.svelte': ['shell', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
  'views/entity/EntityPage.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/entity/SecSection.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  'views/entity/SvcLadder.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/entity/TeamCard.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/entity/ViewDomain.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/entity/ViewInferred.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  'views/entity/ViewOwner.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/entity/ViewPerson.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/entity/ViewService.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  'views/home/cause.ts': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/DrillCause.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/HomeLead.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/MapList.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/OvFolds.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/RenderDrill.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/RenderOvLead.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/SecLens.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
  'views/home/ViewHome.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
};
