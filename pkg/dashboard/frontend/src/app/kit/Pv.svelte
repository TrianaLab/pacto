<script lang="ts">
  // The mockup's pv(): provenance as one discreet mark, the details in its tooltip.
  import { PV } from './kit.ts';
  let { kind, tip }: { kind: string; tip: string } = $props();
  const [c, g] = $derived(PV[kind] || ['', '?']);
</script>

<span class="prov {c}" title={tip} role="img" aria-label="{kind}: {tip}">{g}</span>
