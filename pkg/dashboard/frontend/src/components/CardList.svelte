<script>
  // CardList (#600 Decision 18): the real items of a list as one card each (Gestalt
  // common region), grouped by the facet the caller chose, paged on the server and
  // narrowed through a URL key. The page and the filter are the shared Pager and
  // ListFilter, so the page lives in the URL and Back returns to it. Past 200 cards
  // a page lets the browser skip laying out the cards off screen (content-visibility),
  // which is the virtualization: every card stays in the DOM, findable and announced.
  import Pager from './Pager.svelte';
  import ListFilter from './ListFilter.svelte';
  import { formatCount } from '../lib/format.ts';

  /** @type {{ items: any[], key: (item: any) => string, card: import('svelte').Snippet<[any]>, group?: ((item: any) => string) | null, page?: import('../lib/paging.ts').PageWire | null, href?: ((offset: number, limit: number) => string) | null, filter?: { value: string, href: (q: string) => string, label: string, placeholder?: string } | null, noun?: string, label: string, empty?: string, testid?: string }} */
  let { items, key, card, group = null, page = null, href = null, filter = null, noun = 'items', label, empty = 'Nothing to show.', testid = 'card-list' } = $props();

  // ponytail: content-visibility, not a windowed list; a scroller of its own if 1000+ card pages ever ship.
  const VIRTUAL_AT = 200;
  const groups = $derived.by(() => {
    if (!group) return [{ name: '', items }];
    const m = new Map();
    for (const it of items) {
      const g = group(it) || 'Other';
      if (!m.has(g)) m.set(g, []);
      m.get(g).push(it);
    }
    return [...m].map(([name, list]) => ({ name, items: list }));
  });
</script>

<div class="cl" data-live data-testid={testid} data-virtual={items.length > VIRTUAL_AT || undefined}>
  {#if filter}<ListFilter value={filter.value} href={filter.href} label={filter.label} placeholder={filter.placeholder ?? 'Filter'} testid="{testid}-filter" />{/if}
  {#if !items.length}
    <p class="t-body-2 cl-empty">{empty}</p>
  {:else}
    {#each groups as g (g.name)}
      <section class="cl-group" aria-label={g.name || label}>
        {#if g.name}<h3 class="t-label cl-head"><bdi>{g.name}</bdi> <span class="t-meta" data-nofilter>{formatCount(g.items.length)}</span></h3>{/if}
        <ul class="cl-grid" aria-label={g.name ? `${label}: ${g.name}` : label}>
          {#each g.items as it (key(it))}<li class="cl-card">{@render card(it)}</li>{/each}
        </ul>
      </section>
    {/each}
  {/if}
  {#if page && href}<Pager {page} {href} {noun} count={items.length} testid="{testid}-pager" />{/if}
</div>

<style>
  .cl { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .cl-group { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .cl-head { margin: 0; display: flex; gap: var(--sp-2); align-items: baseline; min-width: 0; }
  /* A group name can be one long token (an artifact type): it breaks anywhere. */
  .cl-head bdi { overflow-wrap: anywhere; min-width: 0; }
  .cl-head > .t-meta { flex: none; }
  .cl-grid { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); }
  .cl-card { min-width: 0; display: flex; flex-direction: column; padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface); overflow-wrap: anywhere; }
  .cl[data-virtual] .cl-card { content-visibility: auto; contain-intrinsic-size: auto 5rem; }
  .cl-empty { margin: 0; color: var(--c-text-3); }
</style>
