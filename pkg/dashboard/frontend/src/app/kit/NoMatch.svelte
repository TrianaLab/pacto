<script lang="ts">
  // NoMatch (V25, RC15): the one no-match state of every search input (the palette has its own row form of it): it says
  // what was searched and where, and always offers the next step, a search of everything for the same words.
  import { searchFor } from '../ui.svelte.ts';
  let { q, where }: { q: string; where: string } = $props();
</script>

<p class="more" data-nomatch role="status">No {where} matches “{q}”. <button type="button" class="linkb" data-nomatch-everywhere onclick={() => searchFor(q)}>Search everything for “{q}”</button></p>
