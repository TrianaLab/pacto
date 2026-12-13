<script lang="ts">
  // #/build/golden-paths (#600 M16 phase 9): the golden paths new services start from, as cards with what each bundles, and
  // + New golden path. A card opens the golden path's Build page (#/build/golden-paths/<name>), its one editor; one found in
  // a catalog offers to accept it.
  import { untrack } from 'svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import MapReview from './MapReview.svelte';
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
<p class="purpose">Templates new services start from, with the offerings they need.</p>
{#if !cat}<div class="empty"><b>Pacto could not read the catalog</b>Its golden paths are unknown, not none.</div>
{:else}<ul class="cards bk-gps" aria-label="Golden paths">{#each golden.filter((g) => g.prov === 'declared') as g (g.key)}{@const B = bundles[g.key]}<li class="card bk-gp" data-bk-gp={g.n}><a href={`#/build/golden-paths/${encodeURIComponent(g.n)}`}><b>{g.n}</b></a>
    <ul class="pe-chips" aria-label="What it bundles">{#each B ?? [] as b (b.dep)}<li class="pe-chip"><a class="apv" href="#/build/offer/{encodeURIComponent(b.offering)}">{b.offering}</a></li>{/each}</ul>{#if B === null}<span class="more">what it bundles is unknown</span>{:else if B && !B.length}<span class="more">bundles nothing yet</span>{/if}</li>{:else}<li class="more">No golden path yet: + New golden path starts one.</li>{/each}</ul>
  {@const found = golden.filter((g) => g.prov === 'inferred')}{#if found.length}<h2 class="h4">Not offered yet</h2><ul class="rows">{#each found as g (g.key)}<li class="inf" data-bk-gp-found={g.n}><span class="t1"><a href={`#/build/golden-paths/${encodeURIComponent(g.n)}`}>{g.n}</a></span><span class="s more">found in {g.pub || 'a catalog'}</span>{#if g.acceptable}<span class="r"><a class="btn sm" href={cfAcceptHref('golden-path', g.n)}>Offer it</a></span>{/if}</li>{/each}</ul>{/if}{/if}
<MapReview {map} />
