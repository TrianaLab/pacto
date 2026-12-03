<script lang="ts">
  // The mockup's drawer(): a side panel whose open state is the address; closing goes to closeHref.
  import type { Snippet } from 'svelte';
  let { title, closeHref, children, foot }: { title: string; closeHref: string; children: Snippet; foot: Snippet } = $props();
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="drawer-bg" data-close={closeHref} onclick={() => (location.hash = closeHref)}></div><div class="drawer" role="dialog" aria-modal="true" aria-label={title}><header><h2>{title}</h2><a class="icon-btn" href={closeHref} aria-label="Close">✕</a></header><div class="body">{@render children()}</div><footer>{@render foot()}</footer></div>
