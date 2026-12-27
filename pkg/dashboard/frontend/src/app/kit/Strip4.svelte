<script module lang="ts">
  export type Dim = { s: 'ok' | 'warn' | 'err' | 'unknown'; r: string; pk?: string };
  export type Status = { dims: Record<'contract' | 'runtime' | 'deps' | 'health', Dim>; worst: string; wd: string | null; headline: string };
</script>

<script lang="ts">
  import { drillKey } from '../data/shell/home.ts';
  import { glyphOf, wordOf } from '../data/states.ts';
  // strip4(): one truth per entity, four named dimensions (contract valid, runtime conforms, dependencies
  // fit, health) and the headline, the worst dimension with its reason. A tile that is not fine opens its drill, the whole
  // card and not only its glyph (W13: the red Runtime conforms card did nothing when clicked).
  // cold test 17 C3: a tile that is not fine says its reason under its word, never only on hover
  // headline: false where the page header already says the verdict in one sentence (the service page)
  let { name, status, headline = true }: { name: string; status: Status | null; headline?: boolean } = $props();
  const DIMN: Record<string, string> = { contract: 'Contract valid', runtime: 'Runtime conforms', deps: 'Dependencies fit', health: 'Health' };
</script>

{#if status}<div class="strip4" role="group" aria-label="Status of {name}">{#each ['contract', 'runtime', 'deps', 'health'] as const as k (k)}{@const x = status.dims[k]}<span class="s4 s4-{x.s}" title={x.r} data-drill={x.s !== 'ok' ? x.pk || drillKey(name, k) : undefined} data-reason={x.s !== 'ok' ? DIMN[k] + ': ' + x.r : undefined}><span class="g g-{x.s}" aria-hidden="true">{glyphOf(x.s)}</span><span class="s4n">{DIMN[k]}</span><span class="s4w">{wordOf('tone.tri', x.s)}</span>{#if x.s !== 'ok' && x.r}<span class="s4r" data-s4r={k}>{x.r}</span>{/if}</span>{/each}</div>{#if headline}<p class="headline hl-{status.worst}">{#if status.wd}<span class="g g-{status.worst}" data-drill={status.dims[status.wd as 'contract'].pk || drillKey(name, status.wd)} data-reason={status.headline}>{glyphOf(status.worst)}</span>{:else}<span class="g g-ok" aria-hidden="true">✓</span>{/if}{' ' + status.headline}</p>{/if}{/if}
