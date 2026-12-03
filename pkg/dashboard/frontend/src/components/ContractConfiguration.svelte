<script>
  // The contract page's Configuration and policies fold (#600 P19, audit G8): each
  // configuration block a card (required, its schema or the ref it resolves to and the
  // revision that provides it, how many keys its schema holds and whether it was cut
  // short), then every key as a card with its type, required, default and description,
  // searched, filtered and paged at fifty through the URL (cfq, cff, cfp). A secret key
  // shows a lock and its name, never a value. Policies follow, each with its target,
  // ref resolution and schema content.
  import CardList from './CardList.svelte';
  import SegFilter from './SegFilter.svelte';
  import ContractReference from './ContractReference.svelte';
  import EntityLink from './EntityLink.svelte';
  import Copyable from './Copyable.svelte';
  import PolicyList from './PolicyList.svelte';
  import { configKeys, keysView } from '../lib/contractValues.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { urlInt } from '../lib/paging.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { previewFields } from '../lib/serviceCore.ts';

  let { revision } = $props();
  const P = 'ProductRevisionDetail';
  const blocks = $derived(revision.configurations?.items ?? []);
  const rows = $derived(configKeys(blocks));
  const q = $derived(hashParam('cfq'));
  const view = $derived(keysView(rows, q, hashParam('cff'), urlInt(hashParam('cfp'))));
  const CFG_FIELDS = ['name', 'schema', 'ref', 'configuration', 'values', 'required'].map((f) => `configurations[].${f}`).join(' ');
  const POL_FIELDS = ['name', 'schema', 'ref', 'target'].map((f) => `policies[].${f}`).join(' ');
</script>

<div class="cc" data-field="{CFG_FIELDS} {previewFields(P, 'configurations')}">
  <ul class="cc-blocks" aria-label="Configuration blocks">
    {#each blocks as c, ci (`${c.name}:${ci}`)}
      <li class="inset-card cc-block" data-testid="config-block">
        <div class="cc-head"><span class="cc-name" title={c.name}><bdi>{c.name || 'default'}</bdi></span><span class="cc-meta">{c.required ? 'required' : 'optional'}</span></div>
        {#if c.schema}<div class="cc-row"><span class="re-k">Schema</span><Copyable value={c.schema} /></div>{/if}
        {#if c.ref}
          <div class="cc-row"><span class="re-k">Reference</span><ContractReference value={c.ref} resolution={c.resolution} /></div>
          {#if c.resolution?.revision}<div class="cc-row"><span class="re-k">From</span><EntityLink ref={c.resolution.revision} showStatus={false} showKind={false} />{#if c.configuration}<span class="cc-meta">configuration <bdi>{c.configuration}</bdi></span>{/if}</div>{/if}
        {/if}
        {#if c.content?.unavailable}
          <p class="cc-note" data-testid="config-unavailable"><span aria-hidden="true">? </span>Keys unknown: {c.content.unavailable}</p>
        {:else if c.content}
          <p class="cc-note">{#if c.content.title}<bdi>{c.content.title}</bdi>: {/if}{countOf(c.content.properties?.length ?? 0, 'key')} in its schema{#if c.content.truncated}; the schema holds {formatCount(c.content.total ?? 0)}, cut short here{/if}</p>
        {/if}
      </li>
    {/each}
  </ul>
  {#if revision.configurations?.truncated}<p class="cc-note">Showing {formatCount(revision.configurations.count)} of {formatCount(revision.configurations.total)} configuration blocks.</p>{/if}

  {#if rows.length}
    <h3 class="t-subsection-title cc-h">Keys <span class="t-meta">{formatCount(rows.length)}</span></h3>
    <SegFilter key="cff" label="Keys by kind" testid="config-key-filter" options={[
      { value: '', label: 'All', count: view.counts.all },
      { value: 'required', label: 'Required', count: view.counts.required },
      { value: 'secret', label: '🔒 Secret', count: view.counts.secret },
    ]} />
    <CardList items={view.items} key={(k) => `${k.block}/${k.key}`} label="Configuration keys" noun="keys" testid="config-keys"
      page={view.page} href={(o) => hashHref({ cfp: o || null })} empty="No key matches."
      filter={{ value: q, href: (v) => hashHref({ cfq: v || null, cfp: null }), label: 'Search configuration keys', placeholder: `Search ${formatCount(rows.length)} keys` }}>
      {#snippet card(k)}
        <div class="cc-key" data-testid="config-key" data-secret={k.secret || undefined}>
          <span class="cc-kname"><Copyable value={k.key} /></span>
          <span class="cc-meta">{[k.type, k.required ? 'required' : 'optional', k.block].filter(Boolean).join(' · ')}</span>
          {#if k.secret}
            <span class="cc-secret"><span aria-hidden="true">🔒 </span>Secret: the value is never shown</span>
          {:else}
            {#if k.def}<span class="cc-val">Default <bdi>{k.def}</bdi></span>{/if}
            {#if k.value}<span class="cc-val">Declared <bdi>{k.value}</bdi></span>{/if}
          {/if}
          {#if k.description}<span class="cc-note">{k.description}</span>{/if}
        </div>
      {/snippet}
    </CardList>
  {/if}

  {#if (revision.policies?.count ?? 0) > 0}
    <section class="cc-pol" data-field="{POL_FIELDS} {previewFields(P, 'policies')}" data-testid="contract-policies">
      <h3 class="t-subsection-title cc-h">Policies <span class="t-meta">{formatCount(revision.policies.total)}</span></h3>
      <PolicyList items={revision.policies.items ?? []} />
      {#if revision.policies.truncated}<p class="cc-note">Showing {formatCount(revision.policies.count)} of {formatCount(revision.policies.total)} policies.</p>{/if}
    </section>
  {/if}
</div>

<style>
  .cc, .cc-pol { display: flex; flex-direction: column; gap: var(--sp-3); min-inline-size: 0; }
  .cc-blocks { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-3); }
  .cc-block, .cc-key { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .cc-head, .cc-row { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; min-inline-size: 0; }
  .cc-name { font-weight: 600; color: var(--c-text); overflow-wrap: anywhere; min-inline-size: 0; }
  .cc-meta, .cc-note { font-size: var(--text-sm); color: var(--c-text-3); overflow-wrap: anywhere; min-inline-size: 0; }
  .cc-note { margin: 0; }
  .cc-val { font-family: var(--font-mono, monospace); font-size: var(--text-sm); color: var(--c-text-2); overflow-wrap: anywhere; min-inline-size: 0; }
  .cc-secret { font-size: var(--text-sm); color: var(--c-text-2); }
  .cc-kname { min-inline-size: 0; }
  .cc-h { margin: 0; display: flex; gap: var(--sp-2); align-items: baseline; }
  .re-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
</style>
