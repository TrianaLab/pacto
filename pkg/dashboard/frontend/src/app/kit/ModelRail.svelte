<script lang="ts">
  // The one layout of a page that draws a model (#452): the rail beside the model on a wide screen, above it on a narrow one.
  // The rail is the to do rail (TodoRail passes its list as side) or, on a page with no to do list (a golden path on
  // Offerings, which only consumes), the page's own actions alone (acts). Every view with a model keeps its actions here,
  // never below the model (dry.test.ts holds every view to it).
  import type { Snippet } from 'svelte';
  // with neither a list nor an action, the model stands alone
  type Props = { drawing: Snippet; side?: Snippet | null; acts?: Snippet | null; label?: string; wide?: boolean };
  let { drawing, side, acts, label = 'Actions', wide = false }: Props = $props();
</script>

{#snippet page()}<div class="mq-page" data-rail-acts>{@render acts?.()}</div>{/snippet}
{#if side || acts}<div class="todo-wrap" class:todo-wide={wide}>{#if side}{@render side()}{:else}<aside id="todo-rail" class="mq mq-of" aria-label={label}>{@render page()}</aside>{/if}<div class="todo-draw">{@render drawing()}</div></div>{:else}{@render drawing()}{/if}
