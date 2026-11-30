<script lang="ts">
  // The mockup's winsCard(): what Pacto did for you in the last 24 hours, outcomes before asks, each one opening its
  // list. The counts are the run records' (get-stats); without run records the card says so.
  import type { Win } from '../../data/api/home.ts';
  let { wins, id = 'h', compact = false, max = 4 }: { wins: Win[] | null; id?: string; compact?: boolean; max?: number } = $props();
</script>

<section class="wins{compact ? ' compact' : ''}" aria-labelledby="w-{id}"><h2 id="w-{id}">What Pacto did for you <span class="more">last 24 hours</span></h2>{#if wins?.length}<ul class="winl">{#each wins.slice(0, max) as w (w.t)}<li><a href={w.h}><span class="g g-ok" aria-hidden="true">✓</span><span class="wt" title={w.s}><b>{w.t}</b></span></a></li>{/each}</ul>{:else if wins}<p class="more">No gate ran in the last 24 hours.</p>{:else}<p class="more">Pacto reads no run records here, so what it did is unknown.</p>{/if}</section>
