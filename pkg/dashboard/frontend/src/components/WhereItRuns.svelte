<script>
  // "Where it runs" on a service page (#600 P16, G3): three labelled rows (By Stage, By
  // state and By cluster), then the targets aggregated by environment and cluster,
  // worst first, twelve rows and the rest in the paged target list. The per-environment
  // rows (declaration, lifetime, expiry, owner, values file, provisioning) follow from
  // ServiceEnvironments. Counts are over the targets the page read: when that list is
  // capped, the rows say how many of how many and link the complete list.
  import { whereRuns, runRowWords } from '../lib/serviceCore.ts';
  import { STATE_GLYPH } from '../lib/status.ts';
  import { envStateWord } from '../lib/envFigure.ts';
  import { deliveryHistoryUrl } from '../lib/router.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import EnvMark from './figure/EnvMark.svelte';

  /** @type {{ service: string, deployments?: any, stageRows?: any[], stagesState?: string, children?: import('svelte').Snippet }} */
  let { service, deployments = undefined, stageRows = [], stagesState = '', children } = $props();

  const w = $derived(whereRuns(service, deployments));
  const glyph = (t) => STATE_GLYPH[t] ?? STATE_GLYPH.unknown;
  // The clusters the targets of one environment run on, for the Stage wording.
  const clustersIn = (env) => [...new Set(w.rows.filter((r) => r.environment === env && r.cluster).map((r) => r.cluster))];
</script>

<section class="wr" id="sec-where-it-runs" data-toc="Where it runs" aria-labelledby="wr-h" data-testid="service-targets">
  <h2 id="wr-h" class="t-section-title">Where it runs</h2>
  {#if w.truncated}<p class="t-meta" data-testid="where-partial">Counted over {formatCount(w.shown)} of {countOf(w.total, 'target')}. <a href={w.allHref}>All targets</a></p>{/if}
  <dl class="wr-facets">
    <div class="wr-facet" data-testid="where-by-stage">
      <dt class="t-label">By Stage</dt>
      <dd>
        {#if stagesState === 'served' && stageRows.length}
          <ul class="wr-chips">
            {#each stageRows as r (`${r.namespace}/${r.stage}`)}
              {@const cl = clustersIn(r.environment)}
              <li><EnvMark state={r.state} decorative /><a href={deliveryHistoryUrl({ namespace: r.namespace, stage: r.stage })} title={envStateWord(r.state)}>Stage {r.stage}{cl.length ? ` on cluster ${cl.join(', ')}` : ''}</a> <span class="t-meta">{envStateWord(r.state)}</span></li>
            {/each}
          </ul>
        {:else if stagesState === 'served' || stagesState === 'none'}
          <span class="t-meta">No Stage you can see promotes it</span>
        {:else if stagesState === 'error'}
          <span class="t-meta">Stages unknown: they could not be read</span>
        {:else}
          <span class="t-meta">Reading Stages…</span>
        {/if}
      </dd>
    </div>
    <div class="wr-facet" data-testid="where-by-state">
      <dt class="t-label">By state</dt>
      <dd>
        {#if w.byState.length}
          <ul class="wr-chips">{#each w.byState as s (s.label)}<li class="t-{s.tone}"><a href={s.href}><span aria-hidden="true">{glyph(s.tone)}</span> {s.label} {formatCount(s.count)}</a></li>{/each}</ul>
        {:else}<span class="t-meta">No running target observed</span>{/if}
      </dd>
    </div>
    <div class="wr-facet" data-testid="where-by-cluster">
      <dt class="t-label">By cluster</dt>
      <dd>
        {#if w.byCluster.length}
          <ul class="wr-chips">{#each w.byCluster as c (c.label)}<li class="t-{c.tone}"><a href={c.href}><span aria-hidden="true">{glyph(c.tone)}</span> <bdi>{c.label}</bdi> {formatCount(c.count)}</a></li>{/each}</ul>
        {:else}<span class="t-meta">No cluster reports it</span>{/if}
      </dd>
    </div>
  </dl>
  {#if w.rows.length}
    <ul class="wr-rows" data-testid="where-rows">
      {#each w.rows as r (`${r.environment}|${r.cluster}`)}
        <li class="wr-row t-{r.tone}" data-testid="where-row">
          <span class="wr-g" aria-hidden="true">{glyph(r.tone)}</span>
          <a href={r.href} title={runRowWords(r)}><bdi>{runRowWords(r)}</bdi></a>
          <span class="t-meta">worst {r.worst}</span>
        </li>
      {/each}
    </ul>
    {#if w.more}<a class="wr-more" href={w.allHref} data-testid="where-more">{countOf(w.more, 'more place', 'more places')} in the target list</a>{/if}
  {/if}
  {@render children?.()}
</section>

<style>
  .wr { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .wr h2 { margin: 0; }
  .wr-facets { margin: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .wr-facet { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); align-items: baseline; }
  @container (min-width: 40rem) { .wr-facet { grid-template-columns: 8rem minmax(0, 1fr); } }
  .wr-facet dd { margin: 0; min-inline-size: 0; }
  .wr-chips { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); }
  .wr-chips li { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); min-inline-size: 0; overflow-wrap: anywhere; }
  .wr-chips a { display: inline-flex; flex-wrap: wrap; align-items: center; min-block-size: 24px; gap: 0 var(--sp-2); min-inline-size: 0; }
  .wr-rows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  .wr-row { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-2); padding: var(--sp-1) 0; border-block-end: 1px solid var(--c-border); min-inline-size: 0; overflow-wrap: anywhere; }
  .wr-g, .t-err > a > span, .t-warn > a > span { color: var(--tone, var(--c-text-3)); font-weight: 700; }
  .t-err { --tone: var(--c-err); }
  .t-warn { --tone: var(--c-warn); }
  @media (pointer: coarse) { .wr a { min-block-size: 44px; align-items: center; } .wr-row > a, .wr-more { display: inline-flex; } }
</style>
