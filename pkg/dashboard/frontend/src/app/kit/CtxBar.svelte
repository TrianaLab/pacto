<script lang="ts">
  // ctxBar(): no implicit context. Only an explicit filter in the address (?ctx=) filters a page, and then
  // the page says so with a chip at its top. A detail page shows none: the page itself is the selection. Place it after the page's tabs, purpose line or header.
  import { nav } from '../ui.svelte.ts';
  import { q, withQ, pathOf } from './kit.ts';
  import { routeEntity } from './selection.ts';
  const s = $derived((nav.hash, q().get('ctx')));
  const show = $derived((nav.hash, !!s && !routeEntity()));
  const n = $derived(s ? s.slice(s.indexOf(':') + 1) : '');
</script>

{#if show}<p class="fbar" role="status"><span>Showing <b><bdi>{n}</bdi></b></span><a class="fchip" href={withQ(pathOf(), { ctx: '' })} aria-label="Clear the {n} filter">✕ clear</a></p>{/if}
