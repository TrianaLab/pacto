<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { fleetServicesUrl, fleetEntityUrl, hashForHref } from '../lib/router.ts';
  import { countOf, formatCount } from '../lib/format.ts';

  // Data sources' repository figure (508-S9): "Which repositories feed Pacto from CI?".
  // One request for the first ten adoption gaps, whose aggregate counts every gap and
  // the declared services no source names a repository for. The names shown plus
  // "N more" add up to the gap count, and "N more" opens the lens's gap segment.
  let { refreshTick = 0 } = $props();

  const SHOWN = 10;
  const loader = createProductLoader(() => api.fleetEntities({ kinds: ['repository'], noCi: true, limit: SHOWN }));
  $effect(() => { loader.sync(`repo-gaps@@${refreshTick}`, 'repo-gaps'); });
  onDestroy(() => loader.destroy());

  const tally = $derived(loader.data?.aggregate?.repositories);
  const gaps = $derived((loader.data?.entities ?? []).filter((r) => r.kind === 'repository'));
  const more = $derived(Math.max(0, (tally?.gaps ?? 0) - gaps.length));
  const href = (r) => (r.href ? hashForHref(r.href) : fleetEntityUrl('repository', r.key));
</script>

<!-- A host that serves no repository tally (an older engine) shows nothing here. -->
{#if tally}
  <section class="rcf" aria-labelledby="rcf-q" data-testid="repository-ci-figure">
    <h2 id="rcf-q" class="t-subsection-title">Which repositories feed Pacto from CI?</h2>
    {#if tally.gaps}
      <p class="t-body-2"><strong>{countOf(tally.gaps, 'repository', 'repositories')}</strong> named as the source of a declared service {tally.gaps === 1 ? 'has' : 'have'} no verified CI publish. Each one connects with <code>pacto ci init</code>.</p>
      <ul class="rcf-list">
        {#each gaps as r (r.key)}
          <li><span class="rcf-warn" aria-hidden="true">▲</span> <a href={href(r)} title={r.label || r.key}><bdi>{r.label || r.key}</bdi></a></li>
        {/each}
      </ul>
      {#if more}<p class="t-meta"><a href={fleetServicesUrl({ tab: 'repos', rf: 'gap' })} data-testid="repository-ci-more">{formatCount(more)} more</a></p>{/if}
    {:else}
      <p class="t-body-2">No repository named as the source of a declared service is known to lack CI.</p>
    {/if}
    {#if tally.servicesWithoutRepository}
      <p class="t-meta" data-testid="repository-ci-unknown">{countOf(tally.servicesWithoutRepository, 'service')} with no known repository, so whether {tally.servicesWithoutRepository === 1 ? 'it has' : 'they have'} CI is unknown.</p>
    {/if}
    <p class="t-meta"><a href={fleetServicesUrl({ tab: 'repos' })}>Every repository and its CI</a></p>
  </section>
{/if}

<style>
  .rcf { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .rcf h2, .rcf p { margin: 0; }
  .rcf-list { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); }
  .rcf-list li { display: inline-flex; align-items: center; gap: var(--sp-2); min-height: 44px; min-width: 0; max-width: 100%; overflow-wrap: anywhere; }
  .rcf-list a, .rcf a { text-decoration: underline; }
  .rcf-warn { color: var(--c-warn); }
</style>
