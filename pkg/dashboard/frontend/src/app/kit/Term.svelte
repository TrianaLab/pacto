<script lang="ts">
  // The mockup's term(): a glossary term in context; GlossTip shows its sentence on hover or focus.
  import { GLOSS } from './kit.ts';
  let { k, text }: { k: string; text?: string } = $props();
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<dfn class="term" tabindex="0" data-term={k}>{text || GLOSS[k][0]}</dfn>
