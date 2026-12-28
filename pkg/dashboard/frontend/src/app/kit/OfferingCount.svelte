<script lang="ts">
  // OfferingCount: the catalog's count sentence over the served figures (pkg/facts offerings.all and
  // offerings.requestable, in the page's filter), each number drawn through FactFig: all is the sum of what you can add
  // and what is under Not available to you (the declared ones you cannot add and what Pacto found running), R13-02. label: the filter's name, when one
  // narrows the catalog; here: the page draws the Not available to you fold itself (cold test 17 M9).
  import FactFig from './FactFig.svelte';
  import type { Fact } from '../data/fact.svelte.ts';
  let { all, mine, label = '', here = true }: { all: Fact; mine: Fact; label?: string; here?: boolean } = $props();
</script>

{#if all.state === 'loading' || mine.state === 'loading'}…{:else if all.state !== 'known' || mine.state !== 'known'}Pacto cannot tell how many offerings {label ? `in ${label} ` : ''}you can add.{:else if !all.total}Pacto knows no offering {label ? `in ${label}` : 'to add to a service'} yet.{:else}{label ? `In ${label}, you` : 'You'} can add {#if mine.total === all.total && all.total === 1}the one offering{:else if mine.total === all.total}all <FactFig f={all} bare /> offerings{:else}<FactFig f={mine} bare /> of the <FactFig f={all} bare /> offerings{/if} Pacto knows{label ? '' : ' for your services'}{mine.total < all.total ? `; the rest are under Not available to you${here || label ? '' : ' on Offerings'}` : ''}.{/if}
