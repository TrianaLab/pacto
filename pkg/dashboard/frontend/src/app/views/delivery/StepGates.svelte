<script lang="ts">
  // StepGates (R6-05, RC10): a step's gates as every delivery surface draws them, from the one evaluation (stepGates): the
  // release gates once per name, the count the step's heading says, then apart the gates that judge a release after it
  // lands. Every map marker, fold, environment panel and ladder panel draws a step's gates through this.
  import GateBtn from './GateBtn.svelte';
  import { ladderChecks } from '../../data/verdict.ts';
  import { byGroup } from '../../data/delivery.ts';
  import type { Gate, Rung } from '../../data/delivery.ts';
  // ladder: the ladder the step is on, by name: the step's count is the server's (pkg/facts ladder.checks*), never the rows'
  let { gs, r, from = '', ladder = '', hideLabel = false, onopen }: { gs: readonly Gate[]; r: Rung; from?: string; ladder?: string; hideLabel?: boolean; onopen?: (g: Gate, r: Rung, from: string) => void } = $props();
  const parts = $derived(byGroup(gs));
  const sg = $derived({ rows: [...parts.platform, ...parts.services], after: parts.after, proposed: parts.proposed, count: ladder && from ? ladderChecks(ladder, from, r.id, parts.proposed.map((g) => g.label || g.type)) : null });
</script>

<span class="lm-gs" data-step-gates={sg.count?.text} data-step-gates-said={sg.count?.said}>{#each sg.rows as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}{#if sg.proposed.length}<span class="lm-after lm-proposed" data-step-proposed={sg.proposed.map((g) => g.type).join(' ')} title="Proposed in your draft of the platform map: not a gate until team platform publishes it"><span class="more">proposed</span>{#each sg.proposed as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}</span>{/if}{#if sg.after.length}<span class="lm-after" title="Judged after the release lands; not counted as a gate on the way in"><span class="more">then</span>{#each sg.after as g (g.type)}<GateBtn {g} {r} {from} {hideLabel} {onopen} />{/each}</span>{/if}</span>
