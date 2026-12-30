<script lang="ts">
  // The ported dashboard (#600): the frame with the page for the address, fed by the data layer. Home (with its full-screen
  // map, ?full=1) draws in the overview section, every other page in the app section.
  import Frame from './Frame.svelte';
  import { ownFactScope } from './kit/scope.ts';
  import RenderView from './RenderView.svelte';
  import { nav } from './ui.svelte.ts';
  import { route, DRILL, movedTo, pathOf, noteVisit } from './router.ts';
  import Chunk from './kit/Chunk.svelte';
  import { frame, sharedMode } from './data/frame.svelte.ts';
  // the attention model loads beside the first load (TestFirstLoadBudget): the badge waits for it, as it waits for its read
  let A = $state<typeof import('./data/attention.svelte.ts')>();
  // its first read is part of the load: the busy signal holds until the badge's model has answered once
  void loading(import('./data/attention.svelte.ts').then((m) => { A = m; return gated ? undefined : m.refreshAttention(); }));
  import { fact } from './data/fact.svelte.ts';
  import { loading } from './data/core.ts';
  import { live } from '../lib/live.svelte.ts';
  // the sign-in screen draws only on a shared dashboard before sign-in: its chunk stays out of the first load's budget
  const SIGN_IN = () => import('./SignIn.svelte');
  import { session, hostSignsIn } from '../lib/session.svelte.ts';

  // a shared dashboard people sign in to shows only its sign-in screen until they do; a host that signs people in itself
  // (the browser demo) never gates
  const gated = $derived(!!session.data && sharedMode(session.data) && !!(session.data.login || session.data.tokenLogin) && !session.data.signedIn && !hostSignsIn());
  const res = $derived(route(nav.hash));
  // R14-27 (RC52): the query each page was left with, for the crumbs that lead back to it
  $effect(() => { if (res.kind === 'area') noteVisit(nav.hash); });
  // the one attention count: read again on every live tick and every address (Showing rides in it)
  $effect(() => { void live.tick; void nav.hash; if (!gated && A) void A.refreshAttention(); });
  // an old address says where it went (W29 W30, RC24): the notice stays on the page it landed on, until the address changes
  let moved = $state<{ from: string; to: string } | null>(null);
  const norm = (h: string) => { const q = new URLSearchParams(h.split('?')[1] ?? ''); q.sort(); return pathOf(h) + '?' + q; };
  $effect(() => {
    if (res.kind === 'redirect') { moved = movedTo(nav.hash) ? { from: nav.hash, to: res.to } : null; location.replace(res.to); }
    // R4-17 (RC52): the next address of any kind (another page, a filter, a tab) drops the notice; only the landing keeps it
    else if (moved && norm(nav.hash) !== norm(moved.to)) moved = null;
  });
  // the platform map's environment names, read once every page can name an environment the way it does (envName, U11);
  // loaded with the entity data, outside the first paint's chunk
  let named = false;
  $effect(() => { if (!gated && session.data && !named) { named = true; void import('./data/api/entity.ts').then((m) => m.platformOrder()); } });
  const overview = $derived(res.kind === 'area' && !res.route.seg.length);
  // the badge: the served To do of the reader's own teams (pkg/facts todo.view), the number Home's rail sums for them;
  // unknown (null) when a part could not be read, never the count of what answered
  const ownTodo = $derived(fact('todo.view', ownFactScope()));
  // a problem mark opens the drill over any page; Home draws its own with the fleet's findings
  const drill = $derived(!overview && !!new URLSearchParams(nav.hash.split('?')[1] || '').get('drill'));
</script>

{#snippet movedNote()}{#if moved}<p class="callout info" role="note" data-moved-from={moved.from}>The address <span class="mono">{moved.from}</span> is an old one, so Pacto opened the page that answers it now. <button type="button" class="linkb" onclick={() => (moved = null)}>Got it</button></p>{/if}{/snippet}
{#if gated}<Chunk load={SIGN_IN}>{#snippet children(S)}<S.default />{/snippet}</Chunk>{:else}
<Frame version={frame.version} user={frame.user} level={frame.level} attention={frame.unreachable || ownTodo?.state !== 'known' || !A || A.badge()?.viewOnly ? null : ownTodo} attLabel={A?.badge()?.label ?? ''} attChange={A?.att.change ?? ''} sources={frame.sources} {overview}>
  {#snippet home()}{#if overview}{@render movedNote()}<RenderView {res} />{/if}{/snippet}
  {#snippet children()}{#if !overview}{@render movedNote()}<RenderView {res} />{#if drill}<Chunk load={DRILL}>{#snippet children(D)}<D.default />{/snippet}</Chunk>{/if}{/if}{/snippet}
</Frame>
{/if}
