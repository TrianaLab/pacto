<script>
  // External systems (#600 P24): the external list folded into Home (amendment
  // 2026-11-25i), drawn as a constellation by class: one disc per canonical identity,
  // its size by the services that declare it, dashed with the word Unclaimed when no
  // contract claims it. The class, the outside-contract filter (517-S7), the search, the
  // order and the page live in the URL (class, outsideContract, xq, xsort, xoffset), so
  // Back returns to them. A disc opens the system's page. It reads nothing until open;
  // fold=externals (the old /fleet/externals) opens it. External systems only hidden
  // services declare are counted, never named.
  import { keepEqual } from '../lib/keepEqual.ts';
  import { api } from '../lib/api.ts';
  import { fleetEntityUrl } from '../lib/router.ts';
  import { hashHref } from '../lib/hashQuery.svelte.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import { externalClassLabel, externalJoinWords, EXTERNAL_CLASSES } from '../lib/entityLabels.ts';
  import Fold from './Fold.svelte';
  import CardList from './CardList.svelte';
  import ListSort from './ListSort.svelte';
  import KnowledgeBanner from './KnowledgeBanner.svelte';
  import { snapshotKnowledge } from '../lib/knowledgeState.ts';

  let { xq = '', klass = '', outsideContract = '', xoffset = '', xsort = '', fold = '', refreshTick = 0 } = $props();
  const PER = 50;
  const off = $derived(Number(xoffset) || 0);
  const order = $derived(xsort || 'consumers');
  const outside = $derived(!!outsideContract);
  let opened = $state(false);
  const isOpen = $derived(opened || fold === 'externals' || !!(xq || klass || outside || off));

  let page = $state(null);
  let ask = '';
  $effect(() => {
    void refreshTick;
    if (!isOpen) return;
    const q = { kinds: ['external'], text: xq || undefined, class: klass || undefined, outsideContract: outside || undefined, sort: order, offset: off || undefined, limit: PER };
    const key = (ask = JSON.stringify(q));
    api.fleetEntities(q).then((r) => { if (key === ask) page = keepEqual(page, r); }, (e) => { if (key === ask) page = { error: e }; });
  });
  const rows = $derived(page?.entities ?? []);
  const most = $derived(Math.max(1, ...rows.map((r) => r.consumers ?? 0)));
  // Disc size by consumers, on an area scale so twice the consumers is twice the ink.
  const disc = (r) => `disc-${1 + Math.round(Math.sqrt((r.consumers ?? 0) / most) * 3)}`;
  const knowledge = $derived(page && !page.error ? snapshotKnowledge(page.meta) : null);
  const hidden = $derived(page?.hidden ?? 0);
  const link = (patch) => hashHref({ ...patch, xoffset: null });
</script>

<Fold title="External systems" id="externals" testid="external-systems" open={isOpen} ontoggle={(e) => { opened = e.currentTarget.open; }}
  meta={page && !page.error ? countOf(page.total ?? rows.length, 'external system') : 'outside systems and who claims them'}>
  <p class="t-meta xs-intro">Vendor APIs, managed cloud services and legacy hosts the services declare. No contract describes them, so Pacto checks none.</p>
  <div class="xs-bar">
    <nav class="xs-chips" aria-label="Filter by class" data-testid="external-class-filter">
      {#each EXTERNAL_CLASSES as c (c)}
        <a class="chip" class:active={klass === c} aria-current={klass === c ? 'true' : undefined} href={link({ class: c || null })} data-class={c || 'all'}>{c ? externalClassLabel(c) : 'All'}</a>
      {/each}
    </nav>
    <nav class="xs-chips" aria-label="Filter by contract" data-testid="external-contract-filter">
      <a class="chip" class:active={outside} aria-current={outside ? 'true' : undefined} href={link({ outsideContract: outside ? null : '1' })} title="External systems with a managed resource no offering produced" data-testid="external-outside-contract">Outside contract</a>
    </nav>
    <ListSort value={order} options={[['consumers', 'Most consumers first'], ['name', 'Name']]} href={(v) => link({ xsort: v === 'consumers' ? null : v })} testid="external-sort" />
  </div>
  {#if knowledge?.incomplete}<KnowledgeBanner {knowledge} noun="list" />{/if}
  {#if page?.error}
    <p class="t-body-2" role="alert">Pacto could not list the external systems: {page.error.message || String(page.error)}</p>
  {:else if page}
    <CardList items={rows} key={(r) => r.key} group={(r) => externalClassLabel(r.secondary)} label="External systems by class" noun="external systems" testid="external-list"
      empty={xq || klass || outside ? 'No external system matches. Clear the search or the filter.' : 'No contract names an external system yet. A dependency marked external: true with no ref is listed here.'}
      page={{ total: page.total ?? rows.length, offset: page.offset ?? off, limit: PER }} href={(o) => hashHref({ xoffset: o || null })}
      filter={{ value: xq, href: (q) => link({ xq: q || null }), label: 'Search external systems', placeholder: 'Search external systems' }}>
      {#snippet card(r)}
        <a class="xs-sys" href={fleetEntityUrl('external', r.key)} title={r.label || r.key} data-testid="external-system">
          <span class="xs-disc {disc(r)}" class:xs-unclaimed={r.unclaimed} aria-hidden="true"></span>
          <bdi class="xs-name">{r.label || r.key}</bdi>
        </a>
        <span class="t-meta">{countOf(r.consumers ?? 0, 'consumer')}{r.unclaimed ? ' · Unclaimed' : ''} · {r.catalogEntry ? `catalog entry ${r.catalogEntry}` : externalJoinWords(r.joinedBy).short}</span>
      {/snippet}
    </CardList>
    {#if hidden}<p class="t-meta" role="status" data-testid="external-hidden">{formatCount(hidden)} more {hidden === 1 ? 'external system is' : 'external systems are'} used only by services you cannot see.</p>{/if}
  {:else}
    <p class="t-meta" role="status">Reading the external systems…</p>
  {/if}
</Fold>

<style>
  .xs-intro { margin: 0; }
  .xs-bar { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; }
  .xs-chips { display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  @media (pointer: coarse) { .xs-chips .chip { min-block-size: 44px; display: inline-flex; align-items: center; } }
  .xs-sys { display: flex; align-items: center; gap: var(--sp-2); min-inline-size: 0; }
  .xs-name { min-inline-size: 0; overflow-wrap: anywhere; }
  .xs-disc { flex: none; border-radius: var(--radius-pill); border: 2px solid var(--c-accent); background: var(--c-surface-inset); }
  .xs-unclaimed { border-style: dashed; border-color: var(--c-text-3); }
  .disc-1 { inline-size: var(--sp-3); block-size: var(--sp-3); }
  .disc-2 { inline-size: var(--sp-4); block-size: var(--sp-4); }
  .disc-3 { inline-size: var(--sp-5); block-size: var(--sp-5); }
  .disc-4 { inline-size: var(--sp-6); block-size: var(--sp-6); }
</style>
