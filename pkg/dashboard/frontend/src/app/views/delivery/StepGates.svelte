<script lang="ts">
  // StepGates (R6-05, RC10, R11-03): a step's gate chips as every delivery surface draws them: the release gates once per
  // type, then apart a draft's proposed gates and the gates that judge a release after it lands. How many gates the step
  // holds is the served step.gates of step (<ladder>/<from>><to>, pkg/facts), never a count of these chips. Every map
  // marker, fold, environment panel and ladder panel draws a step's gates through this.
  import GateBtn from './GateBtn.svelte';
  import { AFTER_RELEASE, proposedGate } from '../../data/verdict.ts';
  import { fact } from '../../data/fact.svelte.ts';
  import type { Gate, Rung } from '../../data/delivery.ts';
  let { gs, r, from = '', step = '', hideLabel = false, onopen }: { gs: readonly Gate[]; r: Rung; from?: string; step?: string; hideLabel?: boolean; onopen?: (g: Gate, r: Rung, from: string) => void } = $props();
  const F = $derived(step ? fact('step.gates', { object: step }) : null);
  const after = $derived(gs.filter((g) => AFTER_RELEASE.includes(g.type)));
  const proposed = $derived(gs.filter(proposedGate));
  const rows = $derived([...new Map(gs.filter((g) => !AFTER_RELEASE.includes(g.type) && !proposedGate(g)).map((g) => [g.type, g])).values()]);
</script>

<span class="lm-gs" data-step-gates={F?.known ? String(F.total) : undefined} data-step={step || undefined}>{#each rows as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}{#if proposed.length}<span class="lm-after lm-proposed" title="Proposed in your draft of the platform map: not a gate until team platform publishes it"><span class="more">proposed</span>{#each proposed as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}</span>{/if}{#if after.length}<span class="lm-after" title="Judged after the release lands; not counted as a gate on the way in"><span class="more">then</span>{#each after as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}</span>{/if}</span>
