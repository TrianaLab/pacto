<script>
  import { keepEqual } from '../lib/keepEqual.ts';
  import { onDestroy, tick } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryChangeUrl, deliveryHistoryUrl, deliveryInboxUrl, deliveryEnvironmentsUrl, deliveryAutonomyUrl, deliveryStageUrl } from '../lib/router.ts';
  import { deliveryServiceUrl } from '../lib/deliveryLinks.svelte.ts';
  import { session, me, teamGroups } from '../lib/session.svelte.ts';
  import { typeLabel, TRUST_TYPE, RAMP_TYPE, shortDigest, shortDigests, andList, exceptList, exceptParam, offerRequest, ladderCommand, pausedTip } from '../lib/delivery.ts';
  import PageHeader from '../components/PageHeader.svelte';
  import DeliveryNav from '../components/DeliveryNav.svelte';
  import DeliveryProblem from '../components/DeliveryProblem.svelte';
  import ListingNote from '../components/ListingNote.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import DeliveryLead from '../components/DeliveryLead.svelte';
  import Pager from '../components/Pager.svelte';
  import ListFilter from '../components/ListFilter.svelte';
  import CappedList from '../components/CappedList.svelte';
  import MetroMap from '../components/figure/MetroMap.svelte';
  import DeliveryServiceFilter from '../components/DeliveryServiceFilter.svelte';
  import ProposePanel from '../components/ProposePanel.svelte';
  import ConfirmAction from '../components/ConfirmAction.svelte';
  import StageOffers from '../components/StageOffers.svelte';
  import ShowingChip from '../components/ShowingChip.svelte';
  import Copyable from '../components/Copyable.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import { deliveryMap } from '../lib/deliveryMap.ts';
  import { showingOf, showingKeys, showingQuery, teamNames, heldFor } from '../lib/scope.svelte.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import ProblemGlyph from '../components/ProblemGlyph.svelte';
  import { drillId } from '../lib/drill.ts';
  import { hashHref } from '../lib/hashQuery.svelte.ts';
  import { urlInt, limitParam } from '../lib/paging.ts';
  import { openedAs } from '../lib/live.svelte.ts';
  import { clusterPrefix, clusterTitle } from '../lib/clusters.ts';
  import { formatCount, countOf } from '../lib/format.ts';

  // Delivery now (#600 P29, amendments 26h and 2026-11-25d): where every change is, live,
  // then what needs me. The live part leads: one metro map of the environments (the
  // shared MetroMap), with the held changes waiting at the segment into each. A station
  // zooms in place (`focus=env:<name>`, kept in the URL so Back, the "Map" button, Esc,
  // a click outside and a pinch all zoom out) to its Stages and what may be done there.
  // Below it, "Needs you": held changes whose question names one of my teams, each
  // decided inline through ConfirmAction (ten seconds to undo) or on its page; then
  // frozen Stages and changes that could not finish; then what just happened. Each list
  // is paged on the server, and its place is in the URL. `service` and `domain` narrow
  // it to one exact service, from a service page's link; `showing` is the page's one
  // filter (amendment 26g).
  let { held: heldAt = '', frozen: frozenAt = '', errored: erroredAt = '', limit = '', q = '', show = '', environment = '', except = '', service = '', domain = '', focus = '', showing = undefined, refreshTick = 0 } = $props();
  // The zoomed station, from the URL; zoomed, the lists below narrow to it.
  const focusEnv = $derived(focus.startsWith('env:') ? focus.slice(4) : '');
  const envQ = $derived(focusEnv || environment);
  // Every link the page builds keeps the service it is narrowed to.
  const keep = $derived({ service: service || undefined, domain: (service && domain) || undefined });
  // Environments a link left out of the lists (every environment but these).
  const exceptEnvs = $derived(exceptList(except));

  const query = $derived({ held: urlInt(heldAt), frozen: urlInt(frozenAt), errored: urlInt(erroredAt), limit: urlInt(limit), q, show, environment: envQ, except: exceptEnvs, service, domain: keep.domain });
  // One section shown whole, with its pager: the frozen Stages or the changes
  // that could not finish. Otherwise each is a short preview, so a page has
  // one pager at most. A link into a later page of one of them shows it.
  const whole = $derived(['frozen', 'errored'].includes(show) ? show : query.frozen ? 'frozen' : query.errored ? 'errored' : '');
  const PREVIEW = 5;
  const loader = createProductLoader(() => api.deliveryInbox({
    held: query.held || undefined, frozen: query.frozen || undefined, errored: query.errored || undefined,
    limit: query.limit || undefined, q: q || undefined, environment: envQ || undefined, except: exceptEnvs.length ? exceptEnvs : undefined,
    service: service || undefined, domain: keep.domain,
  }));
  const question = $derived(JSON.stringify(query));
  // The same question without its page: turning a page keeps the rows on screen.
  const listQuestion = $derived(`${q}@@${envQ}@@${except}@@${keep.domain}/${service}`);
  $effect(() => { loader.sync(`${question}@@${refreshTick}`, question, listQuestion); });
  // The map's stations: every environment the Stages name, with their counts, over every
  // page and before any filter, so the map never moves while the lists below are narrowed.
  const envLoader = createProductLoader(() => api.deliveryEnvironments({ limit: 1, service: service || undefined, domain: keep.domain }));
  $effect(() => { envLoader.sync(`${service}/${keep.domain}@@${refreshTick}`); });
  // Zoomed: the Stages of that environment, each with what may be done there.
  const zoomLoader = createProductLoader(() => (focusEnv ? api.deliveryEnvironments({ environment: focusEnv, limit: 24, service: service || undefined, domain: keep.domain }) : Promise.resolve(null)));
  $effect(() => { zoomLoader.sync(`${focusEnv}/${service}/${keep.domain}@@${refreshTick}`); });
  // Paused Stages (511-S7): the promoter is down or degraded there, so what they show may
  // be stale. A short preview over every page; the Stages board lists them all.
  const pausedLoader = createProductLoader(() => api.deliveryEnvironments({ state: 'paused', limit: PREVIEW, service: service || undefined, domain: keep.domain }));
  $effect(() => { pausedLoader.sync(`${service}/${keep.domain}@@${refreshTick}`); });
  onDestroy(() => { loader.destroy(); envLoader.destroy(); zoomLoader.destroy(); pausedLoader.destroy(); });

  const answer = $derived(loader.answer(question, listQuestion));
  const inbox = $derived(answer.data);
  // The Showing filter (amendment 26g): your teams is the inbox as the server answers it,
  // for the person looking; another team keeps the held changes that team may answer.
  // ponytail: on the page only, since no delivery read takes a team yet.
  const shown = $derived(showingOf(showing));
  const teamFilter = $derived(shown === 'all' || shown === 'mine' ? null : teamNames(showingKeys(shown)));
  const held = $derived(teamFilter ? heldFor(inbox?.held ?? [], teamFilter) : inbox?.held ?? []);
  const frozen = $derived(inbox?.frozen ?? []);
  const pausedData = $derived(pausedLoader.data);
  const paused = $derived((pausedData?.environments ?? []).filter((r) => r.paused));
  const pausedTotal = $derived(Math.max(pausedData?.counts?.paused ?? 0, paused.length));
  const pausedPre = (r) => clusterPrefix(r.cluster, pausedData?.clusters);
  const errored = $derived(inbox?.errored ?? []);
  const total = (p, list) => p?.total ?? list.length;
  // A question one team owns waits on that team; one several teams own, any of them may answer.
  // The server pages them together, so on a page they are split for reading only.
  const mine = $derived(held.filter((it) => (it.owners?.length ?? 0) <= 1));
  const shared = $derived(held.filter((it) => (it.owners?.length ?? 0) > 1));
  // The other teams a shared question names: the reader's own groups are left out.
  const myGroups = $derived(teamGroups(me().groups));
  const sharedWith = $derived.by(() => {
    const all = [...new Set(shared.flatMap((it) => it.owners ?? []))];
    const others = all.filter((t) => !myGroups.includes(t));
    return others.length ? others : all;
  });
  const sharedTitle = $derived(sharedWith.length ? `Shared with ${andList(sharedWith, 3)}` : 'Shared with other teams');
  // Every count below is over every page: the server sends the totals.
  const heldTotal = $derived(teamFilter ? held.length : total(inbox?.heldPage, held));
  const frozenTotal = $derived(total(inbox?.frozenPage, frozen));
  const erroredTotal = $derived(total(inbox?.erroredPage, errored));
  const sharedTotal = $derived(inbox?.heldShared ?? shared.length);
  const morePages = $derived(!!inbox?.heldPage && inbox.heldPage.total > held.length);
  // Whose work this is: the reader's teams, or the reader when they name none.
  // The apiserver's own groups (system:authenticated) name nobody's team.
  const myTeams = $derived(myGroups.filter((g) => !g.startsWith('system:')));
  const whose = $derived(myTeams.length ? andList(myTeams, 3) : 'you');
  // The one-line answer: what waits for a decision, who else may answer, then what is frozen or failed.
  // The installation ladder proposal is a decision too, for a person who may confirm it.
  const ladderWaits = $derived(!!inbox?.ladder?.canConfirm);
  // A change decided here leaves the count at once; the next read confirms it.
  const decidedHere = $derived(held.filter((it) => decided[keyOfHeld(it)]).length);
  const waiting = $derived(heldTotal - decidedHere + (ladderWaits ? 1 : 0));
  const lead = $derived.by(() => {
    if (!inbox) return null;
    const bad = [erroredTotal && `${formatCount(erroredTotal)} failed`, frozenTotal && `${formatCount(frozenTotal)} frozen`].filter(Boolean);
    const trouble = bad.length ? `${capital(andList(bad))}.` : '';
    if (!heldTotal && ladderWaits) return { head: 'The installation ladder proposal waits for you to confirm it.', rest: trouble };
    if (!heldTotal) return bad.length ? { head: `${capital(andList(bad))}.`, rest: 'Nothing waits for a decision.' } : null;
    const others = !sharedTotal ? '' : sharedTotal === heldTotal
      ? `Other teams may also answer ${heldTotal === 1 ? 'it' : 'each of them'}.`
      : `Other teams may also answer ${formatCount(sharedTotal)} of them.`;
    return { head: `${countOf(heldTotal, 'change')} ${heldTotal === 1 ? 'waits' : 'wait'} for ${whose} to decide.`, rest: [others, trouble].filter(Boolean).join(' ') };
  });
  // A title repeated from the line above is cut to what differs: the rest is
  // still read out, hidden on screen.
  const repeats = (list, i, key) => i > 0 && key(list[i - 1]) === key(list[i]);
  // An answer read from several clusters names each row's cluster before it; the full
  // name and uid are in the title.
  const pre = (it) => clusterPrefix(it.cluster, inbox?.clusters);
  const where = (it) => clusterTitle(it.cluster, inbox?.clusters) || undefined;
  const idOf = (it) => `${it.cluster ?? ''}/${it.namespace}/${it.name}`;
  const changeOn = (it) => `${pre(it)}${typeLabel(it.type)} on ${it.namespace}/${it.stage}`;
  const moveOf = (it) => (it.fromVersion && it.toVersion ? `${it.fromVersion} to ${it.toVersion}` : it.toVersion || shortDigest(it.to));
  // One line per held change: what breaks and for whom. Without named services, the
  // first sentence of the server's question says why a person is needed.
  const breaksWord = (it) => it.decision === 'accept-unknown' ? 'Unknown for' : 'Breaks';
  const firstSentence = (q) => shortDigests(q ?? '').split(/(?<=[.?])\s/)[0];
  const capital = (t) => t.charAt(0).toUpperCase() + t.slice(1);
  const frozenRows = $derived(whole === 'frozen' ? frozen : frozen.slice(0, PREVIEW));
  const erroredRows = $derived(whole === 'errored' ? errored : errored.slice(0, PREVIEW));
  const nothing = $derived(!!inbox && heldTotal + total(inbox.frozenPage, frozen) + total(inbox.erroredPage, errored) === 0);
  // A link to another page of one section keeps the others where they are.
  const hrefFor = (section) => (off, lim) => deliveryInboxUrl({
    ...query, environment: environment || undefined, focus: focus || undefined, showing, except: except || undefined, [section]: off, limit: limitParam(lim, limit, inbox?.[`${section}Page`]?.limit ?? lim),
  });

  // A frozen Stage's unfreeze offer, planned under its row; the plan proposes with
  // the caller's own identity and admission decides.
  let acting = $state(null);
  let opener = null;
  const keyOf = (r) => `${r.cluster ?? ''}/${r.namespace}/${r.stage}`;
  // A pinned service's signer that changed is asked as a change, never as a
  // first signer: the question names the identity it replaces.
  const pinnedBefore = (it) => (it.question ?? '').match(/: signer changed from (\S+) to /)?.[1] ?? '';
  function act(e, r, o) { opener = e.currentTarget; acting = { key: keyOf(r), ...offerRequest(r, o) }; }
  function close() { acting = null; opener?.focus(); }
  // Deciding inline (#600 Decision 14): the server's own answer says whether this person
  // may approve (the operation read's actions); then ConfirmAction holds the request ten
  // seconds with Undo and ends on the signed receipt. A change that needs a note (it
  // breaks someone) or that the server offers no approve on opens its page instead.
  const keyOfHeld = (it) => `${it.namespace}/${it.name}`;
  let decided = $state({});
  let deciding = $state(null);
  // A service-wide raise moves no version: it lifts several Stages to automatic, and its
  // inline approve says that (the approved mockup's ramp item), never a version move.
  const inline = (it) => it.type !== TRUST_TYPE && it.decision === 'approve' && !(it.consumers?.length);
  const raised = (it) => countOf((it.stages?.length ?? 0) + (it.hiddenStages ?? 0), 'Stage');
  const raiseOf = (it) => `raise ${it.service || `${it.namespace}/${it.stage}`} to automatic promotion on ${raised(it)}`;
  const approveWords = (it) => (it.type === RAMP_TYPE ? `Approve: ${raiseOf(it)}` : `Approve: ${moveOf(it)} goes to ${it.namespace}/${it.stage}`);
  const approvePlan = (it) => (it.type === RAMP_TYPE
    ? [firstSentence(it.question), `${raised(it)} stop asking a person; production keeps asking.`, 'Lower it again from Autonomy whenever you want.']
    : [firstSentence(it.question) || `${changeOn(it)} waits for a person.`, `${moveOf(it)} goes to ${it.namespace}/${it.stage} now.`, 'You can undo it later with a rollback.']).filter(Boolean);
  const approveImpact = (it) => (it.type === RAMP_TYPE
    ? 'Future promotions into these Stages run without a person once they verify. No version moves now.'
    : 'No declared consumer breaks: the plan names none.');
  async function approveHere(it) {
    const op = await api.deliveryOperation(it.namespace, it.name).catch(() => null);
    if (!op?.actions?.includes('approve')) { location.hash = deliveryChangeUrl(it.namespace, it.name); return; }
    deciding = { it, owners: op.operation?.status?.plan?.floor?.owners ?? it.owners ?? [] };
  }
  async function sendApprove() {
    const { it } = deciding;
    const out = await api.deliveryDecide(it.namespace, it.name, 'approve', '');
    decided = { ...decided, [keyOfHeld(it)]: out.approval };
    return { identity: me().user || 'you', record: out.approval, recordHref: deliveryChangeUrl(it.namespace, it.name) };
  }
  function closeDecide() { deciding = null; loader.refresh(); }

  // The map: stations, lines and the held changes waiting on the segment into each.
  const map = $derived(deliveryMap(envLoader.data, inbox));
  const stationOf = (id) => map.stations.find((x) => x.id === id);
  const focusHref = (env) => deliveryInboxUrl({ ...keep, q: q || undefined, focus: env ? `env:${env}` : undefined, showing });
  const mapHref = $derived(focusHref(''));
  const markers = $derived(map.markers.map((m) => ({ ...m, text: `⧗ ${formatCount(m.n)}`, label: `${countOf(m.n, 'change')} ${m.n === 1 ? 'waits' : 'wait'} to enter ${m.env}: open ${m.env}`, href: focusHref(m.env) })));
  // Zoom out: the Map button and Back are links; Esc, a click outside the zoomed panel and a
  // pinch (a trackpad pinch is a wheel event with ctrlKey) go to the same URL.
  let zoomHeading = $state(null);
  $effect(() => { if (focusEnv && zoomHeading) tick().then(() => zoomHeading?.focus()); });
  function zoomOut() { location.hash = mapHref; }
  function onKey(e) {
    if (!focusEnv || e.key !== 'Escape' || e.defaultPrevented || document.querySelector('dialog[open]')) return;
    const t = e.target;
    if (t instanceof HTMLElement && /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)) return;
    e.preventDefault();
    zoomOut();
  }
  function onOutside(e) { if (e.target === e.currentTarget) zoomOut(); }
  function onPinch(e) { if (e.ctrlKey && e.deltaY > 0) { e.preventDefault(); zoomOut(); } }
  const zoomRows = $derived(zoomLoader.data?.environments ?? []);
  const zoomTotal = $derived(zoomLoader.data?.page?.total ?? zoomRows.length);

  // What just happened (Peak-end): the newest promotions the feed holds, scoped like the page.
  let recent = $state.raw(null);
  $effect(() => {
    void refreshTick;
    api.fleetFeed({ type: 'promotion', pageSize: 3, ...showingQuery(shown) })
      .then((r) => { recent = keepEqual(recent, r.events ?? []); }).catch(() => { recent = []; });
  });

  // A held change whose data moves while the inbox is open (a promotion advancing, a
  // new consumer) says so on its card instead of changing silently (#600 Decision 12).
  const changed = openedAs();
  const movedSinceOpen = (it) => changed(`${it.namespace}/${it.name}`, JSON.stringify(it));
</script>

{#snippet row(it, again)}
  <li class="pl-row dl-row">
    <!-- A held promotion explains itself in the problem drill: Stage, change, diff and what waits. -->
    {#if it.type !== TRUST_TYPE}<ProblemGlyph state="warn" subject={changeOn(it)} reason={firstSentence(it.question) || 'held for a decision'}
      href={hashHref({ drill: drillId({ code: 'held', entity: { kind: 'operation', key: `${it.namespace}/${it.name}` }, service: it.service ?? '' }), dp: null })} />{/if}
    <div class="dl-main">
      <!-- An operation of another cluster only reads here: its title is text, never a link to this cluster's change page. -->
      <svelte:element this={it.readOnly ? 'span' : 'a'} class="dl-title" class:dl-again={again && it.to && it.type !== TRUST_TYPE} href={it.readOnly ? undefined : deliveryChangeUrl(it.namespace, it.name)} title={where(it)}>
        {#if it.type === TRUST_TYPE && it.publisher}{@const was = pinnedBefore(it)}{pre(it)}{it.service || `${it.namespace}/${it.stage}`}: {#if was}signer changed from <bdi title={was}>{was}</bdi> to{:else}new signer{/if} <bdi title={it.publisher.subject}>{it.publisher.subject}</bdi>{#if it.publisher.repository}{' '}(repository <bdi title={it.publisher.repository}>{it.publisher.repository}</bdi>, attested){/if}
        {:else if it.type === RAMP_TYPE && it.question}{pre(it)}{firstSentence(it.question)}
        {:else if again && it.to}<span class="visually-hidden">{`${changeOn(it)}: `}</span>{moveOf(it)}{:else}{it.to ? `${changeOn(it)}: ${moveOf(it)}` : changeOn(it)}{/if}
      </svelte:element>
      <p class="dl-facts t-body-2">
        {#if it.consumers?.length}
          <span class="dl-affects">{breaksWord(it)} <CappedList items={it.consumers} max={3} inline={true} label="Affected services">{#snippet item(c)}<a href={deliveryServiceUrl(c)}>{c}</a>{/snippet}</CappedList></span>
        {:else if it.question && it.type !== TRUST_TYPE && it.type !== RAMP_TYPE}
          <span class="dl-question">{firstSentence(it.question)}</span>
        {/if}
        {#if movedSinceOpen(it)}<span class="dl-moved" data-testid="changed-since-open">Changed since you opened it</span>{/if}
        <span class="dl-who">{#if it.owners?.length}{#if session.caller?.teamNarrowing === false}People who may update this workload may answer; asked of {andList(it.owners, 3)}{:else}People of {andList(it.owners, 3)} who may update this workload may answer{/if}{:else if session.caller?.requireOwnerTeam}Nobody may answer: no team is declared, so only break-glass can override{:else}People who may update this workload may answer{/if}</span>
      </p>
      {#if it.stages?.length || it.hiddenStages}
        <!-- A service-wide raise lifts several Stages at once: their names stay collapsed. -->
        <details class="disclosure dl-stages" data-testid="ramp-stages">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{countOf((it.stages?.length ?? 0) + (it.hiddenStages ?? 0), 'Stage')} raised together</summary>
          {#if it.stages?.length}<ul class="dl-stage-list">{#each it.stages as s (s)}<li><bdi>{s}</bdi></li>{/each}</ul>{/if}
          {#if it.hiddenStages}<p class="t-meta">and {countOf(it.hiddenStages, 'Stage')} you cannot see</p>{/if}
        </details>
      {/if}
    </div>
    {#if it.readOnly}
      <!-- Where Decide would be: the command that decides it in its own cluster. -->
      <span class="dl-next t-meta" data-testid="inbox-next">Decide there: <code>{it.next}</code></span>
    {:else if decided[keyOfHeld(it)]}
      <span class="dl-done" role="status" data-testid="inbox-decided">Approved by you · signed <bdi>{decided[keyOfHeld(it)]}</bdi></span>
    {:else if inline(it)}
      <Button variant="primary" size="sm" class="dl-decide" data-testid="inbox-approve" onclick={() => approveHere(it)}
        aria-label={approveWords(it)} title={approveWords(it)}>Approve</Button>
    {:else}
      <Button variant="primary" size="sm" class="dl-decide" href={deliveryChangeUrl(it.namespace, it.name)} aria-label={it.type === TRUST_TYPE ? `Confirm identity: ${it.publisher?.subject ?? `${it.namespace}/${it.stage}`}` : `Decide: ${typeLabel(it.type)} on ${it.namespace}/${it.stage}`}>{it.type === TRUST_TYPE ? 'Confirm identity' : 'Decide'}</Button>
    {/if}
  </li>
{/snippet}

{#snippet ladderRow()}
  <!-- The installation ladder proposal is a decision too: the dashboard never signs,
       so Confirm hands the person the exact command (511-S5). -->
  <div class="pl-row dl-row" data-testid="inbox-ladder">
    <span class="g g-wait" aria-hidden="true">⧗</span>
    <div class="dl-main">
      <span class="dl-title">Confirm {andList(inbox.ladder.proposal.map((r) => r.name), 3)} as {inbox.ladder.proposal.length === 1 ? 'an environment' : 'environments'}</span>
      <p class="dl-facts t-body-2"><span data-testid="ladder-proposed">Proposed from {andList(inbox.ladder.proposal.map((r) => r.source), 3)}. An inferred environment feeds no other, so confirming it never changes what reaches the chain the chart declares.</span></p>
      {#if inbox.ladder.unread}<p class="dl-facts t-body-2" data-testid="ladder-unread">Pacto read the ladder records in part ({inbox.ladder.unread}), so nobody can confirm until it reads them.</p>{:else if inbox.ladder.canConfirm}<Copyable value={ladderCommand(inbox.ladder)} label="command" />{/if}
    </div>
  </div>
{/snippet}

{#snippet stationBox(id)}
  {@const st = stationOf(id)}
  {@const c = st.count}
  <div class="dl-st" class:dl-inf={st.inferred} data-testid="delivery-station" title={st.source || undefined}>
    <a class="dl-st-name" href={focusHref(id)} aria-label={`${id}: zoom in`} title={id}><bdi>{id}</bdi></a>
    <span class="t-meta">{#if st.inferred}proposed · {/if}{c ? countOf(c.stages ?? 0, 'Stage') : 'no Stage you can read'}</span>
    <span class="dl-st-parts">
      {#if st.errored || c?.failed}<span><span class="g g-err" aria-hidden="true">✕</span> {formatCount(Math.max(st.errored, c?.failed ?? 0))} failed</span>{/if}
      {#if st.held}<span><span class="g g-wait" aria-hidden="true">⧗</span> {formatCount(st.held)} waiting</span>{/if}
      {#if st.frozen || c?.frozen}<span><span class="g g-warn" aria-hidden="true">▲</span> {formatCount(Math.max(st.frozen, c?.frozen ?? 0))} frozen</span>{/if}
      {#if c?.unverified}<span><span class="g g-unknown" aria-hidden="true">?</span> {formatCount(c.unverified)} unverified</span>{/if}
      {#if c?.verified}<span><span class="g g-ok" aria-hidden="true">✓</span> {formatCount(c.verified)} verified</span>{/if}
    </span>
  </div>
{/snippet}

{#snippet pausedFold()}
  <details class="disclosure dl-more" data-testid="inbox-paused-section">
    <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2 id="inbox-paused" class="dl-more-title">Paused Stages</h2> <span class="t-meta dl-count">{formatCount(pausedTotal)}</span></summary>
    <p class="t-body-2 dl-note">The promoter is down or degraded here, so what these Stages show may be stale. Nothing is applied until it is back.</p>
    <ul class="pl-list" data-testid="inbox-paused">
      {#each paused as row (keyOf(row))}
        <li class="pl-row dl-line">
          <a class="dl-title" href={row.cluster ? deliveryHistoryUrl({ namespace: row.namespace, stage: row.stage, cluster: row.cluster }) : deliveryStageUrl(row.namespace, row.stage)}
            title={clusterTitle(row.cluster, pausedData?.clusters) || `${row.namespace}/${row.stage}`}>{`${pausedPre(row)}${row.service} in ${row.environment} paused`}</a>
          <span class="t-body-2 dl-why" data-testid="paused-why">{pausedTip(row.paused)}</span>
        </li>
      {/each}
    </ul>
    {#if pausedTotal > paused.length}
      <Button size="sm" class="dl-all" href={deliveryEnvironmentsUrl({ state: 'paused', ...keep })} data-testid="inbox-paused-all">Show all {formatCount(pausedTotal)} paused Stages</Button>
    {/if}
  </details>
{/snippet}

<svelte:window onkeydown={onKey} />

<div class="product-page">
  <PageHeader
    title="Delivery"
    subtitle="Where every change is, live."
    count={inbox ? `${formatCount(waiting)} waiting for a decision` : ''}
    asOf={inbox?.asOf}
    revalidating={!!inbox && loader.loading}
    paging={answer.paging}
  />
  <div class="dl-bar"><ShowingChip {showing} /></div>
  <DeliveryNav current="delivery-inbox" />
  <DeliveryServiceFilter {service} {domain} clear={deliveryInboxUrl({ q, environment, except: except || undefined, show: show || undefined, showing })} />

  {#if !inbox && loader.loading}
    <EmptyState loading={true} rows={3} />
  {:else if !inbox && loader.error}
    <DeliveryProblem error={loader.error} onRetry={() => loader.refresh()} />
  {:else if inbox}
    <ListingNote listing={inbox} error={loader.error} onRetry={() => loader.refresh()} />

    {#if lead}<DeliveryLead head={lead.head} rest={lead.rest} testid="inbox-answer" />{/if}
    <!-- The live part, first on the screen: the map, or the zoomed station. -->
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
    <section class="dl-live" data-live="delivery-map" aria-labelledby="dl-map-h" onclick={onOutside} onwheel={focusEnv ? onPinch : undefined}>
      {#if focusEnv}
        {@const st = stationOf(focusEnv)}
        <div class="dl-zoom" data-testid="delivery-zoom">
          <p class="dl-crumb"><Button size="sm" href={mapHref} data-testid="zoom-out">← Map</Button><span class="t-meta">All environments › <bdi>{focusEnv}</bdi></span></p>
          <h2 id="dl-map-h" class="t-section-title" tabindex="-1" bind:this={zoomHeading}><bdi>{focusEnv}</bdi></h2>
          {#if st}
            {#if st.source}<p class="t-meta dl-src">{st.inferred ? 'Proposed by Pacto' : 'Where it comes from'}: <bdi>{st.source}</bdi></p>{/if}
            {#if st.ups.length}<p class="t-meta dl-src">Promotes from {andList(st.ups, 3)}</p>{/if}
          {/if}
          {#if zoomLoader.loading && !zoomLoader.data}
            <EmptyState loading={true} rows={2} />
          {:else if zoomLoader.error && !zoomLoader.data}
            <DeliveryProblem error={zoomLoader.error} onRetry={() => zoomLoader.refresh()} />
          {:else if zoomRows.length}
            <!-- A failed refresh keeps the zoomed Stages in place and says so (#600 P36d). -->
            {#if zoomLoader.error}<p class="t-meta" role="alert" data-testid="zoom-stale">The last refresh failed, so these Stages may be out of date.</p>{/if}
            <h3 class="t-subsection-title">Stages here <span class="t-meta">{formatCount(zoomTotal)}</span></h3>
            <ul class="pl-list dl-zrows" data-testid="zoom-stages">
              {#each zoomRows as r (`${r.namespace}/${r.stage}`)}
                <li class="pl-row dl-zrow">
                  <a class="dl-title" href={deliveryServiceUrl(r.service)}><bdi>{r.service || `${r.namespace}/${r.stage}`}</bdi></a>
                  <span class="t-body-2 dl-why">{r.version || shortDigest(r.pointer) || 'runs nothing yet'}{#if r.frozen} · frozen{/if}{#if r.failed} · failed here{/if}{#if r.held} · {countOf(r.held, 'change')} waiting{/if}</span>
                  <StageOffers rows={[r]} service={r.service} />
                </li>
              {/each}
            </ul>
            <p class="t-body-2"><a href={deliveryEnvironmentsUrl({ environment: focusEnv, ...keep })} data-testid="zoom-all-stages">{zoomTotal > zoomRows.length ? `All ${formatCount(zoomTotal)} Stages in` : 'Each service along its path in'} <bdi>{focusEnv}</bdi></a></p>
          {:else}
            <p class="t-body-2">No Stage you can read delivers to <bdi>{focusEnv}</bdi>.</p>
          {/if}
        </div>
      {:else if map.stations.length}
        <h2 id="dl-map-h" class="t-section-title">Environments in promotion order</h2>
        <p class="lm-key t-meta" aria-label="Key"><span><span class="g g-wait" aria-hidden="true">⧗</span> waits for a person</span><span><span class="g g-warn" aria-hidden="true">▲</span> frozen</span><span><span class="g g-err" aria-hidden="true">✕</span> failed</span><span><span class="g g-unknown" aria-hidden="true">?</span> unverified</span><span>dashed: proposed by Pacto</span></p>
        <MetroMap stations={map.stations} lines={map.lines} {markers} label="Environments in promotion order" station={stationBox} />
        <!-- Stages and autonomy live on this map (amendment 2026-11-25d): their pages open from here. -->
        <p class="t-body-2 dl-links" data-testid="delivery-map-links"><a href={deliveryEnvironmentsUrl(keep)}>Each service along its path</a><a href={deliveryAutonomyUrl(keep)}>How much runs on its own</a></p>
        {#if envLoader.data?.completeness === 'partial' || inbox.completeness === 'partial'}<p class="t-meta">Some Stages could not be read, so an environment may be missing; a missing one is unknown.</p>{/if}
      {:else}
        <h2 id="dl-map-h" class="visually-hidden">Environments</h2>
        <p class="t-body-2 dl-calm">No Stage you can read delivers anywhere yet.</p>
      {/if}
    </section>
    <ListFilter value={q} href={(v) => deliveryInboxUrl({ q: v, focus: focus || undefined, showing, ...keep })} label="Filter by namespace, environment, service or change"
      placeholder="Namespace, environment, service or change" testid="inbox-filter" />
    {#if envQ}
      <p class="t-body-2 dl-env" data-testid="inbox-environment">Waiting to enter <bdi>{envQ}</bdi>.
        <a href={deliveryInboxUrl({ q, show: show || undefined, ...keep })}>Show every environment</a></p>
    {:else if exceptEnvs.length}
      <p class="t-body-2 dl-env" data-testid="inbox-environment">Waiting to enter every environment but {andList(exceptEnvs.map((e) => e || 'Stages you cannot read'), 3)}.
        <a href={deliveryInboxUrl({ q, show: show || undefined, ...keep })}>Show every environment</a></p>
    {/if}
    {#if nothing}
      <div class="state-box" data-testid="inbox-empty">
        {#if q || envQ || exceptEnvs.length || service || teamFilter}
          <h2>Nothing matches the filter</h2>
          <p>{q ? `Nothing waiting on you matches “${q}”${envQ ? ` in ${envQ}` : ''}.` : envQ ? `Nothing waits on you to enter ${envQ}.` : teamFilter ? 'Nothing waits on the teams this page shows.' : exceptEnvs.length ? 'Nothing waits on you to enter the other environments.' : `Nothing waits on you for ${service}.`}</p>
        {:else}
          <h2>{ladderWaits ? 'Only the installation ladder waits on you' : inbox.completeness === 'partial' ? 'Nothing waits on you that you can see' : 'Nothing waits on you'}</h2>
          <p>No change is held for your teams, and none of your Stages is frozen or stuck.</p>
          {#if inbox.ladder?.proposal?.length && (ladderWaits || inbox.ladder.unread)}{@render ladderRow()}{/if}
        {/if}
      </div>
    {:else}
      {#if whole}
        <p class="t-body-2"><a href={deliveryInboxUrl({ q, environment: environment || undefined, focus: focus || undefined, showing, except: except || undefined, ...keep })} data-testid="inbox-back">Back to the inbox</a></p>
      {:else}
      <section aria-labelledby="inbox-held">
        <h2 id="inbox-held" class="t-section-title">Needs you</h2>
        {#if inbox.ladder?.proposal?.length && (ladderWaits || inbox.ladder.unread)}{@render ladderRow()}{/if}
        {#if held.length === 0}
          <p class="t-body-2 dl-none">No change is held for your teams.</p>
        {:else}
          {#if mine.length}
            <ul class="pl-list" data-testid="inbox-held">
              {#each mine as it, i (idOf(it))}{@render row(it, repeats(mine, i, changeOn))}{/each}
            </ul>
          {/if}
          {#if shared.length}
            <!-- Questions several teams own, in the open like the rest: the pager
                 turns them with the others. Each row says who else may answer. -->
            {#if mine.length}<h3 class="dl-sub" data-testid="inbox-shared">{sharedTitle} <span class="t-meta">any of them may answer</span></h3>{/if}
            <ul class="pl-list" data-testid="inbox-held-shared">
              {#each shared as it, i (idOf(it))}{@render row(it, repeats(shared, i, changeOn))}{/each}
            </ul>
          {/if}
          <!-- Only when there is more than one page: the answer line already says how many. -->
          {#if morePages || (inbox.heldPage?.offset ?? 0) > 0}<Pager page={inbox.heldPage} href={hrefFor('held')} label="Pages of held changes" noun="held changes" testid="inbox-held-pager" />{/if}
        {/if}
      </section>
      {/if}

      {#if !frozen.length && !errored.length && !paused.length}
        <p class="t-meta dl-calm" data-testid="inbox-calm">Nothing frozen and nothing failed in the services {myTeams.length ? `${whose} ${myTeams.length === 1 ? 'owns' : 'own'}` : 'you own'}{inbox.completeness === 'partial' ? ' that you can see' : ''}.</p>
      {/if}
      <!-- Frozen Stages and changes that could not finish fold behind their count:
           the decisions above are what the reader came for. Each shows a few
           and links to all of them, so the page keeps one pager. -->
      {#if frozen.length && whole !== 'errored'}
        <details class="disclosure dl-more" open={whole === 'frozen'} data-testid="inbox-frozen-section">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2 id="inbox-frozen" class="dl-more-title">Frozen Stages</h2> <span class="t-meta dl-count">{formatCount(frozenTotal)}</span></summary>
          <p class="t-body-2 dl-note">Nothing moves in these until a person unfreezes them.</p>
          <ul class="pl-list" data-testid="inbox-frozen">
            {#each frozenRows as row, i (keyOf(row))}
              {@const again = repeats(frozenRows, i, (r) => pre(r) + r.service)}
              {@const un = row.offers?.find((o) => o.action === 'unfreeze')}
              <li class="pl-row dl-line">
                <a class="dl-title" class:dl-again={again} href={deliveryHistoryUrl({ namespace: row.namespace, stage: row.stage, cluster: row.cluster || undefined })} title={where(row)}>{#if again}<span class="visually-hidden">{`${pre(row)}${row.service} `}</span>{`in ${row.environment}`}{:else}{`${pre(row)}${row.service} in ${row.environment}`}{/if}</a>
                <span class="t-body-2 dl-why">{row.frozenReason ? shortDigests(row.frozenReason) : 'Frozen'}</span>
                {#if un}
                  <!-- Unfreeze only: an unavailable offer says why in words, never only in a tooltip. -->
                  <span class="dl-offer">
                    <Button size="sm" disabled={!un.available} aria-label={`Unfreeze ${row.service} in ${row.environment}`} title={un.reason} onclick={(e) => act(e, row, un)}>Unfreeze</Button>
                    {#if !un.available}<span class="t-meta">Unfreeze: {un.reason}</span>{/if}
                  </span>
                {/if}
                {#if acting?.key === keyOf(row)}
                  <div class="dl-plan">{#key acting}<ProposePanel request={acting.request} onClose={close} />{/key}</div>
                {/if}
              </li>
            {/each}
          </ul>
          {#if whole === 'frozen'}
            <Pager page={inbox.frozenPage} href={hrefFor('frozen')} label="Pages of frozen Stages" noun="frozen Stages" testid="inbox-frozen-pager" />
          {:else if frozenTotal > frozenRows.length}
            <Button size="sm" class="dl-all" href={deliveryInboxUrl({ q, environment: environment || undefined, focus: focus || undefined, showing, except: except || undefined, limit: query.limit || undefined, show: 'frozen', ...keep })} data-testid="inbox-frozen-all">Show all {formatCount(frozenTotal)} frozen Stages</Button>
          {/if}
        </details>
      {/if}

      {#if errored.length && whole !== 'frozen'}
        <details class="disclosure dl-more" open={whole === 'errored'} data-testid="inbox-errored-section">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2 id="inbox-errored" class="dl-more-title">Changes that could not finish</h2> <span class="t-meta dl-count">{formatCount(erroredTotal)}</span></summary>
          <p class="t-body-2 dl-note">Each Stage stays frozen until a person looks at it.</p>
          <ul class="pl-list" data-testid="inbox-errored">
            {#each erroredRows as it, i (idOf(it))}
              {@const again = repeats(erroredRows, i, (r) => pre(r) + r.stage)}
              <li class="pl-row dl-line">
                <svelte:element this={it.readOnly ? 'span' : 'a'} class="dl-title" class:dl-again={again} href={it.readOnly ? undefined : deliveryChangeUrl(it.namespace, it.name)} title={where(it)}>{`${pre(it)}${typeLabel(it.type)} on ${it.namespace}`}{#if again}<span class="visually-hidden">{`/${it.stage}`}</span>{:else}{`/${it.stage}`}{/if}</svelte:element>
                <span class="t-body-2 dl-why">{shortDigests(it.reason) || 'Pacto could not tell how it ended'}</span>
              </li>
            {/each}
          </ul>
          {#if whole === 'errored'}
            <Pager page={inbox.erroredPage} href={hrefFor('errored')} label="Pages of changes that could not finish" noun="changes" testid="inbox-errored-pager" />
          {:else if erroredTotal > erroredRows.length}
            <Button size="sm" class="dl-all" href={deliveryInboxUrl({ q, environment: environment || undefined, focus: focus || undefined, showing, except: except || undefined, limit: query.limit || undefined, show: 'errored', ...keep })} data-testid="inbox-errored-all">Show all {formatCount(erroredTotal)} changes that could not finish</Button>
          {/if}
        </details>
      {/if}
    {/if}
    {#if paused.length && !whole}{@render pausedFold()}{/if}

    <!-- Peak-end: the page ends on what just happened, dated and signed. -->
    <section class="dl-recent" aria-labelledby="dl-recent-h" data-testid="delivery-recent">
      <h2 id="dl-recent-h" class="t-section-title">Just now</h2>
      {#if recent?.length}
        <ol class="dl-rl t-body-2">
          {#each recent as ev, i (i)}<li><time datetime={ev.at}>{formatDateTime(ev.at)}</time> · {ev.text}{#if ev.actor} · <bdi>{ev.actor}</bdi>{/if}</li>{/each}
        </ol>
      {:else if recent}
        <p class="t-meta">No promotion in the last 24 hours that this dashboard has seen.</p>
      {/if}
      <p class="t-body-2"><a href={deliveryHistoryUrl()}>All history</a></p>
    </section>
  {/if}
  {#if deciding}
    <ConfirmAction open kind="approve" send={sendApprove} onClose={closeDecide}
      title={approveWords(deciding.it)}
      plan={approvePlan(deciding.it)}
      impact={approveImpact(deciding.it)}
      why={deciding.owners.length ? `The server lets you answer: the question names ${andList(deciding.owners, 3)}.` : 'The server lets you answer: you may update this workload.'} />
  {/if}
</div>

<style>
  .dl-bar { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; }
  .dl-live { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); min-inline-size: 0; }
  .dl-live h2 { margin: 0; }
  .dl-links { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-4); margin: 0; }
  .lm-key { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); margin: 0; }
  .dl-st { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface-raised); min-inline-size: 0; overflow-wrap: anywhere; }
  .dl-st.dl-inf { border-style: dashed; color: var(--c-text-3); }
  /* One line: a long environment name ends in an ellipsis, whole in its title. */
  .dl-st-name { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: var(--weight-semibold); color: var(--c-accent); min-block-size: 24px; }
  .dl-st-parts { display: flex; flex-wrap: wrap; gap: 0 var(--sp-2); font-size: var(--text-sm); color: var(--c-text-2); }
  .g-ok { color: var(--c-ok); } .g-warn { color: var(--c-warn); } .g-err { color: var(--c-err); } .g-wait { color: var(--c-accent); } .g-unknown { color: var(--c-text-3); }
  .dl-zoom { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .dl-crumb { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); margin: 0; }
  .dl-zoom h2:focus { outline: none; }
  .dl-src { margin: 0; overflow-wrap: anywhere; }
  .dl-zrow { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-3); padding: var(--sp-1) var(--sp-3); overflow-wrap: anywhere; }
  .dl-recent { display: flex; flex-direction: column; gap: var(--sp-1); }
  .dl-recent h2, .dl-recent p { margin: 0; }
  .dl-rl { margin: 0; padding-inline-start: var(--sp-5); overflow-wrap: anywhere; }
  .dl-recent a { color: var(--c-accent); text-decoration: underline; }
  .dl-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-3); padding: var(--sp-2) var(--sp-3); overflow-wrap: break-word; }
  .dl-main { flex: 1 1 14rem; min-width: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .dl-row :global(.dl-decide) { flex: none; }
  .dl-done { flex: none; color: var(--c-ok); font-weight: var(--weight-semibold); }
  .dl-next { flex: 1 1 12rem; min-inline-size: 0; overflow-wrap: anywhere; }
  .dl-next code { white-space: normal; overflow-wrap: anywhere; }
  .dl-stages > summary { white-space: normal; overflow-wrap: anywhere; min-inline-size: 0; }
  .dl-stage-list { margin: var(--sp-1) 0 0; padding-inline-start: var(--sp-4); }
  .dl-stage-list bdi { overflow-wrap: anywhere; }
  /* One line per frozen Stage or stuck change: what, then why. The why wraps
     under it rather than clipping, so the whole reason is always there to read. */
  .dl-line { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--sp-3); padding: var(--sp-1) var(--sp-3); overflow-wrap: anywhere; }
  .dl-line .dl-title { flex: 0 1 auto; }
  .dl-why { flex: 1 1 20rem; color: var(--c-text-2); }
  .dl-offer { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1); min-inline-size: 0; }
  @media (pointer: coarse) { .dl-offer :global(.btn) { min-block-size: 44px; min-inline-size: 44px; } }
  .dl-plan { flex: 1 1 100%; min-inline-size: 0; }
  .dl-more > summary { display: flex; align-items: baseline; gap: var(--sp-2); cursor: pointer; }
  .dl-count { font-variant-numeric: tabular-nums; }
  .dl-note { margin: var(--sp-1) 0 var(--sp-2); color: var(--c-text-3); }
  .dl-title { font-weight: var(--weight-semibold); color: var(--c-accent); }
  span.dl-title { color: var(--c-text); }
  /* A signer's subject is one long URI: it breaks anywhere instead of overflowing. */
  .dl-title bdi { overflow-wrap: anywhere; }
  /* A title cut to what differs from the line above sits under it, indented. */
  .dl-again { padding-left: var(--sp-4); font-weight: var(--weight-medium); }
  .dl-question { margin: 0; }
  /* Centred, not baseline: the "Show all" button in the affected services is taller than text. */
  .dl-facts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); margin: 0; color: var(--c-text-2); }
  .dl-affects { min-width: 0; }
  .dl-calm { margin: 0; color: var(--c-text-3); }
  .dl-env { margin: 0; }
  .dl-env a { text-decoration: underline; }
  .dl-facts a { text-decoration: underline; }
  .dl-none { color: var(--c-text-3); }
  .dl-moved { font-weight: var(--weight-semibold); color: var(--c-accent); }
  .dl-sub { display: flex; align-items: baseline; gap: var(--sp-2); margin: var(--sp-3) 0 var(--sp-1); font: var(--weight-semibold) var(--text-sm) / 1.4 var(--font-sans, inherit); color: var(--c-text); }
  .dl-more :global(.dl-all) { align-self: flex-start; margin-top: var(--sp-2); }
  .state-box { display: flex; flex-direction: column; align-items: center; gap: var(--sp-2); padding: var(--sp-8) var(--sp-4); text-align: center; color: var(--c-text-3); }
  .state-box h2 { color: var(--c-text-2); }
</style>
