<script>
  import { fleetGraphFocusUrl, fleetEntityListUrl, fleetAttentionUrl, fleetServicesUrl, fleetEntityUrl, hashForHref } from '../../lib/router.ts';
  import AgentPrompt from '../../components/AgentPrompt.svelte';
  import { abbreviateDigests, plainIds } from '../../lib/format.ts';
  import { formatDate, formatRelative } from '../../lib/dateFormat.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import IdentityBadge from '../../components/IdentityBadge.svelte';
  import ProvenanceMark from '../../components/ProvenanceMark.svelte';
  import HelpTip from '../../components/HelpTip.svelte';
  import { acceptsLabel, businessDomainLabel, replacesTip, serviceKeyName, UNKNOWN_DOMAIN } from '../../lib/entityLabels.ts';
  import OwnershipFact from '../../components/OwnershipFact.svelte';
  import InferredFact from '../../components/InferredFact.svelte';
  import PreviewSection from '../../components/PreviewSection.svelte';
  import AdoptionLine from '../../components/AdoptionLine.svelte';
  import ServiceDelivery from '../../components/ServiceDelivery.svelte';
  import ServiceEnvironments from '../../components/ServiceEnvironments.svelte';
  import ServiceChanges from '../../components/ServiceChanges.svelte';
  import EntityRefList from '../../components/EntityRefList.svelte';
  import RelationshipList from '../../components/RelationshipList.svelte';
  import EvidenceList from '../../components/EvidenceList.svelte';
  import LimitationsSection from '../../components/LimitationsSection.svelte';
  import PostureBars from '../../components/viz/PostureBars.svelte';
  import DistributionBar from '../../components/viz/DistributionBar.svelte';
  import PolicyList from '../../components/PolicyList.svelte';
  import ConfigurationList from '../../components/ConfigurationList.svelte';
  import InferredFieldList from '../../components/InferredFieldList.svelte';
  import AcceptProposedRanges from '../../components/AcceptProposedRanges.svelte';
  import DeclarePanel from '../../components/DeclarePanel.svelte';
  import Fold from '../../components/Fold.svelte';
  import FieldProvenanceFold from '../../components/FieldProvenanceFold.svelte';
  import LifecycleBadge from '../../components/LifecycleBadge.svelte';
  import ResourceList from '../../components/ResourceList.svelte';
  import Copyable from '../../components/Copyable.svelte';
  import GoldenPathFigure from '../../components/figure/GoldenPathFigure.svelte';
  import CreationFigure from '../../components/figure/CreationFigure.svelte';
  import CreateServicePanel from '../../components/CreateServicePanel.svelte';
  import Glyph from '../../components/figure/Glyph.svelte';
  import { creationStatus } from '../../lib/goldenFigures.ts';
  import { readinessSegments, signatureSegments, signatureState, segmentTotal, complianceSegments, READINESS_STATES } from '../../lib/distributions.ts';
  import { dropService, inService } from '../../lib/identityContext.ts';
  import { api } from '../../lib/api.ts';
  import { miraServiceLink } from '../../lib/delivery.ts';
  import { formatCount, countOf } from '../../lib/format.ts';
  import StatusStrip from '../../components/StatusStrip.svelte';
  import ServiceAttention from '../../components/ServiceAttention.svelte';
  import ServiceNeighbourhood from '../../components/ServiceNeighbourhood.svelte';
  import WhereItRuns from '../../components/WhereItRuns.svelte';
  import { worstState, partState } from '../../lib/status.ts';
  import { df, previewFields } from '../../lib/serviceCore.ts';
  import { contributionChain, dependentGroup } from '../../lib/serviceFolds.ts';
  import FocusFigure from '../../components/figure/FocusFigure.svelte';
  import CardList from '../../components/CardList.svelte';
  import PactoDid from '../../components/PactoDid.svelte';

  // The principal operational service page. It renders ONLY the
  // product entity-detail payload (never the snapshot): owner + ownership conflicts,
  // bounded revisions / deployments / expected-dependencies / dependents previews, the
  // observed/differences relationship summary, findings attributed to exact entities,
  // recent evidence, and limitations. Every related entity uses EntityLink; every
  // preview is truncation-honest via PreviewSection.
  //
  // The operational summary below is drawn from `summary`, the backend aggregate over
  // the service's COMPLETE target / revision / edge populations. It is deliberately not
  // computed from the previews beside it: those are capped at 200 items, so counting
  // them would quietly turn "the first 200 targets" into "this service".
  // acceptSigned is the intent a signing login for the accept plan came back with.
  // canDeclare and declareQuery reach only a contributed inferred offering: declare=1
  // opens its Accept panel, signed is the intent a signing login came back with.
  // createService and portalCreateURL are the host's capabilities for the golden path's
  // Create service panel; createQuery.signed is the intent its signing login came back with.
  let { detail, stats = false, deliveryState = 'unknown', refreshTick = 0, miraURL = '', changesQuery = {}, acceptSigned = '', canDeclare = false, declareQuery = {}, createService = false, portalCreateURL = '', createQuery = {} } = $props();
  const d = $derived(detail.service ?? {});
  // A producer's contribution names no owner and is never delivered: its owner and
  // Delivery blocks would only offer to set what no contract declares.
  const contributed = $derived(!!d.contribution);
  // The server lists accept-offering only for a verified inferred offering on a host that writes.
  const acceptable = $derived(contributed && canDeclare && (detail.actions ?? []).includes('accept-offering'));
  let acceptToggled = $state(null);
  const acceptOpen = $derived(acceptToggled ?? !!declareQuery.open);
  // The Delivery section's Stage rows, bound out so the Environments section joins them without a second fetch.
  let deliveryRows = $state([]);
  let deliveryCompleteness = $state('');
  let deliveryListing = $state('');
  const key = $derived(detail.entity?.key ?? '');
  // The team whose run records "What Pacto did for you" counts.
  const ownerKey = $derived(d.ownership?.ref?.key ?? '');
  const ownerLabel = $derived(d.ownership?.ref?.label || d.ownership?.owner || ownerKey);
  const bd = $derived(detail.entity?.businessDomain ?? '');
  // The graph focus is a meaningful continuation for the neighborhood previews
  // (dependencies/dependents/differences), whose exact contents live in the graph.
  const graphHref = $derived(fleetGraphFocusUrl('service', key));
  // A capped preview must have somewhere complete to send the user: the scoped
  // inventory lists page the SAME bounded Entities endpoint by canonical ServiceKey,
  // so "5 of 47" is a real answer away rather than a dead end.
  const allRevisionsHref = $derived(fleetEntityListUrl('revision', { service: key }));
  // "All revisions" is the exhaustive variant of a list that is usually already on the
  // page, so it opens on request -- unless nothing is running this service, in which
  // case it is the ONLY place its revisions appear and collapsing it leaves the page
  // saying nothing (the default has to be sensible, not uniform).
  const noneInUse = $derived((d.activeRevisions?.count ?? 0) === 0);
  // Neighbours Kubernetes permissions hide from this person: counted, never named.
  const hidden = (n, plus) => (n ? `${plus ? 'Plus ' : ''}${n === 1 ? '1 service' : `${n} services`} hidden by your Kubernetes permissions.` : '');
  // This page is about one service, so its own name is dropped from the targets,
  // revisions and findings listed on it: a long name repeated on every row hides the
  // part that differs. A target's name is its scope, kind and name; its environment is
  // a column of its own.
  const self = $derived(detail.entity?.label ?? '');
  // Open in Mira: Mira matches spans by service name only, so the link shows
  // only when no other service you can see shares this name.
  const miraHref = $derived(miraServiceLink(self, miraURL));
  let miraFor = $state('');
  $effect(() => {
    const name = self;
    miraFor = '';
    if (!miraHref || !name) return;
    let live = true;
    api.fleetEntities({ kinds: ['service'], text: name, limit: 50 }).then((r) => {
      if (live && !r.truncated && (r.entities ?? []).filter((e) => e.label === name).length === 1) miraFor = name;
    }, () => {});
    return () => { live = false; };
  });
  const own = (items) => (items ?? []).map((r) => inService(r, self));
  // The contract this service runs: the newest revision in use, else the newest known.
  const contract = $derived(
    d.activeRevisions?.items?.[0] ? { ref: d.activeRevisions.items[0], note: 'Latest in use' }
      : d.revisions?.items?.[0] ? { ref: d.revisions.items[0], note: 'Latest known' } : null,
  );
  const caps = $derived(d.capabilities ?? { items: [], total: 0, count: 0 });
  // A range the inferred record proposes for a dependency: the Inferred block offers to accept them all.
  const proposesRanges = $derived((d.inferredFields?.items ?? []).some((f) => f.proposed && f.field?.endsWith('.compatibility')));
  const unresolved = $derived(d.unresolvedDependencies?.items ?? []);
  const provides = $derived(detail.entity?.offering ?? '');
  const used = $derived(d.consumedOfferings ?? { items: [], total: 0, count: 0 });
  // Suggestions matched by name only, keyed by the unresolved ref they came from. They
  // never join the offerings this service declares that it uses.
  const inferred = $derived(new Map((d.inferredOfferings ?? []).map((s) => [s.ref, s])));
  const RANGE_TONE = { satisfied: 'ok', unsatisfied: 'warn', unknown: 'neutral' };
  const findings = $derived((d.findings?.items ?? []).map((it) => (it.entity ? { ...it, entity: inService(it.entity, self) } : it)));

  const sum = $derived(d.summary ?? {});
  const targets = $derived(sum.targets ?? 0);
  // How recently we looked: the one fact about "Recent evidence" the count cannot carry.
  const lastSeen = $derived(d.evidence?.items?.find((e) => e.at)?.at ?? '');
  // Drill-downs from the posture bars stay scoped to THIS service, by canonical key.
  // Sending a service page's "3 non-compliant" to the fleet-wide backlog would answer
  // a question the user did not ask and lose the three rows they clicked for.
  const attentionUrl = $derived((category, extra = {}) => fleetAttentionUrl({ service: key, category, ...extra }));
  // Drift rows are only worth a line each when they are non-zero; a service with no
  // declared dependencies should not be told about seven kinds of zero. Each row links
  // to where its dependencies are listed: the attention item when one exists, else the
  // graph, where declared and observed edges are drawn side by side.
  const drift = $derived([
    { k: 'Declared dependencies', v: sum.declaredDependencies ?? 0, tone: '' },
    { k: 'Declared and observed', v: sum.reconciledMatched ?? 0, tone: 'ok' },
    { k: 'Declared, not observed', v: sum.declaredNotObserved ?? 0, tone: 'warn', href: graphHref },
    { k: 'Observed, not declared', v: sum.observedNotDeclared ?? 0, tone: 'warn', href: graphHref },
    // A golden path raises no attention item, so its rows link nowhere: its
    // Requirements section lists them.
    { k: 'Unresolved declarations', v: sum.unresolvedDeclared ?? 0, tone: 'warn', href: d.template ? undefined : attentionUrl('unresolved') },
    { k: 'Outside accepted range', v: sum.unsatisfiedRanges ?? 0, tone: 'warn', href: d.template ? undefined : attentionUrl('out-of-range') },
    { k: 'Cannot be observed', v: sum.insufficientEvidence ?? 0, tone: '', href: graphHref },
  ].filter((x) => x.v > 0));

  // Readiness is tallied over every known revision; each bucket opens those revisions.
  const readiness = $derived(readinessSegments(sum.readiness, Object.fromEntries(
    READINESS_STATES.map((st) => [st.field, fleetEntityListUrl('revision', { service: key, readiness: st.value })]),
  )));
  // Signatures are tallied over the revisions in use. When no source checked any of
  // them, a bar of one grey slice says less than the sentence that explains it.
  const signatures = $derived(signatureSegments(sum.signatures));
  const signed = $derived(segmentTotal(signatures));
  const noneChecked = $derived(signed > 0 && (sum.signatures?.notChecked ?? 0) === signed);
  const sigRows = $derived(d.signatures?.items ?? []);
  const relEmpty = $derived((d.limitations?.items ?? []).some((l) => l.limitation?.code === 'NEIGHBORHOOD_UNAVAILABLE')
    ? 'Relationships could not be computed. See the limitations below.'
    : 'No traffic observed for this service yet.');
  const current = $derived(d.currentRevision ? inService(d.currentRevision, self) : null);

  // A golden path (service.template, running nowhere) and a service created from one
  // (a declared service.origin). The creation checklist is derived by the fleet; only
  // a step with its signal reads as done, and Unknown keeps the Unknown tone.
  const gp = $derived(d.template ?? null);
  const origin = $derived(d.origin ?? null);
  const creation = $derived(d.creation ?? []);
  const gpSig = $derived(gp ? signatureState(gp.signature) : null);
  const VIA = { dependency: 'dependency', configuration_reference: 'configuration', policy_reference: 'policy' };
  const STEP_LABEL = { signature: 'Signature', contract: 'Contract', validation: 'Validation', plugin: 'Plugin', published: 'Published', fleet: 'Seen by Pacto', deployed: 'Deployed', provisioning: 'Provisioning' };
  // Unknown is neutral (SPEC 2.2): no evidence never reads as done, nor as a warning.
  const stepStatus = (st) => { const s = creationStatus(st); return [s.word, s.tone]; };
  // What the golden path requests, named by the Create service panel before a review.
  const requested = $derived([...new Set((gp?.requirements?.items ?? []).map((u) => u.offering || u.provider?.label || u.provider?.key).filter(Boolean))]);
  const hiddenCreated = $derived(gp?.hiddenCreatedServices ?? 0);
  const hiddenReqs = $derived(gp?.hiddenRequirements ?? 0);
  // Resources: providers the viewer may not see are counted from this service's own
  // declarations and reports, so the number is a lower bound.
  const hiddenProviders = $derived(d.hiddenProviders ?? 0);
  // Configuration entries a resource row already shows as a request: listed by name only.
  // Only a request the current revision declares folds its Configuration entry: another
  // revision's request leaves the current values shown where they are.
  const resourceEntries = $derived(new Set((used.items ?? []).flatMap((u) => (u.requested ?? [])
    .filter((r) => r.consumerRevision?.key && r.consumerRevision.key === d.currentRevision?.key).map((r) => r.entry))));
  const DOCS = 'https://pacto.run/latest/provision-infrastructure/';
  // The inferred service a Pacto target or an accepted declaration took over: one line,
  // the newest first, its age (a Pacto target's only) read against the snapshot so the
  // demo and a paused page agree.
  const replaced = $derived(d.replaces?.[0]);
  const replacedMore = $derived((d.replacesTotal ?? d.replaces?.length ?? 0) - 1);
  const replacedAge = $derived(replaced?.at ? formatRelative(replaced.at, Date.parse(detail.meta?.asOf ?? '') || Date.now()) : '');
  const replacedTip = $derived(plainIds(replacesTip(d.replaces ?? [], d.replacesTotal ?? d.replaces?.length ?? 0)));

  // The first screen (#600 P16): every verdict on it reads the server's entityStatus,
  // so the header, the strip and the sentences below tell one truth.
  const es = $derived(detail.entityStatus ?? null);
  const worst = $derived(worstState(es));
  const contractPart = $derived(partState(es?.parts?.find((p) => p.name === 'contract')?.state));
  const VALID_WORD = { ok: 'Valid', warn: 'Valid with warnings', err: 'Invalid', unknown: 'Validity unknown' };
  const currentSig = $derived.by(() => {
    const row = sigRows.find((r) => r.revision?.key && r.revision.key === d.currentRevision?.key);
    return signatureState(row?.checked ? row.signature : null);
  });
  const repository = $derived(d.currentRevision?.repository || detail.entity?.repository || '');
  const repoHref = $derived(/^https:\/\//.test(repository) ? repository : '');
  const life = $derived(d.lifecycle ?? null);
  const P = 'ProductServiceDetail';
  const STATUS_FIELDS = df('Fleet.EntityStatus', 'parts[].checks', 'parts[].code', 'parts[].drill', 'parts[].name', 'parts[].reason', 'parts[].state', 'reason', 'worst');
  const HEADER_FIELDS = df(P, 'summary.compliance', 'summary.declaredDependencies', 'summary.declaredNotObserved', 'summary.evidence', 'summary.findings',
    'summary.insufficientEvidence', 'summary.invalidRevisions', 'summary.links', 'summary.observedNotDeclared', 'summary.readiness', 'summary.reconciledMatched',
    'summary.revisions', 'summary.revisionsInUse', 'summary.signatures', 'summary.targets', 'summary.unresolvedDeclared', 'summary.unsatisfiedRanges');
  // The folds (#600 P17): resources capped at six with the rest one click away.
  const RESOURCE_CAP = 6;
  let resourcesAll = $state(false);
  const resourcesMeta = $derived([
    countOf(used.total ?? 0, 'request'),
    (used.phases?.failed ?? 0) > 0 ? `${formatCount(used.phases.failed)} failed` : '',
    hiddenProviders > 0 ? `at least ${formatCount(hiddenProviders)} hidden` : '',
  ].filter(Boolean).join(' · '));
  // Dependents worst first, so the group that needs a look leads.
  const DEP_RANK = { NonCompliant: 0, Invalid: 1, Warning: 2, Unknown: 3, NotEvaluated: 4 };
  const dependents = $derived([...(d.dependents?.items ?? [])].sort((a, b) => (DEP_RANK[a.status] ?? 5) - (DEP_RANK[b.status] ?? 5)));
  const CHAIN_KEY = [
    { label: 'Signed contribution read by Pacto', line: 'obs' },
    { label: 'Stale record', line: 'stale' },
  ];
  const CONTRIB_FIELDS = df(P, 'contribution.asOf', 'contribution.cluster', 'contribution.keyId', 'contribution.newerRefused', 'contribution.producer', 'contribution.readAt', 'contribution.ref', 'contribution.repository', 'contribution.stale');
  // The golden path's own payload (field-homes.yaml, page golden-path).
  const GT = 'ProductTemplateDetail';
  // What the signature check read, for its mark: who signed, from where, against what.
  const signatureDetail = (sg) => [
    sg.reason,
    sg.issuer && `Issuer ${sg.issuer}.`,
    (sg.expectedSigner || sg.expectedIssuer) && `Expected ${[sg.expectedSigner, sg.expectedIssuer].filter(Boolean).join(' from ')}.`,
    sg.signerRepository && `Signed from ${sg.signerRepository}${sg.signerCommit ? ` at ${sg.signerCommit}` : ''}.`,
    sg.source && `Checked by ${sg.source}, ${sg.bundles ?? 0} signature ${sg.bundles === 1 ? 'bundle' : 'bundles'}.`,
  ].filter(Boolean).join(' ') || 'No signature detail recorded.';
  const GP_FIELDS = df(P, 'template.createdServices', 'template.hiddenCreatedServices', 'template.hiddenRequirements', 'template.instantiate', 'template.instantiateReason',
    'template.plugins', 'template.provenance', 'template.noReadiness', 'template.byRevision', 'template.ladder', 'template.skeletons', 'template.requirements', 'template.signature', 'template.signatureNote', 'template.unresolvedRequirements');
  const COMPLETENESS_FIELDS = df(P, 'contractCompleteness.asOf', 'contractCompleteness.completeness', 'contractCompleteness.percentComplete', 'contractCompleteness.sections',
    'fields.count', 'fields.hidden', 'fields.items', 'fields.total', 'fields.truncated');
  const REPLACES_FIELDS = df(P, 'replaces[].at', 'replaces[].by', 'replaces[].from', 'replaces[].link', 'replaces[].revision', 'replaces[].signal', 'replaces[].target',
    'replaces[].to', 'replaces[].value', 'replaces[].workload', 'replacesHidden', 'replacesTotal');
</script>

<div class="svc-entity">
{#if changesQuery.section === 'changes'}
  <!-- A service's changes, asked for by address (#600 P37c): the page is that one question. -->
  <div class="se-wrap" data-field={df(P, 'changes.completeness', 'changes.completenessReason', 'changes.count', 'changes.gaps', 'changes.items', 'changes.times', 'changes.timesReason', 'changes.timesUnreadable', 'changes.total', 'changes.truncated')}>
    <ServiceChanges changes={d.changes ?? null} service={key} label={self} {deliveryState} {refreshTick}
      kind={changesQuery.kind ?? ''} offset={changesQuery.offset ?? ''} limit={changesQuery.limit ?? ''} section="changes" />
  </div>
{:else}
  <!-- The header facts (#600 P16): the contract it runs, its signature and validity,
       its owner, repository, the golden path it was created from and the offering it
       provides. Provenance stays in each chip's tooltip. -->
  <section class="se-head" aria-label="About this service" data-testid="service-head">
    <div class="se-fact" data-testid="service-contract" data-field-ref="{P}:currentRevision">
      <span class="se-k">{contributed ? 'Record' : 'Contract'}</span>
      {#if contract}
        <EntityLink ref={inService(contract.ref, self)} showStatus={false} showKind={false} />
        <span class="se-note">{plainIds(contract.note)}</span>
      {:else}
        <span class="se-none">No known revision</span>
      {/if}
    </div>
    {#if d.currentRevision}
      <span class="se-chip-s" data-testid="service-signature" title={currentSig.label}>{currentSig.label}</span>
    {/if}
    {#if es}<span class="se-chip-s" data-testid="service-valid" data-state={contractPart}>{VALID_WORD[contractPart]}</span>{/if}
    {#if d.ownership && !contributed}
      <div class="se-fact" data-testid="service-owner" data-field={df(P, 'ownership.blocked', 'ownership.conflictReason', 'ownership.conflicts', 'ownership.contacts', 'ownership.declared', 'ownership.inferred', 'ownership.owner', 'ownership.provenance', 'ownership.ref', 'ownership.source', 'ownership.unknown')} data-field-ref="{P}:ownerRevision">
        <span class="se-k">Owner</span>
        <!-- Both unowned states lead to this service's own `unowned` attention item,
             the population the fleet counts it in. -->
        <OwnershipFact ownership={d.ownership} unownedHref={fleetAttentionUrl({ service: key, category: 'unowned' })} declaredIn={d.ownerRevision ? inService(d.ownerRevision, self) : null} />
      </div>
    {/if}
    <!-- The business domain is a place to go: it links to the domain page, and a
         service with none says so in a neutral tone. -->
    <div class="se-fact" data-testid="service-domain" data-field={df(P, 'domain', 'inferredBusinessDomain.asOf', 'inferredBusinessDomain.source', 'inferredBusinessDomain.value', 'inferredBusinessDomain.where')}>
      <span class="se-k">Domain</span>
      {#if bd}
        <EntityLink ref={{ kind: 'domain', key: bd, label: bd }} showStatus={false} showKind={false} />
      {:else if detail.entity?.businessDomainUnknown}
        <!-- Unknown is not No domain: an older operator, an unread contract or sources
             that disagree leave Pacto unable to tell, and it says so. -->
        <IdentityBadge label={businessDomainLabel(UNKNOWN_DOMAIN)} tone="neutral" title="Pacto cannot tell this service's domain: no readable contract revision names one, and its sources report none they agree on." describe />
      {:else}
        <IdentityBadge label={businessDomainLabel('')} tone="neutral" title={contributed ? 'The contribution declares no service.domain.' : 'Its contract declares no service.domain.'} describe />
      {/if}
      {#if !bd && d.inferredBusinessDomain}<InferredFact fact={d.inferredBusinessDomain} what="domain" />{/if}
    </div>
    {#if repository}
      <div class="se-fact" data-testid="service-repository">
        <span class="se-k">Repository</span>
        {#if repoHref}<a href={repoHref} target="_blank" rel="noopener noreferrer"><bdi>{repository}</bdi></a>{:else}<bdi class="se-code">{repository}</bdi>{/if}
      </div>
    {/if}
    {#if origin}
      <div class="se-fact" data-testid="service-origin" data-field="service.origin.ref service.origin.digest service.origin.skeleton {df(P, 'origin.behind', 'origin.digest', 'origin.goldenPath', 'origin.provenance', 'origin.reason', 'origin.ref', 'origin.revision')}" title={origin.digest ? `Created from ${origin.ref} (${origin.digest})` : undefined}>
        <span class="se-k"><Glyph kind="golden-path" /> Created from</span>
        <IdentityBadge label="declared" tone="neutral" title="Its contract records this origin. Pacto did not observe the creation." describe />
        {#if origin.goldenPath}
          <EntityLink ref={origin.goldenPath} showStatus={false} showKind={false} />
          {#if origin.revision}<EntityLink ref={origin.revision} showStatus={false} showKind={false} />{/if}
          {#if origin.behind}
            <span class="se-note" data-testid="service-origin-behind" title={`On ${origin.behind.version}, newest ${origin.behind.newest}. Plan the upgrade: ${origin.behind.upgrade}`}>Behind its golden path ({origin.behind.newest} available)</span>
          {/if}
        {:else}
          <code class="se-code">{origin.ref}</code>
          {#if origin.reason}<span class="se-note" title={origin.reason}>{plainIds(origin.reason)}</span>{/if}
        {/if}
      </div>
    {/if}
    {#if provides}
      <div class="se-fact" data-testid="service-offering" data-field="service.offering">
        <span class="se-k">Provides offering</span>
        <EntityLink ref={{ kind: 'offering', key: provides, label: provides }} showStatus={false} showKind={false} />
      </div>
    {/if}
  </section>

  {#if life?.deprecated}
    <!-- G10: a deprecated contract says so before anything else, with its successor. -->
    <p class="se-deprecated t-body-2" role="status" data-testid="service-deprecated" data-field={df(P, 'lifecycle.deprecated', 'lifecycle.successor', 'lifecycle.sunset')}>
      <strong>Deprecated</strong> since {life.deprecated}{life.sunset ? `, sunset ${life.sunset}` : ''}.
      {#if life.successor}Use <a href={fleetEntityUrl('service', life.successor)}><bdi>{life.successor}</bdi></a> instead.{/if}
    </p>
  {/if}

  <!-- Infrastructure claims lead the page (#600 P37c): what this service requested
       through offerings, each pinned by digest; open whenever it holds one. -->
  <div class="se-mark" data-landmark="infrastructure-claims">
    <Fold title="Infrastructure claims" id="sec-resources" testid="fold-resources" meta={resourcesMeta} open={(used.items ?? []).length > 0 || (used.phases?.failed ?? 0) > 0}>
      <div class="se-fold" data-field="{previewFields(P, 'consumedOfferings')} {df(P, 'consumedOfferings.failed', 'consumedOfferings.phaseConsumers', 'consumedOfferings.phases', 'consumedOfferings.range', 'hiddenProviders')}">
        {#if (used.items ?? []).length}
          <ResourceList uses={resourcesAll ? used.items : used.items.slice(0, RESOURCE_CAP)} service={self} miraHref={miraFor === self ? miraHref : ''} />
          {#if used.items.length > RESOURCE_CAP}
            <button type="button" class="btn btn-sm se-more" aria-expanded={resourcesAll} onclick={() => (resourcesAll = !resourcesAll)} data-testid="resources-more">{resourcesAll ? 'Show fewer' : `${formatCount(used.items.length - RESOURCE_CAP)} more`}</button>
          {/if}
          {#if used.truncated}<p class="se-hidden t-body-2" data-testid="resources-truncated">Showing {formatCount(used.count ?? 0)} of {formatCount(used.total ?? 0)}. The pacto CLI entity command lists every resource.</p>{/if}
        {:else}
          <p class="se-none t-body-2">No resource you can see. References that are not digest-pinned or locked are not counted.</p>
        {/if}
        {#if hiddenProviders > 0}<p class="se-hidden t-body-2" data-testid="hidden-providers">At least {countOf(hiddenProviders, 'resource')} from providers you may not see.</p>{/if}
        <p class="se-hidden t-body-2" data-testid="resources-footer">Where a provider's adapter runs, a resize or delete follows the new revision through a provision Operation and a stateful delete or shrink waits for a person; elsewhere it runs in the provider's tools. pacto_edit refuses a request the provider's schema rejects, and pacto validate and push fail on it. <a href={DOCS} target="_blank" rel="noopener noreferrer">Provision infrastructure through contracts</a></p>
      </div>
    </Fold>
  </div>

  {#if es}
    <div data-field={STATUS_FIELDS}>
      <StatusStrip status={es} />
    </div>
  {/if}

  {#if !contributed && !gp}
    <!-- What Pacto did for this service's team, last 24 hours: the run records carry no
         per-service filter, so the block says whose records it counts. -->
    <PactoDid {stats} {refreshTick} query={ownerKey ? { scope: 'teams', teams: ownerKey } : null} across={ownerKey ? ownerLabel : ''} />
  {/if}

  <ServiceAttention service={key} findings={d.findings ? { ...d.findings, items: findings } : undefined} nextAction={d.nextAction ?? null} contacts={contributed ? null : d.ownership?.contacts?.items ?? null} teamKey={contributed ? '' : ownerKey} {refreshTick} />

  {#if contributed}
    {@const chain = contributionChain(d.contribution)}
    <!-- A contributed service follows the same frame; its focus is the producer chain. -->
    <div data-testid="contribution-figure" data-field={CONTRIB_FIELDS}>
      <FocusFigure id="svc-contribution" question="Who told Pacto about this service?" summary={chain.summary} key={CHAIN_KEY}
        center={{ label: self, sub: 'inferred', tone: 'unknown', kind: 'service' }} left={chain.left} right={chain.right} />
    </div>
  {/if}

  <div class="se-mark" data-landmark="around-every-version"><ServiceNeighbourhood service={d} self={key} name={self} version={d.currentRevision?.version ?? ''} tone={worst} moreHref={graphHref} /></div>

  <WhereItRuns service={key} deployments={d.deployments} stageRows={deliveryRows} stagesState={deliveryListing}>
    <!-- Each target by name, for the one a reader wants to open; the rows above are the summary. -->
    <div class="se-wrap" data-testid="service-target-list" data-field={previewFields(P, 'deployments')}>
      <PreviewSection title="Operational targets" level={3} total={d.deployments?.total ?? 0} count={d.deployments?.count ?? 0} truncated={d.deployments?.truncated} viewAllHref={fleetEntityListUrl('target', { service: key })} viewAllLabel="View all targets" empty="No running target observed.">
        <EntityRefList items={own(d.deployments?.items)} showKind={false} env />
      </PreviewSection>
    </div>
    <div class="se-wrap" data-testid="service-environments">
      <ServiceEnvironments placement={d.placement ?? null} stageRows={deliveryRows} stagesState={deliveryListing}
        stagesCompleteness={deliveryCompleteness} asOf={detail.meta?.asOf ?? ''} completeness={detail.meta?.completeness ?? ''} service={key} />
    </div>
    <div class="se-wrap" data-field="{previewFields(P, 'activeRevisions')} {df(P, 'placement.count', 'placement.currentRevision', 'placement.differences', 'placement.differencesError', 'placement.differencesTotal', 'placement.items', 'placement.total', 'placement.truncated')}">
      <PreviewSection title="Revisions in use" level={3} total={d.activeRevisions?.total ?? 0} count={d.activeRevisions?.count ?? 0} truncated={d.activeRevisions?.truncated} viewAllHref={allRevisionsHref} viewAllLabel="View all revisions" empty="No running target matches a revision yet." help="The revisions at least one running target is matched to. Newest first.">
        <EntityRefList items={own(d.activeRevisions?.items)} showStatus={false} />
      </PreviewSection>
    </div>
  </WhereItRuns>

  {#if !contributed}
  <div class="se-wrap" data-testid="service-delivery">
    <AdoptionLine service={self} {deliveryState} {refreshTick} />
    <ServiceDelivery service={self} domain={detail.entity?.domain ?? ''} state={deliveryState} {refreshTick}
      bind:rows={deliveryRows} bind:completeness={deliveryCompleteness} bind:listing={deliveryListing} />
  </div>
  {/if}

  {#if acceptable}
    <!-- Accept the inferred offering as a declared one: the version the person sets, the
         plan first, signed by the person (515-S4). The panel plans only once open. -->
    <Fold title="Accept this offering" testid="offering-accept" open={!!declareQuery.open} ontoggle={(e) => (acceptToggled = e.currentTarget.open)}>
      {#key declareQuery.signed}<DeclarePanel serviceKey={key} offering={provides} open={acceptOpen} signed={declareQuery.signed ?? ''} />{/key}
    </Fold>
  {/if}

  {#if d.ownership?.conflicts?.count}
    <!-- A problem never hides behind a click: the conflict stays above the folds. One
         conflict per line, digests abbreviated, exact key in the tooltip. -->
    <div class="se-conflicts" role="status">
      <div class="se-conflicts-head">
        <strong>Ownership conflict.</strong>
        <span>{d.ownership.conflictReason ? `${d.ownership.conflictReason[0].toUpperCase()}${d.ownership.conflictReason.slice(1)}:` : 'Owners disagree:'}</span>
      </div>
      <ul class="se-conflict-list">
        {#each d.ownership.conflicts.items as c}<li title={c}>{abbreviateDigests(dropService(c, self))}</li>{/each}
        {#if d.ownership.conflicts.truncated}<li class="se-conflict-more">+{d.ownership.conflicts.total - d.ownership.conflicts.count} more</li>{/if}
      </ul>
    </div>
  {/if}

  {#if gp}
    <section class="se-gp" id="sec-golden-path" data-toc="Golden path" aria-labelledby="se-gp-h" data-testid="golden-path" data-field={GP_FIELDS}>
      <div class="se-gp-head">
        <h2 id="se-gp-h" class="t-section-title">Golden path</h2>
        <span data-field={df(GT, 'provenance')}><IdentityBadge label="Golden path" tone="info" title={gp.provenance === 'declared' ? 'Its contract declares service.template and nothing runs it.' : `Nothing runs it; its golden path is ${gp.provenance}, not declared.`} describe /></span>
      </div>
      {#if detail.entity?.summary}<p class="se-lead t-body-2">{detail.entity.summary}</p>{/if}

      <GoldenPathFigure path={key} name={self} version={d.currentRevision?.version ?? ''} hidden={hiddenCreated} />
      <h3 class="t-subsection-title">Create a service from it</h3>
      <!-- Create service (515-S6): with createService false it shows only the commands, as always. -->
      <CreateServicePanel pathKey={key} pathName={self} skeletons={gp.skeletons ?? []} ladder={gp.ladder ?? ''} pathVersion={d.currentRevision?.version ?? ''} {requested} canCreate={createService && !!gp.instantiate?.ref?.includes('@sha256:')} {portalCreateURL} signed={createQuery.signed ?? ''}
        draftName={createQuery.name ?? ''} draftTag={createQuery.draft ?? ''} draftRepository={createQuery.repository ?? ''}>
        {#snippet commands()}
          <div class="se-create" data-testid="golden-path-create" data-field={df(GT, 'instantiate.cli', 'instantiate.mcp', 'instantiate.ref', 'instantiateReason')}>
            {#if gp.instantiate}
              <div class="se-cmd">
                <span class="se-k">CLI</span>
                <Copyable value={gp.instantiate.cli} label="CLI command" iconOnly />
              </div>
              <!-- svelte-ignore a11y_no_noninteractive_tabindex (a long digest-pinned command scrolls sideways; focus lets a keyboard reader scroll it) -->
              <pre class="se-snippet" tabindex="0"><code>{gp.instantiate.cli}</code></pre>
              <AgentPrompt goal="Create a service from this golden path" cli={gp.instantiate.cli} tool={gp.instantiate.mcp} />
              {#if gp.instantiate.mcp}
                <div class="se-cmd">
                  <span class="se-k">MCP</span>
                  <Copyable value={gp.instantiate.mcp} label="MCP call" iconOnly />
                </div>
                <!-- svelte-ignore a11y_no_noninteractive_tabindex (a long digest-pinned command scrolls sideways; focus lets a keyboard reader scroll it) -->
                <pre class="se-snippet" tabindex="0"><code>{gp.instantiate.mcp}</code></pre>
              {/if}
              {#if gp.instantiate.ref?.includes('@sha256:')}
                <p class="se-note">The command names the exact bytes shown here by digest. Set a trust config with --trust or PACTO_DELIVERY_TRUST to check the signature at creation.</p>
              {:else}
                <p class="se-note">The command names a local folder: it copies the files the folder holds when it runs, which may differ from the ones shown here.</p>
              {/if}
            {:else}
              <p class="se-none">{gp.instantiateReason || 'No command is available.'}</p>
            {/if}
          </div>
        {/snippet}
      </CreateServicePanel>

      <div class="se-fact" data-testid="golden-path-signature" data-field={df(GT, 'signatureNote', ...['bundles', 'expectedIssuer', 'expectedSigner', 'issuer', 'reason', 'signer', 'signerCommit', 'signerRef', 'signerRepository', 'source', 'status'].map((f) => `signature.${f}`))}>
        <span class="se-k">Signature</span>
        <IdentityBadge label={gpSig.label} tone={gpSig.value === 'verified' ? 'neutral' : gpSig.tone} title={gp.signature?.reason ?? ''} describe />
        {#if gpSig.value === 'verified' && gp.signature?.signer}<span class="se-sig-signer">Signer {gp.signature.signer}</span>{/if}
        {#if gp.signature && gp.signatureNote}<span class="se-note">{gp.signatureNote}</span>{/if}
        {#if gp.signature}<ProvenanceMark label="How Pacto checked the golden path's signature" text={signatureDetail(gp.signature)} />{/if}
      </div>
      {#if gp.ladder || gp.skeletons?.length}
        <div class="se-fact" data-testid="golden-path-ladder" data-field="service.template.ladder service.template.skeletons[].id service.template.skeletons[].name service.template.skeletons[].ref {df(GT, 'ladder', 'skeletons[].id', 'skeletons[].name', 'skeletons[].ref')}">
          {#if gp.ladder}<span class="se-k">Ladder</span><span>{gp.ladder}</span>{/if}
          {#if gp.skeletons?.length}<span class="se-k">Languages</span><span>{gp.skeletons.map((s) => s.name || s.id).join(', ')}</span>{/if}
        </div>
      {/if}
      {#if gp.noReadiness}<p class="t-meta se-noready" data-testid="golden-path-no-readiness" data-field={df(GT, 'noReadiness')}>No readiness checks<ProvenanceMark label="No readiness checks" text="Services created from it start without readiness checks." /></p>{/if}

      <h3 class="t-subsection-title">Plugins</h3>
      {#if (gp.plugins ?? []).length}
        <!-- One card per plugin: its name, what it does and its options. -->
        <ul class="se-plugins" data-testid="golden-path-plugins" aria-label="Generate plugins the golden path names" data-field="{df(GT, 'plugins[].name', 'plugins[].description', 'plugins[].options')} service.template.plugins[].name service.template.plugins[].description service.template.plugins[].options">
          {#each gp.plugins as p (p.name)}
            <li class="se-plugin">
              <code>{p.name}</code>
              {#if p.description}<span class="t-body-2">{p.description}</span>{/if}
              {#if Object.keys(p.options ?? {}).length}<span>{#each Object.entries(p.options ?? {}) as [k, v] (k)}<code class="se-opt">{k}: {v}</code>{/each}</span>{/if}
            </li>
          {/each}
        </ul>
        <p class="se-note">Plugins run only when the person creating the service names them with --run-plugins.</p>
      {:else}
        <p class="se-none">It names no plugins.</p>
      {/if}

      <h3 class="t-subsection-title">Requirements</h3>
      <div data-testid="golden-path-requirements" data-field="{previewFields(GT, 'requirements')} {previewFields(GT, 'unresolvedRequirements')} {df(GT, 'requirements.failed', 'requirements.phaseConsumers', 'requirements.phases', 'requirements.range', 'hiddenRequirements')}">
        {#if (gp.requirements?.items ?? []).length || (gp.unresolvedRequirements?.items ?? []).length}
          <ul class="se-reqs">
            {#each gp.requirements?.items ?? [] as u, ui (`${u.offering}:${u.provider?.key}:${u.via}:${ui}`)}
              <li>
                {#if u.offering}<a class="se-chip" href={fleetEntityUrl('offering', u.offering)}>{u.offering}</a><span class="se-note">from</span>{/if}
                <EntityLink ref={u.provider} showStatus={false} showKind={false} />
                <IdentityBadge label={VIA[u.via] ?? u.via} tone="neutral" />
                {#if u.rangeStatus}<IdentityBadge label={u.rangeStatus} tone={RANGE_TONE[u.rangeStatus] ?? 'neutral'} title={acceptsLabel(u.compatibility)} describe />{/if}
                <LifecycleBadge lifecycle={u.providerLifecycle} detail={false} />
              </li>
            {/each}
            {#each gp.unresolvedRequirements?.items ?? [] as u (u.ref)}
              <li><IdentityBadge label="unresolved" tone="warn" title={u.reason || ''} describe /><code class="se-code">{u.requestedRef || u.ref}</code></li>
            {/each}
          </ul>
          {#if gp.requirements?.truncated}<p class="se-note">+{(gp.requirements.total ?? 0) - (gp.requirements.count ?? 0)} more</p>{/if}
        {:else if !hiddenReqs}
          <p class="se-none">It consumes no offering.</p>
        {/if}
        {#if hiddenReqs}<p class="se-hidden t-body-2 go">{hiddenReqs === 1 ? '1 requirement' : `${hiddenReqs} requirements`} on services you may not see.</p>{/if}
      </div>
    </section>

    <div class="se-wrap" data-testid="golden-path-created" data-field="{previewFields(GT, 'createdServices')} {df(GT, 'hiddenCreatedServices')}">
      <PreviewSection title="Services created from it" total={gp.createdServices?.total ?? 0} count={gp.createdServices?.count ?? 0} truncated={gp.createdServices?.truncated} viewAllHref={fleetServicesUrl({ createdFrom: key })} viewAllLabel="View all" empty="No service you can see declares it as its origin." help="Services whose contract records this golden path as its origin, matched by content digest.">
        <EntityRefList items={gp.createdServices?.items ?? []} showStatus={false} />
      </PreviewSection>
      <!-- Outside the section so the hidden count shows when every created service is
           hidden; the section links to the full list itself only when it is truncated. -->
      {#if gp.byRevision?.length}
        <p class="se-hidden t-body-2" data-testid="golden-path-by-revision" data-field={df(GT, 'byRevision[].services', 'byRevision[].version')}>{gp.byRevision.map((u) => `${u.services} on ${u.version}`).join(', ')}</p>
      {/if}
      {#if hiddenCreated || ((gp.createdServices?.count ?? 0) > 0 && !gp.createdServices?.truncated)}
        <p class="se-hidden t-body-2">
          {#if hiddenCreated}{hiddenCreated === 1 ? '1 service' : `${hiddenCreated} services`} you may not see.{/if}
          {#if (gp.createdServices?.count ?? 0) > 0 && !gp.createdServices?.truncated}<a href={fleetServicesUrl({ createdFrom: key })}>View all</a>{/if}
        </p>
      {/if}
    </div>
  {/if}

  {#if creation.length}
    <section class="se-gp" id="sec-creation" data-toc="Creation status" aria-labelledby="se-creation-h" data-field={df(P, 'creation[].detail', 'creation[].name', 'creation[].status', 'creation[].step')}>
      <h2 id="se-creation-h" class="t-section-title">Creation status</h2>
      <p class="se-lead t-body-2">Derived from what Pacto observes now. Pacto keeps no record of the creation itself.</p>
      <CreationFigure steps={creation} />
      <ul class="se-steps" data-testid="creation-status">
        {#each creation as st, i (`${st.step}:${st.name ?? ''}:${i}`)}
          {@const [label, tone] = stepStatus(st.status)}
          <li data-step={st.step}>
            <span class="se-step">{STEP_LABEL[st.step] ?? st.step}{st.name ? ` ${st.name}` : ''}</span>
            <IdentityBadge {label} {tone} />
            {#if st.detail}<span class="se-note" title={st.detail}>{plainIds(st.detail)}</span>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <!-- What Pacto read from the service's folder for its current revision, kept apart
       from the contract. The list owns the only disclosure for its rows (clip off). An
       unreadable record says so while folded: its values are unknown, never absent.
       When the completeness fold already lists inferred values, it is their one list
       (muted, filterable), so this block shows only an unreadable record. -->
  {#if d.inferredFields?.unreadable || (d.inferredFields?.total && !d.fields?.items?.some((f) => f.provenance === 'inferred'))}
    <div class="se-wrap" data-testid="service-inferred" data-field={df(P, 'inferredFields.count', 'inferredFields.items', 'inferredFields.total', 'inferredFields.truncated', 'inferredFields.unreadable')}>
      <PreviewSection title={contributed ? `Contributed by ${d.contribution.producer}` : 'Inferred by Pacto'} collapsible open={!!acceptSigned} clip={false} total={d.inferredFields.total} count={d.inferredFields.count ?? 0}
        summary={d.inferredFields.unreadable ? 'Could not be read' : ''} tone={d.inferredFields.unreadable ? 'warn' : ''}
        empty="Pacto could not read the inferred record"
        help={contributed
          ? `Values ${d.contribution.producer} recorded in its signed contribution. They stay inferred and never clear a gate.`
          : "Values Pacto read from the service's folder and keeps apart from the contract. Declare one to make it part of the contract."}>
        <InferredFieldList items={d.inferredFields.items ?? []} total={d.inferredFields.total} unreadable={!!d.inferredFields.unreadable} />
        {#if proposesRanges}<AcceptProposedRanges serviceKey={key} service={self} signed={acceptSigned} />{/if}
      </PreviewSection>
    </div>
  {/if}

  <!-- Everything else the page shows, one fold each (#600 P17): essentials above, the
       rest one click away. A fold that holds a problem starts open. -->
  <div class="se-folds" data-testid="service-folds">

    {#if d.fields || d.contractCompleteness || d.replacesHidden || d.replaces?.some((r) => r.link !== 'pacto-target')}
      <!-- One mark per row; a Pacto-target takeover alone stays the one Replaces line below. -->
      <div class="se-wrap" data-field={COMPLETENESS_FIELDS}>
        <FieldProvenanceFold fields={d.fields} replaces={d.replaces ?? []} replacesTotal={d.replacesTotal ?? d.replaces?.length ?? 0} replacesHidden={d.replacesHidden ?? 0} asOf={detail.meta?.asOf ?? ''} completeness={d.contractCompleteness ?? null}
          contractHref={d.currentRevision?.href ? hashForHref(d.currentRevision.href) : ''} />
      </div>
    {/if}

    <Fold title="Configuration and policies" id="sec-contract" toc testid="fold-contract" meta={`${countOf(d.configurations?.total ?? 0, 'configuration')} · ${countOf(d.policies?.total ?? 0, 'policy', 'policies')}`}>
      <div class="se-grid se-grid--two" data-field="{previewFields(P, 'configurations')} {previewFields(P, 'policies')}">
        <div class="se-wrap" data-testid="service-policies">
          <PreviewSection title="Policies" level={3} total={d.policies?.total ?? 0} count={d.policies?.count ?? 0} truncated={d.policies?.truncated} empty={current ? "This service's current revision declares no policies." : 'No known revision.'}>
            {#if current}<p class="se-from t-body-2">From <EntityLink ref={current} showStatus={false} showKind={false} /></p>{/if}
            <PolicyList items={d.policies?.items ?? []} />
          </PreviewSection>
        </div>
        <div class="se-wrap" data-testid="service-configuration">
          <PreviewSection title="Configuration" level={3} total={d.configurations?.total ?? 0} count={d.configurations?.count ?? 0} truncated={d.configurations?.truncated} empty={current ? "This service's current revision declares no configuration." : 'No known revision.'}>
            {#if current}<p class="se-from t-body-2">From <EntityLink ref={current} showStatus={false} showKind={false} /></p>{/if}
            <ConfigurationList items={d.configurations?.items ?? []} {resourceEntries} />
          </PreviewSection>
        </div>
      </div>
    </Fold>

    <!-- Evidence: who saw this service and what its contract asserts about itself, each
         with its own count (N10), then the newest observations. -->
    <Fold title="Evidence" id="sec-evidence" toc testid="fold-evidence" meta={`${countOf(d.sources?.total ?? 0, 'source')} · ${countOf(caps.total ?? 0, 'capability', 'capabilities')}`}>
      <div class="se-fold">
        <div class="se-fact" data-testid="service-sources" data-field={previewFields(P, 'sources')}>
          <h3 class="t-subsection-title se-h">Sources <span class="se-note">{formatCount(d.sources?.total ?? 0)}</span></h3>
          {#if (d.sources?.items ?? []).length}
            <ul class="se-chips">
              {#each d.sources.items as src (src.key)}<li><EntityLink ref={src} showStatus={false} showKind={false} /></li>{/each}
              {#if d.sources.truncated}<li class="se-note">+{d.sources.total - d.sources.count} more</li>{/if}
            </ul>
          {:else}
            <span class="se-none">No source</span>
          {/if}
        </div>
        {#if d.security}{@const w = d.security.running?.[0]?.security ?? d.security.newest?.security}<div class="se-fact" data-testid="service-security" data-field={df(P, 'security.newest', 'security.running', 'security.runningTotal')}>
          <h3 class="t-subsection-title se-h">Security <span class="se-note">{countOf(d.security.runningTotal, 'running revision')}</span></h3>
          <p class="t-body-2">{#if !w}No revision's vulnerability state is read.{:else if w.status === 'unknown'}Unknown ({w.reason}): never clean.{:else}{w.open.critical} critical, {w.open.high} high open in the worst revision.{/if}</p>
        </div>{/if}
        <div class="se-fact" data-testid="service-capabilities" data-field={previewFields(P, 'capabilities')}>
          <h3 class="t-subsection-title se-h">Declared capabilities <span class="se-note">{formatCount(caps.total ?? 0)}</span></h3>
          <HelpTip label="Declared capabilities" text="Health, metrics and extension assertions this service's contract makes about itself." />
          {#if (caps.items ?? []).length}
            <ul class="se-chips">
              {#each caps.items as c (c)}<li><a class="se-chip" href={fleetServicesUrl({ capability: c })}>{c}</a></li>{/each}
              {#if caps.truncated}<li class="se-note">+{(caps.total ?? 0) - (caps.count ?? 0)} more</li>{/if}
            </ul>
          {:else}
            <span class="se-none">None declared</span>
          {/if}
        </div>
        <div class="se-wrap" data-field={previewFields(P, 'evidence')}>
          <PreviewSection title="Recent evidence" level={3} summary={lastSeen ? `Last observed ${formatDate(lastSeen)}` : ''} total={d.evidence?.total ?? 0} count={d.evidence?.count ?? 0} truncated={d.evidence?.truncated} empty="Pacto holds no recent observation of this service.">
            <EvidenceList items={(d.evidence?.items ?? []).map((ev) => ({ ...ev, target: inService(ev.target ?? {}, self) }))} />
          </PreviewSection>
        </div>
      </div>
    </Fold>

    <!-- Three orthogonal questions: does the running system obey the contract, do we know
         WHICH contract each instance runs, and how recently did we look. -->
    <Fold title="Operational summary" id="sec-operational-summary" toc testid="fold-summary" meta={`${countOf(targets, 'target')} · ${sum.revisionsInUse ?? 0} of ${countOf(sum.revisions ?? 0, 'revision')} in use`}>
      <div class="se-fold" data-field={HEADER_FIELDS}>
        <p class="se-lead t-body-2">
          {targets} operational {targets === 1 ? 'target' : 'targets'} ·
          {#if targets > 0 && (sum.revisionsInUse ?? 0) === 0 && (sum.revisions ?? 0) > 0}{sum.revisions} known {sum.revisions === 1 ? 'revision' : 'revisions'}, none matched to a running target{:else}{sum.revisionsInUse ?? 0} of {sum.revisions ?? 0} known {(sum.revisions ?? 0) === 1 ? 'revision' : 'revisions'} in use{/if}{(sum.invalidRevisions ?? 0) > 0 ? ` · ${sum.invalidRevisions} invalid` : ''}
        </p>
        <PostureBars summary={sum} {attentionUrl} empty="Nothing running has been seen for this service yet." />
        {#if drift.length > 0}
          <h3 class="t-subsection-title se-h">Dependency drift</h3>
          <ul class="se-drift">
            {#each drift as x (x.k)}
              <li class={x.tone ? `tone-${x.tone}` : ''}>{#if x.href}<a href={x.href}><b>{x.v}</b> {x.k}</a>{:else}<b>{x.v}</b> {x.k}{/if}</li>
            {/each}
          </ul>
        {/if}
        {#if segmentTotal(readiness) > 0 || signed > 0}
          <h3 class="t-subsection-title se-h">{contributed ? 'Readiness and signatures' : 'Contract readiness and signatures'}</h3>
          {#if segmentTotal(readiness) > 0}
            <DistributionBar title="Readiness of known revisions" level={4} description="Readiness is declared and gated per revision." segments={readiness} total={sum.revisions ?? null} />
          {/if}
          {#if noneChecked}
            <p class="se-none t-body-2" data-testid="signatures-not-checked">No source that read these revisions checks signatures.</p>
          {:else if signed > 0}
            <DistributionBar title="Bundle signatures of revisions in use" level={4} description="Verified means a publisher rule, pin or policy accepted the signer." segments={signatures} total={sum.revisionsInUse ?? null} />
          {/if}
        {/if}
      </div>
    </Fold>

    <Fold title="Dependencies and dependents" id="sec-dependencies" toc testid="fold-dependencies" meta={`${countOf(sum.declaredDependencies ?? 0, 'dependency', 'dependencies')} · ${countOf(d.dependents?.total ?? 0, 'dependent')}`}>
      <div class="se-fold">
        <!-- The total is every declared dependency: the ones a fleet service provides, the
             external and unresolved ones listed under them, and those hidden by permissions. -->
        <div class="se-wrap" data-testid="service-dependencies">
          <PreviewSection title="Expected dependencies" level={3} help="Declared in the contract. External ones are delivered outside Pacto; unresolved ones match nothing Pacto knows." total={sum.declaredDependencies ?? 0} count={(d.dependencies?.count ?? 0) + unresolved.length} truncated={d.dependencies?.truncated || d.unresolvedDependencies?.truncated} viewAllHref={graphHref} viewAllLabel="Explore in graph" empty={hidden(d.hiddenDependencies, false) || 'No declared dependencies.'}>
            <EntityRefList items={d.dependencies?.items ?? []} showStatus={false} />
            {#if unresolved.length}
              <ul class="se-unresolved" data-field={df(P, 'inferredOfferings[].offering', 'inferredOfferings[].provider', 'inferredOfferings[].reason', 'inferredOfferings[].ref')}>
                {#each unresolved as u (u.ref)}
                  <li data-testid="unresolved-dependency">
                    {#if u.external}
                      <IdentityBadge label="external" />{' '}<code>{u.requestedRef || u.ref}</code>{#if u.version}{' '}<span class="se-note">{u.version}</span>{/if}
                    {:else}
                      <IdentityBadge label="unresolved" tone="warn" title={u.reason || ''} describe />{' '}<code>{u.requestedRef || u.ref}</code>
                    {/if}
                    {#if u.nameFromRef}{' '}<IdentityBadge label="name from ref" title="The contract declares no name for this dependency; Pacto derived it from the ref." describe />{/if}
                    {#if inferred.get(u.ref)}
                      {@const s = inferred.get(u.ref)}
                      {' '}<IdentityBadge label="inferred" tone="neutral" title="Matched by name only; the contract does not declare it" describe />
                      {' '}<a href={fleetEntityUrl('offering', s.offering?.key)} data-testid="inferred-offering">may be the {s.offering?.label ?? s.offering?.key} offering</a>
                    {/if}
                  </li>
                {/each}
              </ul>
            {/if}
            {#if d.hiddenDependencies}<p class="se-hidden t-body-2" data-testid="hidden-dependencies">{hidden(d.hiddenDependencies, true)}</p>{/if}
          </PreviewSection>
        </div>

        <!-- Dependents as cards, grouped by how they fare, worst first. -->
        <section class="se-sub" aria-labelledby="se-dependents-h" data-testid="service-dependents" data-field={df(P, 'dependentsStatus.compliant', 'dependentsStatus.invalid', 'dependentsStatus.nonCompliant', 'dependentsStatus.notEvaluated', 'dependentsStatus.other', 'dependentsStatus.reference', 'dependentsStatus.staleCompliant', 'dependentsStatus.unknown', 'dependentsStatus.warning')}>
          <h3 id="se-dependents-h" class="t-subsection-title se-h">Dependents <span class="se-note">{formatCount(d.dependents?.total ?? 0)}</span></h3>
          {#if (d.dependents?.total ?? 0) > 1}
            <!-- B4: the dependents' compliance over every visible dependent, never the
                 preview; hidden ones are counted in the line below and never here. -->
            <DistributionBar title="Compliance of dependents" level={4} segments={complianceSegments(d.dependentsStatus)} total={d.dependents.total} />
          {/if}
          <CardList items={dependents} key={(r) => r.key} group={dependentGroup} label="Dependents" noun="dependents" empty={hidden(d.hiddenDependents, false) || 'Nothing depends on this service.'} testid="dependents-cards">
            {#snippet card(r)}<EntityLink ref={r} showKind={false} />{/snippet}
          </CardList>
          {#if d.dependents?.truncated}<a class="se-more-link" href={graphHref}>{formatCount((d.dependents.total ?? 0) - (d.dependents.count ?? 0))} more in the graph</a>{/if}
          {#if d.hiddenDependents && (d.dependents?.count ?? 0) > 0}<p class="se-hidden t-body-2" data-testid="hidden-dependents">{hidden(d.hiddenDependents, true)}</p>{/if}
        </section>

        <!-- What Pacto saw this service talk to, muted beside what it declares. -->
        <div class="se-wrap se-observed" data-testid="service-relationships">
          <PreviewSection title="Observed traffic and differences" level={3} total={d.relationships?.total ?? null} count={d.relationships?.count ?? 0} truncated={d.relationships?.truncated} viewAllHref={graphHref} viewAllLabel="Open differences view" empty={relEmpty} help="What Pacto has actually seen this service talk to, and where that disagrees with what its contract declares.">
            <RelationshipList items={d.relationships?.items ?? []} selfKey={key} showClaims />
          </PreviewSection>
          {#if miraHref && miraFor === self}
            <p class="t-body-2 se-mira">
              <a href={miraHref} target="_blank" rel="noopener noreferrer" data-testid="service-mira-link">Open in Mira</a>
              <HelpTip label="Open in Mira" text="Opens this service's spans in Mira. Mira matches by service name only." />
            </p>
          {/if}
        </div>
      </div>
    </Fold>

    <Fold title="Changes over time" id="sec-changes-over-time" toc testid="fold-changes" meta={countOf(d.revisions?.total ?? 0, 'revision')} open={!!(changesQuery.section || changesQuery.kind || changesQuery.offset)}>
      <div class="se-fold" data-field={previewFields(P, 'revisions')}>
        <div class="se-wrap" data-field={df(P, 'changes.completeness', 'changes.completenessReason', 'changes.count', 'changes.gaps', 'changes.items', 'changes.times', 'changes.timesReason', 'changes.timesUnreadable', 'changes.total', 'changes.truncated')}>
          <ServiceChanges changes={d.changes ?? null} service={key} label={self} {deliveryState} {refreshTick}
            kind={changesQuery.kind ?? ''} offset={changesQuery.offset ?? ''} limit={changesQuery.limit ?? ''} section={changesQuery.section ?? ''} />
        </div>
        <!-- Full width, like targets: a revision's name is the service's name and its version. -->
        <div class="se-wrap" data-testid="service-all-revisions">
          <PreviewSection title="All revisions" level={3} collapsible open={noneInUse} summary="Every revision Pacto knows, in use or not" total={d.revisions?.total ?? 0} count={d.revisions?.count ?? 0} truncated={d.revisions?.truncated} viewAllHref={allRevisionsHref} viewAllLabel="View all revisions" empty="No known revisions."
            help="Newest first, whether or not anything is running them. Readiness is declared per revision. Open one to see its gate.">
            <EntityRefList items={own(d.revisions?.items)} showStatus={false} showDate />
          </PreviewSection>
        </div>
      </div>
    </Fold>

    <!-- A configuration or policy reference is NOT a dependency: it never enters the
         graph, so this is the one place the referenced service learns who reaches in. -->
    <Fold title="Referenced by and replaces" id="sec-referenced" toc testid="fold-referenced" meta={`${countOf(d.referencedBy?.total ?? 0, 'reference')}${replaced ? ` · replaces ${countOf(d.replacesTotal ?? d.replaces?.length ?? 0, 'service')}` : ''}`}>
      <div class="se-fold">
        <div class="se-wrap" data-field={previewFields(P, 'referencedBy')}>
          <PreviewSection title="Referenced by" level={3} total={d.referencedBy?.total ?? 0} count={d.referencedBy?.count ?? 0} truncated={d.referencedBy?.truncated} empty="No service references this service's configuration or policy." help="These services reference this one's configuration or policy contract. The graph shows runtime dependencies only, so these references stay off it.">
            <EntityRefList items={d.referencedBy?.items ?? []} showStatus={false} />
          </PreviewSection>
        </div>
        {#if replaced}
          <div class="se-fact se-replaces" data-testid="service-replaces" data-field={REPLACES_FIELDS}>
            <span>Replaces <bdi class="se-code" title={serviceKeyName(replaced.from)}>{plainIds(serviceKeyName(replaced.from))}</bdi>{replacedAge ? ` · ${replacedAge}` : ''}{replacedMore > 0 ? ` +${formatCount(replacedMore)} more` : ''}</span>
            <HelpTip label="Replaces" text={replacedTip} />
          </div>
        {:else}
          <p class="se-none t-body-2">It replaces no inferred service.</p>
        {/if}
      </div>
    </Fold>

    {#if sigRows.length}
      <!-- One row per revision in use: what its signature check found and who the signer is. -->
      <Fold title="Signatures" id="sec-signatures" toc testid="fold-signatures" meta={countOf(d.signatures?.total ?? 0, 'revision')}>
        <div class="se-wrap" data-testid="service-signatures" data-field={previewFields(P, 'signatures')}>
          <PreviewSection title="Signatures of the revisions in use" level={3} total={d.signatures?.total ?? 0} count={d.signatures?.count ?? 0} truncated={d.signatures?.truncated} help="The bundle signature of each revision in use, as checked by the source that read it from a registry.">
            <ul class="se-sigs">
              {#each sigRows as row (row.revision?.key)}
                {@const st = signatureState(row.checked ? row.signature : null)}
                <li>
                  <EntityLink ref={inService(row.revision, self)} showStatus={false} showKind={false} />
                  <IdentityBadge label={st.label} tone={st.tone} title={row.signature?.reason ?? ''} describe />
                  {#if st.value === 'verified' && row.signature?.signer}<span class="se-sig-signer">Signer {row.signature.signer}, declared by its own contract</span>{/if}
                  {#if st.value === 'unverified' && row.signature?.expectedSigner}<span class="se-sig-signer">Expected signer {row.signature.expectedSigner}, declared by its own contract</span>{/if}
                  {#if row.referrersUnavailable}<span class="se-note">Referrers unavailable</span>{:else if row.checked}<span class="se-note">{row.referrers} {row.referrers === 1 ? 'referrer' : 'referrers'}</span>{/if}
                </li>
              {/each}
            </ul>
          </PreviewSection>
        </div>
      </Fold>
    {/if}

    <!-- What makes this page's answer uncertain; the knowledge banner above states it, never folded. -->
    <div class="se-wrap" data-field={previewFields(P, 'limitations')}>
      <LimitationsSection page={d.limitations} />
    </div>
  </div>
{/if}
</div>

<style>
  .svc-entity { display: flex; flex-direction: column; gap: var(--sp-4); }
  .se-folds { display: flex; flex-direction: column; min-inline-size: 0; }
  .se-fold, .se-sub { display: flex; flex-direction: column; gap: var(--sp-3); min-inline-size: 0; }
  .se-h { margin: 0; }
  .se-more { align-self: flex-start; }
  .se-observed { color: var(--c-text-2); }
  .se-plugins { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
  .se-plugin { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); min-inline-size: 0; overflow-wrap: anywhere; }
  @media (pointer: coarse) { .se-more-link { display: inline-flex; align-items: center; min-block-size: 44px; } }
  .se-hidden { margin: var(--sp-2) 0 0; color: var(--c-text-3); }
  /* A long chip list wraps inside its fact rather than widening the page. */
  .se-fact { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-width: 0; max-width: 100%; }
  .se-chips { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1); min-width: 0; }
  .se-chip { display: inline-block; font-size: var(--text-xs); padding: 2px 8px; border-radius: var(--radius-xs); color: var(--c-text); background: var(--c-surface-inset); border: 1px solid var(--c-border); text-decoration: none; overflow-wrap: anywhere; }
  .se-chip:hover { color: var(--c-accent); border-color: var(--c-accent); }
  .se-note { color: var(--c-text-3); font-size: var(--text-xs); }
  .se-none { color: var(--c-text-3); }
  .se-replaces { color: var(--c-text-3); font-size: var(--text-sm); overflow-wrap: anywhere; }
  .se-wrap { display: contents; }
  /* A parity landmark (#600 P37c) needs a box of its own; the column gap stays the page's. */
  .se-mark { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .se-unresolved { list-style: none; margin: var(--sp-1) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .se-unresolved li { padding: var(--sp-1) var(--sp-2); overflow-wrap: anywhere; }
  .se-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .se-k :global(.kind-glyph) { vertical-align: -5px; }
  .se-conflicts {
    display: flex; flex-direction: column; gap: var(--sp-2);
    padding: var(--sp-3); border-radius: var(--radius-md); font-size: var(--text-sm);
    background: var(--c-warn-bg); border: 1px solid var(--c-warn-border);
  }
  .se-conflicts-head { display: flex; gap: var(--sp-2); flex-wrap: wrap; align-items: baseline; }
  .se-conflict-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .se-conflict-list li { overflow-wrap: anywhere; }
  .se-conflict-more { color: var(--c-text-3); }
  .se-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); gap: var(--sp-3); align-items: start; }
  .se-grid--two { grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr)); }
  /* Same frame as a PreviewSection -- this block is a section like any other, it just
     renders bars instead of a list. Its padding matches so the page has one rhythm. */
  .se-lead { margin: 0; }
  .se-drift { list-style: none; margin: 0; padding: 0; display: flex; gap: var(--sp-2); flex-wrap: wrap; }
  .se-drift li { font-size: var(--text-sm); color: var(--c-text-2); background: var(--c-surface-inset); border: 1px solid var(--c-border); border-left: 3px solid var(--tone-c, var(--c-neutral)); padding: 2px 10px; border-radius: var(--radius-xs); }
  .se-drift li a { color: inherit; text-decoration: none; }
  .se-drift li a:hover { color: var(--c-accent); }
  .se-sigs { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .se-sigs li { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; padding: var(--sp-1) var(--sp-2); min-width: 0; }
  .se-sig-signer { font-size: var(--text-sm); color: var(--c-text-2); overflow-wrap: anywhere; min-width: 0; }
  .se-from { margin: 0 0 var(--sp-2); color: var(--c-text-3); }
  .se-drift li b { color: var(--c-text); font-variant-numeric: tabular-nums; }
  .tone-ok { --tone-c: var(--c-ok); }
  .tone-warn { --tone-c: var(--c-warn); }
  .se-gp { border: 1px solid var(--c-border); border-radius: var(--radius-md); padding: var(--sp-4); background: var(--c-surface); display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .se-gp h2, .se-gp h3 { margin: 0; }
  .se-noready { display: flex; align-items: center; gap: var(--sp-1); margin: 0; }
  .se-gp-head { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .se-create { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .se-cmd { display: flex; align-items: center; gap: var(--sp-2); }
  /* A long command scrolls by itself and never widens the page. */
  .se-snippet { margin: 0; padding: var(--sp-2) var(--sp-3); max-width: 100%; overflow-x: auto; background: var(--c-surface-inset); border: 1px solid var(--c-border); border-radius: var(--radius-sm); font-size: var(--text-sm); }
  .se-code { overflow-wrap: anywhere; font-size: var(--text-sm); }
  .se-opt { display: inline-block; margin: 0 var(--sp-1) var(--sp-1) 0; overflow-wrap: anywhere; }
  .se-reqs, .se-steps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .se-reqs li, .se-steps li { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-width: 0; }
  .se-step { font-weight: 600; min-width: 9rem; }
  /* A detail can carry a registry URL: it breaks anywhere rather than spill (SPEC 24.5). */
  .se-steps .se-note, .se-reqs .se-note { min-width: 0; overflow-wrap: anywhere; }
</style>
