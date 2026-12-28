<script lang="ts">
  import { wordOf } from '../../data/states.ts';
  // pmk(): a provenance marker, never its own tab stop; beside a visible word it reads once.
  let { prov, tip, worded = true }: { prov: string; tip?: string | null; worded?: boolean } = $props();
  // the marker's letter, class and words are the server's (pkg/facts States provenance.mark, provenance.said)
  const letter = $derived(wordOf('provenance.mark', prov));
  const m = $derived([`pm-${letter.toLowerCase()}`, letter, wordOf('provenance.said', prov)]);
</script>

{#if worded}<span class="pm {m[0]}" title={tip || m[2]} aria-hidden="true">{m[1]}</span>{:else}<span class="pm {m[0]}" title={tip || m[2]} role="img" aria-label="{prov}: {tip || m[2]}">{m[1]}</span>{/if}
