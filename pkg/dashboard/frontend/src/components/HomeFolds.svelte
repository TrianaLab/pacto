<script>
  // Home's folds (#600 P37b): everything the old list pages showed, one click away and
  // closed by default (progressive disclosure). Needs someone lists the attention items in
  // the view; Repositories says which repositories publish contracts; External systems and
  // List are the external and service lists. A fold reads nothing until it opens; fold=
  // needs, repos, externals or list in the URL opens it.
  import { keepEqual } from '../lib/keepEqual.ts';
  import { api } from '../lib/api.ts';
  import { formatCount } from '../lib/format.ts';
  import { attentionCategoryLabel } from '../lib/entityLabels.ts';
  import { fleetAttentionUrl, fleetServicesUrl, hashForHref, SERVICE_FILTERS } from '../lib/router.ts';
  import Fold from './Fold.svelte';
  import ServiceList from './ServiceList.svelte';
  import ExternalSystems from './ExternalSystems.svelte';

  /** scoped: the Showing filter's query (showingQuery), so the folds read what Home shows. */
  let { params = {}, scoped = {}, refreshTick = 0 } = $props();

  const SHOWN = 7;
  let needsOpen = $state(false);
  const needsShown = $derived(needsOpen || params.fold === 'needs');
  let needs = $state.raw(null);
  const sq = $derived(JSON.stringify(scoped));
  $effect(() => {
    void refreshTick;
    if (!needsShown) return;
    const q = JSON.parse(sq);
    api.fleetAttention({ ...q, limit: 50 }).then((a) => { needs = keepEqual(needs, a); }, (e) => { needs = { error: e }; });
  });
  const items = $derived((needs?.items ?? []).filter((it) => it.severity === 'error' || it.severity === 'warning'));
  const serviceParams = $derived({ ...Object.fromEntries([...SERVICE_FILTERS, 'services'].map((k) => [k, params[k] || ''])),
    offset: params.soffset || '', limit: params.slimit || '', sort: params.ssort || '', fold: params.fold || '' });
  const LENSES = [['problems', 'services that need someone'], ['inferred', 'inferred services'], ['linked', 'running with no Pacto object']];
</script>

<Fold title="Needs someone" meta={needs?.severities ? `${formatCount(needs.severities.errors + needs.severities.warnings)} in this view` : 'what needs a person in this view'}
  testid="home-needs" open={params.fold === 'needs'} ontoggle={(e) => { needsOpen = e.currentTarget.open; }}>
  {#if needsShown}
    {#if needs?.error}
      <p class="t-meta" role="alert">What needs someone could not load: {needs.error.message || needs.error}</p>
    {:else if !needs}
      <p class="t-meta" role="status">Reading what needs someone…</p>
    {:else if !items.length}
      <p class="t-meta">{needs.meta?.completeness === 'complete' ? 'Nothing in this view needs someone.' : 'Nothing found that needs someone, but the snapshot is partial, so it is unknown.'}</p>
    {:else}
      <ul class="hf-l">
        {#each items.slice(0, SHOWN) as it (`${it.category}|${it.entity.kind}|${it.entity.key}`)}
          <li><span class="hf-g hf-{it.severity}" aria-hidden="true">{it.severity === 'error' ? '✕' : '▲'}</span><a href={hashForHref(it.entity.href)}><bdi>{it.entity.label || it.entity.key}</bdi></a> <span class="t-meta">{it.summary || attentionCategoryLabel(it.category)}</span></li>
        {/each}
      </ul>
      {#if items.length > SHOWN || (needs.total ?? 0) > items.length}<p class="t-meta"><a href={fleetAttentionUrl({})}>Every item that needs someone</a></p>{/if}
    {/if}
    <p class="t-meta">Lenses: {#each LENSES as [v, l], i (v)}{#if i}{' · '}{/if}<a href={`${fleetServicesUrl()}&services=${v}`}>{l}</a>{/each}</p>
  {/if}
</Fold>
<div data-landmark="repositories">
  <Fold title="Repositories" meta="which publish contracts, and whether CI is connected" testid="home-repositories" open={params.fold === 'repos'}>
    <p class="t-meta">Pacto reads no repository facts here yet, so which repositories publish contracts and whether their CI is connected is unknown. The repository source adds them.</p>
  </Fold>
</div>
<div data-landmark="externals">
  <ExternalSystems xq={params.xq || ''} klass={params.class || ''} outsideContract={params.outsideContract || ''}
    xoffset={params.xoffset || ''} xsort={params.xsort || ''} fold={params.fold || ''} {refreshTick} />
</div>
<ServiceList {...serviceParams} {refreshTick} />

<style>
  .hf-l { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .hf-l li { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--sp-1); min-inline-size: 0; overflow-wrap: anywhere; }
  .hf-g { display: inline-grid; place-items: center; min-inline-size: 24px; }
  .hf-error { color: var(--c-err); }
  .hf-warning { color: var(--c-warn); }
</style>
