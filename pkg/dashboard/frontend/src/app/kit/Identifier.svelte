<script lang="ts">
  // identifier(): the one way a digest, a reference, an id or a command is drawn (maintainer finding 2026-12-29: the chain
  // view's digests ran out of their cards and a title broke as "mfa-service@sha25 / 6:2ba7…"). The value sits on one line
  // inside its box, never wraps and never breaks inside itself; when it does not fit, its middle gives way to an ellipsis
  // and its head and its last characters stay (sha256:a4877853…5a12ab), and a copy button copies it whole.
  // identifier.arch.test.ts fails any markup that draws a digest or reference outside this component.
  // R14-14 (RC96): one string. What is drawn, read aloud, shown on hover and copied is full, character for character: the
  // middle is shortened by the layout (the head's ellipsis), never by a second string. shown is only a label for a value
  // that is a link or a reference ('CI run', 'artifact'): a shortened copy of full is ignored, so no caller can make the
  // drawn text and the copied text disagree.
  // why: the form's validation result (kit/validation.ts) when the value is built from input that does not hold yet: Copy
  // is then disabled with that reason beside it, so a broken command is never copied (unified audit round 1, U05).
  // cls: a class on the value itself (a page's hook reads the full value from its text).
  import { copyText } from '../ui.svelte.ts';
  let { full, shown, why = '', cls = '' }: { full: string; shown?: string; why?: string; cls?: string } = $props();
  const id = $props.id();
  const label = $derived(shown && !isCut(shown, full) ? shown : '');
  // the tail that always shows: a digest's last 6 hex digits, a longer value's last 8 characters
  const at = $derived(full.length <= 20 ? full.length : full.length - (/^sha256:/.test(full) ? 6 : 8));
  const copy = (e: Event) => { e.preventDefault(); void copyText(full, 'Copied ' + (full.length > 60 ? full.slice(0, 57) + '…' : full)); };
</script>

<script module lang="ts">
  // isCut: shown is a shortened copy of full (its start, or its start and end around an ellipsis)
  export const isCut = (shown: string, full: string): boolean => { const s = shown.replace(/[….]+/g, '\u0000'); return s.split('\u0000').filter(Boolean).every((p) => full.includes(p)); };
</script>

<!-- the value itself is code (a command, a digest, a reference): the copy lints read it as code, never as prose -->
<span class="cp idf">{#if label}<span class="mono idf-v" title={full}><span class="idf-h">{label}</span></span>{:else}<code class="mono idf-v {cls}" title={full}><span class="idf-h">{full.slice(0, at)}</span>{#if at < full.length}<span class="idf-t">{full.slice(at)}</span>{/if}</code>{/if}<button type="button" class="cpb" data-copy={full} aria-label="Copy {label ? `${label}: ` : ''}{full}" disabled={!!why} aria-describedby={why ? id : undefined} onclick={copy}>⧉</button>{#if why}<span class="more" {id} data-act-why>{why}</span>{/if}</span>
