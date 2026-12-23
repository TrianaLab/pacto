<script lang="ts">
  // The one notice of an incomplete read (R4-09, RC60): what Pacto could not read, that the figures built from it read
  // unknown, and Try again, which forgets the cached answers and reads the page again. Every page whose read carries
  // missing parts (data/core.ts settle) draws it above the figures it leaves unknown.
  import { forget, missingSaid } from '../data/core.ts';
  import { applyUpdates } from '../../lib/live.svelte.ts';
  let { missing, what = 'the counts that depend on it' }: { missing: readonly string[] | null | undefined; what?: string } = $props();
  const again = () => { forget(); applyUpdates(); };
</script>

{#if missing?.length}<p class="callout warn" role="status" data-missing={missing.join('|')}>Pacto could not read {missingSaid(missing)}, so {what} {what.endsWith('s') ? 'are' : 'is'} unknown. <button type="button" class="btn sm" onclick={again} data-missing-retry>Try again</button></p>{/if}
