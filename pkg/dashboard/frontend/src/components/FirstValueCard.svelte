<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { fleetAttentionUrl, fleetServicesUrl } from '../lib/router.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { verdictOf, objectLabel } from '../lib/adoption.ts';
  import EntityLink from './EntityLink.svelte';
  import ProvenanceMark from './ProvenanceMark.svelte';

  // The Overview's First value card (511-S9), on a read-only observe install or a
  // fleet with no contract yet: the fleet Pacto inferred, the three first risks
  // with their real items (or unknown with why, never zero), then what to do next:
  // the declared gates with their verdicts, then the attention list. Inferred items
  // are muted and can be hidden; their provenance sits in one mark's tip.
  let { summary, risks } = $props();

  const gates = createProductLoader(() => api.deliveryAdoptions({ limit: 20 }));
  $effect(() => { gates.sync('first-value'); });
  onDestroy(() => gates.destroy());
  const declared = $derived((gates.data?.adoptions ?? []).filter((r) => r.step === 'gate').slice(0, 5));

  let hideInferred = $state(false);
  const LINES = [
    { key: 'undeclaredCalls', noun: 'undeclared call', tail: '' },
    { key: 'outOfRange', noun: 'incompatible version', tail: ' running' },
    { key: 'unowned', noun: 'service', tail: ' with no owner' },
  ];
  // An item is a ref plus the code it comes from; these codes name an inferred entity.
  const inferred = (r) => r.code === 'UNOWNED_INFERRED' || r.code === 'UNCONTRACTED_CALLER';
  const items = (l) => (l?.items ?? []).filter((r) => !hideInferred || !inferred(r));
</script>

<section class="fv" data-testid="first-value" aria-labelledby="fv-title">
  <h2 id="fv-title" class="t-section-title">First value</h2>
  <p class="t-body-2" data-testid="first-value-fleet"><a href={fleetServicesUrl({ declaration: 'inferred' })}>{countOf(summary.services + summary.inferredServices, 'service')}</a>, {formatCount(summary.inferredServices)} inferred, {formatCount(summary.ownership?.consistent ?? 0)} with an owner
    <ProvenanceMark label="Where the fleet comes from" text="Inferred from the workloads Pacto observes; no contract was written. An inferred owner comes from a team label or a catalog." /></p>
  <label class="fv-filter t-meta"><input type="checkbox" bind:checked={hideInferred} data-testid="first-value-hide-inferred" /> Hide inferred items</label>
  <ul class="fv-risks">
    {#each LINES as l (l.key)}
      {@const line = risks?.[l.key]}
      <li data-testid="first-value-risk">
        {#if line?.unknown}<span>{l.noun}s{l.tail} unknown ({line.unknown})</span>
        {:else}<span>{countOf(line?.count ?? 0, l.noun)}{l.tail}</span>{/if}
        {#if items(line).length}
          <ul class="fv-items">
            {#each items(line) as ref (ref.kind + '::' + ref.key)}
              <li class:fv-inferred={inferred(ref)}><EntityLink {ref} showStatus={false} showKind={false} /></li>
            {/each}
          </ul>
        {/if}
      </li>
    {/each}
  </ul>
  <div class="fv-next" data-testid="first-value-next">
    <h3 class="t-subsection-title">Next</h3>
    {#if declared.length}
      <ul class="fv-gates">
        {#each declared as r (objectLabel(r))}
          {@const v = verdictOf(r.gate)}
          <li><bdi title={objectLabel(r)}>{objectLabel(r)}</bdi>: gate {v.word}</li>
        {/each}
      </ul>
    {/if}
    <p class="t-body-2"><a href={fleetAttentionUrl()}>Open what needs attention</a>, or ask an agent to call <code>pacto_fleet_attention</code>.</p>
  </div>
</section>

<style>
  .fv { border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); padding: var(--sp-3); margin: var(--sp-3) 0; display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .fv p { margin: 0; overflow-wrap: anywhere; }
  .fv-filter { display: inline-flex; gap: var(--sp-1); align-items: center; }
  .fv-risks, .fv-items, .fv-gates { margin: 0; padding-left: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .fv-risks > li { overflow-wrap: anywhere; }
  .fv-inferred :global(a) { color: var(--c-text-2); }
  .fv-gates li { overflow-wrap: anywhere; }
</style>
