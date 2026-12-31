<script lang="ts">
  // NoMatch (V25, RC15): the one no-match state of every search input (the palette has its own row form of it): it says
  // what was searched and where, and always offers the next step: a search of everything for the same words, or act, the way
  // on the screen itself gives (Not listed?, Clear the search). Drawn by the one State (R12-12, RC60). Every no-match line
  // is drawn here (noMatch.arch.test.ts).
  import State from './State.svelte';
  let { q, where, act = null, ...rest }: { q: string; where: string; act?: { label: string; href?: string; onclick?: () => void } | null; [k: `data-${string}`]: string | undefined } = $props();
</script>

<State state="noMatch" {q} {where} {act} {...rest} />
