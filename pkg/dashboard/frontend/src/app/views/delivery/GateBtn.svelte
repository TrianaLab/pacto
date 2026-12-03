<script lang="ts">
  // The mockup's gateBtn(): one gate on a step, its icon and short label; selecting it opens the gate's rule.
  import Gico from './Gico.svelte';
  import type { Gate, Rung } from '../../data/api/delivery.ts';
  let { g, r, from = '', hideLabel = false, onopen }: { g: Gate; r: Rung; from?: string; hideLabel?: boolean; onopen?: (g: Gate, r: Rung, from: string) => void } = $props();
</script>

<button type="button" class="lm-g" data-gate="{r.id}|{g.type}|{from}" data-gstate={g.state} aria-label="Gate into {r.name}: {g.label}" onclick={() => onopen?.(g, r, from)}><Gico k={g.type} />{#if hideLabel}<span class="visually-hidden">{g.label}</span>{:else}<span>{g.label}</span>{/if}</button>
