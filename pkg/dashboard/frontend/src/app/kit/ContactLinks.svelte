<script lang="ts">
  // The mockup's contactLinks: an owner's contact points as real links (contactLink maps the ones a contract declares).
  let { links }: { links: { href?: string; label: string; title?: string }[] } = $props();
</script>

{#each links as l, i (i)}<a class="chipl" href={l.href} title={l.title} rel={l.href?.startsWith('mailto:') ? undefined : 'noopener'}>{l.label}</a>{/each}
