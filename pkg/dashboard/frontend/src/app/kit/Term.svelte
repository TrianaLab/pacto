<script lang="ts">
  // term(): a glossary term in context; GlossTip shows its sentence on hover or focus.
  import { TERMS } from './kit.ts';
  let { k, text }: { k: string; text?: string } = $props();
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<dfn class="term" tabindex="0" data-term={k}>{text || TERMS[k][0]}</dfn>
