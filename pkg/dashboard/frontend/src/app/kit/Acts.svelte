<script lang="ts">
  // A decision's buttons (#600 M16 phase 13d): every act on an item, the primary (acts[0], Approve) last so it sits at the
  // end of the row, and filled only where it is the one next thing to do. The rail's Decide, Delivery's To decide and a
  // change's panel on the ladders draw them alike; the acting kit answers each data-act.
  // R10 R9-05 (RC02): each is decided before it is pressed (kit/acting.ts actMay, the one permission result): a refused act
  // is disabled, never filled, and the row says once why, who can act and the ask (WhoCan). owner: the team the item's
  // plan names, when the row knows it.
  import { actMay } from './acting.ts';
  import WhoCan from './WhoCan.svelte';
  let { acts, primary = true, sm = false, owner = '' }: { acts: [string, string][]; primary?: boolean; sm?: boolean; owner?: string } = $props();
  const may = $derived(new Map(acts.map(([a]) => [a, actMay(a, owner)])));
  const off = $derived(acts.map(([a]) => may.get(a)!).find((m) => !m.allowed));
  const why = $props.id();
</script>

{#each [...acts].reverse() as [a, l] (a)}{@const m = may.get(a)!}<button type="button" class="btn" class:sm class:primary={primary && a === acts[0][0] && m.allowed} data-act={a} data-act-owner={owner || undefined} disabled={!m.allowed} aria-describedby={m.allowed ? undefined : why}>{l}</button>{/each}{#if off}<span class="more" id={why} data-act-why data-act-denied={off.ask}>{off.why}{#if off.who}{' '}<WhoCan owner={off.who} what={acts[0][1].toLowerCase()} bare />{/if}</span>{/if}
