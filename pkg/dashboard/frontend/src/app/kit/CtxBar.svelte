<script lang="ts">
  // The mockup's ctxBar(): no implicit context. Only an explicit filter in the address (?ctx=) filters a page, and then
  // the page says so with a chip at its top; pinned marks (?pin=) list beside it. A detail page shows none: the page
  // itself is the selection. Place it after the page's tabs, purpose line or header.
  import { nav } from '../ui.svelte.ts';
  import { q, withQ, pathOf } from './kit.ts';
  import { routeEntity, pins as pinsOf } from './selection.ts';
  const s = $derived((nav.hash, q().get('ctx')));
  const pins = $derived((nav.hash, pinsOf()));
  const show = $derived((nav.hash, (!!s || pins.length > 0) && !routeEntity()));
  const n = $derived(s ? s.slice(s.indexOf(':') + 1) : '');
  const name = (x: string) => x.split(':').slice(1).join(':');
</script>

{#if show}<p class="fbar" role="status">{#if s}<span>Showing <b><bdi>{n}</bdi></b></span><a class="fchip" href={withQ(pathOf(), { ctx: '' })} aria-label="Clear the {n} filter">✕ clear</a>{/if}{#if pins.length}<span>Pinned</span>{#each pins as x (x)}<a class="fchip" href={withQ(pathOf(), { pin: pins.filter((y) => y !== x).join(',') })} aria-label="Unpin {name(x)}">{name(x)} ✕</a>{/each}{/if}</p>{/if}
