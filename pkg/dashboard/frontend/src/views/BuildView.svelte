<script lang="ts">
  // #/build: the blocks your teams use, one card per kind, each opening the page that
  // holds them today. ponytail: the builder (amendments 2026-11-24d, 2026-11-25j and k)
  // replaces this in P27a, once the block API (/api/block/*) is on this base.
  import ListPage from '../components/ListPage.svelte';
  import Term from '../components/Term.svelte';
  import { fleetOfferingsUrl, fleetGoldenPathsUrl, deliveryEnvironmentsUrl } from '../lib/router.ts';

  let { delivery = false }: { delivery?: boolean } = $props();
</script>

<ListPage view="build">
  <ul class="bv" aria-label="Building blocks">
    <li class="bv-card"><a href={fleetOfferingsUrl()}>Offerings</a><span class="t-meta">What the platform provides, such as a database: each <Term id="offering">offering</Term> your services consume.</span></li>
    <li class="bv-card"><a href={fleetGoldenPathsUrl()}>Golden paths</a><span class="t-meta">Templates a new service starts from.</span></li>
    {#if delivery}
      <li class="bv-card"><a href={deliveryEnvironmentsUrl()}>Environments</a><span class="t-meta">Where each version runs and what it must pass to move on.</span></li>
    {/if}
  </ul>
</ListPage>

<style>
  .bv { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-3); grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
  .bv-card {
    display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-3);
    border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface);
  }
  .bv-card a { font-weight: 600; min-block-size: 24px; }
  .bv-card span { overflow-wrap: anywhere; }
</style>
