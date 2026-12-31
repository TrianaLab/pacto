<script lang="ts">
  import { glyphOf } from '../data/states.ts';
  // sw(): a status word with its glyph (swTone); anything it does not know reads unknown. The glyph is
  // decoration, the word says it. children: a word that carries markup (a code, a button), in place of word.
  import type { Snippet } from 'svelte';
  import { swTone } from './kit.ts';
  let { status, word, title, children }: { status: string; word?: string; title?: string; children?: Snippet } = $props();
  const t = $derived(swTone(status));
</script>

<span class="stw" {title}><span class="g g-{t}" aria-hidden="true">{glyphOf(t)}</span>{#if children}{@render children()}{:else}{word || status}{/if}</span>
