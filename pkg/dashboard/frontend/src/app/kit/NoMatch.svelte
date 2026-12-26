<script lang="ts">
  // NoMatch (V25, RC15): the one no-match state of every search input (the palette has its own row form of it): it says
  // what was searched and where, and always offers the next step, a search of everything for the same words. Drawn by the
  // one State (R12-12, RC60).
  import State from './State.svelte';
  let { q, where }: { q: string; where: string } = $props();
</script>

<State state="noMatch" {q} {where} />
