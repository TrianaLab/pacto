<script lang="ts">
  // Page not found: an address no page of any area answers. It says so in its heading and offers search and Home.
  import PageHeader from './PageHeader.svelte';
  import Empty from './kit/Empty.svelte';
  import { openSearch } from './ui.svelte.ts';
</script>

<PageHeader title="Page not found" />
<Empty title="Nothing in Pacto lives at this address" why="It may have moved or never existed." act={{ label: 'Search for it', onclick: openSearch }}><a href="#/">Go to Home</a></Empty>
