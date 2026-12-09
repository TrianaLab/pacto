<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryEnvironmentsUrl } from '../lib/router.ts';
  import { adoptionLine, rowsOfService, objectLabel, verdictOf } from '../lib/adoption.ts';
  import ProvenanceMark from './ProvenanceMark.svelte';

  // The service page's Adoption line (511-S9), in its delivery row whatever the
  // delivery state, so the gate step and its verdict are reachable with delivery
  // off. It links to the Delivery view's Adoption block only when delivery is on.
  // Nothing on a host that reads no cluster.
  let { service = '', deliveryState = 'unknown', refreshTick = 0 } = $props();

  const loader = createProductLoader(() => api.deliveryAdoptions({ limit: 200 }));
  $effect(() => { loader.sync(String(refreshTick)); });
  onDestroy(() => loader.destroy());

  const data = $derived(loader.data);
  const rows = $derived(rowsOfService(data?.adoptions ?? [], service).slice(0, 3));
  const line = $derived(rows.length ? '' : data?.completeness === 'complete' ? 'Adoption: observe · nothing declared'
    : data?.completeness === 'partial' ? 'Adoption: unknown · you may not list every application' : '');
  const on = $derived(deliveryState === 'enabled');
  const tip = (r) => `Declared by ${r.declaredBy || 'annotation'} on ${objectLabel(r)}. The gate verdict is ${verdictOf(r.gate).word}: the operator judges it and signs it in the adoptions statement.`;
</script>

{#each rows as r (objectLabel(r))}
  <p class="al t-body-2" data-testid="adoption-line">
    {#if on}<a href={deliveryEnvironmentsUrl()}>{adoptionLine(r)}</a>{:else}<span>{adoptionLine(r)}</span>{/if}
    <ProvenanceMark label={`Where the adoption of ${r.object.name} is declared`} text={tip(r)} />
  </p>
{:else}
  {#if line}<p class="al t-body-2" data-testid="adoption-line">{line}</p>{/if}
{/each}

<style>
  .al { margin: 0 0 var(--sp-2); display: flex; flex-wrap: wrap; gap: var(--sp-1); align-items: center; overflow-wrap: anywhere; }
</style>
