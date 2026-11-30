<script lang="ts">
  // The mockup's tabs(): sections of one page as links; the current one carries aria-current.
  let { items, cur }: { items: [label: string, href: string, count: string | number | null | undefined, key: string][]; cur: string } = $props();
</script>

<nav class="tabs" aria-label="Sections of this page">{#each items as [l, h, c, k], i (i)}<a href={h} aria-current={k === cur ? 'page' : undefined}>{l}{#if c != null}<span class="c">{c}</span>{/if}</a>{/each}</nav>
