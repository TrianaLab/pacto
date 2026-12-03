<script>
  import { formatCount, shortDigest, plainIds } from '../../lib/format.ts';
  import ProvenanceMark from '../../components/ProvenanceMark.svelte';
  import {
    linkTip, linkStateLabel, linkStateTone, retrievabilityLabel, retrievabilityTone,
    targetEnvironmentLabel, targetEnvironmentTone, severityLabel,
  } from '../../lib/entityLabels.ts';
  import { formatDate } from '../../lib/dateFormat.ts';
  import { lifetimeBadge, expiryText, ownerLabel } from '../../lib/behavior.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import OwnershipFact from '../../components/OwnershipFact.svelte';
  import IdentityBadge from '../../components/IdentityBadge.svelte';
  import LimitationsSection from '../../components/LimitationsSection.svelte';
  import RelationshipList from '../../components/RelationshipList.svelte';
  import StatusStrip from '../../components/StatusStrip.svelte';
  import Fold from '../../components/Fold.svelte';
  import SegFilter from '../../components/SegFilter.svelte';
  import Pager from '../../components/Pager.svelte';
  import TableToggle from '../../components/TableToggle.svelte';
  import FocusFigure from '../../components/figure/FocusFigure.svelte';
  import { fleetGraphFocusUrl, fleetEntityListUrl, fleetEntityUrl, fleetClusterUrl, deliveryStageUrl, deliveryHistoryUrl, hashForHref } from '../../lib/router.ts';
  import { api } from '../../lib/api.ts';
  import { inService } from '../../lib/identityContext.ts';
  import { targetModel } from '../../lib/entityFigures.ts';
  import StageOffers from '../../components/StageOffers.svelte';
  import { CLUSTER_NAME_SOURCES } from '../../lib/clusters.ts';
  import { worstState, partState, STATE_GLYPH } from '../../lib/status.ts';
  import { df, previewFields } from '../../lib/serviceCore.ts';
  import { hashParam, listState } from '../../lib/hashQuery.svelte.ts';
  import { clientPage } from '../../lib/paging.ts';
  import { findingGroups, matchSentence, severityState, coverageWords, unevaluatedWords, isDigestFinding, moreWords } from '../../lib/targetPage.ts';
  import { stageKey } from '../../lib/envFigure.ts';

  // The target page (#600 P22): "where does it run and does it match its contract".
  // The status strip leads; the figure sets the declared revision against what was
  // observed; the findings follow grouped by code, each naming the contract path it
  // contradicts, beside the coverage that says how much was checked. The two identity
  // dimensions stay independent: an exact match to non-retrievable content is valid,
  // and an ambiguous or unresolved match never names a revision as authoritative.
  // `deliveryState` is whether this dashboard serves delivery: only 'enabled' asks
  // which Stage delivers this target's environment. `correlation` is the
  // investigation's ticket or incident id (the URL's correlationID).
  let { detail, deliveryState = 'unknown', correlation = '' } = $props();
  const P = 'ProductTargetDetail';
  const d = $derived(detail.target ?? {});
  const id = $derived(d.identity ?? {});
  const es = $derived(detail.entityStatus ?? null);
  const tone = $derived(es ? worstState(es) : 'unknown');
  const authoritativeRevision = $derived(
    (d.linkState === 'exact' || d.linkState === 'inferred') ? d.revision : null,
  );
  const revisionLabel = $derived(authoritativeRevision ? (inService(authoritativeRevision, d.service?.label ?? '').label ?? authoritativeRevision.key) : '');
  const extraSources = $derived(
    (d.sources?.count ?? 0) > 0 && !(d.sources.count === 1 && !d.sources.truncated && d.sources.items[0] === d.source),
  );
  const r = $derived(d.readiness ?? null);
  const serviceGraphHref = $derived(d.service?.key ? fleetGraphFocusUrl('service', d.service.key) : '');
  const envName = $derived(d.environment?.name ?? '');
  const svcName = $derived(d.service?.label ?? '');
  const svcDomain = $derived(d.service?.domain ?? '');
  let delivery = $state(null);
  $effect(() => {
    delivery = null;
    if (deliveryState !== 'enabled' || !envName || !svcName) return;
    const ask = { service: svcName, domain: svcDomain, environment: envName };
    api.deliveryEnvironments({ ...ask, limit: 1 }).then((r) => {
      if (ask.service === svcName && ask.environment === envName) delivery = { data: r };
    }, (err) => { delivery = err?.code === 'DeliveryNotInstalled' ? null : { error: err }; });
  });
  // The cluster that reported this target (514-S1). The UID is the identity; the name
  // is display only, so it always says where it came from, and who reported it when
  // this process did not read it itself.
  const cluster = $derived(d.cluster ?? null);
  // With several clusters a Stage delivers this target only in the target's own cluster:
  // the listing names the dashboard's own cluster first, and its rows carry no cluster.
  const homeID = $derived(delivery?.data?.clusters?.[0]?.id ?? '');
  const inTargetCluster = (x) => !delivery?.data?.clusters?.length || (x.cluster || homeID) === (cluster?.id || homeID);
  const deliveryRows = $derived((delivery?.data?.environments ?? [])
    .filter((x) => x.service === svcName && x.environment === envName && (!x.domain || x.domain === svcDomain) && inTargetCluster(x)));
  const clusterHow = $derived.by(() => {
    if (!cluster) return '';
    const how = CLUSTER_NAME_SOURCES[cluster.nameSource] ?? CLUSTER_NAME_SOURCES.uid;
    return cluster.reportedBy ? `(reported by ${cluster.reportedBy} as ${how})` : `(from ${how})`;
  });
  const link = $derived(d.link ?? null);
  const linkShort = $derived(link ? (link.signal === 'annotation' ? link.value : plainIds(link.value)) : '');
  const siblingTargetsHref = $derived(d.service?.key ? fleetEntityListUrl('target', { service: d.service.key }) : '');

  // Findings: grouped by code (tfg narrows to one), paged at ten (tf).
  const findings = $derived(d.findings?.items ?? []);
  const groups = $derived(findingGroups(findings));
  const code = $derived(hashParam('tfg'));
  const shown = $derived(code ? findings.filter((f) => (f.code || 'UNCODED') === code) : findings);
  const fl = $derived(listState(10, 'tf'));
  const pageOf = $derived(clientPage(shown, fl.offset, fl.limit));
  // The same answer from a terminal lists every finding.
  const cliGet = $derived(`pacto fleet get target:${detail.entity?.key ?? ''}`);
  const notListed = $derived(Math.max(0, (d.findings?.total ?? 0) - findings.length));
  const sentence = $derived(matchSentence(d.linkState, revisionLabel, findings, id.digest ?? ''));
  const runtimeTone = $derived(partState(es?.parts?.find((p) => p.name === 'runtime')?.state));

  // The figure: what the contract declares on the left, what was observed on the right.
  const m = $derived(targetModel(d.linkState));
  const digestTone = $derived(findings.some(isDigestFinding) ? 'err' : id.digest ? 'ok' : 'unknown');
  const declared = $derived({
    title: 'Declared',
    nodes: authoritativeRevision
      ? [{ label: revisionLabel, sub: linkStateLabel(d.linkState), tone: d.linkState === 'exact' ? 'ok' : 'unknown', href: authoritativeRevision.href ? hashForHref(authoritativeRevision.href) : fleetEntityUrl('revision', authoritativeRevision.key), edge: { label: 'declares', style: m.style } }]
      : [{ label: 'No revision named', sub: linkStateLabel(d.linkState), tone: 'unknown', edge: { label: 'unknown', style: m.style } }],
  });
  const observed = $derived({
    title: 'Observed',
    nodes: [
      { label: id.digest ? `image sha256:${shortDigest(id.digest, 12)}` : 'image digest not read', sub: id.resolvedRef || id.requestedRef || '', tone: digestTone, edge: { label: 'runs' } },
      ...(d.kind ? [{ label: d.kind, sub: 'workload kind read from the platform', tone: 'neutral', edge: { label: 'is' } }] : []),
      ...(cluster ? [{ label: cluster.name || cluster.id.slice(0, 8), sub: 'cluster', tone: 'neutral', href: fleetClusterUrl(cluster.id || cluster.name), edge: { label: 'in' } }] : []),
    ],
  });
  const FIG_KEY = [
    { label: 'Exact match: the link was observed', line: 'obs' },
    { label: 'Inferred match: never certain', line: 'proj' },
    { label: 'Ambiguous: several revisions match', line: 'stale' },
    { label: 'Missing: no revision named', line: 'broken' },
    { glyph: '✕', label: 'Contradicts the contract', tone: 'err' },
    { glyph: '?', label: 'Not read, so unknown', tone: 'neutral' },
  ];
</script>

<div class="tgt-entity">
  {#if es}
    <div data-field={df(P, 'compliance')}><StatusStrip status={es} /></div>
  {/if}

  {#if d.stale}
    <p class="te-banner" role="status" data-testid="target-stale" data-field={df(P, 'stale')}><span aria-hidden="true">{STATE_GLYPH.unknown}</span> <strong>Evidence stale.</strong> What follows is the last snapshot{d.evidenceAt ? ` from ${formatDate(d.evidenceAt)}` : ''}; anything newer is unknown.</p>
  {/if}
  {#if d.quarantined}
    <p class="te-banner te-banner-err" role="alert" data-testid="target-quarantined" data-field={df(P, 'quarantined')}><span aria-hidden="true">{STATE_GLYPH.err}</span> <strong>Quarantined.</strong> Its identity claims conflict, so Pacto never lets it drive its service's status.</p>
  {/if}

  <div data-landmark="runs-match-contract" data-testid="target-figure">
    <FocusFigure id="target" question="Does what runs match what the contract declares?"
      summary={`${sentence} ${findings.length ? `${formatCount(d.findings?.total ?? findings.length)} ${(d.findings?.total ?? findings.length) === 1 ? 'finding names' : 'findings name'} the contract path each contradicts.` : 'No finding.'}`}
      key={FIG_KEY} center={{ label: svcName || d.kind || 'this target', sub: d.kind || 'target', tone, kind: 'target' }}
      left={declared} right={observed} />
  </div>
  <p class="te-match t-body-2" data-testid="target-match">{sentence}</p>

  <section class="te-identity" aria-label="Operational target identity" data-field={df(P, 'linkState', 'identity.digest', 'identity.identityClass', 'identity.requestedRef', 'identity.resolvedRef', 'identity.retrievable')}>
    <div class="te-dim">
      <span class="te-k">Revision match</span>
      <IdentityBadge label={linkStateLabel(d.linkState)} tone={linkStateTone(d.linkState)} />
    </div>
    <div class="te-dim">
      <span class="te-k">Content</span>
      <IdentityBadge label={retrievabilityLabel(id.identityClass, id.retrievable)} tone={retrievabilityTone(id.identityClass, id.retrievable)} />
    </div>
    {#if id.requestedRef || id.resolvedRef}
      <div class="te-dim"><span class="te-k">Image</span><bdi class="te-long" title={id.resolvedRef || id.requestedRef}>{plainIds(id.requestedRef || id.resolvedRef)}</bdi></div>
    {/if}
  </section>

  {#if authoritativeRevision}
    <div class="te-rev" data-field-ref="{P}:revision">
      <span class="te-k">{d.linkState === 'exact' ? 'Running revision' : 'Inferred revision'}</span>
      <EntityLink ref={authoritativeRevision} showStatus={false} showKind={false} />
    </div>
  {/if}

  <section class="te-facts">
    <div class="te-fact" data-field-ref="{P}:service"><span class="te-k">Service</span><EntityLink ref={d.service} showStatus={false} showKind={false} /></div>
    {#if siblingTargetsHref}<div class="te-fact"><span class="te-k">Elsewhere</span><a href={siblingTargetsHref} data-testid="sibling-targets-link">All targets of this service</a></div>{/if}
    {#if link}
      <div class="te-fact" data-testid="target-link" data-field={df(P, 'link.signal', 'link.value', 'link.since', 'link.otherVersions')}>
        <span class="te-k">Linked</span>
        <span>{link.signal === 'annotation' ? 'annotation' : 'image digest'}</span>
        <bdi class="te-long" title={link.value}>{linkShort}</bdi>
        <ProvenanceMark label="How this workload was linked" text={linkTip(link, detail.meta?.asOf ?? '')} />
      </div>
    {/if}
    {#if d.reportedBy}<div class="te-fact" data-testid="target-reported-by" data-field={df(P, 'reportedBy')}><span class="te-k">Reported by</span><bdi class="te-long">{d.reportedBy}</bdi></div>
    {:else if d.scope}<div class="te-fact" data-field={df(P, 'scope')}><span class="te-k">Scope</span><span>{d.scope}</span></div>{/if}
    {#if cluster}
      <div class="te-fact" data-testid="target-cluster" data-field={df(P, 'cluster.id', 'cluster.name', 'cluster.nameSource', 'cluster.reportedBy', 'cluster.producedBy', 'clusterRelation')}>
        <span class="te-k">{d.clusterRelation === 'runs-in' ? 'Runs in cluster' : 'Reported through cluster'}</span>
        <a href={fleetClusterUrl(cluster.id || cluster.name)}><bdi class="te-long">{cluster.name || cluster.id.slice(0, 8)}</bdi></a>
        <span class="te-note">{clusterHow}</span>
        <span class="te-note">uid <span title={cluster.id}>{cluster.id.slice(0, 8)}</span></span>
      </div>
    {/if}
    <div class="te-fact" data-testid="target-environment" data-field={df(P, 'environment.name', 'environment.declared', 'environment.check', 'environment.reason')}>
      <span class="te-k">Environment</span>
      <IdentityBadge label={targetEnvironmentLabel(d.environment)} tone={targetEnvironmentTone(d.environment)} />
      {#if d.environment?.declared === 'declared' && d.environment?.check?.status}<span class="te-note">Values check: {d.environment.check.status}</span>{/if}
      {#if d.environment?.declared === 'declared' && d.environment?.check}
        {@const check = d.environment.check}
        {@const life = lifetimeBadge(check.lifetime)}
        <IdentityBadge label={life.label} tone={life.tone} title={life.title} />
        {#if expiryText(check, detail.meta?.asOf ?? '')}<span class="te-note" class:te-expired={check.expired}>{expiryText(check, detail.meta?.asOf ?? '')}</span>{/if}
        <span class="te-note">{ownerLabel(check.owner)}</span>
      {/if}
      {#if d.environment?.reason}<span class="te-note te-env-reason">{d.environment.reason}</span>{/if}
    </div>
    {#if delivery}
      <div class="te-fact" data-testid="target-delivery">
        <span class="te-k">Delivery</span>
        {#if deliveryRows.length}
          <!-- Several Stages deliver this environment: each link names its Stage, so no two read alike (WCAG 2.4.4). -->
          {#each deliveryRows as row (stageKey(row))}<a href={row.cluster ? deliveryHistoryUrl({ namespace: row.namespace, stage: row.stage, cluster: row.cluster }) : deliveryStageUrl(row.namespace, row.stage)} title={`${row.namespace}/${row.stage}`}>Delivery in {envName}{#if deliveryRows.length > 1}{' '}(<bdi>{row.namespace}/{row.stage}</bdi>){/if}</a>{/each}
          <div class="te-offers"><StageOffers rows={deliveryRows.filter((x) => !x.cluster)} service={svcName} onlyAvailable labelPrefix="Plan" {correlation} /></div>
        {:else if delivery.error}
          <span class="te-note">Pacto could not read the Stages of this service: {delivery.error.message || String(delivery.error)}</span>
        {:else}
          <span class="te-note">{delivery.data?.completeness === 'partial' ? 'Pacto could not list every Stage, so a Stage in this environment may be missing; ' : 'No Stage you can see delivers this service here; '}this environment is observed from the target.</span>
        {/if}
      </div>
    {/if}
    {#if d.kind}<div class="te-fact" data-field={df(P, 'kind')}><span class="te-k">Kind</span><span>{d.kind}</span></div>{/if}
    {#if d.evidenceAt}<div class="te-fact" data-field={df(P, 'evidenceAt')}><span class="te-k">Evidence at</span><span>{formatDate(d.evidenceAt)}</span></div>{/if}
    {#if d.ownership}
      <div class="te-fact" data-field={df(P, 'ownership.owner', 'ownership.declared', 'ownership.inferred', 'ownership.provenance', 'ownership.ref', 'ownership.source', 'ownership.unknown', 'ownership.blocked', 'ownership.conflictReason', 'ownership.conflicts', 'ownership.contacts')}>
        <span class="te-k">Owner</span>
        <OwnershipFact ownership={d.ownership} />
      </div>
    {/if}
  </section>

  <Fold title="Conformance" id="conformance" toc testid="target-conformance" open={findings.length > 0 || !!code}
    meta={`${coverageWords(d.coverage)} · ${formatCount(d.findings?.total ?? 0)} ${(d.findings?.total ?? 0) === 1 ? 'finding' : 'findings'}`}>
    <div class="te-cov" data-testid="target-coverage" data-field={df(P, 'coverage.evaluated', 'coverage.required')}>
      <meter min="0" max={d.coverage?.required || 1} value={d.coverage?.evaluated ?? 0} aria-label={coverageWords(d.coverage)}></meter>
      <span class="t-body-2">{coverageWords(d.coverage)}</span>
      <span class="te-note">{unevaluatedWords(d.coverage)}</span>
    </div>
    <div class="te-findings" data-field={previewFields(P, 'findings')}>
      {#if groups.length > 1}
        <SegFilter key="tfg" label="Findings by code" options={[{ value: '', label: 'All', count: findings.length }, ...groups.map((g) => ({ value: g.code, label: `${STATE_GLYPH[g.state]} ${g.code}`, count: g.count }))]} testid="target-finding-codes" />
      {/if}
      {#if !findings.length}
        <p class="te-note">No finding: nothing observed here contradicts the contract{(d.coverage?.evaluated ?? 0) < (d.coverage?.required ?? 0) ? ' among the checks that ran' : ''}.</p>
      {:else}
        <ul class="te-flist" data-testid="target-findings">
          {#each pageOf.items as f, i (i)}
            {@const s = severityState(f.severity)}
            <li class="te-f" data-state={s}>
              <span class="te-f-sev"><span aria-hidden="true">{STATE_GLYPH[s]}</span> {severityLabel(f.severity)}</span>
              <code class="te-f-code"><bdi>{f.code || 'UNCODED'}</bdi></code>
              <span class="te-f-path" data-testid="finding-path" title={f.contractPath || ''}>{#if f.contractPath}<code><bdi>{f.contractPath}</bdi></code>{:else}names no contract path{/if}</span>
              <span class="te-f-msg">{f.message}</span>
            </li>
          {/each}
        </ul>
        <Pager page={pageOf.page} href={fl.href} noun="findings" count={pageOf.items.length} testid="target-findings-pager" />
        {#if notListed}<p class="te-note">{formatCount(notListed)} more {notListed === 1 ? 'finding is' : 'findings are'} not listed here: <code>{cliGet}</code> lists them all.</p>{/if}
      {/if}
    </div>
  </Fold>

  {#if (d.observedRuntime?.count ?? 0) > 0 || (d.labels?.count ?? 0) > 0}
    <Fold title="Observed runtime" id="observed-runtime" toc testid="target-runtime"
      meta={`${formatCount(d.observedRuntime?.total ?? d.observedRuntime?.count ?? 0)}${d.observedRuntime?.total == null && d.observedRuntime?.truncated ? '+' : ''} fields · ${formatCount(d.labels?.total ?? d.labels?.count ?? 0)}${d.labels?.total == null && d.labels?.truncated ? '+' : ''} labels`}>
      <dl class="te-kv" data-field="{previewFields(P, 'observedRuntime')} {df(P, 'observedRuntime.scanned')}">
        {#each d.observedRuntime?.items ?? [] as f, i (i)}<dt title={f.key}>{f.key}</dt><dd title={f.value}>{plainIds(f.value)}</dd>{/each}
      </dl>
      {#if d.observedRuntime?.truncated}<p class="te-note">{moreWords(d.observedRuntime)}</p>{/if}
      <h3 class="t-label">Workload labels</h3>
      <dl class="te-kv" data-field="{previewFields(P, 'labels')} {df(P, 'labels.scanned')}">
        {#each d.labels?.items ?? [] as f, i (i)}<dt title={f.key}>{f.key}</dt><dd title={f.value}>{plainIds(f.value)}</dd>{/each}
      </dl>
      {#if d.labels?.truncated}<p class="te-note">{moreWords(d.labels)}</p>{/if}
    </Fold>
  {/if}

  <Fold title="Where this was read" id="provenance" toc testid="target-provenance" meta={d.source || 'no source named'}>
    <dl class="te-kv">
      <dt>Data source</dt><dd data-field={df(P, 'source')}>{d.source || 'not named'}</dd>
      {#if extraSources}<dt>Contributing data sources</dt><dd data-field={previewFields(P, 'sources')}>{d.sources.items.join(', ')}{d.sources.truncated ? ` (${moreWords(d.sources)})` : ''}</dd>{/if}
      <dt>Reported by</dt><dd data-field={df(P, 'reportedBy')}>{d.reportedBy || 'this process'}</dd>
      {#if d.reportedBy && d.scope && d.scope !== d.reportedBy}<dt>Scope</dt><dd data-field={df(P, 'scope')}>{d.scope}</dd>{/if}
      <dt>Reconciled at</dt><dd data-field={df(P, 'reconciledAt')}>{d.reconciledAt ? formatDate(d.reconciledAt) : 'unknown'}</dd>
    </dl>
  </Fold>

  {#if r}
    <!-- Readiness reported BY the runtime source for this target, a different statement
         from the readiness the revision declares: they can disagree and are never merged. -->
    <Fold title="Reported readiness" id="sec-reported-readiness" toc testid="target-readiness" meta={r.passing ? 'Passing' : 'Not passing'} open={!r.passing}>
      <div data-field={df(P, 'readiness.checks', 'readiness.daysRemaining', 'readiness.deferredCount', 'readiness.doneCount', 'readiness.earnedWeight', 'readiness.expired', 'readiness.expires', 'readiness.minScore', 'readiness.notDoneCount', 'readiness.partialCount', 'readiness.partialCredit', 'readiness.passing', 'readiness.score', 'readiness.totalWeight')}>
        <p class="te-note t-body-2">Reported by the source observing this target. The contract page shows its declared gate.</p>
        <p class="te-rr-line t-body"><span aria-hidden="true">{STATE_GLYPH[r.passing ? 'ok' : 'warn']}</span> Score {r.score} / {r.minScore} required · {formatCount(r.doneCount)} done · {formatCount(r.partialCount)} partial · {formatCount(r.notDoneCount)} not done{r.deferredCount ? ` · ${formatCount(r.deferredCount)} deferred` : ''} · weight {r.earnedWeight} of {r.totalWeight}{r.partialCredit ? ` (partial credit ${r.partialCredit})` : ''}{r.expired ? ' · expired' : r.expires ? ` · expires ${formatDate(r.expires)}${r.daysRemaining != null ? ` (${r.daysRemaining} days)` : ''}` : ''}</p>
        {#if r.checks?.items?.length}
          <ul class="te-checks">{#each r.checks.items as c (c.id)}<li><bdi>{c.id}</bdi> <span class="te-note">{c.status}{c.excluded ? ', excluded' : ''}</span></li>{/each}</ul>
        {/if}
      </div>
    </Fold>
  {/if}

  {#if (d.serviceRelationships?.count ?? 0) > 0}
    <Fold title="Service traffic and differences" id="traffic" toc testid="target-traffic" meta={`${formatCount(d.serviceRelationships.total ?? d.serviceRelationships.count)} edges of the whole service`}>
      <div data-field={previewFields(P, 'serviceRelationships')}>
        <p class="te-note t-body-2">Observed for the whole service. Nothing we collect attributes traffic to one target, so these edges describe the service as a whole. <a href={serviceGraphHref}>Explore in graph</a></p>
        <RelationshipList items={d.serviceRelationships?.items ?? []} selfKey={d.service?.key ?? ''} />
      </div>
    </Fold>
  {/if}

  <div data-field={previewFields(P, 'limitations')}><LimitationsSection page={d.limitations} /></div>

  {#if findings.length}
    <TableToggle count={shown.length}>
      <div class="data-scroll"><table class="data-table">
        <caption class="visually-hidden">Findings of this target</caption>
        <thead><tr><th scope="col">Severity</th><th scope="col">Code</th><th scope="col">Contract path</th><th scope="col">Message</th></tr></thead>
        <tbody>{#each shown as f, i (i)}<tr><td data-label="Severity">{severityLabel(f.severity)}</td><td data-label="Code"><code>{f.code}</code></td><td data-label="Contract path"><code>{f.contractPath || '-'}</code></td><td data-label="Message">{f.message}</td></tr>{/each}</tbody>
      </table></div>
    </TableToggle>
  {/if}
</div>

<style>
  .tgt-entity { display: flex; flex-direction: column; gap: var(--sp-4); }
  .te-banner { margin: 0; padding: var(--sp-2) var(--sp-3); border: 1px dashed var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface-inset); color: var(--c-text-2); overflow-wrap: anywhere; }
  .te-banner-err { border-style: solid; border-color: var(--c-err); }
  .te-match { margin: 0; color: var(--c-text-2); overflow-wrap: anywhere; }
  .te-identity { display: flex; gap: var(--sp-6); flex-wrap: wrap; padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .te-dim { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .te-facts { display: flex; gap: var(--sp-5); flex-wrap: wrap; }
  .te-fact, .te-rev { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-inline-size: 0; }
  .te-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .te-cov { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-3); }
  .te-cov meter { inline-size: min(100%, 12rem); }
  .te-findings { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .te-flist { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .te-f { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), auto)); gap: var(--sp-1) var(--sp-3); align-items: baseline; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); min-inline-size: 0; }
  .te-f[data-state='err'] .te-f-sev { color: var(--c-err); }
  .te-f[data-state='warn'] .te-f-sev { color: var(--c-warn); }
  .te-f-sev { font-weight: 600; }
  .te-f-code, .te-f-path { font-family: var(--font-mono, monospace); font-size: var(--text-sm); overflow-wrap: anywhere; min-inline-size: 0; }
  .te-f-msg { grid-column: 1 / -1; overflow-wrap: anywhere; font-size: var(--text-sm); }
  .te-kv { display: grid; grid-template-columns: minmax(0, max-content) minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); margin: 0; font-size: var(--text-sm); }
  .te-kv dt { color: var(--c-text-3); font-family: var(--font-mono, monospace); overflow-wrap: anywhere; }
  .te-kv dd { margin: 0; overflow-wrap: anywhere; }
  .te-checks { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); font-size: var(--text-sm); }
  .te-rr-line, .te-note { margin: 0; }
  .te-note { color: var(--c-text-3); font-size: var(--text-sm); overflow-wrap: anywhere; }
  .te-expired { color: var(--c-warn); }
  .te-offers { flex-basis: 100%; min-inline-size: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .te-long { min-inline-size: 0; overflow-wrap: anywhere; }
  .te-env-reason { color: var(--c-text-3); font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
