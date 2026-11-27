<script>
  // The contract page's Source fold (#600 P20): the revision's pacto.yaml read from its
  // bundle through the verified document read, so the text is byte for byte what the
  // bundle holds or an explicit reason it cannot be shown. Line numbers beside each
  // line, 120 lines a page through the URL (slp), never wrapped per character. Read
  // once, when the fold first opens.
  import { api } from '../lib/api.ts';
  import Copyable from './Copyable.svelte';
  import Pager from './Pager.svelte';
  import RefusalNotice from './RefusalNotice.svelte';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { clientPage, urlInt } from '../lib/paging.ts';
  import { countOf } from '../lib/format.ts';

  let { revisionKey } = $props();
  let doc = $state(null);
  let error = $state(null);
  $effect(() => {
    const key = revisionKey;
    doc = null; error = null;
    Promise.resolve().then(() => api.fleetRevisionDocument(key, 'pacto.yaml')).then((d) => { if (key === revisionKey) doc = d.document; }).catch((e) => { if (key === revisionKey) error = e; });
  });
  const PER = 120;
  // Split on \n only, so the lines joined with \n are the bytes the bundle holds.
  const lines = $derived(doc ? doc.content.split('\n') : []);
  const view = $derived(clientPage(lines, urlInt(hashParam('slp')), PER));
</script>

<div class="cs" data-testid="contract-source">
  {#if error}
    <RefusalNotice {error} />
  {:else if !doc}
    <p class="cs-note" role="status">Reading pacto.yaml from the bundle</p>
  {:else}
    <p class="cs-note">The pacto.yaml of this revision, read from its bundle: {countOf(lines.length, 'line')}. <Copyable value={doc.content} label="pacto.yaml" iconOnly /></p>
    <pre class="cs-code" data-testid="contract-source-code"><code>{#each view.items as l, i (view.page.offset + i)}<span class="cs-line"><span class="cs-ln" aria-hidden="true">{view.page.offset + i + 1}</span>{l}{'\n'}</span>{/each}</code></pre>
    {#if lines.length > PER}<Pager page={view.page} href={(o) => hashHref({ slp: o || null })} noun="lines" count={view.items.length} testid="contract-source-pager" />{/if}
  {/if}
</div>

<style>
  .cs { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .cs-note { margin: 0; color: var(--c-text-3); font-size: var(--text-sm); display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .cs-code { margin: 0; padding: var(--sp-2); background: var(--c-surface-inset); border-radius: var(--radius-sm); font-family: var(--font-mono, monospace); font-size: var(--text-sm); white-space: pre-wrap; overflow-wrap: anywhere; inline-size: 100%; box-sizing: border-box; }
  .cs-line { display: block; padding-inline-start: 5ch; text-indent: -5ch; }
  .cs-ln { display: inline-block; inline-size: 4ch; margin-inline-end: 1ch; text-align: end; color: var(--c-text-3); user-select: none; text-indent: 0; }
</style>
