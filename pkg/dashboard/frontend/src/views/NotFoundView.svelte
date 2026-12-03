<script lang="ts">
  // An address no page answers (#600 P37-0): say so and offer the way Home, never Home in its place.
  import ListPage from '../components/ListPage.svelte';
  import { fleetOverviewUrl } from '../lib/router.ts';

  let { path = '' }: { path?: string } = $props();
</script>

<ListPage view="not-found">
  <p data-testid="not-found">The dashboard has no page at <code><bdi>#/{path}</bdi></code>. <a href={fleetOverviewUrl()}>Go to Home</a></p>
</ListPage>

<style>
  p { margin: 0; overflow-wrap: anywhere; }
</style>
