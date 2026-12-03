<script lang="ts">
  // The mockup's renderDrill runs on every page: ?drill=<cause>:<service>[:…] opens the drill over whatever page the mark
  // sits on. Home draws its own (it already holds the fleet's attention list); every other page reads the attention
  // items of the drill's service, then draws the same drill. A service Pacto cannot read leaves the drill to say so.
  import { nav } from './ui.svelte.ts';
  import { api } from '../lib/api.ts';
  import { cached } from './data/core.ts';
  import { loadDrill } from './router.ts';

  const key = $derived((nav.hash, new URLSearchParams(location.hash.split('?')[1] || '').get('drill') || ''));
  const svc = $derived(key.split(':')[1] || '');
  const read = $derived(key ? Promise.all([loadDrill(), svc ? cached(`drill:att:${svc}`, () => api.fleetAttention({ service: svc, limit: 500 })).then((a) => a.items ?? []).catch(() => []) : Promise.resolve([])]) : null);
</script>

{#if read}{#await read then [RD, items]}<RD.default {items} />{/await}{/if}
