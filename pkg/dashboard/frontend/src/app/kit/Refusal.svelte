<script lang="ts">
  // Refusal (flow audit B6): the one way a page shows a refusal. One plain cause and one next step, linked when it has an
  // address; a terminal command the refusal names, folded behind Code (V24, RC22). Never the code itself: it stays on data-code for tools.
  // A page that shows a Refusal disables its primary action while the refusal stands (pass the same refusal to it).
  //   r      the refusal (data/errors.ts refusalOf, or any { code, message, cli, subject } a route answers)
  //   tone   err (it stops the action, the default) or warn (a person may still go on, such as a low error budget)
  //   owner  the team that owns what was refused: a refusal of the person's role offers Ask for access to it (R12-12, D42)
  // Drawn by the one State (R12-12, RC60).
  import State from './State.svelte';
  import type { RefusalLike } from '../data/refusal.ts';
  let { r, tone = 'err', owner = '' }: { r: RefusalLike; tone?: 'err' | 'warn'; owner?: string } = $props();
</script>

<State state="refused" {r} {tone} {owner} />
