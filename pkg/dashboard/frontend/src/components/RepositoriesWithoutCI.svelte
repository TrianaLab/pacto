<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { fleetServicesUrl, fleetEntityUrl, hashForHref } from '../lib/router.ts';
  import { formatCount } from '../lib/format.ts';

  // An owner's repositories without CI (508-S9): the adoption gaps of the repositories
  // that name one of the owner's services, from the same gap predicate the Services
  // lens and Data sources count. Seven by name, then "N more" opens the lens on
  // exactly those. The calm line says only what is known: none is known to lack CI.
  let { ownerKey } = $props();

  const SHOWN = 7;
  const loader = createProductLoader(() => api.fleetEntities({ kinds: ['repository'], ownerKey, noCi: true, limit: SHOWN }));
  $effect(() => { loader.sync(`owner-gaps@@${ownerKey}`, ownerKey); });
  onDestroy(() => loader.destroy());

  const list = $derived(loader.data);
  const rows = $derived((list?.entities ?? []).filter((r) => r.kind === 'repository'));
  const more = $derived(Math.max(0, (list?.total ?? 0) - rows.length));
  const href = (r) => (r.href ? hashForHref(r.href) : fleetEntityUrl('repository', r.key));
</script>

{#if list?.aggregate?.repositories}
  <section class="rw" id="sec-repositories-without-ci" data-toc="Repositories without CI" aria-labelledby="rw-h" data-testid="repositories-without-ci">
    <h2 id="rw-h" class="t-section-title">Repositories without CI <span class="t-meta" data-nofilter>{formatCount(list.total ?? 0)}</span></h2>
    {#if rows.length}
      <ul class="rw-list">
        {#each rows as r (r.key)}
          <li><span class="rw-warn" aria-hidden="true">▲</span><a href={href(r)} title={r.label || r.key}><bdi>{r.label || r.key}</bdi></a><span class="t-meta">has a pacto.yaml but no CI run: run <code>pacto ci init</code> in it</span></li>
        {/each}
      </ul>
      {#if more}<p class="t-meta"><a href={fleetServicesUrl({ tab: 'repos', rf: 'gap', ownerKey })} data-testid="repositories-without-ci-more">{formatCount(more)} more</a></p>{/if}
    {:else}
      <p class="t-body-2" data-testid="repositories-without-ci-calm">No repository of these services is known to lack CI.</p>
    {/if}
  </section>
{/if}

<style>
  .rw { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .rw h2, .rw p { margin: 0; }
  .rw-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  .rw-list li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); min-height: 44px; min-width: 0; overflow-wrap: anywhere; }
  .rw a { text-decoration: underline; min-width: 0; }
  .rw-warn { color: var(--c-warn); }
</style>
