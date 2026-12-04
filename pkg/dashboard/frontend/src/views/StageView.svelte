<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { keepEqual } from '../lib/keepEqual.ts';
  import { stableKeys } from '../lib/stableKeys.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryEnvironmentsUrl, deliveryInboxUrl, deliveryStageUrl, fleetEntityUrl, fleetEntityListUrl, hashForHref } from '../lib/router.ts';
  import { shortDigest, shortDigests, typeLabel, versionLabel, timeLabel, decisionLabel, applierLine, serverNow } from '../lib/delivery.ts';
  import { formatCount } from '../lib/format.ts';
  import { STATE_GLYPH, complianceState } from '../lib/status.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { urlInt } from '../lib/paging.ts';
  import { df } from '../lib/serviceCore.ts';
  import { clusterPrefix, clusterTitle } from '../lib/clusters.ts';
  import { serviceKeyOf, stageHeadline, flowOf } from '../lib/stagePage.ts';
  import ListPage from '../components/ListPage.svelte';
  import FocusFigure from '../components/figure/FocusFigure.svelte';
  import Fold from '../components/Fold.svelte';
  import Pager from '../components/Pager.svelte';
  import TableToggle from '../components/TableToggle.svelte';
  import RecordPanel from '../components/RecordPanel.svelte';
  import BlamePanel from '../components/BlamePanel.svelte';
  import UndoPanel from '../components/UndoPanel.svelte';
  import MemberPlacement from '../components/MemberPlacement.svelte';
  import ProvenanceMark from '../components/ProvenanceMark.svelte';
  import Person from '../components/Person.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import AuditSection from '../components/AuditSection.svelte';

  // The Stage page (#600 P22): what flows into one environment of one service and where
  // it goes. The figure draws the Stages that feed it and the ones it feeds from the
  // service's promotion graph (never name order), and the targets it places. The
  // headline comes from the status of those targets, so a Stage with a NonCompliant
  // target never reads compliant everywhere. Recent changes follow newest first, paged
  // on the server with their dates; an approval opens its signed record. Every read
  // runs as the caller, so a Stage the caller may not read is not shown.
  let { namespace = '', name = '', refreshTick = 0, miraURL = '' } = $props();
  const H = 'StageHistory';
  const PER = 20;

  const offset = $derived(urlInt(hashParam('offset')));
  const limit = $derived(urlInt(hashParam('limit')) || PER);
  const question = $derived(`${namespace}/${name}@@${offset}@@${limit}`);
  const loader = createProductLoader(() => api.deliveryHistory(namespace, name, { offset: offset || undefined, limit }));
  $effect(() => { loader.sync(`${question}@@${refreshTick}`, question, `${namespace}/${name}`); });
  onDestroy(() => loader.destroy());
  const answer = $derived(loader.answer(question, `${namespace}/${name}`));
  const data = $derived(answer.data);
  const h = $derived(data?.histories?.[0] ?? null);
  const st = $derived(h?.stage ?? null);
  const env = $derived(st?.environment || name);
  const svc = $derived(st?.service?.name || '');
  const dom = $derived(st?.service?.domain || '');
  const self = $derived(`${namespace}/${name}`);

  // The service's promotion graph, its Stage row (upstream, applier, members) and the
  // targets the Stage places, read once the Stage names its service.
  // A live tick re-asks in place: only another question clears what is on screen, and
  // an equal answer keeps the same objects (#600 P36d).
  let board = $state.raw(null);
  let placed = $state.raw(null);
  let asked = '';
  $effect(() => {
    const ask = { svc, dom, env };
    const key = `${svc}@@${dom}@@${env}`;
    if (key !== asked) { asked = key; board = null; placed = null; }
    if (!ask.svc) return;
    void refreshTick;
    api.deliveryEnvironments({ service: ask.svc, domain: ask.dom || undefined, limit: 200 }).then(
      (r) => { if (ask.svc === svc) board = keepEqual(board, { data: r }); }, (e) => { if (ask.svc === svc) board = keepEqual(board, { error: e }); });
    api.fleetEntities({ kinds: ['target'], environment: ask.env, service: serviceKeyOf(ask.dom, ask.svc), sort: 'health', limit: 50 }).then(
      (r) => { if (ask.svc === svc) placed = keepEqual(placed, { data: r }); }, (e) => { if (ask.svc === svc) placed = keepEqual(placed, { error: e }); });
  });
  const row = $derived((board?.data?.environments ?? []).find((r) => r.namespace === namespace && r.stage === name) ?? null);
  const flow = $derived(flowOf(board?.data?.promotion?.edges, self));
  const targets = $derived(placed?.data?.entities ?? []);
  const targetsTotal = $derived(placed?.data?.total ?? targets.length);

  const entries = $derived(h?.entries ?? []);
  // Keyed by what each change is: a new one in front keeps an open row open.
  const entryKeys = $derived(stableKeys(entries, (en) => `${en.seq ?? ''}/${en.record ?? ''}/${en.operation ?? ''}`));
  const held = $derived(entries.filter((e) => e.phase === 'Held').length);
  const version = $derived(versionLabel(st?.pointer, data?.versions));
  const verdict = $derived(stageHeadline({
    frozen: st?.frozen, frozenReason: st?.frozenReason, held, version,
    targets: targets.map((t) => ({ key: t.key, label: t.label, status: t.status, stale: t.stale })),
    complete: !!placed?.data && placed.data.meta?.completeness === 'complete' && targets.length >= targetsTotal,
  }));

  const stageNode = (ref) => {
    const [ns, ...rest] = ref.split('/');
    const n = rest.join('/');
    const b = (board?.data?.environments ?? []).find((r) => r.namespace === ns && r.stage === n);
    return { label: b?.environment || n, sub: `${ns}/${n}${b?.version ? ` · ${b.version}` : ''}`, tone: 'neutral', href: deliveryStageUrl(ns, n) };
  };
  const upstream = $derived(row?.upstream ?? null);
  const left = $derived({
    title: 'Comes from',
    nodes: flow.from.length
      ? flow.from.map((r) => ({ ...stageNode(r), edge: { label: 'promotes' } }))
      : upstream?.repository || upstream?.stream
        ? [{ label: upstream.repository || upstream.stream, sub: upstream.kind || 'artifact feed', tone: upstream.problem ? 'warn' : 'neutral', edge: { label: 'publishes' } }]
        : [{ label: 'Source not read', sub: board?.error ? 'Pacto could not read the promotion graph' : 'no upstream named', tone: 'unknown', edge: { label: 'unknown', style: 'broken' } }],
  });
  const right = $derived({
    title: 'Goes to',
    nodes: [
      ...flow.to.map((r) => ({ ...stageNode(r), edge: { label: 'promotes' } })),
      ...targets.map((t) => ({ label: t.label || t.key, sub: t.status || 'Unknown', tone: t.stale ? 'unknown' : complianceState(t.status), href: t.href ? hashForHref(t.href) : fleetEntityUrl('target', t.key), edge: { label: t.stale ? 'stale' : 'places', style: t.stale ? 'stale' : 'obs' } })),
    ],
    total: flow.to.length + targetsTotal,
    moreHref: svc ? fleetEntityListUrl('target', { service: serviceKeyOf(dom, svc), environment: env }) : '',
    moreWords: 'more placed targets',
  });
  const FIG_KEY = [
    { label: 'Promotes or places: observed', line: 'obs' },
    { label: 'Stale: the last read is old', line: 'stale' },
    { label: 'Not read', line: 'broken' },
    { glyph: '✕', label: 'Not compliant', tone: 'err' },
    { glyph: '?', label: 'Unknown', tone: 'neutral' },
  ];
  const applier = $derived(row ? applierLine(row.applier, serverNow(board?.data?.asOf), row.ready) : null);

  // The record a reader opened (record=<id> in the URL), one at a time.
  const recordId = $derived(hashParam('record'));
  // Who put the running version here (blame=1) and how to undo one change (undo=<operation>), one at a time.
  const blameOpen = $derived(hashParam('blame') === '1');
  const undoOp = $derived(hashParam('undo'));
  const deciders = (en) => (en.approvals ?? []).filter((a) => a.by);
  const outcomeState = (en) => (en.phase === 'Held' ? 'warn' : /fail|refus|roll/i.test(`${en.outcome} ${en.phase}`) ? 'err' : /succe|verif|appl/i.test(`${en.outcome} ${en.phase}`) ? 'ok' : 'unknown');
  const when = (en) => en.finished || en.applied || en.since || '';
  const page = $derived(h?.entriesPage ?? null);
  const href = (o, l) => hashHref({ offset: o || null, limit: l === PER ? null : l, record: null });
  const problems = $derived((h?.problems ?? []).length + (h?.unreadable ?? []).length);

  // The 24-hour timeline: one bar per slice, its height the lines in it.
  const bucketTotal = (b) => ['released', 'failed', 'held', 'missing', 'unverified', 'acceptedUnknown', 'other'].reduce((a, k) => a + (Number(b?.[k]) || 0), 0);
  const tlMax = $derived(Math.max(1, ...(h?.timeline?.buckets ?? []).map(bucketTotal)));
  const tlWords = $derived(h?.timeline ? `${formatCount(bucketTotal(h.timeline.totals))} changes from ${timeLabel(h.timeline.start)} to ${timeLabel(h.timeline.end)}${h.timeline.untimed ? `, ${formatCount(h.timeline.untimed)} with no time` : ''}` : '');

  const ENTRY_FIELDS = df(H, ...['actor', 'actorClass', 'actorClassifiedBy', 'applied', 'approvals', 'cause', 'correlationID', 'finished', 'from', 'impact', 'kind', 'operation', 'operationUID', 'outcome', 'phase', 'pointer', 'reason', 'record', 'seq', 'since', 'to', 'type', 'unverifiedRecord', 'verification'].map((f) => `entries[].${f}`));
</script>

<ListPage view="delivery-stage" title={svc ? `${svc} → ${env}` : `${namespace}/${name}`} asOf={h?.asOf || data?.asOf} state={h ? verdict.state : ''}
  eyebrow="Stage" trail={[{ label: 'Delivery', href: deliveryInboxUrl() }, { label: 'Environments', href: deliveryEnvironmentsUrl(svc ? { service: svc, domain: dom || undefined } : {}) }, { label: self }]}>
  {#snippet headline()}
    {#if h}
      <p class="sv-head" data-testid="stage-headline" data-state={verdict.state}><span aria-hidden="true">{STATE_GLYPH[verdict.state]}</span> {verdict.text}</p>
      <p class="sv-facts t-body-2" data-field={df(H, 'namespace', 'stage.name', 'stage.environment', 'stage.service', 'stage.serviceFrom', 'stage.pointer', 'head', 'source', 'completeness', 'asOf', 'verified', 'note', 'cluster')}>
        Points at <bdi data-format="short" title={st?.pointer}>{version || 'nothing yet'}</bdi>{h.head && h.head !== st?.pointer ? `; newest record ${versionLabel(h.head, data?.versions)}` : ''}.
        {h.source === 'records' ? (h.verified ? 'From signed records, every signature verified' : 'From records, signatures not verified') : 'From the changes still in the cluster, never the whole story'}{h.completeness === 'complete' ? '.' : ', partial.'}
        {#if clusterPrefix(h.cluster, data?.clusters)}<span title={clusterTitle(h.cluster, data?.clusters)}>In cluster {clusterPrefix(h.cluster, data?.clusters).slice(0, -3)}.</span>{/if}
        {#if st?.serviceFrom}Service read from {st.serviceFrom}.{/if}
        {#if h.note}{h.note}{/if}
        {#if st?.pointer}<a class="sv-rec" href={hashHref({ blame: blameOpen ? null : '1', undo: null, record: null })} aria-expanded={blameOpen} data-testid="stage-blame-link">{blameOpen ? 'Close who put it here' : 'Who put it here'}</a>{/if}
      </p>
      {#if blameOpen}
        <BlamePanel {namespace} stage={name} {miraURL} onClose={() => (location.hash = hashHref({ blame: null }))} />
      {/if}
      {#if st?.frozen || st?.autoHold}
        <p class="sv-mark t-body-2" data-testid="stage-paused" data-field={df(H, 'stage.frozen', 'stage.frozenReason', 'stage.autoHold')}>
          <span aria-hidden="true">{STATE_GLYPH.warn}</span> {st.frozen ? 'Frozen' : 'Holds every change for a person'}
          <ProvenanceMark label={st.frozen ? 'Why this Stage is frozen' : 'Why this Stage holds changes'} text={st.frozen ? st.frozenReason || 'No reason recorded.' : 'Its policy holds every change until a person approves it.'} />
        </p>
      {/if}
      {#if st?.unplannedChange}
        <p class="sv-facts t-body-2" data-field={df(H, 'stage.unplannedChange')}>Changed without a plan: {st.unplannedChange.manager} edited {st.unplannedChange.workload} at {timeLabel(st.unplannedChange.at)}.</p>
      {/if}
      {#if st?.verified?.length || st?.failedDigests?.length || st?.lastCheck}
        <p class="sv-facts t-body-2" data-field={df(H, 'stage.verified', 'stage.failedDigests', 'stage.lastCheck')}>
          {formatCount(st.verified?.length ?? 0)} verified {(st.verified?.length ?? 0) === 1 ? 'digest' : 'digests'}{st.failedDigests?.length ? `, ${formatCount(st.failedDigests.length)} failed` : ''}{st.lastCheck?.at ? `; last checked ${timeLabel(st.lastCheck.at)}` : ''}.
        </p>
      {/if}
      {#if applier}
        <p class="sv-facts t-body-2" data-testid="stage-applier">Applier: <bdi>{applier.display}</bdi>{applier.problem ? `, ${applier.problem}` : ''}{#if applier.values}, values <bdi>{applier.values}</bdi> <ProvenanceMark label="Where Pacto read the values file" text={applier.valuesTitle} />{/if}{applier.asOf ? ` (${applier.asOf})` : ''}</p>
      {/if}
    {/if}
  {/snippet}

  {#snippet figure()}
    {#if h}
      <div data-testid="stage-figure">
        <FocusFigure id="stage" question={`What flows into ${env}, and where does it go?`}
          summary={`${verdict.text} ${flow.from.length ? `Fed by ${flow.from.length} ${flow.from.length === 1 ? 'Stage' : 'Stages'}.` : ''} ${placed?.error ? 'Pacto could not read the placed targets, so where it runs is unknown.' : `${formatCount(targetsTotal)} placed ${targetsTotal === 1 ? 'target' : 'targets'}.`}`}
          key={FIG_KEY} center={{ label: svc ? `${svc} → ${env}` : self, sub: version || 'no version yet', tone: verdict.state }} {left} {right} />
      </div>
    {/if}
  {/snippet}

  {#snippet folds()}
    {#if loader.error && !h}
      <EmptyState error title="Couldn’t read this Stage" message={loader.error.message || 'The delivery API did not answer.'} onRetry={() => loader.refresh()} />
    {:else if !h}
      <EmptyState loading={!data} title={data ? 'No Stage you can see by this name' : ''} message={data ? 'It may have been removed, or your permissions hide it.' : ''} />
    {:else}
      <Fold title="Recent changes" id="history" toc open testid="stage-history" meta={`${formatCount(page?.total ?? entries.length)} ${(page?.total ?? entries.length) === 1 ? 'change' : 'changes'}`}>
        {#if h.timeline?.buckets?.length}
          <div class="sv-tl" role="img" aria-label={tlWords} title={tlWords} data-testid="stage-timeline" data-field={df(H, 'timeline.buckets', 'timeline.start', 'timeline.end', 'timeline.totals', 'timeline.untimed')}>
            {#each h.timeline.buckets as b, i (i)}{@const n = bucketTotal(b)}<span class="sv-tl-b" class:sv-tl-bad={(b.failed ?? 0) + (b.missing ?? 0) > 0} style:block-size={`${Math.max(n ? 12 : 2, Math.round((n / tlMax) * 100))}%`}></span>{/each}
          </div>
          <p class="t-meta sv-facts">{tlWords}</p>
        {/if}
        {#if !entries.length}
          <p class="t-body-2">No change on record yet.</p>
        {:else}
          <ol class="sv-list" data-testid="stage-changes" data-field="{ENTRY_FIELDS} {df(H, 'entriesPage.total', 'entriesPage.offset', 'entriesPage.limit', 'entriesPage.nextOffset')}">
            {#each entries as en, i (entryKeys[i])}
              {@const s = outcomeState(en)}
              {@const undo = en.operation ? h.undoOffers?.[en.operation] : undefined}
              <li class="sv-card" data-state={s}>
                <span class="sv-when">{when(en) ? timeLabel(when(en)) : 'time not recorded'}</span>
                <span class="sv-what"><strong>{typeLabel(en.type)}</strong> {versionLabel(en.from, data?.versions) || '–'} → {versionLabel(en.to, data?.versions) || '–'}</span>
                <span class="sv-out"><span aria-hidden="true">{STATE_GLYPH[s]}</span> {(en.outcome || en.phase || 'not known').toLowerCase()}</span>
                <span class="sv-by">
                  {#if deciders(en).length}{#each deciders(en) as a, j (j)}<Person user={a.by} people={data.people} link /> {decisionLabel(a.decision)}{j < deciders(en).length - 1 ? ', ' : ''}{/each}
                  {:else if en.phase === 'Held'}waiting for a person{:else}{en.actorClass === 'human' ? 'the person who asked' : 'automatic'}{/if}
                </span>
                {#if en.reason}<span class="sv-reason">{en.reason}</span>{/if}
                {#if undo}
                  <span class="sv-reason" data-field={df(H, 'undoOffers{}.action', 'undoOffers{}.available', 'undoOffers{}.operation', 'undoOffers{}.reason', 'undoOffers{}.to')}>{undo.available ? `Undo available${undo.to ? `, back to ${versionLabel(undo.to, data?.versions)}` : ''}` : `No undo: ${shortDigests(undo.reason)}`}</span>
                  {#if undo.available}<a class="sv-rec" href={hashHref({ undo: undoOp === en.operation ? null : en.operation, blame: null, record: null })} aria-expanded={undoOp === en.operation} data-testid="stage-undo-link">{undoOp === en.operation ? 'Close the undo' : 'How to undo'}<span class="visually-hidden">{' '}{en.operation}</span></a>{/if}
                {/if}
                {#if en.record}
                  <a class="sv-rec" href={hashHref({ record: recordId === en.record ? null : en.record })} aria-expanded={recordId === en.record}>{recordId === en.record ? 'Close the record' : 'Read the signed record'}<span class="visually-hidden">{' '}{en.record}</span></a>
                {:else if en.unverifiedRecord}<span class="sv-reason">Recorded, not verified</span>{/if}
                {#if undo?.available && undoOp === en.operation}
                  <div class="sv-panel"><UndoPanel {namespace} stage={name} name={en.operation} {miraURL} onClose={() => (location.hash = hashHref({ undo: null }))} /></div>
                {/if}
                {#if en.record && recordId === en.record}
                  <div class="sv-panel"><RecordPanel {namespace} stage={name} id={en.record} {miraURL} onClose={() => (location.hash = hashHref({ record: null }))} /></div>
                {/if}
              </li>
            {/each}
          </ol>
          {#if page}<Pager {page} {href} noun="changes" count={entries.length} testid="stage-pager" />{/if}
        {/if}
      </Fold>

      {#if problems || (h.problemCount ?? 0) || (h.unreadableCount ?? 0)}
        <Fold title="Record problems" id="problems" toc open testid="stage-problems" meta={formatCount((h.problemCount ?? 0) + (h.unreadableCount ?? 0))}>
          <ul class="sv-plain" data-field={df(H, 'problems', 'problemCount', 'unreadable', 'unreadableCount')}>
            {#each h.problems ?? [] as p, i (i)}<li><span aria-hidden="true">{STATE_GLYPH.warn}</span> {p}</li>{/each}
            {#each h.unreadable ?? [] as u, i (i)}<li><span aria-hidden="true">{STATE_GLYPH.unknown}</span> Unreadable: <bdi>{u}</bdi></li>{/each}
          </ul>
        </Fold>
      {/if}

      {#if svc && board?.data?.members?.length}
        <Fold title="Members" id="members" toc testid="stage-members" meta={`${formatCount(board.data.members.length)} ${board.data.members.length === 1 ? 'environment' : 'environments'}`}>
          <MemberPlacement plans={board.data.members.filter((p) => p.environment === env)} service={svc} />
        </Fold>
      {/if}
    {/if}
    <!-- The Stage's Audit log section: its service's events (#600 amendment 2026-11-29). -->
    <AuditSection scope={svc ? { objects: [svc], total: 1, label: svc } : null} {refreshTick} />
  {/snippet}

  {#snippet table()}
    {#if entries.length}
      <TableToggle count={entries.length}>
        <div class="data-scroll"><table class="data-table">
          <caption class="visually-hidden">Changes on this page</caption>
          <thead><tr><th scope="col">When</th><th scope="col">Change</th><th scope="col">Outcome</th><th scope="col">Record</th></tr></thead>
          <tbody>{#each entries as en, i (i)}<tr><td data-label="When">{when(en) ? timeLabel(when(en)) : '–'}</td><td data-label="Change">{typeLabel(en.type)} {versionLabel(en.from, data?.versions)} → {versionLabel(en.to, data?.versions)}</td><td data-label="Outcome">{en.outcome || en.phase}</td><td data-label="Record"><code title={en.record || en.unverifiedRecord || ''}>{shortDigest(en.record || en.unverifiedRecord || '') || '–'}</code></td></tr>{/each}</tbody>
        </table></div>
      </TableToggle>
    {/if}
  {/snippet}
</ListPage>

<style>
  .sv-head { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
  .sv-head[data-state='err'] { color: var(--c-err); }
  .sv-head[data-state='warn'] { color: var(--c-warn); }
  .sv-facts, .sv-mark { margin: 0; color: var(--c-text-2); overflow-wrap: anywhere; }
  .sv-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .sv-card { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); align-items: baseline; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); min-inline-size: 0; overflow-wrap: anywhere; }
  .sv-card[data-state='err'] .sv-out { color: var(--c-err); }
  .sv-card[data-state='warn'] .sv-out { color: var(--c-warn); }
  .sv-when { color: var(--c-text-3); font-size: var(--text-sm); font-variant-numeric: tabular-nums; }
  .sv-reason, .sv-by { font-size: var(--text-sm); color: var(--c-text-2); }
  .sv-rec { font-size: var(--text-sm); min-block-size: var(--touch-min); display: inline-flex; align-items: center; }
  .sv-panel { flex-basis: 100%; min-inline-size: 0; }
  .sv-tl { display: flex; align-items: flex-end; gap: 2px; block-size: 2.5rem; min-inline-size: 0; }
  .sv-tl-b { flex: 1 1 0; min-inline-size: 2px; background: var(--c-text-3); border-radius: var(--radius-xs); }
  .sv-tl-bad { background: var(--c-err); }
  .sv-plain { margin: 0; padding-inline-start: var(--sp-4); }
</style>
