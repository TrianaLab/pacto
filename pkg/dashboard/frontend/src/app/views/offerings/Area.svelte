<script lang="ts">
  // The catalog's pages (#600, phase M7), as the mockup's router picks them: Offerings and its golden paths tab, the
  // request preview of an offering and Create service from a golden path. An offering's and a golden path's own page are
  // entity pages (M5): until they land here they open on the current dashboard.
  import ViewOfferings from './ViewOfferings.svelte';
  import ViewCreateInfra from './ViewCreateInfra.svelte';
  import ViewCreateService from './ViewCreateService.svelte';
  import { legacyHref, type Route } from '../../router.ts';
  import type { Catalog, GoldenPath, Off } from '../../data/api/offerings.ts';

  let { route, catalog, off = null, gp = null }: { route: Route; catalog?: Catalog; off?: Off | null; gp?: GoldenPath | null } = $props();
  const [seg0, n = '', sub = ''] = $derived(route.seg);
</script>

{#if seg0 === 'offerings' && !n && catalog}<ViewOfferings {catalog} {route} />
{:else if seg0 === 'offerings' && sub === 'create' && catalog}<ViewCreateInfra {off} offerings={catalog.offerings} name={n} {route} />
{:else if seg0 === 'golden-paths' && sub === 'create'}<ViewCreateService {gp} name={n} {route} />
{:else}<div class="empty" data-port="pending"><b>This page is not on the new dashboard yet</b><a href={legacyHref(route.path)}>Open it on the current dashboard</a></div>{/if}
