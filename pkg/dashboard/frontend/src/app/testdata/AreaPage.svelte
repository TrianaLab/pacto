<script lang="ts">
  // A test's stand-in for RenderView without the reads: the view an area's pages draw at the route, with what the test
  // gives it and what the page's load would take from the address (derive).
  import type { Page, Route } from '../router.ts';
  import { viewAt } from './pages.ts';
  let { pages, derive, route, ...data }: { pages: Page[]; derive?: (r: Route) => Record<string, unknown>; route: Route } & Record<string, unknown> = $props();
  const View = $derived(viewAt(pages, route));
</script>

<View {...derive?.(route)} {...data} {route} />
