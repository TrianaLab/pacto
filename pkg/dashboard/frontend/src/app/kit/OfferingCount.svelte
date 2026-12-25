<script lang="ts">
  // OfferingCount: the catalog's count sentence over the served figures (pkg/facts offerings.declared and
  // offerings.requestable, in the page's filter), each number drawn through FactFig. label: the filter's name, when one
  // narrows the catalog; here: the page draws the Not available to you fold itself (cold test 17 M9).
  import FactFig from './FactFig.svelte';
  import type { Fact } from '../data/fact.svelte.ts';
  let { all, mine, label = '', here = true }: { all: Fact | null | undefined; mine: Fact | null | undefined; label?: string; here?: boolean } = $props();
</script>

{#if !all?.known || !mine?.known}…{:else if !all.total}The platform offers nothing {label ? `in ${label}` : 'to add to a service'} yet.{:else}{label ? `In ${label}, you` : 'You'} can add {#if mine.total === all.total && all.total === 1}the one offering{:else if mine.total === all.total}all <FactFig f={all} bare /> offerings{:else}<FactFig f={mine} bare /> of the <FactFig f={all} bare /> offerings{/if} the platform offers{label ? '' : ' to your services'}{mine.total < all.total ? `; the rest are under Not available to you${here || label ? '' : ' on Offerings'}` : ''}.{/if}
