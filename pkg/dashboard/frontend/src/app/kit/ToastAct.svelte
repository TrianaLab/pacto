<script lang="ts">
  // toastAct: the action just done, with Undo until it is sent. Every held action says the one window sentence (cold
  // test 13 B1): the server holds it and sends it when the window ends, whether the person stays or leaves
  // (kit/acting.ts windowed), counting down so the toast never reads a number the window has already passed. Cold test 14
  // M8: one verb for every held action, a discard or a backup as much as an approval: it takes effect when the window ends.
  import { undoAct } from './acting.ts';
  import { humanText } from './human.ts';
  let { msg: raw, id }: { msg: string; id: string } = $props();
  const msg = $derived(humanText(raw));
  let left = $state(10);
  $effect(() => {
    void raw;
    left = 10;
    const t = setInterval(() => (left = Math.max(0, left - 1)), 1000);
    return () => clearInterval(t);
  });
  // R4-19 (RC51): msg names what will happen, in the action's own imperative words (its plan's title): nothing is signed
  // yet, so the toast never says it happened (Approved by Alice) while Undo can still stop it
  // R9-39: an action already done in this browser (its words are past tense: "Removed the draft of pay.") holds nothing on a
  // server, so it never reads "Removed... in 4 s": it says it is done and how long Undo stays
  const local = $derived(/^[A-Z][a-z]+ed\b/.test(msg));
  const shown = $derived(local ? `${msg.replace(/\.?$/, '.')} ${left ? `Undo stays for ${left} s.` : ''}`.trim() : `${msg.replace(/\.$/, '')}: ${left ? `in ${left} s, even if you leave. Nothing is signed until then.` : 'sending it now.'}`);
</script>

<span class="toast-t">{shown}</span> <button type="button" class="btn sm" data-undo={id} onclick={undoAct}>Undo</button>
