<script>
  import Listbox from '../lib/primitives/Listbox.svelte';
  import { joinAnd } from '../lib/answers.ts';
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader, productListState } from '../lib/productLoader.svelte.ts';
  import { statusLabel, STATUS_FILTER_OPTIONS } from '../lib/format.ts';
  import { businessDomainLabel, GAP_WORDS, NO_DOMAIN, UNKNOWN_DOMAIN } from '../lib/entityLabels.ts';
  import { ownerKeyLabel, ownerKeyKind } from '../lib/owners.ts';
  import { fleetTeamsUrl, hashForHref, fleetEntityUrl, SERVICE_FILTERS } from '../lib/router.ts';
  import { hashHref } from '../lib/hashQuery.svelte.ts';
  import Fold from './Fold.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import SegFilter from './SegFilter.svelte';
  import EntityCombobox from './EntityCombobox.svelte';
  import KnowledgeBanner from './KnowledgeBanner.svelte';
  import EntityLink from './EntityLink.svelte';
  import ProductEmptyState from './ProductEmptyState.svelte';
  import StaleRefreshNotice from './StaleRefreshNotice.svelte';
  import ActiveFilterChips from './ActiveFilterChips.svelte';
  import DistributionBar from './viz/DistributionBar.svelte';
  import HorizontalBars from './viz/HorizontalBars.svelte';
  import { complianceSegments, ownershipSegments, ownershipHrefs, ownerRanking, statusHrefs, bucketLabel, OWNERSHIP_STATES } from '../lib/distributions.ts';
  import Pager from './Pager.svelte';
  import ListSort from './ListSort.svelte';
  import { urlInt, limitParam, pastEnd } from '../lib/paging.ts';
  import { formatCount, plainIds } from '../lib/format.ts';
  import { PHASE_WORDS } from '../lib/provisioning.ts';
  import { flip } from 'svelte/animate';
  import { MOTION, dur } from '../lib/motion.ts';
  import { formatDate } from '../lib/dateFormat.ts';
  import LazyView from './LazyView.svelte';
  import { loadPostureFigure, loadClusterFilter } from '../lib/lazyFigures.ts';
  import { provenance } from '../lib/provenance.ts';
  import ProvenanceMark from './ProvenanceMark.svelte';

  // Every service (#600 P24): the Services list folded into Home (amendment
  // 2026-11-25i), collapsed until a reader opens it or arrives with a filter, the
  // destination of the backend EntryPointServices href (/fleet/services redirects to
  // Home grouped by domain). Show filters it in place: Every service, Needs someone,
  // Inferred or Linked with no Pacto, and the count in its title follows. It reads
  // nothing until it is open. It consumes /api/fleet/entities?kinds=service
  // through the generated SDK facade -- NEVER the legacy preloaded /api/services list
  // and never a FleetSnapshot reconstruction. Filters and the page offset live in the
  // URL, so the filtered/paged list is deep-linkable and back/forward-restorable.
  //
  // `owner` and `ownerKey` are the two owner questions the backend distinguishes:
  // `owner` is free-text SEARCH (a substring over team, DRI and contacts, so typing
  // `team-a` finds `team-a-platform` too) and `ownerKey` is exact canonical IDENTITY.
  // The text box writes the first; picking a suggestion, or arriving from an owner
  // page or a per-owner ranking row, writes the second.
  let { services = '', fold = '', open = false, text = '', owner = '', ownerKey = '', ownership = '', gap = '', status = '', domain = '', businessDomain = '', capability = '', offering = '', consumes = '', phase = '', createdFrom = '', declaration = '', group = '', cluster = '', offset = '', limit = '', sort = '', refreshTick = 0 } = $props();

  const PAGE_SIZE = 25;
  // The created-from values that name no golden path (B5), in words.
  const ORIGIN_WORDS = { '(none)': 'None declared', '(unresolved)': 'Origin not resolved' };
  const pageOffset = $derived(urlInt(offset));
  const pageLimit = $derived(urlInt(limit) || PAGE_SIZE);
  // Natural name order by default, so service-2 comes before service-10.
  const order = $derived(sort || 'name');
  const anyFilter = $derived(!!(services || text || owner || ownerKey || ownership || gap || status || domain || businessDomain || capability || offering || consumes || phase || createdFrom || declaration || group || cluster));

  // The search box is a local draft synced from the URL; it commits on submit so
  // typing does not spam browser history. It re-syncs when the URL text changes
  // (external navigation / back-forward).
  // Seeded once; the effect below keeps it in step with the URL.
  let textDraft = $state(untrack(() => text));
  // The text the last submit wrote to the URL. Its echo reaches `text` a hashchange later,
  // by when the reader may have typed on; adopting it would drop those keystrokes.
  let submittedText = null;
  $effect(() => { if (text !== submittedText) textDraft = text; submittedText = null; });

  // One reusable, race-safe loader: the fetcher reads the current
  // params at request time; sync(key) dedupes the initial load and the generation
  // guard prevents an older response overwriting a newer route/filter/refresh.
  const loader = createProductLoader(() => api.fleetEntities({
    kinds: ['service'],
    text: text || undefined,
    owner: owner || undefined,
    ownerKey: ownerKey || undefined,
    ownership: ownership || undefined,
    gap: gap || undefined,
    status: status || undefined,
    domain: domain || undefined,
    businessDomain: businessDomain || undefined,
    capability: capability || undefined,
    offering: offering || undefined,
    consumes: consumes || undefined,
    phase: (consumes && phase) || undefined,
    createdFrom: createdFrom || undefined,
    declaration: (services === 'inferred' ? 'inferred' : declaration) || undefined,
    needsSomeone: services === 'problems' || undefined,
    linked: services === 'linked' || undefined,
    group: group || undefined,
    cluster: cluster || undefined,
    // Golden paths have their own tab and stay out of the service population.
    template: 'exclude',
    offset: pageOffset || undefined,
    limit: pageLimit,
    sort: order,
  }));
  // queryIdentity is the QUESTION -- every filter and the page, and deliberately not
  // refreshTick, which only asks the same question again. requestKey adds the tick so a
  // poll still fires. Retaining rows across a refresh is stale-while-revalidate;
  // retaining them across a filter change would be showing one query's answer under
  // another query's heading, so `list` is gated on the tag matching. A page turn is the
  // exception: the old page stays, under a "Loading another page" line, until the next lands.
  const queryIdentity = $derived(`${services}@@${text}@@${owner}@@${ownerKey}@@${ownership}@@${gap}@@${status}@@${domain}@@${businessDomain}@@${capability}@@${offering}@@${consumes}@@${phase}@@${createdFrom}@@${declaration}@@${group}@@${cluster}@@${pageOffset}@@${pageLimit}@@${order}`);
  // listIdentity is the same question without its page: a page turn keeps the rows.
  const listIdentity = $derived(`${services}@@${text}@@${owner}@@${ownerKey}@@${ownership}@@${gap}@@${status}@@${domain}@@${businessDomain}@@${capability}@@${offering}@@${consumes}@@${phase}@@${createdFrom}@@${declaration}@@${group}@@${cluster}@@${order}`);
  // Opened by the reader, or by a link to it (fold=services, which every list link
  // carries), its Show filter or its page. The filters it shares with the attention rail
  // (owner, status, domain) open only the rail when an attention link carries them.
  let opened = $state(false);
  const isOpen = $derived(opened || open || fold === 'services' || !!services || !!offset);
  $effect(() => { if (isOpen) loader.sync(`${queryIdentity}@@${refreshTick}`, queryIdentity, listIdentity); });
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

  // Every filter change resets the offset to page 1; a patch value of '' clears that
  // filter (`?? current` only falls back on null/undefined, never on the empty string).
  // Home keeps its map, rail and grouping: a control writes only the list's own keys.
  function urlWith(patch, off = 0, lim = pageLimit) {
    const keys = Object.fromEntries(Object.entries(patch).map(([k, v]) => [k, v || null]));
    // A phase narrows one offering's consumers, so it goes with them.
    if (patch.consumes === '') keys.phase = null;
    if ('sort' in keys) { keys.ssort = keys.sort; delete keys.sort; }
    return hashHref({ ...keys, soffset: off || null, slimit: limitParam(lim, limit, PAGE_SIZE) ?? null });
  }
  function apply(patch) { location.hash = urlWith(patch); }
  function submitSearch(e) { e.preventDefault(); submittedText = textDraft; apply({ text: textDraft }); }
  function clearAll() { location.hash = hashHref(Object.fromEntries([...SERVICE_FILTERS, 'services', 'soffset', 'slimit', 'ssort'].map((k) => [k, null]))); }

  // A picked suggestion goes to that exact service, by the canonical href the backend
  // put on the reference (falling back to its canonical key) -- never to a filter
  // rebuilt from the visible name, which two registries can share.
  function openSuggestion(ref) {
    location.hash = ref.href ? hashForHref(ref.href) : fleetEntityUrl(ref.kind, ref.key);
  }
  // An owner suggestion is a filter, not a destination, and picking one from the
  // backend's own owner inventory is an IDENTITY: it commits ownerKey and drops any
  // free text, so `team-a` means team-a and not every owner whose name contains it.
  // Typing into the box instead keeps the generous search.
  //
  // ownerBox is what the field stands for; ownerCommitted is the text the last commit
  // put there. Picking a suggestion adopts its label into the input and the browser
  // then fires `change` on blur carrying that same text -- without ownerCommitted, that
  // echo would re-read the exact owner the user just chose as a substring search.
  // The box holds the owner's NAME, both when it came from a pick and when the
  // reader typed it: `team:alice` is how the filter travels, not how anyone writes
  // an owner. It has to match the label EntityCombobox adopts on select, or the
  // blur echo re-reads the exact choice as a substring search and undoes it.
  const ownerBox = $derived(ownerKey ? ownerKeyLabel(ownerKey) : owner);
  // The chip names the owner the way the reader picked them, with the namespace
  // that makes the choice unambiguous — never the raw `team:`/`dri:` wire form.
  const ownerChipValue = $derived(
    ownerKeyKind(ownerKey) ? `${ownerKeyLabel(ownerKey)} (${ownerKeyKind(ownerKey)})` : ownerKey,
  );
  let ownerCommitted = $state('');
  $effect(() => { ownerCommitted = ownerBox; });
  // ref.KEY, not ref.label: the label is the owner's name and two owners can share
  // one, so filtering by it would hand back both estates as if they were one.
  // ref.KEY decides who, ref.label decides what the box reads. Filtering on the
  // label would hand back both estates when two owners share a name.
  function pickOwner(ref) { ownerCommitted = ref.label ?? ''; apply({ ownerKey: ref.key ?? '', owner: '' }); }
  function searchOwner(v) { if (v !== ownerCommitted) { ownerCommitted = v; apply({ owner: v, ownerKey: '' }); } }

  // The non-compliant owner ranking's remainder: no single canonical owner.
  const UNIDENTIFIED = 'No identified owner';
  // Declared: a contract or a Pacto target describes it. Inferred: Pacto only sees its workload.
  const DECLARATION_WORDS = { declared: 'Declared', inferred: 'Inferred' };
  const chips = $derived([
    text ? { key: 'text', label: 'Search', value: text } : null,
    ownerKey ? { key: 'ownerKey', label: 'Owner', value: ownerChipValue } : null,
    // Named apart from the exact one on purpose: the two chips can both be present,
    // and a reader must be able to tell which of them is the loose one.
    owner ? { key: 'owner', label: 'Owner search', value: owner } : null,
    ownership ? { key: 'ownership', label: 'Ownership', value: ownership === 'unidentified' ? UNIDENTIFIED : bucketLabel(OWNERSHIP_STATES, ownership) } : null,
    gap ? { key: 'gap', label: 'Knowledge gap', value: GAP_WORDS[gap] ?? gap } : null,
    status ? { key: 'status', label: 'Status', value: statusLabel(status) } : null,
    businessDomain ? { key: 'businessDomain', label: 'Domain', value: businessDomainLabel(businessDomain) } : null,
    capability ? { key: 'capability', label: 'Declared capability', value: capability } : null,
    offering ? { key: 'offering', label: 'Offering', value: offering } : null,
    consumes ? { key: 'consumes', label: 'Consumes', value: consumes } : null,
    consumes && phase ? { key: 'phase', label: 'Provisioning phase', value: PHASE_WORDS[phase] ?? phase } : null,
    createdFrom ? { key: 'createdFrom', label: 'Created from', value: ORIGIN_WORDS[createdFrom] ?? createdFrom } : null,
    domain ? { key: 'domain', label: 'Registry', value: domain } : null,
    declaration ? { key: 'declaration', label: 'Declaration', value: DECLARATION_WORDS[declaration] ?? declaration } : null,
    // The key is rule/namespace/name; the rows carry its words.
    group ? { key: 'group', label: 'Group', value: list?.entities?.find((r) => r.group?.key === group)?.group?.label ?? group } : null,
    cluster ? { key: 'cluster', label: 'Cluster', value: clusters.find((c) => c.id === cluster)?.name || cluster } : null,
  ].filter(Boolean));
  // The latest answer's clusters, kept while the next question loads so the filter stays put.
  const clusters = $derived(loader.data?.meta?.clusters ?? []);

  // The Domain box holds the domain's name, "No domain" for the (none) filter or
  // "Domain unknown" for (unknown). A pick commits the domain; typed text commits on
  // Enter or blur, and either label (or its filter value) asks for that group.
  const domainBox = $derived(businessDomain ? businessDomainLabel(businessDomain) : '');
  let domainCommitted = $state('');
  $effect(() => { domainCommitted = domainBox; });
  function pickDomain(ref) { domainCommitted = ref.label ?? ''; apply({ businessDomain: ref.key ?? '' }); }
  function typeDomain(v) {
    if (v === domainCommitted) return;
    domainCommitted = v;
    const is = (value, label) => v === value || v.toLowerCase() === label.toLowerCase();
    apply({ businessDomain: is(NO_DOMAIN, businessDomainLabel('')) ? NO_DOMAIN : is(UNKNOWN_DOMAIN, businessDomainLabel(UNKNOWN_DOMAIN)) ? UNKNOWN_DOMAIN : v });
  }
  // Created from (T3): a search over the golden paths, plus the two origins no path names,
  // typed in words ("None declared", "Origin not resolved") as the filter chip says them.
  const createdBox = $derived(createdFrom ? (ORIGIN_WORDS[createdFrom] ?? createdFrom) : '');
  let createdCommitted = $state('');
  $effect(() => { createdCommitted = createdBox; });
  function pickCreated(ref) { createdCommitted = ref.label ?? ''; apply({ createdFrom: ref.key ?? '' }); }
  function typeCreated(v) {
    if (v === createdCommitted) return;
    createdCommitted = v;
    const word = Object.entries(ORIGIN_WORDS).find(([k, w]) => v === k || v.toLowerCase() === w.toLowerCase());
    apply({ createdFrom: word ? word[0] : v });
  }
  // The capability types come from the backend aggregate over every matched service,
  // so the options never describe only the page on screen. A selected type the current
  // match no longer holds stays listed, so the select never silently shows "Any".
  const capabilityOptions = $derived.by(() => {
    const opts = (agg?.capabilities ?? []).map((c) => ({ value: c.type, label: `${c.type} (${formatCount(c.services)})` }));
    if (capability && !opts.some((o) => o.value === capability)) opts.unshift({ value: capability, label: `${capability} (0)` });
    return opts;
  });
  // The platform offerings the matched services provide, from the same aggregate.
  const offeringOptions = $derived.by(() => {
    const opts = (agg?.offerings ?? []).map((c) => ({ value: c.type, label: `${c.type} (${formatCount(c.services)})` }));
    if (offering && !opts.some((o) => o.value === offering)) opts.unshift({ value: offering, label: `${offering} (0)` });
    return opts;
  });

  // The inventory. `aggregate` is computed by the backend over every service matching
  // these filters, with paging deliberately excluded, so it answers "what does this
  // filter select" rather than "what happens to be on screen".
  //
  // This page used to tally the 25 rendered rows instead. That bar was honest about its
  // scope in a caption and still wrong to draw: page 1 of a 400-service fleet is a
  // sample nobody chose, it changed shape as you paged, and it could not answer the
  // question the reader was actually asking. It is gone rather than demoted -- keeping
  // both would put two compliance bars with different denominators on one screen.
  const agg = $derived(list?.aggregate ?? null);
  // No identified owner: unowned, disputed or owned by contacts alone, which is what
  // ownership=unidentified lists; the Evidence fact is the provenance in words.
  const unidentified = $derived((agg?.ownership?.unowned ?? 0) + (agg?.ownership?.conflicting ?? 0) + (agg?.unidentifiedOwnership ?? 0));
  const evidence = $derived(provenance(list?.meta));
  // The declared services only: every tally below partitions them, and an inferred
  // service has no contract, so it is no "unclassified" share of any of them.
  const matched = $derived(agg?.services ?? 0);
  const inferredMatched = $derived(agg?.inferredServices ?? 0);
  const scopeNote = $derived(anyFilter
    ? `All ${formatCount(matched)} matching ${matched === 1 ? 'service' : 'services'}, across every page.`
    : `All ${formatCount(matched)} ${matched === 1 ? 'service' : 'services'} in the snapshot.`);
  const complianceOfMatch = $derived(complianceSegments(agg?.serviceCompliance,
    statusHrefs((s) => urlWith({ status: s }))));
  const ownershipOfMatch = $derived(ownershipSegments(agg?.ownership,
    ownershipHrefs((v) => urlWith({ ownership: v }))));
  // A ranking, NOT a partition -- see ownerRanking for what the rows leave out and why
  // the destination carries `ownership` as well as `owner`. Each row narrows THIS query
  // rather than jumping to the owner page, so the filters the reader already set survive
  // the click.
  const rank = $derived(ownerRanking(agg, (o) => urlWith({ ownerKey: o, owner: '', ownership: 'consistent' })));
  const ranked = $derived(rank.services);
  const rankedTargets = $derived(rank.targets);
  const distinctOwners = $derived(rank.distinct);
  const rankNote = $derived(rank.note);

  // The answer line: which of these services need someone. Read off the same backend
  // aggregate the bars draw, so it covers every match, not the page.
  const svcAnswer = $derived.by(() => {
    if (!agg || matched === 0) return '';
    const c = agg.serviceCompliance ?? {};
    const o = agg.ownership ?? {};
    const parts = [
      c.nonCompliant ? `${formatCount(c.nonCompliant)} not compliant` : '',
      c.invalid ? `${formatCount(c.invalid)} with an invalid contract` : '',
      o.conflicting ? `${formatCount(o.conflicting)} with disputed owners` : '',
      o.unowned ? `${formatCount(o.unowned)} with no owner` : '',
    ].filter(Boolean);
    if (!parts.length) return '';
    return `${joinAnd(parts)}.`;
  });

  function removeChip(key) { apply({ [key]: '' }); }
</script>

<Fold title="List" id="services" testid="service-list-fold" open={isOpen} ontoggle={(e) => { opened = e.currentTarget.open; }}
  meta={list ? `fine search over ${formatCount(total)} service${total === 1 ? '' : 's'}` : 'fine search over every service'}>
  <!-- Nothing renders, and so nothing reads or waits, until the fold is open. -->
  {#if isOpen}
  <SegFilter key="services" page="soffset" label="Show" testid="services-show" options={[{ value: '', label: 'Every service' }, { value: 'problems', label: 'Needs someone' }, { value: 'inferred', label: 'Inferred' }, { value: 'linked', label: 'Linked with no Pacto' }]} />
  {#if state.kind === 'ready' && matched === 0 && inferredMatched > 0}
    <p class="page-answer t-body" data-testid="services-answer">
      {formatCount(inferredMatched)} inferred {inferredMatched === 1 ? 'service' : 'services'}: no contract Pacto read describes {inferredMatched === 1 ? 'it' : 'them'}, so Pacto cannot tell {inferredMatched === 1 ? 'its' : 'their'} compliance or ownership.
    </p>
  {:else if state.kind === 'ready' && matched > 0}
    <p class="page-answer t-body" data-testid="services-answer">
      {#if svcAnswer}<strong>Needs someone:</strong> {svcAnswer}{:else}<strong>Nothing failing{knowledge.incomplete ? ' found' : ''}.</strong> No service here is known to break its contract or lack a clear owner.{/if}
    </p>
  {/if}

  <div class="sv-filters">
    <!-- Suggestions come from the backend Entities query, restricted to services, so
         what is offered is what exists rather than what happens to be on this page.
         Nothing commits until the user picks a suggestion, presses Enter or submits:
         typing must not write a history entry per keystroke. -->
    <form class="sv-search" onsubmit={submitSearch} role="search">
      <EntityCombobox
        id="svc-search"
        bind:value={textDraft}
        kinds={['service']}
        placeholder="Search services..."
        label="Search services by name, key or registry"
        testid="svc-search"
        onselect={openSuggestion}
      />
      <Button type="submit">Search</Button>
    </form>
    <!-- Not a wrapping <label>: a click inside one is forwarded to its control, which
         would swallow the click on a suggestion. The association is by `for` instead. -->
    <div class="sv-field">
      <label for="svc-owner">Owner</label>
      <!-- Owner and Domain are backend entity kinds derived from the whole snapshot, so
           their suggestions are the complete populations. Registry below stays free
           text: there is no registry facet to draw from, and suggesting registry paths
           off the 25 rows on screen would quietly present a page as the fleet. -->
      <EntityCombobox
        id="svc-owner"
        value={ownerBox}
        kinds={['owner']}
        placeholder="team or DRI"
        label="Filter by owner"
        testid="svc-owner"
        onselect={pickOwner}
        oncommit={searchOwner}
      />
    </div>
    <!-- Who owns it (a name, above) and whether ownership is declared at all (a state)
         are different questions, so they are different controls and they compose. -->
    <span class="sv-field">
      <span aria-hidden="true">Ownership</span>
      <Listbox label="Filter by declared ownership" value={ownership} onchange={(v) => apply({ ownership: v })} options={[{ value: '', label: 'Any ownership' }, ...OWNERSHIP_STATES, { value: 'unidentified', label: UNIDENTIFIED }]} />
    </span>
    <!-- The wire enum is the option value; the option text is the word the badges in the
         list below use, so the picker and the rows name one state the same way. -->
    <span class="sv-field">
      <span aria-hidden="true">Status</span>
      <Listbox label="Filter by compliance status" value={status} onchange={(v) => apply({ status: v })} options={[{ value: '', label: 'Any status' }, ...STATUS_FILTER_OPTIONS.map((s) => ({ value: s, label: statusLabel(s) }))]} />
    </span>
    <div class="sv-field">
      <label for="svc-domain">Domain</label>
      <EntityCombobox
        id="svc-domain"
        value={domainBox}
        kinds={['domain']}
        placeholder="domain or No domain"
        label="Filter by domain"
        testid="svc-domain"
        onselect={pickDomain}
        oncommit={typeDomain}
      />
    </div>
    <div class="sv-field">
      <label for="svc-created">Created from</label>
      <EntityCombobox
        id="svc-created"
        value={createdBox}
        kinds={['service']}
        filters={{ template: 'only' }}
        placeholder="golden path or None declared"
        label="Filter by the golden path a service was created from"
        testid="svc-created"
        onselect={pickCreated}
        oncommit={typeCreated}
      />
    </div>
    <span class="sv-field">
      <span aria-hidden="true">Declared capability</span>
      <Listbox label="Filter by self-declared capability" value={capability} onchange={(v) => apply({ capability: v })} options={[{ value: '', label: 'Any' }, ...capabilityOptions]} />
    </span>
    <span class="sv-field">
      <span aria-hidden="true">Offering</span>
      <Listbox label="Filter by platform offering" value={offering} onchange={(v) => apply({ offering: v })} options={[{ value: '', label: 'Any' }, ...offeringOptions]} />
    </span>
    <span class="sv-field">
      <span aria-hidden="true">Declaration</span>
      <Listbox label="Filter by declaration" value={declaration} onchange={(v) => apply({ declaration: v })} options={[{ value: '', label: 'All' }, ...Object.entries(DECLARATION_WORDS).map(([v, w]) => ({ value: v, label: w }))]} />
    </span>
    <label class="sv-field">
      <span>Registry</span>
      <input class="input" type="text" value={domain} placeholder="exact registry path" aria-label="Filter by registry path"
        onchange={(e) => apply({ domain: e.currentTarget.value.trim() })} />
    </label>
    {#if clusters.length >= 2 || cluster}<LazyView load={loadClusterFilter} {clusters} truncated={!!loader.data?.meta?.clustersTruncated} value={cluster} onchange={(v) => apply({ cluster: v })} />{/if}
    <ListSort value={order} href={(v) => urlWith({ sort: v === 'name' ? '' : v })} testid="svc-sort" />
  </div>

  <ActiveFilterChips {chips} onRemove={removeChip} onClear={clearAll} />

  {#if knowledge.incomplete && (state.kind === 'ready' || state.kind === 'filtered-empty')}
    <KnowledgeBanner {knowledge} noun="list" />
  {/if}

  {#if refreshError}
    <StaleRefreshNotice noun="services list" onRetry={load} />
  {/if}

  {#if state.kind === 'ready' && matched > 0}
    <LazyView load={loadPostureFigure} question="How many services are compliant, and how many can Pacto not tell?" segments={complianceOfMatch} total={matched} meta={list?.meta}
      scope={anyFilter ? `${formatCount(matched)} matching services` : `All ${formatCount(matched)} services`} compact={true}>
      {#snippet aside()}
        <dl class="facts">
          <dt>Services</dt><dd><span data-nofilter>{formatCount(matched)}</span>{anyFilter ? ' matching these filters' : ' in the snapshot'}{#if inferredMatched}, and {formatCount(inferredMatched)} inferred{/if}</dd>
          <!-- Every service with no single canonical owner: unowned, disputed or owned by
               contacts alone, the population ownership=unidentified lists. -->
          <dt>No identified owner</dt><dd>{#if unidentified}<a href={urlWith({ ownership: 'unidentified' })}>{formatCount(unidentified)}</a>{:else}<span data-nofilter>0</span>{/if}</dd>
          <dt>Evidence</dt><dd><span class="badge wrap" class:badge-neutral={evidence.partial}>{evidence.text}</span></dd>
          {#if list?.meta?.asOf}<dt>As of</dt><dd>{formatDate(list.meta.asOf)}</dd>{/if}
        </dl>
      {/snippet}
    </LazyView>
    <section class="sv-inventory" aria-labelledby="sv-inv-h">
      <div class="sv-inv-head">
        <h2 id="sv-inv-h" class="t-section-title">{anyFilter ? 'What these filters select' : 'The whole service inventory'}</h2>
        <a class="sv-viewall" href={fleetTeamsUrl()}>Browse teams</a>
      </div>
      <div class="sv-inv-grid">
        <DistributionBar
          title="Declared ownership"
          description="Ownership is authored on each contract revision, so a service is cleanly owned only when its revisions agree."
          {scopeNote}
          segments={ownershipOfMatch}
          total={matched}
        />
      </div>
      <!-- The two per-owner rankings are one disclosure away, and the two distributions
           above are not. Both answer questions this page owes the reader, but only the
           distributions answer them about the population as a whole -- the rankings ask
           a follow-up ("who carries it"), and they cost ten touch-sized rows each. Open,
           the four figures pushed the service list to 1180px on a desktop and 2346px on
           a phone: two and a half screens of analysis in front of the list a reader came
           here to search. Nothing is deleted, the count is on the summary, and the state
           is native. -->
      <details class="disclosure sv-inv-more">
        <summary>
          <span class="disclosure-caret" data-motion aria-hidden="true"></span>
          <span>Per-owner breakdown</span>
          <span class="sv-more-count t-meta">{distinctOwners} named {distinctOwners === 1 ? 'owner' : 'owners'}</span>
        </summary>
        <div class="sv-inv-grid">
          <HorizontalBars
            title="Services per owner"
            description="Who carries the most of this selection."
            scopeNote={rankNote}
            items={ranked}
            unit="services"
            unitOne="service"
            emptyLabel="Nothing here has a single declared owner to rank by."
          />
          <HorizontalBars
            title="Operational targets per owner"
            description="How much is actually running behind each of those owners."
            scopeNote="Same owners, in the same order as above (by service count)."
            items={rankedTargets}
            unit="targets"
            unitOne="target"
            emptyLabel="None of these owners has anything running yet."
          />
        </div>
      </details>
    </section>
  {/if}

  {#if pastEnd(list, count)}
    <Pager page={list} href={(o, l) => urlWith({}, o, l)} count={0} noun="services" testid="svc" />
  {:else if state.kind !== 'ready'}
    <ProductEmptyState {state} noun="services" onRetry={load} onClearFilters={anyFilter ? clearAll : null} {skeletonRows} />
  {:else}
    <ul class="sv-list pl-list pl-list--facts" data-testid="service-list">
      {#each list.entities as ref (ref.kind + '::' + ref.key)}
        <!-- A workload no contract describes sits in the same list, muted, with the one
             mark saying so. It has no owner or target, so its image takes those cells. -->
        <li class="sv-item pl-row" class:pl-row--marked={ref.declaration === 'inferred'} class:sv-inferred={ref.declaration === 'inferred'} animate:flip={{ duration: dur(MOTION.row) }}>
          {#if ref.contributedBy}
            <!-- A service only a producer's contribution describes: no workload, so no image. -->
            <EntityLink {ref} showStatus={false} showKind={false}>
              <span class="pl-owner sv-image" title={`Contributed by ${ref.contributedBy}`}><bdi>Contributed by {plainIds(ref.contributedBy)}</bdi></span>
              <span class="pl-num">inferred</span>
            </EntityLink>
            <ProvenanceMark label={`Inferred: contributed by ${ref.contributedBy}`} text={`Inferred: contributed by ${ref.contributedBy}; a producer's record, never a contract, and it never clears a gate.`} />
          {:else if ref.declaration === 'inferred'}
            <EntityLink {ref} showStatus={false} showKind={false}>
              <span class="pl-owner sv-image" title={ref.image || 'No image read'}><bdi>{plainIds(ref.image) || 'No image read'}</bdi>{#if ref.group}<span class="sv-group t-meta" title={ref.group.label}><bdi>{plainIds(ref.group.label)}</bdi></span>{/if}</span>
              <span class="pl-num">inferred</span>
            </EntityLink>
            <ProvenanceMark label={`Inferred service: from its ${ref.secondary || 'workload'}`} text={`Inferred from the ${ref.secondary || 'workload'} ${ref.label} in ${ref.scope || 'an unknown namespace'}: ${ref.declarationUnverified ? 'Pacto could not read the Pacto targets there, so a contract may describe it.' : 'no contract describes it.'}`} />
          {:else}
            <EntityLink {ref} showStatus={true} showKind={false}>
              <span class="pl-owner" title={ref.owner || 'No owner declared'}>{ref.owner || 'No owner declared'}</span>
              <span class="pl-num">{formatCount(ref.targets ?? 0)} {ref.targets === 1 ? 'target' : 'targets'}</span>
            </EntityLink>
          {/if}
        </li>
      {/each}
    </ul>

    <!-- The fold shares Home's header, so the page turn says it here, beside the pager. -->
    <p class="t-meta" role="status" data-testid="svc-paging">{view.paging ? 'Loading another page…' : ''}</p>
    <Pager page={list} href={(o, l) => urlWith({}, o, l)} label="Service pages" noun="services" testid="svc" />
  {/if}
  {/if}
</Fold>

<style>
  .sv-filters { display: flex; gap: var(--sp-3); flex-wrap: wrap; align-items: flex-end; }
  .sv-search { display: flex; gap: var(--sp-2); flex: 1 1 14rem; min-width: 0; }
  /* The suggestion popup is absolutely positioned inside its field, so a field that
     clips or stacks below its neighbour would hide it. */
  .sv-search, .sv-field { position: relative; }
  /* Fields share the row instead of each claiming 180px: at that floor, plus the
     Ownership select sized to its longest option, Order wrapped onto a row of its own. */
  .sv-field { display: flex; flex-direction: column; gap: var(--sp-1); flex: 1 1 8rem; min-width: 8rem; font-size: var(--text-xs); color: var(--c-text-3); }
  /* Text inputs use the shared .input from styles/components.css so the two
     comboboxes -- whose inputs live in a child component and are out of reach of this
     scoped block -- and the plain Domain field are one control, not two look-alikes. */
  /* The Search control is the shared .btn from styles/components.css. Each list view
     used to carry its own byte-identical copy, which is how one product ends up with
     four Search buttons in three flavours. */
  .sv-inventory { display: flex; flex-direction: column; gap: var(--sp-3); padding-top: var(--sp-3); border-top: 1px solid var(--c-border); }
  .sv-inv-head { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-3); flex-wrap: wrap; }
  .sv-inv-head h2 { margin: 0; }
  .sv-viewall { color: var(--c-accent); text-decoration: none; font-size: var(--text-sm); }
  .sv-viewall:hover { text-decoration: underline; }
  /* Same track rule as PostureBars: two charts side by side where there is room, one on
     a phone. Charts across the product line up instead of each picking a breakpoint. */
  /* TWO columns where there is room, never three. The figures come in pairs -- the two
     distributions, then the two per-owner rankings -- and at three columns the pairs
     split across rows: a ten-row chart set the height of a row holding two four-row
     bars, and the block opened with a screenful of empty space beside them. A grid per
     pair puts each on its own row, where both members are the same height. */
  .sv-inv-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: var(--sp-4); align-items: start; }
  .sv-more-count { color: var(--c-text-3); }
  .sv-inv-more[open] > .sv-inv-grid { margin-top: var(--sp-3); }
  /* An inferred row is muted through the AA-safe text token, never a fade (axe fails faded text). */
  .sv-inferred :global(.ei-label), .sv-inferred :global(.ei-context), .sv-inferred .pl-owner { color: var(--c-text-3); }
  .sv-image { font-family: var(--font-mono); }
  /* The group line sits under the image in the same cell, muted and cut with an ellipsis. */
  .sv-group { display: block; font-family: var(--font-sans); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sv-inferred > :global(.prov-mark) { margin-right: var(--sp-3); }
  /* The list, the row and the pager are the shared .pl-* rules in styles/components.css.
     The .sv-* names stay on the markup because the tests address rows by them. */
</style>
