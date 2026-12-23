<script lang="ts">
  // contactLinks: an owner's contact points as real links (contactLink maps the ones a contract declares).
  let { links }: { links: { href?: string; label: string; title?: string }[] } = $props();
</script>

<!-- R6-40: each contact point is its own word (a space between the pills), never one run-together name to a screen reader -->
{#each links as l, i (i)}{i ? ' ' : ''}<a class="chipl" href={l.href} title={l.title} rel={l.href?.startsWith('mailto:') ? undefined : 'noopener'}>{l.label}</a>{/each}
