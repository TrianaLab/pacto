<script lang="ts">
  // The mockup's winsCard(): outcomes before asks. Each line opens the real record; with none on record the frame says so.
  import type { Win } from '../../data/api/entity.ts';
  let { W, id, max = 4, of }: { W: Win[]; id: string; max?: number; of: string } = $props();
</script>

<section class="wins" aria-labelledby="w-{id}"><h2 id="w-{id}">What Pacto did for you <span class="more">last 24 hours</span></h2>{#if W.length}<ul class="winl">{#each W.slice(0, max) as w (w.t)}<li><a href={w.h}><span class="g g-ok" aria-hidden="true">✓</span><span class="wt" title={w.s}><b>{w.t}</b></span></a></li>{/each}</ul>{:else}<p class="more">Nothing Pacto did for {of} in the last 24 hours is on record.</p>{/if}</section>
