<script lang="ts">
  // StepGates (R6-05, RC10): a step's gates as every delivery surface draws them, from the one evaluation (stepGates): the
  // release gates once per name, the count the step's heading says, then apart the gates that judge a release after it
  // lands. Every map marker, fold, environment panel and ladder panel draws a step's gates through this.
  import GateBtn from './GateBtn.svelte';
  import { stepGates } from '../../data/verdict.ts';
  import type { Gate, Rung } from '../../data/delivery.ts';
  let { gs, r, from = '', hideLabel = false, onopen }: { gs: readonly Gate[]; r: Rung; from?: string; hideLabel?: boolean; onopen?: (g: Gate, r: Rung, from: string) => void } = $props();
  const sg = $derived(stepGates(gs));
</script>

<span class="lm-gs" data-step-gates={sg.count.text} data-step-gates-said={sg.count.said}>{#each sg.rows as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}{#if sg.proposed.length}<span class="lm-after lm-proposed" data-step-proposed={sg.proposed.length} title="Proposed in your draft of the platform map: not a gate until team platform publishes it"><span class="more">proposed</span>{#each sg.proposed as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}</span>{/if}{#if sg.after.length}<span class="lm-after" title="Judged after the release lands; not counted as a gate on the way in"><span class="more">then</span>{#each sg.after as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}</span>{/if}</span>
