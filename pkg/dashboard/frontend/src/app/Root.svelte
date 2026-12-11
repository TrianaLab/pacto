<script lang="ts">
  // The ported dashboard (#600): the frame with the page for the address, fed by the data layer. Home and the
  // full-screen map draw in the overview section, every other page in the app section.
  import Frame from './Frame.svelte';
  import RenderView from './RenderView.svelte';
  import { nav } from './ui.svelte.ts';
  import { route, DRILL } from './router.ts';
  import { frame } from './data/frame.svelte.ts';
  import { attention, refreshAttention } from './data/attention.svelte.ts';
  import { live } from '../lib/live.svelte.ts';
  import { poll, setPaused } from './data/live.svelte.ts';
  import SignIn from './SignIn.svelte';
  import { session, hostSignsIn } from '../lib/session.svelte.ts';

  // a shared dashboard people sign in to shows only its sign-in screen until they do; a host that signs people in itself
  // (the browser demo) never gates
  const gated = $derived(!!session.data && session.data.mode === 'shared' && !!(session.data.login || session.data.tokenLogin) && !session.data.signedIn && !hostSignsIn());
  const res = $derived(route(nav.hash));
  // the one attention count: read again on every live tick and every address (Showing rides in it)
  $effect(() => { void live.tick; void nav.hash; if (!gated) void refreshAttention(); });
  $effect(() => {
    if (res.kind === 'redirect') location.replace(res.to);
  });
  const overview = $derived(res.kind === 'area' && (res.route.seg[0] ?? 'graph') === 'graph');
  // a problem mark opens the drill over any page; Home draws its own with the fleet's findings
  const drill = $derived(!overview && !!new URLSearchParams(nav.hash.split('?')[1] || '').get('drill'));
</script>

{#if gated}<SignIn />{:else}
<Frame version={frame.version} user={frame.user} level={frame.level} portal={frame.portal} attention={frame.unreachable ? null : attention()?.total ?? null} attLabel={attention()?.label ?? ''} inbox={frame.inbox} sources={frame.sources} bind:paused={() => poll.paused, setPaused} {overview}>
  {#snippet home()}{#if overview}<RenderView {res} />{/if}{/snippet}
  {#snippet children()}{#if !overview}<RenderView {res} />{#if drill}{#await DRILL() then D}<D.default />{/await}{/if}{/if}{/snippet}
</Frame>
{/if}
