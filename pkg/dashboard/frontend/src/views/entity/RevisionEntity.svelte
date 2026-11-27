<script>
  import { formatCount, countOf } from '../../lib/format.ts';
  import { retrievabilityLabel, retrievabilityTone } from '../../lib/entityLabels.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import OwnershipFact from '../../components/OwnershipFact.svelte';
  import Copyable from '../../components/Copyable.svelte';
  import IdentityBadge from '../../components/IdentityBadge.svelte';
  import PreviewSection from '../../components/PreviewSection.svelte';
  import RelationshipList from '../../components/RelationshipList.svelte';
  import FindingList from '../../components/FindingList.svelte';
  import LimitationsSection from '../../components/LimitationsSection.svelte';
  import HorizontalBars from '../../components/viz/HorizontalBars.svelte';
  import HelpTip from '../../components/HelpTip.svelte';
  import EnvironmentList from '../../components/EnvironmentList.svelte';
  import PolicyList from '../../components/PolicyList.svelte';
  import ConfigurationList from '../../components/ConfigurationList.svelte';
  import InferredFieldList from '../../components/InferredFieldList.svelte';
  import BundleProvenance from '../../components/BundleProvenance.svelte';
  import ProvenanceMark from '../../components/ProvenanceMark.svelte';
  import { stageBadge } from '../../lib/behavior.ts';
  import { joinAnd } from '../../lib/answers.ts';
  import { formatDate, formatWhen } from '../../lib/dateFormat.ts';
  import { fleetEntityListUrl } from '../../lib/router.ts';
  import RevisionFigures from '../../components/figure/RevisionFigures.svelte';
  import DeliveryLifecycle from '../../components/DeliveryLifecycle.svelte';
  import StageOffers from '../../components/StageOffers.svelte';
  import { stageRowsOf, artifactOf, promotes } from '../../lib/delivery.ts';
  import { declarationLine, declarationNote, declarationParts } from '../../lib/declaration.ts';
  import StatusStrip from '../../components/StatusStrip.svelte';
  import Fold from '../../components/Fold.svelte';
  import CardList from '../../components/CardList.svelte';
  import FocusFigure from '../../components/figure/FocusFigure.svelte';
  import CompletenessRing from '../../components/figure/CompletenessRing.svelte';
  import ContractInterfaces from '../../components/ContractInterfaces.svelte';
  import DependencyPanel from '../../components/DependencyPanel.svelte';
  import { partState } from '../../lib/status.ts';
  import { signatureState } from '../../lib/distributions.ts';
  import { completenessText, COMPLETENESS_STATE } from '../../lib/entityLabels.ts';
  import { offersSide, needsSide, contractSummary, optionalCount } from '../../lib/contractPage.ts';
  import { contractUrl, fleetEntityUrl, hashForHref } from '../../lib/router.ts';
  import { hashParam } from '../../lib/hashQuery.svelte.ts';
  import { df, previewFields } from '../../lib/serviceCore.ts';

  // The revision page: an IMMUTABLE version of the service contract, not a deployment,
  // and the CONTRACT INSPECTOR -- the one place a user reads what this exact revision
  // actually declares. It renders the declared interfaces with their API operations,
  // configuration scopes with their bounded values, policies, capabilities and their
  // bindings, workload and state, ownership, readiness (score AND the derived checks),
  // declared dependencies, skills and docs, validation, provenance, exact + inferred
  // targets, and previous/next revisions.
  //
  // It used to reduce the first four of those to four count chips ("3 Interfaces"),
  // which made the page a dead end: the count was the end of the interface experience.
  // Counts are now section headers over the content itself.
  //
  // Content retrievability is shown as its OWN dimension: the revision is immutable,
  // but its content may not be retrievable -- we never call non-retrievable content
  // "immutable" just because the revision is known. Most of what lives in the bundle
  // FILES rather than in the contract (the raw OpenAPI document, skill bodies, the
  // SBOM) is not retained by the snapshot, so this page shows the declared PATH to it
  // and never pretends to have read it. Documentation and policy and configuration
  // schemas are the exceptions: RevisionDocs reads one doc body on demand, and the
  // backend reads schema content when this page is requested.
  // `deliveryState` is whether this dashboard serves delivery: only 'enabled' asks
  // for the revision's way through its service's Stages and the promote of its artifact.
  // `correlation` is the investigation's ticket or incident id (the URL's correlationID).
  let { detail, deliveryState = 'unknown', miraURL = '', correlation = '' } = $props();
  const d = $derived(detail.revision ?? {});
  const id = $derived(d.identity ?? {});
  const r = $derived(d.readiness ?? null);
  const o = $derived(d.ownership ?? null);
  const prov = $derived(d.provenance ?? {});
  const state = $derived(d.state ?? null);
  // The parent ServiceKey comes from the backend ref, never parsed out of the revision
  // key: a RevisionKey is not a ServiceKey with a suffix.
  let noDelivery = $state(false);
  // The promote a Stage offers of THIS content: its artifact is the one whose contract
  // is this revision's digest, so another artifact of the same version is never offered.
  let offers = $state(null);
  $effect(() => {
    offers = null;
    const ask = { service: d.service?.label ?? '', domain: d.service?.domain ?? '', digest: id.digest ?? '' };
    if (deliveryState !== 'enabled' || !ask.service || !ask.digest) return;
    Promise.all([stageRowsOf(ask.service, ask.domain), artifactOf(ask.service, ask.domain, ask.digest)]).then(([rows, artifact]) => {
      if (ask.digest === id.digest) offers = { rows, match: promotes(artifact) };
    });
  });
  const findingsSummary = (p) => (p.truncated ? 'discovery stopped after 5000 files; results are partial' : `${formatCount(p.total)} ${p.total === 1 ? 'discovery finding' : 'discovery findings'}`);
  const breaksHidden = (n) => (n ? `${n === 1 ? '1 consumer' : `${formatCount(n)} consumers`} hidden by your Kubernetes permissions.` : 'No consumer you may see.');
  const historyHref = $derived(d.service?.key ? fleetEntityListUrl('revision', { service: d.service.key }) : '');

  // The SBOM summary. The backend already bucketed every package by license over the
  // COMPLETE inventory and folded the long tail into `otherLicensed`, so the rows are
  // read verbatim and the tail becomes one honestly-named row rather than disappearing.
  const sbom = $derived(d.sbom ?? null);
  const SBOM_FORMATS = { spdx: 'SPDX', cyclonedx: 'CycloneDX' };
  const sbomFormat = $derived(SBOM_FORMATS[sbom?.format] ?? (sbom?.format || 'Unrecognized'));
  const sbomDir = $derived(sbom?.format === 'cyclonedx' ? 'sbom/*.cdx.json' : 'sbom/*.spdx.json');
  const licenseRows = $derived([
    ...(sbom?.licenses ?? []).map((l) => ({ label: l.license, value: l.count, tone: l.license === 'unspecified' ? 'warn' : 'info' })),
    ...(sbom?.otherLicensed ? [{ label: 'Less common licenses', value: sbom.otherLicensed, tone: 'neutral' }] : []),
  ]);
  // What the revision declares is inspection detail on a page about one item, so a
  // declared section opens on request and the empty ones share a single line instead of
  // three cards that each say "none".
  const declaredEmpty = $derived(joinAnd([
    (d.interfaces?.count ?? 0) === 0 ? 'interfaces' : '',
    (d.configurations?.count ?? 0) === 0 ? 'configuration' : '',
    (d.policies?.count ?? 0) === 0 ? 'policies' : '',
    (d.environments?.total ?? 0) === 0 ? 'environments' : '',
  ].filter(Boolean), 'or'));

  // The interfaces section opens on request, so its closed line says when some of them
  // are being retired: that is the part of the list a consumer has to act on.
  // The counts come from the backend over every interface, not the bounded preview.
  const ifaceSummary = $derived.by(() => {
    const all = d.interfaces?.deprecated ?? 0;
    const past = d.interfaces?.pastSunset ?? 0;
    return joinAnd([
      all - past ? `${formatCount(all - past)} deprecated` : '',
      past ? `${formatCount(past)} past sunset` : '',
    ].filter(Boolean), 'and');
  });

  // The environments stage of a revision that declares none has nothing to say, nor has
  // the configuration-refs stage of one that references no configuration.
  const stages = $derived((d.stages ?? []).filter((st) => (st.name !== 'environments' || (d.environments?.total ?? 0) > 0)
    && !(st.name === 'configuration-refs' && st.status === 'skip' && st.reason === 'no configuration references')));

  // The environments check: a failure or a value set Pacto could not check stays open;
  // a clean run is inspection detail.
  const envItems = $derived(d.environments?.items ?? []);
  // The counts come from the backend over every environment, not the bounded preview, so
  // a failure past the preview never reads as "Every environment passed".
  const envCounts = $derived({ fail: d.environments?.failed ?? 0, unverified: d.environments?.unverified ?? 0, skip: d.environments?.skipped ?? 0 });
  const envCount = (status) => envCounts[status];
  const envFailed = $derived(envCounts.fail);
  const envOpen = $derived(envCounts.fail + envCounts.unverified + envCounts.skip > 0);
  const envSummary = $derived(envOpen
    ? joinAnd([['fail', 'failed'], ['unverified', 'not verified'], ['skip', 'not checked']]
      .map(([st, word]) => (envCount(st) ? `${formatCount(envCount(st))} ${word}` : '')).filter(Boolean), 'and')
    : 'Every environment passed');
  // An extension row with a check says who reported on it, each producer isolated in its
  // own <bdi>; the tip names producer, key and time. A row without a check is
  // unverified, which the section already says.
  const CHECK_VERBS = { covered: 'Checked by', failing: 'Reported absent by' };
  const checkProducers = (k) => (k.state === 'failing' && k.producers?.length ? k.producers : [k.producer]);
  const andSep = (j, n) => (j === 0 ? '' : j === n - 1 ? ' and ' : ', ');
  // Backend reasons start with a plain word, never an identifier, so capitalizing is safe.
  const sentence = (t) => (t ? `${t[0].toUpperCase()}${t.slice(1)}${t.endsWith('.') ? '' : '.'}` : '');
  function checkTip(k) {
    const last = [k.producer, k.producerKeyId && `(key ${k.producerKeyId})`, k.asOf && formatWhen(k.asOf)].filter(Boolean).join(' ');
    const said = k.state === 'unknown' ? [sentence(k.reason), last && `Last report: ${last}.`]
      : [`${k.producer} (key ${k.producerKeyId}) reported it ${k.state === 'covered' ? 'present' : 'absent'} ${formatWhen(k.asOf)} through a signed report.`];
    return [...said, k.source && `Source: ${k.source}.`].filter(Boolean).join(' ');
  }

  // The contract page (#600 P18): the header, its status strip and the figure of what
  // this contract offers and needs read the server's entityStatus and payload only.
  const P = 'ProductRevisionDetail';
  const key = $derived(detail.entity?.key ?? '');
  const asOf = $derived(detail.meta?.asOf ?? '');
  const es = $derived(detail.entityStatus ?? null);
  const contractPart = $derived(es ? partState(es.parts?.find((p) => p.name === 'contract')?.state) : (d.valid ? 'ok' : 'err'));
  const VALID_WORD = { ok: 'Valid', warn: 'Valid with warnings', err: 'Invalid', unknown: 'Validity unknown' };
  const bundleSig = $derived(prov.bundle?.signature ?? null);
  // No source that read this revision checks signatures: the chip says not checked.
  const sig = $derived(signatureState(prov.bundle ? bundleSig : null));
  const repository = $derived(bundleSig?.signerRepository || d.declaration?.repository || '');
  const repoHref = $derived(/^https:\/\//.test(repository) ? repository : '');
  const life = $derived(d.lifecycle ?? null);
  const offersFig = $derived(offersSide(key, d.interfaces, asOf));
  const needsAll = $derived(needsSide(key, d.dependencies, d.unresolvedDependencies));
  // Three a side keep the figure inside its budget of twenty marks; the rest open in the folds below.
  const SIDE = 3;
  const offersCut = $derived({ ...offersFig, nodes: offersFig.nodes.slice(0, SIDE), moreHref: contractUrl(key, { section: 'interfaces' }), moreWords: 'more in Interfaces and operations' });
  const needsCut = $derived({ ...needsAll, nodes: needsAll.nodes.slice(0, SIDE), moreHref: contractUrl(key, { section: 'dependencies' }), moreWords: 'more in Dependencies' });
  const figSummary = $derived(contractSummary(d.interfaces, needsAll, optionalCount(d.dependencies, key), d.hiddenDependencies ?? 0));
  const FIG_KEY = [
    { label: 'Required dependency', line: 'obs' },
    { label: 'Optional: dashed and named optional', line: 'proj' },
    { label: 'Unresolved: no service Pacto knows provides it', line: 'broken' },
    { glyph: '✕', label: 'Outside the accepted range, or past its sunset', tone: 'err' },
    { glyph: '▲', label: 'Deprecated interface', tone: 'warn' },
    { glyph: '?', label: 'Range or operations unknown', tone: 'neutral' },
  ];
  const completeness = $derived(d.contractCompleteness ?? null);
  const sectionWord = (k) => k[0].toUpperCase() + k.slice(1);
  // The dependency panel and the folds the URL opens (dep, iface, opm, opp, section).
  const depKey = $derived(hashParam('dep'));
  const depEdge = $derived(depKey ? (d.dependencies?.items ?? []).find((e) => e.to?.key === depKey) ?? null : null);
  const section = $derived(hashParam('section'));
  const ifaceOpen = $derived(section === 'interfaces' || !!hashParam('iface') || !!hashParam('opm') || !!hashParam('opp'));
  const depsOpen = $derived(section === 'dependencies' || !!depKey);
  const depsMeta = $derived([
    countOf((d.dependencies?.total ?? 0) + (d.unresolvedDependencies?.total ?? 0), 'dependency', 'dependencies'),
    d.unresolvedDependencies?.total ? `${formatCount(d.unresolvedDependencies.total)} unresolved or external` : '',
    d.hiddenDependencies ? `${formatCount(d.hiddenDependencies)} hidden` : '',
  ].filter(Boolean).join(' · '));
  const ifaceMeta = $derived([countOf(d.interfaces?.total ?? 0, 'interface'), ifaceSummary].filter(Boolean).join(' · '));
  // Running here: the targets that run this revision, exact matches first.
  const running = $derived([
    ...(d.exactTargets?.items ?? []).map((t) => ({ ...t, match: 'Exact match' })),
    ...(d.inferredTargets?.items ?? []).map((t) => ({ ...t, match: 'Inferred match' })),
  ]);
  const runningTotal = $derived((d.exactTargets?.total ?? 0) + (d.inferredTargets?.total ?? 0));
  const HEAD_FIELDS = [
    'pactoVersion', 'service.name', 'service.version', 'service.domain', 'service.external',
    df(P, 'version', 'pactoVersion', 'pactoVersionCurrent', 'pactoVersionUnknown', 'migratedFrom', 'current',
      'identity.digest', 'identity.identityClass', 'identity.requestedRef', 'identity.resolvedRef', 'identity.retrievable'),
  ].join(' ');
  const OWNER_FIELDS = ['service.owner.team', 'service.owner.dri', df(P, 'ownership.blocked', 'ownership.conflictReason', 'ownership.conflicts', 'ownership.contacts', 'ownership.declared', 'ownership.inferred', 'ownership.owner', 'ownership.provenance', 'ownership.ref', 'ownership.source', 'ownership.unknown')].join(' ');
  const DEP_FIELDS = ['name', 'ref', 'required', 'compatibility', ...['interface', 'profile', 'delivery', 'ordering', 'dedupeWindow', 'retention', 'idempotent', 'timeout'].map((g) => `requires[].${g}`)]
    .map((f) => `dependencies[].${f}`).join(' ');
</script>

<div class="rev-entity">
  <!-- The header facts (#600 P18): the service and version, whether this is the
       current contract, its signature and validity, owner and repository, the full
       digest and the Pacto version it declares. -->
  <section class="re-facts re-head" aria-label="About this contract" data-testid="revision-head" data-field={HEAD_FIELDS}>
    <div class="re-fact" data-field-ref="{P}:service"><span class="re-k">Service</span><EntityLink ref={d.service} showStatus={false} showKind={false} /></div>
    {#if d.version}<div class="re-fact"><span class="re-k">Version</span><span>{d.version}</span></div>{:else}<div class="re-fact"><span class="re-none">Version not declared</span></div>{/if}
    {#if d.current}
      <span class="re-chip" data-testid="revision-current" data-state="ok">Current</span>
    {:else}
      <span class="re-chip" data-testid="revision-current" data-state="unknown" data-field-ref="{P}:currentRevision">Not current{#if d.currentRevision}: <a href={d.currentRevision.href ? hashForHref(d.currentRevision.href) : fleetEntityUrl('revision', d.currentRevision.key)} data-testid="revision-current-link">open {d.currentRevision.version || d.currentRevision.label || 'the current one'}</a>{/if}</span>
    {/if}
    <span class="re-chip" data-testid="revision-signature" data-state={sig.tone === 'ok' ? 'ok' : sig.tone === 'err' ? 'err' : 'unknown'} title={bundleSig?.reason || sig.label}>{sig.label}</span>
    <span class="re-chip" data-testid="revision-valid" data-state={contractPart}>{VALID_WORD[contractPart]}</span>
    <!-- The wire field is `pactoVersion`; uppercased as a label it read as PACTOVERSION,
         a field name sitting in a row of English words. The API already documents it as
         "Pacto version". -->
    <!-- Behind or unknown is this Pacto's view of the declared version, so the titles say whose. -->
    {#if d.pactoVersion}<div class="re-fact"><span class="re-k">Pacto version</span><span>{d.pactoVersion}</span>{#if d.migratedFrom}<span class="re-muted"><bdi>migrated from {d.migratedFrom}</bdi></span>{/if}{#if d.pactoVersionUnknown}<IdentityBadge label="unknown version" tone="neutral" title={`This revision declares pactoVersion ${d.pactoVersion}, which this Pacto does not know. The latest version it knows is ${d.pactoVersionCurrent}.`} describe />{:else if d.pactoVersionCurrent}<IdentityBadge label={`behind ${d.pactoVersionCurrent}`} tone="neutral" title={`This revision declares pactoVersion ${d.pactoVersion}. The latest version this Pacto knows is ${d.pactoVersionCurrent}.`} describe />{/if}{#if d.migratedFrom}<ProvenanceMark label="inferred pactoVersion migration" text={`Inferred, not declared: pacto.inferred.yaml in this bundle records that its pacto.yaml was written as pactoVersion ${d.migratedFrom} and published as ${d.pactoVersion}.`} />{/if}</div>{/if}
    {#if stages.length > 0}
      <!-- How each validation stage ended, so "Invalid" above says where it stopped and a
           stage that did not run is never read as a pass. -->
      <div class="re-fact" data-testid="revision-stages">
        <span class="re-k">Checks</span>
        <ul class="re-stages" aria-label="Validation stages">
          {#each stages as st (st.name)}{@const b = stageBadge(st)}<li><IdentityBadge label={b.label} tone={b.tone} title={b.title} /></li>{/each}
        </ul>
      </div>
    {/if}
    <div class="re-fact"><span class="re-k">Content</span><IdentityBadge label={retrievabilityLabel(id.identityClass, id.retrievable)} tone={retrievabilityTone(id.identityClass, id.retrievable)} /></div>
    {#if o}
      <div class="re-fact" data-testid="revision-owner" data-field={OWNER_FIELDS}>
        <span class="re-k">Owner</span>
        <OwnershipFact ownership={o} />
      </div>
    {/if}
    {#if repository}
      <div class="re-fact" data-testid="revision-repository">
        <span class="re-k">Repository</span>
        {#if repoHref}<a href={repoHref} target="_blank" rel="noopener noreferrer"><bdi>{repository}</bdi></a>{:else}<bdi class="re-code">{repository}</bdi>{/if}
      </div>
    {/if}
    {#if id.digest}<div class="re-fact re-digest" data-testid="revision-digest"><span class="re-k">Digest</span><Copyable value={id.digest} /></div>{/if}
    {#if bundleSig?.signer}<div class="re-fact" data-testid="revision-signer"><span class="re-k">Signer</span><bdi class="re-code">{bundleSig.signer}</bdi></div>{/if}
  </section>

  {#if life?.deprecated}
    <!-- G10: a deprecated contract says so before anything else, with its successor. -->
    <p class="re-deprecated t-body-2" role="status" data-testid="revision-deprecated" data-field="service.lifecycle.deprecated service.lifecycle.sunset service.lifecycle.successor {df(P, 'lifecycle.deprecated', 'lifecycle.successor', 'lifecycle.sunset')}">
      <strong>Deprecated</strong> since {life.deprecated}{life.sunset ? `, sunset ${life.sunset}` : ''}.
      {#if life.successor}Use <a href={fleetEntityUrl('service', life.successor)}><bdi>{life.successor}</bdi></a> instead.{/if}
    </p>
  {/if}

  {#if es}<StatusStrip status={es} />{/if}

  {#if d.inferred?.length || d.inferredUnreadable || d.discoveryFindings?.total || d.declaration}
    <!-- What the contract left out and Pacto implied (pactoVersion 2.5): muted rows, each
         with one mark whose note says where it came from, so an inferred value is never
         shown as a declared one. -->
    <section class="re-inferred" data-testid="revision-inferred" aria-label="Inferred">
      <span class="re-k">Inferred</span>
      {#if d.declaration}
        <!-- Who declared this revision from an inferred service: one muted line, the rest
             in the mark's note. Shown even when every cluster field was dropped. -->
        <p class="re-muted re-declaration" data-testid="inferred-declaration">{#if declarationParts(d).href}{@const dp = declarationParts(d)}<bdi>{dp.before}<a href={dp.href}>{dp.link}</a>{dp.after}</bdi>{:else}<bdi>{declarationLine(d)}</bdi>{/if} <ProvenanceMark label="About this declaration" text={declarationNote(d)} /></p>
      {/if}
      {#if d.inferred?.length || d.inferredUnreadable}
        <InferredFieldList items={d.inferred ?? []} total={d.inferredTotal ?? 0} unreadable={!!d.inferredUnreadable} />
      {/if}
      {#if d.discoveryFindings?.total}
        <!-- What discovery could not read or choose: inspection detail, so closed. One line
             can raise two findings, so rows are keyed by position. -->
        <details class="disclosure" data-testid="revision-discovery-findings">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{findingsSummary(d.discoveryFindings)}</summary>
          <ul class="re-findings-list t-meta">
            {#each d.discoveryFindings.items ?? [] as f, i (i)}
              <li><code>{f.code}</code> <bdi class="re-path" title={f.source}>{f.source}</bdi> {f.message}</li>
            {/each}
          </ul>
          {#if d.discoveryFindings.total > (d.discoveryFindings.items?.length ?? 0)}
            <p class="t-meta">and {formatCount(d.discoveryFindings.total - (d.discoveryFindings.items?.length ?? 0))} more</p>
          {/if}
        </details>
      {/if}
    </section>
  {/if}

  <!-- What this contract offers and needs (#600 P18): interfaces on the left with their
       schema type, visibility and port; dependencies on the right with the range they
       accept and the version their provider runs. A provider opens its panel here. -->
  <div class="re-lead" data-testid="contract-figure" data-field="{df(P, 'hiddenDependencies', 'contractCompleteness.asOf', 'contractCompleteness.completeness', 'contractCompleteness.percentComplete', 'contractCompleteness.sections')} {previewFields(P, 'unresolvedDependencies')}">
    <FocusFigure id="contract" question={`What does ${[d.service?.label || 'this service', d.version].filter(Boolean).join(' ')} offer, and what does it need?`}
      summary={figSummary} key={FIG_KEY} center={{ label: `${d.service?.label || key} ${d.version || ''}`.trim(), sub: sig.label, tone: contractPart, kind: 'revision' }}
      left={offersCut} right={needsCut} />
    {#if completeness?.sections?.length}
      <aside class="re-ring" aria-label="How complete this contract is" data-testid="contract-completeness">
        <CompletenessRing sections={completeness.sections} />
        <dl class="re-ring-rows">
          {#each completeness.sections as x (x.section)}
            <div class="re-ring-row" data-state={x.state}><dt>{sectionWord(x.section)}</dt><dd>{COMPLETENESS_STATE[x.state] ?? x.state} <ProvenanceMark label={`How complete ${x.section} is`} text={completenessText(x)} /></dd></div>
          {/each}
        </dl>
      </aside>
    {/if}
  </div>

  {#if depEdge}<DependencyPanel edge={depEdge} revisionKey={key} />{/if}

  <RevisionFigures {stages} revision={d} self={detail.entity?.key ?? ''} service={d.service?.label ?? ''} {historyHref} />

  {#if deliveryState === 'enabled' && id.digest && d.service?.label && !noDelivery}
    <!-- Delivery: this revision's artifact on its service's Stages, as an HTML list
         (the Rail above is the Validation Rail; delivery draws no figure here). -->
    <section class="re-delivery" id="sec-delivery" data-toc="Delivery" data-testid="revision-delivery" aria-labelledby="re-delivery-title">
      <h2 id="re-delivery-title" class="t-section-title">Delivery</h2>
      {#key id.digest}
        <DeliveryLifecycle query={{ service: d.service.label, domain: d.service.domain ?? '', contract: id.digest }} subject="revision" {miraURL} onUnavailable={() => { noDelivery = true; }} />
      {/key}
      {#if offers}<StageOffers rows={offers.rows} service={d.service.label} match={offers.match} onlyAvailable labelPrefix="Plan" {correlation} />{/if}
    </section>
  {/if}

  {#if id.resolvedRef || id.requestedRef}
    <!-- The immutable content identity, in full and still copyable, one click away. Three rows of 71-character hex were the second thing on the
         page and the first thing every reader scrolled past; the badge in the facts
         strip above already says whether that content is retrievable, which is the part
         that changes what you do next. -->
    <details class="re-identity disclosure" data-testid="revision-identity">
      <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>Content references</summary>
      <div class="re-idrows">
        {#if id.resolvedRef}<div class="re-idrow"><span class="re-k">Resolved ref</span><Copyable value={id.resolvedRef} /></div>{/if}
        {#if id.requestedRef && id.requestedRef !== id.resolvedRef}<div class="re-idrow"><span class="re-k">Requested ref</span><Copyable value={id.requestedRef} /></div>{/if}
      </div>
    </details>
  {/if}

  {#if o?.contacts?.count}
    <!-- The declared contact block, on the entity that declared it. The facts strip
         above answers WHO owns this (or says there is no identity to route to); this
         answers HOW to reach whoever that is, which for a contacts-only owner is the
         entire declaration and was previously unreadable anywhere in the product.
         It stays a disclosure and stays text: a contact point is metadata, never an
         owner identity, so nothing here links to an owner page. -->
    <details class="re-contacts disclosure" data-field="service.owner.contacts[].type service.owner.contacts[].value service.owner.contacts[].purpose">
      <summary>
        <span class="disclosure-caret" data-motion aria-hidden="true"></span>
        Declared contacts ({formatCount(o.contacts.total)})
      </summary>
      <ul class="re-contactrows">
        {#each o.contacts.items as c, i (`${c.type}:${c.value}:${c.purpose ?? ''}:${i}`)}
          <li class="re-contactrow">
            <span class="re-k">{c.type || 'contact'}</span>
            <Copyable value={c.value} />
            {#if c.purpose}<span class="re-cpurpose">{c.purpose}</span>{/if}
          </li>
        {/each}
      </ul>
      {#if o.contacts.truncated}
        <p class="re-ctrunc t-body-2">Showing {formatCount(o.contacts.count)} of {formatCount(o.contacts.total)} declared contact points.</p>
      {/if}
    </details>
  {/if}

  {#if r}
    <section class="re-readiness" id="sec-readiness" data-toc="Readiness">
      <div class="rr-head">
        <h2 class="t-section-title">Readiness</h2>
        <HelpTip label="readiness" text="The preparedness the authors declare for this revision, read from its contract." />
        <IdentityBadge label={r.passing ? 'Passing' : 'Not passing'} tone={r.passing ? 'ok' : 'warn'} />
      </div>
      <!-- The distinction a first-time user cannot guess from the word "readiness":
           this is the contract's own self-assessment of how prepared this revision is,
           scored against a gate its authors declared. It says nothing about whether the
           running system obeys the contract -- that is compliance, shown on the targets. -->
      <p class="rr-line t-body">Score {r.score} / {r.minScore} required · {formatCount(r.doneCount)} done · {formatCount(r.partialCount)} partial · {formatCount(r.notDoneCount)} not done{r.deferredCount ? ` · ${r.deferredCount} deferred` : ''}{r.expired ? ' · expired' : ''}</p>
      {#if (r.checks?.count ?? 0) > 0}
        <!-- Requirement 13 draws the line here and not on the section: FAILING readiness
             detail is an active problem and stays open; a passing gate's check-by-check
             breakdown is inspection detail, so it opens on request. The score line above
             is visible either way, so the state is never hidden -- only its evidence. -->
        <PreviewSection title="Readiness checks" level={3} role="subsection" collapsible open={!r.passing} summary={r.passing ? 'All declared checks accounted for' : 'Open to see which checks are outstanding'} total={r.checks?.total ?? 0} count={r.checks?.count ?? 0} truncated={r.checks?.truncated}>
          <ul class="re-checks">
            {#each r.checks.items as c, ci (`${c.id}:${ci}`)}
              <li>
                <IdentityBadge label={c.status || 'unknown'} tone={c.status === 'done' ? 'ok' : (c.status === 'not-done' ? 'warn' : 'neutral')} />
                <span class="rc-id">{c.id}</span>
                {#if c.category}<span class="rc-cat">{c.category}</span>{/if}
                {#if c.description}<span class="rc-desc">{c.description}</span>{/if}
              </li>
            {/each}
          </ul>
        </PreviewSection>
      {/if}
    </section>
  {:else}
    <!-- Triage sends people here from a "Revision has no readiness assessment" item, and
         the page used to answer with silence -- the one fact they came for was the one
         thing missing. Absence is a state worth naming, and naming it is also where the
         distinction gets taught: nothing declared is not the same as declared and failing. -->
    <section class="re-readiness" id="sec-readiness" data-toc="Readiness">
      <div class="rr-head">
        <h2 class="t-section-title">Readiness</h2>
        <IdentityBadge label="Not declared" tone="neutral" />
      </div>
      <p class="rr-lead t-body-2">This revision declares no readiness gate, so it has nothing to pass or fail.</p>
    </section>
  {/if}

  <!-- Validation findings are confirmed defects in the contract itself, so they rank
       with readiness rather than below four inventory sections. -->
  {#if (d.validation?.count ?? 0) > 0}
    <PreviewSection title="Validation findings" tone="err" total={d.validation?.total ?? 0} count={d.validation?.count ?? 0} truncated={d.validation?.truncated}>
      <FindingList items={d.validation?.items ?? []} />
    </PreviewSection>
  {/if}

  {#if (d.environments?.total ?? 0) > 0}
    <PreviewSection
      title="Environments"
      tone={envFailed ? 'err' : ''}
      collapsible
      open={envOpen}
      summary={envSummary}
      help="Each environment's values file, checked against the schemas of the configurations it sets."
      total={d.environments?.total ?? 0}
      count={d.environments?.count ?? 0}
      truncated={d.environments?.truncated}
    >
      <EnvironmentList items={envItems} asOf={detail.meta?.asOf ?? ''} />
    </PreviewSection>
  {/if}

  <!-- ── what this revision declares ────────────────────────────────────────── -->

  {#if declaredEmpty}
    <p class="re-none t-body-2" data-testid="revision-declares-none">Declares no {declaredEmpty}.</p>
  {/if}

  {#if (d.interfaces?.count ?? 0) > 0 || (d.tools?.count ?? 0) > 0 || (d.skills?.count ?? 0) > 0 || (d.docs?.count ?? 0) > 0}
    <Fold title="Interfaces and operations" id="sec-interfaces" toc meta={ifaceMeta} open={ifaceOpen} testid="fold-interfaces">
      <ContractInterfaces revisionKey={key} revision={d} {asOf} />
    </Fold>
  {/if}

  {#if (d.breaks?.total ?? 0) > 0}
    <!-- Breaks the provider announces on purpose (pactoVersion 2.5), one row per consumer
         named. A consumer the viewer may not see is counted, never named. -->
    <PreviewSection
      title="Announced breaks"
      collapsible
      open={false}
      summary="Consumers this revision tells it breaks on purpose"
      total={d.breaks.total}
      count={d.breaks.count ?? 0}
      truncated={d.breaks.truncated}
      empty={breaksHidden(d.breaks.hidden)}
    >
      <ul class="re-breaks">
        {#each d.breaks.items ?? [] as b, bi (`${b.consumer}:${bi}`)}
          <li data-testid="revision-break">
            {#if b.service}<EntityLink ref={b.service} showStatus={false} showKind={false} />{:else}<span class="ri-name">{b.consumer}</span>{/if}
            <span class="rb-reason">{b.reason}</span>
            {#if b.expires}<span class="rc-cat">until {formatDate(b.expires)}</span>{/if}
          </li>
        {/each}
      </ul>
      {#if d.breaks.hidden}<p class="ri-note">{breaksHidden(d.breaks.hidden)}</p>{/if}
    </PreviewSection>
  {/if}

  {#if (d.configurations?.count ?? 0) > 0}
  <PreviewSection
    title="Configuration"
    collapsible
    open={false}
    total={d.configurations?.total ?? 0}
    count={d.configurations?.count ?? 0}
    truncated={d.configurations?.truncated}
    empty="This revision declares no configuration."
  >
    <ConfigurationList items={d.configurations?.items ?? []} />
  </PreviewSection>
  {/if}

  {#if (d.policies?.count ?? 0) > 0}
  <PreviewSection
    title="Policies"
    collapsible
    open={false}
    total={d.policies?.total ?? 0}
    count={d.policies?.count ?? 0}
    truncated={d.policies?.truncated}
    empty="This revision declares no policies."
  >
    <PolicyList items={d.policies?.items ?? []} />
  </PreviewSection>
  {/if}

  <PreviewSection
    title="Capabilities"
    collapsible
    open={false}
    summary="What this revision offers, and how it is bound"
    total={d.capabilities?.total ?? 0}
    count={d.capabilities?.count ?? 0}
    truncated={d.capabilities?.truncated}
    empty="This revision declares no capabilities."
  >
    <ul class="re-caps">
      {#each d.capabilities?.items ?? [] as c, i (c.type + (c.ref ?? '') + i)}
        <li>
          {#if c.type === 'extension'}<span class="ri-name"><bdi>{c.ref}</bdi></span>{:else}<span class="ri-name">{c.type || c.ref}</span>{/if}
          {#if c.binding}
            <span class="rt-method">{c.binding.type || 'binding'}</span>
            {#if c.binding.interface}<span class="rc-cat">via {c.binding.interface}</span>{/if}
            {#if c.binding.path}<span class="rt-path">{c.binding.path}</span>{/if}
          {:else}
            <span class="rc-cat">no binding declared</span>
          {/if}
          {#if c.check}
            <span class="re-ext re-ext-{c.check.state}" data-testid="ext-check">{#if CHECK_VERBS[c.check.state]}{@const ps = checkProducers(c.check)}{CHECK_VERBS[c.check.state]} {#each ps as p, j}{andSep(j, ps.length)}<bdi>{p}</bdi>{/each}{:else}Unknown{/if}</span>
            <ProvenanceMark label="About {c.ref}" text={checkTip(c.check)} />
          {/if}
        </li>
      {/each}
    </ul>
  </PreviewSection>

  {#if d.workload || state}
    <section class="re-facts">
      {#if d.workload}<div class="re-fact"><span class="re-k">Workload</span><span>{d.workload}</span></div>{/if}
      {#if state?.type}<div class="re-fact"><span class="re-k">State</span><span>{state.type}</span></div>{/if}
      {#if state?.persistenceScope}<div class="re-fact"><span class="re-k">Persistence scope</span><span>{state.persistenceScope}</span></div>{/if}
      {#if state?.persistenceDurability}<div class="re-fact"><span class="re-k">Durability</span><span>{state.persistenceDurability}</span></div>{/if}
      {#if state?.dataCriticality}<div class="re-fact"><span class="re-k">Data criticality</span><span>{state.dataCriticality}</span></div>{/if}
    </section>
  {/if}

  {#if (d.dependencies?.count ?? 0) > 0 || (d.unresolvedDependencies?.total ?? 0) > 0 || d.hiddenDependencies}
    <!-- showClaims: on the contract page a dependency is a DECLARATION, so the row
         carries what was declared (requested ref, required, compatibility, lockfile pin);
         Details opens its panel above. -->
    <Fold title="Dependencies" id="sec-dependencies" toc meta={depsMeta} open={depsOpen} testid="fold-dependencies">
      <div class="re-deps" data-field="{DEP_FIELDS} {previewFields(P, 'dependencies')}">
        <RelationshipList items={d.dependencies?.items ?? []} showClaims detailsHref={(e) => contractUrl(key, { dep: e.to?.key })} />
        {#if d.dependencies?.truncated}<p class="ri-note">Showing {formatCount(d.dependencies.count)} of {formatCount(d.dependencies.total)} resolved dependencies.</p>{/if}
      </div>
      {#if d.unresolvedDependencies?.items?.length}
        <h3 class="t-subsection-title">Unresolved and external</h3>
        <ul class="re-unres" data-field="dependencies[].external dependencies[].version dependencies[].identity">
          {#each d.unresolvedDependencies.items as u, ui (`${u.ref}:${ui}`)}
            <li class="inset-card" data-testid="revision-unresolved">
              {#if u.external && u.identity}<a class="ri-name" href={fleetEntityUrl('external', u.identity)} title={u.ref}><bdi>{u.ref}</bdi></a>{:else}<span class="ri-name" title={u.ref}><bdi>{u.ref}</bdi></span>{/if}
              <span class="rc-cat">{u.external ? 'external system' : 'unresolved'}{u.version ? ` · ${u.version}` : ''}</span>
              {#if u.requestedRef && u.requestedRef !== u.ref}<span class="rt-path">{u.requestedRef}</span>{/if}
              {#if u.reason}<span class="rc-desc">{u.reason}</span>{/if}
            </li>
          {/each}
        </ul>
        {#if d.unresolvedDependencies.truncated}<p class="ri-note">Showing {formatCount(d.unresolvedDependencies.count)} of {formatCount(d.unresolvedDependencies.total)}.</p>{/if}
      {/if}
      {#if d.hiddenDependencies}<p class="ri-note" data-testid="revision-deps-hidden">{countOf(d.hiddenDependencies, 'dependency', 'dependencies')} hidden by your Kubernetes permissions.</p>{/if}
    </Fold>
  {/if}




  {#if sbom}
    <!-- The software inventory. The packages themselves stay in the bundle -- a snapshot
         holds every revision of every service, and one SBOM can list thousands -- so the
         page reports the exact package count and the license mix, and says where the
         inventory itself lives instead of implying it has been read here. -->
    <details class="re-sbom disclosure" id="sec-software-inventory" data-toc="Software inventory" data-testid="revision-sbom">
      <summary>
        <span class="disclosure-caret" data-motion aria-hidden="true"></span>
        <h2 class="t-section-title">Software inventory</h2>
        <span class="re-sbom-gist t-meta">{sbom.packages} {sbom.packages === 1 ? 'package' : 'packages'} · {sbomFormat}</span>
      </summary>
      <div class="re-sbom-panel">
        <div class="re-facts">
          <div class="re-fact"><span class="re-k">Format</span><span>{sbomFormat}</span></div>
          <div class="re-fact"><span class="re-k">Packages</span><span>{sbom.packages}</span></div>
        </div>
        <HorizontalBars
          title="Licenses"
          level={3}
          description="Every package counted once, including those that declare no license."
          items={licenseRows}
          unit="packages"
          unitOne="package"
          emptyLabel="This inventory records no packages."
        />
        <p class="ri-note">The dashboard keeps only this summary. Read the package list from the bundle's {sbomDir} directory.</p>
      </div>
    </details>
  {/if}

  {#if (d.metadata?.count ?? 0) > 0}
    <!-- Free-form contract metadata. It is author-controlled, so it is flattened and
         bounded at build time and shown verbatim: the dashboard assigns no meaning to
         any key. -->
    <PreviewSection
      title="Contract metadata"
      collapsible
      open={false}
      summary="Author-defined keys, shown verbatim"
      total={d.metadata?.total ?? null}
      count={d.metadata?.count ?? 0}
      truncated={d.metadata?.truncated}
    >
      <table class="kv-table kv-table--mono">
        <thead><tr><th scope="col">Key</th><th scope="col">Value</th></tr></thead>
        <tbody>
          {#each d.metadata.items as m, mi (`${m.key}:${mi}`)}<tr><td>{m.key}</td><td>{m.value}</td></tr>{/each}
        </tbody>
      </table>
    </PreviewSection>
  {/if}

  {#if runningTotal > 0 || !d.current}
    <!-- Running here: the targets that run this revision, exact matches first, each a
         card to its target page. An older revision says it is not current. -->
    <section class="re-running" id="sec-running" data-toc="Running here" aria-labelledby="re-running-h" data-testid="revision-running"
      data-field="{previewFields(P, 'exactTargets')} {previewFields(P, 'inferredTargets')} {df(P, 'serviceTargets')}">
      <h2 id="re-running-h" class="t-section-title">Running here</h2>
      <p class="ri-note">{countOf(runningTotal, 'target')} of the service's {formatCount(d.serviceTargets ?? 0)} {runningTotal === 1 ? 'runs' : 'run'} this revision.{#if !d.current}{' '}This revision is not current.{/if}</p>
      {#if running.length}
        <CardList items={running} key={(t) => t.key} group={(t) => t.match} label="Targets running this revision" noun="targets" testid="revision-running-cards">
          {#snippet card(t)}
            <div class="re-card">
              <EntityLink ref={t} showKind={false} />
              {#if t.environment}<span class="rc-cat">{t.environment}</span>{/if}
            </div>
          {/snippet}
        </CardList>
        {#if d.exactTargets?.truncated || d.inferredTargets?.truncated}<p class="ri-note">Showing {formatCount(running.length)} of {formatCount(runningTotal)}. <a href={fleetEntityListUrl('target', { service: d.service?.key ?? '' })}>All targets of the service</a></p>{/if}
      {/if}
    </section>
  {/if}

  <!-- Revision chronology. Previous/next are the engine's canonical adjacency (not a
       digest sort), and the third link is the complete, paged history of the parent
       service -- the version-history comprehension a two-item adjacency cannot give. -->
  {#if d.previous || d.next || historyHref}
    <section class="re-adjacent">
      {#if d.previous}<div class="re-adj"><span class="re-k">Previous revision</span><EntityLink ref={d.previous} showStatus={false} showKind={false} /></div>{/if}
      {#if d.next}<div class="re-adj"><span class="re-k">Next revision</span><EntityLink ref={d.next} showStatus={false} showKind={false} /></div>{/if}
      {#if historyHref}<div class="re-adj"><span class="re-k">Revision history</span><a href={historyHref} data-testid="revision-history-link">All revisions of this service</a></div>{/if}
    </section>
  {/if}

  <!-- Where this content came from. The identity block above says WHAT this revision
       is; this says who told us, and when we last heard it. Both are needed to answer
       "is what I am reading still what the registry has?" -- and both are inspection
       detail rather than the first screen. The bundle signature check is always
       stated, including when no source checked it. -->
  <details class="re-prov disclosure">
    <summary>
      <span class="disclosure-caret" data-motion aria-hidden="true"></span>
      Provenance
      {#if prov.fetchedAt}<span class="t-meta">Fetched {formatDate(prov.fetchedAt)}</span>{/if}
    </summary>
    <div class="re-facts">
      {#if prov.source}<div class="re-fact"><span class="re-k">Primary source</span><span>{prov.source}</span></div>{/if}
      {#if (prov.sources?.count ?? 0) > 0}
        <div class="re-fact">
          <span class="re-k">Seen by</span>
          <span>{prov.sources.items.join(', ')}{prov.sources.truncated ? ` (${formatCount(prov.sources.count)} of ${formatCount(prov.sources.total)})` : ''}</span>
        </div>
      {/if}
      {#if prov.fetchedAt}<div class="re-fact"><span class="re-k">Fetched at</span><span>{formatDate(prov.fetchedAt)}</span></div>{/if}
    </div>
    <BundleProvenance bundle={prov.bundle ?? null} />
  </details>

  <LimitationsSection page={d.limitations} />
</div>

<style>
  .re-none { margin: 0; color: var(--c-text-3); }
  .re-muted { color: var(--c-text-3); }
  .re-stages { list-style: none; margin: 0; padding: 0; display: flex; gap: var(--sp-1); flex-wrap: wrap; }
  .ri-lifecycle { overflow-wrap: anywhere; }
  .rev-entity { display: flex; flex-direction: column; gap: var(--sp-4); }
  .re-facts, .re-idrows, .re-adjacent { display: flex; gap: var(--sp-5); flex-wrap: wrap; }
  .re-fact, .re-idrow, .re-adj { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  /* A trailing mark opens its tip leftward from its right edge: once a narrow row wraps,
     the mark keeps to the right edge of its line so the tip stays on screen. */
  .re-fact > :global(.prov-mark):last-child { margin-left: auto; }
  .re-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .re-contactrows { list-style: none; margin: var(--sp-2) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .re-contactrow { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .re-cpurpose { font-size: var(--text-sm); color: var(--c-text-3); }
  .re-ctrunc { margin: var(--sp-2) 0 0; color: var(--c-text-3); }
  .re-delivery { display: flex; flex-direction: column; gap: var(--sp-2); }
  .re-delivery h2 { margin: 0; }
  .re-readiness, .re-sbom { border: 1px solid var(--c-border); border-radius: var(--radius-md); padding: var(--sp-4); background: var(--c-surface); }
  .re-readiness { display: flex; flex-direction: column; gap: var(--sp-3); }
  .rr-head { display: flex; align-items: center; gap: var(--sp-3); }
  .rr-head h2 { margin: 0; }
  .rr-line, .rr-lead { margin: 0; }
  /* A section that happens to collapse must not rank below one that does not, so the
     title keeps full section weight and colour inside the summary. */
  .re-sbom > summary h2 { margin: 0; color: var(--c-text); }
  .re-sbom > summary:hover h2 { color: var(--c-accent); }
  .re-sbom-gist { margin-left: auto; }
  .re-sbom-panel { display: flex; flex-direction: column; gap: var(--sp-3); margin-top: var(--sp-3); }
  .re-checks { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .re-checks li { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; font-size: var(--text-sm); }
  .rc-id { color: var(--c-text); }
  .rc-cat, .rc-desc { color: var(--c-text-3); }
  .rt-method { font-family: var(--font-mono, monospace); text-transform: uppercase; color: var(--c-text-2); }
  .rt-path { font-family: var(--font-mono, monospace); color: var(--c-text); overflow-wrap: anywhere; }
  .re-chip { font-size: var(--text-sm); padding: 0 var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-xs); color: var(--c-text-2); overflow-wrap: anywhere; }
  .re-chip[data-state="err"] { color: var(--c-err); border-color: var(--c-err); }
  .re-chip[data-state="warn"] { color: var(--c-warn); }
  /* A link inside the chip's words is told apart by more than colour (axe link-in-text-block). */
  .re-chip a { text-decoration: underline; }
  .re-code { font-family: var(--font-mono, monospace); font-size: var(--text-sm); overflow-wrap: anywhere; min-inline-size: 0; }
  .re-digest { min-inline-size: 0; max-inline-size: 100%; }
  .re-deprecated { margin: 0; padding-left: var(--sp-2); border-left: 3px solid var(--c-warn); overflow-wrap: anywhere; }
  .re-lead { display: flex; flex-wrap: wrap; gap: var(--sp-4); align-items: flex-start; min-inline-size: 0; }
  .re-lead > :global(figure) { flex: 1 1 32rem; min-inline-size: 0; }
  .re-ring { flex: 0 1 14rem; display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .re-ring-rows { margin: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-sm); }
  .re-ring-row { display: flex; gap: var(--sp-2); justify-content: space-between; flex-wrap: wrap; }
  .re-ring-row dt { color: var(--c-text-2); }
  .re-ring-row dd { margin: 0; color: var(--c-text-3); }
  .re-ring-row[data-state="inferred"] { color: var(--c-text-3); }
  .re-deps { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .re-unres { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); gap: var(--sp-2); }
  .re-unres li { display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-sm); min-inline-size: 0; }
  .re-running { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .re-running h2 { margin: 0; }
  .re-card { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }

  /* Declared content. Each interface / configuration scope / capability is a card so
     its nested operations or values stay visibly attached to it rather than running
     together into one undifferentiated list. */
  .re-ifaces, .re-caps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .re-ext { font-weight: 600; overflow-wrap: anywhere; min-inline-size: 0; }
  .re-ext-covered { color: var(--c-ok); }
  .re-ext-failing { color: var(--c-err); }
  .re-ext-unknown { color: var(--c-text-3); }
  .re-caps li { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; font-size: var(--text-sm); }
  .ri-head { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; }
  .ri-name { font-weight: 600; color: var(--c-text); overflow-wrap: anywhere; }
  .ri-ref { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; }
  .ri-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); }
  .ri-port { font-family: var(--font-mono, monospace); font-size: var(--text-sm); color: var(--c-text-2); }
  .re-inferred { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .re-declaration { margin: 0; overflow-wrap: anywhere; min-inline-size: 0; }
  .re-findings-list { list-style: none; margin: var(--sp-1) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .re-findings-list li, .re-path { overflow-wrap: anywhere; min-inline-size: 0; }
  .re-breaks { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .re-breaks li { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; font-size: var(--text-sm); min-width: 0; }
  .rb-reason { color: var(--c-text-2); overflow-wrap: anywhere; min-width: 0; }
</style>
