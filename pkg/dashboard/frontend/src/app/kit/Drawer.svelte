<script lang="ts">
  // drawer() (frontend-15): a side panel whose open state is the address. Closing goes to closeHref: the ✕,
  // a Cancel in the foot, or the backdrop, which the Frame closes through its data-close (one hash write).
  // hint: the title's tooltip (a run record's id); foot: the actions, when the drawer has some.
  import type { Snippet } from 'svelte';
  import { modal } from './modal.ts';
  let { title, closeHref, hint, children, foot }: { title: string; closeHref: string; hint?: string; children: Snippet; foot?: Snippet } = $props();
  // R13-20 (RC39): a drawer opens at its title, never scrolled past it: its body starts at the top and focus lands on the
  // title (without moving the page), each time it opens on another subject
  let h2 = $state<HTMLElement>(), body = $state<HTMLElement>();
  $effect(() => { void title; if (body) body.scrollTop = 0; h2?.focus({ preventScroll: true }); });
</script>

<div class="drawer-bg" data-close={closeHref}></div><div class="drawer" role="dialog" aria-modal="true" use:modal aria-label={title}><header><h2 title={hint} tabindex="-1" bind:this={h2}>{title}</h2><a class="icon-btn" href={closeHref} aria-label="Close">✕</a></header><div class="body" bind:this={body}>{@render children()}</div>{#if foot}<footer>{@render foot()}</footer>{/if}</div>
