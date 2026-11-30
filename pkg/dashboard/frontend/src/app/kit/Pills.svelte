<script lang="ts">
  // The mockup's pills(): error and warning counts, compact.
  import { compact } from './kit.ts';
  let { err = 0, warn = 0 }: { err?: number; warn?: number } = $props();
</script>

{#if err}<span class="pill e" title="{err} errors">✕ {compact(err)}</span>{/if}{#if warn}<span class="pill w" title="{warn} warnings">▲ {compact(warn)}</span>{/if}
