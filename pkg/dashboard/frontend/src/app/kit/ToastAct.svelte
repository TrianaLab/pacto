<script lang="ts">
  // The mockup's toastAct: the action just done, with Undo until it is signed.
  import { undoAct } from './acting.ts';
  let { msg, id }: { msg: string; id: string } = $props();
</script>

{msg} <button type="button" class="btn sm" data-undo={id} onclick={undoAct}>Undo</button>
