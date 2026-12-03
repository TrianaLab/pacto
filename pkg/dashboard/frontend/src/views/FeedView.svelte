<script>
  // The change feed (#600 P15, Decision 9): every change you may see, newest first and
  // grouped by day with full dates (serial position). The window (24 hours, 1 hour or
  // 7 days) and the type are URL keys; the feed has no team filter (amendment 26g). Each change
  // opens its entity. The changes after your last visit carry "new". The dashboard keeps
  // 24 hours of snapshot changes from when it started, and a delivery history it could not
  // read is a limitation: the page says so in words instead of claiming a quiet fleet.
  import { untrack } from 'svelte';
  import { stableKeys } from '../lib/stableKeys.ts';
  import { keepEqual } from '../lib/keepEqual.ts';
  import { api } from '../lib/api.ts';
  import { lastVisit, isNew } from '../lib/lastVisit.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { formatDate, formatDateTime } from '../lib/dateFormat.ts';
  import { hashForHref } from '../lib/router.ts';
  import ListPage from '../components/ListPage.svelte';
  import SegFilter from '../components/SegFilter.svelte';
  import TableToggle from '../components/TableToggle.svelte';
  import Button from '../lib/primitives/Button.svelte';

  let { params = {}, refreshTick = 0 } = $props();

  const WINDOWS = [{ value: '24h', label: '24 hours' }, { value: '1h', label: '1 hour' }, { value: '7d', label: '7 days' }];
  const TYPES = ['publish', 'promotion', 'approval', 'ownership', 'status'];
  const TYPE_WORDS = { publish: 'Published', promotion: 'Promoted', approval: 'Approved', ownership: 'Owner changed', status: 'Status changed' };
  const win = $derived(WINDOWS.some((w) => w.value === params.window) ? params.window : '24h');
  const type = $derived(TYPES.includes(params.type) ? params.type : '');

  const key = $derived(JSON.stringify([win, type]));
  let answer = $state.raw(null);
  let events = $state.raw([]);
  // Keyed by what each change is: a new one in front redraws no other row.
  const eventKey = (e) => `${e.at}|${e.type}|${e.entity.key}`;
  const eventKeys = $derived(stableKeys(events, eventKey));
  let error = $state(null);
  let more = $state(false);
  let seq = 0;

  let shownKey = $state(''); // the question the changes on screen answer
  // The cursors of the pages before the one shown, and the one shown ('' is the first).
  let before = $state.raw([]);
  let at = '';
  async function load(k, cursor = '') {
    const [w, t] = JSON.parse(k);
    const mine = ++seq;
    more = true;
    try {
      const a = await api.fleetFeed({ window: w, type: t || undefined, cursor: cursor || undefined });
      if (mine !== seq) return;
      // A live tick re-reads the page shown: equal answers keep their objects (#600 P36d).
      const same = k === shownKey && cursor === at;
      answer = keepEqual(same ? answer : null, a);
      events = keepEqual(same ? events : [], a.events ?? []);
      shownKey = k;
      at = cursor;
      error = null;
    } catch (e) {
      if (mine === seq) error = e;
    } finally {
      if (mine === seq) more = false;
    }
  }
  $effect(() => {
    void refreshTick;
    const k = key;
    untrack(() => {
      if (k !== shownKey) { before = []; at = ''; }
      load(k, at);
    });
  });
  function next() { before = [...before, at]; load(key, answer.nextCursor); }
  function previous() { const c = before.at(-1) ?? ''; before = before.slice(0, -1); load(key, c); }

  const counts = $derived(answer?.counts ?? {});
  const allCount = $derived(Object.values(counts).reduce((n, c) => n + c, 0));
  const typeOptions = $derived([{ value: '', label: 'Every type', count: allCount }, ...TYPES.map((t) => ({ value: t, label: TYPE_WORDS[t], count: counts[t] ?? 0 }))]);
  const fresh = $derived(events.filter((e) => isNew(e.at)).length);
  // A day a section: the date as a heading, the changes of that day under it. Grouped by
  // key, not by neighbour, so events out of order (a future-dated one, a local-midnight
  // crossing) never produce the same day twice.
  const days = $derived.by(() => {
    const by = new Map();
    for (const e of events) {
      const d = formatDate(e.at);
      if (!by.has(d)) by.set(d, { day: d, items: [] });
      by.get(d).items.push(e);
    }
    return [...by.values()];
  });
  const limits = $derived(answer?.meta?.limitations ?? []);
  const memory = $derived(limits.some((l) => l.code === 'FEED_MEMORY'));
  const unread = $derived(limits.filter((l) => l.code === 'DELIVERY_UNREAD'));
  const time = (iso) => formatDateTime(iso).split(', ').at(-1);
</script>

<ListPage view="fleet-feed" asOf={answer?.meta?.asOf}>
  {#snippet headline()}
    <div class="fd-head" data-testid="feed-answer">
      {#if error && shownKey !== key}
        <p class="page-answer t-body" role="alert">The change feed could not load: {error.message || error}</p>
      {:else if answer}
        {#if error}<p class="t-meta fd-note" role="alert">The last refresh failed, so this may be out of date.</p>{/if}
        <p class="page-answer t-body"><strong>{countOf(answer.total, 'change')}</strong> in the last {WINDOWS.find((w) => w.value === win).label}{#if lastVisit}{' '}· since your last visit at {formatDateTime(lastVisit)}: <span data-testid="feed-new">{formatCount(fresh)} new</span>{/if}</p>
        {#if memory}<p class="t-meta fd-note" data-testid="feed-memory">Pacto keeps 24 hours here; it started at {formatDateTime(answer.since)}.</p>{/if}
        {#each unread as l (l.message)}<p class="t-meta fd-note" data-testid="feed-unread">{l.message}</p>{/each}
        {#if answer.hidden}<p class="t-meta fd-note">{countOf(answer.hidden, 'change')} about entities you may not see.</p>{/if}
      {:else}
        <p class="page-answer t-body" role="status">Reading what changed…</p>
      {/if}
    </div>
  {/snippet}

  {#snippet context()}
    <div class="fd-bar">
      <SegFilter key="window" label="Window" options={WINDOWS} value={win} testid="feed-window" />
      <SegFilter key="type" label="Type" options={typeOptions} value={type} testid="feed-type" />
    </div>
  {/snippet}

  {#snippet figure()}
    {#if answer && !events.length}
      <p class="t-body fd-none" data-testid="feed-empty">No change {type ? `of this type ` : ''}in this window{memory ? ' since Pacto started' : ''}.</p>
    {/if}
    {#each days as d (d.day)}
      {@const dk = stableKeys(d.items, eventKey)}
      <section class="fd-day" aria-label={d.day}>
        <h2 class="t-label fd-date">{d.day}</h2>
        <ol class="fd-list">
          {#each d.items as e, i (dk[i])}
            {@const n = isNew(e.at)}
            <li class="fd-i" class:fd-new={n} data-testid="feed-event">
              <time class="fd-t" datetime={e.at} title={formatDateTime(e.at)}>{time(e.at)}</time>
              {#if n}<span class="fd-tag t-meta">new</span>{/if}
              <span class="fd-ty t-meta">{TYPE_WORDS[e.type] ?? e.type}</span>
              {#if e.entity.href}<a class="fd-x" href={hashForHref(e.entity.href)} title={e.entity.key}><bdi>{e.text}</bdi></a>{:else}<span class="fd-x"><bdi>{e.text}</bdi></span>{/if}
              {#if e.actor}<span class="t-meta fd-a">by <bdi>{e.actor}</bdi></span>{/if}
            </li>
          {/each}
        </ol>
      </section>
    {/each}
    {#if answer}
      <nav class="fd-pager" aria-label="Pages of changes">
        <Button size="sm" disabled={more || !before.length} onclick={previous}>Previous page</Button>
        <span class="t-meta">Page {formatCount(before.length + 1)}</span>
        <Button size="sm" disabled={more || !answer.nextCursor} onclick={next}>Next page</Button>
      </nav>
    {/if}
  {/snippet}

  {#snippet table()}
    {#if events.length}
      <TableToggle count={events.length} testid="feed-table">
        <div class="data-scroll">
          <table class="data-table">
            <caption class="visually-hidden">Changes, newest first</caption>
            <thead><tr><th scope="col">When</th><th scope="col">Type</th><th scope="col">Change</th><th scope="col">Entity</th><th scope="col">By</th></tr></thead>
            <tbody>
              {#each events as e, i (eventKeys[i])}
                <tr>
                  <td data-label="When">{formatDateTime(e.at)}</td>
                  <td data-label="Type">{TYPE_WORDS[e.type] ?? e.type}</td>
                  <td data-label="Change"><bdi>{e.text}</bdi></td>
                  <td data-label="Entity">{#if e.entity.href}<a href={hashForHref(e.entity.href)}><bdi>{e.entity.label || e.entity.key}</bdi></a>{:else}<bdi>{e.entity.label || e.entity.key}</bdi>{/if}</td>
                  <td data-label="By">{e.actor || ''}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </TableToggle>
    {/if}
  {/snippet}
</ListPage>

<style>
  .fd-head { display: flex; flex-direction: column; gap: var(--sp-1); }
  .fd-head .page-answer, .fd-note, .fd-none { margin: 0; overflow-wrap: anywhere; }
  .fd-bar { display: flex; flex-wrap: wrap; gap: var(--sp-2); min-inline-size: 0; }
  .fd-day { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .fd-date { margin: 0; padding-block-end: var(--sp-1); border-block-end: 1px solid var(--c-border); }
  .fd-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  .fd-i { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--sp-2); padding: var(--sp-1) 0; min-inline-size: 0; border-block-end: 1px solid var(--c-border-subtle, var(--c-border)); }
  .fd-t { font-variant-numeric: tabular-nums; font-weight: 600; }
  .fd-new .fd-t { color: var(--c-accent); }
  .fd-tag { padding: 0 var(--sp-1); border: 1px solid var(--c-accent); border-radius: var(--radius-xs); color: var(--c-accent); }
  .fd-ty { min-inline-size: 7rem; }
  .fd-x { flex: 1 1 16rem; min-inline-size: 0; overflow-wrap: anywhere; }
  .fd-pager { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); }
  @media (pointer: coarse) { .fd-x { min-block-size: 44px; display: inline-flex; align-items: center; } }
</style>
