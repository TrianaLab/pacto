<script lang="ts">
  // The mockup's sw(): a status word with its glyph (swTone); anything it does not know reads unknown. The glyph is
  // decoration, the word says it.
  import { G, swTone } from './kit.ts';
  let { status, word, title }: { status: string; word?: string; title?: string } = $props();
  const t = $derived(swTone(status));
</script>

<span class="stw" {title}><span class="g g-{t}" aria-hidden="true">{G[t]}</span>{word || status}</span>
