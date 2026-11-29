<script>
  import { keepEqual } from '../../lib/keepEqual.ts';
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.ts';
  import { fleetAttentionUrl, fleetEntityUrl, fleetEntityListUrl, deliveryChangeUrl, fleetServicesUrl } from '../../lib/router.ts';
  import { attentionCategoryLabel } from '../../lib/entityLabels.ts';
  import { hashParam, hashHref } from '../../lib/hashQuery.svelte.ts';
  import { STATE_GLYPH, STATE_WORD, worstState, complianceState } from '../../lib/status.ts';
  import { formatCount, countOf, statusLabel } from '../../lib/format.ts';
  import { df } from '../../lib/serviceCore.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import SeverityBadge from '../../components/SeverityBadge.svelte';
  import PreviewSection from '../../components/PreviewSection.svelte';
  import EntityRefList from '../../components/EntityRefList.svelte';
  import PostureBars from '../../components/viz/PostureBars.svelte';
  import ScopeHealth from '../../components/ScopeHealth.svelte';
  import StatusStrip from '../../components/StatusStrip.svelte';
  import TeamCard from '../../components/TeamCard.svelte';
  import FocusFigure from '../../components/figure/FocusFigure.svelte';
  import CardList from '../../components/CardList.svelte';
  import SegFilter from '../../components/SegFilter.svelte';
  import Fold from '../../components/Fold.svelte';
  import TableToggle from '../../components/TableToggle.svelte';
  import EmptyState from '../../components/EmptyState.svelte';

  // The owner page (#600 P23, problem 17): the team first. Its status strip, the Team
  // card (members from real sources only) beside "Who relies on <team>, and whom does
  // it rely on?", then what needs it, what waits on it and every service it owns as
  // cards, paged on the server. The estate's posture, its revisions and where it runs
  // sit under More details. The owner key travels as `ownerKey`, the exact filter: the
  // free-text `owner` search would also match `team-a-platform` for `team-a`.
  let { detail, refreshTick = 0 } = $props();
  const O = 'ProductOwnerDetail';
  const T = 'TeamAnswer';
  const S = 'Fleet.EntityStatus';
  const PER = 24;
  // Four teams a side keep the figure under the density bound; the rest are in its table view.
  const SIDE = 4;
  const d = $derived(detail.owner ?? {});
  const sum = $derived(d.summary ?? {});
  const es = $derived(detail.entityStatus ?? null);
  const owner = $derived(detail.entity?.key || detail.entity?.label || '');
  const name = $derived(detail.entity?.label || owner);
  const attnHref = $derived(fleetAttentionUrl({ ownerKey: owner }));
  const attentionUrl = $derived((category, extra = {}) => fleetAttentionUrl({ ownerKey: owner, category, ...extra }));

  // The team composition: members, contacts, approval rights, held changes and relations.
  let team = $state(null);
  let teamError = $state(null);
  $effect(() => {
    void refreshTick;
    const ask = owner;
    if (!ask) return;
    untrack(() => { teamError = null; });
    api.fleetTeam(ask).then((t) => { if (ask === owner) team = keepEqual(team, t); }, (e) => { if (ask === owner) teamError = e; });
  });

  // Every service it owns: find, Show and Group in the URL, paged on the server.
  const tq = $derived(hashParam('tq'));
  const ts = $derived(hashParam('ts'));
  const tg = $derived(hashParam('tg'));
  const off = $derived(Number(hashParam('soffset')) || 0);
  let svcs = $state(null);
  let svcAsk = '';
  $effect(() => {
    void refreshTick;
    const q = { kinds: ['service'], ownerKey: owner, text: tq || undefined, status: ts === 'problems' ? 'NonCompliant' : undefined,
      declaration: ts === 'inferred' ? 'inferred' : undefined, sort: tg === 'state' ? 'health' : 'name', offset: off || undefined, limit: PER };
    if (!owner) return;
    const key = (svcAsk = JSON.stringify(q));
    api.fleetEntities(q).then((r) => { if (key === svcAsk) svcs = keepEqual(svcs, r); }, (e) => { if (key === svcAsk) svcs = { error: e }; });
  });
  const svcPage = $derived(svcs && !svcs.error ? { total: svcs.total ?? 0, offset: svcs.offset ?? off, limit: PER } : null);
  const svcGroup = $derived(tg === 'state' ? (r) => statusLabel(r.status) : (r) => r.businessDomain || 'No domain');

  // Who relies on the team and whom it relies on: the teams on each side, with the
  // dependencies between them. A side holding services no one owns names that, never a team.
  const rel = $derived(team?.relations ?? null);
  const sideNode = (l) => ({ label: l.label, sub: countOf(l.dependencies, 'dependency', 'dependencies'), tone: l.owner ? 'neutral' : 'unknown', href: l.owner ? fleetEntityUrl('owner', l.owner) : '' });
  const worst = $derived(es ? worstState(es) : 'unknown');
  const figSummary = $derived(rel
    ? `${rel.callers.length ? `${countOf(rel.callers.length, 'team')} call ${name}` : `No team you may see calls ${name}`}; ${rel.callees.length ? `it depends on ${countOf(rel.callees.length, 'team')}` : 'it depends on no other team'}.`
    : teamError ? `Pacto could not read who relies on ${name}, so it is unknown.` : `Reading who relies on ${name}…`);
  const FIG_KEY = [
    { label: 'Calls between the teams’ services, declared or observed', line: 'obs' },
    { glyph: '?', label: 'Services with no identified owner', tone: 'neutral' },
  ];

  const byState = $derived(es?.services ?? null);
  const pending = $derived(team?.pending ?? []);
</script>

<div class="owner-entity">
  <div data-field={df(S, 'parts[].count')}><StatusStrip status={es} /></div>
  {#if byState}
    <p class="oe-states t-body-2" data-testid="owner-states" data-field={df(S, 'services.err', 'services.warn', 'services.ok', 'services.unknown')}>
      {#each ['err', 'warn', 'unknown', 'ok'] as st (st)}
        {#if byState[st]}<a href={st === 'err' || st === 'warn' ? fleetAttentionUrl({ ownerKey: owner, severity: st === 'err' ? 'error' : 'warning' }) : fleetServicesUrl({ ownerKey: owner })} data-state={st}><span aria-hidden="true">{STATE_GLYPH[st]}</span> {countOf(byState[st], 'service')} {STATE_WORD[st].toLowerCase()}</a>{/if}
      {/each}
    </p>
  {/if}

  <div class="oe-lead">
    {#if team}
      <TeamCard {team} />
    {:else if teamError}
      <EmptyState error title="Couldn’t read this team" message={teamError.message || 'The dashboard API did not answer.'} />
    {:else}
      <EmptyState loading />
    {/if}
    <div data-testid="owner-relations" data-field={df(T, 'relations.callers', 'relations.callees')}>
      <FocusFigure id="owner-rel" question={`Who relies on ${name}, and whom does it rely on?`} summary={figSummary} key={FIG_KEY}
        center={{ label: name, sub: countOf(sum.services ?? 0, 'service'), tone: worst, kind: 'owner' }}
        left={{ title: 'Teams that call it', nodes: (rel?.callers ?? []).slice(0, SIDE).map(sideNode), total: rel?.callers?.length ?? 0 }}
        right={{ title: 'It depends on', nodes: (rel?.callees ?? []).slice(0, SIDE).map(sideNode), total: rel?.callees?.length ?? 0 }} />
    </div>
  </div>

  <div data-field={df(O, 'attention.actionable', 'attention.count', 'attention.items', 'attention.total', 'attention.truncated')}>
    <PreviewSection title="Needs attention" total={d.attention?.total ?? 0} count={d.attention?.count ?? 0} truncated={d.attention?.truncated} viewAllHref={attnHref} viewAllLabel="View all for this owner" empty="Nothing needs attention.">
      <ul class="oe-attn">
        {#each d.attention?.items ?? [] as it, i (i)}
          <li class="oe-attn-row">
            <SeverityBadge severity={it.severity} />
            <span class="oe-cat">{attentionCategoryLabel(it.category)}</span>
            <EntityLink ref={it.entity} showStatus={false} />
            <span class="oe-sum">{it.summary || it.reason || it.label}</span>
          </li>
        {/each}
      </ul>
    </PreviewSection>
  </div>

  <section class="oe-sec" aria-labelledby="oe-wait-h" data-testid="owner-waiting" data-field={df(T, 'pending[].namespace', 'pending[].name', 'pending[].stage', 'pending[].decision')}>
    <h2 id="oe-wait-h" class="t-section-title">Waiting on this team {#if team}<span class="t-meta" data-nofilter>{formatCount(pending.length)}</span>{/if}</h2>
    {#if !team}
      <p class="t-meta">{teamError ? 'Pacto could not read what waits on this team, so it is unknown.' : 'Reading what waits on this team…'}</p>
    {:else if pending.length}
      <ul class="oe-cards">
        {#each pending as p (`${p.namespace}/${p.name}`)}
          <li class="oe-card"><a href={deliveryChangeUrl(p.namespace, p.name)}><bdi>{p.name}</bdi></a><span class="t-meta">{p.decision === 'accept-unknown' ? 'Accept an unknown verdict' : 'Approve'} on <bdi>{p.stage}</bdi></span></li>
        {/each}
      </ul>
    {:else}
      <p class="t-body-2">Nothing waits on this team in the Stages you may read.</p>
    {/if}
  </section>

  <section class="oe-sec" id="sec-services" data-toc="Services" aria-labelledby="oe-svc-h" data-testid="owner-services" data-field={df(O, 'services.count', 'services.items', 'services.total', 'services.truncated')}>
    <h2 id="oe-svc-h" class="t-section-title">Every service it owns <span class="t-meta" data-nofilter>{formatCount(sum.services ?? d.services?.total ?? 0)}</span></h2>
    <div class="oe-bar">
      <SegFilter key="ts" label="Show" testid="owner-show" options={[{ value: '', label: 'All' }, { value: 'problems', label: 'Needs someone' }, { value: 'inferred', label: 'Inferred' }]} />
      <SegFilter key="tg" label="Group by" testid="owner-group" options={[{ value: '', label: 'By domain' }, { value: 'state', label: 'By state' }]} />
    </div>
    {#if svcs?.error}
      <p class="t-body-2" role="alert">Pacto could not list this team’s services: {svcs.error.message || String(svcs.error)}</p>
    {:else if svcs}
      <CardList items={svcs.entities ?? []} key={(r) => r.key} label={`Services of ${name}`} noun="services" group={svcGroup} testid="owner-service-list"
        empty={tq || ts ? 'No service of this team matches. Clear the search or the filter.' : 'Pacto sees no service of this team.'}
        page={svcPage} href={(o) => hashHref({ soffset: o || null })}
        filter={{ value: tq, href: (q) => hashHref({ tq: q || null, soffset: null }), label: `Find a service of ${name}`, placeholder: `Find among ${formatCount(sum.services ?? 0)} services` }}>
        {#snippet card(r)}
          {@const st = complianceState(r.status)}
          <a class="oe-svc" href={fleetEntityUrl('service', r.key)} data-state={st} class:oe-inferred={r.declaration === 'inferred'}><span aria-hidden="true">{STATE_GLYPH[st]}</span> <bdi>{r.label || r.key}</bdi></a>
          <span class="t-meta">{statusLabel(r.status)}{r.version ? ` · ${r.version}` : r.declaration === 'inferred' ? ' · inferred' : ''}{r.consumers != null ? ` · ${countOf(r.consumers, 'consumer')}` : ''}</span>
        {/snippet}
      </CardList>
    {:else}
      <EmptyState loading />
    {/if}
  </section>

  <Fold title="Offerings it uses" id="offerings" toc testid="owner-offerings" meta={team ? countOf(rel?.offerings?.length ?? 0, 'offering') : ''}>
    <div data-field={df(T, 'relations.offerings')}>
      {#if rel?.offerings?.length}
        <ul class="oe-cards">
          {#each rel.offerings as o (o.offering)}
            <li class="oe-card"><a href={fleetEntityUrl('offering', o.offering)}><bdi>{o.offering}</bdi></a><a class="t-meta" href={fleetServicesUrl({ ownerKey: owner, consumes: o.offering })}>{countOf(o.services, 'service')} of this team</a></li>
          {/each}
        </ul>
      {:else}
        <p class="t-body-2">{team ? 'No service of this team you may see depends on a platform offering.' : teamError ? 'Unknown: Pacto could not read this team.' : 'Reading…'}</p>
      {/if}
    </div>
  </Fold>

  <Fold title="More details" id="more" toc testid="owner-more" meta="posture, revisions and where it runs">
    <section class="oe-posture" aria-labelledby="oe-posture-h" data-field={df(O, 'summary.compliance', 'summary.evidence', 'summary.findings', 'summary.health', 'summary.invalidRevisions', 'summary.knowledge', 'summary.links', 'summary.notDeployed', 'summary.placementUnknown', 'summary.readiness', 'summary.revisions', 'summary.services', 'summary.targets', 'summary.undeclaredDependencies', 'summary.unresolvedDependencies')}>
      <h3 id="oe-posture-h" class="t-subsection-title">Operational summary</h3>
      <p class="oe-lead-line t-body-2">
        {countOf(sum.services ?? 0, 'service')} ·
        {countOf(sum.revisions ?? 0, 'revision')}{(sum.invalidRevisions ?? 0) > 0 ? ` (${sum.invalidRevisions} invalid)` : ''} ·
        {countOf(sum.targets ?? 0, 'operational target')}
      </p>
      <PostureBars summary={sum} {attentionUrl} compliance={false} empty="Nothing running has been seen for these services yet." />
      <ScopeHealth summary={sum} filter={{ ownerKey: owner }} noun="of this owner" />
    </section>
    <div class="oe-grid">
      <div data-field={df(O, 'revisions.count', 'revisions.items', 'revisions.total', 'revisions.truncated')}>
        <PreviewSection title="Revisions" level={3} total={d.revisions?.total ?? 0} count={d.revisions?.count ?? 0} truncated={d.revisions?.truncated} viewAllHref={fleetEntityListUrl('revision')} empty="No revisions.">
          <EntityRefList items={d.revisions?.items ?? []} showStatus={false} />
        </PreviewSection>
      </div>
      <div data-field={df(O, 'deployments.count', 'deployments.items', 'deployments.total', 'deployments.truncated')}>
        <PreviewSection title="Where it runs" level={3} total={d.deployments?.total ?? 0} count={d.deployments?.count ?? 0} truncated={d.deployments?.truncated} empty="No running target observed.">
          <EntityRefList items={d.deployments?.items ?? []} />
        </PreviewSection>
      </div>
    </div>
  </Fold>

  {#if rel && rel.callers.length + rel.callees.length}
    <TableToggle count={rel.callers.length + rel.callees.length} testid="owner-relations-table">
      <div class="data-scroll"><table class="data-table">
        <caption class="visually-hidden">Who relies on {name}, and whom it relies on</caption>
        <thead><tr><th scope="col">Team</th><th scope="col">Direction</th><th scope="col">Dependencies</th></tr></thead>
        <tbody>
          {#each [...rel.callers.map((l) => ({ ...l, dir: 'calls it' })), ...rel.callees.map((l) => ({ ...l, dir: 'it depends on' }))] as l, i (i)}
            <tr><td data-label="Team">{#if l.owner}<a href={fleetEntityUrl('owner', l.owner)}><bdi>{l.label}</bdi></a>{:else}<bdi>{l.label}</bdi>{/if}</td><td data-label="Direction">{l.dir}</td><td data-label="Dependencies">{l.dependencies}</td></tr>
          {/each}
        </tbody>
      </table></div>
    </TableToggle>
  {/if}
</div>

<style>
  .owner-entity { display: flex; flex-direction: column; gap: var(--sp-4); }
  .oe-states { margin: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); }
  .oe-states a[data-state='err'] > span { color: var(--c-err); }
  .oe-states a[data-state='warn'] > span { color: var(--c-warn); }
  /* The Team card leads; the relations figure sits beside it where there is room. */
  .oe-lead { display: grid; gap: var(--sp-4); grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr)); align-items: start; }
  .oe-sec { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .oe-sec h2 { margin: 0; }
  .oe-bar { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; }
  .oe-cards { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
  .oe-card { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); min-inline-size: 0; overflow-wrap: anywhere; }
  .oe-svc { overflow-wrap: anywhere; }
  .oe-svc[data-state='err'] > span { color: var(--c-err); }
  .oe-svc[data-state='warn'] > span { color: var(--c-warn); }
  .oe-inferred { color: var(--c-text-3); }
  .oe-posture { display: flex; flex-direction: column; gap: var(--sp-3); }
  .oe-posture h3, .oe-lead-line { margin: 0; }
  .oe-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr)); gap: var(--sp-3); }
  .oe-attn { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .oe-attn-row { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .oe-cat { color: var(--c-text-3); background: var(--c-surface-inset); padding: var(--sp-1) var(--sp-2); border-radius: var(--radius-xs); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .oe-sum { color: var(--c-text-2); font-size: var(--text-sm); }
</style>
