<script lang="ts">
  // The ops area's pages by address, as the mockup's router picks viewMetrics, viewRuns, viewAudit, the Data sources
  // pages and viewCluster. Props are what area.ts load() read for the address.
  import ViewMetrics from './ViewMetrics.svelte';
  import ViewRuns from './ViewRuns.svelte';
  import ViewAudit from './ViewAudit.svelte';
  import SrcHub from './SrcHub.svelte';
  import ViewAddCluster from './ViewAddCluster.svelte';
  import ViewSource from './ViewSource.svelte';
  import ViewConnect from './ViewConnect.svelte';
  import ViewCluster from './ViewCluster.svelte';
  import { legacyHref } from '../../router.ts';
  import type { Route } from '../../router.ts';
  let props: Record<string, any> & { route: Route } = $props();
  const seg = $derived(props.route.seg);
</script>

{#if seg[0] === 'metrics' && seg[1] === 'runs'}<ViewRuns runs={props.runs} metric={props.metric} weekLabel={props.weekLabel} route={props.route} />
{:else if seg[0] === 'metrics'}<ViewMetrics stats={props.stats} route={props.route} />
{:else if seg[0] === 'audit'}<ViewAudit page={props.page} wide={props.wide} ev={props.ev} route={props.route} />
{:else if seg[0] === 'sources' && (!seg[1] || seg[1] === 'touched')}<SrcHub src={props.src} route={props.route} />
{:else if seg[0] === 'sources' && seg[1] === 'add-cluster'}<ViewAddCluster src={props.src} install={props.install} installErr={props.installErr} route={props.route} />
{:else if seg[0] === 'sources' && seg[1] === 'connect'}<ViewConnect src={props.src} route={props.route} />
{:else if seg[0] === 'clusters'}<ViewCluster name={props.name} cl={props.cl} />
{:else if seg[0] === 'sources'}<ViewSource src={props.src} id={props.id} aud={props.aud} route={props.route} />
{:else}<div class="empty" data-port="pending"><b>This page is not on the new dashboard yet</b><a href={legacyHref(props.route.path)}>Open it on the current dashboard</a></div>
{/if}
