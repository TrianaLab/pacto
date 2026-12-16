<script lang="ts">
  // The calm empty state (#600 M16 phase 13d): one line saying a known list is empty, its check mark first. A list Pacto
  // could not read says unknown in words instead and never draws this.
  import type { Snippet } from 'svelte';
  let { children, ...rest }: { children: Snippet; [k: `data-${string}`]: string } = $props();
</script>

<p class="calm" {...rest}><span class="g g-ok" aria-hidden="true">✓</span>{' '}{@render children()}</p>
