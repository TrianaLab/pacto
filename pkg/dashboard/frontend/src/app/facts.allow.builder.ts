// The facts allowlist of lane builder (see facts.arch.test.ts). Only lane builder edits this file; an entry is deleted when its
// file moves onto the data/ selectors. Adding an entry fails the ratchet (facts.allow.count).
import type { AllowEntry } from './facts.allow.ts';

export const ALLOW_BUILDER: Record<string, AllowEntry> = {
  'iso/scenes.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; infers one state from another; reads data/status.ts', ['raw', 'derive']],
  'kit/PendingDrafts.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
  'views/arrives/AvailEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'views/arrives/BuildAdvanced.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
  'views/arrives/BuildCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['raw', 'count', 'await', 'empty']],
  'views/arrives/BuildOfferPage.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
  'views/arrives/Bundled.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
  'views/arrives/CanonEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'views/arrives/canvas.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
  'views/arrives/ConnectionEnv.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
  'views/arrives/CreateMenu.svelte': ['builder', 'decides a permission itself; reads canAct (data/facts.ts)', ['perm']],
  'views/arrives/ImplEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
  'views/arrives/ImportCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'views/arrives/MapReview.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
  'views/arrives/OpsCard.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'views/arrives/review.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; infers one state from another; reads data/status.ts', ['raw', 'derive']],
  'views/arrives/SelfBanner.svelte': ['builder', 'writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['empty']],
  'views/arrives/ServiceBuilder.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components; writes an empty notice by hand; draws it with kit/Empty (its cause and the fixing action)', ['raw', 'perm', 'count', 'derive', 'await', 'empty']],
  'views/arrives/ShareCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  'views/arrives/ViewBuild.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
};
