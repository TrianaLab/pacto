<script>
  // Now · live (#600 P37b): what moves through delivery across every Stage you can read,
  // on top of Home. The counts come from one server read (GET /api/delivery/inflight):
  // moving, held at a gate, Stages that stopped and the changes waiting on you; then the
  // newest moves. Without delivery, or with a read that failed, what moves is unknown and
  // the strip says so, never "nothing moves".
  import { untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { keepEqual } from '../lib/keepEqual.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import { deliveryChangeUrl, deliveryInboxUrl } from '../lib/router.ts';

  let { delivery = false, refreshTick = 0 } = $props();

  let now = $state.raw(null);
  let error = $state(null);
  let loaded = $state(false);
  async function load() {
    try {
      now = keepEqual(now, await api.deliveryInflight());
      error = null;
    } catch (e) {
      error = e;
    } finally {
      loaded = true;
    }
  }
  $effect(() => { void refreshTick; if (delivery) untrack(load); });
  const time = (iso) => (iso ? formatDateTime(iso).split(', ').at(-1) : '');
  const moveText = (m) => `${m.service}${m.toVersion ? ` ${m.toVersion}` : ''} → ${m.environment || m.stage}`;
</script>

<section class="card now" aria-labelledby="now-h" data-landmark="now-live" data-testid="now-live" data-live>
  <h2 id="now-h" class="t-subsection-title">Now <span class="t-meta">live</span></h2>
  {#if !delivery}
    <p class="t-meta">Delivery is not connected here, so what moves is unknown.</p>
  {:else if !loaded}
    <p class="t-meta" role="status">Reading what moves…</p>
  {:else if error && !now}
    <p class="t-meta" role="alert">What moves could not be read: {error.message || error}. It is unknown.</p>
  {:else}
    <p class="now-sum">
      <span><span class="g" aria-hidden="true">→</span> {formatCount(now.moving)} moving</span>
      <span><span class="g" aria-hidden="true">⧗</span> {formatCount(now.atGate)} at a gate</span>
      <span><span class="g g-warn" aria-hidden="true">▲</span> {formatCount(now.held)} held</span>
      {#if now.needYou}<a href={deliveryInboxUrl()}>{countOf(now.needYou, 'needs you', 'need you')}</a>{:else}<span>{formatCount(0)} need you</span>{/if}
    </p>
    {#if now.moves.length}
      <ul class="now-l">
        {#each now.moves as m (`${m.cluster}/${m.namespace}/${m.name}`)}
          <li><a href={deliveryChangeUrl(m.namespace, m.name)}><bdi>{moveText(m)}</bdi></a>{#if m.outcome && m.outcome !== 'Succeeded'}<span class="t-meta">{m.outcome.toLowerCase()}</span>{/if}{#if m.at}<time class="t-meta" datetime={m.at}>{time(m.at)}</time>{/if}</li>
        {/each}
      </ul>
    {:else}
      <p class="t-meta">Nothing moved in the last 24 hours.</p>
    {/if}
    {#if now.completeness === 'partial'}<p class="t-meta">Partial: Pacto could not read {(now.unreadable ?? []).join(', ') || 'every Stage'}, so more may move.</p>{/if}
    {#if error}<p class="t-meta" role="alert">The last refresh failed, so this may be out of date.</p>{/if}
    <a class="t-meta" href={deliveryInboxUrl()}>Open Delivery</a>
  {/if}
</section>

<style>
  .now { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .now h2, .now p { margin: 0; }
  .now-sum { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); align-items: baseline; }
  .g-warn { color: var(--c-warn); }
  .now-l { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  .now-l li { display: flex; justify-content: space-between; gap: var(--sp-2); padding-block: var(--sp-1); border-block-end: 1px solid var(--c-border); min-inline-size: 0; }
  .now-l a { overflow-wrap: anywhere; min-inline-size: 0; }
  @media (pointer: coarse) { .now a { display: inline-flex; align-items: center; min-block-size: 44px; } }
</style>
