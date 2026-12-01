<script lang="ts">
  // The mockup's audSaved(): the Audit log views you saved, in this browser.
  let { views }: { views: { n: string; h: string }[] } = $props();
</script>

{#if views.length}<nav class="chips aud-saved" aria-label="Saved views">{#each views as v (v.n)}<a class="chip" href={v.h}>{v.n}</a>{/each}</nav>{/if}
