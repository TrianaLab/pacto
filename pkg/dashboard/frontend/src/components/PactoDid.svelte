<script>
  // What Pacto did for you, last 24 hours (#600 P37b): the run records of the last day
  // in words, from the stats repository (GET /api/stats narrowed to the last 24 hours).
  // Run records are unsigned statistics; no record, or no repository, is unknown, never
  // "nothing happened".
  import { untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { keepEqual } from '../lib/keepEqual.ts';
  import { countOf } from '../lib/format.ts';
  import { metricsUrl } from '../lib/router.ts';

  // query narrows the records (an entity page: its team's, scope=teams); across names
  // whose records they are, so a page about one service never passes a team's off as its own.
  let { stats = false, refreshTick = 0, max = 4, query = null, across = '' } = $props();

  let answer = $state.raw(null);
  let error = $state(null);
  let loaded = $state(false);
  async function load() {
    try {
      const since = new Date(Date.now() - 24 * 3600 * 1000).toISOString();
      answer = keepEqual(answer, await api.stats({ window: '7d', since, ...(query ?? {}) }));
      error = null;
    } catch (e) {
      error = e;
    } finally {
      loaded = true;
    }
  }
  const asked = $derived(JSON.stringify(query));
  $effect(() => { void refreshTick; void asked; if (stats) untrack(load); });

  const t = $derived(answer?.totals ?? null);
  const operations = $derived((t?.environments ?? []).reduce((n, e) => n + e.operations, 0));
  // A gate verdict exists only where a CI run judged a change (changes > 0).
  const rows = $derived([
    t?.changes && t.gates.clear ? `${countOf(t.gates.clear, 'change')} went through the gate` : '',
    t?.changes && t.gates.blocked ? `${countOf(t.gates.blocked, 'change')} stopped at a gate` : '',
    t?.changes && t.breakingCaught.distinct ? `${countOf(t.breakingCaught.distinct, 'breaking change')} caught before shipping` : '',
    t?.changes && t.consumersProtected.count ? `${countOf(t.consumersProtected.count, 'consumer')} kept from a breaking change` : '',
    operations ? `${countOf(operations, 'delivery operation')} recorded` : '',
  ].filter(Boolean).slice(0, max));
</script>

<section class="card did" aria-labelledby="did-h" data-landmark="pacto-did" data-testid="pacto-did">
  <h2 id="did-h" class="t-subsection-title">What Pacto did for you <span class="t-meta">last 24 hours{#if across}, across <bdi>{across}</bdi>{/if}</span></h2>
  {#if !stats}
    <p class="t-meta">Pacto keeps no run records here, so what it did is unknown.</p>
  {:else if !loaded}
    <p class="t-meta" role="status">Reading the run records…</p>
  {:else if error && !answer}
    <p class="t-meta" role="alert">The run records could not be read: {error.message || error}. What Pacto did is unknown.</p>
  {:else if rows.length}
    <ul class="did-l">{#each rows as r (r)}<li><span class="g-ok" aria-hidden="true">✓</span> {r}</li>{/each}</ul>
    {#if answer.completeness === 'partial'}<p class="t-meta">Partial: {(answer.limitations ?? []).map((l) => l.message).join('; ') || 'some records were not counted'}.</p>{/if}
    <a class="t-meta" href={metricsUrl()}>Open Metrics</a>
  {:else}
    <p class="t-meta">Pacto recorded no run in the last 24 hours, so what it did there is unknown.</p>
  {/if}
</section>

<style>
  .did { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .did h2, .did p { margin: 0; }
  .did-l { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-4); }
  .did-l li { flex: 1 1 16rem; min-inline-size: 0; overflow-wrap: anywhere; font-weight: var(--weight-semibold); }
  .g-ok { color: var(--c-ok); }
</style>
