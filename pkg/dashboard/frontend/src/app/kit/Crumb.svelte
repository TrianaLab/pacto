<script lang="ts">
  // The mockup's crumb(): Home, then each part; a part without a link is the current page.
  let { parts }: { parts: [label: string, href?: string][] } = $props();
</script>

<nav class="crumb" aria-label="Breadcrumbs"><a href="#/">Home</a>{#each parts as [l, h], i (i)}<span aria-hidden="true">›</span>{#if h}<a href={h}>{l}</a>{:else}<span aria-current="page">{l}</span>{/if}{/each}</nav>
