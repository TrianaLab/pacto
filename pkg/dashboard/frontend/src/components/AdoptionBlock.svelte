<script>
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryChangeUrl } from '../lib/router.ts';
  import { STEPS, stepLabel, verdictOf, inBlock, objectLabel, updatesBetween } from '../lib/adoption.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import { andList, timeLabel } from '../lib/delivery.ts';
  import RefusalNotice from './RefusalNotice.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import SearchField from '../lib/primitives/SearchField.svelte';

  // The Delivery view's Adoption block (511-S9): one figure per application that
  // declares delivery from its signed OCI bundle, or whose switch back is under
  // way. Each figure is the three-step strip with the current step filled, the gate
  // verdict, the open switch as a card that opens the change, the approval it
  // waits for and the revert line. Collapsed by default; the table hides behind
  // its toggle. A page of 50 at a time; Show more reads the next. While the block
  // is open a fresh answer never moves what the reader is looking at: it queues
  // behind the "n updates · Apply" bar until the reader applies it.
  let { refreshTick = 0 } = $props();

  const PAGE = 50;
  const loader = createProductLoader(() => api.deliveryAdoptions({ limit: PAGE }));
  $effect(() => { loader.sync(String(refreshTick)); });
  onDestroy(() => loader.destroy());

  let more = $state([]);
  let next = $state(0);
  let loadingMore = $state(false);
  let table = $state(false);
  let q = $state('');
  let open = $state(false);
  let data = $state(null);
  const pending = $derived(loader.data && data && loader.data !== data ? updatesBetween(data.adoptions ?? [], loader.data.adoptions ?? []) : 0);
  function apply() { data = loader.data; more = []; next = data?.nextOffset ?? 0; }
  // A closed block, the first answer or an answer with nothing new applies at once.
  $effect(() => { if (loader.data && loader.data !== untrack(() => data) && (!open || !untrack(() => data) || !pending)) untrack(apply); });

  const rows = $derived([...(data?.adoptions ?? []), ...more].filter(inBlock));
  const shown = $derived(q ? rows.filter((r) => objectLabel(r).toLowerCase().includes(q.toLowerCase())) : rows);
  const partial = $derived(data?.completeness === 'partial');

  async function loadMore() {
    loadingMore = true;
    try {
      const p = await api.deliveryAdoptions({ limit: PAGE, offset: next });
      more = [...more, ...(p.adoptions ?? [])];
      next = p.nextOffset ?? 0;
    } finally {
      loadingMore = false;
    }
  }
</script>

{#if rows.length || partial}
  <details class="disclosure ab" data-testid="adoption-block" bind:open>
    <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><h2 class="ab-title">Adoption</h2>
      <span class="t-meta">{countOf(rows.length, 'application')} on OCIOps or reverting{partial ? ', partial' : ''}</span></summary>
    {#if partial}
      <p class="t-body-2 ab-partial" data-testid="adoption-unlisted">Partial: you may not list {andList(data.unlisted ?? [], 5)}, so their applications are left out.</p>
    {/if}
    <div class="ab-tools">
      <Button size="sm" aria-expanded={table} onclick={() => (table = !table)} data-testid="adoption-table-toggle">Search / table view</Button>
      <span class="t-meta">as of {timeLabel(data?.asOf)}</span>
      <span aria-live="polite">{#if pending}<Button size="sm" variant="primary" onclick={apply} data-testid="adoption-updates">{countOf(pending, 'update')} · Apply</Button>{/if}</span>
    </div>
    {#if table}
      <label class="ab-search">Search <SearchField bind:value={q} placeholder="" testid="adoption-search" /></label>
      <div class="ab-scroll">
        <table class="ab-table" data-testid="adoption-table">
          <caption class="visually-hidden">Applications on OCIOps or reverting</caption>
          <thead><tr><th scope="col">Application</th><th scope="col">Step</th><th scope="col">Gate</th><th scope="col">Change</th><th scope="col">Revert</th></tr></thead>
          <tbody>
            {#each shown as r (objectLabel(r))}
              <tr><td><bdi>{objectLabel(r)}</bdi></td><td>{stepLabel(r.step)}</td><td>{verdictOf(r.gate).word}</td>
                <td>{#if r.operation}<a href={deliveryChangeUrl(r.object.namespace, r.operation)}><bdi>{r.operation}</bdi></a>{:else}none{/if}</td><td>{r.revert}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <ul class="ab-list">
        {#each rows as r (objectLabel(r))}
          {@const v = verdictOf(r.gate)}
          <li class="ab-fig" data-testid="adoption-figure">
            <p class="ab-name"><bdi title={objectLabel(r)}>{objectLabel(r)}</bdi></p>
            <ol class="ab-strip" aria-label={`Adoption step of ${r.object.name}`}>
              {#each STEPS as s (s.step)}
                <li class="ab-node" class:ab-current={s.step === r.step} aria-current={s.step === r.step ? 'step' : undefined}>{s.label}</li>
              {/each}
            </ol>
            <p class="t-body-2" data-testid="adoption-gate"><span class={`ab-glyph ab-${v.tone}`} aria-hidden="true">{v.glyph}</span> gate {v.word}{#if !r.gate}: the operator judges it in the signed adoptions statement{/if}</p>
            {#if r.operation}
              <a class="ab-op" href={deliveryChangeUrl(r.object.namespace, r.operation)} data-testid="adoption-operation">
                <span class="ab-op-title">Source switch <bdi>{r.operation}</bdi></span>
                <span class="t-meta">{r.approval || 'approved, applying'}</span>
              </a>
            {/if}
            {#if r.refusal}<RefusalNotice error={r.refusal} />{/if}
            <p class="t-meta ab-revert" data-testid="adoption-revert">Revert: {r.revert}</p>
          </li>
        {/each}
      </ul>
    {/if}
    {#if next}
      <Button size="sm" disabled={loadingMore} onclick={loadMore} data-testid="adoption-more">Show more of {formatCount(data?.total ?? 0)}</Button>
    {/if}
  </details>
{/if}

<style>
  .ab { margin-top: var(--sp-4); }
  .ab-title { display: inline; font-size: var(--text-md); margin: 0 var(--sp-2) 0 0; }
  .ab-tools { display: flex; flex-wrap: wrap; gap: var(--sp-3); align-items: center; margin: var(--sp-2) 0; }
  .ab-partial { margin: var(--sp-2) 0; overflow-wrap: anywhere; }
  .ab-list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-3); grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr)); }
  .ab-fig { border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); padding: var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .ab-fig p { margin: 0; }
  .ab-name { font-weight: var(--weight-semibold); overflow-wrap: anywhere; }
  .ab-strip { list-style: none; margin: 0; padding: 0; display: flex; gap: var(--sp-1); flex-wrap: wrap; }
  .ab-node { border: 1px solid var(--c-border); border-radius: var(--radius-pill); padding: 0 var(--sp-2); font-size: var(--text-sm); color: var(--c-text-2); }
  .ab-node + .ab-node::before { content: '→ '; color: var(--c-text-3); }
  .ab-current { background: var(--c-accent); border-color: var(--c-accent); color: var(--c-on-accent, #fff); }
  .ab-node.ab-current::before { color: inherit; }
  .ab-glyph { font-weight: var(--weight-bold); }
  .ab-ok { color: var(--c-ok); } .ab-err { color: var(--c-err); } .ab-warn { color: var(--c-warn); } .ab-muted { color: var(--c-text-3); }
  .ab-op { display: flex; flex-direction: column; border: 1px solid var(--c-border); border-radius: var(--radius-sm); padding: var(--sp-2); text-decoration: none; min-width: 0; }
  .ab-op-title { overflow-wrap: anywhere; }
  .ab-revert { overflow-wrap: anywhere; }
  .ab-scroll { overflow-x: auto; }
  .ab-table { border-collapse: collapse; width: 100%; font-size: var(--text-sm); }
  .ab-table th, .ab-table td { border-bottom: 1px solid var(--c-border); padding: var(--sp-1) var(--sp-2); text-align: left; overflow-wrap: anywhere; }
  .ab-search { display: inline-flex; gap: var(--sp-2); align-items: center; margin-bottom: var(--sp-2); }
</style>
