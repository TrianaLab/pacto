<script lang="ts">
  // A decision's buttons (#600 M16 phase 13d): every act on an item, the primary (acts[0], Approve) last so it sits at the
  // end of the row, and filled only where it is the one next thing to do. The rail's Decide, Delivery's To decide and a
  // change's panel on the ladders draw them alike; the acting kit answers each data-act.
  // R10 R9-05 (RC02): each is decided before it is pressed (kit/acting.ts actMay, the one permission result): a refused act
  // is disabled, never filled, and the row says once why, who can act and the ask (WhoCan). ref: the object the item acts
  // on (R13-01: the server reads its owner).
  import { actMay, when, type ObjRef } from './acting.ts';
  import Act from './Act.svelte';
  import WhoCan from './WhoCan.svelte';
  // phase, by: the item's state, so an act that no longer applies (Approve and Reject on a decision already approved) is
  // not drawn beside a reason that someone else may decide it
  let { acts, primary = true, sm = false, ref, phase = '', by = '' }: { acts: [string, string][]; primary?: boolean; sm?: boolean; ref: ObjRef | null; phase?: string; by?: string } = $props();
  const may = $derived(new Map(acts.map(([a]) => [a, actMay(a, ref, { phase, by })])));
  // the first act refused (and drawn): the row says its reason once; a loading act is busy and says nothing here (RC85)
  const off = $derived(acts.map(([a]) => when(may.get(a)!, { loading: null, allowed: null, refused: (r) => (r.hidden ? null : r) })).find((r) => r !== null) ?? null);
  const why = $props.id();
</script>

<!-- each act is the one action component (kit/Act, act form): its answer is actMay's; the row says the reason once -->
{#each [...acts].reverse() as [a, l] (a)}{@const m = may.get(a)!}<Act action={{ act: a, ref, phase, by }} class="btn{sm ? ' sm' : ''}{primary && a === acts[0][0] && when(m, { loading: false, allowed: true, refused: false }) ? ' primary' : ''}" whyId={why} whyShared>{l}</Act>{/each}{#if off}<span class="more" id={why} data-act-why data-act-denied={off.ask}>{off.why}{#if off.who}{' '}<WhoCan owner={off.who} what={acts[0][1].toLowerCase()} bare />{/if}</span>{/if}
