<script>
  import { formatCount } from '../lib/format.ts';

  // The content of one policy or configuration JSON Schema, as read from the bundle
  // when the page was requested: its title, description and a bounded key/type/value
  // table. A schema Pacto could not read says why instead of reading as empty.
  let { content = null } = $props();
  const props = $derived(content?.properties ?? []);
</script>

{#if content?.unavailable}
  <p class="sc-note">Content unavailable: {content.unavailable}</p>
{:else if content}
  <details class="sc disclosure">
    <summary>
      <span class="disclosure-caret" data-motion aria-hidden="true"></span>
      {formatCount(props.length)}{content.truncated ? ` of ${formatCount(content.total ?? 0)}` : ''} {props.length === 1 && !content.truncated ? 'property' : 'properties'}
    </summary>
    {#if content.title}<p class="sc-title">{content.title}</p>{/if}
    {#if content.description}<p class="sc-note">{content.description}</p>{/if}
    {#if props.length}
      <dl class="sc-kv">
        {#each props as p, i (`${p.key}:${i}`)}<div><dt>{p.key}</dt><dd><span class="sc-type">{p.type}{p.required ? ' · required' : ''}</span>{#if p.value}{' '}{p.value}{/if}{#if p.description}<span class="sc-desc">{p.description}</span>{/if}</dd></div>{/each}
      </dl>
    {:else}
      <p class="sc-note">The schema declares no properties.</p>
    {/if}
    {#if content.truncated}<p class="sc-note">Showing {formatCount(props.length)} of {formatCount(content.total ?? 0)} properties.</p>{/if}
  </details>
{/if}

<style>
  .sc > summary { color: var(--c-text-3); }
  .sc-title { margin: var(--sp-1) 0 0; font-weight: 600; color: var(--c-text); overflow-wrap: anywhere; }
  .sc-kv { margin: var(--sp-1) 0 0; display: flex; flex-direction: column; font-family: var(--font-mono); font-size: var(--text-sm); }
  .sc-kv > div { display: flex; flex-wrap: wrap; gap: 0 var(--sp-3); padding: var(--sp-1) 0; border-block-end: 1px solid var(--c-border); min-inline-size: 0; }
  .sc-kv dt { color: var(--c-text-2); overflow-wrap: anywhere; min-inline-size: 0; }
  .sc-kv dd { margin: 0; overflow-wrap: anywhere; min-inline-size: 0; }
  .sc-type { color: var(--c-text-3); }
  .sc-desc { display: block; font-family: var(--font-sans); color: var(--c-text-3); }
  .sc-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); overflow-wrap: anywhere; }
</style>
