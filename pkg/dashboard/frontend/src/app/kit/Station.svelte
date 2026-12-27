<script lang="ts">
  import { glyphOf } from '../data/states.ts';
  // station(): one step of a flow, its state glyph, name, a line under it and an optional extra.
  import type { Snippet } from 'svelte';
    let { name, sub, state, extra }: { name: string; sub: string | Snippet; state: string; extra?: Snippet } = $props();
</script>

<span class="stn st-{state}"><span class="g g-{state}" aria-hidden="true">{glyphOf(state) || '·'}</span><b>{name}</b><span class="sub">{#if typeof sub === 'string'}{sub}{:else}{@render sub()}{/if}</span>{@render extra?.()}</span>
