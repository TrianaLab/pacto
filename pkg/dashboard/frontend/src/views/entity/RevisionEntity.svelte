<script>
  import { formatCount, countOf } from '../../lib/format.ts';
  import { retrievabilityLabel, retrievabilityTone } from '../../lib/entityLabels.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import OwnershipFact from '../../components/OwnershipFact.svelte';
  import Copyable from '../../components/Copyable.svelte';
  import IdentityBadge from '../../components/IdentityBadge.svelte';
  import RelationshipList from '../../components/RelationshipList.svelte';
  import FindingList from '../../components/FindingList.svelte';
  import LimitationsSection from '../../components/LimitationsSection.svelte';
  import ContractConfiguration from '../../components/ContractConfiguration.svelte';
  import ContractEnvironments from '../../components/ContractEnvironments.svelte';
  import ContractReadiness from '../../components/ContractReadiness.svelte';
  import ContractProvenance from '../../components/ContractProvenance.svelte';
  import ContractFields from '../../components/ContractFields.svelte';
  import ContractMetadata from '../../components/ContractMetadata.svelte';
  import ContractSource from '../../components/ContractSource.svelte';
  import TableToggle from '../../components/TableToggle.svelte';
  import { breakExpiry } from '../../lib/contractFacts.ts';
  import { configKeys } from '../../lib/contractValues.ts';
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
  // The counts come from the backend over every environment, not the bounded preview, so
  // a failure past the preview never reads as "Every environment passed".
  const envCounts = $derived({ fail: d.environments?.failed ?? 0, unverified: d.environments?.unverified ?? 0, skip: d.environments?.skipped ?? 0 });
  const envCount = (status) => envCounts[status];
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
  // The folds of #600 P19: configuration, values per environment and readiness.
  const configOpen = $derived(section === 'config' || ['cfq', 'cff', 'cfp'].some((k) => !!hashParam(k)));
  const envsAsked = $derived(section === 'environments' || ['envf', 'envp', 'mkp', 'mep'].some((k) => !!hashParam(k)));
  const readinessOpen = $derived(section === 'readiness' || !!hashParam('rcf') || !!hashParam('rcp') || (!!r && (!r.passing || r.expired)));
  const configMeta = $derived([countOf(d.configurations?.total ?? 0, 'configuration block'), countOf(d.policies?.total ?? 0, 'policy', 'policies')].join(' · '));
  const envTemp = $derived((d.environments?.items ?? []).filter((e) => e.lifetime === 'temporary').length);
  const envExpired = $derived((d.environments?.items ?? []).filter((e) => e.expired).length);
  const envMeta = $derived([countOf(d.environments?.total ?? 0, 'environment'), envTemp ? `${formatCount(envTemp)} temporary` : '', envExpired ? `${formatCount(envExpired)} expired` : ''].filter(Boolean).join(' · '));
  const readinessMeta = $derived(r ? `score ${r.score} of minimum ${r.minScore} · ${r.expired ? 'expired' : r.passing ? 'passing' : 'below the minimum'} · ${countOf(r.checks?.total ?? 0, 'claim')}` : 'not declared');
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
  // The folds of #600 P20.
  const firstFinding = $derived(d.validation?.items?.[0] ?? null);
  const DECL_FIELDS = df(P, ...['accepted', 'baseline', 'claimedSubject', 'cluster', 'draft', 'inferredFrom', 'inferredFromHidden', 'notAccepted', 'repository', 'signatureChecked', 'signer', 'state'].map((f) => `declaration.${f}`));
  const workloadMeta = $derived([d.workload ? `${d.workload} declared` : 'workload not declared', state?.type ? `state ${state.type}` : '', countOf(d.capabilities?.total ?? 0, 'capability', 'capabilities')].filter(Boolean).join(' · '));
  const provMeta = $derived([sig.label, prov.bundle ? (prov.bundle.referrersUnavailable ? 'referrers unavailable' : countOf(prov.bundle.referrers?.total ?? 0, 'referrer')) : '', d.sbom ? countOf(d.sbom.packages, 'package') : ''].filter(Boolean).join(' · '));
  const breaksMeta = $derived([countOf(d.breaks?.total ?? 0, 'consumer'), d.breaks?.hidden ? `${formatCount(d.breaks.hidden)} hidden` : ''].filter(Boolean).join(' · '));
  const acceptState = $derived(d.declaration?.signatureChecked && !d.declaration?.notAccepted ? { state: 'ok', glyph: '✓', words: 'Declaration signature checked and accepted.' }
    : d.declaration?.notAccepted ? { state: 'err', glyph: '✕', words: `Declaration not accepted: ${d.declaration.notAccepted}.` } : { state: 'unknown', glyph: '?', words: 'Declaration signature not checked.' });
  const validationOpen = $derived(section === 'validation' || !d.valid || stages.some((st) => st.status === 'fail'));
  const validationMeta = $derived([d.valid ? 'valid' : 'invalid', countOf(d.checks?.length ?? 0, 'check'), countOf(d.validation?.total ?? 0, 'finding')].join(' · '));
  const fieldsMeta = $derived.by(() => {
    const n = (p) => (d.inferred ?? []).filter((f) => (p === 'attested') === !!f.attested).length;
    return [countOf(d.declaration?.accepted?.length ?? 0, 'accepted', 'accepted'), `${formatCount(n('attested'))} attested`, `${formatCount(n('inferred'))} inferred`].join(' · ');
  });
  const metaKeys = $derived((d.metadata?.count ?? 0) + (d.extensions?.count ?? 0));
  const sourceAsked = $derived(section === 'source' || !!hashParam('slp'));
  let sourceOpen = $state(false);
  const tableKeys = $derived(configKeys(d.configurations?.items ?? []));
  const tableMeta = $derived([...(d.metadata?.items ?? []).map((m) => ({ ...m, group: 'metadata' })), ...(d.extensions?.items ?? []).map((m) => ({ ...m, group: 'extensions' }))]);
  const tableRows = $derived((d.dependencies?.items?.length ?? 0) + tableKeys.length + tableMeta.length);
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

  {#if !d.valid && firstFinding}
    <!-- An invalid contract links its first finding from the header (#600 P20). -->
    <p class="re-invalid" data-testid="revision-first-finding"><span aria-hidden="true">✕</span> Invalid. <a href={contractUrl(key, { section: 'validation' })}>First finding: <bdi>{firstFinding.message || firstFinding.code}</bdi></a></p>
  {/if}

  {#if d.declaration}
    <!-- Who declared this revision from an inferred service: one muted line, the rest
         in the mark's note. Shown even when every cluster field was dropped. -->
    <p class="re-muted re-declaration" data-testid="inferred-declaration" data-field={DECL_FIELDS}>{#if declarationParts(d).href}{@const dp = declarationParts(d)}<bdi>{dp.before}<a href={dp.href}>{dp.link}</a>{dp.after}</bdi>{:else}<bdi>{declarationLine(d)}</bdi>{/if} <ProvenanceMark label="About this declaration" text={declarationNote(d)} /></p>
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

  <RevisionFigures parts={['around']} {stages} revision={d} self={detail.entity?.key ?? ''} service={d.service?.label ?? ''} {historyHref} />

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

  <!-- ── what this revision declares ────────────────────────────────────────── -->

  {#if declaredEmpty}
    <p class="re-none t-body-2" data-testid="revision-declares-none">Declares no {declaredEmpty}.</p>
  {/if}

  {#if (d.interfaces?.count ?? 0) > 0 || (d.tools?.count ?? 0) > 0 || (d.skills?.count ?? 0) > 0 || (d.docs?.count ?? 0) > 0}
    <Fold title="Interfaces and operations" id="sec-interfaces" toc meta={ifaceMeta} open={ifaceOpen} testid="fold-interfaces">
      <ContractInterfaces revisionKey={key} revision={d} {asOf} />
    </Fold>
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

  {#if (d.configurations?.count ?? 0) > 0 || (d.policies?.count ?? 0) > 0}
    <Fold title="Configuration and policies" id="sec-config" toc meta={configMeta} open={configOpen} testid="fold-config">
      <ContractConfiguration revision={d} />
    </Fold>
  {/if}

  {#if (d.environments?.total ?? 0) > 0}
    <!-- A failure, or a value set Pacto could not check, keeps the fold open. -->
    <Fold title="Environments and values" id="sec-environments" toc meta={envMeta} open={envOpen || envsAsked} testid="fold-environments">
      <p class="ri-note">{envSummary}. Each environment's values file is checked against the schemas of the configurations it sets.</p>
      <ContractEnvironments revision={d} {asOf} />
    </Fold>
  {/if}

  <!-- Readiness below its minimum or expired is a problem, so its fold starts open. -->
  <Fold title="Readiness" id="sec-readiness" toc meta={readinessMeta} open={readinessOpen} testid="fold-readiness">
    <p class="ri-note">The preparedness the authors declare for this revision, read from its contract; whether the running system obeys the contract is on its targets.</p>
    {#if r}
      <ContractReadiness readiness={r} history={d.readinessHistory ?? []} historyTotal={d.readinessHistoryTotal ?? 0} />
    {:else}
      <p class="ri-note" data-testid="readiness-none">Not declared: this revision declares no readiness gate, so it has nothing to pass or fail.</p>
    {/if}
  </Fold>




  <!-- The rest of the contract (#600 P20): workload and capabilities, provenance,
       breaks, acceptances, validation, field provenance, metadata, what Pacto cannot
       see and the source, each a fold that opens from the URL (section). -->
  <Fold title="Workload, state and capabilities" id="sec-workload" toc meta={workloadMeta} open={section === 'workload'} testid="fold-workload">
    <div class="re-facts" data-field="workload state.type state.persistence.scope state.persistence.durability state.dataCriticality {df(P, 'workload', 'state.type', 'state.persistenceScope', 'state.persistenceDurability', 'state.dataCriticality')}">
      <div class="re-fact" data-testid="revision-workload"><span class="re-k">Workload</span>{#if d.workload}<span>{d.workload} <span class="re-muted">declared</span></span>{:else}<span class="re-muted">not declared</span>{/if}
        <span class="re-muted">·</span>{#if runningTotal}<a href={fleetEntityListUrl('target', { service: d.service?.key ?? '' })}>observed kind on each target</a>{:else}<span class="re-muted">observed kind unknown: no target runs this revision</span>{/if}</div>
      {#if state?.type}<div class="re-fact"><span class="re-k">State</span><span>{state.type}</span></div>{/if}
      {#if state?.persistenceScope}<div class="re-fact"><span class="re-k">Persistence scope</span><span>{state.persistenceScope}</span></div>{/if}
      {#if state?.persistenceDurability}<div class="re-fact"><span class="re-k">Durability</span><span>{state.persistenceDurability}</span></div>{/if}
      {#if state?.dataCriticality}<div class="re-fact"><span class="re-k">Data criticality</span><span>{state.dataCriticality}</span></div>{/if}
    </div>
    <h3 class="t-subsection-title">Capabilities <span class="t-meta">{formatCount(d.capabilities?.total ?? 0)}</span></h3>
    <ul class="re-caps" data-field="capabilities[].type capabilities[].ref capabilities[].binding.type capabilities[].binding.interface capabilities[].binding.path {previewFields(P, 'capabilities')}">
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
      {:else}
        <li class="re-muted">This revision declares no capabilities.</li>
      {/each}
    </ul>
    {#if d.capabilities?.truncated}<p class="ri-note">Showing {formatCount(d.capabilities.count)} of {formatCount(d.capabilities.total)}.</p>{/if}
  </Fold>

  <Fold title="Provenance, signature and software inventory" id="sec-provenance" toc meta={provMeta} open={section === 'provenance'} testid="fold-provenance">
    <ContractProvenance revision={d} />
    <div data-field="{df(P, 'evidenceSourceCounts.available', 'evidenceSourceCounts.availableByKind', 'evidenceSourceCounts.partial', 'evidenceSourceCounts.stale', 'evidenceSourceCounts.total', 'evidenceSourceCounts.unavailable')} {previewFields(P, 'evidenceSources')}">
      <RevisionFigures parts={['evidence']} {stages} revision={d} self={key} service={d.service?.label ?? ''} {historyHref} />
    </div>
  </Fold>

  {#if (d.breaks?.total ?? 0) > 0}
    <!-- Breaks the provider announces on purpose (pactoVersion 2.5), one row per consumer
         named. A consumer the viewer may not see is counted, never named. -->
    <Fold title="Announced breaks" id="sec-breaks" toc meta={breaksMeta} open={section === 'breaks'} testid="fold-breaks">
      <ul class="re-breaks" data-field="breaks[].consumers[] breaks[].reason breaks[].expires {df(P, 'breaks.count', 'breaks.hidden', 'breaks.items', 'breaks.total', 'breaks.truncated')}">
        {#each d.breaks.items ?? [] as b, bi (`${b.consumer}:${bi}`)}
          {@const ex = breakExpiry(b.expires, asOf)}
          <li class="inset-card" data-testid="revision-break">
            {#if b.service}<EntityLink ref={b.service} showStatus={false} showKind={false} />{:else}<span class="ri-name">{b.consumer}</span>{/if}
            <span class="rb-reason">{b.reason}</span>
            {#if b.expires}<span class="rc-cat" data-state={ex || undefined}>{#if ex}<span aria-hidden="true">▲</span>{' '}{ex === 'expired' ? 'expired' : 'expires soon'}, {/if}until {formatDate(b.expires)}</span>{/if}
          </li>
        {/each}
      </ul>
      {#if d.breaks.truncated}<p class="ri-note">Showing {formatCount(d.breaks.count)} of {formatCount(d.breaks.total)}.</p>{/if}
      {#if d.breaks.hidden}<p class="ri-note">{breaksHidden(d.breaks.hidden)}</p>{/if}
    </Fold>
  {/if}

  <Fold title="Validation and checks" id="sec-validation" toc meta={validationMeta} open={validationOpen} testid="fold-validation">
    <div data-field="checks[].name checks[].file {df(P, 'valid', 'stages[].name', 'stages[].reason', 'stages[].status', 'stages[].unverified', 'checks[].name', 'checks[].file')}">
      <RevisionFigures parts={['validation']} {stages} revision={d} self={key} service={d.service?.label ?? ''} {historyHref} />
      {#if stages.length}
        <ul class="re-stages" aria-label="Validation stages" data-testid="revision-stages">
          {#each stages as st (st.name)}{@const b = stageBadge(st)}<li><IdentityBadge label={b.label} tone={b.tone} title={b.title} /></li>{/each}
        </ul>
      {:else}
        <p class="ri-note">Unknown: the contract document was never validated.</p>
      {/if}
      <h3 class="t-subsection-title">Checks the contract ships <span class="t-meta">{formatCount(d.checks?.length ?? 0)}</span></h3>
      {#if d.checks?.length}
        <ul class="re-unres">{#each d.checks as c, ci (`${c.name}:${ci}`)}<li class="inset-card"><span class="ri-name"><bdi>{c.name}</bdi></span><Copyable value={c.file} /></li>{/each}</ul>
      {:else}
        <p class="ri-note">The contract ships no check suite.</p>
      {/if}
    </div>
    <h3 class="t-subsection-title">Findings <span class="t-meta">{formatCount(d.validation?.total ?? 0)}</span></h3>
    <div data-field={previewFields(P, 'validation')}>
      {#if d.validation?.items?.length}<FindingList items={d.validation.items} />{:else}<p class="ri-note">No finding.</p>{/if}
      {#if d.validation?.truncated}<p class="ri-note">Showing {formatCount(d.validation.count)} of {formatCount(d.validation.total)}.</p>{/if}
    </div>
    {#if d.discoveryFindings?.total}
      <!-- What discovery could not read or choose. One line can raise two findings, so
           rows are keyed by position. -->
      <div class="re-discovery" data-testid="revision-discovery-findings">
        <h3 class="t-subsection-title">{findingsSummary(d.discoveryFindings)}</h3>
        <ul class="re-findings-list t-meta" data-field={df(P, 'discoveryFindings.items', 'discoveryFindings.total', 'discoveryFindings.truncated')}>
          {#each d.discoveryFindings.items ?? [] as f, i (i)}
            <li><code>{f.code}</code> <bdi class="re-path" title={f.source}>{f.source}</bdi> {f.message}</li>
          {/each}
        </ul>
        {#if d.discoveryFindings.total > (d.discoveryFindings.items?.length ?? 0)}
          <p class="t-meta">and {formatCount(d.discoveryFindings.total - (d.discoveryFindings.items?.length ?? 0))} more</p>
        {/if}
      </div>
    {/if}
  </Fold>

  <Fold title="Field provenance" id="sec-fields" toc meta={fieldsMeta} open={section === 'fields' || !!hashParam('fpv') || !!d.declaration?.notAccepted} testid="fold-fields">
    {#if d.declaration}<p class="ri-note" data-testid="revision-accepted-state" data-state={acceptState.state}><span aria-hidden="true">{acceptState.glyph}</span>{' '}{acceptState.words}</p>{/if}
    <ContractFields revision={d} />
  </Fold>

  <Fold title="Metadata and extensions" id="sec-metadata" toc meta={countOf(metaKeys, 'key')} open={section === 'metadata' || !!hashParam('mdq') || !!hashParam('mdp')} testid="fold-metadata">
    <ContractMetadata revision={d} />
  </Fold>

  <div data-field={previewFields(P, 'limitations')}><LimitationsSection page={d.limitations} /></div>

  <Fold title="Source" id="sec-source" toc meta="pacto.yaml" open={sourceAsked} ontoggle={(e) => { if (e.currentTarget.open) sourceOpen = true; }} testid="fold-source">
    {#if sourceOpen || sourceAsked}<ContractSource revisionKey={key} />{/if}
  </Fold>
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

  <!-- The contract page's tables (#600 N7): dependencies, configuration keys and the
       metadata and extensions keys, for fine search, behind Search / table view. -->
  <TableToggle count={tableRows} testid="revision-table-toggle">
    <table class="kv-table">
      <caption>Dependencies</caption>
      <thead><tr><th scope="col">Dependency</th><th scope="col" class="re-n">Accepts</th><th scope="col" class="re-w">Range</th></tr></thead>
      <tbody>{#each d.dependencies?.items ?? [] as e, i (`${e.to?.key}:${i}`)}<tr><td><bdi>{e.to?.label || e.to?.key}</bdi></td><td class="re-n">{e.compatibility || ''}</td><td class="re-w">{e.rangeStatus || 'unknown'}, {e.required === false ? 'optional' : 'required'}</td></tr>{/each}</tbody>
    </table>
    <table class="kv-table">
      <caption>Configuration keys</caption>
      <thead><tr><th scope="col">Key</th><th scope="col" class="re-n">Type</th><th scope="col" class="re-n">Required</th></tr></thead>
      <tbody>{#each tableKeys as k (`${k.block}/${k.key}`)}<tr><td><bdi>{k.key}</bdi></td><td class="re-n">{k.type || ''}</td><td class="re-n">{k.required ? 'yes' : 'no'}</td></tr>{/each}</tbody>
    </table>
    <table class="kv-table kv-table--mono">
      <caption>Metadata and extensions</caption>
      <thead><tr><th scope="col">Key</th><th scope="col">Value</th></tr></thead>
      <tbody>{#each tableMeta as m (`${m.group}:${m.key}`)}<tr><td><bdi>{m.key}</bdi></td><td><bdi>{m.value}</bdi></td></tr>{/each}</tbody>
    </table>
  </TableToggle>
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
  /* Short words in the table view keep their width, so no column drops under 6ch. */
  .re-n { white-space: nowrap; width: 9ch; }
  .re-w { width: 10ch; }
  .re-invalid { margin: 0; padding-left: var(--sp-2); border-left: 3px solid var(--c-err); overflow-wrap: anywhere; }
  .re-invalid a { text-decoration: underline; }
  .re-breaks [data-state] { color: var(--c-warn); }
  .re-declaration { margin: 0; overflow-wrap: anywhere; min-inline-size: 0; }
  .re-findings-list { list-style: none; margin: var(--sp-1) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .re-findings-list li, .re-path { overflow-wrap: anywhere; min-inline-size: 0; }
  .re-breaks { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .re-breaks li { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; font-size: var(--text-sm); min-width: 0; }
  .rb-reason { color: var(--c-text-2); overflow-wrap: anywhere; min-width: 0; }
</style>
