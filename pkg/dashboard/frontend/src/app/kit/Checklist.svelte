<script lang="ts">
  // checklist() (#600 M16 phase 5): the release checks a decision rests on, each with OK, Problem or Can't tell and its
  // own words. The decision page and its confirm step draw the same list (data/verdict.ts checklistOf). count: the step's
  // checks under the one count rule (checkCount), said above the list when the page knows the step.
  import { G } from './kit.ts';
  import { TRI_TONE, type Check, type CheckCount } from '../data/verdict.ts';
  let { checks, count }: { checks: Check[]; count?: CheckCount } = $props();
</script>

{#if checks.length || count}<div class="checklist">{#if count}<p class="more" data-checks={count.text}>{count.said}</p>{/if}<ul class="rows" aria-label="Release checks">{#each checks as c (c.gate)}<li data-check={c.gate} data-tri={c.tri}><span class="g g-{TRI_TONE[c.tri]}" aria-hidden="true">{G[TRI_TONE[c.tri]]}</span> <span class="t1">{c.text}</span></li>{/each}</ul></div>{/if}
