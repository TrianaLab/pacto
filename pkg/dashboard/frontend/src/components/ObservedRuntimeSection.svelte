<script>
  // Observed runtime (#600 P17, G6): what Pacto read from the workload of a service,
  // where and when. Every value is observed, never declared: one mark per value says
  // where it was read (WorkloadFacts), and what Pacto read but left out is named, so a
  // dropped field reads as unknown, never as "none".
  import Fold from './Fold.svelte';
  import { plainIds } from '../lib/format.ts';
  import WorkloadFacts from './WorkloadFacts.svelte';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import { df } from '../lib/serviceCore.ts';

  /** @type {{ workload: any, open?: boolean }} */
  let { workload, open = false } = $props();
  const w = $derived(workload ?? {});
  const at = $derived(formatDateTime(w.observedAt));
  const where = $derived([w.cluster && `cluster ${w.cluster}`, w.namespace && `namespace ${w.namespace}`, w.kind && w.name && `${w.kind} ${w.name}`].filter(Boolean).join(', '));
  const meta = $derived([w.kind, at && `observed ${at}`].filter(Boolean).join(' · '));
  const FIELDS = df('ProductServiceDetail', 'workload.cluster', 'workload.declarationUnverified', 'workload.dropped', 'workload.group', 'workload.image', 'workload.kind',
    'workload.name', 'workload.namespace', 'workload.observedAt', 'workload.ports', 'workload.probes', 'workload.repositories', 'workload.repositoryUnknown', 'workload.source');
</script>

<Fold title="Observed runtime" id="sec-observed-runtime" {meta} {open} testid="observed-runtime">
  <div class="or" data-field={FIELDS}>
    <p class="t-body-2 or-p" data-testid="observed-runtime-where"><bdi title={where}>{plainIds(where) || 'Workload'}</bdi>, read by <bdi>{w.source || 'an unknown source'}</bdi>{at ? `, as of ${at}` : ''}.</p>
    <WorkloadFacts workload={w} />
    {#if (w.dropped ?? []).length}<p class="t-meta or-p" data-testid="observed-runtime-dropped">Read but not shown: <bdi>{w.dropped.join(', ')}</bdi></p>{/if}
  </div>
</Fold>

<style>
  .or { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .or-p { margin: 0; overflow-wrap: anywhere; }
</style>
