// The facts allowlist of lane shell (see facts.arch.test.ts). Only lane shell edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_SHELL: Record<string, AllowEntry> = {
  'views/entity/SvcLadder.svelte': ['shell', 'infers one state from another; reads data/status.ts; R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['derive', 'helper']],
  'views/entity/ViewInferred.svelte': ['shell', 'infers one state from another; reads data/status.ts; R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['derive', 'helper']],
  'views/entity/ViewService.svelte': ['shell', 'infers one state from another; reads data/status.ts; R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['derive', 'helper']],
  'views/home/FedSection.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'views/home/RenderBelow.svelte': ['shell', 'infers one state from another; reads data/status.ts', ['derive']],
  'kit/Deltas.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'kit/SchemaForm.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'map/FleetMap.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/EntityPage.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/OwnerEdit.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/SecSection.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/TeamCard.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/ViewDomain.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/ViewOwner.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/entity/ViewPerson.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/DrillCause.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/HomeLead.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/MapList.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/OvFolds.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/RenderDrill.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/RenderOvLead.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/SecLens.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/ViewHome.svelte': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
  'views/home/cause.ts': ['shell', 'R10 S0: calls a raw counting primitive (countOf/countWhere/sumOf); reads a named fact of data/facts.registry.ts', ['helper']],
};
