<script lang="ts">
  // The Pager's markup for a list the server pages by cursor (frontend-05): what this page holds, newer and older. newer:
  // a newer page exists (the address holds a cursor); older: the cursor of the next older page, empty at the oldest.
  let { k, text, label, newer, older, go }: { k: string; text: string; label: string; newer: boolean; older: string; go: (cursor: string) => void } = $props();
</script>

{#if newer || older}<div class="pager" data-key={k}><span>{text}</span><span class="sp" role="navigation" aria-label="{label} pages"><button type="button" data-pager={k} data-step="prev" disabled={!newer} aria-label="Newer {label}" onclick={() => go('')}>‹</button><button type="button" data-pager={k} data-step="next" disabled={!older} aria-label="Older {label}" onclick={() => go(older)}>›</button></span></div>{/if}
