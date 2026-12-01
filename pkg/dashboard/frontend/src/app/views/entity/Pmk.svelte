<script module lang="ts">
  export const PMK: Record<string, [string, string, string]> = { declared: ['pm-d', 'D', 'Declared in pacto.yaml'], accepted: ['pm-a', 'A', 'Accepted: a person signed a proposed value'], attested: ['pm-t', 'T', 'Attested: a signed report from a producer'], inferred: ['pm-i', 'I', 'Inferred: read from the workload or a catalog; never clears a gate'], observed: ['pm-o', 'O', 'Observed by a source'] };
</script>

<script lang="ts">
  // The mockup's pmk(): a provenance marker, never its own tab stop; beside a visible word it reads once.
  let { prov, tip, worded = true }: { prov: string; tip?: string | null; worded?: boolean } = $props();
  const m = $derived(PMK[prov] || PMK.declared);
</script>

{#if worded}<span class="pm {m[0]}" title={tip || m[2]} aria-hidden="true">{m[1]}</span>{:else}<span class="pm {m[0]}" title={tip || m[2]} role="img" aria-label="{prov}: {tip || m[2]}">{m[1]}</span>{/if}
