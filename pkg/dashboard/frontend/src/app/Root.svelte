<script lang="ts">
  // The ported dashboard (#600): the mockup's frame with the page for the address, fed by the data layer. Home and the
  // full-screen map draw in the overview section, every other page in the app section, as the mockup's renderView does.
  import Frame from './Frame.svelte';
  import RenderView from './RenderView.svelte';
  import { nav } from './ui.svelte.ts';
  import { route, DRILL } from './router.ts';
  import { frame } from './data/frame.svelte.ts';
  import { poll, setPaused } from './data/live.svelte.ts';

  const res = $derived(route(nav.hash));
  $effect(() => {
    if (res.kind === 'redirect') location.replace(res.to);
  });
  const overview = $derived(res.kind === 'area' && (res.route.seg[0] ?? 'graph') === 'graph');
  // a problem mark opens the drill over any page; Home draws its own with the fleet's findings
  const drill = $derived(!overview && !!new URLSearchParams(nav.hash.split('?')[1] || '').get('drill'));
</script>

<Frame version={frame.version} user={frame.user} level={frame.level} portal={frame.portal} attention={frame.attention} inbox={frame.inbox} sources={frame.sources} bind:paused={() => poll.paused, setPaused} {overview}>
  {#snippet home()}{#if overview}<RenderView {res} />{/if}{/snippet}
  {#snippet children()}{#if !overview}<RenderView {res} />{#if drill}{#await DRILL() then D}<D.default />{/await}{/if}{/if}{/snippet}
</Frame>
