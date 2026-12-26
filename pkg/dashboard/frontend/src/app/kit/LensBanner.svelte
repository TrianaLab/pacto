<script lang="ts" module>
  // R5-18 (RC32): the one lens banner. Every lens of the page state (?lens=, kit/scope.ts) says the same three things in the
  // same place on every tab and grouping: which lens is on, what it narrows, and its one exit, a visible link Tab reaches.
  // The Security lens and the unowned lens were two different components (a card and a pill) with different exits.
  // the lenses live with the page state (kit/scope.ts LENSES), which every door writes through (lensHref)
  import { LENSES } from './scope.ts';
  export { LENSES };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { lensHref, lensScope } from './scope.ts';
  import { nav } from '../ui.svelte.ts';
  // lens: the ?lens= value; detail: the lens's own sentence (Security names its worst advisory), from the page's selectors
  let { lens, detail }: { lens: string; detail?: Snippet } = $props();
  const L = $derived(LENSES[lens] ?? (lens ? [lens, lens] : null));
</script>

<!-- R14-24 (RC63): the sentence is one flex item, so its count links stay inline in it, never each on a line of its own -->
{#if L}<div class="modebar" id="modebar" role="status" data-lens={lens}><span data-lens-said><b>{L[0]} lens.</b> Showing {L[1]} {(void nav.hash, lensScope(lens))}.{#if detail}{' '}{@render detail()}{/if}</span> <a class="btn" href={lensHref('', { exc: '' })} data-lens-leave={lens}>Leave the {L[0]} lens</a></div>{/if}
