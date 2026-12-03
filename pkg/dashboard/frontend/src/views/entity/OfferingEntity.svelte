<script>
  import { fleetServicesUrl } from '../../lib/router.ts';
  import { formatCount, countOf } from '../../lib/format.ts';
  import { formatRelative, formatDateTime, formatDate } from '../../lib/dateFormat.ts';
  import { PHASE_WORDS, phaseTone, adapterLine } from '../../lib/provisioning.ts';
  import { successorBadge } from '../../lib/behavior.ts';
  import { acceptsLabel, serviceKeyName } from '../../lib/entityLabels.ts';
  import { inService } from '../../lib/identityContext.ts';
  import { declareTarget } from '../../lib/declare.ts';
  import { df, previewFields } from '../../lib/serviceCore.ts';
  import { publisherTip } from '../../lib/publisher.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import NextActionLink from '../../components/NextActionLink.svelte';
  import IdentityBadge from '../../components/IdentityBadge.svelte';
  import OwnershipFact from '../../components/OwnershipFact.svelte';
  import ProvenanceMark from '../../components/ProvenanceMark.svelte';
  import PreviewSection from '../../components/PreviewSection.svelte';
  import Copyable from '../../components/Copyable.svelte';
  import HelpTip from '../../components/HelpTip.svelte';
  import LifecycleBadge from '../../components/LifecycleBadge.svelte';
  import GuaranteeTerms from '../../components/GuaranteeTerms.svelte';
  import ConfigurationList from '../../components/ConfigurationList.svelte';
  import PolicyList from '../../components/PolicyList.svelte';
  import OfferingVersions from '../../components/OfferingVersions.svelte';
  import OfferingAvailability from '../../components/OfferingAvailability.svelte';
  import ProvisioningBadges from '../../components/ProvisioningBadges.svelte';
  import OfferingFigure from '../../components/figure/OfferingFigure.svelte';
  import OfferingUseFigure from '../../components/figure/OfferingUseFigure.svelte';
  import { GLYPH_PATH } from '../../lib/figure.ts';
  import { targetState, targetTip, providerConfigName } from '../../lib/environments.ts';
  import ActorLine from '../../components/ActorLine.svelte';
  import AuditCard from '../../components/AuditCard.svelte';
  import { hashParam, replaceHashParams } from '../../lib/hashQuery.svelte.ts';
  import { andList, stageRowsOf } from '../../lib/delivery.ts';
  import { api } from '../../lib/api.ts';

  // The platform-offering page: every service whose contract declares this
  // service.offering, with what a consumer needs to choose one (owner, versions,
  // interfaces, configuration and policies) and a snippet to consume it, then the
  // services that already consume it, with what their providers report about the
  // resources they asked for.
  let { detail } = $props();
  const d = $derived(detail.offering ?? {});
  const key = $derived(detail.entity?.key ?? '');
  const providers = $derived(d.providers ?? { items: [], total: 0, count: 0 });
  const consumers = $derived(d.consumers ?? { items: [], total: 0, count: 0 });
  const VIA = { dependency: 'dependency', configuration_reference: 'configuration', policy_reference: 'policy' };
  const RANGE_TONE = { satisfied: 'ok', unsatisfied: 'warn', unknown: 'neutral' };
  const hiddenConsumers = $derived(d.hiddenConsumers ?? 0);
  // Callers a source saw that declare no use of any provider: kept apart from the
  // declared consumers above, and counted, never named, when the viewer may not see them.
  const observed = $derived(d.observedConsumers ?? { items: [], total: 0, count: 0 });
  const hiddenObserved = $derived(d.hiddenObservedConsumers ?? 0);
  const DOCS = 'https://pacto.run/latest/provision-infrastructure/';
  const UNRESOLVED_DOCS = 'https://pacto.run/latest/contract-reference/#consumers';
  // The programs that report what they provisioned, observed from their reports; the
  // provider is the service that declares the offering.
  const adapters = $derived(d.adapters ?? { items: [], total: 0, count: 0, conflicting: 0, unattributed: 0 });
  const unresolved = $derived(d.unresolvedUses?.count ?? 0);
  const BUCKETS = ['ready', 'failed', 'provisioning', 'requested', 'deleting', 'unknown'];
  const BUCKET_PHASE = { ready: 'Ready', failed: 'Failed', provisioning: 'Provisioning', requested: 'Requested', deleting: 'Deleting', unknown: 'Unknown' };
  // The request the reader opened (#640): the consumer's name is in the URL (request), so a
  // link opens it; which use row and which of its statuses the reader picked stay here.
  // A link alone opens the consumer's first use with a provisioning status.
  const requested = $derived(hashParam('request'));
  let local = $state(/** @type {{ row: number, i: number } | null} */ (null));
  const picked = $derived.by(() => {
    if (!requested) return null;
    const rows = consumers.items ?? [];
    const named = (u) => serviceKeyName(u.consumer?.key ?? '') === requested;
    if (local && rows[local.row] && named(rows[local.row])) return local;
    let row = rows.findIndex((u) => named(u) && (u.provisioning?.length ?? 0) > 0);
    if (row < 0) row = rows.findIndex(named);
    return row < 0 ? null : { row, i: 0 };
  });
  const pick = (row, i) => {
    local = i < 0 ? null : { row, i };
    replaceHashParams({ request: i < 0 ? null : serviceKeyName(consumers.items?.[row]?.consumer?.key ?? '') || null });
  };
  const pickedUse = $derived(picked ? consumers.items?.[picked.row] : null);
  // What the request chose: the values the consumer's contract declares for this
  // offering, read from its service page (declared); the environments are its Stages'
  // (the delivery ladder), else the ones providers report on (observed).
  let chosen = $state(/** @type {{ key: string, values: { key: string, value: string }[], truncated: boolean, failed: boolean } | null} */ (null));
  $effect(() => {
    const c = pickedUse?.consumer?.key ?? '';
    if (!c || chosen?.key === c) return;
    api.fleetEntityDetail('service', c).then(
      (r) => {
        const req = (r.service?.consumedOfferings?.items ?? []).filter((u) => u.offering === key).flatMap((u) => u.requested ?? []);
        chosen = { key: c, values: req.flatMap((q) => q.values?.items ?? []), truncated: req.some((q) => q.values?.truncated), failed: false };
      },
      () => { chosen = { key: c, values: [], truncated: false, failed: true }; },
    );
  });
  const chosenHere = $derived(chosen && chosen.key === pickedUse?.consumer?.key ? chosen : null);
  const requestEnvs = $derived([...new Set((pickedUse?.provisioning ?? []).map((st) => st.environment).filter(Boolean))]);
  let ladder = $state(/** @type {{ key: string, envs: string[] } | null} */ (null));
  $effect(() => {
    const c = pickedUse?.consumer;
    const name = serviceKeyName(c?.key ?? '');
    if (!name || ladder?.key === c.key) return;
    stageRowsOf(name, c.domain ?? '').then((rows) => { ladder = { key: c.key, envs: [...new Set(rows.map((r) => r.environment).filter(Boolean))] }; });
  });
  const stageEnvs = $derived(ladder && ladder.key === pickedUse?.consumer?.key ? ladder.envs : []);
  let requestEvents = $state(/** @type {any[]} */ ([]));
  const requestedBy = $derived(requestEvents.find((e) => e.action === 'requested' || e.action === 'proposed') ?? null);
  const pickedRequest = $derived(pickedUse?.provisioning?.[picked?.i ?? -1] ?? null);
  // Every element names the offering fields it renders (field-homes.yaml, page offering).
  const O = 'ProductOfferingDetail';
  // "Expose the UI" per provider card, off by default.
  let expose = $state(/** @type {Record<string, boolean>} */ ({}));
</script>

<div class="offering-entity">
  <div data-field={df(O, 'consumers.failed', 'consumers.phaseConsumers', 'consumers.phases', 'consumers.range')}>
    <OfferingFigure offering={key} {providers} {consumers} hidden={hiddenConsumers} providersHref={fleetServicesUrl({ offering: key })} />
  </div>
  {#if d.availability}<div data-field={df(O, 'availability.asOf', 'availability.byEnvironment', 'availability.state', 'availability.total', 'hiddenProviders')}><OfferingAvailability availability={d.availability} hiddenProviders={d.hiddenProviders ?? 0} /></div>{/if}
  <!-- An environment offering's targets (515-S13): one card per target, collapsed; its ProviderConfig, code and next step in the tip. -->
  {#if d.targets}
    <div data-testid="offering-targets" data-field={df(O, 'targets.asOf', 'targets.completeness', 'targets.items')}>
      <PreviewSection title="Targets" collapsible open={false} total={d.targets.items.length} count={d.targets.items.length}
        empty="This offering lists no target." help="Each value of the parameter that picks where the environment's cluster runs, with the state of the ProviderConfig it maps to. Unknown never counts as available.">
        <ul class="oe-targets">
          {#each d.targets.items as t (`${t.parameter}:${t.name}`)}
            {@const st = targetState(t.state)}
            <li class="inset-card oe-target" data-testid="offering-target" data-state={t.state}>
              <svg class="qglyph t-{st.tone}" class:unk={t.state === 'unknown'} width="16" height="16" viewBox="-8 -8 16 16" aria-hidden="true" focusable="false"><circle r="7" /><path d={GLYPH_PATH[st.glyph]} /></svg>
              <bdi class="oe-name" title={t.name}>{t.name}</bdi>
              <span class="oe-note">{st.word}</span>
              <span class="oe-note" title={t.providerConfig}>ProviderConfig <bdi>{providerConfigName(t.providerConfig)}</bdi></span>
              <HelpTip label={`target ${t.name}`} text={targetTip(t)} />
            </li>
          {/each}
        </ul>
        <p class="oe-note">{d.targets.asOf ? `ProviderConfigs read ${formatRelative(d.targets.asOf)}` : 'No ProviderConfig read'}; {d.targets.completeness === 'partial' ? 'some targets are unknown' : 'every target judged'}.</p>
      </PreviewSection>
    </div>
  {/if}
  <PreviewSection title="Providers" total={providers.total ?? 0} count={providers.count ?? 0} truncated={providers.truncated}
    viewAllHref={fleetServicesUrl({ offering: key })} viewAllLabel="View all providers" empty="No service provides this offering."
    help="Services whose contract declares this platform offering.">
    <ul class="oe-providers" data-field={previewFields(O, 'providers')}>
      {#each providers.items ?? [] as p (p.service?.key)}
        {@const self = p.service?.label ?? ''}
        <li class="inset-card oe-provider" data-testid="offering-provider">
          <div class="oe-head">
            <!-- The card's own provider: its compliance is not this offering's availability, shown below. -->
            <EntityLink ref={p.service} showStatus={false} showKind={false} />
            {#if p.ownership}<OwnershipFact ownership={p.ownership} />{/if}
            {#if p.offeringProvenance === 'observed'}<IdentityBadge label="observed" tone="info" title="Its targets report this offering. Its contract declares none." describe />{/if}
            <LifecycleBadge lifecycle={p.lifecycle} detail={false} />
          </div>
          {#if p.summary}<p class="oe-summary t-body-2">{p.summary}</p>{/if}
          {#if p.publisher}<p class="oe-note oe-pub" class:oe-pub-verified={p.signature?.status === 'verified'} data-testid="provider-publisher"><span class="cell-clip" title={p.publisher}>Publisher <bdi>{p.publisher}</bdi></span><ProvenanceMark label={`Publisher: ${p.publisher}`} text={publisherTip(p.signature, p.import)} /></p>{/if}
          <OfferingAvailability availability={p.availability} compact />
          <!-- A provider accepted from an inferred offering: one line on whether its source object changed since. -->
          <!-- A confirmed drift is a warning; an unknown one keeps the neutral hatch of unknown. -->
          {#if p.drift}<p class="oe-note" data-testid="provider-drift">{#if p.drift.state === 'drifted'}<span class="badge badge-warn">drifted</span> <bdi>{p.drift.reason}</bdi>{#if p.drift.asOf}, {formatDate(p.drift.asOf)}{/if}{:else}<span class="badge badge-neutral"><span class="oe-hatch hatch" aria-hidden="true"></span>drift unknown</span> <bdi>{p.drift.reason}</bdi>{/if}</p>{/if}
          <!-- Provider revisions (current, successor, latest supported): their compliance is not this offering's availability. -->
          {#if p.currentRevision}
            <div class="oe-row"><span class="oe-k">Current</span><EntityLink ref={inService(p.currentRevision, self)} showStatus={false} showKind={false} /></div>
          {/if}
          {#if p.successor}
            <div class="oe-row" data-testid="provider-successor">
              <span class="oe-k">Successor</span>
              {#if p.successor.revision}<EntityLink ref={inService(p.successor.revision, self)} showStatus={false} showKind={false} />{:else}<bdi class="oe-ref" title={p.successor.ref}>{p.successor.ref}</bdi>{/if}
              {#if p.successor.provenance === 'inferred'}<IdentityBadge label="inferred" tone="info" title="Matched by name and version in this snapshot" describe />
              {:else}<span class="oe-note">unknown: {p.successor.reason || 'it does not resolve to a revision in this snapshot'}</span>{/if}
            </div>
          {/if}
          {#if p.latestSupported}
            <div class="oe-row"><span class="oe-k">Latest supported</span><EntityLink ref={inService(p.latestSupported, self)} showStatus={false} showKind={false} /></div>
          {/if}
          <OfferingVersions offering={key} provider={p.service} versions={p.versions} {self} />
          {#if (p.interfaces?.items ?? []).length}
            <div class="oe-row oe-col">
              <span class="oe-k">Interfaces</span>
              <ul class="oe-ifaces">
                {#each p.interfaces.items as i, ii (`${i.name}:${ii}`)}
                  <li>
                    <span class="oe-name">{i.name}</span>
                    {#if i.type}<IdentityBadge label={i.type} tone="info" />{/if}
                    <LifecycleBadge lifecycle={i.lifecycle} detail={false} />
                    {#if i.guarantees}<GuaranteeTerms guarantees={i.guarantees} label={`Guarantees of ${i.name}`} />{/if}
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
          {#if (p.configurations?.items ?? []).length}
            <div class="oe-col"><span class="oe-k">Configuration</span><ConfigurationList items={p.configurations.items} /></div>
          {/if}
          {#if (p.policies?.items ?? []).length}
            <div class="oe-col"><span class="oe-k">Policies</span><PolicyList items={p.policies.items} /></div>
          {/if}
          <div class="oe-col" data-testid="consume">
            {#if p.consume?.yaml}
              {@const x = p.consume.exposeUI}
              {@const exposed = !!x && !!expose[p.service?.key]}
              {@const yaml = exposed ? x.yaml : p.consume.yaml}
              <div class="oe-row">
                <span class="oe-caption">Add this to your contract to consume {key} from {self}.</span>
                <Copyable value={yaml} label="consume snippet" iconOnly />
              </div>
              <!-- A provider with a web UI: off keeps it inside the cluster; on fills the ui slots
                   from the catalog and shows the composite as one declaration (26e). -->
              {#if x}
                <label class="oe-note oe-expose"><input type="checkbox" data-testid="expose-ui" bind:checked={expose[p.service?.key]} /> Expose the UI</label>
                {#if exposed}
                  <div class="oe-col" data-testid="expose-ui-preview">
                    <span class="oe-caption">The team gets <bdi class="oe-name">{x.url}</bdi>. The slots add:</span>
                    <ul class="oe-slots">
                      {#each x.slots ?? [] as s (s.slot)}
                        <li data-testid="expose-ui-slot">
                          <span class="oe-name">{s.slot}</span> <span class="oe-note">{s.offering} as {s.configuration}:</span> {s.adds}
                          {#if !s.ref}<span class="oe-note">(no provider of {s.offering} on the platform: name one)</span>{/if}
                          <HelpTip label={`Labels of ${s.slot}`} text={Object.entries(s.labels ?? {}).map(([k, v]) => `${k}=${v}`).join(', ')} ariaLabel={`Labels of the ${s.slot} slot`} />
                        </li>
                      {/each}
                    </ul>
                  </div>
                {/if}
              {/if}
              <!-- svelte-ignore a11y_no_noninteractive_tabindex (a long snippet scrolls sideways; focus lets a keyboard reader scroll it) -->
              <pre class="consume-snippet" tabindex="0"><code>{yaml}</code></pre>
            {:else}
              <span class="oe-note">Publish this provider to a registry to get a snippet.</span>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if providers.truncated}<p class="oe-note">+{formatCount((providers.total ?? 0) - (providers.count ?? 0))} more providers</p>{/if}
  </PreviewSection>

  <PreviewSection title="Consumers" total={consumers.total ?? 0} count={consumers.count ?? 0} truncated={consumers.truncated}
    viewAllHref={fleetServicesUrl({ consumes: key })} viewAllLabel="View all consumers"
    empty="No service has a resolved declaration that consumes this offering. References that are not digest-pinned or locked cannot be resolved and are not counted." help="Services whose contract declares a dependency on a provider of this offering or references its configuration or policy, once Pacto resolves the declaration. A configuration or policy reference resolves only when it is digest-pinned or locked.">
    <ul class="oe-uses" data-field={previewFields(O, 'consumers')}>
      {#each consumers.items ?? [] as u, ui (`${u.consumer?.key}:${u.provider?.key}:${u.via}:${ui}`)}
        {@const sb = successorBadge(u.successorRange, u.compatibility)}
        <!-- The latest supported revision is the fallback when the successor itself cannot be graded. -->
        {@const lb = u.successorRange === 'satisfied' || u.successorRange === 'unsatisfied' ? null : successorBadge(u.supportedRange, u.compatibility, 'latest supported')}
        <li data-testid="offering-consumer">
          <EntityLink ref={u.consumer} showKind={false} />
          <span class="oe-arrow" aria-hidden="true">→</span><span class="visually-hidden">consumes from</span>
          <!-- Arrow side: the provider's compliance is not what this row is about. -->
          <EntityLink ref={u.provider} showStatus={false} showKind={false} />
          <IdentityBadge label={VIA[u.via] ?? u.via} tone="neutral" />
          {#if u.rangeStatus}<IdentityBadge label={u.rangeStatus} tone={RANGE_TONE[u.rangeStatus] ?? 'neutral'} title={acceptsLabel(u.compatibility)} describe />{/if}
          <LifecycleBadge lifecycle={u.providerLifecycle} detail={false} />
          {#if sb}<IdentityBadge label={sb.label} tone={sb.tone} title={sb.title} describe />{/if}
          {#if lb}<IdentityBadge label={lb.label} tone={lb.tone} title={lb.title} describe />{/if}
          <ProvisioningBadges statuses={u.provisioning ?? []} selected={picked?.row === ui ? picked.i : -1}
            onselect={(i) => pick(ui, i)} />
        </li>
      {/each}
    </ul>
  </PreviewSection>
  {#if pickedUse}
    {@const who = serviceKeyName(pickedUse.consumer?.key ?? '')}
    <section class="inset-card oe-request" aria-labelledby="oe-request-h" data-testid="offering-request">
      <h2 id="oe-request-h" class="t-subsection-title">Request: {key} for <bdi>{who}</bdi></h2>
      {#if requestedBy}<p class="oe-note"><ActorLine event={requestedBy} /></p>{/if}
      <div class="oe-col" data-testid="offering-request-values">
        <span class="oe-k">What did the request choose? (declared)</span>
        {#if !chosenHere}<p class="oe-note">Reading what {who} declares…</p>
        {:else if chosenHere.failed}<p class="oe-note">Pacto could not read what {who} declares, so its choices are unknown.</p>
        {:else if chosenHere.values.length}
          <dl class="oe-values">{#each chosenHere.values as v, vi (`${v.key}:${vi}`)}<dt><bdi title={v.key}>{v.key}</bdi></dt><dd><bdi title={v.value}>{v.value}</bdi></dd>{/each}</dl>
          {#if chosenHere.truncated}<p class="oe-note">More values are declared than the preview shows.</p>{/if}
        {:else}<p class="oe-note">It sets no values: the offering's defaults apply, as each provider's Configuration above says.</p>{/if}
      </div>
      <p class="oe-note" data-testid="offering-request-environments">{stageEnvs.length ? `Environments: ${andList(stageEnvs, 6)}, from its Stages.` : requestEnvs.length ? `Environments: ${andList(requestEnvs, 6)} (observed).` : 'No Stage or provider names an environment for this request.'}</p>
      {#if pickedRequest}
        <OfferingUseFigure consumer={who} request={pickedRequest}
          useKey={`${pickedUse.consumer?.key}:${pickedUse.provider?.key}:${pickedUse.via}:${picked?.i}`} />
      {/if}
      <AuditCard object={who} bind:events={requestEvents} level={3} />
    </section>
  {/if}
  <!-- Outside the section so the count shows when the list is empty; the empty text above stays true. -->
  {#if unresolved > 0}
    <p class="oe-note" data-testid="unresolved-uses" data-field={df(O, 'unresolvedUses.count', 'unresolvedUses.provenance', 'unresolvedUses.reason')}>
      <IdentityBadge label={d.unresolvedUses?.provenance || 'inferred'} tone="info" title="Matched by the reference's repository or name" describe />
      {formatCount(unresolved)} declared {unresolved === 1 ? 'use' : 'uses'} may name a provider of this offering but did not resolve{#if d.unresolvedUses?.reason}: <bdi>{d.unresolvedUses.reason}</bdi>{/if}.
      <a href={UNRESOLVED_DOCS} target="_blank" rel="noopener noreferrer">How Pacto resolves a use</a>
    </p>
  {/if}
  <!-- Outside the section so the count shows when every consumer is hidden. -->
  {#if hiddenConsumers > 0}<p class="oe-note" data-testid="hidden-consumers" data-field={df(O, 'hiddenConsumers')}>{formatCount(hiddenConsumers)} {hiddenConsumers === 1 ? 'consumer' : 'consumers'} you may not see</p>{/if}

  <PreviewSection title="Adapters reporting" summary="Who reports on these requests?" total={adapters.total ?? 0} count={adapters.count ?? 0} truncated={adapters.truncated}
    empty={hiddenConsumers > 0 ? 'No adapter has reported on the requests you can see. Provisioning status is Unknown.' : 'No adapter has reported. Provisioning status is Unknown.'}
    help="The programs that report what they provisioned for these requests, as their reports name them. The provider is the service that declares the offering.">
    <div class="oe-adapters-box"><ul class="oe-adapters" data-testid="offering-adapters" data-field={previewFields(O, 'adapters')}>
      {#each adapters.items ?? [] as a, ai (`${a.provider}:${a.producer}:${a.verified}:${ai}`)}
        <li class="inset-card oe-adapter" data-testid="offering-adapter">
          <div class="oe-head" title={adapterLine(a)}>
            {#if a.provider}<bdi class="oe-name" title={a.provider}>{a.provider}</bdi>{:else}<span class="oe-unnamed">unnamed adapter</span>{/if}
            {#if a.producer}<span class="oe-by">by <bdi class="oe-name" title={a.producer}>{a.producer}</bdi></span>{/if}
            {#if a.verified}<IdentityBadge label="signed" tone="ok" title="Reported through signed evidence" describe />
            {:else}<IdentityBadge label="unsigned" tone="info" title="Reported through the unsigned target-state file" describe />{/if}
            <IdentityBadge label="observed" tone="info" title="Observed from the adapter's reports" describe />
            {#if a.disagrees > 0}<IdentityBadge label={`disagrees on ${formatCount(a.disagrees)}`} tone="warn" title="Requests where another adapter reports a different phase, so their status is Unknown" describe />{/if}
          </div>
          {#if (a.environments ?? []).length}
            <div class="oe-row"><span class="oe-k">Environments</span>{#each a.environments as e, ei (`${e}:${ei}`)}<bdi class="oe-env" title={e}>{e}</bdi>{/each}</div>
          {/if}
          <div class="oe-row">
            {#each BUCKETS.filter((k) => a.phases?.[k]) as k (k)}
              <IdentityBadge label={`${PHASE_WORDS[k]} ${formatCount(a.phases[k])}${k === 'ready' && !a.verified ? ' (unsigned)' : ''}`} tone={phaseTone(BUCKET_PHASE[k], a.verified)} />
            {/each}
          </div>
          <span class="oe-note" data-testid="adapter-last" title={a.lastReportedAt ? formatDateTime(a.lastReportedAt) : 'No report time'}>{a.lastReportedAt ? `last reported ${formatRelative(a.lastReportedAt)}` : 'last reported at an unknown time'}</span>
        </li>
      {/each}
    </ul></div>
  </PreviewSection>
  {#if (adapters.conflicting ?? 0) > 0}<p class="oe-note" data-testid="adapters-conflicting" data-field={df(O, 'adapters.conflicting')}>{countOf(adapters.conflicting, 'request')} where adapters disagree, so their status is Unknown</p>{/if}
  {#if (adapters.unattributed ?? 0) > 0}<p class="oe-note" data-testid="adapters-unattributed" data-field={df(O, 'adapters.unattributed')}>{countOf(adapters.unattributed, 'request')} no adapter reports on</p>{/if}

  <PreviewSection title="Also calling a provider" total={observed.total ?? 0} count={observed.count ?? 0} truncated={observed.truncated}
    empty="No observation source saw an undeclared caller. A caller outside the observed sources is not seen." emptyBody={hiddenObserved > 0 ? hiddenObservedNote : null}
    help="Callers an observation source saw reaching a provider of this offering without declaring it. Observed, never declared.">
    <ul class="oe-uses" data-testid="observed-consumers" data-field={previewFields(O, 'observedConsumers')}>
      {#each observed.items ?? [] as o, oi (`${o.consumer?.key ?? o.caller}:${o.provider?.key}:${oi}`)}
        <li data-testid="observed-consumer">
          <!-- An uncontracted caller links to the inferred service behind it when there is one. -->
          {#if o.consumer}<EntityLink ref={o.consumer} showKind={false} />{:else}<bdi class="oe-name" title={o.caller}>{o.caller}</bdi>{/if}
          {#if o.uncontracted}<IdentityBadge label="uncontracted" tone="neutral" title="No contract describes this caller" describe />{/if}
          <span class="oe-arrow" aria-hidden="true">→</span><span class="visually-hidden">calls</span>
          <!-- Arrow side: the provider's compliance is not what this row is about. -->
          <EntityLink ref={o.provider} showStatus={false} showKind={false} />
          <IdentityBadge label="observed" tone="info" />
          {#if o.stale}<IdentityBadge label="stale" tone="warn" title="Last seen more than 24h before asOf" describe />{/if}
          <span class="oe-note">{o.lastSeen ? `last seen ${formatRelative(o.lastSeen)}` : 'last seen unknown'}</span>
          <!-- An uncontracted caller Pacto infers a service for opens its Declare panel. -->
          {#if declareTarget(o.nextAction, o.consumer)}<NextActionLink action={o.nextAction} subject={o.consumer} />{/if}
        </li>
      {/each}
    </ul>
    {#if observed.truncated}<p class="oe-note">+{formatCount((observed.total ?? 0) - (observed.count ?? 0))} more callers</p>{/if}
  </PreviewSection>
  <!-- With nothing visible to list, the section body is this note and never the empty copy. -->
  {#snippet hiddenObservedNote()}<p class="oe-note" data-testid="hidden-observed-consumers" data-field={df(O, 'hiddenObservedConsumers')}>{countOf(hiddenObserved, 'caller')} you may not see</p>{/snippet}
  {#if hiddenObserved > 0 && (observed.total ?? 0) > 0}{@render hiddenObservedNote()}{/if}

  <p class="oe-foot t-body-2">Pacto validates what consumers request and shows what providers report. Provisioning runs in your platform's tools. <a href={DOCS} target="_blank" rel="noopener noreferrer">Provision infrastructure through contracts</a></p>
</div>

<style>
  .offering-entity { display: flex; flex-direction: column; gap: var(--sp-4); min-width: 0; }
  .oe-providers, .oe-uses, .oe-ifaces { list-style: none; margin: 0; padding: 0; }
  .oe-providers { display: flex; flex-direction: column; gap: var(--sp-3); }
  .oe-provider { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .oe-head, .oe-row, .oe-uses li, .oe-ifaces li { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-width: 0; }
  .oe-col { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .oe-ifaces, .oe-uses { display: flex; flex-direction: column; gap: var(--sp-1); }
  .oe-summary { margin: 0; color: var(--c-text-2); overflow-wrap: anywhere; }
  .oe-name, .oe-ref { font-weight: 600; overflow-wrap: anywhere; min-width: 0; }
  .oe-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .oe-note, .oe-caption { color: var(--c-text-3); font-size: var(--text-sm); overflow-wrap: anywhere; }
  .oe-note { margin: 0; }
  .oe-pub { display: flex; align-items: center; gap: var(--sp-1); min-width: 0; }
  .oe-pub-verified { color: var(--c-text-2); }
  .oe-pub .cell-clip { min-width: 0; }
  .oe-hatch { display: inline-block; inline-size: 0.75em; block-size: 0.75em; margin-inline-end: var(--sp-1); border-radius: 2px; vertical-align: middle; box-shadow: inset 0 0 0 1px var(--c-neutral); }
  .oe-arrow { color: var(--c-text-3); }
  /* The snippet scrolls by itself and never widens the page. */
  .oe-expose { display: inline-flex; gap: var(--sp-1); align-items: center; }
  .oe-slots { margin: 0; padding-left: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-1); }
  .consume-snippet { margin: 0; padding: var(--sp-2) var(--sp-3); max-width: 100%; overflow-x: auto; background: var(--c-surface-inset); border: 1px solid var(--c-border); border-radius: var(--radius-sm); font-size: var(--text-sm); }
  .oe-foot { margin: 0; color: var(--c-text-3); }
  /* Adapter cards flow into as many columns as fit and stack in a narrow container. */
  .oe-adapters-box { container-type: inline-size; min-width: 0; }
  .oe-adapters { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fit, minmax(min(28ch, 100%), 1fr)); }
  @container (max-width: 40ch) { .oe-adapters { grid-template-columns: minmax(0, 1fr); } }
  .oe-adapter { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .oe-env { overflow-wrap: anywhere; min-width: 0; font-size: var(--text-sm); }
  .oe-by { color: var(--c-text-2); overflow-wrap: anywhere; min-width: 0; }
  .oe-unnamed { color: var(--c-text-3); font-style: italic; }
  .oe-targets { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fill, minmax(min(28ch, 100%), 1fr)); }
  .oe-target { display: flex; align-items: center; gap: var(--sp-1) var(--sp-2); flex-wrap: wrap; min-width: 0; }
  .oe-request { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .oe-request h2 { margin: 0; overflow-wrap: anywhere; }
  .oe-values { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); margin: 0; font-size: var(--text-sm); }
  .oe-values dt { color: var(--c-text-3); overflow-wrap: anywhere; }
  .oe-values dd { margin: 0; overflow-wrap: anywhere; }
</style>
