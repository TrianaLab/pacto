<script>
  import { keepEqual } from '../lib/keepEqual.ts';
  import { onMount, onDestroy, untrack, tick } from 'svelte';
  import { api, ApiError } from '../lib/api.ts';
  import { boundedMatches, NAME_LOOKUP_LIMIT } from '../lib/entityResolve.ts';
  import { shortDigest, formatCount, countOf } from '../lib/format.ts';
  import { RANGE_NOT_DECLARED, serviceKeyName } from '../lib/entityLabels.ts';
  import SearchPick from '../components/SearchPick.svelte';
  import Listbox from '../lib/primitives/Listbox.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import EntityCombobox from '../components/EntityCombobox.svelte';
  import TableToggle from '../components/TableToggle.svelte';
  import { fleetChangesUrl, fleetOverviewUrl, fleetServicesUrl, fleetOfferingsUrl, fleetExternalsUrl, fleetEntityUrl, hashForHref, replaceHash, parseHash } from '../lib/router.ts';
  import { readRecent, rememberRecent, landedOf } from '../lib/changeCheck.ts';
  import Breadcrumbs from '../components/Breadcrumbs.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import EntityLink from '../components/EntityLink.svelte';
  import { clusterPrefix, clusterTitle, clusterStale, targetCluster } from '../lib/clusters.ts';
  import HelpTip from '../components/HelpTip.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Select from '../components/Select.svelte';
  import PreviewSection from '../components/PreviewSection.svelte';
  import EntityRefList from '../components/EntityRefList.svelte';
  import RequirementList from '../components/RequirementList.svelte';
  import LimitationsList from '../components/LimitationsList.svelte';
  import DiffChangesTable from '../DiffChangesTable.svelte';
  import DistributionBar from '../components/viz/DistributionBar.svelte';
  import ImpactFigure from '../components/figure/ImpactFigure.svelte';
  import StageOffers from '../components/StageOffers.svelte';
  import { stageRowsOf, artifactOf, promotes, undoes } from '../lib/delivery.ts';
  import { changeSegments, verdictSegments, confidenceSegments, outcomeSegments } from '../lib/distributions.ts';
  import { OUTCOMES, EFFECTS, EFFECT_META, effectOf } from '../lib/impactFigure.ts';
  import { formatRelative } from '../lib/dateFormat.ts';
  import ProvenanceMark from '../components/ProvenanceMark.svelte';
  import AuditCard from '../components/AuditCard.svelte';
  import RefusalHeader from '../components/RefusalHeader.svelte';
  import Copyable from '../components/Copyable.svelte';
  import { advisoryText, breakText, rangesLine, unknownRanges } from '../lib/acceptance.ts';

  // The Change analysis workspace: ONE screen for the two halves of a single question --
  // WHAT CHANGED between two revisions of a service, and WHAT THAT CHANGE AFFECTS in the
  // operational graph. It replaces the legacy name+version Compare screen, whose service
  // identity was a display NAME (exactly the ambiguity the three-identity model exists to
  // remove); here the workflow is canonical end to end:
  //   canonical ServiceKey -> bounded product service/revision data -> canonical
  //   RevisionKeys -> api.fleetImpactByIdentity(POST) -> ProductImpact.
  // It NEVER loads the raw FleetSnapshot and NEVER calls the legacy GET /api/fleet/impact:
  // the raw snapshot is a low-level/debug contract, not the product contract. The
  // field-level semantic diff is NOT re-derived in the browser -- it arrives in the same
  // bounded ProductImpact answer, so both halves describe the exact same revision pair.
  // The revision selectors are populated from the product service EntityDetail preview
  // and, when that preview truncates, from the bounded/pageable product entities API
  // scoped to the service -- so a truncated preview is never treated as the complete
  // revision universe.
  // The same workspace asks a second question about one service (#471): what happens if
  // it becomes unavailable, is removed or regressed. That event mode answers in the same
  // ProductImpact shape from the same POST, with `event` and `serviceKey` instead of the
  // revision pair; its state (mode=event, event, rev) lives in the URL like the pair does.
  // `deliveryState` is whether this dashboard serves delivery: only 'enabled' asks which
  // operations the answer's Stages offer the caller.
  // `refreshTick` moves with the live queue: the Just landed strip re-reads on it.
  let { params = {}, deliveryState = 'unknown', refreshTick = 0 } = $props();
  const serviceKey = $derived(params.svc || '');
  // An offering event (#464) asks about every provider of a platform offering at once:
  // there is no service, no revision pair and no regression, only the event.
  const offeringKey = $derived(params.svc ? '' : params.offering || '');
  const offeringRef = $derived({ kind: 'offering', key: offeringKey, label: offeringKey });
  // An external event (517-S4) asks about a system nobody here controls: no service, no
  // revision Pacto publishes, only whether it changes or becomes unavailable.
  const externalKey = $derived(params.svc || params.offering ? '' : params.external || '');
  // No subject in the route asks for one; an offering or external subject has no revisions to load.
  const subjectless = $derived(!serviceKey && !offeringKey && !externalKey);
  const noRevisions = $derived(!!offeringKey || !!externalKey);
  // A legacy compare bookmark carried only a display name. It is resolved to a canonical
  // ServiceKey through the Product API (never guessed) and the URL is then canonicalized.
  const legacyName = $derived(params.name || '');

  const CONSUMER_PAGE = 100;
  // The revision selectors are populated for a two-way (old -> new) comparison, so they
  // are bounded to the most recent revisions rather than materializing an arbitrarily
  // large revision universe in the browser. When more exist, the
  // selector self-describes as incomplete instead of silently claiming completeness.
  const MAX_SELECTOR_REVISIONS = 500;
  const CONFIDENCE_EXPLAIN = {
    contractual: 'Declared dependency with a usable compatibility range.',
    declared: 'Declared dependency, but no usable compatibility range.',
    observed: 'Runtime use observed in a window.',
    corroborated: 'Declared and observed evidence agree.',
    inferred: 'Reached through another affected service, or named only by an inferred record.',
    unknown: 'Required evidence is incomplete or stale.',
  };
  // Every level, one (i) away on the column header, instead of a legend under the table.
  const CONFIDENCE_HELP = Object.entries(CONFIDENCE_EXPLAIN).map(([k, v]) => `${k}: ${v}`).join(' ');

  // Service + revision universe (product API only).
  let serviceDetail = $state(null);
  let revisions = $state([]);
  let loadingRevs = $state(true);
  let loadError = $state(null);
  let snapshotId = $state('');
  let revGen = 0;
  // revisionsComplete is false when the revision universe is larger than the selector's
  // bound (more revisions exist than are listed), so the UI can say so honestly.
  let revisionsComplete = $state(true);

  // Which question: compare two revisions, or what if this service... (event mode).
  const EVENT_KINDS = [
    { value: 'changed', label: 'changes' },
    { value: 'unavailable', label: 'becomes unavailable' },
    { value: 'removed', label: 'is removed' },
    { value: 'regressed', label: 'regressed' },
  ];
  // An offering has many providers, so a regression (one revision) is not a question about it.
  // Only an external system changes outside Pacto's view; it is never removed or regressed by a revision.
  const eventKinds = untrack(() => (externalKey ? EVENT_KINDS.filter((k) => k.value === 'changed' || k.value === 'unavailable')
    : EVENT_KINDS.filter((k) => k.value !== 'changed' && (!offeringKey || k.value !== 'regressed'))));
  let mode = $state(untrack(() => (offeringKey || externalKey || params.event || params.mode === 'event' ? 'event' : 'compare')));
  // A link may name an event this build does not know (a typo, a newer build): it is
  // never answered as another one, the form says so instead.
  const unknownEvent = untrack(() => (params.event && !eventKinds.some((k) => k.value === params.event) ? params.event : ''));
  // A known event the subject cannot answer is told apart from an unknown one: an offering
  // is never regressed, only an external system changes, and an external system is never
  // removed or regressed.
  const knownEvent = !!unknownEvent && EVENT_KINDS.some((k) => k.value === unknownEvent);
  const eventNeedsService = untrack(() => unknownEvent === 'regressed' && !!offeringKey);
  const eventNeedsExternal = untrack(() => unknownEvent === 'changed' && !externalKey);
  const eventNotExternal = untrack(() => knownEvent && !!externalKey);
  let eventKind = $state(untrack(() => (params.event && !unknownEvent ? params.event : externalKey ? 'changed' : 'unavailable')));
  let eventRev = $state(untrack(() => params.rev || ''));
  const isEvent = $derived(mode === 'event');
  // Attention is an external change's effect only.
  const outcomeKeys = $derived(!isEvent ? OUTCOMES : externalKey && eventKind === 'changed' ? EFFECTS : EFFECTS.filter((k) => k !== 'attention'));

  // Selection. A proposal (#640) is content no fleet source names yet: its digest-pinned
  // reference takes the To side, so "Open the proposal" compares it like any revision.
  let fromRevKey = $state('');
  let toRevKey = $state('');
  let proposal = $state(untrack(() => params.proposal || ''));
  // Seeded once: App keys this view on its params, so new params remount it.
  let includeObserved = $state(untrack(() => params.observed === '1'));
  let observedAvailable = $state(false);

  // Analysis (the POST).
  let analyzing = $state(false);
  let analyzeError = $state(null);
  let staleSnapshot = $state(false);
  let result = $state(null);
  let consumerOffset = $state(0);
  // Paging the consumers keeps the answer on screen; only a new comparison replaces it.
  // Swapping the whole result for a loader on every page reset the scroll to the top.
  let pagingConsumers = $state(false);
  let analyzeGen = 0;
  // The reader pressed Compare: the figure may tell its answer (SPEC 6, A2). A restored
  // link or a page of the table is not a request, so it shows the final frame.
  let readerAsked = $state(false);
  let limShown = $state(8);
  // The consumers table lists one outcome when a lane's link asked for it (T3): the
  // lane's count is that list's total. The figure always shows every outcome.
  // Read through outcomeKeys, so a link never seeds an effect its question cannot carry.
  let outcome = $state(untrack(() => (outcomeKeys.includes(params.outcome) ? params.outcome : '')));
  // A restored link to one outcome opens the table on it once the answer is in.
  let showTable = untrack(() => !!outcome);

  // Check a change (no subject in the route): an autocomplete over services, recent
  // ones first, never preselected. A migrated legacy name lists its matches here.
  let pickQuery = $state('');
  const recent = untrack(() => readRecent());
  let serviceResults = $state([]);
  let serviceTotal = $state(0);
  let serviceSearching = $state(false);
  let serviceSearchError = $state(null);
  let serviceSearchSeq = 0;
  // A migrated legacy name that resolved to several services, or to none: the picker
  // says which, rather than silently opening the wrong service or an empty search.
  let migrateNote = $state('');

  function verdictClass(v) {
    if (v === 'compatible') return 'badge-ok';
    if (v === 'incompatible') return 'badge-err';
    return 'badge-neutral';
  }

  // pageRecentRevisions pages the service's revisions through the bounded product
  // entities API (scoped by canonical ServiceKey -- never the FleetSnapshot), stopping
  // at MAX_SELECTOR_REVISIONS so the browser never materializes an arbitrarily large
  // universe just to populate two pickers. It reports `complete` truthfully: true
  // only when the API's own paging reached the end, false when the selector bound (or
  // the hard page bound) was hit while more remained.
  async function pageRecentRevisions(key) {
    const all = [];
    let offset = 0;
    let complete = false;
    for (let i = 0; i < 100; i++) { // hard page bound; the API is itself bounded per page
      const page = await api.fleetEntities({ kinds: ['revision'], service: key, limit: 200, offset });
      all.push(...(page.entities ?? []));
      if (page.nextOffset == null) { complete = true; break; }
      offset = page.nextOffset;
      // More exist: stay honestly incomplete, and never past the bound (a 200-row page
      // pushed after the check used to leave 600 options for a bound of 500).
      if (all.length >= MAX_SELECTOR_REVISIONS) { all.length = MAX_SELECTOR_REVISIONS; break; }
    }
    return { items: all, complete };
  }

  async function loadRevisions(key) {
    const gen = ++revGen;
    loadingRevs = true;
    loadError = null;
    result = null;
    try {
      const detail = await api.fleetEntityDetail('service', key);
      let refs = (detail.service?.revisions?.items ?? []).slice();
      let complete = !detail.service?.revisions?.truncated; // the preview was the full set
      if (detail.service?.revisions?.truncated) {
        const paged = await pageRecentRevisions(key); // canonical, bounded per page + overall
        refs = paged.items;
        complete = paged.complete;
      }
      if (gen !== revGen) return; // a newer service superseded this load
      revisionsComplete = complete;
      // ponytail: the selector shows revisions newest-first via numeric-aware label
      // collation (1.9.0 < 1.10.0) with the immutable key as a tie-break. This is a
      // display nicety only -- the canonical RevisionKey is what is analyzed, so
      // ordering is never a correctness dependency (unlike the backend sibling order).
      refs.sort((a, b) =>
        String(b.label ?? '').localeCompare(String(a.label ?? ''), undefined, { numeric: true }) ||
        String(a.key).localeCompare(String(b.key)));
      serviceDetail = detail;
      snapshotId = detail.meta?.snapshotId || '';
      revisions = refs;
      // Default to the most recent change (second-newest -> newest); a single revision
      // preselects only the "new" side. The user can pick any pair.
      if (refs.length >= 2) { fromRevKey = refs[1].key; toRevKey = refs[0].key; }
      else if (refs.length === 1) { fromRevKey = ''; toRevKey = refs[0].key; }
      else { fromRevKey = ''; toRevKey = ''; }
      // A shared analysis URL restores its exact revision pair -- but only to a revision
      // the canonical list actually contains, so a stale link degrades to the default
      // pair instead of asking the backend about a key this service does not have.
      const known = new Set(refs.map((r) => r.key));
      const restoredOld = !!params.old && known.has(params.old);
      const restoredNew = !!params.new && known.has(params.new);
      if (restoredOld) fromRevKey = params.old;
      if (restoredNew) toRevKey = params.new;
      // A shared link promises an ANSWER, not a pre-filled form: when the URL names both
      // sides and both still exist, run the comparison so the recipient sees what the
      // sender saw. A partial or stale link falls back to the selectors, which is why
      // this is gated on BOTH sides resolving.
      // An event link answers the same way: the event (and, for a regression, its
      // revision) is the whole question. `mode=event` alone is the empty event form.
      if (mode === 'event') { if (params.event && !unknownEvent && (eventKind !== 'regressed' || eventRev)) analyze(0); }
      else if (restoredOld && (restoredNew || proposal)) analyze(0);
    } catch (e) {
      if (gen !== revGen) return;
      loadError = e;
    } finally {
      if (gen === revGen) loadingRevs = false;
    }
  }

  // resolveLegacyName canonicalizes a migrated compare bookmark's display NAME to a
  // canonical ServiceKey through the Product Entities API, matching on the exact label or
  // key -- never a fuzzy substring. Exactly one match canonicalizes the URL (a replace, so
  // Back does not bounce); several or none fall through to the search picker with an
  // honest note. It never fabricates a key -- and it draws neither conclusion from a page
  // that did not carry every match, where a single visible "payments" may not be the only
  // one and an invisible one is not a missing one (see lib/entityResolve.ts).
  async function resolveLegacyName(name) {
    pickQuery = name;
    const my = ++serviceSearchSeq;
    serviceSearching = true;
    const askedAt = location.hash;
    try {
      const res = await api.fleetEntities({ kinds: ['service'], text: name, limit: NAME_LOOKUP_LIMIT });
      if (my !== serviceSearchSeq || location.hash !== askedAt) return;
      const { matches: exact, complete } = boundedMatches(res, (e) => e.label === name || e.key === name);
      if (complete && exact.length === 1) { replaceHash(fleetChangesUrl(exact[0].key, { correlationID: params.correlationID })); return; }
      // Only a complete page may narrow the picker to the exact matches: on a truncated one
      // the whole page is shown, so the "Showing N of M" hint stays true beside it.
      const narrowed = complete && exact.length > 0;
      serviceResults = narrowed ? exact : (res.entities ?? []);
      serviceTotal = narrowed ? exact.length : (res.total ?? serviceResults.length);
      migrateNote = !complete
        ? `More services match "${name}" than this lookup could read at once, so Pacto cannot tell which one this older link meant. Search for the one you want.`
        : exact.length > 1
          ? `Several services are named "${name}". This link is from an older URL that did not distinguish them. Pick the one you meant.`
          : `No service named "${name}" is in the current operational graph. It may have been renamed or removed.`;
    } catch (e) {
      if (my !== serviceSearchSeq) return;
      serviceResults = []; serviceTotal = 0; serviceSearchError = e;
    } finally {
      if (my === serviceSearchSeq) serviceSearching = false;
    }
  }

  $effect(() => {
    const key = serviceKey;
    if (key) loadRevisions(key);
    else if (legacyName) resolveLegacyName(legacyName);
  });
  onDestroy(() => { serviceSearchSeq++; });
  // An offering event link is the whole question, so it answers on load like a service one;
  // an external system has one natural question (what if it changes?), so it answers on
  // arrival too, as the mockup does.
  onMount(() => { if (noRevisions && (params.event || externalKey) && !unknownEvent) analyze(0); });

  onMount(async () => {
    // The include-observed control is a placebo unless an observation source exists;
    // capabilities.observed reports it (the demo's embedded traces, a runtime source).
    try { const c = await api.capabilities(); observedAvailable = !!c?.observed; }
    catch { observedAvailable = false; }
    if (!observedAvailable) includeObserved = false;
  });

  async function analyze(offset = 0, paging = false, asked = false) {
    if (noRevisions) { if (!eventKind) return; }
    else if (!serviceKey || (isEvent ? eventKind === 'regressed' && !eventRev.trim() : !fromRevKey || (!toRevKey && !proposal))) return;
    if (outcome && !outcomeKeys.includes(outcome)) outcome = '';
    const gen = ++analyzeGen;
    if (!paging) readerAsked = asked;
    if (paging && result) pagingConsumers = true;
    else analyzing = true;
    analyzeError = null;
    staleSnapshot = false;
    // The URL this analysis was asked from: a reader who navigates during the
    // request owns the URL, and a late write must not take them back here.
    const askedAt = location.hash;
    try {
      const question = isEvent
        ? { event: eventKind, revision: eventKind === 'regressed' ? eventRev.trim() : undefined }
        : proposal ? { fromRevisionKey: fromRevKey, toRef: proposal } : { fromRevisionKey: fromRevKey, toRevisionKey: toRevKey };
      const res = await api.fleetImpactByIdentity({
        snapshotId: snapshotId || undefined,
        ...(externalKey ? { externalKey } : offeringKey ? { offeringKey } : { serviceKey }),
        ...question,
        includeObserved,
        limit: CONSUMER_PAGE,
        offset,
        outcome: outcome || undefined,
      });
      if (gen !== analyzeGen) return;
      result = res;
      consumerOffset = offset;
      // The analyzed pair becomes the URL, so the exact analysis is shareable and
      // restorable. A replaceState (not a push) keeps Back on the previous SCREEN rather
      // than on every selector tweak.
      if (location.hash === askedAt) history.replaceState(null, '', changesUrl(outcome));
      if (showTable) { showTable = false; await tick(); openConsumers(); }
    } catch (e) {
      if (gen !== analyzeGen) return;
      // A snapshot-id mismatch is a 409: the published snapshot changed, so the honest
      // response is "refetch and retry", never a silently wrong answer.
      if (e instanceof ApiError && e.status === 409) staleSnapshot = true;
      else analyzeError = e instanceof ApiError ? e.message : isEvent ? 'Couldn’t answer this question.' : 'Couldn’t compare these revisions.';
    } finally {
      if (gen === analyzeGen) { analyzing = false; pagingConsumers = false; }
    }
  }

  const changesUrl = (o = '') => (noRevisions
    ? fleetChangesUrl('', { offering: offeringKey, external: externalKey, event: eventKind, outcome: o, correlationID: params.correlationID })
    : isEvent
    ? fleetChangesUrl(serviceKey, { event: eventKind, rev: eventKind === 'regressed' ? eventRev.trim() : '', outcome: o, correlationID: params.correlationID })
    : fleetChangesUrl(serviceKey, { old: fromRevKey, ...(proposal ? { proposal } : { new: toRevKey }), observed: includeObserved, outcome: o, correlationID: params.correlationID }));

  // Switching the question drops the other question's answer, and the URL says which
  // form is open (a replace: a mode is not a screen to go Back to).
  function setMode(/** @type {string} */ m) {
    if (m === mode) return;
    mode = m; result = null; outcome = ''; analyzeError = null; analyzeGen++;
    history.replaceState(null, '', fleetChangesUrl(serviceKey, { mode: m === 'event' ? 'event' : '', correlationID: params.correlationID }));
  }

  // A lane's count or "N more" lists that outcome. A plain click keeps the answer on
  // screen: it pushes the link's URL (so Back returns to the whole table), pages the
  // table to that outcome and opens it. A modified click is the browser's.
  function showOutcome(/** @type {string} */ o, /** @type {MouseEvent} */ e) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    outcome = o;
    history.pushState(null, '', changesUrl(o));
    showTable = true;
    analyze(0, true);
  }
  function setOutcome(/** @type {string} */ o) {
    outcome = o;
    analyze(0, true);
  }
  // Back and Forward between a lane's list and the whole table: the route stays the
  // same view, so the URL's outcome is read here.
  function onHash() {
    const o = parseHash(location.hash).params?.outcome ?? '';
    if (parseHash(location.hash).view === 'changes' && o !== outcome && result) setOutcome(outcomeKeys.includes(o) ? o : '');
  }
  onMount(() => { window.addEventListener('hashchange', onHash); return () => window.removeEventListener('hashchange', onHash); });

  // "N more" in a lane of the figure opens the table: open the fold, focus its summary
  // without the browser's own jump, then scroll it under the sticky navbar (.ca-fold
  // carries the scroll margin).
  async function openConsumers() {
    consumersOpen = true;
    await tick();
    const d = document.getElementById('sec-affected-consumers');
    if (!d) return;
    d.querySelector('button')?.focus({ preventScroll: true });
    d.scrollIntoView?.({ block: 'start' });
  }

  async function refetchAndAnalyze() {
    await loadRevisions(serviceKey); // picks up the new snapshot id
    staleSnapshot = false;
    analyze(0);
  }

  function pickService(/** @type {{ key: string, label?: string }} */ r) {
    if (!r?.key) return;
    rememberRecent(r.key, r.label || r.key);
    location.hash = fleetChangesUrl(r.key, { correlationID: params.correlationID });
  }

  // Just landed: the newest publishes of the last 24 hours, re-read when the live queue
  // applies an update. A read that fails says so, never "nothing landed".
  let landed = $state(/** @type {{ items: any[], error: boolean } | null} */ (null));
  $effect(() => {
    void refreshTick;
    let live = true;
    api.fleetFeed({ window: '24h', type: 'publish', pageSize: 3 })
      .then((f) => { if (live) landed = keepEqual(landed, { items: landedOf(f), error: false }); }, () => { if (live) landed = { items: [], error: true }; });
    return () => { live = false; };
  });

  // The From and To anchors (P21): the revision running now, the last breaking one, the
  // first and the latest, each set on its side only when this service lists it.
  let historyAnchors = $state(/** @type {any} */ (null));
  $effect(() => {
    const key = serviceKey;
    historyAnchors = null;
    if (!key) return;
    api.fleetHistory({ service: key }).then((w) => { if (key === serviceKey) historyAnchors = w; }, () => {});
  });
  const anchorOf = (/** @type {any} */ ref) => (ref?.key && revisions.some((r) => r.key === ref.key) ? ref.key : '');
  const fromAnchors = $derived([
    { id: 'running', label: 'Running now', key: anchorOf(historyAnchors?.running?.find((r) => /prod/i.test(r.environment ?? '')) ?? historyAnchors?.running?.[0]) },
    { id: 'last-breaking', label: 'Last breaking', key: anchorOf(historyAnchors?.anchors?.lastBreaking) },
    { id: 'first', label: 'First version', key: anchorOf(historyAnchors?.anchors?.first) },
  ]);
  const toAnchors = $derived([{ id: 'latest', label: 'Latest', key: anchorOf(historyAnchors?.anchors?.latest) || revisions[0]?.key || '' }]);
  let consumersOpen = $state(false);

  const consumers = $derived(result?.consumers ?? { items: [], total: 0, count: 0, offset: 0 });
  const owners = $derived(result?.owners ?? { items: [], total: 0, count: 0 });
  const activeTargets = $derived(result?.activeTargets ?? { items: [], total: 0, count: 0 });
  const limitations = $derived(result?.limitations ?? { items: [], total: 0, count: 0 });
  const changes = $derived(result?.changes ?? { items: [], total: 0, count: 0, breaking: 0, potential: 0, nonBreaking: 0 });
  // The backend renders every value to a bounded display STRING, so a single changed
  // OpenAPI schema can't make the answer unbounded. ponytail: it collapses "absent" and
  // "empty string" to '', which the table then shows as '—' -- the honest reading for the
  // added/removed rows that are the only realistic source of an absent side.
  const changeRows = $derived(changes.items.map((c) => ({
    ...c,
    oldValue: c.oldValue || null,
    newValue: c.newValue || null,
  })));

  // Breadcrumbs place the workspace inside the product shell, and root at Overview like
  // every other product page. The service crumb uses the canonical backend href.
  // The service's own Changes view (amendment 2026-11-25f): Home, the subject, Changes.
  // With no subject it is Check a change, the picker every "Check a change" opens.
  const subjectLabel = $derived(offeringKey || (externalKey ? externalRef.label || externalKey : serviceDetail?.entity?.label || serviceKey));
  const trail = $derived.by(() => {
    const root = [{ label: 'Home', href: fleetOverviewUrl() }];
    if (offeringKey) return [...root, { label: 'Offerings', href: fleetOfferingsUrl() }, { label: offeringKey, href: fleetEntityUrl('offering', offeringKey) }, { label: 'Changes' }];
    if (externalKey) return [...root, { label: 'External systems', href: fleetExternalsUrl() }, { label: externalRef.label || externalKey, href: fleetEntityUrl('external', externalKey) }, { label: 'Changes' }];
    if (!serviceKey) return [...root, { label: 'Check a change' }];
    const svc = serviceDetail?.entity;
    return [
      ...root,
      svc?.href ? { label: svc.label || svc.key, href: hashForHref(svc.href) } : { label: svc?.label || serviceKey },
      { label: 'Changes' },
    ];
  });
  // Version-range verdicts are per consumer (the range each one declared), never per
  // field, and come from the backend tallies over EVERY consumer.
  const verdictCount = (k) => (consumers.byVerdict ?? []).find((b) => b.key === k)?.count ?? 0;
  // The figure's chips name these; the table marks them so every name is readable in full.
  const highlighted = $derived(new Set((consumers.highlights ?? []).map((c) => c.service?.key)));
  const outcomeCount = (k) => (consumers.byOutcome ?? []).find((b) => b.key === k)?.count ?? 0;
  const consumerMeta = $derived(
    !consumers.total ? 'None'
      : isEvent ? `${formatCount(consumers.total)}${outcomeCount('breaks') ? ` · ${formatCount(outcomeCount('breaks'))} break` : ''}`
        : `${formatCount(consumers.total)}${verdictCount('incompatible') ? ` · ${formatCount(verdictCount('incompatible'))} incompatible` : ''}${consumers.refused ? ` · ${formatCount(consumers.refused)} refused` : ''}`,
  );
  // What the table pages over: every consumer, or those of the outcome a lane asked for.
  const cMatching = $derived(consumers.matching ?? consumers.total ?? 0);
  const outcomeLabel = (/** @type {string} */ o) => EFFECT_META[o]?.label ?? outcomeSegments([{ key: o, count: 0 }])[0]?.label ?? o;
  const outcomeOptions = $derived([{ value: '', label: isEvent ? 'Every effect' : 'Every outcome' }, ...outcomeKeys.map((o) => ({ value: o, label: outcomeLabel(o) }))]);
  const cShownFrom = $derived(cMatching === 0 ? 0 : (consumers.offset ?? 0) + 1);
  const cShownTo = $derived((consumers.offset ?? 0) + (consumers.count ?? 0));
  const cHasPrev = $derived((consumers.offset ?? 0) > 0);
  const cHasNext = $derived(consumers.nextOffset != null);
  const canAnalyze = $derived(!analyzing && (noRevisions ? true : !!serviceKey && (isEvent ? eventKind !== 'regressed' || !!eventRev.trim() : !!fromRevKey && (!!toRevKey || !!proposal))));
  const subjectNoun = $derived(offeringKey ? 'offering' : externalKey ? 'external system' : 'service');
  // The external's own ref, once the answer names it (its label and href).
  const externalRef = $derived(result?.service?.kind === 'external' ? result.service : { kind: 'external', key: externalKey, label: externalKey });
  // What changed in the external's inferred contract, in one line: the versions, the
  // OpenAPI digests cut short (the full link in the title) and the client values.
  const extChange = $derived(result?.external?.change ?? null);
  const clientValues = (xs, sign) => (xs ?? []).filter((v) => v.startsWith('clients ')).map((v) => `${sign}${v.slice(8)}`);
  const extClients = $derived(extChange ? [...clientValues(extChange.added, '+'), ...clientValues(extChange.removed, '−')] : []);
  // One line: the first few values, the rest counted; the title holds more, still bounded.
  const MAX_CLIENTS_SHOWN = 3, MAX_CLIENTS_TITLE = 50;
  const cappedClients = (n) => extClients.slice(0, n).join(' ') + (extClients.length > n ? ` and ${formatCount(extClients.length - n)} more` : '');
  const linkDigest = (/** @type {string} */ l) => { const i = l.lastIndexOf('@sha256:'); return i < 0 ? l : `sha256:${shortDigest(l.slice(i + 1))}`; };
  // Where an external answer's consumer uses it: a consumer only an inferred source names is muted.
  const SOURCE_WORDS = { declared: 'declared', observed: 'observed', 'pod-spec': 'pod spec', repository: 'repository' };
  const inferredOnlySources = (c) => !!c.sources?.length && !c.sources.some((x) => x === 'declared' || x === 'observed');
  // A regression names a version or an artifact digest: the service's revisions are
  // offered, and a digest a link named stays a choice.
  const revisionChoices = $derived.by(() => {
    const list = revisions.flatMap((r) => [
      ...(r.secondary ? [{ value: r.secondary, label: `${r.version || r.label} artifact` }] : []),
      ...(r.version ? [{ value: r.version, label: `${r.version} version` }] : []),
    ]);
    const asked = eventRev.trim();
    return asked && !list.some((c) => c.value === asked) ? [{ value: asked, label: asked }, ...list] : list;
  });
  // The operation the answer leads to, when a Stage offers it to the caller: the promote
  // of the new revision's artifact (matched by its contract digest, never a version
  // label), or the undo on a Stage that runs the regressed artifact digest. Asked once
  // per question, not per page of consumers.
  const planAsk = $derived.by(() => {
    const svc = serviceDetail?.entity;
    if (!result || deliveryState !== 'enabled' || noRevisions || !svc?.label) return null;
    const ev = result.event;
    if (ev && ev.kind !== 'regressed') return null;
    const contract = ev ? '' : revisions.find((x) => x.key === result.newRevision?.key)?.secondary ?? '';
    return { service: svc.label, domain: svc.domain ?? '', contract, regressed: ev ? (ev.revision ?? '').trim() : '' };
  });
  const planKey = $derived(planAsk ? JSON.stringify(planAsk) : '');
  let planOffers = $state(null);
  $effect(() => {
    const key = planKey;
    planOffers = null;
    if (!key) return;
    const a = JSON.parse(key);
    Promise.all([stageRowsOf(a.service, a.domain), a.regressed || artifactOf(a.service, a.domain, a.contract)]).then(([rows, digest]) => {
      if (key === planKey) planOffers = { rows, match: a.regressed ? undoes(digest) : promotes(digest), service: a.service };
    });
  });
  // Delivery evidence about a regressed revision, and why it could not be read.
  const regression = $derived(result?.regression ?? []);
  const deliveryUnread = $derived(limitations.items.filter((l) => l.code === 'DELIVERY_EVIDENCE_UNAVAILABLE'));
  const REGRESSION_KIND = { failed: 'Failed', check: 'Check failed', rollback: 'Rolled back' };
  const EFFECT_BADGE = { breaks: 'badge-err', 'may-degrade': 'badge-warn', attention: 'badge-info', unknown: 'badge-neutral' };
  const MAX_EVIDENCE_LINES = 3;
  // A revision reads as its version and a short digest: the service is already named
  // above the pickers, and two revisions of one version differ only by content.
  const revisionOptions = $derived(revisions.map((r) => ({
    value: r.key,
    label: `${r.version || r.label}${r.secondary ? ` · ${shortDigest(r.secondary)}` : ''}`,
  })));
</script>

<div class="product-page">
<Breadcrumbs {trail} />

<PageHeader
  title={subjectless ? 'Check a change' : `${subjectLabel} · Changes`}
  subtitle={subjectless ? 'Pick a service, then two of its revisions: see who a change would break.' : offeringKey ? 'Who a platform offering reaches if every provider becomes unavailable or is removed.' : externalKey ? 'Who an external system reaches if it changes or becomes unavailable.' : isEvent ? 'Who a service reaches if it becomes unavailable, is removed or regresses.' : 'Who a change would break, before it ships.'}
/>

{#if subjectless}
  <!-- Check a change: one autocomplete over services, recent ones first, nothing
       preselected. Choosing one opens that service's Changes view. -->
  <section class="ca-pick" data-testid="impact-service-picker" aria-label="Check a change">
    <EntityCombobox id="impact-pick" bind:value={pickQuery} kinds={['service']} label="Service" testid="impact-pick"
      placeholder="Type a service name" onselect={pickService} />
    {#if migrateNote}<p class="migrate-note" role="status" data-testid="changes-migrate-note">{migrateNote}</p>{/if}
    {#if serviceSearching}
      <p class="t-meta" role="status">Searching…</p>
    {:else if serviceSearchError}
      <div class="partial-banner" role="alert" data-testid="impact-picker-error">Search failed: {serviceSearchError instanceof ApiError ? serviceSearchError.message : 'service search is unavailable'}</div>
    {:else if serviceResults.length}
      <ul class="ca-pick-list" data-testid="impact-picker-results">
        {#each serviceResults as r (r.key)}<li><a href={fleetChangesUrl(r.key, { correlationID: params.correlationID })} onclick={() => rememberRecent(r.key, r.label || r.key)}>{r.label}{r.domain ? ` (${r.domain})` : ''}</a></li>{/each}
      </ul>
      {#if serviceTotal > serviceResults.length}<p class="t-meta" data-testid="impact-picker-truncated">Showing {formatCount(serviceResults.length)} of {formatCount(serviceTotal)}. Type more of the name to narrow it.</p>{/if}
    {:else if recent.length}
      <p class="t-meta">Recent</p>
      <ul class="ca-pick-list" data-testid="changes-recent">
        {#each recent as r (r.key)}<li><a href={fleetChangesUrl(r.key)}>{r.label}</a></li>{/each}
      </ul>
    {:else}
      <p class="t-meta" data-testid="changes-discovery-placeholder">Type a service name. ↑ ↓ to move, Enter to open.</p>
    {/if}
  </section>
{:else if loadingRevs && !noRevisions}
  <EmptyState loading message="Loading service revisions…" />
{:else if loadError && !noRevisions}
  <EmptyState error title="Couldn’t load this service" message={loadError instanceof ApiError ? loadError.message : String(loadError)} onRetry={() => loadRevisions(serviceKey)} />
{:else}
  <!-- No page navigator: the answer sits under the pickers and every part behind it is a
       fold, so the page is one screen and going back to change a revision is no scroll. -->
  <form class="workspace-controls" id="sec-revisions" onsubmit={(e) => { e.preventDefault(); analyze(0, false, true); }}>
    <div class="ca-top">
    {#if !noRevisions}
    <fieldset class="ca-mode" data-testid="changes-mode">
      <legend class="visually-hidden">Question</legend>
      <label class="ca-mode-opt"><input type="radio" name="ca-mode" value="compare" checked={!isEvent} onchange={() => setMode('compare')} /> Compare two revisions</label>
      <label class="ca-mode-opt"><input type="radio" name="ca-mode" value="event" checked={isEvent} onchange={() => setMode('event')} /> What if this service…</label>
    </fieldset>
    {:else}
    <div class="svc-line">
      {#if offeringKey}<EntityLink ref={offeringRef} showStatus={false} />{:else}<EntityLink ref={externalRef} showStatus={false} />{/if}
    </div>
    {/if}
    <!-- Just landed: the newest publishes, through the live queue (held while you point at it). -->
    <p class="ca-landed t-meta" data-live data-testid="changes-landed">
      {#if !landed}<span>Reading what landed…</span>
      {:else if landed.error}<span>What landed in the last 24 hours could not be read.</span>
      {:else if landed.items.length}<b>Just landed</b>{#each landed.items as l (l.key)}<span class="ca-landed-item">{#if l.href}<a href={hashForHref(l.href)}><bdi>{l.label}</bdi></a>{:else}<bdi>{l.label}</bdi>{/if} · {formatRelative(l.at)}</span>{/each}
      {:else}<span>Nothing published in the last 24 hours.</span>{/if}
    </p>
    </div>
    {#if isEvent}
    <div class="selectors">
      <div class="field">
        <label for="impact-event">What if this {subjectNoun}</label>
        <Listbox id="impact-event" label={`What if this ${subjectNoun}`} value={eventKind} options={eventKinds}
          onchange={(v) => { eventKind = v; if (outcome && !outcomeKeys.includes(outcome)) outcome = ''; }} />
      </div>
      {#if eventKind === 'regressed'}
        <div class="field">
          <label for="impact-event-rev">Revision or artifact digest</label>
          <SearchPick id="impact-event-rev" value={eventRev} options={revisionChoices} placeholder="Pick a revision" label="Revision or artifact digest"
            testid="impact-event-rev" onpick={(v) => (eventRev = v)} />
          <span class="t-meta">An artifact digest lets the answer cite what delivery recorded about it.</span>
        </div>
      {/if}
    </div>
    {:else}
    <!-- From and To: what the change starts from (usually what runs now) and the
         revision it would publish, each with the anchors of the history (P21). -->
    <div class="selectors">
      <div class="field">
        <div class="field-head">
          <label for="impact-old-rev">From</label>
          <div class="ca-anchors" role="group" aria-label="From anchors" data-testid="changes-from-anchors">
            {#each fromAnchors as a (a.id)}<Button size="sm" variant="ghost" disabled={!a.key} aria-pressed={!!a.key && fromRevKey === a.key} onclick={() => (fromRevKey = a.key)}>{a.label}</Button>{/each}
          </div>
        </div>
        <SearchPick id="impact-old-rev" value={fromRevKey} options={revisionOptions} placeholder="Select…" label="From"
          disabled={revisions.length === 0} testid="impact-old-rev" onpick={(v) => (fromRevKey = v)} />
      </div>
      <div class="field">
        <div class="field-head">
          <label for="impact-new-rev">To</label>
          <div class="ca-anchors" role="group" aria-label="To anchors" data-testid="changes-to-anchors">
            {#each toAnchors as a (a.id)}<Button size="sm" variant="ghost" disabled={!a.key} aria-pressed={!!a.key && !proposal && toRevKey === a.key} onclick={() => { toRevKey = a.key; proposal = ''; }}>{a.label}</Button>{/each}
          </div>
        </div>
        {#if proposal}
          <p class="ca-proposal" data-testid="changes-proposal"><span>The proposal <bdi data-format title={proposal}>{result?.newRevision?.version || shortDigest(proposal.split('@').pop() ?? '')}</bdi>, not published</span>
            <Button size="sm" variant="ghost" onclick={() => { proposal = ''; }}>Pick a published revision</Button></p>
        {:else}
        <SearchPick id="impact-new-rev" value={toRevKey} options={revisionOptions} placeholder="Select…" label="To"
          disabled={revisions.length === 0} testid="impact-new-rev" onpick={(v) => (toRevKey = v)} />
        {/if}
      </div>
    </div>
    <p class="t-meta ca-help">From is what the change starts from, usually what runs now; To is the revision you would publish.</p>
    {#if revisions.length < 2}
      <p class="text-dim">Fewer than two revisions, so nothing to compare yet.</p>
    {/if}
    {/if}
    {#if !revisionsComplete && !isEvent}
      <p class="text-dim" data-testid="impact-revisions-incomplete">Only the most recent revisions are listed. Open an older one from its revision page.</p>
    {/if}
    <div class="form-actions">
      <!-- An event always reads the runtime callers (an availability question is a
           runtime one), so the toggle belongs to a comparison only. -->
      {#if !isEvent}
      <span class="check-row">
        <label class="check-field">
          <input type="checkbox" bind:checked={includeObserved} disabled={!observedAvailable} />
          Include runtime callers{#if !observedAvailable} <span class="text-dim">(no runtime source)</span>{/if}
        </label>
        <HelpTip label="runtime callers" text="Also count callers seen at runtime that never declared this dependency." />
      </span>
      {:else}<span class="t-meta">Callers seen at runtime are always counted.</span>{/if}
      <span class="ca-go">
      <Button variant="ghost" href={fleetChangesUrl()}>Check another</Button>
      <Button type="submit" variant="primary" disabled={!canAnalyze}>
        {#if isEvent}{analyzing ? 'Asking…' : 'Ask'}{:else}{analyzing ? 'Comparing…' : 'Compare revisions'}{/if}
      </Button>
      </span>
    </div>
  </form>

  {#if staleSnapshot}
    <div class="partial-banner" role="status">
      <strong>The published snapshot changed.</strong>
      <span>This result would be stale.</span>
      <Button onclick={refetchAndAnalyze}>Refresh and retry</Button>
    </div>
  {/if}

  {#if analyzeError}
    <EmptyState error title={isEvent ? 'Couldn’t answer this question' : 'Couldn’t compare these revisions'} message={analyzeError} onRetry={() => analyze(consumerOffset)} />
  {:else if analyzing}
    <EmptyState loading message={isEvent ? `Walking what depends on this ${subjectNoun}…` : 'Comparing the two revisions…'} />
  {:else if result}
    <!-- The answer, drawn and stated: a flow from the change to its verdict lanes, each
         lane naming its consumers with the cluster they run on. The figure reads only
         the backend tallies, so paging the table below never changes it. -->
    {#if result.refusals?.length}
      <RefusalHeader refusals={result.refusals} total={result.refusalsTotal} service={result.service?.label || serviceKeyName(serviceKey)} version={result.newRevision?.version ?? ''}
        object={serviceKeyName(serviceKey)} {proposal} />
    {/if}
    {#if externalKey}
      <!-- The mockup's "Who does a change to <system> reach?" is this figure (#600 P37c). -->
      <div data-landmark="change-reach"><ImpactFigure impact={result} autoplay={readerAsked} laneHref={(o) => changesUrl(o)} onlane={showOutcome} /></div>
    {:else}
      <ImpactFigure impact={result} autoplay={readerAsked} laneHref={(o) => changesUrl(o)} onlane={showOutcome} />
    {/if}
    {#if extChange || result.pin}
      <!-- An external answer: what changed in its inferred contract in one line, and the
           range pin a consumer that declares none can paste, collapsed. -->
      <div class="ca-ranges t-meta" data-testid="changes-external">
        {#if extChange}
          <p class="ca-ext-change" data-testid="changes-external-change"><span>Inferred contract <bdi>{extChange.from}</bdi> → <bdi>{extChange.to}</bdi></span>
            {#if extChange.openapiFrom || extChange.openapiTo}<span>OpenAPI <span class="mono" title={extChange.openapiFrom ?? ''}>{extChange.openapiFrom ? linkDigest(extChange.openapiFrom) : 'none'}</span> → <span class="mono" title={extChange.openapiTo ?? ''}>{extChange.openapiTo ? linkDigest(extChange.openapiTo) : 'none'}</span></span>{/if}
            {#if extClients.length}<span data-testid="changes-external-clients" title={cappedClients(MAX_CLIENTS_TITLE)}>clients <bdi>{cappedClients(MAX_CLIENTS_SHOWN)}</bdi></span>{/if}
            {#if !extChange.checked}<span>unchecked: no source checked these revisions</span>{/if}
          </p>
        {/if}
        {#if result.pin}
          <details class="disclosure ca-pin" data-testid="changes-pin">
            <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>Pin a range</summary>
            <div class="ca-pin-head"><span>For a consumer that declares no range, in its pacto.yaml:</span> <Copyable value={result.pin} label="range pin" iconOnly /></div>
            <!-- svelte-ignore a11y_no_noninteractive_tabindex (a long snippet scrolls sideways; focus lets a keyboard reader scroll it) -->
            <pre class="ca-pin-snippet" tabindex="0"><code>{result.pin}</code></pre>
          </details>
        {/if}
      </div>
    {/if}
    {#if result.ranges || result.notes?.length || result.advisories?.length}
      <!-- One muted line: the range coverage the answer used, its scope and unknown ranges in the mark, then its notes
           and a possible break on an inferred interface, with its details in the mark (a mark in the What changed
           summary would nest a button in a disclosure). -->
      <div class="ca-ranges t-meta" data-testid="changes-ranges">
        {#if result.ranges}<p><span>{rangesLine(result.ranges, result.consumers?.hidden ?? 0)}</span> <ProvenanceMark label="About range coverage" text={[`Counted over ${result.ranges.scope}.`, ...unknownRanges(result.ranges)].join(' ')} /></p>{/if}
        {#each result.notes ?? [] as n, ni (ni)}<p data-testid="changes-note">{n}</p>{/each}
        {#if result.advisories?.length}<p data-testid="changes-inferred-advisory"><span>Possible break (inferred), advisory: never blocks or clears</span> <ProvenanceMark label="About the possible break (inferred)" text={result.advisories.map(advisoryText).join(' ')} /></p>{/if}
      </div>
    {/if}
    {#if planOffers}
      <!-- What the caller may already do about this answer: each button plans, nothing is proposed until the panel's second press. -->
      <div class="ca-plan" data-testid="changes-plan"><StageOffers rows={planOffers.rows} service={planOffers.service} match={planOffers.match} onlyAvailable labelPrefix="Plan" correlation={params.correlationID ?? ''} /></div>
    {/if}
    {#if !isEvent && serviceKey}
      <!-- What the Audit log recorded about this service beside the change (#640): a published revision opens its own analysis. -->
      <AuditCard object={serviceKeyName(serviceKey)} {serviceKey} {revisions} {refreshTick} />
    {/if}

    <div class="ca-stack">
    {#if result.event?.kind === 'regressed'}
      <!-- What delivery recorded about the regressed revision, each line with where it
           comes from: a signed record, or an Operation's status (not signed). -->
      <section class="ca-fold ca-evidence" id="sec-delivery-evidence" data-testid="changes-delivery-evidence" aria-labelledby="ca-evidence-h">
        <h2 id="ca-evidence-h">Delivery evidence</h2>
        {#if regression.length}
          <ul class="ca-evidence-list">
            {#each regression as r, ri (ri)}
              <li data-testid="delivery-evidence-item">
                <span class="badge {r.kind === 'rollback' ? 'badge-warn' : 'badge-err'}">{REGRESSION_KIND[r.kind] ?? r.kind}</span>
                <bdi class="mono ca-ev-where" title="{r.namespace}/{r.stage}">{r.namespace}/{r.stage}</bdi>
                {#if r.gate}<span class="t-meta">gate <bdi>{r.gate}</bdi></span>{/if}
                {#if r.message}<span class="ca-ev-msg">{r.message}</span>{/if}
                {#if r.at}<span class="t-meta">{formatRelative(r.at)}</span>{/if}
                <span class="t-meta">{#if r.record}record <code>{r.record}</code>{:else}from status, not signed{/if}</span>
              </li>
            {/each}
          </ul>
        {/if}
        {#if deliveryUnread.length}
          <LimitationsList items={deliveryUnread} />
        {:else if !regression.length}
          <p class="text-dim">Delivery recorded no failure of this revision in the Stages you may read.</p>
        {/if}
      </section>
    {/if}
    {#if !result.event}
    <!-- WHAT CHANGED: the field-level diff of the two contracts, breaking first. A
         statement about the contracts, not about what runs. -->
    <details class="ca-fold disclosure" id="sec-what-changed" data-testid="changes-what-changed">
      <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2>What changed</h2>
        <span class="ca-fold-meta" data-testid="changes-counts">{#if changes.total === 0}No differences{:else}{changes.breaking} breaking · {changes.potential} potentially breaking · {changes.nonBreaking} non-breaking{/if}</span>
      </summary>
      <div class="ca-fold-body">
      {#if changes.total === 0}
        <EmptyState title="No differences" message="Both revisions declare the same contract." level={3} />
      {:else}
        <!-- The mix, drawn from the backend's COMPLETE change counts (which cover
             every difference found, not the truncated table below). -->
        <DistributionBar
          title="Change mix"
          level={3}
          description="Every difference, by how much it can break a consumer."
          segments={changeSegments(changes)}
          total={changes.total}
        />
        <TableToggle count={changes.count} testid="changes-diff-table">
          {#if changes.truncated}
            <p class="text-dim" data-testid="changes-truncated">First {formatCount(changes.count)} of {formatCount(changes.total)}, breaking first.</p>
          {/if}
          <DiffChangesTable changes={changeRows} />
        </TableToggle>
      {/if}
      </div>
    </details>
    {/if}

    <!-- WHAT IT AFFECTS: the same revision pair over the operational graph. Kept apart
         from the diff because "the contract changed" and "something running is affected"
         are different claims with different evidence. -->
    <div class="ca-folds" id="sec-what-it-affects" data-testid="changes-what-it-affects">
      <!-- Every consumer, the fine search behind the figure: one table, collapsed until asked. -->
      <div class="ca-fold" id="sec-affected-consumers" data-testid="changes-consumers">
        {#if !consumers.total}
          <EmptyState title="No affected consumers" message={result.event ? `Nothing in the operational graph depends on this ${subjectNoun}.` : 'Nothing in the operational graph uses this change.'} level={3} />
        {:else}
        <TableToggle count={cMatching} label="Affected consumers: search / table view" bind:open={consumersOpen} testid="changes-consumers-table">
          <p class="t-meta">{consumerMeta}</p>
          <div class="consumer-tools">
            <Select label={isEvent ? 'Effect' : 'Outcome'} value={outcome} options={outcomeOptions} onchange={(e) => setOutcome(e.currentTarget.value)} />
            <span class="text-3">Highlighted consumers, ranked over all {formatCount(consumers.total)}, come first in each {isEvent ? 'effect' : 'outcome'}.</span>
          </div>
          {#if (consumers.items?.length ?? 0) === 0}
            <p class="text-dim" data-testid="consumers-none-of-outcome">No consumer {isEvent ? 'is in the' : 'is'} {outcomeLabel(outcome).toLowerCase()}{isEvent ? ' lane' : ''}.</p>
          {:else}
          <div class="data-scroll ca-consumers" aria-busy={pagingConsumers}>
            <!-- Grid tracks with a floor each (minmax in ch), never a percentage that can
                 collapse; below the width they need, every row is a card of labelled
                 values (data-label), chosen by the width the table gets. -->
            <table class="data-table ca-table">
              <thead>
                <tr>
                  <th>Consumer</th>
                  <th>Path <HelpTip label="Path" text="The chain of dependencies from the consumer back to the changed service." /></th>
                  <th>{isEvent ? 'Effect' : 'Verdict'}</th>
                  <th>Why <HelpTip label="Why" text="The edges that make it a consumer, where they are known from and the evidence with its age. {CONFIDENCE_HELP}" /></th>
                  <th>Runs on</th>
                  <th>Owner</th>
                </tr>
              </thead>
              <tbody>
                {#each consumers.items as c, ci (`${c.service?.key}:${ci}`)}
                  {@const recordEv = (c.evidence ?? []).filter((e) => e.kind === 'inferred-record')}
                  {@const ev = (c.evidence ?? []).filter((e) => e.kind !== 'inferred-record')}
                  {@const inferredOnly = c.provenance === 'inferred' && !!c.via?.includes('inferred')}
                  {@const targets = c.targets ?? []}
                  <tr data-testid="consumer-row" class:row-muted={inferredOnlySources(c)}>
                    <td data-label="Consumer" class="consumer-cell">
                      <div class="cell-stack">
                        {#if highlighted.has(c.service?.key)}<span class="badge badge-accent">Highlighted</span>{/if}
                        <!-- A caller no contract describes has no page: its name is text. -->
                        {#if c.uncontracted}<bdi class="cell-clip" title={c.service?.label || c.service?.key}>{c.service?.label || c.service?.key}</bdi><span class="badge badge-neutral">uncontracted</span>
                        {:else}<EntityLink ref={c.service} showStatus={false} />{/if}
                        {#if c.client}<span class="t-meta" data-testid="consumer-client" title={`From ${c.client.revision}'s manifest; confidence ${c.client.confidence}: a library in a manifest proves no call`}>{c.client.sdk} v{c.client.major}</span>{/if}
                        {#if c.direct}<span class="badge badge-info">Direct</span>{:else}<span class="badge badge-neutral">Transitive · depth {c.depth}</span>{/if}
                        {#if c.break}<span data-testid="consumer-break"><ProvenanceMark label={`About ${c.break.state} ${c.service?.label || c.service?.key}`} text={breakText(c.break)} /></span>{/if}
                      </div>
                    </td>
                    <td data-label="Path" class="path-cell">
                      {#if (c.path?.length ?? 0) > 0}<bdi>{c.path.map((p) => p.label).join(' → ')}</bdi>{#if c.pathTruncated} …{/if}{:else}<span class="text-dim">—</span>{/if}
                    </td>
                    {#if isEvent}
                      <td data-label="Effect"><span class="badge {EFFECT_BADGE[effectOf(c)]}">{EFFECT_META[effectOf(c)].label}</span>{#if c.note}<p class="text-3 consumer-note" data-testid="consumer-note">{c.note}</p>{/if}</td>
                    {:else}
                      <!-- A refused guarantee breaks the consumer whatever its range accepts, so its
                           range verdict is never shown as a plain pass next to the refusal. -->
                      <td data-label="Verdict">{#if c.unmet?.length}<span class="badge badge-neutral" title="The range verdict. The new revision still refuses a guarantee this consumer requires.">range {c.compatibilityVerdict}</span>{:else}<span class="badge {verdictClass(c.compatibilityVerdict)}">{c.compatibilityVerdict}</span>{/if}{#if c.compatibility === 'unknown'}<span class="consumer-range t-meta" data-testid="consumer-range-undeclared">{RANGE_NOT_DECLARED}</span>{:else if c.compatibility}<span class="consumer-range t-meta">accepts <code>{c.compatibility}</code></span>{/if}{#if c.note}<p class="text-3 consumer-note" data-testid="consumer-note">{c.note}</p>{/if}
                        {#if c.unmet?.length}
                          <div class="consumer-refused" data-testid="consumer-refused"><RequirementList unmet={c.unmet} /></div>
                        {/if}</td>
                    {/if}
                    <td data-label="Why" class="why-cell">
                      <div class="cell-badges">
                        <!-- A consumer only an inferred record names keeps one mark, the confidence
                             pill, whose title names the file the record read it from. -->
                        {#each (c.via ?? []).filter((v) => !inferredOnly || v !== 'inferred') as v (v)}<span class="badge badge-neutral">{v.replace(/_/g, ' ')}</span>{/each}
                        {#if c.provenance && !inferredOnly}<span class="badge badge-info">{c.provenance}</span>{/if}
                        <!-- Only a declared dependency is required or optional: an observed, uncontracted,
                             configuration or policy edge declares neither. -->
                        {#if c.direct && isEvent && c.via?.includes('dependency')}<span class="badge {c.required ? 'badge-err' : 'badge-warn'}" data-testid="consumer-requirement">{c.required ? 'required' : 'optional'}</span>{/if}
                        {#if c.sources?.length}<span data-testid="consumer-sources"><ProvenanceMark label={`About where ${c.service?.label || c.service?.key} uses it`} text={`Seen as ${c.sources.map((x) => SOURCE_WORDS[x] ?? x).join(' and ')}.`} /></span>{/if}
                        <span class="pill" title={[CONFIDENCE_EXPLAIN[c.confidence] || '', ...recordEv.map((e) => `Source: ${e.message}.`)].filter(Boolean).join(' ')}>{c.confidence}</span>
                      </div>
                      {#if ev.length}
                        <ul class="why-evidence">
                          {#each ev.slice(0, MAX_EVIDENCE_LINES) as e, ei (ei)}
                            <li><span class="why-msg">{e.message}</span>{#if e.at} <span class="t-meta">{formatRelative(e.at)}</span>{/if}{#if e.stale} <span class="badge badge-warn badge-stale" title="Older than 24h before this answer's snapshot, or without a time, so it does not count as current">stale</span>{/if}</li>
                          {/each}
                          {#if ev.length > MAX_EVIDENCE_LINES}<li class="t-meta">{countOf(ev.length - MAX_EVIDENCE_LINES, 'more fact')}</li>{/if}
                        </ul>
                      {/if}
                      {#if c.resources?.length}
                        <ul class="why-resources">
                          {#each c.resources as r, ri (ri)}
                            <li><bdi class="cell-clip" title={[r.entry, r.environment].filter(Boolean).join(' · ')}>{[r.entry, r.environment].filter(Boolean).join(' · ') || 'resource'}</bdi> <span class="badge {r.phase === 'Ready' ? 'badge-ok' : r.phase === 'Failed' ? 'badge-err' : 'badge-neutral'}">{r.phase}</span></li>
                          {/each}
                          {#if (c.resourcesTotal ?? 0) > c.resources.length}<li class="t-meta">{countOf(c.resourcesTotal - c.resources.length, 'more resource')}</li>{/if}
                        </ul>
                      {/if}
                    </td>
                    <td data-label="Runs on" class="runs-cell">
                      {#if targets.length}
                        <ul class="runs-list">
                          {#each targets.slice(0, 2) as t (t.key)}{@const tc = targetCluster(t.key)}{@const late = clusterStale(tc, result?.meta?.clusters)}<li><!-- An answer read from several clusters names the target's cluster; the full name and uid are in the title. --><span title={clusterTitle(tc, result?.meta?.clusters) || undefined}><EntityLink ref={tc ? { ...t, label: clusterPrefix(tc, result?.meta?.clusters) + (t.label || t.key) } : t} showStatus={false} showKind={false} /></span>{#if c.staleTargets?.includes(t.key)} <span class="badge badge-warn badge-stale" data-testid="consumer-target-stale" title="Its evidence is older than 24h before this answer's snapshot, has no time or is marked stale, so the consumer was last reported there">stale</span>{:else if late} <span class="badge badge-warn badge-stale" data-testid="consumer-target-cluster-stale" title={late}>stale</span>{/if}</li>{/each}
                        </ul>
                        {@const more = Math.max(c.targetsTotal ?? targets.length, targets.length) - Math.min(2, targets.length)}
                        {#if more > 0}<span class="t-meta" title={targets.slice(2).map((t) => t.label || t.key).join(', ')}>+{formatCount(more)}</span>{/if}
                      {:else}<span class="text-dim">—</span>{/if}
                    </td>
                    <td data-label="Owner">
                      <!-- The label wraps: an ellipsis cannot show inside the link's inline-flex box. -->
                      {#if c.ownerRef}<EntityLink ref={c.ownerRef} showStatus={false} showKind={false} />
                      {:else if c.owner}<span class="cell-clip" title={c.owner}>{c.owner}</span>{:else}<span class="text-dim">—</span>{/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
          {/if}
          <nav class="consumer-pager" aria-label="Consumer pages" data-view-total={cMatching}>
            <span class="text-3">Showing {formatCount(cShownFrom)}–{formatCount(cShownTo)} of {formatCount(cMatching)}{consumers.outcome ? ` ${outcomeLabel(consumers.outcome).toLowerCase()}` : ''}{pagingConsumers ? ' · loading…' : ''}</span>
            <div class="pager-btns">
              <Button size="sm" disabled={!cHasPrev || pagingConsumers} onclick={() => analyze(Math.max(0, (consumers.offset ?? 0) - CONSUMER_PAGE), true)}>Previous</Button>
              <Button size="sm" disabled={!cHasNext || pagingConsumers} onclick={() => analyze(consumers.nextOffset, true)}>Next</Button>
            </div>
          </nav>
        </TableToggle>
        {/if}
      </div>

      <!-- More details: the two complete distributions, the owners and the targets. -->
      <details class="ca-fold disclosure" data-testid="changes-more">
        <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2>More details</h2>
          <span class="ca-fold-meta">{countOf(owners.total, 'owner')} · {countOf(activeTargets.total, 'target')}</span>
        </summary>
        <div class="ca-fold-body">
        {#if consumers.total}
          <!-- Both rankings come from the backend tallies over EVERY consumer, so they do
               not change as the table pages. -->
          <div class="impact-viz" data-testid="impact-consumer-viz">
            {#if !result.event}
            <DistributionBar title="By version range" level={3} description="Does each consumer's declared range accept the new revision?"
              segments={verdictSegments(consumers.byVerdict)} total={consumers.total} />
            {/if}
            <DistributionBar title="By evidence" level={3} description="How each consumer is known." segments={confidenceSegments(consumers.byConfidence)} total={consumers.total} />
          </div>
        {/if}
        <div class="meta-lists" data-testid="changes-owners-targets">
          <PreviewSection title="Owners" level={3} role="subsection" total={owners.total} count={owners.count} truncated={owners.truncated} empty="No owners identified.">
            <EntityRefList items={owners.items} showStatus={false} />
          </PreviewSection>
          <PreviewSection title="Operational targets running this" level={3} role="subsection" total={activeTargets.total} count={activeTargets.count} truncated={activeTargets.truncated} empty="No target runs an affected revision.">
            <EntityRefList items={activeTargets.items} />
          </PreviewSection>
        </div>
        </div>
      </details>

      {#if limitations.count > 0}
        <details class="ca-fold disclosure" data-testid="changes-limitations">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2>Incomplete evidence</h2>
            <span class="ca-fold-meta">{formatCount(limitations.total)}</span>
          </summary>
          <div class="ca-fold-body">
            <!-- Eighty gaps opened at once is a wall; the first eight, then the rest on ask. -->
            <LimitationsList items={limitations.items.slice(0, limShown)} />
            {#if limitations.items.length > limShown}
              <Button size="sm" onclick={() => { limShown = Infinity; }}>Show all {formatCount(limitations.items.length)}</Button>
            {/if}
            {#if limitations.truncated}<p class="text-dim">Showing {formatCount(limitations.count)} of {formatCount(limitations.total)}.</p>{/if}
          </div>
        </details>
      {/if}
    </div>
    </div>
  {:else}
    <!-- The selectors default to a sensible pair, so telling the user to "choose an
         earlier and a later revision" asked for something already done and left the
         actual next step (press the button) unsaid. Only ask for a selection when one
         is genuinely missing. -->
    {#if isEvent}
      {#if eventNeedsService}
        <EmptyState title="A regression needs a service" message="A regression belongs to one revision of one service: open one of the providers and ask there." />
        <p class="disco-more" data-testid="changes-event-needs-service"><a href={fleetServicesUrl({ offering: offeringKey })}>Providers of {offeringKey}</a></p>
      {:else if eventNeedsExternal}
        <div data-testid="changes-event-needs-external"><EmptyState title="A change is asked of an external system" message="Only an external system changes outside Pacto's view. For a change of this {subjectNoun}, compare two of its revisions." /></div>
      {:else if eventNotExternal}
        <div data-testid="changes-event-not-external"><EmptyState title="Not a question about an external system" message="Pacto publishes no revision of an external system, so it is never removed or regressed here. Ask what happens if it changes or becomes unavailable." /></div>
      {:else if unknownEvent}
        <EmptyState identity title="Unknown event" message="The link asks about “{unknownEvent}”, which this dashboard does not know. Choose what happens to the {subjectNoun} and press Ask." />
      {:else if eventKind === 'regressed' && !eventRev.trim()}
        <EmptyState identity title="Name the revision" message="A version, or an artifact digest to read delivery evidence." />
      {:else}
        <EmptyState identity title="Ready to ask" message="Press Ask." />
      {/if}
    {:else if fromRevKey && toRevKey}
      <EmptyState identity title="Ready to compare" message="Press Compare revisions." />
    {:else}
      <EmptyState identity title="Pick two revisions" message="A From and a To." />
    {/if}
  {/if}
{/if}
</div>

<style>
  .impact-viz { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr)); gap: var(--sp-4); }

  .migrate-note { color: var(--c-text-2); font-size: var(--text-sm); margin: 0; }

  /* The two halves of one question ("the contract changed" vs "something running is
     affected") are separate folds under one rule, never one undivided block. */

  .svc-line { display: flex; align-items: center; gap: var(--sp-2); }
  .selectors { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-3); }
  .field { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .field-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--sp-1) var(--sp-2); min-width: 0; }
  .ca-anchors { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  .ca-help { margin: 0; }
  .ca-proposal { margin: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; overflow-wrap: anywhere; }
  .ca-pick { display: flex; flex-direction: column; gap: var(--sp-3); max-width: 40rem; }
  .ca-pick-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .ca-top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--sp-2) var(--sp-4); min-width: 0; }
  .ca-landed { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-3); margin: 0; min-width: 0; }
  .ca-go { display: inline-flex; flex-wrap: wrap; gap: var(--sp-2); }
  .ca-landed-item { min-width: 0; overflow-wrap: anywhere; }
  .field label { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  /* Names ellipsize on one line (the whole name is in the link's title) instead of
     breaking mid-word down a narrow column. */
  .consumer-cell :global(.ei-label) { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: block; min-width: 0; max-width: 100%; }
  /* The context (a registry domain) wraps to a line of its own instead of being
     squeezed beside a long name. */
  .consumer-cell :global(.entity-identity) { max-width: 100%; }
  /* The link holding a name is capped at its cell, so the name ellipsizes inside it
     instead of running into the next column or out of a card. */
  .consumer-cell :global(.entity-link), .runs-list :global(.entity-link) { max-width: 100%; }
  .form-actions { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); flex-wrap: wrap; }
  .check-field { display: inline-flex; align-items: center; gap: var(--sp-2); font-size: var(--text-sm); color: var(--c-text-2); }
  .check-field input:disabled { cursor: not-allowed; }

  .consumer-refused { display: flex; flex-direction: column; gap: var(--sp-1); align-items: flex-start; margin-top: var(--sp-1); }
  .consumer-note { margin: var(--sp-1) 0 0; font-size: var(--text-xs); }
  .consumer-range { display: block; margin-top: var(--sp-1); overflow-wrap: anywhere; }
  .ca-stack { border-top: 1px solid var(--c-border); }
  .ca-ranges { margin-block: var(--sp-2); color: var(--c-text-3); min-inline-size: 0; overflow-wrap: anywhere; }
  .ca-ranges p { margin: 0; display: flex; align-items: center; gap: var(--sp-1); flex-wrap: wrap; }
  /* Its parts are separate facts: a word gap apart, never read as one run. */
  .ca-ranges p.ca-ext-change { column-gap: var(--sp-2); }
  .ca-pin summary { cursor: pointer; }
  .ca-pin-head { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .ca-pin-snippet { margin: var(--sp-1) 0 0; padding: var(--sp-2) var(--sp-3); overflow-x: auto; max-inline-size: 100%; background: var(--c-surface); border: 1px solid var(--c-border); border-radius: var(--radius-sm); font-size: var(--text-xs); }
  .row-muted td { color: var(--c-text-3); }
  .ca-plan { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; margin-block: var(--sp-3); }
  .ca-fold { border-bottom: 1px solid var(--c-border); padding: var(--sp-2) 0; scroll-margin-top: calc(var(--navbar-h) + var(--sp-4)); }
  .ca-fold > summary h2 { margin: 0; }
  .ca-fold-meta { flex: 1; text-align: end; color: var(--c-text-3); font-size: var(--text-sm); }
  .ca-fold-body { display: flex; flex-direction: column; gap: var(--sp-3); padding: var(--sp-2) 0 var(--sp-3); }
  .check-row { display: inline-flex; align-items: center; gap: var(--sp-2); }
  .disco-more { margin: var(--sp-3) 0 0; font-size: var(--text-sm); color: var(--c-text-3); }

  .partial-banner { display: flex; align-items: center; gap: var(--sp-3); flex-wrap: wrap; padding: var(--sp-3) var(--sp-4); margin-bottom: var(--sp-4); border: 1px solid var(--c-warn-border); border-radius: var(--radius-sm); background: var(--c-warn-bg); color: var(--c-text-2); font-size: var(--text-sm); }
  .partial-banner strong { color: var(--c-warn); }

  /* The question switch: two radio choices that wrap, each a full touch target. */
  .ca-mode { display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-4); border: 0; margin: 0; padding: 0; min-width: 0; }
  .ca-mode-opt { display: inline-flex; align-items: center; gap: var(--sp-2); min-height: var(--touch-min); font-size: var(--text-sm); color: var(--c-text-2); }

  .ca-evidence { display: flex; flex-direction: column; gap: var(--sp-2); }
  .ca-evidence h2 { margin: 0; }
  .ca-evidence-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .ca-evidence-list li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-2); min-width: 0; }
  .ca-ev-where, .ca-ev-msg { overflow-wrap: anywhere; min-width: 0; }

  /* The consumers table: a grid whose tracks each have a floor, wide enough for all six;
     narrower than that, every row becomes a card of labelled values. */
  .ca-consumers { container-name: dtable ca-consumers; }
  @container ca-consumers (min-width: 66rem) {
    /* The Verdict column never narrows below its widest word, a status badge such as
       "incompatible" in a wide font: a 12ch floor let the badge spill out of its box. */
    .ca-table { display: grid; grid-template-columns: minmax(18ch, 1.3fr) minmax(14ch, 1fr) minmax(min-content, 0.8fr) minmax(26ch, 2fr) minmax(14ch, 1fr) minmax(12ch, 0.9fr); }
    .ca-table thead, .ca-table tbody, .ca-table tr { display: contents; }
    .ca-table td { min-width: 0; }
  }
  /* Exclusive of the grid's 66rem, so at exactly that width only one form applies. */
  @container ca-consumers (width < 66rem) {
    .ca-table, .ca-table tbody, .ca-table tr, .ca-table td { display: block; width: 100%; }
    .ca-table thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    .ca-table tr { padding: var(--sp-2) 0; }
    .ca-table tr + tr { border-top: 1px solid var(--c-border); }
    .ca-table td { border: none; padding: var(--sp-1) var(--sp-3); }
    .ca-table td[data-label]::before { content: attr(data-label); display: block; color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); }
  }
  .why-evidence, .why-resources, .runs-list { list-style: none; margin: var(--sp-1) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-xs); min-width: 0; }
  .why-msg { overflow-wrap: anywhere; }
  .runs-list { margin: 0; }
  .runs-list :global(.ei-label) { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: block; min-width: 0; max-width: 100%; }
  .runs-list :global(.entity-identity) { max-width: 100%; }
  .runs-list li { min-width: 0; }

  .path-cell { font-family: var(--font-mono, monospace); font-size: var(--text-xs); }
  .consumer-tools { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4); margin: var(--sp-3) 0; }
  .consumer-pager { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); flex-wrap: wrap; margin-top: var(--sp-3); }
  .pager-btns { display: flex; gap: var(--sp-2); }

  .meta-lists { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: var(--sp-4); }

  .text-dim { color: var(--c-text-3); }
  .text-2 { color: var(--c-text-2); }
  .text-3 { color: var(--c-text-3); font-size: var(--text-sm); }

  @media (max-width: 768px) {
    .selectors { grid-template-columns: 1fr; }
  }
</style>
