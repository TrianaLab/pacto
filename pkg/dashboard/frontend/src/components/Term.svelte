<script module lang="ts">
  // The first use of a word on a page explains itself; later uses on that page stay plain.
  const seen = new Set<string>();
  if (typeof window !== 'undefined') window.addEventListener('hashchange', () => seen.clear());
</script>

<script lang="ts">
  // A word with a special meaning (D9: an in-context glossary). On its first use per
  // page it opens a one-sentence definition and a link to the glossary.
  import { untrack, type Snippet } from 'svelte';
  import { GLOSSARY_BY_ID } from '../lib/glossary.ts';
  import { glossaryUrl } from '../lib/router.ts';

  let { id, children }: { id: string; children?: Snippet } = $props();

  const t = $derived(GLOSSARY_BY_ID[id]);
  const uid = $props.id();
  // Decided once, at mount: the first Term of a word on the page.
  const first = untrack(() => { const f = !seen.has(id); seen.add(id); return f; });
</script>

{#if t && first}
  <dfn class="term"><button type="button" class="term-btn" popovertarget="term-{uid}" aria-describedby="term-{uid}">{#if children}{@render children()}{:else}{t.term}{/if}</button></dfn>
  <span id="term-{uid}" class="term-pop" popover role="tooltip">{t.meaning} <a href={glossaryUrl(t.id)}>Glossary</a></span>
{:else}
  <dfn class="term" title={t?.meaning}>{#if children}{@render children()}{:else}{t?.term ?? id}{/if}</dfn>
{/if}

<style>
  .term { font-style: normal; }
  .term-btn {
    padding: 0; border: 0; background: none; font: inherit; color: inherit; cursor: help;
    text-decoration: underline dotted; text-underline-offset: 3px;
  }
  .term-pop {
    max-inline-size: min(22rem, calc(100vw - 2 * var(--sp-3))); margin: auto; padding: var(--sp-2) var(--sp-3);
    border: 1px solid var(--c-border); border-radius: var(--radius-sm);
    background: var(--c-surface-raised); color: var(--c-text); box-shadow: var(--shadow-md); font-size: var(--text-sm);
  }
</style>
