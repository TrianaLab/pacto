<script lang="ts">
  // Page not found: an address no page of any area answers. It says so in its heading and offers search and Home.
  import PageHeader from './PageHeader.svelte';
  import { openSearch } from './ui.svelte.ts';
</script>

<PageHeader title="Page not found" purpose="Nothing in Pacto lives at this address. It may have moved or never existed." />
<div class="empty"><button type="button" class="btn primary" onclick={openSearch}>Search for it</button><a href="#/">Go to Home</a></div>
