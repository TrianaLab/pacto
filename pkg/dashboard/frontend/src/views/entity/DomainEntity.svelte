<script>
  import { keepEqual } from '../../lib/keepEqual.ts';
  import { fleetAttentionUrl, fleetServicesUrl, fleetEntityUrl } from '../../lib/router.ts';
  import { api } from '../../lib/api.ts';
  import { attentionCategoryLabel } from '../../lib/entityLabels.ts';
  import { ownershipSegments, ownershipHrefs } from '../../lib/distributions.ts';
  import { hashParam, hashHref } from '../../lib/hashQuery.svelte.ts';
  import { STATE_GLYPH, worstState, complianceState } from '../../lib/status.ts';
  import { formatCount, countOf, statusLabel } from '../../lib/format.ts';
  import { df, previewFields } from '../../lib/serviceCore.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import SeverityBadge from '../../components/SeverityBadge.svelte';
  import PreviewSection from '../../components/PreviewSection.svelte';
  import EntityRefList from '../../components/EntityRefList.svelte';
  import PostureBars from '../../components/viz/PostureBars.svelte';
  import ScopeHealth from '../../components/ScopeHealth.svelte';
  import DistributionBar from '../../components/viz/DistributionBar.svelte';
  import ScopedPostureFigure from '../../components/figure/ScopedPostureFigure.svelte';
  import StatusStrip from '../../components/StatusStrip.svelte';
  import FocusFigure from '../../components/figure/FocusFigure.svelte';
  import CardList from '../../components/CardList.svelte';
  import Fold from '../../components/Fold.svelte';
  import TableToggle from '../../components/TableToggle.svelte';
  import EmptyState from '../../components/EmptyState.svelte';
  import Button from '../../lib/primitives/Button.svelte';

  // The business-domain page (#600 P25): its status strip, "Which domains does <d>
  // serve and rely on?" with the problems on the links, what needs attention, the
  // services with errors and the teams that carry it, as cards. The posture over every
  // service in the domain, its ownership and the bounded previews sit under More
  // details. Every drill-down stays scoped to this domain by its name, which is its key.
  let { detail, refreshTick = 0 } = $props();
  const P = 'ProductDomainDetail';
  const S = 'Fleet.EntityStatus';
  const PER = 24;
  // Three domains a side keep the figure under the density bound; the rest are in its table view.
  const SIDE = 3;
  const d = $derived(detail.domain ?? {});
  const sum = $derived(d.summary ?? {});
  const es = $derived(detail.entityStatus ?? null);
  const key = $derived(detail.entity?.key ?? '');
  const services = $derived(sum.services ?? 0);
  const rel = $derived(d.relations ?? null);
  // Every entity on this page is in this domain, so "domain <name>" on each row is the
  // same word again and is dropped from the previews.
  const local = (items) => (items ?? []).map((r) => (r?.businessDomain ? { ...r, businessDomain: undefined } : r));
  const attentionUrl = $derived((category, extra = {}) => fleetAttentionUrl({ businessDomain: key, category, ...extra }));
  const ownership = $derived(ownershipSegments(d.ownership,
    ownershipHrefs((ownership) => fleetServicesUrl({ businessDomain: key, ownership }))));

  // Which domains it serves and relies on: a link with a problem is red and says how
  // many of its dependencies carry one; services with no domain name that, never a domain.
  const sideNode = (l) => ({
    label: l.label, sub: countOf(l.dependencies, 'dependency', 'dependencies'), tone: l.problems ? 'err' : l.domain ? 'neutral' : 'unknown',
    href: l.domain ? fleetEntityUrl('domain', l.domain) : '',
    edge: l.problems ? { label: `${STATE_GLYPH.err} ${formatCount(l.problems)} with problems`, tone: 'err' } : undefined,
  });
  const callers = $derived(rel?.callers ?? []);
  const callees = $derived(rel?.callees ?? []);
  const figSummary = $derived(rel
    ? `${callers.length ? `${countOf(callers.length, 'domain')} call into ${key}` : `No domain you may see calls into ${key}`}; ${callees.length ? `it calls ${countOf(callees.length, 'domain')}` : 'it calls no other domain'}.`
    : `Pacto could not read which domains ${key} serves and relies on, so it is unknown.`);
  const FIG_KEY = [
    { label: 'Calls between the domains’ services, declared or observed', line: 'obs' },
    { glyph: STATE_GLYPH.err, label: 'A link carrying a breaking change, an out-of-range version or another problem', tone: 'err' },
    { glyph: '?', label: 'Services with no domain, or one Pacto cannot tell', tone: 'neutral' },
  ];

  // Services with errors: the domain's non-compliant services as cards, paged on the server.
  const off = $derived(Number(hashParam('soffset')) || 0);
  let errs = $state(null);
  let ask = '';
  $effect(() => {
    void refreshTick;
    const q = { kinds: ['service'], businessDomain: key, status: 'NonCompliant', sort: 'name', offset: off || undefined, limit: PER };
    if (!key) return;
    const k = (ask = JSON.stringify(q));
    api.fleetEntities(q).then((r) => { if (k === ask) errs = keepEqual(errs, r); }, (e) => { if (k === ask) errs = { error: e }; });
  });
  const errPage = $derived(errs && !errs.error ? { total: errs.total ?? 0, offset: errs.offset ?? off, limit: PER } : null);

  const teams = $derived(rel?.teams ?? []);
  const most = $derived(Math.max(1, ...teams.map((t) => t.services)));
  const links = $derived([...callers.map((l) => ({ ...l, dir: `calls ${key}` })), ...callees.map((l) => ({ ...l, dir: `${key} calls it` }))]);
</script>

<div class="domain-entity">
  <div data-field={df(S, 'parts[].count')}><StatusStrip status={es} /></div>

  <div class="de-lead" data-testid="domain-relations" data-field={df(P, 'relations.callers', 'relations.callees')}>
    <FocusFigure id="domain-rel" question={`Which domains does ${key} serve and rely on?`} summary={figSummary} key={FIG_KEY}
      center={{ label: key, sub: countOf(services, 'service'), tone: es ? worstState(es) : 'unknown', kind: 'domain' }}
      left={{ title: 'Called by', nodes: callers.slice(0, SIDE).map(sideNode), total: callers.length }}
      right={{ title: 'Calls', nodes: callees.slice(0, SIDE).map(sideNode), total: callees.length }} />
    <div class="de-actions"><Button href={fleetServicesUrl({ businessDomain: key })} data-testid="domain-services-link">See each service</Button></div>
  </div>

  <div data-field={df(P, 'attention.actionable', 'attention.count', 'attention.items', 'attention.total', 'attention.truncated')}>
    <PreviewSection title="Needs attention" total={d.attention?.total ?? 0} count={d.attention?.count ?? 0} truncated={d.attention?.truncated}
      viewAllHref={fleetAttentionUrl({ businessDomain: key })} viewAllLabel="View all for this domain" empty="Nothing needs attention.">
      <ul class="de-attn">
        {#each d.attention?.items ?? [] as it, i (i)}
          <li class="de-attn-row">
            <SeverityBadge severity={it.severity} />
            <span class="de-cat">{attentionCategoryLabel(it.category)}</span>
            <EntityLink ref={local([it.entity])[0]} showStatus={false} />
            <span class="de-sum">{it.summary || it.reason || it.label}</span>
          </li>
        {/each}
      </ul>
    </PreviewSection>
  </div>

  <section class="de-sec" id="sec-errors" data-toc="Services with errors" aria-labelledby="de-err-h" data-testid="domain-errors">
    <h2 id="de-err-h" class="t-section-title">Services with errors {#if errPage}<span class="t-meta" data-nofilter>{formatCount(errPage.total)}</span>{/if}</h2>
    {#if errs?.error}
      <p class="t-body-2" role="alert">Pacto could not list this domain’s services with errors, so they are unknown: {errs.error.message || String(errs.error)}</p>
    {:else if errs}
      <CardList items={errs.entities ?? []} key={(r) => r.key} label={`Services with errors in ${key}`} noun="services" testid="domain-error-list"
        empty="No service in this domain breaks its contract." page={errPage} href={(o) => hashHref({ soffset: o || null })}>
        {#snippet card(r)}
          {@const st = complianceState(r.status)}
          <a class="de-svc" href={fleetEntityUrl('service', r.key)} data-state={st}><span aria-hidden="true">{STATE_GLYPH[st]}</span> <bdi>{r.label || r.key}</bdi></a>
          <span class="t-meta">{statusLabel(r.status)}{r.version ? ` · ${r.version}` : ''}{r.owner ? ` · ${r.owner}` : ''}</span>
        {/snippet}
      </CardList>
    {:else}
      <EmptyState loading />
    {/if}
  </section>

  <Fold title="Teams that carry it" id="teams" toc testid="domain-teams" meta={rel ? countOf(teams.length, 'team') : ''}>
    <div data-field={df(P, 'relations.teams')}>
      {#if teams.length}
        <ul class="de-cards" aria-label={`Teams that carry ${key}, most services first`}>
          {#each teams as t (t.owner || t.label)}
            <li class="de-card" class:de-none={!t.owner}>
              {#if t.owner}<a href={fleetEntityUrl('owner', t.owner)} title={t.label}><bdi>{t.label}</bdi></a>{:else}<span title={t.label}><bdi>{t.label}</bdi></span>{/if}
              <span class="de-load" aria-hidden="true"><i style="width: {Math.round((t.services / most) * 100)}%"></i></span>
              <a class="t-meta" href={t.owner ? fleetServicesUrl({ businessDomain: key, ownerKey: t.owner }) : fleetServicesUrl({ businessDomain: key, ownership: 'unidentified' })}>{countOf(t.services, 'service')} in {key}</a>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="t-body-2">{rel ? 'No team you may see owns a service in this domain.' : 'Pacto could not read the teams that carry this domain, so they are unknown.'}</p>
      {/if}
    </div>
  </Fold>

  <Fold title="More details" id="more" toc testid="domain-more" meta="posture, ownership, services and where they run">
    {#if key}<ScopedPostureFigure filter={{ businessDomain: key }} />{/if}
    <section class="de-posture" aria-labelledby="de-posture-h" data-field={df(P, 'summary.compliance', 'summary.evidence', 'summary.findings', 'summary.health', 'summary.invalidRevisions', 'summary.knowledge', 'summary.links', 'summary.notDeployed', 'summary.placementUnknown', 'summary.readiness', 'summary.revisions', 'summary.services', 'summary.targets', 'summary.undeclaredDependencies', 'summary.unresolvedDependencies')}>
      <h3 id="de-posture-h" class="t-subsection-title">Operational summary</h3>
      <p class="de-line t-body-2">
        {countOf(services, 'service')} ·
        {countOf(sum.revisions ?? 0, 'revision')}{(sum.invalidRevisions ?? 0) > 0 ? ` (${sum.invalidRevisions} invalid)` : ''} ·
        {countOf(sum.targets ?? 0, 'operational target')}
      </p>
      <PostureBars summary={sum} {attentionUrl} compliance={false} empty="Nothing running has been seen for the services in this domain yet." />
      <ScopeHealth summary={sum} filter={{ businessDomain: key }} noun="in this domain" />
    </section>
    <div data-field={df(P, 'ownership.conflicting', 'ownership.consistent', 'ownership.unknown', 'ownership.unowned')}>
      <DistributionBar title="Declared ownership" level={3}
        description="Authored on each contract revision, so a service is cleanly owned only when its revisions agree."
        scopeNote={`All ${countOf(services, 'service')} in this domain.`} segments={ownership} total={services} emptyLabel="No services in this domain yet." />
    </div>
    <div class="de-grid">
      <div data-field={previewFields(P, 'services')}>
        <PreviewSection title="Services" level={3} total={d.services?.total ?? 0} count={d.services?.count ?? 0} truncated={d.services?.truncated}
          viewAllHref={fleetServicesUrl({ businessDomain: key })} viewAllLabel="View all in this domain" empty="No services.">
          <EntityRefList items={local(d.services?.items)} />
        </PreviewSection>
      </div>
      <div data-field={previewFields(P, 'owners')}>
        <PreviewSection title="Owners" level={3} total={d.owners?.total ?? 0} count={d.owners?.count ?? 0} truncated={d.owners?.truncated} empty="No declared owner.">
          <EntityRefList items={d.owners?.items ?? []} showStatus={false} />
        </PreviewSection>
      </div>
      <div data-field={previewFields(P, 'deployments')}>
        <PreviewSection title="Operational targets" level={3} total={d.deployments?.total ?? 0} count={d.deployments?.count ?? 0} truncated={d.deployments?.truncated} empty="No running target observed.">
          <EntityRefList items={local(d.deployments?.items)} />
        </PreviewSection>
      </div>
    </div>
  </Fold>

  {#if links.length}
    <TableToggle count={links.length} testid="domain-relations-table">
      <div class="data-scroll"><table class="data-table">
        <caption class="visually-hidden">Which domains {key} serves and relies on</caption>
        <thead><tr><th scope="col">Domain</th><th scope="col">Direction</th><th scope="col">Dependencies</th><th scope="col">With problems</th></tr></thead>
        <tbody>
          {#each links as l, i (i)}
            <tr><td data-label="Domain">{#if l.domain}<a href={fleetEntityUrl('domain', l.domain)}><bdi>{l.label}</bdi></a>{:else}<bdi>{l.label}</bdi>{/if}</td><td data-label="Direction">{l.dir}</td><td data-label="Dependencies">{formatCount(l.dependencies)}</td><td data-label="With problems">{formatCount(l.problems ?? 0)}</td></tr>
          {/each}
        </tbody>
      </table></div>
    </TableToggle>
  {/if}
</div>

<style>
  .domain-entity { display: flex; flex-direction: column; gap: var(--sp-4); }
  .de-lead { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .de-actions { display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .de-sec { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .de-sec h2 { margin: 0; }
  .de-svc { overflow-wrap: anywhere; }
  .de-svc[data-state='err'] > span { color: var(--c-err); }
  .de-svc[data-state='warn'] > span { color: var(--c-warn); }
  .de-cards { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
  .de-card { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); min-inline-size: 0; overflow-wrap: anywhere; }
  .de-none { color: var(--c-text-3); }
  .de-load { block-size: var(--sp-2); border-radius: var(--radius-pill); background: var(--c-surface-inset); overflow: hidden; }
  .de-load i { display: block; block-size: 100%; background: var(--c-accent); }
  .de-posture { display: flex; flex-direction: column; gap: var(--sp-3); }
  .de-posture h3, .de-line { margin: 0; }
  .de-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr)); gap: var(--sp-3); }
  .de-attn { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .de-attn-row { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-width: 0; }
  .de-cat { color: var(--c-text-3); background: var(--c-surface-inset); padding: var(--sp-1) var(--sp-2); border-radius: var(--radius-xs); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .de-sum { color: var(--c-text-2); font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
