<script lang="ts">
  // The builder line under the page header of every catalog page: the builder's work has a visible result. R11-36: it names
  // who made it in the one team wording (teamWords) and the section it was made in, never "Built from Your platform".
  // cold test W8: one imported (the starter catalog Pacto ships, another installation's catalog) says where it came from,
  // never "made by team platform in Build"
  import { teamWords } from '../../data/changeFlow.ts';
  import { STARTER_CATALOG } from '../../data/flows/reads.ts';
  let { owner, from = [] }: { owner: string; from?: readonly string[] } = $props();
  const starter = $derived(from.some((c) => c.includes(STARTER_CATALOG)));
</script>

<p class="builtby"><span class="g g-ok" aria-hidden="true">✓</span> {#if starter}From the starter catalog Pacto ships, imported for {teamWords(owner)}{:else if from.length}Imported from {from.join(', ')} for {teamWords(owner)}{:else}Made by {teamWords(owner)} in <a href="#/build">Build</a>{/if}</p>
