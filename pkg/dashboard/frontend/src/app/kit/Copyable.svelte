<script lang="ts">
  // copyable(): a value in mono with its full text in the title and a copy button. why: the form's validation result
  // (kit/validation.ts) when the value is built from input that does not hold yet: Copy is then disabled with that reason
  // beside it, so a broken command is never copied (unified audit round 1, U05).
  import { copyText } from '../ui.svelte.ts';
  let { full, shown, why = '' }: { full: string; shown?: string; why?: string } = $props();
  const id = $props.id();
  const copy = (e: Event) => { e.preventDefault(); void copyText(full, 'Copied ' + (full.length > 60 ? full.slice(0, 57) + '…' : full)); };
</script>

<span class="cp"><span class="mono" title={full}>{shown ?? full}</span><button type="button" class="cpb" data-copy={full} aria-label="Copy {full}" disabled={!!why} aria-describedby={why ? id : undefined} onclick={copy}>⧉</button>{#if why}<span class="more" {id} data-act-why>{why}</span>{/if}</span>
