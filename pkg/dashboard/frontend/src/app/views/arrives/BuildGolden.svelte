<script lang="ts">
  // #/build/golden-paths (#600 M16 phase 9): the golden paths new services start from, as cards with what each bundles, and
  // + New golden path. A card opens the golden path's page, its one editor; one found in a catalog offers to accept it.
  import { untrack } from 'svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import MapReview from './MapReview.svelte';
  import { detailHref } from '../../kit/kit.ts';
  import { cfHref, cfAcceptHref, readBundles, readMap, type Bundle, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Catalog } from '../../data/api/offerings.ts';

  let { cat = null }: { cat?: Catalog | null } = $props();
  const golden = $derived(cat?.golden ?? []);
  let bundles = $state<Record<string, Bundle[] | null | undefined>>({});
  $effect(() => { for (const g of golden) if (g.prov === 'declared' && !(g.key in untrack(() => bundles))) { bundles[g.key] = undefined; void readBundles(g.key).then((b) => (bundles[g.key] = b)); } });
  let map = $state<PlatformMap>(null);
  void readMap().then((m) => (map = m));
</script>

<Crumb parts={[['Build', '#/build?home=1'], ['Golden paths']]} />
<PageHeader title="Golden paths">{#snippet actions()}<a class="btn primary" data-bk-newg="1" href={cfHref('golden-path', 1)}><span aria-hidden="true">+</span>{' '}New golden path</a>{/snippet}</PageHeader>
<p class="purpose">A golden path is a template new services start from, with the offerings it needs.</p>
{#if !cat}<div class="empty"><b>Pacto could not read the catalog</b>Its golden paths are unknown, not none.</div>
{:else}<ul class="cards bk-gps" aria-label="Golden paths">{#each golden as g (g.key)}<li class="card bk-gp" class:inf={g.prov === 'inferred'} data-bk-gp={g.n}><a href={detailHref('gp', g.n)}><b>{g.n}</b></a>
    {#if g.prov === 'inferred'}<span class="more">Not offered yet, found in {g.pub || 'a catalog'}</span>{#if g.acceptable}<a class="btn sm" href={cfAcceptHref('golden-path', g.n)}>Offer it</a>{/if}
    {:else}{@const B = bundles[g.key]}<ul class="pe-chips" aria-label="What it bundles">{#each B ?? [] as b (b.dep)}<li class="pe-chip"><a class="apv" href={detailHref('off', b.offering)}>{b.offering}</a></li>{/each}</ul>{#if B === null}<span class="more">what it bundles is unknown</span>{:else if B && !B.length}<span class="more">bundles nothing yet</span>{/if}{/if}</li>{:else}<li class="more">No golden path yet: + New golden path starts one.</li>{/each}</ul>{/if}
<MapReview {map} />
