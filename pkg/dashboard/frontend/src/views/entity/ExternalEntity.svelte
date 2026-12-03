<script>
  import { formatCount, shortDigest } from '../../lib/format.ts';
  import { formatRelative } from '../../lib/dateFormat.ts';
  import { cap } from '../../lib/cap.svelte.ts';
  import ShowAll from '../../components/ShowAll.svelte';
  import { externalClassNoun, externalClassLabel, externalJoinWords, serviceKeyName } from '../../lib/entityLabels.ts';
  import { fleetEntityUrl } from '../../lib/router.ts';
  import { df } from '../../lib/serviceCore.ts';
  import FocusFigure from '../../components/figure/FocusFigure.svelte';
  import TableToggle from '../../components/TableToggle.svelte';
  import Button from '../../lib/primitives/Button.svelte';
  import EntityLink from '../../components/EntityLink.svelte';
  import ExternalProvenance from '../../components/ExternalProvenance.svelte';
  import IdentityBadge from '../../components/IdentityBadge.svelte';
  import ProvenanceMark from '../../components/ProvenanceMark.svelte';
  import OwnerLink from '../../components/OwnerLink.svelte';
  import DeclarePanel from '../../components/DeclarePanel.svelte';

  // An external system's page: the services that declare, call or use it first, then how
  // Pacto knows it. The catalog that classified it (or how its consumers join it) is in
  // view, then where each source recognized it: every declaration, configuration source
  // (inferred) and trace source (observed). Pacto observes no health for it, so nothing
  // here is a verdict.
  // canDeclare: the host plans claims for this caller (capabilities.declare);
  // declareQuery: declare=1 opens the claim panel, signed is the intent a signing
  // login came back with.
  let { detail, canDeclare = false, declareQuery = {} } = $props();
  const x = $derived(detail.external ?? {});
  const rec = $derived(x.external ?? {});
  const consumers = $derived(x.consumers ?? []);
  const catalog = $derived(x.catalog ?? null);
  const hidden = $derived(rec.hiddenConsumers ?? 0);
  const totalConsumers = $derived(rec.consumersTotal ?? consumers.length);
  const plural = (n, one, many) => `${formatCount(n)} ${n === 1 ? one : many}`;
  const ORIGIN = { default: 'Default catalog', organization: 'Organization catalog' };
  const signatureWords = (c) => (c.signature === 'verified' ? `signature verified${c.signer ? ` (${c.signer})` : ''}` : `signature ${c.signature || 'unknown'}`);
  // Required and optional describe a declaration; a consumer no contract declares says
  // how Pacto knows it instead.
  // The inferred contract under pacto-inferred (517-S3). Its revisions come
  // operator-signed first, so the first is the one shown, and the mark says only what its
  // own signature check established (fleet.SignatureWords). A restricted view drops the
  // surface and says so (surfaceHidden).
  const provider = $derived(rec.provider ?? null);
  const shown = $derived(provider?.revisions?.[0] ?? null);
  const byOperator = $derived(shown?.signature?.source === 'operator');
  const providerSignature = (sig) => {
    if (!sig) return 'Signature not checked, publisher unknown';
    if (sig.source === 'operator') return "Published and signed by this installation's operator from what Pacto sees";
    if (sig.status === 'unsigned') return 'Unsigned, publisher unknown';
    if (!sig.status || sig.status === 'unknown') return 'Signature could not be checked, publisher unknown';
    return `Signed${sig.signer ? ` by ${sig.signer}` : ''}, not by this installation's operator (${sig.status})`;
  };
  const markTitle = $derived(`${providerSignature(shown?.signature)}; a range is never checked against it`);
  // When the surface was computed and whether that run saw everything: a partial run
  // carries earlier values forward, so they never read as current.
  const surfaceMeta = $derived.by(() => {
    const s = shown?.surface;
    if (!s) return '';
    const asOf = s.asOf ? `Computed ${formatRelative(s.asOf)}` : 'Computed at an unknown time';
    return s.completeness?.state === 'partial'
      ? `${asOf}; partial${s.completeness.limitations?.length ? ` (${s.completeness.limitations.join(', ')})` : ''}: some sources did not answer, so values may be carried over from earlier runs`
      : `${asOf}; complete`;
  });
  const SURFACE = [['hosts', 'Hosts'], ['ports', 'Ports'], ['clients', 'Clients']];
  const caps = { hosts: cap(12), ports: cap(12), clients: cap(12) };
  const seenWords = (v) => `seen by ${(v.sources ?? []).join(', ')}${v.lastSeen ? `, last seen ${formatRelative(v.lastSeen)}` : ''}`;
  // What changed between the two revisions shown first (517-S4). A change no source
  // checked the signatures of says so: it never raises an attention item.
  const change = $derived(provider?.change ?? null);
  const MAX_CHANGE_VALUES = 10;
  const capped = (verb, xs) => (xs?.length ? `${verb} ${xs.slice(0, MAX_CHANGE_VALUES).join(', ')}${xs.length > MAX_CHANGE_VALUES ? ` and ${formatCount(xs.length - MAX_CHANGE_VALUES)} more` : ''}.` : '');
  const changeTip = $derived(change ? [
    change.openapiFrom || change.openapiTo ? `OpenAPI ${change.openapiFrom || 'none'} → ${change.openapiTo || 'none'}.` : '',
    capped('Surface added', change.added), capped('Surface removed', change.removed),
    change.checked ? "This installation's operator signed both revisions." : "No source checked these revisions' signatures, so this change raises no attention item.",
  ].filter(Boolean).join(' ') : '');
  // Who owns it (517-S5): the claiming service's verified owner, a claim the viewer
  // cannot see, or nobody yet. Routing to the default approvers grants no right, so
  // the Claim button follows canDeclare and the plan's refusal, never the routing.
  const claim = $derived(rec.claim ?? null);
  // More than one claim: none counts, and only retracting settles it, so no Claim button.
  const claimants = $derived(rec.claimants ?? 0);
  const claimable = $derived(canDeclare && rec.class !== 'other-egress' && !claim?.hidden && claimants < 2);
  let claimToggled = $state(null);
  const claimOpen = $derived(claimToggled ?? !!declareQuery.open);
  const ROUTING = "Routed to the installation's default approvers (routing only; it grants no right)";
  // The claim was established by one person at one version; the newest revision may be a later publish.
  const claimTip = $derived(claim ? `Claim established by ${claim.by || 'an unnamed person'}${claim.declaredVersion ? ` at ${claim.declaredVersion}` : ''}${claim.ref ? `; newest revision ${claim.ref}` : ''}` : '');
  // The owner as its canonical key names it: a DRI-only owner is dri:<name>, never team:<name>.
  const claimOwner = $derived(claim?.owner ? (claim.ownerKey?.startsWith('dri:') ? { dri: claim.owner } : { team: claim.owner }) : null);
  const claimer = $derived(claim?.service ? serviceKeyName(claim.service) : '');
  const X = 'Fleet.ExternalDetailData';
  // The consumers as the figure draws them: required ones on a solid wire, the ones only
  // a trace or a configuration source knows on a projected one, each named in its sub.
  const consumerNode = (c) => ({ label: c.service?.label || c.service?.key || 'service', sub: consumerUse(c), tone: 'neutral',
    href: c.service?.key ? fleetEntityUrl('service', c.service.key) : '', edge: { style: c.provenance === 'observed' || c.provenance === 'inferred' ? 'proj' : 'obs' } });
  // How Pacto knows the system (#600 P37c): a catalog entry that classifies it, or the
  // join that names it; the Provenance section below says the rest. Its one node takes a
  // consumer's place, so the figure stays inside the 20-mark density bound.
  const seenNodes = $derived(rec.class === 'other-egress' ? [] : catalog && rec.catalog
    ? [{ label: `Catalog entry ${rec.catalog.entry}`, sub: signatureWords(catalog), tone: catalog.signature === 'verified' ? 'ok' : 'neutral' }]
    : [{ label: externalJoinWords(rec.joinedBy).short, sub: 'no catalog entry', tone: 'unknown' }]);
  const CONSUMER_KEY = [
    { label: 'Declared in a consumer’s contract', line: 'obs' },
    { label: 'Only observed or inferred, never declared', line: 'proj' },
  ];
  // The caption above counts them; the figure says what its drawing cannot.
  const consumerSummary = 'Pacto observes no health for an external system, so nothing here is a verdict.';
  const consumerUse = (c) => (c.provenance === 'observed' ? 'observed only' : c.provenance === 'inferred' ? 'inferred only' : c.required ? 'required' : 'optional');
  // The managed resources sources read for it (517-S7), grouped by reader: a cluster
  // object, a Terraform state entry or a cloud inventory item, each inferred. Through an
  // offering only when a verified, current provisioning record of the offering's provider
  // names it; every other one is outside the contract. The cluster is named by its
  // display name, never its uid. The answer carries at most 20; the rest are counted.
  const resources = $derived(rec.resources ?? []);
  const resourcesTotal = $derived(rec.resourcesTotal ?? resources.length);
  const hiddenResources = $derived(rec.hiddenResources ?? 0);
  const outsideShown = $derived(resources.filter((r) => r.contract !== 'offering').length);
  const READER = {
    crossplane: ['Crossplane', 'a Crossplane object'], ack: ['ACK', 'an ACK object'], 'config-connector': ['Config Connector', 'a Config Connector object'],
    aso: ['ASO', 'an ASO object'], terraform: ['Terraform', 'Terraform state'], 'aws-resource-explorer': ['Cloud inventory', 'AWS Resource Explorer'],
    'gcp-cloud-asset': ['Cloud inventory', 'GCP Cloud Asset Inventory'], 'azure-resource-graph': ['Cloud inventory', 'Azure Resource Graph'],
  };
  const resourceGroups = $derived.by(() => {
    const by = new Map();
    for (const r of resources) {
      const g = READER[r.source]?.[0] ?? r.source;
      by.set(g, [...(by.get(g) ?? []), r]);
    }
    return [...by];
  });
  // The kind of a cluster object, the Terraform type or the inventory type, without its API group.
  const kindOf = (t) => (t ?? '').split('/').pop();
  const resourceTip = (r) => [
    `Inferred from ${READER[r.source]?.[1] ?? r.source}${r.location ? ` ${r.location}` : ''}`,
    r.type ? `type ${r.type}` : '', r.namespace ? `namespace ${r.namespace}` : '', r.claim ? `claim ${r.claim}` : '',
    r.missing?.length ? `not read: ${r.missing.join(', ')}` : '',
    r.observedAt ? `read ${formatRelative(r.observedAt)}` : 'read at an unknown time',
    r.contract === 'offering' && r.evidence ? `provisioning record ${r.evidence}` : '',
  ].filter(Boolean).join('; ');
  let offeringFocus = $state('');
  let focusN = 0;
  // Both paths open the claim panel with its Offering field focused: one names an offering of the fleet, the other a new one.
  function claimWith(mode) {
    claimToggled = true;
    offeringFocus = `${mode}#${++focusN}`;
  }
</script>

<div class="external-entity">
  <p class="t-meta xe-wrap xe-facts" data-testid="external-facts" data-field={df(X, 'external.label', 'external.key', 'external.class', 'external.aliases')} title={rec.key}>
    {externalClassLabel(rec.class)}{#if rec.aliases?.length} · also known as <bdi>{rec.aliases.join(', ')}</bdi>{/if}
  </p>
  {#if x.foldedInto}
    <p class="xe-note t-body-2" data-testid="external-folded-into" data-field={df(X, 'foldedInto')}>This answer folds it into <a href={fleetEntityUrl('external', x.foldedInto)}>Other egress</a>, beyond the cap on how many one answer names, so the list and the graph do not show it. The answer is partial.</p>
  {/if}
  {#if rec.class === 'other-egress' || rec.folded}
    <p class="xe-note t-body-2" data-testid="external-folded" data-field={df(X, 'external.folded')}>This node folds {plural(rec.folded ?? 0, 'external system', 'external systems')}, the least consumed beyond the cap on how many one answer names. The answer is partial; each folded system keeps its own identity in the snapshot.</p>
  {/if}

  <section class="xe-section" data-landmark="depends-pacto-see" id="sec-consumers" data-toc="Consumers" aria-labelledby="fig-external-consumers-fig-q" data-field={df(X, 'consumers[].provenance', 'consumers[].required', 'consumers[].service', 'consumers[].versions', 'external.consumers', 'external.consumersTotal', 'external.hiddenConsumers')}>
    <p class="t-meta xe-caption">{plural(totalConsumers, 'service declares, calls or uses', 'services declare, call or use')} {rec.class === 'other-egress' ? 'the external systems this node folds' : `this ${externalClassNoun(rec.class)}`}{consumers.length < totalConsumers ? `; the first ${formatCount(consumers.length)} are listed` : ''}.{#if hidden}{' '}<span data-testid="external-hidden-consumers">{plural(hidden, 'more service', 'more services')} you cannot see {hidden === 1 ? 'declares, calls or uses' : 'declare, call or use'} it.</span>{/if}</p>
    <FocusFigure id="external-consumers-fig" question={`Who depends on ${rec.label || rec.key || 'it'}, and how does Pacto see it?`} summary={consumerSummary} key={CONSUMER_KEY}
      center={{ label: rec.label || rec.key || 'external system', sub: externalClassNoun(rec.class), tone: 'neutral', kind: 'external' }}
      left={{ title: 'Declare, call or use it', nodes: consumers.slice(0, seenNodes.length ? 5 : 6).map(consumerNode), total: totalConsumers }}
      right={{ title: 'How Pacto sees it', nodes: seenNodes, total: seenNodes.length }} />
    {#if consumers.length}
      <TableToggle count={consumers.length} testid="external-consumers-table">
        <div class="data-scroll" role="region" aria-label="Consumers">
          <table class="data-table" data-testid="external-consumers">
            <caption class="visually-hidden">The services that declare, call or use this external system, whether they require it (or how Pacto knows them) and the versions they name</caption>
            <thead><tr><th scope="col">Service</th><th scope="col">Required</th><th scope="col">Declared version</th></tr></thead>
            <tbody>
              {#each consumers as c (c.service?.key)}
                <tr>
                  <th scope="row"><EntityLink ref={c.service} showStatus={false} showKind={false} /></th>
                  <td data-label="Required" data-testid="external-consumer-use">{consumerUse(c)}</td>
                  <td data-label="Declared version">{#if c.versions?.length}<span class="cell-clip" title={c.versions.join(', ')}><bdi>{c.versions.join(', ')}</bdi></span>{:else}<span class="t-meta">none named</span>{/if}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </TableToggle>
    {/if}
  </section>



  {#if resources.length || hiddenResources}
    <section class="xe-section" id="sec-resources" data-toc="Resources" aria-labelledby="xe-resources-h" data-field={df(X, 'external.resources', 'external.resourcesTotal', 'external.hiddenResources')}>
      <h2 id="xe-resources-h" class="t-section-title">Resources</h2>
      <!-- Every resource hidden: say how many, never "0 read ... 7 more". -->
      <p class="t-meta xe-caption" data-testid="external-resources-caption">{#if resources.length}{plural(resourcesTotal, 'managed resource', 'managed resources')} read for it; {formatCount(outsideShown)}{resources.length < resourcesTotal ? ` of the first ${formatCount(resources.length)}` : ''} outside the contract.{#if hiddenResources}{' '}<span data-testid="external-resources-hidden">{plural(hiddenResources, 'more resource', 'more resources')} you cannot see.</span>{/if}{:else}<span data-testid="external-resources-hidden">{plural(hiddenResources, 'managed resource', 'managed resources')} read for it, none of which you can see.</span>{/if}</p>
      {#each resourceGroups as [group, list] (group)}
        <div class="xe-res-group" data-testid="external-resource-group">
          <h3 class="t-label">{group}</h3>
          <ul class="xe-res-list">
            {#each list as r, i (`${r.cluster ?? ''}/${r.type}/${r.namespace ?? ''}/${r.name}/${i}`)}
              {@const outside = r.contract !== 'offering'}
              <li class="xe-res" class:xe-res-out={outside} data-testid="external-resource">
                <p class="xe-res-name"><bdi title={r.name}>{r.name}</bdi> <ProvenanceMark label={`Inferred: ${r.name}`} text={resourceTip(r)} /></p>
                <p class="t-meta xe-wrap"><span title={r.type}>{kindOf(r.type)}</span>{#if r.clusterName} · <bdi title={r.clusterName}>{r.clusterName}</bdi>{/if}</p>
                {#if r.engine}
                  <p class="xe-wrap" data-testid="external-resource-engine"><bdi>{r.engine}</bdi></p>
                {:else if r.engineRequested}
                  <p class="t-meta xe-wrap" data-testid="external-resource-engine">requested <bdi>{r.engineRequested}</bdi></p>
                {/if}
                {#if outside}
                  <p class="t-meta" data-testid="external-resource-contract">Outside contract</p>
                {:else}
                  <p class="xe-wrap" data-testid="external-resource-contract">{#if r.offering}Through offering <a href={fleetEntityUrl('offering', r.offering.key)}><bdi>{r.offering.label || r.offering.key}</bdi></a>{:else}Through an offering you cannot see{/if}</p>
                {/if}
                {#if outside && claimable}
                  <div class="xe-res-actions">
                    <Button size="sm" aria-controls={claimOpen ? 'xe-claim-panel' : undefined} onclick={() => claimWith('join')} data-testid="resource-claim-join">Claim into an offering</Button>
                    <Button size="sm" aria-controls={claimOpen ? 'xe-claim-panel' : undefined} onclick={() => claimWith('propose')} data-testid="resource-claim-propose">Propose an offering</Button>
                  </div>
                {/if}
              </li>
            {/each}
          </ul>
        </div>
      {/each}
      {#if resources.length < resourcesTotal}<p class="t-meta" data-testid="external-resources-more">and {formatCount(resourcesTotal - resources.length)} more</p>{/if}
    </section>
  {/if}

  {#if rec.class !== 'other-egress'}
    <section class="xe-section" id="sec-owner" data-toc="Owner" aria-labelledby="xe-owner-h" data-testid="external-owner" data-field={df(X, 'external.claim', 'external.claimants')}>
      <h2 id="xe-owner-h" class="t-section-title">Owner</h2>
      <div class="xe-owner">
        {#if claimants > 1}
          <p class="t-body-2" data-testid="external-owner-claimants">Claimed by {claimants} services, so no claim counts until all but one are retracted</p>
        {:else if claim?.hidden}
          <p class="t-body-2" data-testid="external-owner-hidden">Claimed by a service you cannot see</p>
        {:else if claim}
          <p class="t-body-2 xe-wrap" data-testid="external-owner-claimed">{#if claimOwner}<OwnerLink owner={claimOwner} />{:else}No verified owner{/if}, claimed by <a href={fleetEntityUrl('service', claim.service)} title={claimer}><bdi>{claimer}</bdi></a> <bdi>{claim.version}</bdi> <ProvenanceMark label="About this claim" text={claimTip} /></p>
        {:else}
          <p class="t-body-2" data-testid="external-owner-unclaimed">Unclaimed <ProvenanceMark label="Who it is routed to" text={ROUTING} /></p>
        {/if}
        {#if claimable}
          <Button size="sm" class="xe-claim" aria-expanded={claimOpen} aria-controls="xe-claim-panel" onclick={() => { offeringFocus = ''; claimToggled = !claimOpen; }} data-testid="external-claim">Claim</Button>
        {/if}
      </div>
      {#if claimable && claimOpen}
        <!-- Keyed on the signing login's intent: a host that signs in itself (the WASM demo)
             comes back to this page without reloading it, and the panel plans again. -->
        <div id="xe-claim-panel">{#key declareQuery.signed}<DeclarePanel serviceKey={`external:${rec.key}`} open signed={declareQuery.signed ?? ''} claimedName={claim ? claimer : ''} {offeringFocus} />{/key}</div>
      {/if}
    </section>
  {/if}

  {#if provider}
    <details class="xe-inferred disclosure" id="sec-inferred-contract" data-toc="Inferred contract" data-testid="external-inferred-contract" data-field={df(X, 'external.provider')}>
      <summary>
        <span class="disclosure-caret" data-motion aria-hidden="true"></span>
        <h2 class="t-section-title">Inferred contract</h2>
        <span class="t-meta">Range checks: unverified</span>
      </summary>
      <div class="xe-inferred-panel">
        <p class="t-body-2 xe-wrap"><bdi>{provider.repository}</bdi>{#if shown}, version <bdi>{shown.version}</bdi>{/if} <IdentityBadge label="inferred" title={markTitle} describe /></p>
        {#if change}
          <p class="t-meta xe-wrap" data-testid="external-provider-change"><span class="xe-change-words">Changed <bdi>{change.from}</bdi> → <bdi>{change.to}</bdi>{change.at ? ` (${formatRelative(change.at)})` : ''}{change.checked ? '' : ', unchecked'}</span> <ProvenanceMark label="About this change" text={changeTip} /></p>
        {/if}
        {#if shown?.surface}
          <details class="disclosure">
            <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{byOperator ? "What this installation's operator saw" : 'What the record lists'}</summary>
            <p class="t-meta" data-testid="inferred-surface-meta">{surfaceMeta}</p>
            {#each SURFACE as [k, label] (k)}
              {#if shown.surface[k]?.length}
                <h3 class="t-label">{label} ({formatCount(shown.surface[k].length)})</h3>
                <ul class="xe-surface">
                  {#each caps[k].slice(shown.surface[k]) as v (v.value)}
                    <li><bdi>{v.value}</bdi> <span class="t-meta xe-sources">{seenWords(v)}</span></li>
                  {/each}
                </ul>
                <ShowAll cap={caps[k]} total={shown.surface[k].length} noun={label.toLowerCase()} testid={`inferred-surface-${k}-show-all`} />
              {/if}
            {/each}
          </details>
        {:else if shown}
          <p class="t-meta" data-testid="inferred-surface-hidden">{provider.surfaceHidden ? 'Surface hidden: your view is restricted' : 'This revision records no surface'}</p>
        {/if}
      </div>
    </details>
  {/if}

  <section class="xe-section" id="sec-provenance" data-toc="Provenance" aria-labelledby="xe-prov-h" data-field={df(X, 'external.catalog', 'external.joinedBy', 'catalog.copy', 'catalog.digest', 'catalog.origin', 'catalog.reason', 'catalog.repository', 'catalog.signature', 'catalog.signer')}>
    <h2 id="xe-prov-h" class="t-section-title">Provenance</h2>
    {#if catalog && rec.catalog}
      <p class="t-body-2 xe-catalog" data-testid="external-catalog">
        {ORIGIN[catalog.origin] ?? catalog.origin} <span class="xe-digest" title={`${catalog.digest}${catalog.repository ? ` from ${catalog.repository}` : ''}`}>sha256:{shortDigest(catalog.digest)}</span>, entry <bdi>{rec.catalog.entry}</bdi>:
        {catalog.copy === 'registry' ? (catalog.origin === 'default' ? 'embedded copy, matches the signed registry artifact' : 'read from the registry') : 'embedded copy'}, {signatureWords(catalog)}{#if catalog.signature !== 'verified' && catalog.reason}{' '}({catalog.reason}){/if}.
      </p>
    {:else if rec.class !== 'other-egress'}
      <p class="t-body-2" data-testid="external-name-only">{externalJoinWords(rec.joinedBy).sentence}</p>
    {/if}
  </section>

  <ExternalProvenance data={x} />
</div>

<style>
  /* The mark before it keeps its 40px target: the Claim button stays clear of it (WCAG 2.5.8). */
  :global(.xe-claim) { margin-inline-start: var(--sp-3); }
  .external-entity { display: flex; flex-direction: column; gap: var(--sp-4); }
  .xe-section { display: flex; flex-direction: column; gap: var(--sp-2); }
  .xe-section h2, .xe-caption, .xe-catalog, .xe-note, .xe-facts { margin: 0; }
  .xe-catalog, .xe-wrap, .xe-surface li { overflow-wrap: anywhere; }
  .xe-owner { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); flex-wrap: wrap; min-inline-size: 0; }
  .xe-owner p { margin: 0; min-inline-size: 0; }
  @media (pointer: coarse) { .xe-owner :global(.xe-claim) { min-block-size: 44px; min-inline-size: 44px; } }
  .xe-inferred { border: 1px solid var(--c-border); border-radius: var(--radius-md); padding: var(--sp-4); background: var(--c-surface); }
  .xe-inferred > summary h2 { margin: 0; color: var(--c-text); }
  .xe-inferred-panel { display: flex; flex-direction: column; gap: var(--sp-2); margin-top: var(--sp-3); }
  .xe-inferred-panel p, .xe-inferred-panel h3 { margin: 0; }
  .xe-surface { margin: 0 0 var(--sp-2); padding-left: var(--sp-4); }
  .xe-res-group { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .xe-res-group h3 { margin: 0; }
  /* Cards fill the row: as many 18rem columns as fit, one on a narrow screen (SPEC 24). */
  .xe-res-list { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-2); }
  .xe-res { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .xe-res p { margin: 0; }
  .xe-res-name { display: flex; align-items: baseline; gap: var(--sp-1); font-weight: var(--weight-semibold); min-inline-size: 0; }
  .xe-res-name bdi { min-inline-size: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .xe-res-actions { display: flex; flex-wrap: wrap; gap: var(--sp-1); margin-block-start: var(--sp-1); }
  .xe-res-actions :global(.btn) { overflow-wrap: anywhere; max-inline-size: 100%; }
  @media (pointer: coarse) { .xe-res-actions :global(.btn) { min-block-size: 44px; } }
  .xe-digest { font-family: var(--font-mono); }
</style>
