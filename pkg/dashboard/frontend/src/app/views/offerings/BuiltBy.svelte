<script lang="ts">
  // The builder line under the page header of every catalog page: the builder's work has a visible result. R11-36: it names
  // who made it in the one team wording (teamWords) and the section it was made in, never "Built from Your platform". The
  // section is named, not linked: the trail above already opens Build, and one view draws one control per action
  import { teamWords } from '../../data/changeFlow.ts';
  let { owner }: { owner: string } = $props();
</script>

<p class="builtby"><span class="g g-ok" aria-hidden="true">✓</span> Made by {teamWords(owner)} in Build</p>
