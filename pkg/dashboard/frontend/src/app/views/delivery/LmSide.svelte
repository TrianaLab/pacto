<script lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import FactList from '../../kit/FactList.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact } from '../../data/fact.svelte.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import FactFig from '../../kit/FactFig.svelte';
  // lmSide(): the temporary environments, one box beside the order, soonest to expire first, and each
  // environment the promoter proposes from what it found, until a person confirms it; it opens the
  // proposal's decision page, where the confirmation is.
  import { factSaid } from '../../data/fact.svelte.ts';
  import { agree } from '../../../lib/format.ts';
  import type { Temp } from '../../data/api/delivery.ts';
  let { temp, proposed = [], dim, onenv }: { temp: Temp[]; proposed?: { name: string; source: string }[]; dim: boolean; onenv: (id: string, why: boolean) => void } = $props();
  // the temporary environments expiring within a day and those expired, served (pkg/facts delivery.temporarySoon, .temporaryExpired)
  // RC12: the dots are the served delivery.temporary rows (names), the answer the box's figure counts
  // the page's Showing: a team's temporary environments are its services' (pkg/facts tempScopes)
  const soon = $derived(fact('delivery.temporarySoon', homeScope())), gone = $derived(fact('delivery.temporaryExpired', homeScope())), all = $derived(fact('delivery.temporary', homeScope()));
</script>

{#if temp.length || proposed.length}<div class="lm-side">{#if temp.length}<section class="lm-n tmp{dim ? ' dim' : ''}" data-env="temporary" aria-labelledby="lmn-temporary"><h3 class="lm-nh"><button type="button" class="lm-nb" id="lmn-temporary" data-envd="temporary" onclick={() => onenv('temporary', false)}>Temporary</button><span class="lm-nc" {...figAttrs('delivery.temporary')}><FactFig f={all} bare /></span></h3><FactList k="delivery.temporary" at={homeScope()} per={400} page="tmpp" label="the temporary environments">{#snippet list(rs)}{@const rows = rs.map(rowText)}<div class="lm-dots" role="img" aria-label="{factSaid(all)}{gone.state !== 'known' || gone.total ? `, ${factSaid(gone)} expired` : ''}"><span class="lm-dg"><span class="lm-ds">{#each rows.map((n) => temp.find((e) => e.name === n) ?? { name: n, expired: false }) as e (e.name)}<i class="lmd lmd-{e.expired ? 'held' : 'rolling'}"></i>{/each}</span></span></div>{/snippet}</FactList><p class="lm-nf">{#if soon.state !== 'loading' && (soon.state !== 'known' || soon.total)}<span><span class="g g-wait" aria-hidden="true">⧗</span><FactFig f={soon} bare /> {agree(soon.state === 'known' ? soon.total : null, 'expires', 'expire')} soon</span>{/if}{#if gone.state !== 'loading' && (gone.state !== 'known' || gone.total)}<span><span class="g g-warn" aria-hidden="true">▲</span><FactFig f={gone} bare /> expired</span>{/if}<button type="button" class="linkb" data-envd="temporary" data-why="1" aria-label="Why temporary environments?" onclick={() => onenv('temporary', true)}>Why?</button></p></section>{/if}{#each proposed as r (r.name)}<section class="lm-n tmp inf{dim ? ' dim' : ''}" data-env={r.name} aria-labelledby="lmn-p-{r.name}"><h3 class="lm-nh"><a class="lm-nb" id="lmn-p-{r.name}" href="#/delivery/decisions/ladder-{encodeURIComponent(proposed.map((x) => x.name).join('-'))}">{r.name}</a><span class="lm-nc">proposed</span></h3><p class="lm-nf"><span title={r.source}>found running</span></p></section>{/each}</div>{/if}
