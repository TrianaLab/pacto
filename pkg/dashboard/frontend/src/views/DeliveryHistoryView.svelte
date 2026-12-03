<script>
  import Person from '../components/Person.svelte';
  import TimeRange from '../lib/primitives/TimeRange.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import TableToggle from '../components/TableToggle.svelte';
  import SearchField from '../lib/primitives/SearchField.svelte';
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryChangeUrl, deliveryHistoryUrl, fleetEntityUrl, fleetChangesUrl } from '../lib/router.ts';
  import { typeLabel, shortDigest, versionLabel, timeLabel, decisionLabel, actorBadge, autonomyOf, sentence,
    verificationLabel, outcomeTone, reasonAfter, andList, levelLabel, AUTONOMY_TYPE, UNKNOWN_DOCS,
    causeText, historyRange, rangeBounds, impactText, classSourceLabel } from '../lib/delivery.ts';
  import { formatDate } from '../lib/dateFormat.ts';
  import { urlInt, limitParam } from '../lib/paging.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import BlamePanel from '../components/BlamePanel.svelte';
  import ApprovalAccess from '../components/ApprovalAccess.svelte';
  import UndoPanel from '../components/UndoPanel.svelte';
  import RecordPanel from '../components/RecordPanel.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import DeliveryNav from '../components/DeliveryNav.svelte';
  import DeliveryProblem from '../components/DeliveryProblem.svelte';
  import ListingNote from '../components/ListingNote.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import DigestText from '../components/DigestText.svelte';
  import Pager from '../components/Pager.svelte';
  import ListFilter from '../components/ListFilter.svelte';
  import CappedList from '../components/CappedList.svelte';
  import DeliveryLead from '../components/DeliveryLead.svelte';
  import DeliveryServiceFilter from '../components/DeliveryServiceFilter.svelte';
  import HelpTip from '../components/HelpTip.svelte';
  import HistoryFigure from '../components/figure/HistoryFigure.svelte';
  import HistoryAt from '../components/HistoryAt.svelte';
  import { clusterPrefix, clusterTitle } from '../lib/clusters.ts';
  import { stableKeys } from '../lib/stableKeys.ts';
  // Keyed by what each change is, never its place: a new one in front keeps an open row open.
  const entryKey = (en) => `${en.seq ?? ''}/${en.record ?? ''}/${en.operation}`;

  // What happened on each Stage: from its signed records where the recorder
  // runs, otherwise from the changes still in the cluster. Every history says
  // where it came from and whether it is the whole story. The server pages it:
  // one Stage's changes newest first, or every Stage as one line (by namespace
  // and name): its newest change, how it ended, how many changes it has and a
  // link to them.
  // since and until (RFC 3339) keep the changes that ran in that window; the
  // server keeps those with no time and those still in flight. timed (a timeline
  // column's link) keeps only the changes timed inside, so the list is the count.
  // cause (any case, part of the reason, operation or check) and correlationID
  // (exact) narrow the changes and the timeline, never the Stages.
  // at (RFC 3339 or a duration before now) also asks what each Stage ran then, from
  // signed records; it takes none of the window, cause or correlation filters.
  let { namespace = '', stage = '', offset = '', limit = '', q = '', service = '', domain = '', since = '', until = '', timed = '', cause = '', correlationID = '', at = '', cluster = '', refreshTick = 0, miraURL = '' } = $props();

  const one = $derived(!!(namespace && stage));
  // The exact service filter narrows every Stage; one Stage is already one.
  const svc = $derived(one ? '' : service);
  const dom = $derived(svc ? domain : '');
  const loader = createProductLoader(() => api.deliveryHistory(namespace, stage, {
    offset: urlInt(offset) || undefined, limit: urlInt(limit) || undefined, q: q || undefined,
    service: svc || undefined, domain: dom || undefined, since: since || undefined, until: until || undefined, timed: timed ? true : undefined,
    cause: cause || undefined, correlationID: correlationID || undefined, at: at || undefined,
    cluster: (one && cluster) || undefined,
  }));
  const question = $derived(`${cluster}/${namespace}/${stage}@@${urlInt(offset)}@@${urlInt(limit)}@@${q}@@${dom}/${svc}@@${since}/${until}/${timed}@@${cause}@@${correlationID}@@${at}`);
  // The same question without its page: turning a page keeps the rows on screen.
  const listQuestion = $derived(`${cluster}/${namespace}/${stage}@@${q}@@${dom}/${svc}@@${since}/${until}/${timed}@@${cause}@@${correlationID}@@${at}`);
  // Every link on the page keeps the cause and correlation filters.
  // One Stage of another cluster keeps its cluster in every link too.
  const by = $derived({ cause, correlationID, cluster: (one && cluster) || undefined });
  // An answer read from several clusters names each Stage's cluster before it.
  const pre = (h) => clusterPrefix(h.cluster, data?.clusters);
  // A change of another cluster only reads here: its label is text, never a link to this
  // cluster's change page, and its title says where it is.
  const elsewhere = (h) => (h.cluster ? `A change in ${clusterTitle(h.cluster, data?.clusters) || `cluster ${h.cluster}`}: open it in that cluster` : undefined);
  const filtered = $derived(!!(q || cause || correlationID));
  // The window in words, when there is one.
  const windowText = $derived(timed && (since || until) ? `with a time${since ? ` at or after ${timeLabel(since)}` : ''}${since && until ? ' and' : ''}${until ? ` before ${timeLabel(until)}` : ''}`
    : since && until ? `between ${timeLabel(since)} and ${timeLabel(until)}`
    : since ? `at or after ${timeLabel(since)}` : until ? `at or before ${timeLabel(until)}` : '');
  const tm = $derived(timed ? '1' : undefined);
  $effect(() => { loader.sync(`${question}@@${refreshTick}`, question, listQuestion); });
  onDestroy(() => loader.destroy());

  const answer = $derived(loader.answer(question, listQuestion));
  const data = $derived(answer.data);
  const histories = $derived(data?.histories ?? []);
  // One Stage pages its changes; every Stage pages the Stages.
  const page = $derived(one ? histories[0]?.entriesPage : data?.page);
  const href = (off, lim) => deliveryHistoryUrl({ namespace, stage, q, service: svc, domain: dom, since, until, timed: tm, ...by, at, offset: off, limit: limitParam(lim, limit, page?.limit ?? lim) });

  // The filter form: cause and correlation commit on submit; a window commits when
  // chosen, clears a timeline slice (until and timed) and keeps the rest.
  let causeDraft = $state(untrack(() => cause));
  let corrDraft = $state(untrack(() => correlationID));
  $effect(() => { causeDraft = cause; corrDraft = correlationID; });
  // The window is the shared TimeRange (#600 P22b): its value is read from since and until.
  const win = $derived(historyRange(since, until, timed));
  function filterBy(e) {
    e.preventDefault();
    location.hash = deliveryHistoryUrl({ namespace, stage, q, service: svc, domain: dom, since, until, timed: tm, cause: causeDraft.trim(), correlationID: corrDraft.trim() });
  }
  function pickWindow(w) {
    const b = rangeBounds(w);
    location.hash = deliveryHistoryUrl({ namespace, stage, q, service: svc, domain: dom, since: b.since, until: b.until, ...by });
  }
  // As of: the time asked, shown and picked in UTC (the server's answer names it
  // when at was a duration). The field is a draft the reader commits with Ask, as
  // cause and correlation commit on submit: a date field changes on each digit
  // typed, and an answer arriving mid-entry would overwrite it. A committed time
  // drops the filters at cannot take; a future one is refused, so the field stops
  // at now.
  const atValue = $derived(/^\d{4}-\d\d-\d\dT\d\d:\d\d/.exec(data?.at?.at || at)?.[0] ?? '');
  let atDraft = $state(untrack(() => atValue));
  $effect(() => { atDraft = atValue; });
  const atMax = new Date().toISOString().slice(0, 16);
  function askAt(e) {
    e.preventDefault();
    location.hash = deliveryHistoryUrl({ namespace, stage, q, service: svc, domain: dom, at: atDraft ? `${atDraft}:00Z` : undefined });
  }
  const version = (d) => versionLabel(d, data?.versions);
  // A digest's fleet revision, when this dashboard's fleet holds it; a revision key
  // is its service key, an @ and the digest.
  const revisionOf = (d) => (d ? data?.revisions?.[d] : undefined);
  const serviceOf = (rev) => rev.slice(0, rev.lastIndexOf('@'));
  // Today's analysis of a move: only when both sides are revisions of one service.
  const analyse = (en) => {
    const [o, n] = [revisionOf(en.from), revisionOf(en.to)];
    return o && n && serviceOf(o) === serviceOf(n) ? fleetChangesUrl(serviceOf(n), { old: o, new: n }) : '';
  };
  // A level change moves between levels, named as Autonomy names them.
  const side = (en, d) => (en.type === AUTONOMY_TYPE ? (d ? levelLabel(d) : '') : version(d));
  const move = (en) => `${side(en, en.from) || '–'} → ${side(en, en.to) || '–'}`;
  // The whole move on hover: a long pre-release version is cut short in its cell.
  const moveTitle = (en) => [move(en), [en.from, en.to].filter(Boolean).join(' → ')].join('\n');
  // The full ids a history names, so a short one in a problem line can show and copy its full id.
  const knownIds = (h) => [h.stage.pointer, h.head, ...(h.entries ?? []).flatMap((en) =>
    [en.record, en.unverifiedRecord, en.from, en.to, en.pointer?.before, en.pointer?.after])];

  // One panel open at a time: blame of a Stage, or undo of a change.
  // Closing it gives focus back to the button that opened it.
  let open = $state(null);
  let opener = null;
  function show(e, panel) { opener = e.currentTarget; open = panel; }
  function close() { open = null; opener?.focus(); }
  const isOpen = (kind, ns, key) => open?.kind === kind && open.ns === ns && open.key === key;
  // Undo is offered only where the server says so, with why when it is not.
  const undoOf = (h, en) => (en?.operation ? h.undoOffers?.[en.operation] : undefined);

  /** Where a history came from, in words. */
  function sourceLabel(h) {
    // "Every signature verified" only when nothing was left unread: the count beside it says what was.
    const unread = h.unreadable?.length ?? h.unreadableCount ?? 0;
    const from = h.source !== 'records' ? 'From status' : !h.verified ? 'From records, signatures not verified'
      : unread ? 'From signed records' : 'From signed records, every signature verified';
    return `${from}, ${h.completeness === 'complete' ? 'complete' : 'partial'}`;
  }

  /** The same, short enough for one cell of the summary. */
  function sourceShort(h) {
    const from = h.source !== 'records' ? 'Status' : h.verified ? 'Signed records' : 'Records, not verified';
    return h.completeness === 'complete' ? from : `${from}, partial`;
  }

  /** What a line is: a change, or a record that stands for one. */
  function changeLabel(en) {
    if (en.kind === 'gap') return 'Gap';
    if (en.kind === 'unrecordable') return 'Unrecordable';
    return typeLabel(en.type);
  }

  // How far delivery ran on its own, over every line shown here; null (and
  // hidden) when a line does not say who approved it.
  const autonomy = $derived(autonomyOf(histories.flatMap((h) => h.entries ?? [])));
  const partial = $derived(histories.some((h) => h.completeness !== 'complete'));
  const more = $derived(histories.some((h) => (h.entriesPage?.total ?? 0) > (h.entries ?? []).length));

  // The figure's tally (B7): one Stage's own timeline from its history, or across
  // Stages the changes still in the cluster, which cannot see a missing record.
  const timeline = $derived(one ? histories[0]?.timeline : data?.timeline);
  const tlSource = $derived(!one ? 'cluster' : histories[0]?.source === 'records' ? 'records' : 'status');
  // What one Stage's records lack that no timeline line stands for.
  const tlProblems = $derived(one && histories[0] ? (histories[0].problemCount ?? histories[0].problems?.length ?? 0) + (histories[0].unreadableCount ?? histories[0].unreadable?.length ?? 0) : 0);
  // A column opens the changes it counts (T3): those timed in its slice. The last
  // column of a window that ends now is left open, so a change at the end stays in it.
  // As of ends the window at that time (the server sets until to at), never now; at
  // stays off the slice link, which the server would refuse with since.
  const endsNow = $derived(!until && !at);
  const sliceHref = (s, u) => deliveryHistoryUrl({ namespace, stage, service: svc, domain: dom, since: s, until: endsNow && u === timeline?.end ? undefined : u, timed: '1', ...by });
  const figWhen = $derived(at ? `in the 24 hours before ${timeLabel(data?.at?.at || timeline?.end || at)}` : since || until ? 'in this window' : 'in the last 24 hours');
  const figQuestion = $derived(`What happened ${figWhen}${one ? ' on this Stage' : ''}, and where is the record missing?`);

  const ABOUT = 'Where the recorder runs, history is read from signed records; elsewhere from the changes still in the cluster, which is never the whole story.';
  // The page's answer. Every Stage: what needs a look on this page. One Stage:
  // its newest change and how it ended.
  const lead = $derived.by(() => {
    if (one) {
      const h = histories.length === 1 ? histories[0] : undefined;
      const en = h?.entries?.[0];
      if (!en) return null;
      const tip = `What happened on this Stage, newest change first. ${ABOUT}`;
      const frozen = h.stage.frozen ? 'The Stage is frozen.' : '';
      // Where the Stage stands: its changes waiting for a person, counted on
      // this page ("at least" when the page is all held and there is more).
      const held = h.entries.filter((e) => e.phase === 'Held').length;
      if (held) {
        const atLeast = held === h.entries.length && (h.entriesPage?.total ?? 0) > held ? 'At least ' : '';
        return { head: `${atLeast}${countOf(held, 'change')} held, waiting for a person.`, rest: frozen, tip };
      }
      const what = `${changeLabel(en)}${en.from || en.to ? ` ${move(en)}` : ''}`;
      return { head: `${what}:`, rest: [`${(en.outcome || en.phase || 'not known').toLowerCase()}.`, frozen].filter(Boolean).join(' '), tip };
    }
    if (!histories.length) return null;
    // One short sentence of counts; the table names the Stages.
    const n = (f) => histories.filter(f).length;
    const facts = [
      [n((h) => h.entries?.[0]?.phase === 'Held'), 'waits for a person', 'wait for a person'],
      [n((h) => (h.problemCount ?? 0) + (h.unreadableCount ?? 0) > 0), 'has record problems', 'have record problems'],
      [n((h) => h.stage.frozen), 'is frozen', 'are frozen'],
    ].filter(([c]) => c).map(([c, one, many], i) => `${i ? formatCount(c) : countOf(c, 'Stage')} ${c === 1 ? one : many}`);
    const onPage = (data?.page?.total ?? 0) > histories.length;
    const tip = `What happened on each Stage, listed by namespace and name, with its newest change. ${ABOUT}`;
    // Paged: what waits and what is frozen over every page, as counts; record
    // problems only on this page, and said so (counting them reads every record).
    const c = data?.counts;
    if (onPage && c) {
      const problems = histories.filter((h) => (h.problemCount ?? 0) + (h.unreadableCount ?? 0) > 0).length;
      const totals = [
        c.waiting && `${countOf(c.waiting, 'Stage')} ${c.waiting === 1 ? 'waits' : 'wait'} for a person.`,
        c.frozen && `${countOf(c.frozen, 'Stage')} ${c.frozen === 1 ? 'is' : 'are'} frozen.`,
        problems && `${countOf(problems, 'Stage')} on this page ${problems === 1 ? 'has' : 'have'} record problems.`,
      ].filter(Boolean);
      return { head: totals[0] ?? 'Nothing waits for a person and nothing is frozen.', rest: totals.slice(1).join(' '), tip };
    }
    return {
      head: facts.length ? `${facts[0]}.` : `Nothing needs a look${onPage ? ' on this page' : ''}.`,
      rest: [facts.length > 1 ? `${andList(facts.slice(1))}.` : '', facts.length && onPage ? 'Counted on this page.' : ''].filter(Boolean).join(' '),
      tip,
    };
  });

  /** The people who decided a change: an approval or a rejection, never only who asked. */
  const deciders = (en) => (en.approvals ?? []).filter((a) => a.by);

  // Every Stage: a namespace with more than one Stage on this page gets one
  // heading row with the source most of its Stages share, so a long name is
  // said once instead of on every row; a row says its source only when it
  // differs. Each row still names both for a screen reader.
  const perNamespace = $derived(histories.reduce((m, h) => ({ ...m, [h.namespace]: (m[h.namespace] ?? 0) + 1 }), {}));
  const groupSource = $derived.by(() => {
    const n = {};
    for (const h of histories) { const k = `${h.namespace}\u0000${sourceShort(h)}`; n[k] = (n[k] ?? 0) + 1; }
    const best = {};
    for (const [k, c] of Object.entries(n)) { const [ns, src] = k.split('\u0000'); if (!best[ns] || c > best[ns].c) best[ns] = { src, c }; }
    return Object.fromEntries(Object.entries(best).map(([ns, b]) => [ns, b.src]));
  });
  const grouped = (ns) => (perNamespace[ns] ?? 0) > 1;

  // One Stage: a run of changes alike but for their versions and times (same
  // kind, who asked, how it ended, who decided, cause, correlation, record or
  // not, Undo or not) folds into its first row, with a count that opens the rest.
  const RUN = 3;
  const alike = (h, en) => { const u = undoOf(h, en); return JSON.stringify([en.kind, en.type, en.actor, en.actorClass, en.phase, en.outcome, en.verification, en.reason,
    !!en.record, !!en.unverifiedRecord, u ? [u.available, u.reason] : null, causeText(en.cause), en.correlationID, en.approvals === undefined, deciders(en).map((a) => [a.by, a.decision])]); };
  /** For each change, the index of the run it belongs to (its first row) and, for a first row, the run's length. */
  function runsOf(h) {
    const entries = h.entries ?? [];
    const start = [], len = {};
    entries.forEach((en, i) => {
      const s = i && alike(h, entries[i - 1]) === alike(h, en) ? start[i - 1] : i;
      start.push(s);
      len[s] = (len[s] ?? 0) + 1;
    });
    return { start, len };
  }
  let unfolded = $state({});
  const runKey = (h, i) => `${h.namespace}/${h.stage.name}@@${question}#${i}`;

  // One Stage's timeline (#600 P30, task 6): its changes newest first, grouped by the
  // day they ended (or started waiting), each day with its full date. The server sends
  // them newest first, so a day is a run of neighbours.
  const whenOf = (en) => en.finished || en.since || '';
  function byDay(entries) {
    const days = [];
    for (const en of entries ?? []) {
      const day = whenOf(en).slice(0, 10);
      if (days.at(-1)?.day !== day) days.push({ day, label: day ? formatDate(day) : 'With no time recorded', entries: [] });
      days.at(-1).entries.push(en);
    }
    return days;
  }
</script>

<!-- A line read from an Operation's status has no record: its applied time, cause and correlation are not signed. -->
{#snippet unsigned(en)}{#if !en.record}{' '}<span class="t-meta hv-unsigned" title="Read from the Operation's status: its applied time, cause and correlation are not in a signed record">from status, not signed</span>{/if}{/snippet}

<!-- One side of a move: its version, linked to its revision when this dashboard's fleet holds it. -->
{#snippet side2(d)}{#if revisionOf(d)}<a href={fleetEntityUrl('revision', revisionOf(d))}>{version(d)}</a>{:else}{version(d) || '–'}{/if}{/snippet}

{#snippet undoCell(h, en)}
  {@const uo = undoOf(h, en)}
  {#if uo?.available}<Button size="sm" aria-label={`Undo ${en.operation}`} aria-expanded={isOpen('undo', h.namespace, en.operation)} onclick={(e) => show(e, { kind: 'undo', ns: h.namespace, key: en.operation })}>Undo</Button>
  {:else if uo}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (focus only unclamps the reason for a keyboard reader; it is whole in the DOM for a screen reader) -->
    <span class="hv-reason" tabindex="0" title={uo.reason} data-testid="history-undo-reason">No undo: {uo.reason}</span>
  {/if}
{/snippet}

{#snippet when(en)}{#if en?.finished}<time datetime={en.finished} title={en.finished}>{timeLabel(en.finished)}</time>{:else if en?.since}<span class="hv-class" title={`Waiting since ${en.since}`}><span class="visually-hidden">{'Waiting since '}</span><time datetime={en.since}>{timeLabel(en.since)}</time></span>{/if}{/snippet}

<div class="product-page">
  <PageHeader
    title={stage ? `History of ${clusterPrefix(cluster, data?.clusters)}${namespace}/${stage}` : 'History'}
    asOf={data?.asOf}
    revalidating={!!data && loader.loading}
    paging={answer.paging}
  >
    {#if lead}<DeliveryLead head={lead.head} rest={lead.rest} tip={lead.tip} tipLabel="History" />{/if}
  </PageHeader>
  <DeliveryNav current="delivery-history" />
  {#if stage}<p class="t-body-2 go"><a class="hv-link" href={deliveryHistoryUrl()}>Show every Stage</a></p>{/if}
  <DeliveryServiceFilter service={svc} domain={dom} clear={deliveryHistoryUrl({ q, since, until, timed: tm, ...by })} />
  {#if windowText}
    <p class="t-body-2" data-testid="history-window">Changes {windowText}. <a href={deliveryHistoryUrl({ namespace, stage, q, service: svc, domain: dom, ...by })}>Show all changes</a></p>
  {/if}
  <ListFilter value={q} href={(v) => deliveryHistoryUrl({ namespace, stage, q: v, service: svc, domain: dom, since, until, timed: tm, ...by, at })} testid="history-filter"
    label={one ? 'Filter changes by person, change, outcome or reason' : 'Filter Stages by name or service'}
    placeholder={one ? 'Person, change, outcome or reason' : 'Stage or service'} />
  <form class="hv-filters" role="search" aria-label="Filter changes by cause, correlation id and window" onsubmit={filterBy} data-testid="history-filters">
    <label class="hv-field"><span class="t-meta">Cause</span><SearchField bind:value={causeDraft} placeholder="Reason, operation or check" /></label>
    <label class="hv-field"><span class="t-meta">Correlation id</span><SearchField bind:value={corrDraft} placeholder="The exact id" /></label>
    <Button type="submit">Filter</Button>
    <span class="hv-field hv-window"><span class="t-meta" aria-hidden="true">Window</span>
      <TimeRange label="Window" value={win} fallback="all" onchange={pickWindow} testid="history-window-select" />
    </span>
    {#if cause || correlationID}<a class="hv-link t-body-2" href={deliveryHistoryUrl({ namespace, stage, q, service: svc, domain: dom, since, until, timed: tm })}>Clear cause and correlation</a>{/if}
  </form>
  <form class="hv-filters" aria-label="Ask what each Stage ran at a time" onsubmit={askAt} data-testid="history-at-form">
    <label class="hv-field"><span class="t-meta">As of (UTC)</span>
      <input class="input" type="datetime-local" bind:value={atDraft} max={atMax} data-testid="history-at-input" />
    </label>
    <Button type="submit" data-testid="history-at-ask">Ask</Button>
    {#if at}<a class="hv-link t-body-2" href={deliveryHistoryUrl({ namespace, stage, q, service: svc, domain: dom })}>Show now</a>{/if}
  </form>

  {#if !data && loader.loading}
    <EmptyState loading={true} rows={4} />
  {:else if !data && loader.error}
    <DeliveryProblem error={loader.error} onRetry={() => loader.refresh()} />
  {:else if data}
    <ListingNote listing={data} error={loader.error} onRetry={() => loader.refresh()} />
    {#if data.at}<HistoryAt answer={data.at} />{/if}
    {#if timeline}<HistoryFigure {timeline} href={sliceHref} source={tlSource} live={endsNow} question={figQuestion} problems={tlProblems} />{/if}
    {#if one && autonomy?.total}
      <p class="t-body-2 hv-autonomy" data-testid="history-autonomy">
        <strong>{formatCount(autonomy.noPerson)} of {countOf(autonomy.total, 'promotion')} needed no person</strong>{#if autonomy.onlyUnknown}; {formatCount(autonomy.onlyUnknown)} waited only on an Unknown check (<a class="hv-link" href={UNKNOWN_DOCS} target="_blank" rel="noopener noreferrer">how to fix</a>){/if}.{#if partial || more}{' '}Counted from the changes shown here{#if partial}, and some histories are partial{/if}.{/if}
      </p>
    {/if}
    {#if histories.length === 0}
      <div class="state-box"><h2>{q || svc ? 'Nothing matches the filter' : 'No history yet'}</h2><p>{q ? `No ${one ? 'change' : 'Stage'} you can see matches “${q}”.` : svc ? `No Stage you can see belongs to ${svc}.` : 'No Stage you can see has a change on record.'}</p></div>
    {:else if !one}
      <!-- Every Stage's newest change, one card each by namespace and Stage name (#600 D1, no table). -->
      <ol class="hv-cards" data-testid="history-summary" aria-label="Every Stage's newest change, by namespace and Stage name">
        {#each histories as h, hi (`${h.cluster ?? ''}/${h.namespace}/${h.stage.name}`)}
          {@const en = h.entries?.[0]}
          {@const url = deliveryHistoryUrl({ namespace: h.namespace, stage: h.stage.name, since, until, timed: tm, ...by, cluster: h.cluster || undefined, at })}
          {@const issues = (h.problemCount ?? 0) + (h.unreadableCount ?? 0)}
          {@const total = h.entriesPage?.total ?? h.entries?.length ?? 0}
          {#if grouped(h.namespace) && histories[hi - 1]?.namespace !== h.namespace}
            <li class="hv-group" data-testid="history-group">
              <span class="hv-group-name">{h.namespace}</span>{#if groupSource[h.namespace]}<span class="t-meta hv-group-source">{groupSource[h.namespace]}</span>{/if}
            </li>
          {/if}
          <li class="hv-card" data-testid="history-stage-row" data-stage={`${h.namespace}/${h.stage.name}`}>
            <span class="hv-card-head">
              <a class="hv-card-name" href={url} title={[clusterTitle(h.cluster, data?.clusters), `${h.namespace}/${h.stage.name}`].filter(Boolean).join(': ')}>{pre(h)}{h.stage.name}</a>
              <span class="t-meta" class:visually-hidden={grouped(h.namespace)} title={h.namespace}>in {h.namespace}</span>
              <span class="t-meta hv-source" class:visually-hidden={grouped(h.namespace) && groupSource[h.namespace] === sourceShort(h)} class:hv-partial={h.completeness !== 'complete'} data-testid="history-source" title={sourceLabel(h)}>{sourceShort(h)}</span>
            </span>
            <span class="t-body-2" data-label="Runs">Runs <span title={h.stage.pointer || 'nothing yet'}>{h.stage.pointer ? version(h.stage.pointer) : 'nothing yet'}</span>{#if h.stage.frozen}{' '}<span class="badge badge-warn">Frozen</span>{/if}</span>
            <span class="hv-card-line" data-label="Newest change">
              {#if en}
                <span class="cell-clip" title={changeLabel(en)}>{#if en.operation}<svelte:element this={h.cluster ? 'span' : 'a'} href={h.cluster ? undefined : deliveryChangeUrl(h.namespace, en.operation)} title={elsewhere(h)}>{changeLabel(en)}</svelte:element>{:else}{changeLabel(en)}{/if}</span>
                {#if en.from || en.to}<span class="t-meta" title={moveTitle(en)}>{move(en)}</span>{/if}
                <span class="badge status-badge {outcomeTone(en.outcome)}">{en.outcome || en.phase || 'Not known'}</span>
                <span class="t-meta">{@render when(en)}</span>
                {@render undoCell(h, en)}
              {:else}<span class="hv-none">{cause || correlationID ? 'None matches the filter' : windowText ? 'None in this window' : 'None kept'}</span>{/if}
            </span>
            <span class="hv-card-line" data-label="Changes">
              <a href={url} data-testid="history-all-changes" aria-label={`${formatCount(total)} change${total === 1 ? '' : 's'} on ${h.namespace}/${h.stage.name}`}>{formatCount(total)} change{total === 1 ? '' : 's'}</a>
              {#if issues}<a class="badge badge-warn" href={url} data-testid="history-issues">{formatCount(issues)} problem{issues === 1 ? '' : 's'}</a>{/if}
            </span>
            {#if undoOf(h, en)?.available && isOpen('undo', h.namespace, en.operation)}
              <UndoPanel namespace={h.namespace} stage={h.stage.name} name={en.operation} {miraURL} onClose={close} />
            {/if}
          </li>
        {/each}
      </ol>
    {:else}
      {#each histories as h (`${h.cluster ?? ''}/${h.namespace}/${h.stage.name}`)}
        {@const known = knownIds(h)}
        {@const runs = runsOf(h)}
        <section class="hv-stage" aria-label={`History of ${h.namespace}/${h.stage.name}`}>
          <h2 class="t-section-title" class:visually-hidden={histories.length === 1}>{pre(h)}{h.namespace}/{h.stage.name}</h2>
          <div class="hv-facts t-body-2">
            <span>Runs {#if h.stage.pointer}<strong>{version(h.stage.pointer)}</strong>{#if data.versions?.[h.stage.pointer]}{' '}<code class="hv-digest" title={h.stage.pointer}>{shortDigest(h.stage.pointer)}</code>{/if}{:else}nothing yet{/if}</span>
            {#if h.stage.frozen}<span class="badge badge-warn">Frozen</span>{/if}
            <span class="hv-source-line"><span class="hv-source" class:hv-partial={h.completeness !== 'complete'} data-testid="history-source">{sourceLabel(h)}.</span>{#if h.note}<HelpTip label="this history's source" text={sentence(h.note)} />{/if}</span>
            {#if h.stage.pointer}
              <Button size="sm" onclick={(e) => show(e, { kind: 'blame', ns: h.namespace, key: h.stage.name })}>Who put {version(h.stage.pointer)} here?</Button>
            {/if}
            {#if (h.problems ?? []).length}
              <details class="disclosure hv-chip hv-chip-warn" data-testid="history-problems">
                <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{countOf(h.problems.length, 'record problem')}</summary>
                <div class="hv-notes"><CappedList items={h.problems} max={5}>{#snippet item(p)}<DigestText text={p} {known} />{/snippet}</CappedList></div>
              </details>
            {/if}
            {#if (h.unreadable ?? []).length}
              <details class="disclosure hv-chip" data-testid="history-unreadable">
                <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{formatCount(h.unreadable.length)} not read or verified</summary>
                <div class="hv-notes"><CappedList items={h.unreadable} max={5}>{#snippet item(u)}<DigestText text={u} {known} />{/snippet}</CappedList></div>
              </details>
            {/if}
          </div>
          {#if isOpen('blame', h.namespace, h.stage.name)}
            <BlamePanel namespace={h.namespace} stage={h.stage.name} cluster={by.cluster} {miraURL} onClose={close} />
          {/if}
          {#if (h.entries ?? []).length === 0}
            <p class="t-body-2 hv-none">{filtered ? 'No change matches the filter.' : windowText ? 'No change in this window.' : 'No change kept for this Stage.'}</p>
          {:else}
            <!-- What happened most recently: a calm timeline, newest first, one day per heading. -->
            <div class="hv-days" data-testid="stage-timeline">
              {#each byDay(h.entries) as d (d.day)}
                {@const dk = stableKeys(d.entries, entryKey)}
                <h3 class="hv-day t-subsection-title">{#if d.day}<time datetime={d.day}>{d.label}</time>{:else}{d.label}{/if}</h3>
                <ol class="hv-tl">
                  {#each d.entries as en, i (dk[i])}
                    <li class="hv-tl-i" data-testid="stage-entry">
                      <span class="hv-tl-t">{#if en.seq}<span class="hv-seq">#{en.seq}</span>{' '}{/if}{#if en.operation}<svelte:element this={h.cluster ? 'span' : 'a'} href={h.cluster ? undefined : deliveryChangeUrl(h.namespace, en.operation)} title={elsewhere(h)}>{changeLabel(en)}</svelte:element>{:else}{changeLabel(en)}{/if}{#if en.from || en.to}{' '}<span class="hv-move" title={moveTitle(en)}>{#if en.type === AUTONOMY_TYPE}{move(en)}{:else}{@render side2(en.from)} → {@render side2(en.to)}{/if}</span>{/if}</span>
                      <span class="t-meta hv-tl-s"><span class="badge status-badge {outcomeTone(en.outcome)}">{en.outcome || en.phase || 'Not known'}</span>{' '}{@render when(en)}{#if en.actor}{' · '}<Person user={en.actor} people={data.people} />{/if}</span>
                    </li>
                  {/each}
                </ol>
              {/each}
            </div>
            <!-- Every column of every change, for fine search (#600 D1): asked and decided by, applied, cause, correlation, record and Undo. -->
            <TableToggle count={h.entries.length} testid="stage-table-toggle">
            <div class="data-scroll cq-cards cq-cards-xl">
              <table class="data-table hv-table">
                <caption class="visually-hidden">Changes on {h.namespace}/{h.stage.name}, newest first</caption>
                <!-- Every column has a floor (its words, a badge's chrome and the cell padding), so none collapses beside the others; below the floors' sum the table turns into cards (components.css, dtable-xl). -->
                <colgroup><col style="width: 6.5rem" /><col style="width: max(calc(9ch + 1.5rem), 9%)" /><col style="width: max(calc(10ch + 3rem), 12%)" /><col style="width: max(calc(9ch + 1.5rem), 9%)" /><col style="width: max(calc(10ch + 3rem), 12%)" /><col style="width: max(calc(9ch + 1.5rem), 9%)" /><col style="width: max(calc(9ch + 1.5rem), 9%)" /><col style="width: max(calc(8ch + 1.5rem), 10%)" /><col style="width: max(calc(8ch + 1.5rem), 10%)" /><col style="width: max(calc(8ch + 1.5rem), 10%)" /></colgroup>
                <thead><tr><th scope="col">Change</th><th scope="col">Version</th><th scope="col">Asked by</th><th scope="col">Decided by</th><th scope="col">How it ended</th><th scope="col">When</th><th scope="col">Applied</th><th scope="col">Cause</th><th scope="col">Correlation</th><th scope="col">Record</th></tr></thead>
                <tbody>
                  {#each h.entries as en, i (stableKeys(h.entries, entryKey)[i])}
                    {@const reason = reasonAfter(en.reason, en.outcome, en.phase, en.verification)}
                    {@const run = runs.len[runs.start[i]] >= RUN ? runs.len[runs.start[i]] : 0}
                    {@const runOpen = !!unfolded[runKey(h, runs.start[i])]}
                    {#if !run || runs.start[i] === i || runOpen}
                    <tr class:hv-run-more={run && runs.start[i] !== i}>
                      <td data-label="Change">
                        <div class="cell-stack">
                          <span>{#if en.seq}<span class="hv-seq">#{en.seq}</span>{' '}{/if}{#if en.operation}<svelte:element this={h.cluster ? 'span' : 'a'} href={h.cluster ? undefined : deliveryChangeUrl(h.namespace, en.operation)} title={elsewhere(h)}>{changeLabel(en)}</svelte:element>{:else}{changeLabel(en)}{/if}</span>
                          {@render undoCell(h, en)}
                          {#if run && runs.start[i] === i}<Button size="sm" class="hv-fold" data-testid="history-run" aria-expanded={runOpen}
                            aria-label={runOpen ? 'Fold the changes like this one' : `Show ${formatCount(run - 1)} more changes like this one`}
                            onclick={() => { unfolded[runKey(h, i)] = !runOpen; }}>{runOpen ? 'Fold' : `${formatCount(run - 1)} more`}</Button>{/if}
                        </div>
                      </td>
                      <td data-label="Version"><span class="cell-clip" title={moveTitle(en)}>{#if en.type === AUTONOMY_TYPE}{move(en)}{:else}{@render side2(en.from)} → {@render side2(en.to)}{/if}</span></td>
                      <td data-label="Asked by"><div class="hv-asked">{#if en.actor}<Person user={en.actor} people={data.people} />{:else}–{/if}{#if actorBadge(en.actorClass)}{@const ab = actorBadge(en.actorClass)}{' '}<span class="badge {ab.tone}" data-testid="actor-badge">{ab.label}</span>{/if}{#if en.actorClassifiedBy}{' '}<span class="t-meta" data-testid="actor-source">({classSourceLabel(en.actorClassifiedBy)})</span>{/if}</div></td>
                      <td data-label="Decided by" data-testid="history-decided">{#if en.kind === 'gap' || en.kind === 'unrecordable'}–{:else if deciders(en).length}<ul class="hv-deciders">{#each deciders(en) as a, j (j)}<li><Person user={a.by} people={data.people} /> <span class="badge badge-neutral">{decisionLabel(a.decision)}</span>{#if a.classifiedBy || a.access || a.signer}<ApprovalAccess {a} />{/if}</li>{/each}</ul>{:else if en.phase === 'Held'}<span class="hv-class">Waiting for a person</span>{:else if en.actorClass === 'human'}<span class="hv-class">The person who asked</span>{:else if en.approvals === undefined}<span class="hv-class">Not recorded</span>{:else}<span class="hv-class">No person</span>{/if}</td>
                      <td data-label="How it ended" data-testid="history-end">
                        <div class="cell-stack">
                          <span class="badge status-badge {outcomeTone(en.outcome)}">{en.outcome || en.phase || 'Not known'}</span>
                          {#if en.verification}{' '}<span>{verificationLabel(en.verification)}</span>{/if}
                          <!-- svelte-ignore a11y_no_noninteractive_tabindex (focus only unclamps the reason for a keyboard reader; it is whole in the DOM for a screen reader) -->
                          {#if reason}{' '}<span class="hv-reason" tabindex="0"><DigestText text={reason} {known} /></span>{/if}
                          {#if en.impact}
                            <span class="hv-impact" title={`Gate ${en.impact.gate}${en.record ? `, record ${en.record}` : ''}`} data-testid="history-impact">{impactText(h.verified, en)}</span>
                            {#if analyse(en)}<a class="hv-link" href={analyse(en)} aria-label={`Analyse against today's graph: ${version(en.from)} to ${version(en.to)}`} data-testid="history-analyse">Analyse against today's graph</a>{/if}
                          {/if}
                        </div>
                      </td>
                      <td data-label="When">{@render when(en)}</td>
                      <td data-label="Applied">{#if en.applied}<time datetime={en.applied} title={en.applied}>{timeLabel(en.applied)}</time>{@render unsigned(en)}{:else}–{/if}</td>
                      <td data-label="Cause">
                        {#if causeText(en.cause)}
                          <!-- svelte-ignore a11y_no_noninteractive_tabindex (focus only unclamps the cause for a keyboard reader; it is whole in the DOM for a screen reader) -->
                          <div class="cell-stack"><bdi class="hv-reason" tabindex="0" title={causeText(en.cause)}>{causeText(en.cause)}</bdi>{@render unsigned(en)}</div>
                        {:else}–{/if}
                      </td>
                      <td data-label="Correlation">{#if en.correlationID}<div class="cell-stack"><bdi class="cell-clip hv-mono" title={en.correlationID}>{en.correlationID}</bdi>{@render unsigned(en)}</div>{:else}–{/if}</td>
                      <td data-label="Record">{#if en.record}<div class="cell-stack"><span class="cell-clip" title={en.record}><DigestText text={en.record} known={[en.record]} /></span><Button size="sm" aria-label={`Read record ${en.record}`} aria-expanded={isOpen('record', h.namespace, en.record)} onclick={(e) => show(e, { kind: 'record', ns: h.namespace, key: en.record })}>Read</Button></div>{:else if en.unverifiedRecord}<span title={en.unverifiedRecord}>Recorded, not verified</span>{:else if h.source === 'records'}<span class="hv-nowrap">Not recorded yet</span>{:else}–{/if}</td>
                    </tr>
                    {#if undoOf(h, en)?.available && isOpen('undo', h.namespace, en.operation)}
                      <tr class="hv-undo-row"><td colspan="10">
                        <UndoPanel namespace={h.namespace} stage={h.stage.name} name={en.operation} {miraURL} onClose={close} />
                      </td></tr>
                    {/if}
                    {#if en.record && isOpen('record', h.namespace, en.record)}
                      <tr class="hv-undo-row"><td colspan="10">
                        <RecordPanel namespace={h.namespace} stage={h.stage.name} id={en.record} cluster={by.cluster} {miraURL} onClose={close} />
                      </td></tr>
                    {/if}
                    {/if}
                  {/each}
                </tbody>
              </table>
            </div>
            </TableToggle>
          {/if}
        </section>
      {/each}
    {/if}
    <Pager {page} {href} label={one ? 'Pages of changes' : 'Pages of Stages'} noun={one ? 'changes' : 'Stages'} testid="history-pager" />
  {/if}
</div>

<style>
  .hv-link { color: var(--c-accent); text-decoration: underline; }
  .hv-stage { display: flex; flex-direction: column; gap: var(--sp-2); }
  .hv-stage p { margin: 0; }
  .hv-source { font-weight: var(--weight-semibold); color: var(--c-text-2); margin-right: var(--sp-2); }
  .hv-source.hv-partial { color: var(--c-text-3); }
  .hv-notes { overflow-wrap: break-word; }
  /* A Stage's facts on one wrapping line: what runs, where the history comes from, and the lists behind a count. */
  .hv-facts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-3); }
  .hv-source-line { display: inline-flex; align-items: center; gap: var(--sp-1); }
  .hv-facts .hv-source { margin: 0; }
  /* A count that opens its list: a chip while closed, the whole row's width once open. */
  .hv-chip > summary { display: inline-flex; align-items: center; min-height: 2rem; gap: var(--sp-1); padding: var(--sp-1) var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-pill); font-size: var(--text-sm); }
  /* The tint sits on the plain surface: on a raised row amber text falls under 4.5:1. */
  .hv-chip-warn > summary { color: var(--c-warn); border-color: var(--c-warn-border); background: linear-gradient(var(--c-warn-bg), var(--c-warn-bg)), var(--c-surface); }
  .hv-chip[open] { flex-basis: 100%; }
  .hv-chip[open] > .hv-notes { margin-top: var(--sp-2); }
  .hv-table a { color: var(--c-accent); }
  /* Every Stage: one card each, wrapping into columns on a wide page. */
  .hv-cards { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-2); }
  .hv-card { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); background: var(--c-surface); border: 1px solid var(--c-border); border-radius: var(--radius-sm); min-inline-size: 0; overflow-wrap: anywhere; font-size: var(--text-sm); }
  .hv-card a { color: var(--c-accent); }
  .hv-card a.badge-warn { color: var(--c-warn); text-decoration: none; }
  .hv-card-head, .hv-card-line { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-2); }
  .hv-card-name { font-weight: var(--weight-semibold); }
  .hv-card .hv-source { margin: 0; font-weight: var(--weight-regular); }
  /* One Stage: the newest changes as a timeline, one heading per day. */
  .hv-days { display: flex; flex-direction: column; gap: var(--sp-1); }
  .hv-day { margin: var(--sp-2) 0 0; }
  .hv-tl { list-style: none; margin: 0; padding: 0 0 0 var(--sp-3); border-inline-start: 2px solid var(--c-border); display: flex; flex-direction: column; gap: var(--sp-2); }
  .hv-tl-i { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; overflow-wrap: anywhere; }
  /* A link inside a line of words is underlined (axe link-in-text-block). */
  .hv-tl-i a, .hv-card-line a:not(.badge) { color: var(--c-accent); text-decoration: underline; }
  /* One run of words (badge, time, who), so it wraps like a sentence. */
  .hv-tl-s { display: block; }
  .hv-none { color: var(--c-text-3); }
  .hv-seq, .hv-class, .hv-digest { color: var(--c-text-2); }
  .hv-reason { max-width: 100%; overflow-wrap: anywhere; color: var(--c-text-2); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  /* Two lines until a reader points at it or tabs to it; then the whole reason. */
  .hv-reason:hover, .hv-reason:focus-visible { -webkit-line-clamp: unset; line-clamp: none; }
  /* Who asked and the Agent chip share a line, so a row stays one line tall. */
  .hv-asked { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); min-width: 0; }
  /* A very long login (an issuer URL and subject) wraps inside its cell instead of running over the next one. */
  .hv-asked { overflow-wrap: anywhere; }
  .hv-asked > :global(*) { min-width: 0; max-width: 100%; }
  .hv-nowrap { white-space: nowrap; }
  .hv-mono { font-family: var(--font-mono); }
  .hv-unsigned { color: var(--c-text-2); }
  .hv-impact { color: var(--c-text-2); overflow-wrap: anywhere; }
  /* Cause, correlation and window side by side, wrapping on a narrow page. */
  .hv-filters { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--sp-2) var(--sp-3); }
  .hv-field { display: flex; flex-direction: column; gap: var(--sp-1); flex: 1 1 14rem; min-width: 0; max-width: 24rem; }
  .hv-field.hv-window { flex: 0 1 12rem; }
  .hv-deciders { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .hv-group { grid-column: 1 / -1; display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-3); padding-block-start: var(--sp-2); font-weight: var(--weight-semibold); overflow-wrap: anywhere; }
  .hv-group-source { font-weight: var(--weight-regular); }
  .hv-table :global(.hv-fold) { align-self: flex-start; white-space: nowrap; }
  .hv-run-more { background: var(--c-surface-inset); }
  .hv-undo-row td { background: var(--c-surface-inset); }
  .hv-undo-row:hover { background: none; }
  /* The tints are translucent, so on a hovered row a chip loses contrast; lay each on the surface. */
  .hv-table .badge-ok { background: linear-gradient(var(--c-ok-bg), var(--c-ok-bg)), var(--c-surface); }
  .hv-table .badge-err { background: linear-gradient(var(--c-err-bg), var(--c-err-bg)), var(--c-surface); }
  .hv-table .badge-info { background: linear-gradient(var(--c-info-bg), var(--c-info-bg)), var(--c-surface); }
  .hv-table .badge-neutral { background: linear-gradient(var(--c-neutral-bg), var(--c-neutral-bg)), var(--c-surface); }
  .state-box { display: flex; flex-direction: column; align-items: center; gap: var(--sp-2); padding: var(--sp-8) var(--sp-4); text-align: center; color: var(--c-text-3); }
  .state-box h2 { color: var(--c-text-2); }
</style>
