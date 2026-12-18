<script lang="ts">
  // #/build/offer, Offer something to teams (#600 M16 phase 9): the offerings your platform publishes as cards, each opening
  // its Build page (#/build/offer/<name>, where it and How it is built are changed, #600 M16 phase 13b-2); + New offering; Bring in what you already run (what Pacto found running and
  // nobody offers yet, the starter catalog and Import a catalog); and the interfaces and adapters no offering uses yet,
  // each imported and edited here. ?import=interface|adapter|catalog opens that import at once.
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import ImportCatalog from './ImportCatalog.svelte';
  import ImportCanonical from './ImportCanonical.svelte';
  import MapReview from './MapReview.svelte';
  import CanonEdit from './CanonEdit.svelte';
  import { plural } from '../../kit/kit.ts';
  import { cfHref, cfAcceptHref, STARTER, STARTER_SRC, STARTER_LABEL, fromStarter, readMap, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Catalog } from '../../data/api/offerings.ts';
  import type { Iface } from '../../data/api/canonical.ts';
  import type { Route } from '../../router.ts';

  let { route, cat = null, ifaces = null }: { route: Route; cat?: Catalog | null; ifaces?: Iface[] | null } = $props();
  const offered = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'declared'));
  const found = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'inferred'));
  const starters = $derived(STARTER.filter((x) => x.kind === 'offering' && x.name !== 'vcluster' && !offered.some((o) => o.n === x.name)));
  const unused = $derived((ifaces ?? []).filter((i) => !i.offerings.length));
  const imp = $derived(route.query.get('import') ?? '');
  // an import the address names opens its dialog once, the address then cleared so Back never opens it again
  let opened = '';
  $effect(() => { if (imp && imp !== opened) { opened = imp; requestAnimationFrame(() => document.querySelector<HTMLButtonElement>(`[data-bk-import="${imp}"] button`)?.click()); } });
  let map = $state<PlatformMap>(null);
  void readMap().then((m) => (map = m));
</script>

<Crumb parts={[['Build', '#/build'], ['Offer something to teams']]} />
<PageHeader title="Offer something to teams">{#snippet actions()}<a class="btn primary" data-bk-newo="1" href={cfHref('offer', 1)}><span aria-hidden="true">+</span>{' '}New offering</a>{/snippet}</PageHeader>
<p class="purpose">What teams can request, such as a database, and how it is built.</p>
{#if !cat}<div class="empty"><b>Pacto could not read the catalog</b>Its offerings are unknown, not none.</div>
{:else}
  <ul class="cards bk-offs" aria-label="Offerings">{#each offered as o (o.key)}<li class="card bk-off" data-bk-off={o.n}><a href="#/build/offer/{encodeURIComponent(o.n)}"><b>{o.n}</b></a><span class="more">{fromStarter(o) ? `from the ${STARTER_LABEL}` : o.summary || o.src || `published by ${o.pub || 'your platform team'}`}</span><span class="more">Used by {plural(o.consumers, 'service')}</span></li>{:else}<li class="more">No offering yet: + New offering starts one.</li>{/each}</ul>
  {#if cat.offTotal > offered.length}<p class="more"><a href="#/offerings">All {plural(cat.offTotal, 'offering')}</a></p>{/if}
  <section class="sec" id="bring-in" aria-labelledby="bk-bi"><h2 id="bk-bi" class="h4">Bring in what you already run</h2>
    <h3 class="h4 more">Not offered yet</h3><ul class="rows">{#each found as o (o.key)}<li class="inf" data-bk-found={o.n}><span class="t1">{o.n}</span><span class="s more">{o.summary || o.src || 'found running'}</span><span class="r"><a class="btn sm" href="#/build/offer/{encodeURIComponent(o.n)}?accept=1" data-bk-accept={o.n}>Offer it</a></span></li>{:else}<li class="more">Pacto found nothing running that nobody offers.</li>{/each}</ul>
    <details class="md"><summary>Starter catalog <span class="more">{starters.length}</span></summary><ul class="rows">{#each starters as x (x.name)}<li data-bk-starter={x.name}><span class="t1">{x.name} {x.version}</span><span class="s more">{STARTER_SRC[x.name] ?? 'in the starter catalog Pacto ships'}</span><span class="r"><a class="btn sm" href="{cfHref('offer', 1)}&use={encodeURIComponent(x.name)}">Start from it</a></span></li>{:else}<li class="more">Every starter is offered already.</li>{/each}</ul></details>
    <div class="actions" data-bk-import="catalog"><ImportCatalog /></div></section>
  <section class="sec" id="unused" aria-labelledby="bk-un"><h2 id="bk-un" class="h4">Not used by any offering yet</h2>
    <ul class="rows">{#each unused as i (i.key)}<li data-bk-unused={i.n}><span class="t1">{i.n} {i.v}</span><span class="s more">interface{i.adapters.length ? ` · ${plural(i.adapters.length, 'adapter')}` : ''}</span><span class="r"><CanonEdit kind="interface" name={i.n} /></span></li>{:else}<li class="more">{ifaces ? 'Every interface is used by an offering.' : 'Pacto could not read the interfaces: unknown, not none.'}</li>{/each}</ul>
    <div class="actions"><span data-bk-import="interface"><ImportCanonical kind="interface" /></span><span data-bk-import="adapter"><ImportCanonical kind="adapter" /></span></div></section>
{/if}
<MapReview {map} />
