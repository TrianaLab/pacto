<script>
  import { onMount } from 'svelte';
  import { finishNarrations } from './lib/narrate.ts';
  import { parseHash, legacyRedirectTarget, replaceHash, fleetOverviewUrl, interimTarget } from './lib/router.ts';
  import { loadMe, scope } from './lib/scope.svelte.ts';
  import { syncFromHash } from './lib/filters.svelte.ts';
  import { toggleTheme } from './lib/theme.svelte.ts';
  import { initTooltipPlacement } from './lib/tooltips.ts';
  import { syncPageTitle } from './lib/pageTitle.ts';
  import { initScrollRestore } from './lib/scrollRestore.ts';
  import { linkedHover } from './lib/linked.ts';
  import { live, observe } from './lib/live.svelte.ts';
  import { hashParam } from './lib/hashQuery.svelte.ts';
  import UpdateBar from './components/UpdateBar.svelte';
  import { api } from './lib/api.ts';
  import { entityMiraURL } from './lib/mira.ts';
  import { createQueryOf } from './lib/createService.ts';
  import { session as auth, me, loadSession, hostSignsIn, teamGroups, personLabel } from './lib/session.svelte.ts';
  import { consumeSignInLink } from './lib/signInLink.ts';
  import Person from './components/Person.svelte';
  import SignInScreen from './components/SignInScreen.svelte';
  import CappedList from './components/CappedList.svelte';
  import Topbar from './components/Topbar.svelte';
  import Sidebar from './components/Sidebar.svelte';
  import StartHere from './components/StartHere.svelte';
  import { navGroups, attentionBadge } from './lib/nav.ts';
  import LazyView from './components/LazyView.svelte';
  import DeliveryUnavailable from './components/DeliveryUnavailable.svelte';
  import EmptyState from './components/EmptyState.svelte';
  import EntitySearch from './EntitySearch.svelte';
  import LegacyEntityRedirect from './views/LegacyEntityRedirect.svelte';

  // The views that carry cytoscape, d3 and the charts load on first use.
  const once = (f) => { let p; return () => (p ??= f()); };
  const loadServiceDetailView = once(() => import('./views/ServiceDetailView.svelte'));
  const loadGraphPageView = once(() => import('./views/GraphPageView.svelte'));
  const loadDiffView = once(() => import('./views/DiffView.svelte'));
  const loadReadinessView = once(() => import('./views/ReadinessView.svelte'));
  const loadGraphView = once(() => import('./views/GraphView.svelte'));
  // Home loads on first use too: its folds, pillars and table view kept the first download over its budget.
  const loadFleetOverview = once(() => import('./views/FleetOverview.svelte'));
  const loadMyWorkView = once(() => import('./views/MyWorkView.svelte'));
  const loadFeedView = once(() => import('./views/FeedView.svelte'));
  const loadRepositoryLensView = once(() => import('./views/RepositoryLensView.svelte'));
  const loadFleetEntityView = once(() => import('./views/FleetEntityView.svelte'));
  const loadChangeAnalysisView = once(() => import('./views/ChangeAnalysisView.svelte'));
  const loadOwnerDetailView = once(() => import('./views/OwnerDetailView.svelte'));
  const loadFleetGoldenPathsView = once(() => import('./views/FleetGoldenPathsView.svelte'));
  const loadFleetOfferingsView = once(() => import('./views/FleetOfferingsView.svelte'));
  const loadFleetMetricsView = once(() => import('./views/FleetMetricsView.svelte'));
  const loadAuditView = once(() => import('./views/AuditView.svelte'));
  const loadRunsView = once(() => import('./views/RunsView.svelte'));
  const loadGlossaryView = once(() => import('./views/GlossaryView.svelte'));
  const loadBuildView = once(() => import('./views/BuildView.svelte'));
  const loadSettingsView = once(() => import('./views/SettingsView.svelte'));
  const loadNotFoundView = once(() => import('./views/NotFoundView.svelte'));
  const loadKeyboardHelp = once(() => import('./components/KeyboardHelp.svelte'));
  const loadDrillOverlay = once(() => import('./components/drill/DrillOverlay.svelte'));
  const loadCommandPalette = once(() => import('./CommandPalette.svelte'));
  // Delivery views load on first use too: most visitors never open them.
  const loadDeliveryInboxView = once(() => import('./views/DeliveryInboxView.svelte'));
  const loadDeliveryEnvironmentsView = once(() => import('./views/DeliveryEnvironmentsView.svelte'));
  const loadDeliveryAutonomyView = once(() => import('./views/DeliveryAutonomyView.svelte'));
  const loadDeliveryChangeView = once(() => import('./views/DeliveryChangeView.svelte'));
  const loadDeliveryHistoryView = once(() => import('./views/DeliveryHistoryView.svelte'));
  const loadStageView = once(() => import('./views/StageView.svelte'));
  const loadClusterView = once(() => import('./views/ClusterView.svelte'));
  const loadPersonView = once(() => import('./views/PersonView.svelte'));
  const loadDeliveryPublishView = once(() => import('./views/DeliveryPublishView.svelte'));
  // The two least visited fleet lists, loaded on first use to keep the first download in budget.
  const loadFleetSourcesView = once(() => import('./views/FleetSourcesView.svelte'));
  const loadFleetEntityListView = once(() => import('./views/FleetEntityListView.svelte'));
  // The legacy list views serve only the offline `pacto doc` export, never a Fleet host.
  const loadServiceListView = once(() => import('./views/ServiceListView.svelte'));
  const loadOwnersView = once(() => import('./views/OwnersView.svelte'));

  let route = $state(parseHash(location.hash));
  let services = $state([]);
  let sourcesInfo = $state([]);
  let discovering = $state(false);
  let appVersion = $state('');
  let autoReload = $state(true);
  let reloadTimer = $state(null);
  let refreshing = $state(false);
  // Views re-read when the live tick moves (lib/live.svelte.ts holds it while the reader reads).
  const refreshTick = $derived(live.tick);
  let initialLoading = $state(true);
  let loadError = $state(null);
  let paletteOpen = $state(false);
  let searchOpen = $state(false);
  let helpOpen = $state(false);
  // The shortcuts dialog loads on its first "?" and stays mounted, so closing it returns focus.
  let helpLoaded = $state(false);
  $effect(() => { if (helpOpen) helpLoaded = true; });
  // The palette loads on its first opening too, and stays mounted.
  // The problem drill (?drill=) loads on its first use and stays mounted, so closing it
  // gives focus back to the glyph that opened it.
  let drillLoaded = $state(false);
  $effect(() => { if (hashParam('drill')) drillLoaded = true; });
  let paletteLoaded = $state(false);
  $effect(() => { if (paletteOpen) paletteLoaded = true; });
  // Which optional capabilities the host serves, so the navbar never exposes a
  // capability the running host has not registered. null = not yet known (show
  // everything until the first probe resolves).
  let capabilities = $state(null);
  // The capabilities probe failed and none is known yet: every gated route would
  // otherwise wait on "Loading…" for ever, so they say so and offer a retry.
  let capError = $state(false);
  // What the sidebar counts (SPEC 20): the attention backlog and source health, from
  // the overview the poll reads anyway. null = not known, so no badge and no dot.
  let navAttention = $state(null);
  let navSourceCounts = $state(null);

  // A dashboard people sign in to shows nothing but its sign-in screen until
  // they do; the server answers no API call before that. A failed session read
  // (the offline export has none) is no sign-in to wait for.
  const session = $derived(auth.data);
  const gated = $derived(!!session && session.mode === 'shared' && (session.login || session.tokenLogin) && !session.signedIn && !hostSignsIn());
  const nothingVisible = $derived(!!capabilities?.auth?.nothingVisible);
  // A sign-in link opened where someone is already signed in is never used:
  // say so, instead of showing the existing identity as the link's.
  let linkIgnored = $state(false);
  $effect(() => { if (session?.signedIn && consumeSignInLink()) linkIgnored = true; });
  // Whether this dashboard serves delivery, and if not why: a service page shows
  // its Stages only when it does, and says why otherwise. The server says when a
  // sign-in link session reads the fleet only on a cluster that serves delivery.
  const deliveryState = $derived(capabilities === null ? 'unknown'
    : capabilities.delivery === true ? 'enabled'
    : (!session || session.mode === 'open' || session.mode === 'none') ? 'no-user'
    : capabilities.auth?.fleetOnly ? 'link' : 'not-served');

  const POLL_FAST = 2000;   // during discovery
  const POLL_NORMAL = 10000;
  let reloadInterval = POLL_FAST; // the currently-active poll interval (ms)

  function onHashChange() {
    // A narration never outlives its page: end every one before the next route renders.
    finishNarrations();
    route = parseHash(location.hash);
    // Reflect external hash changes (back/forward, shared links) into the shared
    // filter store so the views' filtered set stays in sync with the URL.
    syncFromHash();
  }

  // asked: the reader pressed Refresh, so what is new lands whatever they are reading.
  async function loadGlobal(forceRefresh = false, asked = forceRefresh) {
    // The poll fires on a fixed interval whether or not the previous pass has
    // returned. On a large fleet one pass outlives the 2s discovery interval, so
    // without this guard each slow pass stacks another concurrent pass on top of
    // it and the backend is asked the same questions several times over. A manual
    // refresh is the user asking, so it is never dropped.
    if ((refreshing && !forceRefresh) || gated) return;
    refreshing = true;
    try {
      if (forceRefresh) {
        await api.refresh().catch(() => {});
      }

      // Capabilities are probed BEFORE the rest, not alongside them. They decide
      // whether the legacy services plane is fetched at all, so racing them meant
      // the first pass on a Fleet host always read `capabilities === null`, took the
      // legacy branch and issued a whole-fleet /api/services -- the most expensive
      // call this server serves, on the one host that never reads the result. One
      // extra round trip on first load buys that back.
      // Asked again on a refresh, and on every poll while a delivery URL is
      // open without delivery, so a cluster that was briefly unreachable or
      // got the chart later shows its Delivery tab without a reload.
      if (capabilities === null || forceRefresh || (route.view.startsWith('delivery-') && capabilities.delivery !== true)) {
        const caps = await api.capabilities().catch(() => null);
        if (caps) capabilities = caps;
        capError = !caps && capabilities === null;
      }

      // The legacy services plane is a NON-Fleet-host concern only. Compare and Readiness
      // used to fetch it on every host; on a Fleet host they are now Change analysis and
      // the revision/attention readiness surfaces, which are Product-API-only. So no
      // product route triggers api.services() any more (Part 1.5).
      const needsServices = capabilities?.fleet !== true &&
        (route.view === 'list' || route.view === 'detail' || route.view === 'graph' || route.view === 'owners' ||
         route.view === 'owner-detail' || route.view === 'diff' || route.view === 'readiness');

      let servicesFailed = false;
      const [svcList, srcData, health, overview] = await Promise.all([
        needsServices ? api.services().catch(() => { servicesFailed = true; return null; }) : Promise.resolve(null),
        api.sources().catch(() => null),
        api.health().catch(() => null),
        capabilities?.fleet === true ? Promise.resolve().then(() => api.fleetOverview()).catch(() => null) : Promise.resolve(null),
      ]);
      if (overview) {
        navAttention = attentionBadge(overview.attention);
        navSourceCounts = overview.meta?.sourceCounts ?? null;
      }
      // A failed services fetch means the backend is unreachable or erroring — not
      // that the fleet is genuinely empty. Keep any stale data and flag the error
      // so views show "can't reach backend" instead of the "no sources" setup screen.
      loadError = servicesFailed ? 'Can’t reach the Pacto backend.' : null;
      if (!servicesFailed && svcList !== null) services = svcList || [];
      if (srcData) sourcesInfo = srcData.sources || [];
      discovering = srcData?.discovering || false;
      appVersion = health?.version || appVersion;
      observe(overview?.meta?.snapshotId ?? '', overview?.meta?.asOf ?? '', asked);

      // Reconcile polling speed to the current discovery state: fast during
      // discovery, normal otherwise. Compare against the ACTIVE interval (not the
      // previous discovery flag) so the first settle to "not discovering" also slows
      // the poll from the initial fast rate instead of staying stuck at 2s.
      if (autoReload) {
        const desired = discovering ? POLL_FAST : POLL_NORMAL;
        if (reloadInterval !== desired) {
          reloadInterval = desired;
          clearInterval(reloadTimer);
          reloadTimer = setInterval(loadGlobal, desired);
        }
      }
    } catch {
      // keep stale data, but surface that the refresh failed
      loadError = 'Can’t reach the Pacto backend.';
    }
    refreshing = false;
    initialLoading = false;
  }

  function toggleAutoReload() {
    autoReload = !autoReload;
    if (autoReload) {
      reloadInterval = discovering ? POLL_FAST : POLL_NORMAL;
      reloadTimer = setInterval(loadGlobal, reloadInterval);
    } else {
      clearInterval(reloadTimer);
      reloadTimer = null;
    }
  }

  // toggleTheme lives in the reactive theme store so D3 charts re-render on toggle.

  function isTypingTarget(e) {
    const t = e.target;
    // SELECT is included: native selects use '/' and letter keys for type-ahead, so a
    // global shortcut must not hijack them. contenteditable
    // is covered via isContentEditable.
    return t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable);
  }

  // Host class for the dual-UI boundary (Part 1). A Fleet-capable host serves the
  // product IA and redirects legacy routes to it; a non-Fleet host (the offline `pacto
  // doc` export) serves the legacy UI as its ONLY UI. `null` = capabilities not yet
  // known: render a neutral loading state for legacy-equivalent routes rather than
  // committing to either UI (so a Fleet host never flashes the superseded screen).
  const fleetHost = $derived(capabilities?.fleet === true);
  const legacyHost = $derived(capabilities?.fleet === false);

  // On a Fleet-capable host, canonicalize a legacy URL that has a product equivalent to
  // its canonical product route -- a replace (no history push), so Back never bounces
  // and a reload stays on the product URL. Static 1:1 routes and the legacy list
  // redirect here (an unknown hash opens the not-found view); name-bearing legacy detail URLs are
  // migrated by LegacyEntityRedirect, which resolves the name through the Product API.
  $effect(() => {
    const _ = route; // re-run on every navigation
    if (capabilities?.fleet !== true) return;
    // Who is looking decides what Home shows by default (their teams, else everything); read once.
    loadMe();
    // An empty URL and the old #/me open Home, which starts by role (amendment 26g).
    if (location.hash === '' || location.hash === '#' || route.view === 'me') {
      replaceHash(fleetOverviewUrl());
      return;
    }
    const target = legacyRedirectTarget(location.hash) ?? interimTarget(route);
    if (target) { replaceHash(target); return; }
    if (route.view === 'list') replaceHash(fleetOverviewUrl());
  });

  // A4: the search box, '/' and Cmd/Ctrl-K all open the command palette; the palette's
  // first row opens the entity search.
  function openSearch() {
    paletteOpen = true;
  }

  // "g then m" goes Home showing your teams (the role default), "g then o" Home showing everything.
  let gAt = 0;
  function handlePaletteKeydown(e) {
    if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
      // Never stack the palette over the open Search overlay; the
      // palette's own Escape/Cmd-K toggles it closed when it is the active overlay.
      if (searchOpen) return;
      e.preventDefault();
      paletteOpen = !paletteOpen;
      return;
    }
    if (isTypingTarget(e) || paletteOpen || searchOpen || helpOpen || e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented) return;
    if (e.key === '/') { e.preventDefault(); openSearch(); return; }
    if (e.key === '?') { e.preventDefault(); helpOpen = true; return; }
    if (e.key === 'g') { gAt = Date.now(); return; }
    if (Date.now() - gAt < 1200 && (e.key === 'm' || e.key === 'o')) {
      gAt = 0;
      location.hash = e.key === 'o' ? `${fleetOverviewUrl()}?showing=all` : fleetOverviewUrl();
    }
  }

  // The text the palette handed to the entity search.
  let searchInitial = $state('');
  function handlePaletteAction(id, cmd) {
    if (id === 'search') { searchInitial = cmd?.query ?? ''; searchOpen = true; }
    else if (id === 'theme') toggleTheme();
    else if (id === 'refresh') loadGlobal(true);
    else if (id === 'autoreload') toggleAutoReload();
    else if (id === 'help') helpOpen = true;
    else if (id === 'agents') window.dispatchEvent(new CustomEvent('pacto:agents'));
  }

  let mainEl = $state(null);

  // A host whose state changes outside the UI (the browser demo, when its
  // simulated promoter moves or the reader switches person) dispatches
  // pacto:refresh so every view reads again now, not at the next poll. A host that
  // acts for the reader (detail.apply, as the bar's Apply does) lands it wherever they read.
  function onHostRefresh(e) {
    loadSession();
    loadMe(true);
    loadGlobal(true, e?.detail?.apply === true);
  }

  onMount(() => {
    window.addEventListener('hashchange', onHashChange);
    window.addEventListener('keydown', handlePaletteKeydown);
    window.addEventListener('pacto:refresh', onHostRefresh);
    window.addEventListener('pacto:unauthorized', loadSession);
    const teardownTips = initTooltipPlacement();
    // Every route used to be titled "Pacto Dashboard". The title now follows the
    // page's own h1, so a tab, a history entry and a screen reader all name the
    // page the user is on.
    const teardownTitle = syncPageTitle(mainEl);
    // Async content means the browser's own scroll restoration always loses: it
    // restores against an empty page. We own it instead.
    const teardownScroll = initScrollRestore();
    // Who is asking comes first: a signed-out caller gets the sign-in screen
    // and the fleet is never read.
    loadSession().then(() => {
      if (gated) return;
      loadGlobal();
      // Start with fast polling; loadGlobal adjusts interval based on discovery state
      if (!(globalThis).__PACTO_STATIC__) { reloadTimer = setInterval(loadGlobal, POLL_FAST); }
    });
    return () => {
      window.removeEventListener('hashchange', onHashChange);
      window.removeEventListener('keydown', handlePaletteKeydown);
      window.removeEventListener('pacto:refresh', onHostRefresh);
      window.removeEventListener('pacto:unauthorized', loadSession);
      teardownTips();
      teardownTitle();
      teardownScroll();
      if (reloadTimer) clearInterval(reloadTimer);
    };
  });
</script>

<!-- The figures' hatch pattern (SPEC 3.1): unknown, partial and hidden marks fill with
     it; their solid neutral edge carries the contrast. Frost (SPEC 2.2) is frozen only. -->
<svg class="fig-defs" width="0" height="0" aria-hidden="true" focusable="false">
  <defs><pattern id="fig-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
    <rect width="6" height="6" fill="var(--c-iso-face)" /><line x1="1.5" y1="0" x2="1.5" y2="6" stroke="var(--c-neutral)" stroke-width="3" /></pattern>
    <pattern id="fig-frost" width="5" height="5" patternUnits="userSpaceOnUse">
    <rect width="5" height="5" fill="var(--c-iso-face)" /><path d="M2.5 0.8 L4.2 2.5 L2.5 4.2 L0.8 2.5 Z" fill="var(--c-info)" /></pattern>
    <!-- Chart textures (#597): unknown and no records wear the hatch, unverified the dots,
         each on the chart surface; the mark that wears one draws its own neutral edge. -->
    <pattern id="viz-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
    <rect width="6" height="6" fill="var(--chart-surface)" /><line x1="1.5" y1="0" x2="1.5" y2="6" stroke="var(--c-neutral)" stroke-width="3" /></pattern>
    <pattern id="viz-dots" width="5" height="5" patternUnits="userSpaceOnUse">
    <rect width="5" height="5" fill="var(--chart-surface)" /><circle cx="2.5" cy="2.5" r="1.2" fill="var(--c-neutral)" /></pattern></defs>
</svg>
<!-- WCAG 2.4.1: the first stop skips the header and the sidebar. A button, since the
     hash router owns the URL: it moves focus to the page, never the location. -->
<button type="button" class="skip-link" onclick={() => mainEl?.focus()}>Skip to content</button>
{#if auth.loaded && !gated}
<Topbar
  {services}
  {sourcesInfo}
  {capabilities}
  view={route.view}
  entityKind={route.params.kind || ''}
  version={appVersion}
  {discovering}
  {autoReload}
  {refreshing}
  onRefresh={() => loadGlobal(true)}
  onToggleAutoReload={toggleAutoReload}
  onToggleTheme={toggleTheme}
  onOpenSearch={openSearch}
  attentionTotal={navAttention}
  sourceCounts={navSourceCounts}
/>

{#if paletteLoaded}<LazyView load={loadCommandPalette}
  open={paletteOpen}
  {services}
  fleet={fleetHost}
  delivery={capabilities?.delivery === true}
  blocks={capabilities?.blocks === true}
  onClose={() => (paletteOpen = false)}
  onAction={handlePaletteAction}
/>{/if}

<EntitySearch open={searchOpen} initial={searchInitial} onClose={() => { searchOpen = false; searchInitial = ''; }} />
{#if helpLoaded}<LazyView load={loadKeyboardHelp} open={helpOpen} onClose={() => (helpOpen = false)} />{/if}
{#if drillLoaded && fleetHost}<LazyView load={loadDrillOverlay} />{/if}

{/if}

<!-- The shell (SPEC 20, 22-24): the sidebar column, then the page column. The page
     column always takes the second track, so with no sidebar the first one is empty. -->
<div class="shell">
{#if auth.loaded && !gated && capabilities?.fleet !== false}
  <Sidebar groups={navGroups(capabilities)} view={route.view} entityKind={route.params.kind || ''}
    attentionTotal={navAttention} sourceCounts={navSourceCounts} blocked={paletteOpen || searchOpen} portal={capabilities?.portal ?? null} />
{/if}
<div class="shell-col">
{#if auth.loaded && !gated}
{#if loadError && services.length > 0}
  <div class="backend-banner" role="alert">
    <span>{loadError} Showing the last known data and retrying…</span>
    <button type="button" class="banner-retry" onclick={() => loadGlobal(true)}>Retry now</button>
  </div>
{/if}

{#if session?.mode === 'local' && !session.signedIn}
  <!-- A local dashboard opened without its launch URL: the server refuses refresh, delivery and every action. -->
  <p class="permissions-note" role="status" data-testid="local-launch-hint">
    Opened without its launch link, so refresh, delivery and actions are off. Open the URL <code>pacto dashboard</code> printed when it started.
  </p>
{/if}

{#if capabilities?.auth?.hidden && !nothingVisible && !route.view.startsWith('delivery-')}
  <p class="permissions-note" role="status" data-testid="hidden-by-permissions">
    Some services are hidden because your Kubernetes permissions do not let you read their namespace.
  </p>
{/if}

{/if}

{#snippet migrating()}
  {#if capError}
    <div class="product-page" role="alert" data-testid="capabilities-error">
      <h1 class="t-page-title">Can’t reach the Pacto backend</h1>
      <p class="t-body">The dashboard could not ask the server what it serves, so it cannot tell which page to show.</p>
      <button type="button" class="btn" onclick={() => loadGlobal(true)}>Retry</button>
    </div>
  {:else}
    <p class="app-loading" role="status">Loading…</p>
  {/if}
{/snippet}

<!-- data-page: the page id the layout gate reads against PENDING_REDRAW (lib/pendingRedraw.ts). -->
<main class="container" tabindex="-1" bind:this={mainEl} use:linkedHover data-page={route.view === 'fleet-entity' ? `fleet-entity:${route.params.kind}` : route.view}>
  {#if !gated && fleetHost}<StartHere />{/if}
  {#if !gated}<UpdateBar />{/if}
  {#if linkIgnored && !gated}
    <p class="t-body-2" role="status" data-testid="sign-in-link-ignored">The sign-in link was not used: you are already signed in{session?.user ? ` as ${personLabel(session.user)}` : ''}. Sign out to use it.</p>
  {/if}
  {#if gated}
    <SignInScreen />
  {:else if !auth.loaded}
    <!-- Who is asking comes first; the browser demo answers only once its engine is up. -->
    <EmptyState loading />
  {:else if nothingVisible && !route.view.startsWith('delivery-')}
    <!-- Every service is in a namespace this person's RBAC does not let them read. -->
    <div class="product-page" data-testid="nothing-visible">
      <h1 class="t-page-title">You can see no services</h1>
      <p class="t-body">
        Your Kubernetes permissions let you read none of the namespaces this dashboard's services run in.
        You are signed in as <strong>{#if me().user}<Person user={me().user} />{:else}a person the cluster did not name{/if}</strong>{#if teamGroups(me().groups).length}, in <CappedList items={teamGroups(me().groups)} max={5} inline label="Your groups" testid="nothing-visible-groups">{#snippet item(g)}{g}{/snippet}</CappedList>{:else}, in no groups{/if}.
      </p>
      <p class="t-body">To see a team's services, ask a cluster administrator for <code>list</code> on <code>pactos.pacto.trianalab.io</code> in that team's namespace.</p>
    </div>
  {:else if route.view === 'detail'}
    <!-- Service detail: the product entity page on a Fleet host (resolved via the
         Product API); the legacy view only on a non-Fleet host, where it is the only UI. -->
    {#if legacyHost}
      {#key route.params.name + '@@' + (route.params.version || '')}
        <LazyView load={loadServiceDetailView} name={route.params.name} version={route.params.version || null} {services} {refreshTick} onServiceResolved={loadGlobal} />
      {/key}
    {:else if fleetHost}
      {#key route.params.name + '@@' + (route.params.version || '')}
        <LegacyEntityRedirect kind="service" name={route.params.name} version={route.params.version || ''} />
      {/key}
    {:else}
      {@render migrating()}
    {/if}
  {:else if route.view === 'diff'}
    <!-- Legacy Compare: name+version keyed, so it is superseded on a Fleet host by the
         canonical Change analysis workspace (redirected via the effect). It remains the
         only compare screen on the non-Fleet doc export. -->
    {#if legacyHost}
      <LazyView load={loadDiffView}
        name={route.params.name || ''}
        initialFrom={route.params.fromVer || route.params.from || ''}
        initialTo={route.params.toVer || route.params.to || ''}
        initialFromName={route.params.fromName || route.params.name || ''}
        initialToName={route.params.toName || route.params.name || ''}
        {services}
      />
    {:else}
      {@render migrating()}
    {/if}
  {:else if route.view === 'graph'}
    <!-- Legacy standalone graph: superseded by the Operational Graph on a Fleet host
         (redirected via the effect); retained for the non-Fleet doc export deep link. -->
    {#if legacyHost}
      <LazyView load={loadGraphPageView} {services} {sourcesInfo} />
    {:else}
      {@render migrating()}
    {/if}
  {:else if route.view === 'readiness'}
    <!-- Legacy Readiness: a service-name-keyed third definition of preparedness. On a
         Fleet host readiness is a property of the CONTRACT REVISION that declares it, so
         this route redirects (via the effect) to the revision inventory -- the whole
         assessed population, filterable by assessment -- rather than mounting a competing
         screen keyed by a unit that does not own the fact. -->
    {#if legacyHost}
      <LazyView load={loadReadinessView} {services} {initialLoading} />
    {:else}
      {@render migrating()}
    {/if}
  {:else if route.view === 'me' || interimTarget(route)}
    <!-- Home scoped to me, or a page a later phase draws: the effect above opens its page. -->
    {@render migrating()}
  {:else if route.view === 'glossary'}
    <LazyView load={loadGlossaryView} term={route.params.term || ''} />
  {:else if route.view === 'build'}
    <LazyView load={loadBuildView} delivery={capabilities?.delivery === true} />
  {:else if route.view === 'not-found'}
    <LazyView load={loadNotFoundView} path={route.params.path || ''} />
  {:else if route.view === 'repository'}
    <LazyView load={loadRepositoryLensView} rf={route.params.rf || ''} text={route.params.text || ''} ownerKey={route.params.ownerKey || ''}
      declaration={route.params.declaration || ''} offset={route.params.offset || ''} limit={route.params.limit || ''} {refreshTick} />
  {:else if route.view === 'fleet-overview'}
    <!-- Home: the Showing filter decides between what needs a team and the whole fleet (amendment 26g). -->
    {#if !route.params.showing && !scope.loaded}
      {@render migrating()}
    {:else if route.params.showing !== 'all'}
      <!-- Showing your teams, other teams or (with no team named) the role default: what needs
           you beside the map. Showing: Everything, chosen, leads with the platform (#600 P37b). -->
      <LazyView load={loadMyWorkView} params={route.params} {refreshTick} delivery={capabilities?.delivery === true} stats={capabilities?.stats === true} />
    {:else}
      <LazyView load={loadFleetOverview} params={route.params} {refreshTick} delivery={capabilities?.delivery === true} portal={capabilities?.portal ?? null}
        stats={capabilities?.stats === true} installation={capabilities?.installation ?? null} />
    {/if}
  {:else if route.view === 'fleet-feed'}
    <LazyView load={loadFeedView} params={route.params} {refreshTick} />
  {:else if route.view === 'fleet-offerings'}
    <LazyView load={loadFleetOfferingsView} text={route.params.text || ''} offset={route.params.offset || ''}
      limit={route.params.limit || ''} lifecycle={route.params.lifecycle || ''} failed={route.params.failed || ''}
      inferred={route.params.inferred || ''} consumable={route.params.consumable || ''} sort={route.params.sort || ''} {refreshTick} />
  {:else if route.view === 'fleet-golden-paths'}
    <LazyView load={loadFleetGoldenPathsView} text={route.params.text || ''} offset={route.params.offset || ''}
      limit={route.params.limit || ''}
      sort={route.params.sort || ''} declaration={route.params.declaration || ''} declare={route.params.declare || ''}
      signed={route.params.signed || ''} canAccept={capabilities?.declareTemplate === true}
      declares={capabilities ? capabilities.declare === true : null} canCreate={capabilities?.createService === true}
      portalCreateURL={capabilities?.portalCreateURL || ''} {refreshTick} />
  {:else if route.view === 'settings'}
    <LazyView load={loadSettingsView} q={route.params.q || ''} {capabilities} {refreshTick} />
  {:else if route.view === 'metrics'}
    <LazyView load={loadFleetMetricsView} {capabilities}
      servicesOffset={route.params.servicesOffset || ''} servicesLimit={route.params.servicesLimit || ''} depth={route.params.depth || ''}
      lens={route.params.lens || ''} showing={route.params.showing} since={route.params.since || ''} until={route.params.until || ''} {refreshTick} />
  {:else if route.view === 'audit'}
    <LazyView load={loadAuditView} {capabilities} params={route.params} {refreshTick} />
  {:else if route.view === 'metrics-runs'}
    <LazyView load={loadRunsView} {capabilities} params={route.params} {refreshTick} />
  {:else if route.view === 'fleet-sources'}
    <LazyView load={loadFleetSourcesView}
      text={route.params.text || ''}
      sourceHealth={route.params.sourceHealth || ''}
      sourceKind={route.params.sourceKind || ''}
      offset={route.params.offset || ''}
      limit={route.params.limit || ''}
      sort={route.params.sort || ''}
      focus={route.params.focus || ''}
      mcp={capabilities?.installation?.mcp}
      {refreshTick}
    />
  {:else if route.view === 'fleet-entity-list'}
    <LazyView load={loadFleetEntityListView}
      kind={route.params.kind || 'revision'}
      service={route.params.service || ''}
      text={route.params.text || ''}
      status={route.params.status || ''}
      scope={route.params.scope || ''}
      readiness={route.params.readiness || ''}
      environment={route.params.environment || ''}
      cluster={route.params.cluster || ''}
      source={route.params.source || ''}
      offset={route.params.offset || ''}
      limit={route.params.limit || ''}
      sort={route.params.sort || ''}
      {refreshTick}
    />
  {:else if route.view === 'fleet-entity'}
    {#key route.params.kind + '@@' + route.params.key}
      <LazyView load={loadFleetEntityView} stats={capabilities?.stats === true} kind={route.params.kind} entityKey={route.params.key} correlation={route.params.correlationID || ''}
        changesQuery={{ kind: route.params.changesKind || '', offset: route.params.changesOffset || '', limit: route.params.changesLimit || '', section: route.params.section || '' }} {refreshTick} {deliveryState} miraURL={entityMiraURL(capabilities)}
        canDeclare={capabilities?.declare === true} portal={capabilities?.portal ?? null} declareQuery={{ open: route.params.declare === '1', signed: route.params.create === '1' ? '' : route.params.signed || '' }}
        createService={capabilities?.createService === true} portalCreateURL={capabilities?.portalCreateURL || ''} createQuery={createQueryOf(route.params)} />
    {/key}
  {:else if route.view === 'fleet-person'}
    {#key route.params.id}
      <LazyView load={loadPersonView} id={route.params.id} {refreshTick} />
    {/key}
  {:else if route.view === 'fleet-cluster'}
    {#key route.params.name}
      <LazyView load={loadClusterView} name={route.params.name} {refreshTick} />
    {/key}
  {:else if route.view === 'fleet'}
    <LazyView load={loadGraphView} params={route.params} {refreshTick} delivery={capabilities?.delivery === true} installation={capabilities?.installation ?? null} />
  {:else if route.view === 'changes'}
    {#key JSON.stringify(route.params)}
      <LazyView load={loadChangeAnalysisView} params={route.params} {deliveryState} {refreshTick} />
    {/key}
  {:else if route.view.startsWith('delivery-')}
    <!-- Delivery: only where the cluster serves the delivery API and the dashboard
         knows who the caller is. Anywhere else the views say why they are absent. -->
    {#if capabilities?.delivery === true}
      {#if route.view === 'delivery-inbox'}
        <LazyView load={loadDeliveryInboxView} {...route.params} {refreshTick} />
      {:else if route.view === 'delivery-environments'}
        <LazyView load={loadDeliveryEnvironmentsView} {...route.params} {refreshTick} miraURL={capabilities.miraURL || ''} />
      {:else if route.view === 'delivery-autonomy'}
        <LazyView load={loadDeliveryAutonomyView} {...route.params} {refreshTick} miraURL={capabilities.miraURL || ''} />
      {:else if route.view === 'delivery-change'}
        {#key route.params.namespace + '/' + route.params.name}
          <LazyView load={loadDeliveryChangeView} namespace={route.params.namespace} name={route.params.name} {refreshTick} miraURL={capabilities.miraURL || ''} />
        {/key}
      {:else if route.view === 'delivery-stage'}
        {#key route.params.namespace + '/' + route.params.name}
          <LazyView load={loadStageView} namespace={route.params.namespace} name={route.params.name} {refreshTick} miraURL={capabilities.miraURL || ''} />
        {/key}
      {:else if route.view === 'delivery-history'}
        <LazyView load={loadDeliveryHistoryView} {...route.params} {refreshTick} miraURL={capabilities.miraURL || ''} />
      {:else}
        <LazyView load={loadDeliveryPublishView} {...route.params} {refreshTick} />
      {/if}
    {:else if capabilities}
      <div class="product-page" data-testid="delivery-unavailable">
        <h1 class="t-page-title">Delivery is not available here</h1>
        <DeliveryUnavailable reason={deliveryState} />
      </div>
    {:else}
      {@render migrating()}
    {/if}
  {:else if route.view === 'owners'}
    <!-- Owners: product owners on a Fleet host (redirected via the effect); legacy list
         only on a non-Fleet host. -->
    {#if legacyHost}
      <LazyView load={loadOwnersView} {services} {initialLoading} />
    {:else}
      {@render migrating()}
    {/if}
  {:else if route.view === 'owner-detail'}
    {#if legacyHost}
      {#key route.params.owner}
        <LazyView load={loadOwnerDetailView} owner={route.params.owner} {services} {initialLoading} />
      {/key}
    {:else if fleetHost}
      {#key route.params.owner}
        <LegacyEntityRedirect kind="owner" name={route.params.owner} />
      {/key}
    {:else}
      {@render migrating()}
    {/if}
  {:else}
    <!-- Catch-all legacy list: the only UI on a non-Fleet host; a Fleet host redirects
         it to the operational overview via the effect. -->
    {#if legacyHost}
      <LazyView load={loadServiceListView} {services} {sourcesInfo} {discovering} {initialLoading} {loadError} onRetry={() => loadGlobal(true)} />
    {:else}
      {@render migrating()}
    {/if}
  {/if}
</main>
</div>
</div>

<style>
  .backend-banner {
    display: flex; align-items: center; justify-content: center; gap: var(--sp-3);
    flex-wrap: wrap;
    padding: var(--sp-2) var(--sp-3);
    background: var(--c-err-bg); color: var(--c-err);
    font-size: var(--text-sm); font-weight: 500;
    border-bottom: 1px solid color-mix(in srgb, var(--c-err) 30%, transparent);
  }
  .banner-retry {
    background: none; border: 1px solid currentColor; border-radius: var(--radius-xs);
    color: inherit; font: inherit; padding: 3px 10px; cursor: pointer;
  }
  .banner-retry:hover { background: color-mix(in srgb, var(--c-err) 12%, transparent); }
  .shell {
    display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: start;
    min-block-size: calc(100vh - var(--navbar-h)); min-block-size: calc(100dvh - var(--navbar-h));
  }
  .shell-col { grid-column: 2; min-inline-size: 0; }
  .fig-defs { position: absolute; width: 0; height: 0; overflow: hidden; }
  .app-loading { color: var(--c-text-3); padding: var(--sp-4) 0; }
  .permissions-note {
    margin: 0; padding: var(--sp-2) var(--sp-3); text-align: center;
    font-size: var(--text-sm); color: var(--c-text-2);
    border-bottom: 1px solid var(--c-border);
  }
</style>
