<script>
  import { formatDateTime } from '../../lib/dateFormat.ts';
  import AgentPrompt from '../../components/AgentPrompt.svelte';
  import { plainIds } from '../../lib/format.ts';
  import EntityRefList from '../../components/EntityRefList.svelte';
  import PreviewSection from '../../components/PreviewSection.svelte';
  import Fold from '../../components/Fold.svelte';
  import LimitationsSection from '../../components/LimitationsSection.svelte';
  import ObservedRuntimeSection from '../../components/ObservedRuntimeSection.svelte';
  import FocusFigure from '../../components/figure/FocusFigure.svelte';
  import { inferredEvidence } from '../../lib/serviceFolds.ts';
  import { previewFields, df } from '../../lib/serviceCore.ts';
  import DeclarePanel from '../../components/DeclarePanel.svelte';
  import InferredFact from '../../components/InferredFact.svelte';
  import { nextActionWords, businessDomainLabel, UNKNOWN_DOMAIN } from '../../lib/entityLabels.ts';

  // An inferred service: a workload no contract describes. Pacto read its image, ports
  // and probes, so the page shows those first, each with one mark saying where it was
  // read, then the declared services it was seen calling, then (collapsed) every path.
  // It has no contract, so none of the contract sections of a service page appear.
  // canDeclare: the host plans declarations for this caller (capabilities.declare);
  // declareQuery: declare=1 opens the Declare panel, signed is the intent a signing
  // login came back with.
  let { detail, canDeclare = false, declareQuery = {} } = $props();
  // The panel asks for its plan only once the fold is open.
  let toggled = $state(null);
  const declareOpen = $derived(toggled ?? !!declareQuery.open);
  const d = $derived(detail.service ?? {});
  const w = $derived(d.workload ?? {});
  const src = $derived(w.source || 'an unknown source');
  const asOf = $derived(formatDateTime(w.observedAt || detail.meta?.asOf));
  const calls = $derived(d.calls ?? { total: 0, count: 0, items: [] });
  const ports = $derived(w.ports ?? []);
  const probes = $derived(w.probes ?? []);
  // The owner and business domain a source outside every contract reports (a catalog).
  const inferredOwner = $derived(d.ownership?.inferred);
  const inferredDomain = $derived(d.inferredBusinessDomain);
  const hiddenCalls = $derived(d.hiddenDependencies || 0);
  const callsEmpty = $derived(hiddenCalls ? `${hiddenCalls} ${hiddenCalls === 1 ? 'call' : 'calls'} to services you cannot see`
    : d.callsObserved ? `No calls to declared services seen as of ${formatDateTime(detail.meta?.asOf)}` : 'Calls unknown: Pacto reads no traffic source here');
  // The group and repositories (509-S3) only feed the paths fold here; WorkloadFacts
  // draws them.
  const group = $derived(w.group);
  const repos = $derived(w.repositories ?? []);
  // "What did Pacto see, and what would a contract say?" (#600 P17), drawn only from
  // this service's own detail, so its evidence never belongs to another service.
  const ev = $derived(inferredEvidence(d));
  const KEY = [
    { label: 'Observed by a source', line: 'obs' },
    { label: 'Reported by a catalog, or unknown', line: 'proj' },
    { glyph: '?', label: 'Unknown: nothing reported it', tone: 'neutral' },
  ];
  // Every value Pacto read, with its path, for the fold.
  const paths = $derived([
    ...(group && group.rule !== 'workload' ? [{ what: 'Group', from: group.from }] : []),
    ...repos.map((r) => ({ what: 'Repository', from: r.from })),
    ...(w.image ? [{ what: 'Image', from: w.image.from }] : []),
    ...ports.map((p) => ({ what: `Port ${p.port}`, from: p.from })),
    ...probes.map((p) => ({ what: `${p.kind} probe`, from: p.from })),
  ]);
</script>

<div class="inferred-entity" data-testid="inferred-workload">
  <p class="ie-ident t-body-2" data-testid="inferred-identity">
    {#if w.cluster}Cluster <bdi title={w.cluster}>{plainIds(w.cluster)}</bdi>, {/if}namespace <bdi>{w.namespace}</bdi>, {w.kind}. Inferred from <bdi>{src}</bdi>{#if asOf}, as of {asOf}{/if}. {#if w.declarationUnverified}Pacto could not read the Pacto targets in <bdi>{w.namespace}</bdi>, so a contract may describe this workload.{:else}No contract describes this workload.{/if}
  </p>

  {#if inferredOwner || inferredDomain}
    <p class="ie-p ie-facts t-body-2" data-testid="inferred-catalog">
      {#if inferredOwner}<span>Owner unknown<InferredFact fact={inferredOwner} what="owner" /></span>{/if}
      {#if inferredDomain}<span>{businessDomainLabel(UNKNOWN_DOMAIN)}<InferredFact fact={inferredDomain} what="domain" /></span>{/if}
    </p>
  {/if}

  <!-- The question first (#600 P37c), the Declare fold under it. -->
  <div data-landmark="pacto-see-would" data-testid="inferred-evidence">
    <FocusFigure id="svc-evidence" question="What did Pacto see, and what would a contract say?" summary={ev.summary} key={KEY}
      center={{ label: detail.entity?.label || detail.entity?.key || '', sub: 'no contract', tone: 'unknown', kind: 'service' }} left={ev.left} right={ev.right} />
  </div>

  {#if canDeclare && d.nextAction?.verb === 'declare'}
    <Fold title="Declare this service" testid="declare-panel" open={!!declareQuery.open} ontoggle={(e) => (toggled = e.currentTarget.open)}>
      <DeclarePanel serviceKey={detail.entity?.key ?? ''} open={declareOpen} signed={declareQuery.signed ?? ''} />
    </Fold>
  {:else if d.nextAction?.verb === 'declare'}
    <!-- This host plans no declaration for this caller: the next step is the command a person runs. -->
    <p class="ie-p ie-next t-body-2" data-testid="inferred-next-action">{nextActionWords(d.nextAction)}</p>
    <AgentPrompt goal="Declare this service" cli={d.nextAction.cli ?? ''} tool={d.nextAction.tool ?? ''} />
  {/if}


  <ObservedRuntimeSection workload={w} open />

  <div data-testid="inferred-calls" data-field="{previewFields('ProductServiceDetail', 'calls')} {df('ProductServiceDetail', 'callsObserved', 'hiddenDependencies')}">
    <PreviewSection title="Calls" total={calls.total ?? 0} count={calls.count ?? 0} truncated={calls.truncated}
      empty={callsEmpty}
      help="The declared services this workload was seen calling. It has no contract, so each call is an uncontracted caller of that service.">
      <EntityRefList items={calls.items ?? []} showStatus={false} />
      {#if hiddenCalls}<p class="t-meta ie-p">And {callsEmpty}.</p>{/if}
    </PreviewSection>
  </div>

  <Fold title="Where Pacto read each value" meta={src} testid="inferred-paths">
    <p class="t-body-2 ie-p">Source <bdi>{src}</bdi>{#if asOf}, as of {asOf}{/if}.</p>
    {#if paths.length}
      <ul class="ie-paths">
        {#each paths as p (p.what + p.from)}<li><span class="ie-what">{p.what}</span> <bdi class="ie-value ie-path">{p.from}</bdi></li>{/each}
      </ul>
    {/if}
  </Fold>

  <LimitationsSection page={d.limitations} />
</div>

<style>
  .inferred-entity { display: flex; flex-direction: column; gap: var(--sp-4); }
  .ie-ident, .ie-p { margin: 0; }
  .ie-ident { color: var(--c-text-2); overflow-wrap: anywhere; }
  .ie-next { overflow-wrap: anywhere; }
  .ie-facts { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-4); color: var(--c-text-2); }
  .ie-facts > span { display: inline-flex; align-items: center; min-inline-size: 0; max-inline-size: 100%; }
  /* Digest references and object paths carry no break point. */
  .ie-value { font-family: var(--font-mono); font-size: 0.95em; overflow-wrap: anywhere; min-width: 0; }
  .ie-paths { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: var(--sp-1); }
  .ie-what { color: var(--c-text-3); }
</style>
