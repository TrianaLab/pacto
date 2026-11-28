<script>
  // The Data sources diagram (#600 P31, amendment 26h): Pacto in the centre, what it reads
  // around it by role. A node is a kind with all its instances; a click zooms to it in
  // place (focus in the URL, so Back works), and ← Pacto, Esc or a click outside zooms out.
  // A cluster zooms to what Pacto can see in it, role by role. Only what the sources
  // report is drawn: a role no source plays is not on the map.
  import { tick } from 'svelte';
  import Figure from './Figure.svelte';
  import { hashHref } from '../../lib/hashQuery.svelte.ts';
  import { roleGroups, clusterCoverage, parseFocus, toneOf } from '../../lib/sourceMap.ts';
  import { formatRelative, formatDate } from '../../lib/dateFormat.ts';
  import { fleetEntityUrl, fleetClusterUrl } from '../../lib/router.ts';
  import { countOf, formatCount } from '../../lib/format.ts';
  import { sourceHealthLabel } from '../../lib/entityLabels.ts';
  import { sourceKindNoun } from '../../lib/fleetFigures.ts';

  /** @type {{ sources: any[], clusters: any[], focus?: string, asOf?: string, truncated?: boolean }} */
  let { sources = [], clusters = [], focus = '', asOf = '', truncated = false } = $props();

  const KEY = [
    { label: 'Available', glyph: '✓', tone: 'ok' },
    { label: 'Partial or stale: a missing result from it is unknown', glyph: '▲', tone: 'warn' },
    { label: 'Unavailable', glyph: '✕', tone: 'err' },
    { label: 'Not known here', glyph: '?', tone: 'neutral' },
  ];
  const GLYPH = { ok: '✓', warn: '▲', err: '✕', unknown: '?' };
  const groups = $derived(roleGroups(sources));
  const f = $derived(parseFocus(focus));
  const zoomKind = $derived(f && 'kind' in f ? groups.flatMap((g) => g.nodes).find((n) => n.kind === f.kind) ?? null : null);
  const zoomCluster = $derived(f && 'cluster' in f ? clusters.find((c) => (c.id || c.name) === f.cluster) ?? null : null);
  const zoomed = $derived(!!(zoomKind || zoomCluster));
  const out = hashHref({ focus: null });
  const word = (status) => (status === 'none' ? 'no source' : status === 'unknown' ? 'unknown' : sourceHealthLabel(status).toLowerCase());
  const kindName = (n) => `${n.instances.length > 1 ? `${formatCount(n.instances.length)} ` : ''}${sourceKindNoun(n.kind, n.instances.length)}`;
  const read = (t) => (t ? `last read ${formatRelative(t)}` : 'never read');
  const alt = $derived(`Pacto reads ${countOf(sources.length, 'data source')} in ${countOf(groups.length, 'role')}: ${groups.map((g) => `${g.label} ${g.nodes.map((n) => `${kindName(n)} ${word(n.status)}`).join(', ')}`).join('; ')}.`);

  // Keyboard focus follows the zoom to its heading; Esc zooms out.
  let heading = $state();
  $effect(() => { if (zoomed) tick().then(() => heading?.focus()); });
  function onkeydown(e) { if (zoomed && e.key === 'Escape') { e.preventDefault(); location.hash = out; } }
  function outside(e) { if (zoomed && !e.target.closest('.sm-card')) location.hash = out; }
</script>

<svelte:window {onkeydown} />

{#if zoomed}
  <!-- The zoom (amendment 26e): the kind or cluster in place of the map; Back (the focus is
       in the URL), ← Pacto, Esc and a click outside its card zoom out. -->
  <section class="sm-zoomed" data-testid="source-map" aria-label="Map focus">
    <nav class="sm-crumb" aria-label="Map focus"><a href={out}>Pacto</a> <span aria-hidden="true">›</span> <span aria-current="page">{zoomKind ? kindName(zoomKind) : zoomCluster.name || zoomCluster.id}</span></nav>
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions (Esc and ← Pacto are the keyboard exits) -->
    <div class="sm-zoom" onclick={outside} data-testid="source-map-zoom">
      <section class="sm-card" aria-labelledby="sm-zh">
        <a class="sm-back" href={out} aria-label="Back to Pacto">← Pacto</a>
        {#if zoomKind}
          <h3 id="sm-zh" class="sm-h" tabindex="-1" bind:this={heading}>{kindName(zoomKind)}</h3>
          <ul class="sm-insts">
            {#each zoomKind.instances as s (s.id)}
              {@const tone = toneOf(s.status)}
              <li class="sm-inst tone-{tone}" data-testid="source-map-instance">
                <a class="sm-name" href={fleetEntityUrl('source', s.id)} title={s.id}><bdi>{s.id}</bdi></a>
                <span class="sm-st"><span class="sm-g" aria-hidden="true">{GLYPH[tone]}</span>{word(s.status)} · {read(s.lastSuccessfulSync)}</span>
                {#if s.cluster}<span class="t-meta">describes <a href={fleetClusterUrl(s.cluster.id || s.cluster.name)} title={s.cluster.name || s.cluster.id}><bdi>{s.cluster.name || s.cluster.id}</bdi></a></span>{/if}
                {#if s.error?.message}<span class="t-meta sm-err">{#if s.error.code}<code>{s.error.code}</code> {/if}{s.error.message}</span>{/if}
              </li>
            {/each}
          </ul>
        {:else}
          <h3 id="sm-zh" class="sm-h" tabindex="-1" bind:this={heading}>{zoomCluster.name || zoomCluster.id} <span class="t-meta">{countOf(zoomCluster.targets, 'target')}</span></h3>
          <p class="t-meta">What Pacto can see here</p>
          <ul class="sm-insts" data-testid="source-map-coverage">
            {#each clusterCoverage(zoomCluster, sources) as r (r.role)}
              {@const tone = r.status === 'none' ? 'unknown' : toneOf(r.status)}
              <li class="sm-inst tone-{tone}"><b>{r.label}</b> <span class="sm-st"><span class="sm-g" aria-hidden="true">{GLYPH[tone]}</span>{word(r.status)}</span></li>
            {/each}
          </ul>
          <a href={fleetClusterUrl(zoomCluster.id || zoomCluster.name)}>Open the cluster page</a>
        {/if}
      </section>
    </div>
  </section>
{:else}
  <Figure id="sources" testid="source-map" question="What does Pacto read, and is each source current?" {alt} key={KEY}>
    {#snippet stage()}
      <div class="sm" role="group" aria-label="What Pacto reads, by role">
        <div class="sm-core"><b>Pacto</b><span class="t-meta">reads {countOf(sources.length, 'data source')}</span></div>
        <div class="sm-groups">
        {#each groups as g (g.key)}
          <section class="sm-g-box" aria-labelledby="sm-{g.key}" data-testid="source-map-role">
            <h3 id="sm-{g.key}" class="sm-role">{g.label}</h3>
            <ul class="sm-nodes">
              {#each g.nodes as n (n.kind)}
                {@const tone = toneOf(n.status)}
                <li><a class="sm-node tone-{tone}" href={hashHref({ focus: `kind:${n.kind}` })} data-testid="source-map-node">
                  <b>{kindName(n)}</b>
                  <span class="sm-st"><span class="sm-g" aria-hidden="true">{GLYPH[tone]}</span>{n.counts.map((c) => `${formatCount(c.n)} ${word(c.status)}`).join(' · ')}</span>
                  <span class="t-meta">{read(n.lastRead)}</span>
                </a></li>
              {/each}
              {#if g.key === 'clusters'}
                {#each clusters as c, i (`${c.id}@@${i}`)}
                  {@const tone = c.access ? 'unknown' : toneOf(c.status)}
                  <li><a class="sm-node sm-cl tone-{tone}" href={hashHref({ focus: `cluster:${c.id || c.name}` })} data-testid="source-map-cluster">
                    <b><bdi title={c.name || c.id}>{c.name || c.id}</bdi></b>
                    <span class="sm-st"><span class="sm-g" aria-hidden="true">{GLYPH[tone]}</span>{c.access ? 'not readable by you' : `cluster, ${word(c.status)}`}</span>
                  </a></li>
                {/each}
              {/if}
            </ul>
          </section>
        {/each}
        </div>
      </div>
    {/snippet}
    {#snippet caption()}
      {#if groups.length}Each node is a kind of source with every instance of it; open one for its instances, its last read and its error.{:else}No data source reports to Pacto yet.{/if}
      {#if truncated}{' '}Only the least healthy sources are drawn.{/if}
      {#if asOf}{' '}<span class="fig-ref">As of {formatDate(asOf)}.</span>{/if}
    {/snippet}
  </Figure>
{/if}

<style>
  .sm { display: flex; flex-direction: column; gap: var(--sp-3); min-inline-size: 0; }
  /* The groups share the row; one group alone (a generated fleet read from one
     cluster) takes all of it, and its nodes run across it. */
  .sm-groups { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 22ch), 1fr)); gap: var(--sp-3); min-inline-size: 0; }
  /* Pacto first and across the row: every group reads from it. */
  .sm-core {
    display: flex; flex-wrap: wrap; align-items: baseline; justify-content: center; gap: var(--sp-2);
    padding: var(--sp-3); border: 2px solid var(--c-accent-border); border-radius: var(--radius-md); background: var(--c-accent-bg);
  }
  .sm-g-box { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; padding: var(--sp-2) var(--sp-3) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); }
  .sm-role { margin: 0; font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); color: var(--c-text-2); }
  .sm-nodes, .sm-insts { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .sm-nodes { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 22ch), 1fr)); }
  .sm-node {
    display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; min-block-size: var(--touch-min); padding: var(--sp-2);
    border: 1px solid var(--c-border); border-inline-start: 3px solid var(--tone-c); border-radius: var(--radius-sm);
    background: var(--c-surface); color: var(--c-text); text-decoration: none;
  }
  .sm-node:hover, .sm-node:focus-visible { border-color: var(--c-accent-border); border-inline-start-color: var(--tone-c); }
  .sm-node b, .sm-name { min-inline-size: 0; overflow-wrap: anywhere; }
  .sm-cl bdi { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sm-st { font-size: var(--text-sm); color: var(--c-text-2); overflow-wrap: anywhere; }
  .sm-g { margin-inline-end: var(--sp-1); color: var(--tone-c); }
  .sm-crumb { font-size: var(--text-sm); }
  .sm-crumb a { text-decoration: underline; }
  .sm-zoomed { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .sm-zoom { min-inline-size: 0; }
  .sm-card { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .sm-back { align-self: flex-start; }
  .sm-h { margin: 0; overflow-wrap: anywhere; }
  .sm-inst { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; padding: var(--sp-2); border-inline-start: 3px solid var(--tone-c); background: var(--c-surface-raised); border-radius: var(--radius-sm); }
  .sm-err { overflow-wrap: anywhere; }
  .tone-ok { --tone-c: var(--c-ok); }
  .tone-warn { --tone-c: var(--c-warn); }
  .tone-err { --tone-c: var(--c-err); }
  .tone-unknown { --tone-c: var(--c-neutral); }
</style>
