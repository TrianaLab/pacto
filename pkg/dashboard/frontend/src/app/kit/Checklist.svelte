<script lang="ts">
  import { figAttrs } from '../data/figures.ts';
  import { fact } from '../data/fact.svelte.ts';
  import FactFig from './FactFig.svelte';
  // checklist() (#600 M16 phase 5): the release checks a decision rests on, each with OK, Problem or Can't tell and its
  // own words. The decision page, its confirm step and the Stage draw the same list: a person's approval the change waits
  // for draws ⧗. cold test 9 B1: each row is the gate's record: its state (an accepted gate draws its own mark, never ✓,
  // and a gate this change's Stage does not run draws ○, cold test 17 B1), its words and what makes a failing one pass.
  // step: the ladder step the gates are on (<ladder>/<from>><to>). R11-03: the summary line above the rows is the served
  // step.gates of that step (pkg/facts, the one evaluation the ladder, the decision page, Delivery and Code read), drawn
  // through FactFig; nothing here counts the rows.
  import { G } from './kit.ts';
  import { TRI_TONE, stateOf, type Check } from '../data/verdict.ts';
  let { checks, step = '' }: { checks: Check[]; step?: string } = $props();
  const F = $derived(step ? fact('step.gates', { object: step }) : null);
</script>

{#if checks.length || step}<div class="checklist">{#if step}<p {...figAttrs('step.gates', step)} class="more" data-checks={F?.known ? String(F.total) : undefined}><FactFig f={F} /> on this step</p>{/if}<ul class="rows" aria-label="Gates">{#each checks as c, i (i + c.gate)}{@const st = stateOf(c)}<li data-check={c.gate} data-tri={c.tri} data-state={st} data-cause={c.cause} title={c.cause ? `Cause: ${c.cause}` : undefined}><span class="g g-{c.wait ? 'wait' : st === 'accepted' || st === 'none' ? 'unknown' : TRI_TONE[c.tri]}" aria-hidden="true">{c.wait ? '⧗' : st === 'accepted' ? G.unknown : st === 'none' ? G.pending : G[TRI_TONE[c.tri]]}</span> <span class="t1">{c.text}{#if c.remedy && st === 'fail'}<span class="more" data-check-remedy>{'. '}{c.remedy}.</span>{/if}</span></li>{/each}</ul></div>{/if}
