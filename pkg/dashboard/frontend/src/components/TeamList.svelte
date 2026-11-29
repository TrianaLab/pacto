<script>
  // Every team, worst first (#600 P23): where the Owners list went when it folded into
  // Home grouped by team (amendment 2026-11-25i). The map shows the teams at a glance;
  // this collapsed list finds any one of them: a server-side search, a load bar (its
  // services against the busiest team on the page) and the reason it needs attention
  // in words, fifty to a page. Each row opens the team's owner page. The search and the
  // page live in the URL (tq, toffset), so Back returns to them.
  import { keepEqual } from '../lib/keepEqual.ts';
  import { api } from '../lib/api.ts';
  import { fleetEntityUrl } from '../lib/router.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import { joinAnd } from '../lib/answers.ts';
  import Fold from './Fold.svelte';
  import ListFilter from './ListFilter.svelte';
  import Pager from './Pager.svelte';

  let { refreshTick = 0 } = $props();
  const PER = 50;
  const tq = $derived(hashParam('tq'));
  const off = $derived(Number(hashParam('toffset')) || 0);
  let page = $state(null);
  let ask = '';
  $effect(() => {
    void refreshTick;
    const q = { kinds: ['owner'], text: tq || undefined, sort: 'health', offset: off || undefined, limit: PER };
    const key = (ask = JSON.stringify(q));
    api.fleetEntities(q).then((r) => { if (key === ask) page = keepEqual(page, r); }, (e) => { if (key === ask) page = { error: e }; });
  });
  const rows = $derived(page?.entities ?? []);
  const most = $derived(Math.max(1, ...rows.map((r) => r.services ?? 0)));
  // Why a team needs attention, from the counts its row carries; none is calm, never "fine".
  const reason = (r) => joinAnd([
    r.nonCompliant ? countOf(r.nonCompliant, 'service breaks', 'services break') + ' its contract' : '',
    r.failingHealth ? `${formatCount(r.failingHealth)} failing health` : '',
    r.unknown ? `${formatCount(r.unknown)} unknown` : '',
    r.stale ? `${formatCount(r.stale)} with stale evidence` : '',
    r.withGaps ? `${formatCount(r.withGaps)} leave knowledge out` : '',
  ].filter(Boolean));
  const tone = (r) => (r.nonCompliant || r.failingHealth ? 'err' : r.unknown || r.stale || r.withGaps ? 'warn' : 'ok');
</script>

<Fold title="Every team" id="teams" testid="team-list" open={!!(tq || off)} meta={page && !page.error ? countOf(page.total ?? rows.length, 'team') : ''}>
  <ListFilter value={tq} href={(q) => hashHref({ tq: q || null, toffset: null })} label="Find a team" placeholder="Find a team by name" testid="team-list-filter" />
  {#if page?.error}
    <p class="t-body-2" role="alert">Pacto could not list the teams: {page.error.message || String(page.error)}</p>
  {:else if page}
    {#if rows.length}
      <ol class="tl" aria-label="Teams, worst first">
        {#each rows as r (r.key)}
          {@const why = reason(r)}
          <li class="tl-row" data-state={tone(r)}>
            <a class="tl-name" href={fleetEntityUrl('owner', r.key)} title={r.label || r.key}><bdi>{r.label || r.key}</bdi></a>
            <span class="tl-load" aria-hidden="true"><i style="width: {Math.round(((r.services ?? 0) / most) * 100)}%"></i></span>
            <span class="t-meta tl-n">{countOf(r.services ?? 0, 'service')}</span>
            <span class="t-meta tl-why">{why ? `${why}.` : 'Nothing known to need it.'}</span>
          </li>
        {/each}
      </ol>
    {:else}
      <p class="t-body-2">{tq ? `No team matches ${tq}. Clear the search.` : 'Pacto sees no team yet.'}</p>
    {/if}
    <Pager page={{ total: page.total ?? rows.length, offset: page.offset ?? off, limit: PER }} href={(o) => hashHref({ toffset: o || null })} noun="teams" count={rows.length} testid="team-list-pager" />
  {:else}
    <p class="t-meta" role="status">Reading the teams…</p>
  {/if}
</Fold>

<style>
  .tl { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .tl-row { display: grid; grid-template-columns: minmax(0, 2fr) minmax(4rem, 1fr) max-content; grid-template-areas: 'name load n' 'why why why'; gap: 0 var(--sp-3); align-items: center; min-inline-size: 0; }
  .tl-name { grid-area: name; overflow-wrap: anywhere; }
  .tl-load { grid-area: load; block-size: var(--sp-2); border-radius: var(--radius-pill); background: var(--c-surface-inset); overflow: hidden; }
  .tl-load i { display: block; block-size: 100%; background: var(--c-accent); }
  .tl-row[data-state='err'] .tl-load i { background: var(--c-err); }
  .tl-row[data-state='warn'] .tl-load i { background: var(--c-warn); }
  .tl-n { grid-area: n; }
  .tl-why { grid-area: why; overflow-wrap: anywhere; }
</style>
