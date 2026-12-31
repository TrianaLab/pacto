<script lang="ts">
  import { glyphOf, toneOf, wordOf } from '../data/states.ts';
  import { figAttrs } from '../data/figures.ts';
  // checklist() (#600 M16 phase 5): the release checks a decision rests on, each with OK, Problem or Can't tell and its
  // own words. The decision page, its confirm step and the Stage draw the same list (data/verdict.ts changeGates): a
  // person's approval the change waits for draws ⧗. count: the step's checks under the one count rule (checkCount), said
  // above the list when the page knows the step and no list is drawn: one summary line, counted from the list it sits
  // over, so it never says 6 checks above a list of 7 (cold test 11 C6). cold test 9 B1: each row is the gate's record: its state (an accepted gate
  // draws its own mark, never ✓, and a gate this change's Stage does not run draws ○, cold test 17 B1), its words and what makes a failing one pass; the summary line says the same (gatesSaid).
    import { triTone, gatesWords, stepChecks, type Check, type CheckCount } from '../data/verdict.ts';
  import FactFig from './FactFig.svelte';
  // step: <service>/<environment>, the step the list is of: its summary is the server's (pkg/facts step.*, R11 item 1/13),
  // never a count of the rows below; a list with no step (a confirm step's own list) draws its rows with no figure
  let { checks, count, step }: { checks: Check[]; count?: CheckCount; step?: string } = $props();
  const SF = $derived(step ? stepChecks(step.slice(0, step.indexOf('/')), step.slice(step.indexOf('/') + 1)) : null);
</script>

{#if checks.length || count}<div class="checklist">{#if SF}<p {...figAttrs('step.checks', step)} class="more" data-checks={SF.checks.state === 'known' ? String(SF.checks.total) : undefined} data-gates-said=""><span class="visually-hidden"><FactFig f={SF.checks} /></span>{gatesWords(SF)}</p>{:else if count}<p {...figAttrs('ladder.checks')} class="more" data-checks={count.text}><span class="visually-hidden"><FactFig f={count.all} /></span>{count.said}</p>{/if}<ul class="rows" aria-label="Gates">{#each checks as c, i (i + c.gate)}{@const st = c.state ?? 'unknown'}<li data-check={c.gate} data-tri={c.tri} data-kind={c.kind} data-state={st} data-cause={c.cause} title={c.cause ? `Cause: ${c.cause}` : undefined}><span class="g g-{c.wait ? 'wait' : toneOf('checkRow.state', st, '') || triTone(c.tri)}" aria-hidden="true">{c.wait ? '⧗' : wordOf('checkRow.state', st) || glyphOf(triTone(c.tri))}</span> <span class="t1">{c.text}{#if c.reasons?.length}, because:<ul class="rows" data-check-reasons={c.reasons.length}>{#each c.reasons as r (r)}<li><span class="t1">{r}</span></li>{/each}</ul>{/if}{#if c.remedy && st === 'fail'}<span class="more" data-check-remedy>{'. '}{c.remedy}.</span>{/if}</span></li>{/each}</ul></div>{/if}
