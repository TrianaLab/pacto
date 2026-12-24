<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import { tempFigs } from '../../data/delivery.ts';
  // lmSide(): the temporary environments, one box beside the order, soonest to expire first, and each
  // environment the promoter proposes from what it found, until a person confirms it; it opens the
  // proposal's decision page, where the confirmation is.
  import { envSummary } from './delivery.ts';
  import type { Temp } from '../../data/api/delivery.ts';
  let { temp, proposed = [], dim, onenv }: { temp: Temp[]; proposed?: { name: string; source: string }[]; dim: boolean; onenv: (id: string, why: boolean) => void } = $props();
  const now = Date.now();
  const tf = $derived(tempFigs(temp, now));
  const soon = $derived(tf.soon);
  const gone = $derived(tf.gone);
</script>

{#if temp.length || proposed.length}<div class="lm-side">{#if temp.length}<section class="lm-n tmp{dim ? ' dim' : ''}" data-env="temporary" aria-labelledby="lmn-temporary"><h3 class="lm-nh"><button type="button" class="lm-nb" id="lmn-temporary" data-envd="temporary" onclick={() => onenv('temporary', false)}>Temporary</button><span class="lm-nc" {...figAttrs('delivery.temporary')}>{tf.total}</span></h3><div class="lm-dots" role="img" aria-label={envSummary(temp)}><span class="lm-dg"><span class="lm-ds">{#each temp as e (e.name)}<i class="lmd lmd-{e.expired ? 'held' : 'rolling'}"></i>{/each}</span></span></div><p class="lm-nf">{#if soon}<span><span class="g g-wait" aria-hidden="true">⧗</span>{soon === 1 ? '1 expires soon' : `${soon} expire soon`}</span>{/if}{#if gone}<span><span class="g g-warn" aria-hidden="true">▲</span>{gone} expired</span>{/if}<button type="button" class="linkb" data-envd="temporary" data-why="1" aria-label="Why temporary environments?" onclick={() => onenv('temporary', true)}>Why?</button></p></section>{/if}{#each proposed as r (r.name)}<section class="lm-n tmp inf{dim ? ' dim' : ''}" data-env={r.name} aria-labelledby="lmn-p-{r.name}"><h3 class="lm-nh"><a class="lm-nb" id="lmn-p-{r.name}" href="#/delivery/decisions/ladder-{encodeURIComponent(proposed.map((x) => x.name).join('-'))}">{r.name}</a><span class="lm-nc">proposed</span></h3><p class="lm-nf"><span>{r.source}</span></p></section>{/each}</div>{/if}
