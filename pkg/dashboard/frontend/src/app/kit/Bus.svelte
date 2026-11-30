<script lang="ts">
  // The mockup's bus(): many feeders join one rail, then one wire reaches the subject. Wires never meet in a point.
  import type { Snippet } from 'svelte';
  type Item = { cls?: string; wire?: string; node: Snippet };
  let { items, side, title }: { items: Item[]; side: string; title: string | Snippet } = $props();
</script>

<div class="bus {side}"><span class="bus-h">{#if typeof title === 'string'}{title}{:else}{@render title()}{/if}</span><ul>{#each items as i, k (k)}<li class={i.cls || ''}><span class="wire {i.wire || 'solid'}" aria-hidden="true"></span><span class="node">{@render i.node()}</span></li>{/each}</ul></div>
