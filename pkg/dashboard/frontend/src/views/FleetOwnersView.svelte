<script>
  import SearchField from '../lib/primitives/SearchField.svelte';
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader, productListState } from '../lib/productLoader.svelte.ts';
  import { decideViewState, snapshotKnowledge } from '../lib/knowledgeState.ts';
  import { fleetOverviewUrl, fleetOwnersUrl, fleetServicesUrl } from '../lib/router.ts';
  import { ownershipSegments, ownershipHrefs, ownerRanking } from '../lib/distributions.ts';
  import { joinAnd } from '../lib/answers.ts';
  import Breadcrumbs from '../components/Breadcrumbs.svelte';
  import KnowledgeBanner from '../components/KnowledgeBanner.svelte';
  import ProductEmptyState from '../components/ProductEmptyState.svelte';
  import StaleRefreshNotice from '../components/StaleRefreshNotice.svelte';
  import ActiveFilterChips from '../components/ActiveFilterChips.svelte';
  import DistributionBar from '../components/viz/DistributionBar.svelte';
  import HorizontalBars from '../components/viz/HorizontalBars.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import Pager from '../components/Pager.svelte';
  import GroupTable from '../components/GroupTable.svelte';
  import { urlInt, limitParam, pastEnd } from '../lib/paging.ts';
  import { formatCount } from '../lib/format.ts';
  import LazyView from '../components/LazyView.svelte';
  import { loadRankFigure } from '../lib/lazyFigures.ts';

  // The product Owners list: owner discovery through
  // /api/fleet/entities?kinds=owner via the SDK facade, with a search box and stable
  // backend pagination kept in the URL. Rows navigate to the rich owner page. The
  // default order is the rank figure's (most non-compliant services first, T3), and
  // the list narrows to the owners with a non-compliant service or with a service in
  // one business domain (the domain page's "N more").
  let { text = '', hasNonCompliant = '', businessDomain = '', offset = '', limit = '', sort = '', refreshTick = 0 } = $props();
  const DEFAULT_SORT = 'nonCompliant';
  const order = $derived(sort || DEFAULT_SORT);
  const nc = $derived(!!hasNonCompliant);

  const PAGE_SIZE = 25;
  const pageOffset = $derived(urlInt(offset));
  const pageLimit = $derived(urlInt(limit) || PAGE_SIZE);
  const anyFilter = $derived(!!(text || nc || businessDomain));

  // Seeded once; the effect below keeps it in step with the URL.
  let textDraft = $state(untrack(() => text));
  // The text the last submit wrote to the URL. Its echo reaches `text` a hashchange later,
  // by when the reader may have typed on; adopting it would drop those keystrokes.
  let submittedText = null;
  $effect(() => { if (text !== submittedText) textDraft = text; submittedText = null; });

  // One reusable, race-safe loader: dedupes the initial load and
  // guards against a stale response overwriting a newer route/filter/refresh.
  const loader = createProductLoader(() => api.fleetEntities({ kinds: ['owner'], text: text || undefined, hasNonCompliant: nc || undefined, businessDomain: businessDomain || undefined, offset: pageOffset || undefined, limit: pageLimit, sort: order }));
  // queryIdentity is the QUESTION (search + page); refreshTick only re-asks it. Rows
  // are retained across a re-ask and never across a different question.
  const queryIdentity = $derived(`${text}@@${nc}@@${businessDomain}@@${pageOffset}@@${pageLimit}@@${order}`);
  // listIdentity is the same question without its page: a page turn keeps the rows.
  const listIdentity = $derived(`${text}@@${nc}@@${businessDomain}@@${order}`);
  $effect(() => { loader.sync(`${queryIdentity}@@${refreshTick}`, queryIdentity, listIdentity); });
  onDestroy(() => loader.destroy());
  function load() { loader.refresh(); }

  const view = productListState(loader, (d) => d.entities, () => ({ tag: queryIdentity, family: listIdentity, filtered: anyFilter, pageLimit }));
  const list = $derived(view.data);
  const knowledge = $derived(view.knowledge);
  const count = $derived(view.count);
  const state = $derived(view.state);
  const skeletonRows = $derived(view.skeletonRows);
  const refreshError = $derived(view.refreshError);
  const revalidating = $derived(view.revalidating);
  const total = $derived(list?.total ?? 0);

  const urlWith = (patch, off = 0, lim = pageLimit) => fleetOwnersUrl({
    text: (patch.text ?? text) || undefined, hasNonCompliant: patch.nc ?? nc, businessDomain: (patch.businessDomain ?? businessDomain) || undefined,
    offset: off, limit: limitParam(lim, limit, PAGE_SIZE), sort: (patch.sort ?? sort) || undefined,
  });
  const pageHref = (off, lim) => urlWith({}, off, lim);
  const sortHref = (v) => urlWith({ sort: v === DEFAULT_SORT ? '' : v });
  function submitSearch(e) { e.preventDefault(); submittedText = textDraft; location.hash = urlWith({ text: textDraft }); }
  function clearAll() { location.hash = fleetOwnersUrl(); }
  const chips = $derived([
    text ? { key: 'text', label: 'Search', value: text } : null,
    nc ? { key: 'nc', label: 'Has', value: 'a non-compliant service' } : null,
    businessDomain ? { key: 'businessDomain', label: 'Domain', value: businessDomain } : null,
  ].filter(Boolean));
  function removeChip(key) { location.hash = urlWith({ [key]: key === 'nc' ? false : '' }); }
  // An owner's non-compliant count is of the services it owns outright, so its link
  // lists exactly those, as the rank figure's lanes do.
  const statusHref = (ref, status) => fleetServicesUrl({ ownerKey: ref.key, ownership: 'consistent', status });

  // The ownership picture above the inventory.
  //
  // A list of owners answers "who exists", never "is this fleet owned" -- the two
  // failures a reader opens this page about, a service nobody claims and a service two
  // teams claim, are both INVISIBLE in a list of owners, because neither has an owner
  // row to appear under. So the page asks the backend a second, separate question: the
  // ownership aggregate over every SERVICE, which is the population ownership is a
  // property of.
  //
  // It is a fleet-scoped question deliberately. The search box filters the owner
  // inventory; it does not narrow what "the fleet's ownership" means, and it must not,
  // or paging and searching would each redraw the summary into a different fleet. One
  // row of the page (limit 1) is fetched because the aggregate is computed over the
  // complete matched population BEFORE paging -- the rows themselves are not wanted here.
  //
  // It is a SECOND request, so it has a second fate: the roster can arrive while the
  // aggregate fails, and vice versa. Both are put through the one product state
  // machine, so the summary loads, errors, and goes stale in exactly the language the
  // rest of the product uses -- and a failure here never takes the usable owner roster
  // down with it.
  const ownershipLoader = createProductLoader(() => api.fleetEntities({ kinds: ['service'], template: 'exclude', limit: 1 }));
  $effect(() => { ownershipLoader.sync(`ownership@@${refreshTick}`, 'ownership'); });
  onDestroy(() => ownershipLoader.destroy());
  function loadOwnership() { ownershipLoader.refresh(); }
  const agg = $derived(ownershipLoader.data?.aggregate ?? null);
  // itemCount is "do we have an aggregate to draw", which is what makes a failed
  // refresh keep the previous picture (with a notice) instead of erasing it.
  const aggState = $derived(decideViewState({
    loading: ownershipLoader.loading,
    error: ownershipLoader.error,
    itemCount: agg ? 1 : 0,
    knowledge: snapshotKnowledge(ownershipLoader.data?.meta),
  }));
  const aggRefreshError = $derived(aggState.kind === 'ready' ? aggState.refreshError : null);
  const services = $derived(agg?.services ?? 0);
  const ownershipOfFleet = $derived(ownershipSegments(agg?.ownership,
    ownershipHrefs((v) => fleetServicesUrl({ ownership: v }))));
  // Each row counts the services CONSISTENTLY owned by that team, so it drills into both
  // -- see ownerRanking. The destination is the Services list, which is where a
  // population of services can be read; the owner page beside it is one owner's estate,
  // a different question with a different total.
  // ownerKey, not owner: the row counts an EXACT canonical owner, so its link has to
  // ask the exact question. With the free-text filter the count and its destination
  // disagree the moment one owner's key is a substring of another's.
  const rank = $derived(ownerRanking(agg, (o) => fleetServicesUrl({ ownerKey: o, ownership: 'consistent' })));
  // Who owns the non-compliant services (B8): each owner's count lists exactly what it
  // counts, its consistently owned non-compliant services; the remainder no owner can
  // name lists under ownership=unidentified.
  const rankHrefs = {
    services: (o) => fleetServicesUrl(o ? { ownerKey: o, ownership: 'consistent', status: 'NonCompliant' } : { ownership: 'unidentified', status: 'NonCompliant' }),
    groups: fleetOwnersUrl({ hasNonCompliant: true }),
  };
  // The answer line: how much of the fleet has one clear owner, and what does not.
  const ownAnswer = $derived.by(() => {
    if (!agg || services === 0) return null;
    const o = agg.ownership ?? {};
    const rest = [
      o.conflicting ? `${formatCount(o.conflicting)} ${o.conflicting === 1 ? 'is' : 'are'} disputed` : '',
      o.unowned ? `${formatCount(o.unowned)} ${o.unowned === 1 ? 'has' : 'have'} no owner` : '',
      o.unknown ? `${formatCount(o.unknown)} ${o.unknown === 1 ? 'has an owner' : 'have owners'} Pacto cannot read` : '',
    ].filter(Boolean);
    const restText = joinAnd(rest);
    return { lead: `${formatCount(o.consistent ?? 0)} of ${formatCount(services)} ${services === 1 ? 'service has' : 'services have'} one clear owner.`, rest: restText ? `${restText[0].toUpperCase()}${restText.slice(1)}.` : '' };
  });
</script>

<div class="product-page">
  <Breadcrumbs trail={[{ label: 'Overview', href: fleetOverviewUrl() }, { label: 'Owners' }]} />
  <PageHeader glyph="owner" title="Owners" count={list ? `${formatCount(total)} owner${total === 1 ? '' : 's'}` : ''} asOf={list?.meta?.asOf} {revalidating} paging={view.paging} />

  {#if ownAnswer}
    <p class="page-answer t-body" data-testid="owners-answer"><strong>{ownAnswer.lead}</strong> {ownAnswer.rest}</p>
  {/if}

  {#if aggState.kind === 'ready' && (agg?.serviceCompliance?.nonCompliant ?? 0) > 0}
    <LazyView load={loadRankFigure} kind="owner" aggregate={agg} hrefs={rankHrefs} meta={ownershipLoader.data?.meta} />
  {/if}

  <div class="ow-filters">
    <form class="lv-search" onsubmit={submitSearch} role="search">
      <SearchField bind:value={textDraft} placeholder="Search owners..." label="Search owners" />
      <button type="submit" class="btn">Search</button>
    </form>
    <label class="ow-nc">
      <input type="checkbox" checked={nc} onchange={(e) => { location.hash = urlWith({ nc: e.currentTarget.checked }); }} data-testid="owner-nc-filter" />
      Only owners with a non-compliant service
    </label>
  </div>
  <ActiveFilterChips {chips} onRemove={removeChip} onClear={clearAll} />

  {#if knowledge.incomplete && (state.kind === 'ready' || state.kind === 'filtered-empty')}
    <KnowledgeBanner {knowledge} noun="list" />
  {/if}

  {#if refreshError}
    <StaleRefreshNotice noun="owners list" onRetry={load} />
  {/if}

  <section class="ow-summary" aria-labelledby="ow-sum-h" data-testid="owners-aggregate">
    <div class="ow-sum-head">
      <h2 id="ow-sum-h" class="t-section-title">Ownership across every service</h2>
      <a class="ow-viewall" href={fleetServicesUrl()}>Browse services</a>
    </div>
    {#if aggState.kind !== 'ready'}
      <!-- The summary is a second question with a second answer; when only it fails,
           only it says so, and the owner roster below stays usable. -->
      <ProductEmptyState state={aggState} noun="ownership summary" level={3} onRetry={loadOwnership} />
    {:else}
      {#if aggRefreshError}
        <StaleRefreshNotice noun="ownership summary" onRetry={loadOwnership} />
      {/if}
      <DistributionBar
        title="Declared ownership"
        description="Ownership is authored on each contract revision, so a service is cleanly owned only when its revisions agree. A service nobody claims and a service two teams claim are opposite problems, and neither appears in the owner list below."
        scopeNote={`All ${formatCount(services)} ${services === 1 ? 'service' : 'services'} in the snapshot, whatever this page is filtered or paged to.`}
        segments={ownershipOfFleet}
        total={services}
        emptyLabel="No services are tracked yet, so there is no ownership picture."
      />
      <details class="disclosure ow-sum-more">
        <summary>
          <span class="disclosure-caret" data-motion aria-hidden="true"></span>
          <span>Per-owner breakdown</span>
          <!-- The number names the population it counts: every canonical owner these
               services declare, disputed ones included — not the rows below, which
               are only the ones with a service of their own to rank by. -->
          <span class="ow-more-count t-meta">{rank.distinct} named {rank.distinct === 1 ? 'owner' : 'owners'}</span>
        </summary>
        <div class="ow-sum-grid">
          <HorizontalBars
            title="Services per owner"
            description="Who carries the most services."
            scopeNote={rank.note}
            items={rank.services}
            unit="services"
            unitOne="service"
            emptyLabel="No service has a single declared owner to rank by."
          />
          <HorizontalBars
            title="Operational targets per owner"
            description="How much is actually running behind each of those owners."
            scopeNote="Same owners, in the same order as above (by service count)."
            items={rank.targets}
            unit="targets"
            unitOne="target"
            emptyLabel="None of these owners has anything running yet."
          />
        </div>
        {#if rank.unidentifiedNote}
          <!-- Kept apart from the ranking's own tail on purpose. "More owners than
               fit" and "ownership nobody is named for" are different facts, and
               adding them together would invent a population that is neither. -->
          <p class="ow-unidentified t-body-2" data-testid="owners-unidentified">{rank.unidentifiedNote}</p>
        {/if}
      </details>
    {/if}
  </section>

  {#if pastEnd(list, count)}
    <Pager page={list} href={pageHref} count={0} noun="owners" testid="owner" />
  {:else if state.kind !== 'ready'}
    <ProductEmptyState {state} noun="owners" onRetry={load} onClearFilters={anyFilter ? clearAll : null} {skeletonRows} />
  {:else}
    <GroupTable kind="owner" entities={list.entities} {order} {sortHref} {statusHref} testid="owner-list" />
    <Pager page={list} href={pageHref} label="Owner pages" noun="owners" testid="owner" />
  {/if}
</div>

<style>
  /* Same card, same grid and same disclosure as the Services inventory: the two pages
     ask one question in one visual language, one scope apart. */
  .ow-summary { display: flex; flex-direction: column; gap: var(--sp-3); padding-bottom: var(--sp-3); border-bottom: 1px solid var(--c-border); }
  .ow-sum-head { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-3); flex-wrap: wrap; }
  .ow-sum-head h2 { margin: 0; }
  .ow-viewall { font-size: var(--text-sm); color: var(--c-accent); text-decoration: none; }
  .ow-viewall:hover { text-decoration: underline; }
  .ow-sum-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: var(--sp-4); align-items: start; }
  .ow-more-count { color: var(--c-text-3); }
  .ow-unidentified { margin: var(--sp-3) 0 0; color: var(--c-text-2); }
  .ow-sum-more[open] > .ow-sum-grid { margin-top: var(--sp-3); }
  .ow-filters { display: flex; gap: var(--sp-3); flex-wrap: wrap; align-items: center; }
  .ow-nc { display: inline-flex; align-items: center; gap: var(--sp-2); font-size: var(--text-sm); color: var(--c-text-2); }
  .lv-search { display: flex; gap: var(--sp-2); max-width: 420px; flex: 1; min-width: 220px; }
  .lv-search :global(.input) { flex: 1; }
  /* The Search control is the shared .btn, the search box the shared .input and the list,
     row and pager the shared .pl-* rules -- all from styles/components.css. Each list view
     used to carry its own byte-identical copy, which is how one product ends up with
     four Search buttons in three flavours. */
</style>
