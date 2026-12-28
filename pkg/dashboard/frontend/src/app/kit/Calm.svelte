<script lang="ts">
  // The calm empty state (#600 M16 phase 13d): one line saying a known list is empty, its check mark first. A list Pacto
  // could not read says unknown in words instead and never draws this.
  // R12-12 (RC60): known is the fact's known flag; false (or a fact not read) draws the unknown sentence, never a check mark
  // beside an unknown count ("To decide unknown" over "✓ Nothing to decide")
  import type { Snippet } from 'svelte';
  let { children, known = true, ...rest }: { children: Snippet; known?: boolean; [k: `data-${string}`]: string } = $props();
</script>

{#if known}<p class="calm" {...rest}><span class="g g-ok" aria-hidden="true">✓</span>{' '}{@render children()}</p>
{:else}<p class="more" data-calm-unknown {...rest}>Pacto could not read this yet, so whether anything is here is unknown.</p>{/if}
