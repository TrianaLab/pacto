<script lang="ts">
  // A decision's buttons (#600 M16 phase 13d): every act on an item, the primary (acts[0], Approve) last so it sits at the
  // end of the row, and filled only where it is the one next thing to do. The rail's Decide, Delivery's To decide and a
  // change's panel on the ladders draw them alike; the acting kit answers each data-act.
  let { acts, primary = true, sm = false }: { acts: [string, string][]; primary?: boolean; sm?: boolean } = $props();
</script>

{#each [...acts].reverse() as [a, l] (a)}<button type="button" class="btn" class:sm class:primary={primary && a === acts[0][0]} data-act={a}>{l}</button>{/each}
