<script lang="ts">
  // The mockup's drawer() (frontend-15): a side panel whose open state is the address. Closing goes to closeHref: the ✕,
  // a Cancel in the foot, or the backdrop, which the Frame closes through its data-close (one hash write).
  // hint: the title's tooltip (a run record's id); foot: the actions, when the drawer has some.
  import type { Snippet } from 'svelte';
  let { title, closeHref, hint, children, foot }: { title: string; closeHref: string; hint?: string; children: Snippet; foot?: Snippet } = $props();
</script>

<div class="drawer-bg" data-close={closeHref}></div><div class="drawer" role="dialog" aria-modal="true" aria-label={title}><header><h2 title={hint}>{title}</h2><a class="icon-btn" href={closeHref} aria-label="Close">✕</a></header><div class="body">{@render children()}</div>{#if foot}<footer>{@render foot()}</footer>{/if}</div>
