<script lang="ts">
  // The ops area's pages by address, as the mockup's router picks viewMetrics, viewRuns, viewAudit and the Data sources
  // pages. Props are what area.ts load() read for the address.
  import ViewMetrics from './ViewMetrics.svelte';
  import ViewRuns from './ViewRuns.svelte';
  import ViewAudit from './ViewAudit.svelte';
  import type { Route } from '../../router.ts';
  let props: Record<string, any> & { route: Route } = $props();
  const seg = $derived(props.route.seg);
</script>

{#if seg[0] === 'metrics' && seg[1] === 'runs'}<ViewRuns runs={props.runs} metric={props.metric} weekLabel={props.weekLabel} route={props.route} />
{:else if seg[0] === 'metrics'}<ViewMetrics stats={props.stats} route={props.route} />
{:else if seg[0] === 'audit'}<ViewAudit page={props.page} wide={props.wide} ev={props.ev} route={props.route} />
{/if}
