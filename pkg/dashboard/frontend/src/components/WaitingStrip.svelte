<script>
  // "Waiting for you" (amendment 26g): on top of Home whatever the Showing filter says.
  // The held changes your teams may answer and the problems on your teams' services, read
  // with who you are and never with the filter. Home showing your teams lists them in full
  // under the same title, so this strip stands in only while Home shows something else.
  // A read that fails says so: what it could not read is unknown, never "nothing waits".
  import { keepEqual } from '../lib/keepEqual.ts';
  import { untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { scope, myTeams, teamNames, heldFor } from '../lib/scope.svelte.ts';
  import { countOf } from '../lib/format.ts';
  import { deliveryChangeUrl, deliveryInboxUrl, fleetOverviewUrl } from '../lib/router.ts';

  let { delivery = false, refreshTick = 0 } = $props();

  const SHOWN = 3;
  let held = $state.raw([]);
  let mine = $state(0);
  let unread = $state([]);
  let loaded = $state(false);

  async function load() {
    const [h, a] = await Promise.allSettled([
      () => (delivery ? api.deliveryInbox({ limit: 50 }) : null),
      () => (myTeams() ? api.fleetAttention({ scope: 'teams', limit: 1 }) : null),
    ].map((read) => Promise.resolve().then(read)));
    held = keepEqual(held, h.status === 'fulfilled' ? (h.value?.held ?? []) : []);
    const sev = a.status === 'fulfilled' ? a.value?.severities : null;
    mine = sev ? sev.errors + sev.warnings : 0;
    unread = [h.status === 'rejected' && 'the delivery inbox', a.status === 'rejected' && 'the problems on your teams’ services'].filter(Boolean);
    loaded = true;
  }
  $effect(() => { void refreshTick; void scope.me; untrack(load); });

  const names = $derived(teamNames((scope.me?.teams ?? []).map((t) => t.ownerKey)));
  const decisions = $derived(heldFor(held, names));
  const total = $derived(decisions.length + (mine ? 1 : 0));
  const anyone = $derived(names.size > 0);
</script>

<section class="wfy" aria-labelledby="wfy-h" data-landmark="waiting" data-testid="waiting-for-you">
  <h2 id="wfy-h" class="t-label">Waiting for you {#if loaded && anyone}<span class="t-meta" data-nofilter>{total}</span>{/if}</h2>
  {#if !loaded}
    <p class="t-meta" role="status">Reading what waits for you…</p>
  {:else if !anyone}
    <p class="t-meta">{scope.me?.signedIn ? 'No contract or owner policy names you or your team yet, so nothing is routed to you.' : 'Nobody is signed in, so Pacto cannot tell what waits for you.'}</p>
  {:else}
    <ul class="wfy-l">
      {#each decisions.slice(0, SHOWN) as d (`${d.namespace}/${d.name}`)}
        <li><a href={deliveryChangeUrl(d.namespace, d.name)}><bdi>{d.service || d.name}</bdi> {d.toVersion ? `${d.toVersion} ` : ''}to {d.stage} waits for your decision</a></li>
      {/each}
      {#if decisions.length > SHOWN}<li><a href={deliveryInboxUrl()}>{countOf(decisions.length - SHOWN, 'more decision')}</a></li>{/if}
      {#if mine}<li><a href={fleetOverviewUrl()}>{countOf(mine, 'problem')} on your teams’ services</a></li>{/if}
    </ul>
    {#if !total && !unread.length}<p class="t-meta">Nothing waits for you.</p>{/if}
    {#if unread.length}<p class="t-meta" role="alert">Pacto could not read {unread.join(' or ')}; what waits there is unknown.</p>{/if}
  {/if}
</section>

<style>
  .wfy { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-inline-start: 3px solid var(--c-accent); border-radius: var(--radius-md); background: var(--c-surface); }
  .wfy h2, .wfy p { margin: 0; }
  .wfy-l { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  .wfy-l a { overflow-wrap: anywhere; }
  .wfy-l:empty { display: none; }
  @media (pointer: coarse) { .wfy-l a { display: inline-flex; align-items: center; min-block-size: 44px; } }
</style>
