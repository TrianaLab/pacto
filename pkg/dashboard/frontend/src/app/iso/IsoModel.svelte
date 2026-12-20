<script lang="ts">
  // isoModel(): one model of the isometric library drawn alone, as a catalog card leads with it (#600 M16 phase 13c). The
  // same shapes the service page's stage draws; a kind with no model gets the neutral offering block. Decorative: the
  // card names what it shows. warn lights the lamp as a problem (a deprecated offering); otherwise it carries no state.
  import { defs, kindCls, M, U } from './geo.ts';
  import Shapes from './Shapes.svelte';
  let { kind, warn = false }: { kind: string; warn?: boolean } = $props();
  const k = $derived(M[kind] ? kind : 'offering');
  const list = $derived(defs().find(([x]) => x === k)?.[1] ?? []);
</script>

<svg class="iso-mdl" viewBox="{-1.05 * U} {-1.6 * U} {2.1 * U} {2.25 * U}" aria-hidden="true" data-model={k}><g class="iso-n{kindCls(k)}" class:s-attention={warn}><Shapes {list} /></g></svg>
