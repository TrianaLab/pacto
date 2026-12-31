<script lang="ts">
  // The builder line under the page header of every catalog page: the builder's work has a visible result. R11-36: it names
  // who made it in the one team wording (teamWords) and the section it was made in, never "Built from Your platform". The
  // section is a link wherever the trail above does not open it already: on a Build page the trail starts at Build (one
  // control per action per view), on Offerings it does not, so the line is the way there at every width
  import { teamWords } from '../../data/changeFlow.ts';
  import { nav, navKey, pathOf } from '../../ui.svelte.ts';
  let { owner }: { owner: string } = $props();
  const inBuild = $derived((void nav.hash, navKey(pathOf()) === 'build'));
</script>

<p class="builtby"><span class="g g-ok" aria-hidden="true">✓</span> Made by {teamWords(owner)} in {#if inBuild}Build{:else}<a href="#/build">Build</a>{/if}</p>
