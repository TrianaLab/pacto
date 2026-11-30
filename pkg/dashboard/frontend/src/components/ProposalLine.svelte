<script>
  // The change an agent or a person proposed and nothing published since (#640,
  // Decision 9): read from the Audit log, so it holds on any deployment whose writers
  // annotate their records. "1 proposed change: 5.0.0." links the contract's operations
  // read against the proposal (the newest, when there are more); the actor line says who proposed it; "Open the proposal"
  // opens Change analysis from the current revision.
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { pendingProposals, refOf, versionOf } from '../lib/audit.ts';
  import { countOf } from '../lib/format.ts';
  import { contractUrl, fleetChangesUrl } from '../lib/router.ts';
  import ActorLine from './ActorLine.svelte';

  /** @type {{ object: string, serviceKey: string, currentKey?: string, refreshTick?: number }} */
  let { object, serviceKey, currentKey = '', refreshTick = 0 } = $props();
  const loader = createProductLoader(async () => api.audit({ object: [object], action: ['proposed', 'published', 'refused'], limit: 10 }));
  $effect(() => { if (object) loader.sync(`${object}|${refreshTick}`); });
  onDestroy(() => loader.destroy());
  const pending = $derived(pendingProposals(loader.data?.events ?? []));
  const p = $derived(pending[0] ?? null);
</script>

{#if p}
  <p class="proposal-line t-body-2" role="status" data-testid="proposal-line">
    <strong>{countOf(pending.length, 'proposed change')}{pending.length > 1 ? ', the newest' : ''}:</strong>
    {#if currentKey}<a href={contractUrl(currentKey, { against: refOf(p), section: 'interfaces' })}>{versionOf(p)}</a>{:else}{versionOf(p)}{/if}.
    <ActorLine event={p} />
    <a href={fleetChangesUrl(serviceKey, { old: currentKey, new: `${serviceKey}@${p.digest}` })} data-testid="proposal-open">Open the proposal</a>
  </p>
{/if}

<style>
  .proposal-line { margin: 0; padding: var(--sp-2) var(--sp-3); border-inline-start: 3px solid var(--c-info); background: var(--c-surface-inset); overflow-wrap: anywhere; }
</style>
