<script lang="ts">
  // The catalog's pages (#600, phase M7), as the mockup's router picks them: Offerings and its golden paths tab, an
  // offering's page (with its ?accept=1 drawer), Use an offering, a golden path's page and Create service from it.
  import ViewOfferings from './ViewOfferings.svelte';
  import ViewOffering from './ViewOffering.svelte';
  import ViewCreateInfra from './ViewCreateInfra.svelte';
  import ViewGoldenPath from './ViewGoldenPath.svelte';
  import ViewCreateService from './ViewCreateService.svelte';
  import ViewCanonical from './ViewCanonical.svelte';
  import type { CanonicalPage } from '../../data/api/canonical.ts';
  import type { PlatformMap } from '../../data/api/arrives.ts';
  import type { Route } from '../../router.ts';
  import type { AuditPage } from '../../../lib/api.ts';
  import type { Catalog, GoldenPath, GoldenPathPage, InferredGoldenPath, Off, OfferingPage, PickPage } from '../../data/api/offerings.ts';

  type Props = { route: Route; catalog?: Catalog; picker?: PickPage | null; audit?: AuditPage | null; off?: Off | null; page?: OfferingPage | null; gp?: GoldenPath | GoldenPathPage | InferredGoldenPath | null; canon?: CanonicalPage | null; map?: PlatformMap };
  let { route, catalog, picker = null, audit = null, off = null, page = null, gp = null, canon = null, map = null }: Props = $props();
  const [seg0, n = '', sub = ''] = $derived(route.seg);
</script>

{#if seg0 === 'interfaces' || seg0 === 'adapters'}<ViewCanonical {canon} name={n} kind={seg0 === 'interfaces' ? 'interface' : 'adapter'} />
{:else if seg0 === 'offerings' && !n && catalog}<ViewOfferings {catalog} {audit} {route} />
{:else if seg0 === 'offerings' && sub === 'create'}<ViewCreateInfra {off} {picker} name={n} {route} />
{:else if seg0 === 'offerings'}<ViewOffering {page} name={n} {route} />
{:else if sub === 'create'}<ViewCreateService gp={gp as GoldenPath | null} name={n} {route} {map} />
{:else}<ViewGoldenPath gp={gp as GoldenPathPage | InferredGoldenPath | null} name={n} {map} />{/if}
