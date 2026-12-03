<script>
  // The contract page's Metadata and extensions fold (#600 P20, audit G16): the
  // author-defined keys, flattened and bounded by the server and shown verbatim with
  // dotted keys, searched by key or value (mdq) and paged at fifty (mdp). A long value
  // carries its whole text in its tooltip and its copy control. The dashboard gives no
  // key a meaning.
  import CardList from './CardList.svelte';
  import Copyable from './Copyable.svelte';
  import { metadataView } from '../lib/contractFacts.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { urlInt } from '../lib/paging.ts';
  import { formatCount } from '../lib/format.ts';
  import { df } from '../lib/serviceCore.ts';

  let { revision } = $props();
  const P = 'ProductRevisionDetail';
  const q = $derived(hashParam('mdq'));
  const view = $derived(metadataView(revision.metadata, revision.extensions, q, urlInt(hashParam('mdp'))));
  const cut = (p) => revision[p]?.truncated ? `${p} shows ${formatCount(revision[p].count)} of ${revision[p].total == null ? 'more keys than were read' : formatCount(revision[p].total)}` : '';
  const notes = $derived([cut('metadata'), cut('extensions')].filter(Boolean));
  const FIELDS = ['metadata', 'extensions', df(P, ...['metadata', 'extensions'].flatMap((p) => ['count', 'items', 'scanned', 'total', 'truncated'].map((k) => `${p}.${k}`)))].join(' ');
</script>

<div class="cm" data-field={FIELDS}>
  <CardList items={view.items} key={(m) => `${m.group}:${m.key}`} group={(m) => m.group} label="Metadata and extensions" noun="keys" testid="contract-metadata"
    page={view.page} href={(o) => hashHref({ mdp: o || null })} empty={view.all ? 'No key matches.' : 'The contract declares no metadata or extensions.'}
    filter={{ value: q, href: (v) => hashHref({ mdq: v || null, mdp: null }), label: 'Search metadata and extensions', placeholder: `Search ${formatCount(view.all)} keys` }}>
    {#snippet card(m)}
      <div class="cm-card" data-testid="metadata-key">
        <code class="cm-key" title={m.key}><bdi>{m.key}</bdi></code>
        {#if m.value}<Copyable value={m.value} />{:else}<span class="cm-note">empty</span>{/if}
      </div>
    {/snippet}
  </CardList>
  {#each notes as n (n)}<p class="cm-note">{n[0].toUpperCase()}{n.slice(1)}.</p>{/each}
</div>

<style>
  .cm { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .cm-card { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .cm-key { overflow-wrap: anywhere; font-size: var(--text-sm); }
  .cm-note { margin: 0; color: var(--c-text-3); font-size: var(--text-sm); }
</style>
