<script lang="ts">
  // buildLevel(): the one line every Build screen opens with, naming its level of abstraction (maintainer, 2026-12-17:
  // building is choosing how deep to go). 'platform' is the plane, apart from the levels. A screen passes its level to
  // its Crumb, which draws this on the breadcrumb's row. Cold test 11 C15: a short label, "Level 1: service"; what the
  // level is and what the next one down would let you change sit behind "What is a level?", so no jargon crowds the row.
  // The words come from BUILD_LEVELS alone.
  import { BUILD_LEVELS } from './vocab.ts';

  let { n }: { n: number | 'platform' } = $props();
  const here = $derived(typeof n === 'number' ? BUILD_LEVELS[n - 1] : null);
  const down = $derived(typeof n === 'number' ? BUILD_LEVELS[n] : null);
</script>

<span class="bk-level" data-bk-level={n}><b>{#if here}Level {n}: {here[0]}{:else}The platform{/if}</b> <details class="bk-lvhelp"><summary class="linkb">What is a level?</summary><span class="bk-lvwhy" data-bk-lvwhy>{#if here}Building is choosing how deep to go, in {BUILD_LEVELS.length} levels. Level {n}, the {here[0]}: {here[1]}.{#if down} One level down, the {down[0]}: {down[1]}.{:else} The deepest level.{/if}{:else}The platform is where and under which rules every level runs, apart from the {BUILD_LEVELS.length} levels.{/if}</span></details></span>

<style>
  .bk-level { position: relative; }
  .bk-lvhelp { display: inline; }
  .bk-lvhelp summary { display: inline; cursor: pointer; list-style: none; }
  .bk-lvhelp summary::-webkit-details-marker { display: none; }
  /* in the flow, never over the header: an open help that floated covered the controls beside it */
  .bk-lvhelp[open] .bk-lvwhy { display: block; max-inline-size: 28rem; padding: var(--sp-2); background: var(--c-surface-raised); border: 1px solid var(--c-border); border-radius: var(--radius-sm); text-align: start; }
</style>
