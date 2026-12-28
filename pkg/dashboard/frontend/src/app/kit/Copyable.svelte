<script lang="ts">
  // copyable(): a value in mono with its full text in the title and a copy button. why: the form's validation result
  // (kit/validation.ts) when the value is built from input that does not hold yet: Copy is then disabled with that reason
  // beside it, so a broken command is never copied (unified audit round 1, U05).
  // R14-14 (RC96): one string. What is drawn, read aloud, shown on hover and copied is full, character for character (the
  // full digest, the command's own spacing): a long value is shortened by the layout (the ellipsis of .cp .mono), never by
  // a second string. shown is only a label for a value that is a link or a reference ('CI run', 'artifact'): a shortened
  // copy of full is ignored, so no caller can make the drawn text and the copied text disagree.
  import { copyText } from '../ui.svelte.ts';
  let { full, shown, why = '' }: { full: string; shown?: string; why?: string } = $props();
  const id = $props.id();
  const label = $derived(shown && !isCut(shown, full) ? shown : '');
  const copy = (e: Event) => { e.preventDefault(); void copyText(full, 'Copied ' + (full.length > 60 ? full.slice(0, 57) + '…' : full)); };
</script>

<script module lang="ts">
  // isCut: shown is a shortened copy of full (its start, or its start and end around an ellipsis)
  export const isCut = (shown: string, full: string): boolean => { const s = shown.replace(/[….]+/g, '\u0000'); return s.split('\u0000').filter(Boolean).every((p) => full.includes(p)); };
</script>

<!-- the value itself is code (a command, a digest, a reference): the copy lints read it as code, never as prose -->
<span class="cp">{#if label}<span class="mono" title={full}>{label}</span>{:else}<code class="mono" title={full}>{full}</code>{/if}<button type="button" class="cpb" data-copy={full} aria-label="Copy {label ? `${label}: ` : ''}{full}" disabled={!!why} aria-describedby={why ? id : undefined} onclick={copy}>⧉</button>{#if why}<span class="more" {id} data-act-why>{why}</span>{/if}</span>
