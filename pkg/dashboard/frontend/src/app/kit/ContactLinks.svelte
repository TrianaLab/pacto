<script lang="ts">
  // contactLinks: an owner's contact points as real links (contactLink maps the ones a contract declares).
  let { links }: { links: { href?: string; label: string; title?: string }[] } = $props();
  // R8-36: one link per address, and two that share a label ("Docs Docs") are told apart by the host they open
  const host = (h?: string) => { try { return h ? new URL(h).host : ''; } catch { return ''; } };
  const shown = $derived.by(() => {
    const one = links.filter((l, i) => !l.href || links.findIndex((x) => x.href === l.href) === i);
    return one.map((l) => (one.filter((x) => x.label === l.label).length > 1 && host(l.href) ? { ...l, label: `${l.label} (${host(l.href)})` } : l));
  });
</script>

<!-- R6-40: each contact point is its own word (a space between the pills), never one run-together name to a screen reader -->
<!-- R13-25 (RC52): a contact point with no address (a chat or on-call name with no link) reads as text, never link styling with no href -->
{#each shown as l, i (i)}{i ? ' ' : ''}{#if l.href}<a class="chipl" href={l.href} title={l.title} rel={l.href.startsWith('mailto:') ? undefined : 'noopener'}>{l.label}</a>{:else}<span class="chip" title={l.title}>{l.label}</span>{/if}{/each}
