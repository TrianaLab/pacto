<script>
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader, productListState } from '../lib/productLoader.svelte.ts';
  import { fleetOverviewUrl, fleetServicesUrl, fleetEntityUrl, hashForHref } from '../lib/router.ts';
  import { urlInt, limitParam, pastEnd } from '../lib/paging.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import { ownerKeyLabel } from '../lib/owners.ts';
  import { joinAnd } from '../lib/answers.ts';
  import { callerWord, planWord, planTone, repositorySegments, repositoryQuery } from '../lib/repositories.ts';
  import Breadcrumbs from '../components/Breadcrumbs.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import KnowledgeBanner from '../components/KnowledgeBanner.svelte';
  import ProductEmptyState from '../components/ProductEmptyState.svelte';
  import StaleRefreshNotice from '../components/StaleRefreshNotice.svelte';
  import ActiveFilterChips from '../components/ActiveFilterChips.svelte';
  import ProvenanceMark from '../components/ProvenanceMark.svelte';
  import Pager from '../components/Pager.svelte';

  // The By repository lens of Services (508-S9): which repositories publish contracts
  // and whether their CI is connected. One segmented filter (rf, in the URL) over the
  // backend tally of the whole match, a search, one card per repository and the table
  // one disclosure away. Inferred repositories are muted and "Attested only" hides
  // them. Every count comes from aggregate.repositories, never from the page.
  let { rf = '', text = '', ownerKey = '', declaration = '', offset = '', limit = '', refreshTick = 0 } = $props();

  const PAGE_SIZE = 25;
  const pageOffset = $derived(urlInt(offset));
  const pageLimit = $derived(urlInt(limit) || PAGE_SIZE);
  const anyFilter = $derived(!!(rf || text || ownerKey || declaration));
  let textDraft = $state(untrack(() => text));
  $effect(() => { textDraft = text; });

  const base = () => ({ kinds: ['repository'], text: text || undefined, ownerKey: ownerKey || undefined, declaration: declaration || undefined });
  const loader = createProductLoader(() => api.fleetEntities({ ...base(), ...repositoryQuery(rf), offset: pageOffset || undefined, limit: pageLimit }));
  const queryIdentity = $derived(`${rf}@@${text}@@${ownerKey}@@${declaration}@@${pageOffset}@@${pageLimit}`);
  const listIdentity = $derived(`${rf}@@${text}@@${ownerKey}@@${declaration}`);
  $effect(() => { loader.sync(`${queryIdentity}@@${refreshTick}`, queryIdentity, listIdentity); });
  // The segments count the match without a segment, so picking one keeps the others' counts.
  const tallyLoader = createProductLoader(() => api.fleetEntities({ ...base(), limit: 1 }));
  $effect(() => { if (rf) tallyLoader.sync(`${text}@@${ownerKey}@@${declaration}@@${refreshTick}`, 'tally'); });
  onDestroy(() => { loader.destroy(); tallyLoader.destroy(); });

  const view = productListState(loader, (d) => d.entities, () => ({ tag: queryIdentity, family: listIdentity, filtered: anyFilter, pageLimit }));
  const list = $derived(view.data);
  const state = $derived(view.state);
  const tally = $derived((rf ? tallyLoader.data : list)?.aggregate?.repositories);
  const segments = $derived(repositorySegments(tally));
  const repos = $derived((tally?.attested ?? 0) + (tally?.inferred ?? 0));
  const answer = $derived.by(() => {
    if (!tally) return '';
    const by = tally.byCaller ?? {};
    const parts = [
      by.workflow ? `${formatCount(by.workflow)} run Pacto from their own workflow` : '',
      by.old ? `${formatCount(by.old)} use the old pacto-actions` : '',
      tally.gaps ? `${formatCount(tally.gaps)} have a pacto.yaml but no CI run (an adoption gap)` : '',
    ].filter(Boolean);
    return parts.length ? `${joinAnd(parts)}.` : '';
  });

  function urlWith(patch, off = 0, lim = pageLimit) {
    return fleetServicesUrl({
      tab: 'repos', rf: patch.rf ?? rf, text: patch.text ?? text, ownerKey: patch.ownerKey ?? ownerKey,
      declaration: patch.declaration ?? declaration, offset: off, limit: limitParam(lim, limit, PAGE_SIZE),
    });
  }
  function submitSearch(e) { e.preventDefault(); location.hash = urlWith({ text: textDraft }); }
  const chips = $derived([
    text ? { key: 'text', label: 'Search', value: text } : null,
    ownerKey ? { key: 'ownerKey', label: 'Owner', value: ownerKeyLabel(ownerKey) } : null,
    declaration ? { key: 'declaration', label: 'Provenance', value: declaration === 'declared' ? 'Attested only' : 'Inferred only' } : null,
  ].filter(Boolean));

  const href = (r) => (r.href ? hashForHref(r.href) : fleetEntityUrl('repository', r.key));
  const owners = (f) => (f?.owners ?? []).slice(0, 2).map(ownerKeyLabel).join(', ');
  const RUNG = { given: 'given by hand', gitops: 'a GitOps object', 'image-label': 'an image label', 'repository-map': 'the repository map' };
  const inferredTip = (f) => `Inferred: only a pacto.inferred.yaml names it${f?.rungs?.length ? `, from ${f.rungs.map((x) => RUNG[x] ?? x).join(' and ')}` : ''}. Inferred never clears a gate.`;
</script>

<div class="product-page">
  <Breadcrumbs trail={[{ label: 'Overview', href: fleetOverviewUrl() }, { label: 'Services', href: fleetServicesUrl() }, { label: 'By repository' }]} />
  <PageHeader glyph="service" title="Services" count={list ? countOf(list.total ?? 0, 'repository', 'repositories') : ''} asOf={list?.meta?.asOf}
    revalidating={view.revalidating} paging={view.paging} actions={[{ label: 'All services', href: fleetServicesUrl() }]} />

  <section class="rl" aria-labelledby="rl-q" data-testid="repository-lens">
    <h2 id="rl-q" class="t-section-title">Which repositories publish contracts, and is their CI connected?</h2>
    {#if tally}
      <p class="page-answer t-body" data-testid="repository-answer"><strong>{countOf(repos, 'repository', 'repositories')}</strong>{answer ? `: ${answer}` : '.'}
        {#if tally.servicesWithoutRepository}<span data-testid="repository-unknown-services">{countOf(tally.servicesWithoutRepository, 'service')} with no known repository, so whether {tally.servicesWithoutRepository === 1 ? 'it has' : 'they have'} CI is unknown.</span>{/if}
      </p>
      <ul class="rl-segs" aria-label="Filter repositories" data-testid="repository-segments">
        {#each segments as s (s.key)}
          <li><a class="rl-seg tone-{s.tone}" href={urlWith({ rf: rf === s.key ? '' : s.key })} aria-current={rf === s.key ? 'true' : undefined} data-seg={s.key}><span>{s.label}</span><span class="rl-n" data-nofilter>{formatCount(s.n)}</span></a></li>
        {/each}
      </ul>
    {/if}
    <div class="rl-bar">
      <form class="rl-search" onsubmit={submitSearch} role="search">
        <input class="input" type="search" bind:value={textDraft} placeholder={`Search ${formatCount(repos)} repositories`} aria-label="Search repositories" />
        <button type="submit" class="btn">Search</button>
      </form>
      <label class="rl-attested"><input type="checkbox" checked={declaration === 'declared'} onchange={(e) => (location.hash = urlWith({ declaration: e.currentTarget.checked ? 'declared' : '' }))} /> Attested only
        {#if tally?.inferred}<span class="t-meta">({formatCount(tally.inferred)} inferred, muted)</span>{/if}</label>
    </div>
    <ActiveFilterChips {chips} onRemove={(k) => (location.hash = urlWith({ [k]: '' }))} onClear={() => (location.hash = fleetServicesUrl({ tab: 'repos' }))} />

    {#if view.knowledge.incomplete && (state.kind === 'ready' || state.kind === 'filtered-empty')}<KnowledgeBanner knowledge={view.knowledge} noun="list" />{/if}
    {#if view.refreshError}<StaleRefreshNotice noun="repository list" onRetry={() => loader.refresh()} />{/if}

    {#if pastEnd(list, view.count)}
      <Pager page={list} href={(o, l) => urlWith({}, o, l)} count={0} noun="repositories" testid="repo" />
    {:else if state.kind !== 'ready'}
      <ProductEmptyState {state} noun="repositories" onRetry={() => loader.refresh()} onClearFilters={anyFilter ? () => (location.hash = fleetServicesUrl({ tab: 'repos' })) : null} skeletonRows={view.skeletonRows} />
    {:else}
      <ul class="rl-cards" data-testid="repository-cards">
        {#each list.entities as r (r.key)}
          {@const f = r.repositoryFacts}
          <li class="rl-card" class:rl-inferred={r.declaration === 'inferred'} data-testid="repository-card">
            <span class="rl-name"><a href={href(r)} title={r.label || r.key}><bdi>{r.label || r.key}</bdi></a>{#if r.declaration === 'inferred'}<ProvenanceMark label={`Where Pacto knows ${r.label} from`} text={inferredTip(f)} />{/if}</span>
            <span class="rl-caller">{#if f?.caller === 'none'}<span class="rl-warn" aria-hidden="true">▲</span> {/if}{callerWord(f?.caller)}</span>
            <span class="badge badge-{planTone(f?.plan?.state)}"><span class="badge-dot"></span>Last plan {planWord(f?.plan?.state)}</span>
            <span class="t-meta rl-meta">{countOf(f?.servicesTotal ?? r.services ?? 0, 'service')}{#if owners(f)}{' · '}<bdi title={owners(f)}>{owners(f)}</bdi>{/if}</span>
          </li>
        {/each}
      </ul>
      <Pager page={list} href={(o, l) => urlWith({}, o, l)} label="Repository pages" noun="repositories" testid="repo" />
      <details class="disclosure rl-table" data-testid="repository-lens-table">
        <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>Search / table view</summary>
        <div class="rl-grid" role="table" aria-label="Repositories">
          <div class="rl-row rl-head" role="row"><span role="columnheader">Repository</span><span role="columnheader">CI</span><span role="columnheader">Last plan</span><span role="columnheader">Services</span><span role="columnheader">Owners</span></div>
          {#each list.entities as r (r.key)}
            <div class="rl-row" role="row">
              <span role="cell"><a href={href(r)} title={r.key}><bdi>{r.key}</bdi></a></span>
              <span role="cell">{callerWord(r.repositoryFacts?.caller)}</span>
              <span role="cell">{planWord(r.repositoryFacts?.plan?.state)}</span>
              <span role="cell">{formatCount(r.repositoryFacts?.servicesTotal ?? r.services ?? 0)}</span>
              <span role="cell"><bdi title={owners(r.repositoryFacts)}>{owners(r.repositoryFacts) || '-'}</bdi></span>
            </div>
          {/each}
        </div>
      </details>
    {/if}
  </section>
</div>

<style>
  .rl { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .rl h2 { margin: 0; }
  .rl-segs { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .rl-seg { display: inline-flex; align-items: center; gap: var(--sp-2); min-height: 44px; padding: 0 var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); color: var(--c-text); text-decoration: none; font-size: var(--text-sm); }
  .rl-seg[aria-current='true'] { border-color: var(--c-accent); box-shadow: inset 0 0 0 1px var(--c-accent); }
  .rl-seg.tone-warn { border-left: 3px solid var(--c-warn); }
  .rl-seg.tone-err { border-left: 3px solid var(--c-err); }
  .rl-n { color: var(--c-text-2); font-variant-numeric: tabular-nums; }
  .rl-bar { display: flex; flex-wrap: wrap; gap: var(--sp-3); align-items: center; }
  .rl-search { display: flex; gap: var(--sp-2); flex: 1; min-width: min(100%, 220px); }
  .rl-attested { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); min-height: 44px; font-size: var(--text-sm); }
  .rl-cards { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-2); }
  .rl-card { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-1); min-width: 0; border: 1px solid var(--c-border); border-radius: var(--radius-sm); padding: var(--sp-2) var(--sp-3); background: var(--c-surface); }
  .rl-name { display: inline-flex; align-items: center; gap: var(--sp-2); max-width: 100%; min-width: 0; font-weight: var(--weight-medium); }
  .rl-name a, .rl-grid a { text-decoration: underline; overflow-wrap: anywhere; min-width: 0; }
  .rl-caller { font-size: var(--text-sm); }
  .rl-warn { color: var(--c-warn); }
  .rl-meta { max-width: 100%; overflow-wrap: anywhere; }
  /* Inferred is muted through the AA-safe text token, never a fade. */
  .rl-inferred .rl-name a, .rl-inferred .rl-caller { color: var(--c-text-3); }
  .rl-grid { display: grid; min-width: 0; font-size: var(--text-sm); margin-top: var(--sp-2); }
  .rl-row { display: grid; grid-template-columns: minmax(16ch, 3fr) minmax(10ch, 2fr) minmax(8ch, 1fr) minmax(6ch, 1fr) minmax(10ch, 2fr); gap: var(--sp-2); padding: var(--sp-1) 0; border-bottom: 1px solid var(--c-border); min-width: 0; }
  .rl-row > span { min-width: 0; overflow-wrap: anywhere; }
  .rl-head { color: var(--c-text-3); font-weight: var(--weight-medium); }
  @media (max-width: 40rem) {
    .rl-row { grid-template-columns: minmax(0, 1fr); }
    .rl-head { display: none; }
  }
</style>
