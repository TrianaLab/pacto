<script lang="ts">
  // toastAct: the action just done, with Undo until it is signed. A decision that says when it starts ("starting in
  // 10 s") counts down to it, so the toast never reads a number the window has already passed.
  import { undoAct } from './acting.ts';
  let { msg, id }: { msg: string; id: string } = $props();
  let left = $state(10);
  $effect(() => {
    void msg;
    left = 10;
    const t = setInterval(() => (left = Math.max(0, left - 1)), 1000);
    return () => clearInterval(t);
  });
  const shown = $derived(msg.replace(/ in 10 s(\.?)$/, left ? ` in ${left} s$1` : ' now$1'));
</script>

{shown} <button type="button" class="btn sm" data-undo={id} onclick={undoAct}>Undo</button>
