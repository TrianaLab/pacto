<script>
  import { keepEqual } from '../lib/keepEqual.ts';
  import { api } from '../lib/api.ts';
  import { serviceKeyName } from '../lib/entityLabels.ts';
  import { AUDIT_SECTION_OBJECTS } from '../lib/audit.ts';
  import AuditSection from '../components/AuditSection.svelte';
  import { fleetSourcesUrl, fleetEntityListUrl, fleetEntityUrl } from '../lib/router.ts';
  import { formatCount, plainIds } from '../lib/format.ts';
  import { formatDate, formatDateTime } from '../lib/dateFormat.ts';
  import { STATE_GLYPH, STATE_WORD } from '../lib/status.ts';
  import { clusterWord, clusterReason, CLUSTER_NAME_SOURCES, approvedWords } from '../lib/clusters.ts';
  import { linkWords } from '../lib/clusterLink.ts';
  import { findCluster, clusterState, namespaceRollup } from '../lib/clusterPage.ts';
  import { df } from '../lib/serviceCore.ts';
  import ListPage from '../components/ListPage.svelte';
  import FocusFigure from '../components/figure/FocusFigure.svelte';
  import Fold from '../components/Fold.svelte';
  import CardList from '../components/CardList.svelte';
  import TableToggle from '../components/TableToggle.svelte';
  import ClusterApprove from '../components/ClusterApprove.svelte';
  import ClusterCandidates from '../components/ClusterCandidates.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import CodeDrawer from '../components/CodeDrawer.svelte';

  // The cluster page (#600 P22): what Pacto sees in one cluster. Its channel to this
  // hub (live or down, since when) and the issuer models people are reviewed under,
  // the data sources that read it, the targets it hosts rolled up by namespace worst
  // first, and for a hub the candidate clusters and the members waiting for approval.
  // `name` is a cluster UID or a display name, as the snapshot lists it. Approving a
  // member signs a record as the person: the page hands them the command, it never
  // signs for them.
  let { name = '', refreshTick = 0 } = $props();

  let snap = $state(null);
  let joins = $state(undefined);
  let targets = $state(null);
  let error = $state(null);
  $effect(() => {
    void refreshTick;
    const ask = name;
    error = null;
    // meta.clusters and meta.sources come with every product read; sources is the smallest.
    api.fleetEntities({ kinds: ['source'], limit: 200 }).then((r) => { if (ask === name) snap = keepEqual(snap, r); }, (e) => { if (ask === name) error = e; });
    api.fleetClusters().then((j) => { if (ask === name) joins = keepEqual(joins, j); }, () => { if (ask === name) joins = null; });
  });
  const summary = $derived(findCluster(snap?.meta?.clusters, name));
  const join = $derived(findCluster(joins?.clusters, name));
  const uid = $derived(summary?.id || join?.uid || '');
  const label = $derived(summary?.name || join?.name || name);
  // A live tick re-asks in place: only another cluster clears the targets on screen (#600 P36d).
  let targetsOf = '';
  $effect(() => {
    const ask = uid;
    if (ask !== targetsOf) { targetsOf = ask; targets = null; }
    if (!ask) return;
    void refreshTick;
    api.fleetEntities({ kinds: ['target'], cluster: ask, sort: 'health', limit: 200 }).then((r) => { if (ask === uid) targets = keepEqual(targets, r); }, (e) => { if (ask === uid) targets = { error: e }; });
  });
  const isHub = $derived(!!uid && joins?.hub?.uid === uid);
  const state = $derived(summary ? clusterState(summary) : join?.state === 'pending' ? 'unknown' : 'unknown');
  const word = $derived(summary ? clusterWord(summary) : join ? `${join.state} member` : 'not listed');
  const sources = $derived((snap?.meta?.sources ?? []).filter((s) => s.cluster?.id && s.cluster.id === uid));
  const list = $derived(targets?.entities ?? []);
  const total = $derived(targets?.total ?? list.length);
  const auditOf = $derived.by(() => {
    const names = [...new Set(list.map((t) => (t.parentService ? serviceKeyName(t.parentService) : '')).filter(Boolean))];
    return names.length ? { objects: names.slice(0, AUDIT_SECTION_OBJECTS), total: names.length, label } : null;
  });
  const rollup = $derived(namespaceRollup(list));
  const link = $derived(summary?.link ?? null);
  const issuers = $derived(link?.issuers ?? []);
  const linkLine = $derived(summary ? linkWords(summary, join?.state === 'approved') : '');
  const candidates = $derived(isHub ? joins?.candidates ?? [] : (joins?.candidates ?? []).filter((c) => c.member?.uid === uid));
  const pendingJoin = $derived(join?.state === 'pending' ? join : null);

  const left = $derived({
    title: 'Reported by',
    nodes: [
      ...(link?.channel ? [{ label: isHub ? 'this hub' : 'member channel', sub: linkLine, tone: link.channel === 'live' ? 'ok' : 'err', edge: { label: link.channel, style: link.channel === 'live' ? 'obs' : 'broken' } }] : []),
      ...sources.map((s) => ({ label: s.id, sub: s.kind || 'data source', tone: s.status === 'available' ? 'ok' : s.status === 'unavailable' ? 'err' : 'warn', href: fleetEntityUrl('source', s.id), edge: { label: 'reads', style: s.status === 'available' ? 'obs' : 'stale' } })),
    ],
  });
  const HOSTS = 3;
  const right = $derived({
    title: 'Hosts',
    // Three hosts keep the figure and the Audit log on the first screen (#600 P37c); the
    // namespaces fold below lists every one.
    total: rollup.length,
    nodes: rollup.slice(0, HOSTS).map((r) => ({ label: r.namespace, sub: `${formatCount(r.total)} ${r.total === 1 ? 'target' : 'targets'}${r.counts.err ? ` · ${STATE_GLYPH.err} ${r.counts.err}` : ''}${r.counts.warn ? ` · ${STATE_GLYPH.warn} ${r.counts.warn}` : ''}${r.counts.unknown ? ` · ${STATE_GLYPH.unknown} ${r.counts.unknown}` : ''}`, tone: r.state, href: fleetEntityListUrl('target', { cluster: uid, scope: r.namespace }), edge: { label: 'runs' } })),
    moreHref: uid ? fleetEntityListUrl('target', { cluster: uid }) : '',
    moreWords: 'more namespaces in the table view',
  });
  const FIG_KEY = [
    { label: 'Live or read: observed', line: 'obs' },
    { label: 'Partial or stale read', line: 'stale' },
    { label: 'Channel down', line: 'broken' },
    { glyph: '✕', label: 'Not compliant targets in it', tone: 'err' },
    { glyph: '?', label: 'Unknown', tone: 'neutral' },
  ];
  const C = 'Fleet.ClusterSummary';
  const summaryText = $derived(`${summary ? clusterReason(summary) : 'The snapshot lists no cluster by this name.'} ${targets?.error ? 'Pacto could not list its targets, so what it hosts is unknown.' : `${formatCount(total)} ${total === 1 ? 'target' : 'targets'} in ${formatCount(rollup.length)} ${rollup.length === 1 ? 'namespace' : 'namespaces'}${list.length < total ? `, the ${formatCount(list.length)} least healthy shown` : ''}.`}`);
</script>

<ListPage view="fleet-cluster" title={label} asOf={snap?.meta?.asOf} state={summary || join ? state : ''} eyebrow={isHub ? 'Cluster · hub' : 'Cluster'}
  trail={[{ label: 'Data sources', href: fleetSourcesUrl() }, { label }]}>
  {#snippet headline()}
    {#if summary || join}
      <p class="cv-head" data-testid="cluster-headline" data-state={state} data-field={df(C, 'status', 'access')}><span aria-hidden="true">{STATE_GLYPH[state]}</span> {STATE_WORD[state]}: {word}. {summary ? clusterReason(summary) : join?.reason || ''}</p>
      <p class="cv-facts t-body-2" data-testid="cluster-facts" data-field={df(C, 'id', 'name', 'nameSource', 'asOf', 'producedBy.name', 'producedBy.offering', 'producedBy.revision')}>
        {#if summary?.nameSource}Name from {CLUSTER_NAME_SOURCES[summary.nameSource] ?? summary.nameSource}. {/if}
        uid <code title={uid}>{uid || 'not stated'}</code>{join ? `. ${approvedWords(join.state === 'approved' ? join : undefined).trim()}` : ''}
        {#if summary?.asOf}{' '}Last read <time datetime={summary.asOf}>{formatDateTime(summary.asOf)}</time>.{/if}
      </p>
    {/if}
  {/snippet}

  <!-- No declaration behind a cluster yet: the drawer says so (#600 P37c, one header action row). -->
  {#snippet tools()}<CodeDrawer title={label} cli="pacto cluster list" tool="pacto_fleet_clusters" />{/snippet}

  {#snippet figure()}
    <!-- The figure and the Audit log side by side where there is room, so both are on the first screen (#600 P37c). -->
    <div class="cv-lead">
      {#if summary || join}
        <div class="cv-fig" data-landmark="pacto-see" data-testid="cluster-figure">
          <FocusFigure id="cluster" question={`What does Pacto see in ${label}?`} summary={summaryText} key={FIG_KEY}
            center={{ label, sub: isHub ? 'hub' : word, tone: state }} {left} {right} />
        </div>
      {/if}
      <!-- The cluster's Audit log section: the services of the targets it runs (#600 amendment 2026-11-29). -->
      {#if snap}<div class="cv-audit"><AuditSection scope={auditOf} {refreshTick} mark /></div>{/if}
    </div>
  {/snippet}

  {#snippet folds()}
    {#if error && !snap}
      <EmptyState error title="Couldn’t read this cluster" message={error.message || 'The fleet API did not answer.'} />
    {:else if !snap}
      <EmptyState loading />
    {:else if !summary && !join}
      <EmptyState title={`No cluster ${name}`} message="It may have left this hub, or your permissions hide it. Data sources lists every cluster Pacto reads." />
    {:else}
      <Fold title="Channel and sign-in" id="channel" toc testid="cluster-channel" open={link?.channel && link.channel !== 'live'} meta={link?.channel ? `${link.channel}${link.since ? ` since ${formatDate(link.since)}` : ''}` : isHub ? 'this hub' : 'no live channel'}>
        <p class="cv-facts t-body-2" data-testid="cluster-channel-line" data-field={df(C, 'link.channel', 'link.since')}>
          {#if link?.channel === 'live'}<span aria-hidden="true">{STATE_GLYPH.ok}</span> Live{link.since ? ` since ${formatDate(link.since)}` : ''}.
          {:else if link?.channel}<span aria-hidden="true">{STATE_GLYPH.err}</span> Down{link.since ? ` since ${formatDate(link.since)}` : ''}: reviews here wait until the member dials again.
          {:else if isHub}This is the hub: people are reviewed here directly.
          {:else}<span aria-hidden="true">{STATE_GLYPH.unknown}</span> No live channel to this hub, so signed-in people are not reviewed there.{/if}
        </p>
        {#if issuers.length}
          <ul class="cv-cards" data-testid="cluster-issuers" data-field={df(C, 'link.issuers')}>
            {#each issuers as m, i (i)}
              <li class="cv-card">
                <bdi class="cv-mono" title={m.issuer}>{m.issuer}</bdi>
                <span>{m.model === 'shared-issuer' ? 'Shared issuer: its tokens are accepted' : m.model === 'group-mapping' ? `Group mapping ${m.mapping || ''}` : 'Issuer not accepted, no mapping approved'}</span>
                {#if m.mappedBy}<span class="t-meta">approved by {m.mappedBy}{m.mappedAt ? ` on ${formatDate(m.mappedAt)}` : ''}</span>{/if}
              </li>
            {/each}
          </ul>
        {/if}
      </Fold>

      <Fold title="Data sources" id="sources" toc testid="cluster-sources" meta={formatCount(sources.length)}>
        {#if sources.length}
          <ul class="cv-cards">
            {#each sources as s (s.id)}
              <li class="cv-card"><a href={fleetEntityUrl('source', s.id)} title={s.id}><bdi>{plainIds(s.id)}</bdi></a><span class="t-meta">{s.kind}{s.status ? ` · ${s.status}` : ''}{s.lastSuccessfulSync ? ` · last read ${formatDate(s.lastSuccessfulSync)}` : ''}</span></li>
            {/each}
          </ul>
        {:else}
          <p class="t-body-2">No data source in this snapshot names this cluster{snap.meta?.sourcesTruncated ? '; the list of sources was cut short, so one may be missing' : ''}.</p>
        {/if}
      </Fold>

      <Fold title="Targets by namespace" id="targets" toc open testid="cluster-namespaces" meta={`${formatCount(total)} ${total === 1 ? 'target' : 'targets'}`}>
        {#if summary?.targets != null}<p class="t-meta" data-field={df(C, 'targets')}>The snapshot counts {formatCount(summary.targets)} {summary.targets === 1 ? 'target' : 'targets'} you may read here.</p>{/if}
        {#if targets?.error}
          <p class="t-body-2" role="alert">Pacto could not list the targets in this cluster: {targets.error.message || String(targets.error)}</p>
        {:else}
          <CardList items={rollup} key={(r) => r.namespace} label="Namespaces, worst first" noun="namespaces" empty="No target observed in this cluster." testid="cluster-namespace-list">
            {#snippet card(r)}
              <a class="cv-ns" href={fleetEntityListUrl('target', { cluster: uid, scope: r.namespace })} data-state={r.state}><span aria-hidden="true">{STATE_GLYPH[r.state]}</span> <bdi>{r.namespace}</bdi></a>
              <span class="t-meta">{formatCount(r.total)} {r.total === 1 ? 'target' : 'targets'}{r.counts.err ? `, ${r.counts.err} not compliant` : ''}{r.counts.warn ? `, ${r.counts.warn} with warnings` : ''}{r.counts.unknown ? `, ${r.counts.unknown} unknown` : ''}</span>
            {/snippet}
          </CardList>
          {#if list.length < total}<p class="t-meta">Rolled up from the {formatCount(list.length)} least healthy targets; <a href={fleetEntityListUrl('target', { cluster: uid })}>every target in this cluster</a>.</p>{/if}
        {/if}
      </Fold>

      {#if pendingJoin || candidates.length}
        <Fold title="Joining" id="joining" toc open testid="cluster-joining" meta={pendingJoin ? 'waiting for approval' : `${formatCount(candidates.length)} candidates`}>
          {#if pendingJoin}
            <p class="t-body-2">Asked to join{pendingJoin.reason ? `: ${pendingJoin.reason}` : ''}.</p>
            {#if joins?.canApprove && pendingJoin.keyID}<ClusterApprove uid={pendingJoin.uid} keyID={pendingJoin.keyID} name={pendingJoin.name} registry={joins.repository} />
            {:else}<p class="t-meta">Only a person the owner policy names approves a member.</p>{/if}
          {/if}
          {#if candidates.length}<ClusterCandidates {candidates} asOf={joins?.candidatesAsOf} completeness={joins?.candidatesCompleteness} />{/if}
        </Fold>
      {/if}
    {/if}
  {/snippet}

  {#snippet table()}
    {#if rollup.length}
      <TableToggle count={rollup.length}>
        <div class="data-scroll"><table class="data-table">
          <caption class="visually-hidden">Targets by namespace</caption>
          <thead><tr><th scope="col">Namespace</th><th scope="col">Targets</th><th scope="col">Not compliant</th><th scope="col">Warnings</th><th scope="col">Unknown</th></tr></thead>
          <tbody>{#each rollup as r (r.namespace)}<tr><td data-label="Namespace"><bdi>{r.namespace}</bdi></td><td data-label="Targets">{r.total}</td><td data-label="Not compliant">{r.counts.err}</td><td data-label="Warnings">{r.counts.warn}</td><td data-label="Unknown">{r.counts.unknown}</td></tr>{/each}</tbody>
        </table></div>
      </TableToggle>
    {/if}
  {/snippet}
</ListPage>

<style>
  .cv-lead { display: flex; flex-wrap: wrap; gap: var(--sp-4); align-items: flex-start; min-inline-size: 0; }
  .cv-fig { flex: 2 1 36rem; min-inline-size: 0; }
  .cv-audit { flex: 1 1 18rem; min-inline-size: 0; }
  .cv-head { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
  .cv-head[data-state='err'] { color: var(--c-err); }
  .cv-head[data-state='warn'] { color: var(--c-warn); }
  .cv-facts { margin: 0; color: var(--c-text-2); overflow-wrap: anywhere; }
  .cv-cards { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
  .cv-card { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); min-inline-size: 0; overflow-wrap: anywhere; }
  .cv-mono { font-family: var(--font-mono, monospace); font-size: var(--text-sm); overflow-wrap: anywhere; }
  .cv-ns { overflow-wrap: anywhere; }
  .cv-ns[data-state='err'] > span { color: var(--c-err); }
  .cv-ns[data-state='warn'] > span { color: var(--c-warn); }
</style>
