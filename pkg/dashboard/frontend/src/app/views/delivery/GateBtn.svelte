<script lang="ts">
  // gateBtn(): one gate on a step, its icon and short label; selecting it opens the gate's rule.
  import Gico from './Gico.svelte';
  import type { Gate, Rung } from '../../data/api/delivery.ts';
  let { g, r, from = '', hideLabel = false, onopen }: { g: Gate; r: Rung; from?: string; hideLabel?: boolean; onopen?: (g: Gate, r: Rung, from: string) => void } = $props();
</script>

<!-- a gate the platform map does not declare is one the services' Stages added, marked so on every map (U11) -->
<button type="button" class="lm-g" class:svc={g.platform === false} data-gate="{r.id}|{g.type}|{from}" data-gstate={g.state} data-gsvc={g.platform === false ? '1' : undefined} aria-label="Gate into {r.name}: {g.label}" title={g.platform === false ? `${g.label}: added by services on their own Stages` : undefined} onclick={() => onopen?.(g, r, from)}><Gico k={g.type} />{#if hideLabel}<span class="visually-hidden">{g.label}</span>{:else}<span>{g.label}</span>{/if}</button>
