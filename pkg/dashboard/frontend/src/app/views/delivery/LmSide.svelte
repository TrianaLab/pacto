<script lang="ts">
  // The mockup's lmSide(): the temporary environments, one box beside the order, soonest to expire first.
  import { envSummary } from './delivery.ts';
  import type { Temp } from '../../data/api/delivery.ts';
  let { temp, dim, onenv }: { temp: Temp[]; dim: boolean; onenv: (id: string, why: boolean) => void } = $props();
  const now = Date.now();
  const soon = $derived(temp.filter((e) => !e.expired && e.expires && Date.parse(e.expires) - now <= 864e5).length);
  const gone = $derived(temp.filter((e) => e.expired).length);
</script>

{#if temp.length}<div class="lm-side"><section class="lm-n tmp{dim ? ' dim' : ''}" data-env="temporary" aria-labelledby="lmn-temporary"><h3 class="lm-nh"><button type="button" class="lm-nb" id="lmn-temporary" data-envd="temporary" onclick={() => onenv('temporary', false)}>Temporary</button><span class="lm-nc">{temp.length}</span></h3><div class="lm-dots" role="img" aria-label={envSummary(temp)}><span class="lm-dg"><span class="lm-ds">{#each temp as e (e.name)}<i class="lmd lmd-{e.expired ? 'held' : 'rolling'}"></i>{/each}</span></span></div><p class="lm-nf">{#if soon}<span><span class="g g-wait" aria-hidden="true">⧗</span>{soon} expire soon</span>{/if}{#if gone}<span><span class="g g-warn" aria-hidden="true">▲</span>{gone} expired</span>{/if}<button type="button" class="linkb" data-envd="temporary" data-why="1" aria-label="Why temporary environments?" onclick={() => onenv('temporary', true)}>Why?</button></p></section></div>{/if}
